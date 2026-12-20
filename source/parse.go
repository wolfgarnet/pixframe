package source

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// Formats are the ways a source's text is read.
var Formats = []string{"json", "csv", "tsv", "fields", "lines"}

// Record is one thing a source read: its values by field, and for a
// tree the records under it.
type Record struct {
	Values   map[string]any
	Children []Record
}

// reader reads records out of text in one format: whole, or a line at a
// time as a followed command writes them.
type reader struct {
	format   string
	fields   []string
	skip     int
	rows     string
	children string
	// named says the fields are known: given, or read from the header.
	named bool
	// seen are the fields in the order they were first met.
	seen  []string
	known map[string]bool
}

func newReader(options Options, format string) *reader {
	children := options.Children
	if children == "" {
		children = "children"
	}
	return &reader{format: format, fields: options.Fields, named: len(options.Fields) > 0,
		skip: options.Skip, rows: options.Rows, children: children, known: map[string]bool{}}
}

// formatOf is the format a source's text is in: as given, by the file's
// extension, or by how it begins.
func formatOf(given string, path string, text []byte) string {
	if given != "" {
		return given
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json", ".jsonl", ".ndjson":
		return "json"
	case ".csv":
		return "csv"
	case ".tsv":
		return "tsv"
	}
	trimmed := bytes.TrimLeft(text, " \t\r\n")
	if len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{') {
		return "json"
	}
	first, _, _ := bytes.Cut(trimmed, []byte("\n"))
	switch {
	case bytes.Contains(first, []byte("\t")):
		return "tsv"
	case bytes.Contains(first, []byte(",")):
		return "csv"
	}
	return "fields"
}

// see notes the fields of a record, so they keep the order first met.
func (reading *reader) see(values map[string]any, ordered []string) {
	for _, field := range ordered {
		if _, ok := values[field]; ok && !reading.known[field] {
			reading.known[field] = true
			reading.seen = append(reading.seen, field)
		}
	}
}

// all reads text whole.
func (reading *reader) all(text []byte) ([]Record, error) {
	if reading.format == "json" {
		return reading.json(text)
	}
	var records []Record
	scanner := bufio.NewScanner(bytes.NewReader(text))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		record, ok, err := reading.line(scanner.Text())
		if err != nil {
			return nil, err
		}
		if ok {
			records = append(records, record)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading: %w", err)
	}
	return records, nil
}

// line reads one line: a header, a line skipped, or a record.
func (reading *reader) line(text string) (Record, bool, error) {
	if reading.skip > 0 {
		reading.skip--
		return Record{}, false, nil
	}
	text = strings.TrimRight(text, "\r")
	if strings.TrimSpace(text) == "" {
		return Record{}, false, nil
	}
	if reading.format == "json" {
		records, err := reading.json([]byte(text))
		if err != nil || len(records) == 0 {
			return Record{}, false, err
		}
		return records[0], true, nil
	}
	if reading.format == "lines" {
		values := map[string]any{"line": text}
		reading.see(values, []string{"line"})
		return Record{Values: values}, true, nil
	}
	words, err := reading.split(text)
	if err != nil {
		return Record{}, false, err
	}
	if !reading.named {
		reading.fields, reading.named = words, true
		return Record{}, false, nil
	}
	values := map[string]any{}
	for index, field := range reading.fields {
		if index < len(words) {
			values[field] = words[index]
		}
	}
	reading.see(values, reading.fields)
	return Record{Values: values}, true, nil
}

// split cuts a line into its values. Space-separated fields are as many
// as the names, the last taking the rest of the line, so a command's
// last column may hold spaces.
func (reading *reader) split(text string) ([]string, error) {
	switch reading.format {
	case "csv", "tsv":
		parser := csv.NewReader(strings.NewReader(text))
		if reading.format == "tsv" {
			parser.Comma = '\t'
		}
		parser.FieldsPerRecord = -1
		parser.LazyQuotes = true
		words, err := parser.Read()
		if err != nil {
			return nil, fmt.Errorf("reading %q: %w", text, err)
		}
		return words, nil
	case "fields":
		if !reading.named {
			return strings.Fields(text), nil
		}
		var words []string
		rest := strings.TrimSpace(text)
		for len(words) < len(reading.fields)-1 && rest != "" {
			word, after, _ := strings.Cut(rest, " ")
			words = append(words, word)
			rest = strings.TrimLeft(after, " \t")
		}
		if rest != "" {
			words = append(words, rest)
		}
		return words, nil
	}
	return nil, fmt.Errorf("%q is no format: one of %s", reading.format, strings.Join(Formats, ", "))
}

// json reads JSON values one after another: an object is a record, an
// array holds records, and an object with the Rows field holds them
// there.
func (reading *reader) json(text []byte) ([]Record, error) {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()
	var records []Record
	for {
		value, err := decode(decoder)
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading JSON: %w", err)
		}
		records = append(records, reading.records(value)...)
	}
}

// Object is a JSON object as read: its fields in the order written.
type Object struct {
	Fields []string
	Values map[string]any
}

// MarshalJSON writes the object with its fields in their order.
func (object *Object) MarshalJSON() ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	for index, field := range object.Fields {
		if index > 0 {
			buffer.WriteByte(',')
		}
		name, err := json.Marshal(field)
		if err != nil {
			return nil, fmt.Errorf("writing %s: %w", field, err)
		}
		value, err := json.Marshal(object.Values[field])
		if err != nil {
			return nil, fmt.Errorf("writing %s: %w", field, err)
		}
		buffer.Write(name)
		buffer.WriteByte(':')
		buffer.Write(value)
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

// decode reads one JSON value: an object as an *Object, an array as
// []any, a number as json.Number.
func decode(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return token, nil
	}
	switch delimiter {
	case '{':
		object := &Object{Values: map[string]any{}}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			field, _ := key.(string)
			value, err := decode(decoder)
			if err != nil {
				return nil, err
			}
			if _, twice := object.Values[field]; !twice {
				object.Fields = append(object.Fields, field)
			}
			object.Values[field] = value
		}
		_, err = decoder.Token()
		return object, err
	case '[':
		var items []any
		for decoder.More() {
			value, err := decode(decoder)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		_, err = decoder.Token()
		return items, err
	}
	return nil, fmt.Errorf("%v out of place", delimiter)
}

// records are the records a JSON value holds.
func (reading *reader) records(value any) []Record {
	switch typed := value.(type) {
	case []any:
		var records []Record
		for _, item := range typed {
			records = append(records, reading.records(item)...)
		}
		return records
	case *Object:
		if reading.rows != "" {
			if inner, ok := typed.Values[reading.rows]; ok {
				return reading.records(inner)
			}
		}
		return []Record{reading.record(typed)}
	}
	return nil
}

// record is a JSON object as a record: its children apart, the rest
// its values.
func (reading *reader) record(object *Object) Record {
	record := Record{Values: map[string]any{}}
	var fields []string
	for _, field := range object.Fields {
		value := object.Values[field]
		if field == reading.children {
			if items, ok := value.([]any); ok {
				for _, item := range items {
					if inner, ok := item.(*Object); ok {
						record.Children = append(record.Children, reading.record(inner))
					}
				}
				continue
			}
		}
		record.Values[field] = value
		fields = append(fields, field)
	}
	reading.see(record.Values, fields)
	return record
}
