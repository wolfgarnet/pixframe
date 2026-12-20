// Package source reads data for parts that show it, as a recipe has no
// Go to give it: a file, read again when it changes, or a command's
// output, run again now and then or followed as it writes. What is read
// is records of values by field, which a table, a tree, a chart or a
// live graph show.
package source

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/crash"
	"github.com/wolfgarnet/pixframe/shell"
)

// Options say where a source reads from and how. Give a file or a
// command.
type Options struct {
	// File is read, and read again when it changes. A leading ~ is the
	// home folder; a relative path is one beside the recipe, given with
	// the app.
	File string `json:"file,omitempty"`
	// Command is run and its output read: its words split as a shell
	// splits them, and run without one, so no pipes or variables.
	Command string `json:"command,omitempty"`
	// Every is how often a command runs again, or a file is looked at
	// for a change: "30s", "5m". Left out, a command runs once, and
	// again when asked; a file is looked at each second.
	Every string `json:"every,omitempty"`
	// Follow reads a command's output as it writes it, a record a line,
	// for a command that goes on, as "vmstat 1".
	Follow bool `json:"follow,omitempty"`
	// Format is how the text is read: "json" (objects, arrays of them,
	// or one a line), "csv", "tsv", "fields" (values parted by spaces,
	// as a command lines them up, under a header) or "lines" (a record
	// a line, its text in the field "line"). Left out, it is told by
	// the file's extension, or by how the text begins; a followed
	// command's by its first line, JSON or lines.
	Format string `json:"format,omitempty"`
	// Fields name the values of csv, tsv or fields by their place,
	// where there is no header, or one to skip.
	Fields []string `json:"fields,omitempty"`
	// Skip is how many lines go unread before the header or the first
	// record.
	Skip int `json:"skip,omitempty"`
	// Rows is the field of a JSON object that holds the records, as
	// "items".
	Rows string `json:"rows,omitempty"`
	// Children is the field of a JSON record that holds the records
	// under it, for a tree; "children" when left out.
	Children string `json:"children,omitempty"`
	// Keep is how many records a followed command keeps, the latest;
	// 10000 when left out.
	Keep int `json:"keep,omitempty"`
}

// Data is what a source read last: the fields in the order first met,
// and the records.
type Data struct {
	Fields  []string
	Records []Record
	// Read is when it was read.
	Read time.Time
}

// Values are the records' values, each record's by field.
func (data Data) Values() []map[string]any {
	values := make([]map[string]any, len(data.Records))
	for index, record := range data.Records {
		values[index] = record.Values
	}
	return values
}

// keepDefault is how many records a followed command keeps.
const keepDefault = 10000

// lookEvery is how often a file is looked at, when Every doesn't say.
const lookEvery = time.Second

// Source reads records for the parts that show them. Make it with New
// and register it; it reads on its own after, and tells those watching
// on the window's loop.
type Source struct {
	options Options
	folder  fs.FS
	file    string
	words   []string
	every   time.Duration
	name    string

	data      Data
	problem   string
	watchers  []func(data Data)
	followers []func(records []Record)
	window    *pixframe.Window

	// due is when the file is looked at, or the command run, next.
	due      time.Time
	modified time.Time
	size     int64
	running  bool
	stop     context.CancelFunc
	// pending are what the command's goroutine read, for the loop.
	mutex   sync.Mutex
	pending []result
	now     func() time.Time
}

// result is what a run or a followed line gave.
type result struct {
	records []Record
	fields  []string
	// replace says the records are all there are, not more of them.
	replace bool
	err     error
	ended   bool
}

// New makes a source of what the options say; folder holds the files a
// relative path names, nil for the working folder's. It reads nothing
// until registered, or Read.
func New(options Options, folder fs.FS) (*Source, error) {
	source := &Source{options: options, folder: folder, now: time.Now}
	var problems []error
	switch {
	case options.File == "" && options.Command == "":
		problems = append(problems, errors.New("a file or a command: neither given"))
	case options.File != "" && options.Command != "":
		problems = append(problems, errors.New("a file or a command: both given"))
	case options.File != "":
		source.file = expand(options.File)
		source.name = path.Base(filepath.ToSlash(options.File))
		if options.Follow {
			problems = append(problems, errors.New("follow: a command is followed, not a file"))
		}
		if folder == nil || filepath.IsAbs(source.file) {
			source.folder = nil
		}
	default:
		words, err := shell.Split(options.Command)
		if err != nil {
			problems = append(problems, fmt.Errorf("command: %w", err))
		} else {
			source.words, source.name = words, filepath.Base(words[0])
		}
	}
	if options.Format != "" && !slices.Contains(Formats, options.Format) {
		problems = append(problems, fmt.Errorf("format: %q is none of %s", options.Format, strings.Join(Formats, ", ")))
	}
	if options.Every != "" {
		every, err := time.ParseDuration(options.Every)
		switch {
		case err != nil:
			problems = append(problems, fmt.Errorf("every: %w", err))
		case every < 100*time.Millisecond:
			problems = append(problems, fmt.Errorf("every: %s is too often", options.Every))
		case options.Follow:
			problems = append(problems, errors.New("every: a followed command isn't run again"))
		}
		source.every = every
	}
	if options.Skip < 0 || options.Keep < 0 {
		problems = append(problems, errors.New("skip and keep: none less than zero"))
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	return source, nil
}

// expand makes a leading ~ the home folder.
func expand(written string) string {
	if written == "~" || strings.HasPrefix(written, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(written, "~"))
		}
	}
	return written
}

