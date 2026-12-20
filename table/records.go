package table

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Field is a column of records, values by field, as plain data: which
// field it shows, and what the column is.
type Field struct {
	// Field is the records' field the column shows.
	Field string `json:"field"`
	// Name heads the column; the field's when left out.
	Name string `json:"name,omitempty"`
	// Kind is what the column holds: "text", "integer", "decimal",
	// "float", "date", "time" or "id". Left out, it is told by the
	// values.
	Kind string `json:"kind,omitempty"`
	// Sum adds the column's numbers up in each group's header.
	Sum bool `json:"sum,omitempty"`
	// Link makes the cells links to things of that kind.
	Link string `json:"link,omitempty"`
	// Copy shows a copy icon in the cell under the mouse.
	Copy bool `json:"copy,omitempty"`
	// Tip says what the column is, while the mouse rests on its name.
	Tip string `json:"tip,omitempty"`
}

// guessFrom is how many records a column's kind is told from.
const guessFrom = 1000

// ColumnsOf are the columns of records: those given, or one a field, in
// the order given, their kinds told by the values where not given. The
// fields are the records' fields, each column's.
func ColumnsOf(given []Field, fields []string, records []map[string]any) ([]Column, []string, error) {
	if len(given) == 0 {
		for _, field := range fields {
			given = append(given, Field{Field: field})
		}
	}
	columns := make([]Column, len(given))
	shown := make([]string, len(given))
	for index, field := range given {
		if field.Field == "" {
			return nil, nil, fmt.Errorf("columns[%d]: field missing", index)
		}
		column := Column{Name: field.Name, Link: field.Link, Sum: field.Sum, Copy: field.Copy, Tip: field.Tip}
		if column.Name == "" {
			column.Name = field.Field
		}
		if field.Kind == "" {
			column.Kind = GuessKind(records, field.Field)
		} else if err := column.Kind.UnmarshalText([]byte(field.Kind)); err != nil {
			return nil, nil, fmt.Errorf("columns[%d]: %w", index, err)
		}
		columns[index], shown[index] = column, field.Field
	}
	return columns, shown, nil
}

// RowsOf are records as rows of columns, each showing its field.
func RowsOf(columns []Column, fields []string, records []map[string]any) []Row {
	rows := make([]Row, len(records))
	for index, record := range records {
		rows[index] = Row{Cells: CellsOf(columns, fields, record)}
	}
	return rows
}

// CellsOf is a record's cells, a column each.
func CellsOf(columns []Column, fields []string, record map[string]any) []Cell {
	cells := make([]Cell, len(columns))
	for index, column := range columns {
		cells[index] = CellOf(column.Kind, record[fields[index]])
	}
	return cells
}

// GuessKind tells a field's kind by its values: whole numbers, numbers,
// days, moments, or else text. Values missing or empty tell nothing.
func GuessKind(records []map[string]any, field string) Kind {
	whole, number, day, moment, found := true, true, true, true, false
	for index, record := range records {
		if index == guessFrom {
			break
		}
		value, ok := record[field]
		text := textOf(value)
		if !ok || value == nil || text == "" {
			continue
		}
		found = true
		if _, isBool := value.(bool); isBool {
			return Text
		}
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) {
			whole, number = false, false
		} else if strings.ContainsAny(text, ".eE") {
			whole = false
		}
		if _, err := time.Parse(time.DateOnly, text); err != nil {
			day = false
		}
		if _, ok := parseMoment(text); !ok {
			moment = false
		}
		if !whole && !number && !day && !moment {
			return Text
		}
	}
	switch {
	case !found:
		return Text
	case whole:
		return Integer
	case number:
		return Decimal
	case day:
		return Date
	case moment:
		return Time
	}
	return Text
}

// moments are the ways a moment is written that are read.
var moments = []string{time.RFC3339Nano, "2006-01-02T15:04:05", time.DateTime, "2006-01-02 15:04:05.999999999 -0700 MST"}

func parseMoment(text string) (time.Time, bool) {
	for _, layout := range moments {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// textOf is a value as text: a JSON value as JSON writes it.
func textOf(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(data)
}

// CellOf is a value as a cell of a kind: a number's text as it was
// written, with its value to sort and add by; a day's or a moment's
// with its time. A value that isn't of the kind is shown as text.
func CellOf(kind Kind, value any) Cell {
	text := textOf(value)
	cell := Cell{Text: text}
	switch {
	case text == "":
	case kind.numeric():
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			cell.Number = number
		}
	case kind == Date:
		if day, err := time.Parse(time.DateOnly, text); err == nil {
			cell.Time = day
		}
	case kind == Time:
		if moment, ok := parseMoment(text); ok {
			cell.Time = moment
		}
	}
	return cell
}

// ReplaceRows puts rows in place of the rows, as when their source is
// read again: unlike SetRows, the cursor and the scroll stay where they
// are, and a mark stays with a row whose first cell is the same.
func (table *Table) ReplaceRows(rows []Row) {
	marked := map[string]bool{}
	for index := range table.marked {
		if index < len(table.rows) && len(table.rows[index].Cells) > 0 {
			marked[table.rows[index].Cells[0].Text] = true
		}
	}
	cursor, top, only := table.cursor, table.top, table.onlyMarked
	table.SetRows(rows)
	for index, row := range rows {
		if len(row.Cells) > 0 && marked[row.Cells[0].Text] {
			table.marked[index] = true
		}
	}
	table.cursor, table.top, table.onlyMarked = cursor, top, only
	table.rebuild()
}
