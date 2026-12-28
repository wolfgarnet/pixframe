package mermaid

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func TestPie(t *testing.T) {
	tests := []struct {
		name   string
		source string
		title  string
		names  []string
		values []float64
	}{
		{"title on the header", "pie title Pets adopted\n  \"Dogs\" : 386\n  \"Cats\" : 85.5\n", "Pets adopted", []string{"Dogs", "Cats"}, []float64{386, 85.5}},
		{"title on its own line", "pie\n  title \"Key elements\"\n  \"Calcium\" : 42\n  \"Iron\" : 0", "Key elements", []string{"Calcium", "Iron"}, []float64{42, 0}},
		{"showData", "pie showData title Pets\n\"Dogs\" : 386\n\"Rats\" : 15", "Pets", []string{"Dogs [386]", "Rats [15]"}, []float64{386, 15}},
		{"comments, config and descriptions left out", "%%{init: {'theme': 'forest'}}%%\npie\n%% a comment\naccTitle: Pets\naccDescr {\n  many lines\n}\n\"Dogs\" : 1\n\n\"Cats\" : 2", "", []string{"Dogs", "Cats"}, []float64{1, 2}},
		{"front matter left out", "---\nconfig:\n  pie:\n    textPosition: 0.5\n---\npie\n\"A\" : 1", "", []string{"A"}, []float64{1}},
		{"Windows line ends", "pie\r\n\"A\" : 1\r\n\"B\" : 2\r\n", "", []string{"A", "B"}, []float64{1, 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := Parse(test.source)
			require.NoError(t, err)
			assert.Equal(t, chart.Pie, parsed.Kind)
			assert.Equal(t, test.title, parsed.Title)
			require.Len(t, parsed.Series, len(test.names))
			for index, series := range parsed.Series {
				assert.Equal(t, test.names[index], series.Name)
				require.Len(t, series.Points, 1, "a slice a series")
				assert.Equal(t, test.values[index], series.Points[0].Y)
			}
		})
	}
}

