// Package crash turns a panic at a goroutine's root into a report, in
// place of a process that vanishes. A root whose failure ends the run
// defers Recover; the first panic of the process writes the report and
// trips a latch, which the window watches (Window.GuardCrashes) to put up
// its crash screen. Later panics are consequences of the first, and only
// go to stderr.
//
// What a report says beyond the panic is the app's: SetContext for facts
// about what it was doing, AddSection for its build and its recent log.
package crash

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// kept is how many reports the directory keeps: older ones go when a new
// one is written.
const kept = 10

// stacksLimit caps the dump of every goroutine: a report too big to open
// helps nobody.
const stacksLimit = 64 << 20

// Report is the crash a process had.
type Report struct {
	// Where names the root that recovered the panic.
	Where string
	// Panic is the panic's value, as text.
	Panic string
	// Path is the report's file, or "" when it went to stderr.
	Path string
	Time time.Time
}

// Error is how a run that crashed ends: the window returns it once the
// crash screen is left, so the program exits saying where the report is.
type Error struct {
	Report Report
}

func (crashed *Error) Error() string {
	place := "on stderr"
	if crashed.Report.Path != "" {
		place = "in " + crashed.Report.Path
	}
	return fmt.Sprintf("crashed in the %s (%s); the report is %s", crashed.Report.Where, crashed.Report.Panic, place)
}

// section is a part of the report the app writes.
type section struct {
	title string
	write func(writer io.Writer) error
}

var (
	settings  sync.Mutex
	directory string
	facts     = map[string]string{}
	sections  []section
	// fallback takes a report that couldn't be written to the directory.
	fallback io.Writer = os.Stderr
)

// latch is swapped only by Isolate.
var latch atomic.Pointer[tripped]

func init() {
	latch.Store(newTripped())
}

// tripped is closed, once, with the first crash's report.
type tripped struct {
	once   sync.Once
	done   chan struct{}
	lock   sync.Mutex
	report Report
}

func newTripped() *tripped {
	return &tripped{done: make(chan struct{})}
}

// SetDirectory is where reports are written. Unset, they go to stderr.
func SetDirectory(folder string) {
	settings.Lock()
	defer settings.Unlock()
	directory = folder
}

// SetContext records a fact about what the app is doing, as the file open,
// for the report's context. An empty value removes it.
func SetContext(key string, value string) {
	settings.Lock()
	defer settings.Unlock()
	if value == "" {
		delete(facts, key)
		return
	}
	facts[key] = value
}

// AddSection adds a section of the app's to every report, after the
// context: its build, its recent log. write runs while the report is
// written, after the crash, so it must not wait on what may have broken.
func AddSection(title string, write func(writer io.Writer) error) {
	settings.Lock()
	defer settings.Unlock()
	sections = append(sections, section{title: title, write: write})
}

// Crashed is closed once the process has crashed.
func Crashed() <-chan struct{} {
	return latch.Load().done
}

// Last is the process's crash, if it had one.
func Last() (Report, bool) {
	current := latch.Load()
	select {
	case <-current.done:
	default:
		return Report{}, false
	}
	current.lock.Lock()
	defer current.lock.Unlock()
	return current.report, true
}

// Isolate gives a test a crash state of its own: no crash yet, no
// context or sections, reports written to folder and what would go to
// stderr to stderr. It gives back what puts the state before it back.
// Tests that use it must not run in parallel.
func Isolate(folder string, stderr io.Writer) (restore func()) {
	settings.Lock()
	oldDirectory, oldFacts, oldSections, oldFallback := directory, facts, sections, fallback
	directory, facts, sections, fallback = folder, map[string]string{}, nil, stderr
	settings.Unlock()
	oldLatch := latch.Swap(newTripped())
	return func() {
		settings.Lock()
		directory, facts, sections, fallback = oldDirectory, oldFacts, oldSections, oldFallback
		settings.Unlock()
		latch.Store(oldLatch)
	}
}

// Recover is deferred at the root of a goroutine whose failure ends the
// run, itself and not inside another function, or it recovers nothing:
//
//	defer crash.Recover("loader", nil)
//
// On a panic it writes the report, trips the latch and runs onCrash, if
// any, to tell what depends on the goroutine; the goroutine then returns.
func Recover(where string, onCrash func()) {
	value := recover()
	if value == nil {
		return
	}
	handle(where, value, debug.Stack())
	if onCrash != nil {
		onCrash()
	}
}

