package crash

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolated is a test's own crash state, reports in a folder of its own.
func isolated(t *testing.T) (string, *bytes.Buffer) {
	folder := t.TempDir()
	var stderr bytes.Buffer
	t.Cleanup(Isolate(folder, &stderr))
	return folder, &stderr
}

// crashIn panics in a goroutine whose root recovers, and waits for it.
func crashIn(where string, value any, onCrash func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer Recover(where, onCrash)
		panic(value)
	}()
	<-done
}

func TestTheFirstCrashWritesTheReport(t *testing.T) {
	folder, stderr := isolated(t)
	SetContext("file", "notes.txt")
	AddSection("Build", func(writer io.Writer) error {
		_, err := fmt.Fprintln(writer, "commit abc123")
		return err
	})
	_, crashed := Last()
	require.False(t, crashed)

	told := false
	crashIn("loader", "the index ran out", func() { told = true })

	select {
	case <-Crashed():
	default:
		t.Fatal("the latch is tripped")
	}
	report, crashed := Last()
	require.True(t, crashed)
	assert.True(t, told, "what depends on the goroutine is told")
	assert.Equal(t, "loader", report.Where)
	assert.Equal(t, "the index ran out", report.Panic)
	require.Equal(t, folder, filepath.Dir(report.Path))
	written, err := os.ReadFile(report.Path)
	require.NoError(t, err)
	for _, part := range []string{"Where: loader", "Panic: the index ran out", "file: notes.txt", "Build\n-----\ncommit abc123", "The goroutine that panicked", "Every goroutine"} {
		assert.Contains(t, string(written), part)
	}
	assert.Empty(t, stderr.String())

	crashIn("saver", "a consequence", nil)
	again, _ := Last()
	assert.Equal(t, report, again, "only the first crash is reported")
	assert.Contains(t, stderr.String(), "panic after the crash, in the saver: a consequence")
}

func TestAReportWithNowhereToGo(t *testing.T) {
	_, stderr := isolated(t)
	SetDirectory("")
	crashIn("loader", errors.New("broken"), nil)
	report, _ := Last()
	assert.Empty(t, report.Path)
	assert.Equal(t, "broken", report.Panic, "an error's text")
	assert.Contains(t, stderr.String(), "Crash report")
	assert.Equal(t, "crashed in the loader (broken); the report is on stderr", (&Error{Report: report}).Error())
}

// sulky is an error that panics when asked what it is.
type sulky struct{}

func (sulky) Error() string { panic("no") }

func TestNothingTheAppGivesBreaksTheReport(t *testing.T) {
	_, _ = isolated(t)
	AddSection("Log", func(io.Writer) error { return errors.New("the log is locked") })
	AddSection("Build", func(io.Writer) error { panic("no build") })
	crashIn("loader", sulky{}, nil)
	report, crashed := Last()
	require.True(t, crashed)
	assert.Equal(t, "crash.sulky (describing it panicked too)", report.Panic)
	written, err := os.ReadFile(report.Path)
	require.NoError(t, err)
	assert.Contains(t, string(written), "(writing this failed: the log is locked)")
	assert.Contains(t, string(written), "(writing this panicked: no build)")
}

func TestTheNewestReportsAreKept(t *testing.T) {
	folder, _ := isolated(t)
	for index := range kept + 3 {
		require.NoError(t, os.WriteFile(filepath.Join(folder, fmt.Sprintf("crash-20260101-0000%02d-1.txt", index)), nil, 0o644))
	}
	prune(folder)
	reports, err := filepath.Glob(filepath.Join(folder, "crash-*.txt"))
	require.NoError(t, err)
	require.Len(t, reports, kept)
	assert.Equal(t, "crash-20260101-000003-1.txt", filepath.Base(reports[0]), "the oldest went")
}
