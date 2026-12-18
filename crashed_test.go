package pixframe

import (
	"bytes"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/crash"
)

func TestTheCrashScreen(t *testing.T) {
	var stderr bytes.Buffer
	t.Cleanup(crash.Isolate(t.TempDir(), &stderr))
	tests := []struct {
		name  string
		crash func(window *Window)
		where string
	}{
		{name: "in the update", where: "window's update", crash: func(window *Window) {
			window.OnUpdate = func(bool) { panic("the app's update") }
			require.NoError(t, window.Update(), "a crash isn't the end of the run")
		}},
		{name: "in the drawing", where: "window's drawing", crash: func(window *Window) {
			window.OnDraw = func(*ebiten.Image) { panic("the app's drawing") }
			window.Draw(ebiten.NewImage(200, 100))
		}},
		{name: "in another goroutine", where: "loader", crash: func(*Window) {
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer crash.Recover("loader", nil)
				panic("the loader's")
			}()
			<-done
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(crash.Isolate(t.TempDir(), &stderr))
			window := &Window{Scale: 1}
			window.SetTitle("Notes")
			window.GuardCrashes()
			require.NoError(t, window.Update())
			assert.False(t, window.Crashed())

			test.crash(window)
			require.NoError(t, window.Update())
			require.True(t, window.Crashed(), "the crash screen is up")
			lines := window.CrashLines()
			assert.Equal(t, "Notes crashed, and can't go on.", lines[0])
			assert.Contains(t, lines[2], "In the "+test.where+": ")
			assert.Contains(t, lines[4], "The report is in ")
			window.Draw(ebiten.NewImage(400, 300))

			require.NoError(t, window.leaveCrash(false), "it waits")
			err := window.leaveCrash(true)
			var crashed *crash.Error
			require.ErrorAs(t, err, &crashed, "the run ends saying it crashed")
			assert.Equal(t, test.where, crashed.Report.Where)
		})
	}
}

func TestUnguardedAPanicStaysOne(t *testing.T) {
	window := Window{OnUpdate: func(bool) { panic("the app's") }}
	assert.PanicsWithValue(t, "the app's", func() { _ = window.Update() })
}

func TestWrapColumns(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		columns int
		lines   []string
	}{
		{name: "fits", line: "short line", columns: 20, lines: []string{"short line"}},
		{name: "at spaces", line: "one two three four", columns: 9, lines: []string{"one two", "three", "four"}},
		{name: "a long word", line: "/a/very/long/path end", columns: 8, lines: []string{"/a/very/", "long/pat", "h end"}},
		{name: "empty", line: "", columns: 8, lines: []string{""}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.lines, wrapColumns(test.line, test.columns))
		})
	}
}