// Name says what the source reads, as the user knows it: the file's
// name or the command's.
func (source *Source) Name() string { return source.name }

// Data is what the source read last.
func (source *Source) Data() Data { return source.data }

// Problem is what went wrong the last time it read, "" for nothing.
func (source *Source) Problem() string { return source.problem }

// Watch has watch told the data each time it is read, at once if it is
// read already.
func (source *Source) Watch(watch func(data Data)) {
	source.watchers = append(source.watchers, watch)
	if !source.data.Read.IsZero() {
		watch(source.data)
	}
}

// Follow has follow told the records each time some are read: all of
// them, for a source read whole, and only the new ones, for a followed
// command. It suits counting what arrives.
func (source *Source) Follow(follow func(records []Record)) {
	source.followers = append(source.followers, follow)
}

// Register reads, and has the window's loop read again as the options
// say, and tell what was read.
func (source *Source) Register(window *pixframe.Window) {
	source.window = window
	window.AddPoll(source.Poll)
	source.Refresh()
}

// Refresh reads again: the file now, the command in the background.
func (source *Source) Refresh() {
	if source.file != "" {
		source.readFile()
		return
	}
	source.start()
}

// Read reads now and waits, a command too: for a test, or a source with
// no window.
func (source *Source) Read() error {
	if source.file != "" {
		source.readFile()
	} else {
		source.apply(source.runOnce(context.Background()))
	}
	if source.problem != "" {
		return errors.New(source.problem)
	}
	return nil
}

// Poll takes in what a command read, and looks at the file, or runs the
// command again, when due.
func (source *Source) Poll() {
	source.mutex.Lock()
	pending := source.pending
	source.pending = nil
	source.mutex.Unlock()
	source.applyAll(pending)
	now := source.now()
	if source.due.IsZero() || now.Before(source.due) {
		return
	}
	switch {
	case source.file != "":
		source.due = now.Add(orDefault(source.every, lookEvery))
		if source.changed() {
			source.readFile()
		}
	case source.every > 0 && !source.running:
		source.start()
	}
}

func orDefault(value time.Duration, otherwise time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return otherwise
}

// changed says whether the file's time or size differs from when it was
// read.
func (source *Source) changed() bool {
	info, err := source.stat()
	if err != nil {
		return source.problem == ""
	}
	return !info.ModTime().Equal(source.modified) || info.Size() != source.size
}

func (source *Source) stat() (fs.FileInfo, error) {
	if source.folder != nil {
		return fs.Stat(source.folder, source.file)
	}
	return os.Stat(source.file)
}

// readFile reads the file whole.
func (source *Source) readFile() {
	source.due = source.now().Add(orDefault(source.every, lookEvery))
	info, err := source.stat()
	if err != nil {
		source.apply(result{err: fmt.Errorf("reading %s: %w", source.name, err)})
		return
	}
	source.modified, source.size = info.ModTime(), info.Size()
	var text []byte
	if source.folder != nil {
		text, err = fs.ReadFile(source.folder, source.file)
	} else {
		text, err = os.ReadFile(source.file)
	}
	if err != nil {
		source.apply(result{err: fmt.Errorf("reading %s: %w", source.name, err)})
		return
	}
	source.apply(source.parse(text))
}

// parse reads text whole into records.
func (source *Source) parse(text []byte) result {
	reading := newReader(source.options, formatOf(source.options.Format, source.file, text))
	records, err := reading.all(text)
	if err != nil {
		return result{err: fmt.Errorf("%s: %w", source.name, err)}
	}
	return result{records: records, fields: reading.seen, replace: true}
}

// start runs the command in the background, or follows it, unless it
// is running.
func (source *Source) start() {
	if source.running {
		return
	}
	source.running = true
	running, stop := context.WithCancel(context.Background())
	source.stop = stop
	if source.options.Follow {
		go source.follow(running)
		return
	}
	go func() {
		defer crash.Recover("source "+source.name, nil)
		ran := source.runOnce(running)
		ran.ended = true
		source.hand(ran)
	}()
}

// hand gives a result to the loop.
func (source *Source) hand(given result) {
	source.mutex.Lock()
	source.pending = append(source.pending, given)
	source.mutex.Unlock()
}

