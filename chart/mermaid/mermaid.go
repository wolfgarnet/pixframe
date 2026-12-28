// Package mermaid reads a Mermaid pie or xychart into a chart: a pie's
// slices, and an xychart's axes, bars and lines. Styling and config are
// read and left out, so a chart that has them still draws, in the
// theme's colours. Other kinds of diagram are an error that names them.
package mermaid

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/wolfgarnet/pixframe/chart"
)

// ErrNotChart is a diagram of another kind than a pie or an xychart.
var ErrNotChart = errors.New("not a chart")

var (
	kindPattern   = regexp.MustCompile(`^([A-Za-z][A-Za-z-]*)`)
	piePattern    = regexp.MustCompile(`^pie(?:\s+(showData))?(?:\s+title\s+(.*))?$`)
	xyPattern     = regexp.MustCompile(`^(?:xychart|xychart-beta)(?:\s+(horizontal|vertical))?$`)
	slicePattern  = regexp.MustCompile(`^"([^"]*)"\s*:\s*(\S+)$`)
	rangePattern  = regexp.MustCompile(`^(.*?)\s*(\S+)\s*-->\s*(\S+)$`)
	seriesPattern = regexp.MustCompile(`^(bar|line)\s*(?:"([^"]*)")?\s*\[(.*)\]$`)
	listPattern   = regexp.MustCompile(`^(.*?)\s*\[(.*)\]$`)
)

// ignored are the statements read and left out.
var ignored = []string{"accTitle", "accDescr"}

// Parse reads a Mermaid pie or xychart. An error names the line and
// what is wrong with it; a diagram of another kind is ErrNotChart.
func Parse(source string) (chart.Chart, error) {
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	number := 0
	// next is the next statement and its line's number; false past the
	// end. Comments, blank lines, front matter and descriptions in
	// braces are skipped.
	next := func() (string, bool) {
		for number < len(lines) {
			line := strings.TrimSpace(lines[number])
			number++
			switch {
			case line == "" || strings.HasPrefix(line, "%%"):
				continue
			case line == "---" && number == 1:
				for number < len(lines) && strings.TrimSpace(lines[number]) != "---" {
					number++
				}
				number++
				continue
			case strings.HasPrefix(line, "accDescr") && strings.HasSuffix(line, "{"):
				for number < len(lines) && !strings.Contains(lines[number], "}") {
					number++
				}
				number++
				continue
			case ignoredStatement(line):
				continue
			}
			return line, true
		}
		return "", false
	}
	header, found := next()
	if !found {
		return chart.Chart{}, errors.New("an empty diagram: it starts with pie or xychart")
	}
	if match := piePattern.FindStringSubmatch(header); match != nil {
		reader := &pieReader{showData: match[1] != "", chart: chart.Chart{Kind: chart.Pie, Title: unquote(match[2])}}
		return reader.read(next, func() int { return number })
	}
	if match := xyPattern.FindStringSubmatch(header); match != nil {
		reader := &xyReader{chart: chart.Chart{Horizontal: match[1] == "horizontal"}}
		return reader.read(next, func() int { return number })
	}
	if kind := kindPattern.FindString(header); kind != "" {
		return chart.Chart{}, fmt.Errorf("line %d: a %s: %w", number, kind, ErrNotChart)
	}
	return chart.Chart{}, fmt.Errorf("line %d: expected pie or xychart, found %q", number, header)
}

// ignoredStatement says a statement is one read and left out.
func ignoredStatement(statement string) bool {
	word := kindPattern.FindString(statement)
	for _, known := range ignored {
		if word == known {
			return true
		}
	}
	return false
}

// pieReader reads a pie's statements after its header.
type pieReader struct {
	showData bool
	chart    chart.Chart
}

func (reader *pieReader) read(next func() (string, bool), line func() int) (chart.Chart, error) {
	for {
		statement, found := next()
		if !found {
			break
		}
		if title, ok := titleOf(statement); ok {
			reader.chart.Title = title
			continue
		}
		match := slicePattern.FindStringSubmatch(statement)
		if match == nil {
			return chart.Chart{}, fmt.Errorf("line %d: expected \"label\" : value, found %q", line(), statement)
		}
		value, err := strconv.ParseFloat(match[2], 64)
		if err != nil {
			return chart.Chart{}, fmt.Errorf("line %d: %q is not a number", line(), match[2])
		}
		if value < 0 {
			return chart.Chart{}, fmt.Errorf("line %d: a slice of %s, below zero", line(), match[2])
		}
		name := match[1]
		if reader.showData {
			// As Mermaid writes it, after the name.
			name += " [" + chart.FormatValue(value) + "]"
		}
		reader.chart.Series = append(reader.chart.Series, chart.Series{
			Name: name, Points: []chart.Point{{Label: match[1], Y: value}},
		})
	}
	if len(reader.chart.Series) == 0 {
		return chart.Chart{}, errors.New("a pie with no slices")
	}
	return reader.chart, nil
}

// xyReader reads an xychart's statements after its header.
type xyReader struct {
	chart chart.Chart
	// categories are the x-axis' names; numbers, when set instead, its
	// least and most.
	categories []string
	numbers    *chart.Range
	// series are the bars and lines, and each one's values.
	series []xySeries
}

type xySeries struct {
	line   bool
	name   string
	values []float64
	at     int
}

func (reader *xyReader) read(next func() (string, bool), line func() int) (chart.Chart, error) {
	for {
		statement, found := next()
		if !found {
			break
		}
		if err := reader.statement(statement, line()); err != nil {
			return chart.Chart{}, fmt.Errorf("line %d: %w", line(), err)
		}
	}
	return reader.build()
}

