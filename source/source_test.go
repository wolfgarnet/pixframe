package source

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// read reads text in a format, as a file of that name would be.
func read(t *testing.T, name string, text string, options Options) Data {
	t.Helper()
	options.File = name
	source, err := New(options, fstest.MapFS{name: {Data: []byte(text)}})
	require.NoError(t, err)
	require.NoError(t, source.Read())
	return source.Data()
}

func TestFormats(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		text    string
		options Options
		fields  []string
		first   map[string]any
		count   int
	}{
		{name: "csv", file: "a.csv", text: "fruit,kilos\napple,2.5\n\"pear, green\",1\n",
			fields: []string{"fruit", "kilos"}, first: map[string]any{"fruit": "apple", "kilos": "2.5"}, count: 2},
		{name: "tsv", file: "a.tsv", text: "fruit\tkilos\napple\t2.5\n",
			fields: []string{"fruit", "kilos"}, first: map[string]any{"fruit": "apple", "kilos": "2.5"}, count: 1},
		{name: "fields, the last taking the rest", file: "ps", text: "  PID USER  COMMAND\n    1 root  init splash\n",
			fields: []string{"PID", "USER", "COMMAND"}, first: map[string]any{"PID": "1", "USER": "root", "COMMAND": "init splash"}, count: 1},
		{name: "fields named, a header skipped", file: "df", text: "Filesystem Mounted on\n/dev/a /media/my disk\n",
			options: Options{Fields: []string{"device", "place"}, Skip: 1},
			fields:  []string{"device", "place"}, first: map[string]any{"device": "/dev/a", "place": "/media/my disk"}, count: 1},
		{name: "a JSON array, its fields in order", file: "a.json", text: `[{"z": 1, "a": "x"}, {"b": true}]`,
			fields: []string{"z", "a", "b"}, first: map[string]any{"z": jsonNumber("1"), "a": "x"}, count: 2},
		{name: "JSON a line", file: "events", text: "{\"kind\": \"start\"}\n{\"kind\": \"stop\"}\n",
			fields: []string{"kind"}, first: map[string]any{"kind": "start"}, count: 2},
		{name: "JSON rows in a field", file: "a.json", text: `{"total": 1, "items": [{"id": "a"}]}`,
			options: Options{Rows: "items"}, fields: []string{"id"}, first: map[string]any{"id": "a"}, count: 1},
		{name: "lines", file: "log", text: "one\n\ntwo\n", options: Options{Format: "lines"},
			fields: []string{"line"}, first: map[string]any{"line": "one"}, count: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := read(t, test.file, test.text, test.options)
			assert.Equal(t, test.fields, data.Fields)
			require.Len(t, data.Records, test.count)
			assert.Equal(t, test.first, data.Records[0].Values)
		})
	}
}

func TestATree(t *testing.T) {
	data := read(t, "tree.json", `[{"name": "etc", "children": [{"name": "hosts", "size": 10}]}, {"name": "README", "size": 40}]`, Options{})
	assert.Equal(t, []string{"name", "size"}, data.Fields)
	require.Len(t, data.Records, 2)
	require.Len(t, data.Records[0].Children, 1)
	assert.Equal(t, "hosts", data.Records[0].Children[0].Values["name"])
	nested := read(t, "a.json", `[{"name": "a", "tags": {"x": 1, "a": [2]}}]`, Options{})
	assert.Equal(t, `{"x":1,"a":[2]}`, written(t, nested.Records[0].Values["tags"]))
}

func TestOptionsChecked(t *testing.T) {
	tests := []struct {
		options Options
		problem string
	}{
		{Options{}, "neither given"},
		{Options{File: "a", Command: "b"}, "both given"},
		{Options{File: "a", Follow: true}, "a command is followed"},
		{Options{Command: "ls 'x"}, "command"},
		{Options{Command: "ls", Format: "xml"}, `"xml" is none of`},
		{Options{Command: "ls", Every: "often"}, "every"},
		{Options{Command: "ls", Every: "1ms"}, "too often"},
		{Options{Command: "ls", Every: "1s", Follow: true}, "isn't run again"},
	}
	for _, test := range tests {
		t.Run(test.problem, func(t *testing.T) {
			_, err := New(test.options, nil)
			assert.ErrorContains(t, err, test.problem)
		})
	}
}

func TestAFileReadAgainWhenChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sales.csv")
	require.NoError(t, os.WriteFile(path, []byte("day,sold\n1,4\n"), 0o644))
	source, err := New(Options{File: path}, fstest.MapFS{})
	require.NoError(t, err)
	clock := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	source.now = func() time.Time { return clock }
	var told []int
	source.Watch(func(data Data) { told = append(told, len(data.Records)) })
	source.Refresh()
	assert.Equal(t, []int{1}, told)
	assert.Equal(t, "sales.csv · 1 record · 09:00:00", source.Summary())

	require.NoError(t, os.WriteFile(path, []byte("day,sold\n1,4\n2,6\n"), 0o644))
	source.Poll()
	assert.Equal(t, []int{1}, told, "not looked at before a second has passed")
	clock = clock.Add(time.Second)
	source.Poll()
	assert.Equal(t, []int{1, 2}, told)
	clock = clock.Add(time.Second)
	source.Poll()
	assert.Equal(t, []int{1, 2}, told, "not read again unchanged")

	require.NoError(t, os.Remove(path))
	clock = clock.Add(time.Second)
	source.Poll()
	assert.Contains(t, source.Summary(), "reading sales.csv")
	assert.Len(t, source.Data().Records, 2, "what was read stays")

	late := 0
	source.Watch(func(Data) { late++ })
	assert.Equal(t, 1, late, "told at once what was read")
}

// wait polls until done says so, or a while has passed.
func wait(t *testing.T, source *Source, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		source.Poll()
		if done() {
			return
		}
	}
	t.Fatal("waited too long")
}

func TestACommandRun(t *testing.T) {
	source, err := New(Options{Command: `printf 'name,size\na,1\nb,2\n'`, Every: "100ms"}, nil)
	require.NoError(t, err)
	runs := 0
	source.Follow(func(records []Record) {
		runs++
		assert.Len(t, records, 2, "all of them, each run")
	})
	source.Refresh()
	assert.True(t, source.Running())
	wait(t, source, func() bool { return runs >= 2 })
	assert.Equal(t, []string{"name", "size"}, source.Data().Fields)
	assert.Equal(t, "Run printf again", source.Actions()[0].Name)
	source.Close()

	failing, err := New(Options{Command: "ls /no/such/folder"}, nil)
	require.NoError(t, err)
	assert.ErrorContains(t, failing.Read(), "ls: exit status")
	assert.Contains(t, failing.Summary(), "No such file")
}

func TestACommandFollowed(t *testing.T) {
	source, err := New(Options{Command: `sh -c 'echo "{\"n\": 1}"; echo "{\"n\": 2}"; sleep 5'`, Follow: true, Keep: 1}, nil)
	require.NoError(t, err)
	var arrived []Record
	source.Follow(func(records []Record) { arrived = append(arrived, records...) })
	source.Refresh()
	wait(t, source, func() bool { return len(arrived) == 2 })
	assert.Len(t, source.Data().Records, 1, "the latest kept")
	assert.Equal(t, jsonNumber("2"), source.Data().Records[0].Values["n"])
	source.Close()

	ending, err := New(Options{Command: "echo done", Follow: true}, nil)
	require.NoError(t, err)
	ending.Refresh()
	wait(t, ending, func() bool { return !ending.Running() })
	assert.Equal(t, "echo ended", ending.Problem())
	assert.Equal(t, []map[string]any{{"line": "done"}}, ending.Data().Values(), "a line not JSON is a line")
}
