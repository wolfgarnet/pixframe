package sheet

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/textedit"
	"github.com/wolfgarnet/pixframe/widgets"
)

var (
	timeType     = reflect.TypeFor[time.Time]()
	durationType = reflect.TypeFor[time.Duration]()
	colourType   = reflect.TypeFor[color.Color]()
	nrgbaType    = reflect.TypeFor[color.NRGBA]()
)

// errOutOfRange is a number too large or too small for its field.
var errOutOfRange = errors.New("out of range")

// From makes a sheet of a struct's exported fields, given by pointer, and
// writes each value committed back into its field, so the app's data is
// what the sheet shows. A field's type gives its row's kind:
//
//   - string: Text, or Choice with choices;
//   - the integers: Integer; the floats: Decimal; either Slider by tag;
//   - bool: Toggle; time.Time: Date; time.Duration: Duration;
//   - color.Color or color.NRGBA: Colour;
//   - []string with choices: Checklist;
//   - a struct: Group, of its fields; a slice of structs: List of them.
//
// A row's name is its field's, so a path reads "Contact.Phone" or
// "Markets.0.City". A tag says the rest, its label first, then options:
//
//	`sheet:"Opens at,hint=09:00,min=0,max=100,step=5,slider,choices=EUR|DKK,fallback=1h,kind=decimal,item=Market,open,required,readonly" desc:"What it is for"`
//
// kind makes a string field checked as another kind: integer, decimal,
// date, id, duration or colour; so it can be empty, as a row that
// inherits is. With a fallback, a number's, a duration's or a date's
// zero reads as not set. item names a list's items: "Market · North",
// from each item's first string field. sheet:"-" leaves a field out; one
// without a label is labelled from its name: "OpensAt" reads "Opens at".
// A type it can't show is an error naming its field.
func From(kit widgets.Kit, pointer any) (*Sheet, error) {
	value := reflect.ValueOf(pointer)
	if value.Kind() != reflect.Pointer || value.Elem().Kind() != reflect.Struct {
		return nil, fmt.Errorf("sheet: from %T: not a pointer to a struct", pointer)
	}
	rows, err := structRows(value.Elem(), "")
	if err != nil {
		return nil, err
	}
	sheet := New(kit, rows)
	sheet.bound = value.Elem()
	return sheet, nil
}

// Reload reads a struct's fields again, after the app changed them, as
// Set does: a row keeps what it is judged against, so it is marked when
// it differs from what was saved, and rows that weren't there are
// modified. Folds, the row marked and a find are kept.
func (sheet *Sheet) Reload() error {
	if !sheet.bound.IsValid() {
		return nil
	}
	rows, err := structRows(sheet.bound, "")
	if err != nil {
		return err
	}
	type kept struct {
		baseline string
		known    bool
		open     bool
	}
	before := map[string]kept{}
	walk(sheet.roots, func(each *entry) {
		before[each.path] = kept{each.baseline, each.known, each.open}
	})
	marked, query := sheet.Marked(), sheet.Query()
	sheet.SetRows(rows)
	walk(sheet.roots, func(each *entry) {
		was, ok := before[each.path]
		if !ok {
			each.known = false
			return
		}
		each.baseline, each.known = was.baseline, was.known
		if each.folds() {
			each.open = was.open
		}
	})
	sheet.query = textedit.New(query)
	sheet.flatten()
	if marked != "" {
		sheet.markRow(slices.Index(sheet.Shown(), marked))
	}
	return nil
}

// tag is what a field's sheet tag says.
type tag struct {
	label    string
	options  map[string]string
	omitted  bool
	hasLabel bool
}

func parseTag(field reflect.StructField) tag {
	text, found := field.Tag.Lookup("sheet")
	if text == "-" {
		return tag{omitted: true}
	}
	parsed := tag{options: map[string]string{}}
	if !found {
		return parsed
	}
	parts := strings.Split(text, ",")
	parsed.label = strings.TrimSpace(parts[0])
	parsed.hasLabel = parsed.label != ""
	for _, part := range parts[1:] {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		parsed.options[key] = value
	}
	return parsed
}

