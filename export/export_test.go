package export

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
)

var columns = []table.Column{
	{Name: "Name", Kind: table.Text},
	{Name: "Hours", Kind: table.Decimal},
	{Name: "Days", Kind: table.Integer},
	{Name: "Note", Kind: table.Text},
}

var rows = []table.Row{
	{Cells: []table.Cell{table.TextCell("Ada"), table.DecimalCell("10.50", 10.5), table.IntegerCell(3), table.TextCell(`a "quote", | and a pipe`)}},
	{Cells: []table.Cell{table.TextCell("Bo"), table.DecimalCell("", 0), table.IntegerCell(12), table.TextCell("two\nlines")}},
	{Cells: []table.Cell{table.TextCell("Æsa"), table.DecimalCell("1 234,50", 1234.5)}},
}

func TestWrite(t *testing.T) {
	tests := []struct {
		format Format
		places []int
		want   string
	}{
		{CSV, []int{0, 1}, "Name,Hours,Days,Note\n" +
			"Ada,10.50,3,\"a \"\"quote\"\", | and a pipe\"\n" +
			"Bo,,12,\"two\nlines\"\n"},
		{JSON, []int{0, 1, 2}, "[\n" +
			`  {"Name": "Ada", "Hours": 10.50, "Days": 3, "Note": "a \"quote\", | and a pipe"},` + "\n" +
			`  {"Name": "Bo", "Hours": null, "Days": 12, "Note": "two\nlines"},` + "\n" +
			`  {"Name": "Æsa", "Hours": 1234.5, "Days": null, "Note": ""}` + "\n" +
			"]\n"},
		{JSON, nil, "[]\n"},
		{Markdown, []int{1, 0}, "| Name | Hours | Days | Note |\n" +
			"| --- | ---: | ---: | --- |\n" +
			"| Bo |  | 12 | two lines |\n" +
			"| Ada | 10.50 | 3 | a \"quote\", \\| and a pipe |\n"},
		{Text, []int{0, 1, 2}, "" +
			"Name     Hours  Days  Note\n" +
			"----  --------  ----  -----------------------\n" +
			"Ada      10.50     3  a \"quote\", | and a pipe\n" +
			"Bo                12  two lines\n" +
			"Æsa   1 234,50\n"},
	}
	for _, test := range tests {
		t.Run(string(test.format), func(t *testing.T) {
			data, err := Write(test.format, columns, rows, test.places)
			require.NoError(t, err)
			assert.Equal(t, test.want, string(data))
		})
	}
	_, err := Write("YAML", columns, rows, nil)
	assert.Error(t, err)
}

func TestPath(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	dialog := &Dialog{Options: Options{Name: "sales", Directory: "/data"}}
	tests := []struct {
		format Format
		given  string
		want   string
	}{
		{CSV, "", "/data/sales.csv"},
		{Markdown, " march ", "/data/march.md"},
		{JSON, "march.out", "/data/march.out"},
		{Text, "/tmp/x", "/tmp/x.txt"},
		{CSV, "~/x", filepath.Join(home, "x.csv")},
	}
	for _, test := range tests {
		t.Run(test.given, func(t *testing.T) {
			assert.Equal(t, test.want, dialog.Path(test.format, test.given))
		})
	}
	assert.Equal(t, "export/x.csv", (&Dialog{}).Path(CSV, "export/x"), "no directory: where the app runs")
	assert.Equal(t, "export.csv", (&Dialog{}).Path(CSV, ""), "no name: export")
}

// recorder is a clipboard that keeps what was copied.
type recorder struct{ copies []string }

func (clipboard *recorder) Write(value string) error {
	clipboard.copies = append(clipboard.copies, value)
	return nil
}

func (clipboard *recorder) Read() (string, error) { return "", nil }

// testDialog is a dialog over a table of the rows above, its clipboard
// and its reports recorded.
func testDialog(t *testing.T) (*Dialog, *form.Modal, *table.Table, *[]string, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	clipboard := &recorder{}
	kit := widgets.Kit{Theme: &theme, Scale: 1, Clipboard: clipboard, Text: &face}
	source := table.New(kit, columns)
	source.SetRows(rows)
	modal := form.New(kit)
	var reports []string
	dialog := NewDialog(kit, modal, source, Options{
		Name:      "people",
		Directory: t.TempDir(),
		Done: func(message string, err error) {
			if err != nil {
				message = "error: " + err.Error()
			}
			reports = append(reports, message)
		},
	})
	return dialog, modal, source, &clipboard.copies, &reports
}