func (reader *xyReader) statement(statement string, line int) error {
	if title, ok := titleOf(statement); ok {
		reader.chart.Title = title
		return nil
	}
	word := kindPattern.FindString(statement)
	rest := strings.TrimSpace(strings.TrimPrefix(statement, word))
	switch word {
	case "x-axis":
		if match := listPattern.FindStringSubmatch(rest); match != nil {
			reader.chart.XLabel = unquote(match[1])
			reader.categories = splitList(match[2])
			return nil
		}
		title, least, most, err := rangeOf(rest)
		if err != nil {
			return fmt.Errorf("x-axis: %w", err)
		}
		reader.chart.XLabel = title
		if least != nil {
			reader.numbers = &chart.Range{Least: *least, Most: *most}
		}
		return nil
	case "y-axis":
		title, least, most, err := rangeOf(rest)
		if err != nil {
			return fmt.Errorf("y-axis: %w", err)
		}
		reader.chart.YLabel = title
		if least != nil {
			reader.chart.YRange = &chart.Range{Least: *least, Most: *most}
		}
		return nil
	case "bar", "line":
		match := seriesPattern.FindStringSubmatch(statement)
		if match == nil {
			return fmt.Errorf("expected %s [values], found %q", word, statement)
		}
		var values []float64
		for _, text := range splitList(match[3]) {
			value, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return fmt.Errorf("%q is not a number", text)
			}
			values = append(values, value)
		}
		reader.series = append(reader.series, xySeries{line: word == "line", name: match[2], values: values, at: line})
		return nil
	}
	return fmt.Errorf("expected title, x-axis, y-axis, bar or line, found %q", statement)
}

// build makes the chart: bars with lines over them, or lines alone.
func (reader *xyReader) build() (chart.Chart, error) {
	if len(reader.series) == 0 {
		return chart.Chart{}, errors.New("an xychart with no bar or line")
	}
	result := reader.chart
	result.Kind = chart.Lines
	longest := 0
	counts := map[bool]int{}
	for _, series := range reader.series {
		if !series.line {
			result.Kind = chart.Bars
		}
		longest = max(longest, len(series.values))
		counts[series.line]++
	}
	numbered := map[bool]int{}
	for _, series := range reader.series {
		name := series.name
		numbered[series.line]++
		if name == "" {
			// Unnamed: by what it is, numbered among its kind when there
			// are several.
			name = "Bar"
			if series.line {
				name = "Line"
			}
			if counts[series.line] > 1 {
				name += " " + strconv.Itoa(numbered[series.line])
			}
		}
		want, against := longest, "the longest"
		if reader.categories != nil {
			want, against = len(reader.categories), "the x-axis"
		}
		if len(series.values) != want {
			return chart.Chart{}, fmt.Errorf("line %d: %s has %d values, %s %d", series.at, name, len(series.values), against, want)
		}
		points := make([]chart.Point, len(series.values))
		for index, value := range series.values {
			points[index] = reader.place(index, len(series.values))
			points[index].Y = value
		}
		result.Series = append(result.Series, chart.Series{Name: name, Points: points, Line: series.line && result.Kind == chart.Bars})
	}
	if reader.numbers != nil {
		result.X = chart.Numbers
	}
	return result, nil
}

// place is where a series' value at index falls along X: its category,
// its number spread evenly over the axis' range, or its count from one.
func (reader *xyReader) place(index int, count int) chart.Point {
	switch {
	case reader.numbers != nil:
		step := 0.0
		if count > 1 {
			step = (reader.numbers.Most - reader.numbers.Least) / float64(count-1)
		}
		return chart.Point{X: reader.numbers.Least + float64(index)*step}
	case reader.categories != nil:
		return chart.Point{Label: reader.categories[index]}
	}
	return chart.Point{Label: strconv.Itoa(index + 1)}
}

// titleOf reads a title statement: its text, quoted or not.
func titleOf(statement string) (string, bool) {
	if statement != "title" && !strings.HasPrefix(statement, "title ") {
		return "", false
	}
	return unquote(strings.TrimPrefix(statement, "title")), true
}

// rangeOf reads an axis' title and its range, least --> most; the range
// nil when not given.
func rangeOf(text string) (string, *float64, *float64, error) {
	match := rangePattern.FindStringSubmatch(text)
	if match == nil {
		return unquote(text), nil, nil, nil
	}
	least, err := strconv.ParseFloat(match[2], 64)
	if err != nil {
		return "", nil, nil, fmt.Errorf("%q is not a number", match[2])
	}
	most, err := strconv.ParseFloat(match[3], 64)
	if err != nil {
		return "", nil, nil, fmt.Errorf("%q is not a number", match[3])
	}
	if most <= least {
		return "", nil, nil, fmt.Errorf("the range %s --> %s runs backwards", match[2], match[3])
	}
	return unquote(match[1]), &least, &most, nil
}

// splitList splits a list's items on commas outside quotes, each item
// trimmed and unquoted.
func splitList(text string) []string {
	var items []string
	var current strings.Builder
	quoted := false
	for _, character := range text {
		switch {
		case character == '"':
			quoted = !quoted
			current.WriteRune(character)
		case character == ',' && !quoted:
			items = append(items, unquote(current.String()))
			current.Reset()
		default:
			current.WriteRune(character)
		}
	}
	if last := strings.TrimSpace(current.String()); last != "" || len(items) > 0 {
		items = append(items, unquote(last))
	}
	return items
}

// unquote trims a text and the quotes round it.
func unquote(text string) string {
	text = strings.TrimSpace(text)
	if len(text) >= 2 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`) {
		return text[1 : len(text)-1]
	}
	return text
}