// handle is Recover once the panic is recovered.
func handle(where string, value any, stack []byte) {
	current := latch.Load()
	first := false
	current.once.Do(func() { first = true })
	if !first {
		settings.Lock()
		out := fallback
		settings.Unlock()
		fmt.Fprintf(out, "panic after the crash, in the %s: %s\n%s\n", where, describe(value), stack)
		return
	}
	report := Report{Where: where, Panic: describe(value), Time: time.Now()}
	content := compose(report, stack)
	path, err := write(content, report.Time)
	if err != nil {
		settings.Lock()
		out := fallback
		settings.Unlock()
		fmt.Fprintln(out, "crash: the report goes here, as it couldn't be written: "+err.Error())
		_, _ = out.Write(content)
	}
	report.Path = path
	current.lock.Lock()
	current.report = report
	current.lock.Unlock()
	close(current.done)
}

// describe is a panic's value as text, trusting none of its methods: one
// that panics itself mustn't take the report with it.
func describe(value any) (described string) {
	defer func() {
		if again := recover(); again != nil {
			described = fmt.Sprintf("%T (describing it panicked too)", value)
		}
	}()
	if err, ok := value.(error); ok {
		return err.Error()
	}
	return fmt.Sprint(value)
}

// compose writes the report, from what a reader wants first to the bulk.
func compose(report Report, stack []byte) []byte {
	settings.Lock()
	keys := make([]string, 0, len(facts))
	for key := range facts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, key+": "+facts[key])
	}
	extra := append([]section(nil), sections...)
	settings.Unlock()

	var buffer bytes.Buffer
	heading := func(title string) {
		buffer.WriteString("\n" + title + "\n" + strings.Repeat("-", len(title)) + "\n")
	}
	buffer.WriteString("Crash report\n============\n")
	fmt.Fprintf(&buffer, "Time:  %s\n", report.Time.Format(time.RFC3339))
	fmt.Fprintf(&buffer, "Where: %s\n", report.Where)
	fmt.Fprintf(&buffer, "Panic: %s\n", report.Panic)
	fmt.Fprintf(&buffer, "Go:    %s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	if len(lines) > 0 {
		heading("Context")
		buffer.WriteString(strings.Join(lines, "\n") + "\n")
	}
	for _, part := range extra {
		heading(part.title)
		writeSection(&buffer, part)
	}
	heading("The goroutine that panicked")
	buffer.Write(stack)
	heading("Every goroutine")
	buffer.Write(everyStack())
	return buffer.Bytes()
}

// writeSection writes an app's section; one that fails or panics says so
// and the report goes on.
func writeSection(buffer *bytes.Buffer, part section) {
	defer func() {
		if again := recover(); again != nil {
			fmt.Fprintf(buffer, "(writing this panicked: %s)\n", describe(again))
		}
	}()
	if err := part.write(buffer); err != nil {
		buffer.WriteString("(writing this failed: " + err.Error() + ")\n")
	}
}

// everyStack is every goroutine's stack, up to stacksLimit.
func everyStack() []byte {
	size := 1 << 20
	for {
		buffer := make([]byte, size)
		written := runtime.Stack(buffer, true)
		if written < size || size >= stacksLimit {
			return buffer[:written]
		}
		size *= 4
	}
}

// errNoDirectory is a report with nowhere to be written.
var errNoDirectory = errors.New("no directory for crash reports")

// write writes a report to the directory, keeping the newest, and gives
// its path.
func write(content []byte, when time.Time) (string, error) {
	settings.Lock()
	folder := directory
	settings.Unlock()
	if folder == "" {
		return "", errNoDirectory
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", fmt.Errorf("making the folder for crash reports: %w", err)
	}
	name := fmt.Sprintf("crash-%s-%d.txt", when.Format("20060102-150405"), os.Getpid())
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return "", fmt.Errorf("writing the crash report: %w", err)
	}
	prune(folder)
	return path, nil
}

// prune keeps the newest reports: the time in their names sorts them.
func prune(folder string) {
	reports, err := filepath.Glob(filepath.Join(folder, "crash-*.txt"))
	if err != nil || len(reports) <= kept {
		return
	}
	sort.Strings(reports)
	for _, path := range reports[:len(reports)-kept] {
		_ = os.Remove(path)
	}
}