func TestDialog(t *testing.T) {
	dialog, modal, source, copied, reports := testDialog(t)
	dialog.Open()
	assert.Equal(t, "CSV", modal.Text(0))
	assert.Equal(t, allShown, modal.Text(1), "nothing marked: every row first")
	require.True(t, modal.Submit())
	assert.Equal(t, []string{"Copied 3 rows as CSV"}, *reports)
	require.Len(t, *copied, 1)

	source.Mark(1, true)
	dialog.Open()
	assert.Equal(t, marked, modal.Text(1), "marked rows first when there are some")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})        // past the columns
	modal.Key(ebiten.KeyArrowRight, pixframe.Modifiers{}) // to a file
	require.True(t, modal.Submit())
	path := filepath.Join(dialog.Options.Directory, "people.csv")
	assert.Equal(t, "Wrote 1 row as CSV to "+path, (*reports)[1])
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "Name,Hours,Days,Note\nBo,,12,\"two\nlines\"\n", string(data))

	dialog.Open()
	assert.Equal(t, file, modal.Text(3), "starts from the last answer")
}

func TestDialogStartsFromAGivenAnswer(t *testing.T) {
	dialog, modal, _, _, _ := testDialog(t)
	var answers []form.Values
	dialog.Options.Answered = func(values form.Values) { answers = append(answers, values) }
	dialog.SetLast(form.Values{"format": "JSON", "columns": form.JoinPicked("Name", "Days"), "to": file, "file": "kept"})
	dialog.Open()
	assert.Equal(t, "JSON", modal.Text(0))
	assert.Equal(t, form.JoinPicked("Name", "Days"), modal.Text(2))
	assert.Equal(t, file, modal.Text(3))
	assert.Equal(t, "kept", modal.Text(4))
	require.True(t, modal.Submit())
	require.Len(t, answers, 1)
	assert.Equal(t, "kept", answers[0]["file"])
	assert.Equal(t, answers[0], dialog.Last())
}

func TestDialogReportsAFileNotWritten(t *testing.T) {
	dialog, modal, _, _, reports := testDialog(t)
	dialog.Open()
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{}) // past the columns
	modal.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	blocker := filepath.Join(dialog.Options.Directory, "a file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))
	typeIn(modal, filepath.Join(blocker, "x")) // a folder that is a file
	require.True(t, modal.Submit())
	require.Len(t, *reports, 1)
	assert.Contains(t, (*reports)[0], "error: writing")
}

// typeIn types text into a form, as typed.
func typeIn(modal *form.Modal, text string) {
	for _, character := range text {
		modal.Typed(character)
	}
}

func TestWriteUsesTheOutText(t *testing.T) {
	hours := table.DecimalCell("1234.50", 1234.5)
	hours.Out = "***"
	masked := []table.Row{{Cells: []table.Cell{{Text: "Ada Lovelace", Out: "A** L*******"}, hours}}}
	for _, format := range []Format{CSV, JSON, Markdown, Text} {
		t.Run(string(format), func(t *testing.T) {
			data, err := Write(format, columns, masked, []int{0})
			require.NoError(t, err)
			assert.Contains(t, string(data), "A** L*******")
			assert.NotContains(t, string(data), "Lovelace")
			assert.Contains(t, string(data), "***", "a masked number")
			assert.NotContains(t, string(data), "1234", "a masked number")
		})
	}
}

func TestTheFileFieldBrowses(t *testing.T) {
	dialog, modal, _, _, reports := testDialog(t)
	dialog.Open()
	assert.Nil(t, dialog.browse(), "no files dialog: nothing to browse with")
	modal.Close()

	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	picker := files.New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	dialog.Options.Files = picker
	dialog.Open()
	for range 4 {
		modal.Key(ebiten.KeyTab, pixframe.Modifiers{}) // to the file
	}
	modal.Key(ebiten.KeyO, pixframe.Modifiers{Control: true})
	require.True(t, picker.IsOpen())
	assert.Equal(t, dialog.Options.Directory, picker.Folder(), "it starts in the directory")
	assert.Equal(t, "people", picker.Field())
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.False(t, picker.IsOpen())
	assert.Equal(t, filepath.Join(dialog.Options.Directory, "people"), modal.Text(4))

	modal.Key(ebiten.KeyArrowUp, pixframe.Modifiers{})
	modal.Key(ebiten.KeyArrowRight, pixframe.Modifiers{}) // to a file
	require.True(t, modal.Submit())
	assert.Equal(t, "Wrote 3 rows as CSV to "+filepath.Join(dialog.Options.Directory, "people.csv"), (*reports)[0])
}