// runOnce runs the command to its end and reads its output.
func (source *Source) runOnce(running context.Context) result {
	command := exec.CommandContext(running, source.words[0], source.words[1:]...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return result{err: commandProblem(source.name, err, stderr.String())}
	}
	return source.parse(output)
}

// commandProblem says why a command failed: its last line of errors,
// when it wrote one.
func commandProblem(name string, err error, stderr string) error {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return fmt.Errorf("%s: %w: %s", name, err, last)
	}
	return fmt.Errorf("%s: %w", name, err)
}

// follow runs the command and reads its lines as they come, until it
// ends or the source closes.
func (source *Source) follow(running context.Context) {
	defer crash.Recover("source "+source.name, nil)
	command := exec.CommandContext(running, source.words[0], source.words[1:]...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.StdoutPipe()
	if err == nil {
		err = command.Start()
	}
	if err != nil {
		source.hand(result{err: fmt.Errorf("%s: %w", source.name, err), ended: true})
		return
	}
	format := source.options.Format
	if format == "" {
		format = "json"
	}
	reading := newReader(source.options, format)
	guess := source.options.Format == ""
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	first := true
	for scanner.Scan() {
		line := scanner.Text()
		if guess && first && strings.TrimSpace(line) != "" && reading.skip == 0 {
			// The first line tells JSON from lines: a header and a record
			// look alike, so columns need the format given.
			reading.format, first = "lines", false
			if trimmed := strings.TrimSpace(line); trimmed[0] == '{' || trimmed[0] == '[' {
				reading.format = "json"
			}
		}
		record, ok, err := reading.line(line)
		if err != nil {
			source.hand(result{err: fmt.Errorf("%s: %w", source.name, err)})
			continue
		}
		if ok {
			source.hand(result{records: []Record{record}, fields: slices.Clone(reading.seen)})
		}
	}
	err = command.Wait()
	if running.Err() != nil {
		return
	}
	if err != nil {
		source.hand(result{err: commandProblem(source.name, err, stderr.String()), ended: true})
		return
	}
	source.hand(result{err: fmt.Errorf("%s ended", source.name), ended: true})
}

// applyAll takes in results in order: the records a followed command
// wrote since the last tick are told as one.
func (source *Source) applyAll(results []result) {
	var added []Record
	var fields []string
	flush := func() {
		if len(added) > 0 {
			source.add(added, fields)
			added = nil
		}
	}
	for _, given := range results {
		if given.err == nil && !given.replace && !given.ended {
			added = append(added, given.records...)
			fields = given.fields
			continue
		}
		flush()
		source.apply(given)
	}
	flush()
}

// apply takes in a result: records all there are, or a problem.
func (source *Source) apply(given result) {
	if given.ended {
		source.running = false
		if source.every > 0 {
			source.due = source.now().Add(source.every)
		}
	}
	if given.err != nil {
		source.setProblem(given.err.Error())
		return
	}
	if !given.replace {
		return
	}
	source.setProblem("")
	source.data = Data{Fields: given.fields, Records: given.records, Read: source.now()}
	source.tell(given.records)
}

// add takes in records a followed command wrote, keeping the latest.
func (source *Source) add(records []Record, fields []string) {
	keep := source.options.Keep
	if keep == 0 {
		keep = keepDefault
	}
	all := append(source.data.Records, records...)
	if len(all) > keep {
		all = slices.Clone(all[len(all)-keep:])
	}
	source.data = Data{Fields: fields, Records: all, Read: source.now()}
	source.tell(records)
}

func (source *Source) tell(records []Record) {
	for _, watch := range source.watchers {
		watch(source.data)
	}
	for _, follow := range source.followers {
		follow(records)
	}
}

// setProblem keeps what went wrong, and says it when it is new.
func (source *Source) setProblem(problem string) {
	if problem != "" && problem != source.problem && source.window != nil {
		source.window.Notices.Notify(problem)
	}
	source.problem = problem
}

// Running says whether the command runs now.
func (source *Source) Running() bool { return source.running }

// Close stops the command.
func (source *Source) Close() {
	if source.stop != nil {
		source.stop()
	}
}

// Summary says what was read, and when, or what went wrong.
func (source *Source) Summary() string {
	if source.problem != "" {
		return source.problem
	}
	if source.data.Read.IsZero() {
		if source.running {
			return source.name + " · running"
		}
		return source.name
	}
	count := len(source.data.Records)
	noun := "records"
	if count == 1 {
		noun = "record"
	}
	return fmt.Sprintf("%s · %d %s · %s", source.name, count, noun, source.data.Read.Format(time.TimeOnly))
}

// Actions read again; a followed command that ended is run again.
func (source *Source) Actions() []pixframe.Action {
	name := "Read " + source.name + " again"
	if source.file == "" {
		name = "Run " + source.name + " again"
	}
	return []pixframe.Action{{Name: name, Run: source.Refresh}}
}