func (parsed tag) has(key string) bool {
	_, ok := parsed.options[key]
	return ok
}

// structRows are a struct's exported fields as rows, under a path.
func structRows(value reflect.Value, path string) ([]Row, error) {
	var rows []Row
	kind := value.Type()
	for index := range kind.NumField() {
		field := kind.Field(index)
		if !field.IsExported() {
			continue
		}
		parsed := parseTag(field)
		if parsed.omitted {
			continue
		}
		row, err := fieldRow(field, parsed, value.Field(index), joinPath(path, field.Name))
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func joinPath(path string, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// fieldRow is a field as a row, its value read from it.
func fieldRow(field reflect.StructField, parsed tag, value reflect.Value, path string) (Row, error) {
	row := Row{Name: field.Name, Label: parsed.label, Description: field.Tag.Get("desc"),
		Hint: parsed.options["hint"], Fallback: parsed.options["fallback"],
		Required: parsed.has("required"), ReadOnly: parsed.has("readonly"), Open: parsed.has("open")}
	if !parsed.hasLabel {
		row.Label = labelOf(field.Name)
	}
	if choices := parsed.options["choices"]; choices != "" {
		row.Choices = strings.Split(choices, "|")
	}
	for key, target := range map[string]*float64{"min": &row.Min, "max": &row.Max, "step": &row.Step} {
		if text, ok := parsed.options[key]; ok {
			number, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return Row{}, fmt.Errorf("sheet: field %s: %s=%q: %w", path, key, text, err)
			}
			*target = number
		}
	}
	kind, err := kindOf(field.Type, parsed, row)
	if err != nil {
		return Row{}, fmt.Errorf("sheet: field %s: %w", path, err)
	}
	row.Kind = kind
	switch kind {
	case Group:
		rows, err := structRows(value, path)
		if err != nil {
			return Row{}, err
		}
		row.Rows = rows
		return row, nil
	case List:
		zero := reflect.New(field.Type.Elem()).Elem()
		template, err := structRows(zero, path+".0")
		if err != nil {
			return Row{}, err
		}
		row.Template = template
		for index := range value.Len() {
			items, err := structRows(value.Index(index), path+"."+strconv.Itoa(index))
			if err != nil {
				return Row{}, err
			}
			row.Rows = append(row.Rows, Row{Kind: Group, Rows: items})
		}
		row.ItemLabel = itemLabel(template, parsed.options["item"])
		return row, nil
	}
	row.Value = read(value, row)
	fieldType := field.Type
	own := row.Check
	row.Check = func(text string) string {
		// Out of bounds says so, before the field's own limits.
		if number, err := strconv.ParseFloat(text, 64); err == nil && row.bounded() && (number < row.Min || number > row.Max) {
			return row.boundsText()
		}
		// What the field can't hold is wrong, as a number too large for it.
		if err := write(reflect.New(fieldType).Elem(), text, row); err != nil {
			return "Too large or small for it"
		}
		if own != nil {
			return own(text)
		}
		return ""
	}
	return row, nil
}

// kindOf is the row kind of a field's type, and its tag.
func kindOf(fieldType reflect.Type, parsed tag, row Row) (Kind, error) {
	slider := parsed.has("slider")
	switch {
	case fieldType == timeType:
		return Date, nil
	case fieldType == durationType:
		return Duration, nil
	case fieldType == colourType || fieldType == nrgbaType:
		return Colour, nil
	}
	switch fieldType.Kind() {
	case reflect.String:
		if kind, ok := parsed.options["kind"]; ok {
			kinds := map[string]Kind{"text": Text, "integer": Integer, "decimal": Decimal, "date": Date, "id": ID,
				"duration": Duration, "colour": Colour, "slider": Slider}
			named, known := kinds[kind]
			if !known {
				return 0, fmt.Errorf("kind=%q is none a sheet knows", kind)
			}
			return named, nil
		}
		if len(row.Choices) > 0 {
			return Choice, nil
		}
		return Text, nil
	case reflect.Bool:
		return Toggle, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if slider {
			return Slider, nil
		}
		return Integer, nil
	case reflect.Float32, reflect.Float64:
		if slider {
			return Slider, nil
		}
		return Decimal, nil
	case reflect.Struct:
		return Group, nil
	case reflect.Slice:
		switch {
		case fieldType.Elem().Kind() == reflect.Struct && fieldType.Elem() != timeType:
			return List, nil
		case fieldType.Elem().Kind() == reflect.String && len(row.Choices) > 0:
			return Checklist, nil
		}
	}
	return 0, fmt.Errorf("%s is no type a sheet shows", fieldType)
}

// itemLabel names an item from its first text row, after a noun when one
// is given: "Market · North".
func itemLabel(template []Row, noun string) func(item form.Values) string {
	first := slices.IndexFunc(template, func(row Row) bool { return row.Kind == Text || row.Kind == Choice })
	return func(item form.Values) string {
		value := ""
		if first >= 0 {
			value = item[template[first].Name]
		}
		switch {
		case value == "":
			return ""
		case noun == "":
			return value
		}
		return noun + " · " + value
	}
}

// labelOf labels a field from its name: "OpensAt" reads "Opens at", and a
// word in capitals keeps them: "VATRate" reads "VAT rate".
func labelOf(name string) string {
	runes := []rune(name)
	var words []string
	start := 0
	for index := 1; index < len(runes); index++ {
		upper := unicode.IsUpper(runes[index])
		afterLower := !unicode.IsUpper(runes[index-1])
		beforeLower := index+1 < len(runes) && unicode.IsLower(runes[index+1])
		if upper && (afterLower || beforeLower) {
			words = append(words, string(runes[start:index]))
			start = index
		}
	}
	words = append(words, string(runes[start:]))
	for index, word := range words {
		if index > 0 && !(len(word) > 1 && strings.ToUpper(word) == word) {
			words[index] = strings.ToLower(word)
		}
	}
	return strings.Join(words, " ")
}

// unsetZero says whether a field's zero reads as not set: it has a
// fallback.
func unsetZero(row Row) bool { return row.Fallback != "" }

// read is a field's value as a row's text.
func read(value reflect.Value, row Row) string {
	switch {
	case value.Type() == timeType:
		day := value.Interface().(time.Time)
		if day.IsZero() {
			return ""
		}
		return day.Format(time.DateOnly)
	case value.Type() == durationType:
		duration := time.Duration(value.Int())
		if duration == 0 && unsetZero(row) {
			return ""
		}
		return duration.String()
	case value.Type() == colourType:
		if value.IsNil() {
			return ""
		}
		return look.Format(value.Interface().(color.Color))
	case value.Type() == nrgbaType:
		return look.Format(value.Interface().(color.NRGBA))
	}
	switch value.Kind() {
	case reflect.String:
		return value.String()
	case reflect.Bool:
		if value.Bool() {
			return Yes
		}
		return No
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if value.Int() == 0 && unsetZero(row) {
			return ""
		}
		return strconv.FormatInt(value.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if value.Uint() == 0 && unsetZero(row) {
			return ""
		}
		return strconv.FormatUint(value.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		if value.Float() == 0 && unsetZero(row) {
			return ""
		}
		if row.Kind == Slider {
			return row.formatNumber(value.Float())
		}
		return strconv.FormatFloat(value.Float(), 'f', -1, 64)
	case reflect.Slice:
		var picked []string
		for index := range value.Len() {
			picked = append(picked, value.Index(index).String())
		}
		return form.JoinPicked(picked...)
	}
	return ""
}

// write puts a row's text in a field; "" is the field's zero.
func write(value reflect.Value, text string, row Row) error {
	if text == "" {
		value.SetZero()
		return nil
	}
	switch {
	case value.Type() == timeType:
		day, err := time.Parse(time.DateOnly, text)
		if err != nil {
			return fmt.Errorf("date: %w", err)
		}
		value.Set(reflect.ValueOf(day))
		return nil
	case value.Type() == durationType:
		duration, err := time.ParseDuration(text)
		if err != nil {
			return fmt.Errorf("duration: %w", err)
		}
		value.SetInt(int64(duration))
		return nil
	case value.Type() == colourType || value.Type() == nrgbaType:
		colour, err := look.ParseColour(text)
		if err != nil {
			return fmt.Errorf("colour: %w", err)
		}
		value.Set(reflect.ValueOf(colour))
		return nil
	}
	switch value.Kind() {
	case reflect.String:
		value.SetString(text)
	case reflect.Bool:
		value.SetBool(text == Yes)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fmt.Errorf("integer: %w", err)
		}
		whole := int64(math.Round(number))
		if value.OverflowInt(whole) {
			return errOutOfRange
		}
		value.SetInt(whole)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fmt.Errorf("integer: %w", err)
		}
		if number < 0 || value.OverflowUint(uint64(math.Round(number))) {
			return errOutOfRange
		}
		value.SetUint(uint64(math.Round(number)))
	case reflect.Float32, reflect.Float64:
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fmt.Errorf("decimal: %w", err)
		}
		if value.OverflowFloat(number) {
			return errOutOfRange
		}
		value.SetFloat(number)
	case reflect.Slice:
		picked := form.Values{"": text}.Picked("")
		list := reflect.MakeSlice(value.Type(), len(picked), len(picked))
		for index, each := range picked {
			list.Index(index).SetString(each)
		}
		value.Set(list)
	}
	return nil
}

// fieldAt is the field of a path in the struct the sheet is bound to, or
// an invalid value.
func (sheet *Sheet) fieldAt(path string) reflect.Value {
	value := sheet.bound
	for _, name := range strings.Split(path, ".") {
		switch value.Kind() {
		case reflect.Struct:
			value = value.FieldByName(name)
		case reflect.Slice:
			index, err := strconv.Atoi(name)
			if err != nil || index < 0 || index >= value.Len() {
				return reflect.Value{}
			}
			value = value.Index(index)
		default:
			return reflect.Value{}
		}
		if !value.IsValid() {
			return value
		}
	}
	return value
}

// writeBack writes a row's value into its field, when the sheet is bound
// to a struct.
func (sheet *Sheet) writeBack(each *entry) {
	if !sheet.bound.IsValid() || each.folds() {
		return
	}
	if field := sheet.fieldAt(each.path); field.IsValid() && field.CanSet() {
		// The value was checked against the field's type when typed.
		_ = write(field, each.Value, each.Row)
	}
}

// writeItems makes a list's slice hold its items again, after one was
// added or removed: a new one zero, its rows' values written in.
func (sheet *Sheet) writeItems(list *entry, removed int) {
	if !sheet.bound.IsValid() {
		return
	}
	slice := sheet.fieldAt(list.path)
	if !slice.IsValid() || slice.Kind() != reflect.Slice {
		return
	}
	if removed >= 0 && removed < slice.Len() {
		kept := reflect.MakeSlice(slice.Type(), 0, slice.Len()-1)
		kept = reflect.AppendSlice(kept, slice.Slice(0, removed))
		kept = reflect.AppendSlice(kept, slice.Slice(removed+1, slice.Len()))
		slice.Set(kept)
		return
	}
	for slice.Len() < len(list.children) {
		slice.Set(reflect.Append(slice, reflect.New(slice.Type().Elem()).Elem()))
		walk(list.children[slice.Len()-1].children, sheet.writeBack)
	}
}

// Inherit makes a row stand over a lower layer, or no longer with nil:
// while empty it shows the value inherited, and from where. Use it when
// the lower layer changes, or for a sheet made From a struct.
func (sheet *Sheet) Inherit(path string, inherited *Inherited) {
	if found := sheet.lookup(path); found != nil && !found.folds() {
		found.Inherits = inherited
	}
}