func TestXYChart(t *testing.T) {
	t.Run("categories, a fixed range, bars and a line", func(t *testing.T) {
		parsed, err := Parse(`xychart-beta
    title "Sales Revenue"
    x-axis "Month" [jan, feb, "mar end"]
    y-axis "Revenue (in $)" 4000 --> 11000
    bar [5000, 6000, 7500]
    line [5000, 6000, 7500]`)
		require.NoError(t, err)
		assert.Equal(t, chart.Bars, parsed.Kind)
		assert.Equal(t, "Sales Revenue", parsed.Title)
		assert.Equal(t, "Month", parsed.XLabel)
		assert.Equal(t, "Revenue (in $)", parsed.YLabel)
		assert.Equal(t, &chart.Range{Least: 4000, Most: 11000}, parsed.YRange)
		assert.Equal(t, chart.Categories, parsed.X)
		require.Len(t, parsed.Series, 2)
		bars, line := parsed.Series[0], parsed.Series[1]
		assert.Equal(t, "Bar", bars.Name)
		assert.False(t, bars.Line)
		assert.Equal(t, "Line", line.Name)
		assert.True(t, line.Line, "a line over the bars")
		assert.Equal(t, []chart.Point{{Label: "jan", Y: 5000}, {Label: "feb", Y: 6000}, {Label: "mar end", Y: 7500}}, bars.Points)
	})
	t.Run("lines alone, named, on a number axis", func(t *testing.T) {
		parsed, err := Parse("xychart\n  title Speed\n  x-axis 0 --> 10\n  y-axis Kilometres\n  line \"Car\" [1, 2, 3]\n  line \"Bike\" [3, 2, 1]")
		require.NoError(t, err)
		assert.Equal(t, chart.Lines, parsed.Kind)
		assert.Equal(t, "Speed", parsed.Title)
		assert.Equal(t, "Kilometres", parsed.YLabel)
		assert.Nil(t, parsed.YRange)
		assert.Equal(t, chart.Numbers, parsed.X)
		require.Len(t, parsed.Series, 2)
		assert.Equal(t, "Car", parsed.Series[0].Name)
		assert.False(t, parsed.Series[0].Line, "a lines chart's series are lines anyway")
		assert.Equal(t, []chart.Point{{X: 0, Y: 1}, {X: 5, Y: 2}, {X: 10, Y: 3}}, parsed.Series[0].Points)
	})
	t.Run("horizontal, no x-axis, several unnamed bars", func(t *testing.T) {
		parsed, err := Parse("xychart-beta horizontal\n  bar [1, 2]\n  bar [3, 4]\n  line [2, 3]")
		require.NoError(t, err)
		assert.True(t, parsed.Horizontal)
		assert.Equal(t, []string{"Bar 1", "Bar 2", "Line"}, []string{parsed.Series[0].Name, parsed.Series[1].Name, parsed.Series[2].Name})
		assert.Equal(t, []chart.Point{{Label: "1", Y: 1}, {Label: "2", Y: 2}}, parsed.Series[0].Points, "counted from one")
	})
	t.Run("a y-axis range with no title", func(t *testing.T) {
		parsed, err := Parse("xychart\n  y-axis 0-->100\n  bar [50]")
		require.NoError(t, err)
		assert.Empty(t, parsed.YLabel)
		assert.Equal(t, &chart.Range{Least: 0, Most: 100}, parsed.YRange)
	})
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		wanted string
	}{
		{"empty", "  \n%% nothing\n", "an empty diagram"},
		{"no header", "\"A\" : 1", `expected pie or xychart, found "\"A\" : 1"`},
		{"a slice not a number", "pie\n\"A\" : many", `line 2: "many" is not a number`},
		{"a slice below zero", "pie\n\"A\" : 1\n\"B\" : -2", "line 3: a slice of -2, below zero"},
		{"a slice unquoted", "pie\nA : 1", `line 2: expected "label" : value`},
		{"a pie with no slices", "pie title Nothing", "a pie with no slices"},
		{"an xychart with nothing", "xychart-beta\n  title Empty", "an xychart with no bar or line"},
		{"a value not a number", "xychart\n  bar [1, two]", `line 2: "two" is not a number`},
		{"a backward range", "xychart\n  y-axis 10 --> 1\n  bar [1]", "line 2: y-axis: the range 10 --> 1 runs backwards"},
		{"an unknown statement", "xychart\n  legend on", "line 2: expected title, x-axis, y-axis, bar or line"},
		{"values unlike the x-axis", "xychart\n  x-axis [a, b]\n  bar [1, 2]\n  line [1]", "line 4: Line has 1 values, the x-axis 2"},
		{"values unlike the longest", "xychart\n  bar \"Sales\" [1, 2, 3]\n  bar [1]", "line 3: Bar 2 has 1 values, the longest 3"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Parse(test.source)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.wanted)
			assert.NotErrorIs(t, err, ErrNotChart)
		})
	}
}

func TestOtherKinds(t *testing.T) {
	for _, source := range []string{"flowchart LR\n  A --> B", "sequenceDiagram\n  A->>B: hi", "%% first\ngantt\n  title Plan"} {
		_, err := Parse(source)
		assert.ErrorIs(t, err, ErrNotChart, source)
	}
	_, err := Parse("gantt")
	assert.EqualError(t, err, "line 1: a gantt: not a chart")
}

// The charts parsed are drawn by the chart, each to its numbers.
func TestDrawn(t *testing.T) {
	plain, err := fonts.Face(0, 14)
	require.NoError(t, err)
	face := text.Face(plain)
	screen := ebiten.NewImage(640, 400)
	for _, source := range []string{
		"pie showData title Pets\n\"Dogs\" : 386\n\"Cats\" : 85\n\"Rats\" : 15",
		"xychart-beta\n  x-axis [jan, feb, mar]\n  y-axis 4000 --> 11000\n  bar [5000, 6000, 12000]\n  line [3000, 6000, 7500]",
		"xychart-beta horizontal\n  bar [1, 2]\n  line [2, 3]",
		"xychart\n  x-axis 1 --> 10\n  line [1, 4, 2, 8]",
		"xychart\n  x-axis 1 --> 10\n  bar [1, 4, 2, 8]",
	} {
		parsed, err := Parse(source)
		require.NoError(t, err, source)
		view := chart.New(widgets.Kit{Theme: &look.Dark, Scale: 1, Text: &face})
		view.Still = true
		view.SetLocation(stdimage.Rect(0, 0, 640, 400))
		view.SetChart(parsed)
		view.Render(screen)
		view.ShowTable(true)
		assert.NotEmpty(t, view.Table().Rows(), source)
	}
}
