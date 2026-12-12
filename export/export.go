// Package export writes a table's rows as JSON, CSV, Markdown or text, to
// a file or the clipboard. It works on the table's model, the rows in the
// order shown, so an app needs no code of its own to export.
package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/goreview/coreframe/table"
)

// Format is a way to write rows.
type Format string

const (
	JSON     Format = "JSON"
	CSV      Format = "CSV"
	Markdown Format = "Markdown"
	Text     Format = "Text"
)

// Formats are every format, in the order offered.
var Formats = []Format{CSV, JSON, Markdown, Text}

// Extension is a format's file extension, with its dot.
func (format Format) Extension() string {
	switch format {
	case JSON:
		return ".json"
	case CSV:
		return ".csv"
	case Markdown:
		return ".md"
	}
	return ".txt"
}

// Rows are the places in the table's rows to export: the marked ones,
// or with marked false or none marked, every row shown. Both in the order
// shown.
func Rows(source *table.Table, marked bool) []int {
	if marked {
		if rows := source.Marked(); len(rows) > 0 {
			return rows
		}
	}
	return source.Shown()
}

// Write writes rows of a table, by their places, in a format.
func Write(format Format, columns []table.Column, rows []table.Row, places []int) ([]byte, error) {
	every := make([]int, len(columns))
	for index := range every {
		every[index] = index
	}
	return WriteColumns(format, columns, rows, places, every)
}

// WriteColumns writes rows of a table, by their places, in a format, with
// only the columns picked, by their places, in the order given.
func WriteColumns(format Format, columns []table.Column, rows []table.Row, places []int, picked []int) ([]byte, error) {
	written := make([]table.Column, 0, len(picked))
	for _, column := range picked {
		written = append(written, columns[column])
	}
	columns = written
	// Every format writes a cell's Text: what it is exported as, here.
	cells := func(place int, index int) table.Cell {
		column := picked[index]
		if column < len(rows[place].Cells) {
			cell := rows[place].Cells[column]
			cell.Text = cell.OutText()
			return cell
		}
		return table.Cell{}
	}
	switch format {
	case JSON:
		return writeJSON(columns, places, cells)
	case CSV:
		return writeCSV(columns, places, cells)
	case Markdown:
		return writeMarkdown(columns, places, cells), nil
	case Text:
		return writeText(columns, places, cells), nil
	}
	return nil, fmt.Errorf("exporting as %q: no such format", format)
}

// writeJSON writes a list of objects, their keys the column names in the
// columns' order. Numbers are numbers, written as shown, so a decimal
// keeps its digits; an empty number is null; the rest are strings.
func writeJSON(columns []table.Column, places []int, cells func(int, int) table.Cell) ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("[")
	for number, place := range places {
		if number > 0 {
			out.WriteString(",")
		}
		out.WriteString("\n  {")
		for index, column := range columns {
			if index > 0 {
				out.WriteString(", ")
			}
			key, err := json.Marshal(column.Name)
			if err != nil {
				return nil, fmt.Errorf("writing the name of %s: %w", column.Name, err)
			}
			out.Write(key)
			out.WriteString(": ")
			value, err := jsonValue(column, cells(place, index))
			if err != nil {
				return nil, fmt.Errorf("writing %s: %w", column.Name, err)
			}
			out.Write(value)
		}
		out.WriteString("}")
	}
	if len(places) > 0 {
		out.WriteString("\n")
	}
	out.WriteString("]\n")
	return out.Bytes(), nil
}

func jsonValue(column table.Column, cell table.Cell) ([]byte, error) {
	if cell.Out != "" {
		// Exported as Out, which hides the value: a string, never the number.
		return json.Marshal(cell.Text)
	}
	switch column.Kind {
	case table.Integer, table.Decimal, table.Float:
		shown := strings.TrimSpace(cell.Text)
		if shown == "" {
			return []byte("null"), nil
		}
		if json.Valid([]byte(shown)) && !strings.ContainsAny(shown, `"[{tfn`) {
			return []byte(shown), nil
		}
		// Not a JSON number as shown, as "1 234,50": the value instead.
		return json.Marshal(cell.Number)
	}
	return json.Marshal(cell.Text)
}

// writeCSV writes a header of the names, then a line per row.
func writeCSV(columns []table.Column, places []int, cells func(int, int) table.Cell) ([]byte, error) {
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	var names []string
	for _, column := range columns {
		names = append(names, column.Name)
	}
	if err := writer.Write(names); err != nil {
		return nil, fmt.Errorf("writing the header: %w", err)
	}
	for _, place := range places {
		var line []string
		for index := range columns {
			line = append(line, cells(place, index).Text)
		}
		if err := writer.Write(line); err != nil {
			return nil, fmt.Errorf("writing a row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("writing CSV: %w", err)
	}
	return out.Bytes(), nil
}

// writeMarkdown writes a table in Markdown's pipe syntax, numbers aligned
// right.
func writeMarkdown(columns []table.Column, places []int, cells func(int, int) table.Cell) []byte {
	var out bytes.Buffer
	escape := strings.NewReplacer("|", `\|`, "\r\n", " ", "\n", " ")
	out.WriteString("|")
	for _, column := range columns {
		out.WriteString(" " + escape.Replace(column.Name) + " |")
	}
	out.WriteString("\n|")
	for _, column := range columns {
		if numeric(column.Kind) {
			out.WriteString(" ---: |")
		} else {
			out.WriteString(" --- |")
		}
	}
	out.WriteString("\n")
	for _, place := range places {
		out.WriteString("|")
		for index := range columns {
			out.WriteString(" " + escape.Replace(cells(place, index).Text) + " |")
		}
		out.WriteString("\n")
	}
	return out.Bytes()
}

// writeText writes the table as it looks: the names, a rule, and the rows
// in columns as wide as their widest text, numbers aligned right.
func writeText(columns []table.Column, places []int, cells func(int, int) table.Cell) []byte {
	flatten := strings.NewReplacer("\r\n", " ", "\n", " ", "\t", " ")
	widths := make([]int, len(columns))
	for index, column := range columns {
		widths[index] = utf8.RuneCountInString(column.Name)
		for _, place := range places {
			widths[index] = max(widths[index], utf8.RuneCountInString(flatten.Replace(cells(place, index).Text)))
		}
	}
	var out bytes.Buffer
	line := func(values []string) {
		var parts []string
		for index, value := range values {
			padding := strings.Repeat(" ", widths[index]-utf8.RuneCountInString(value))
			if numeric(columns[index].Kind) {
				parts = append(parts, padding+value)
			} else {
				parts = append(parts, value+padding)
			}
		}
		out.WriteString(strings.TrimRight(strings.Join(parts, "  "), " ") + "\n")
	}
	var names, rules []string
	for index, column := range columns {
		names = append(names, column.Name)
		rules = append(rules, strings.Repeat("-", widths[index]))
	}
	line(names)
	line(rules)
	for _, place := range places {
		var values []string
		for index := range columns {
			values = append(values, flatten.Replace(cells(place, index).Text))
		}
		line(values)
	}
	return out.Bytes()
}

func numeric(kind table.Kind) bool {
	return kind == table.Integer || kind == table.Decimal || kind == table.Float
}
