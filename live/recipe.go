package live

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
)

// RecipeKind is the live graph's kind's name in a recipe.
const RecipeKind = "github.com/wolfgarnet/pixframe/live"

// kindNames are the kinds as a recipe writes them, in Kind's order.
var kindNames = []string{"lines", "area", "bars"}

// String is the kind's name.
func (kind Kind) String() string {
	if kind >= 0 && int(kind) < len(kindNames) {
		return kindNames[kind]
	}
	return fmt.Sprintf("kind %d", int(kind))
}

// MarshalText writes the kind by name.
func (kind Kind) MarshalText() ([]byte, error) { return []byte(kind.String()), nil }

// UnmarshalText reads a kind by name: "lines", "area" or "bars".
func (kind *Kind) UnmarshalText(text []byte) error {
	index := slices.Index(kindNames, string(text))
	if index < 0 {
		return fmt.Errorf("live: %q is no kind of graph: one of %s", string(text), strings.Join(kindNames, ", "))
	}
	*kind = Kind(index)
	return nil
}

// RecipeOptions say what a live graph counts of a source's records, as
// they arrive: each record once, or the numbers of its fields.
type RecipeOptions struct {
	// Source is the id of the source whose records are counted: best a
	// followed command, or one run again now and then.
	Source string `json:"source"`
	// Series is the field whose value names the series a record counts
	// in; one series, the source's, when left out.
	Series string `json:"series,omitempty"`
	// Values are fields whose numbers are added up, a series each,
	// rather than the records counted.
	Values []string `json:"values,omitempty"`
	// Kind is how it is drawn: "lines", "area" or "bars".
	Kind Kind `json:"kind,omitzero"`
	// Span is how much time shows across: "5m", "1h"; an hour when
	// left out.
	Span string `json:"span,omitempty"`
	// Bucket is the finest stretch of time counted: a second when left
	// out.
	Bucket string `json:"bucket,omitempty"`
	// Keep is how far back the counts go: a day when left out.
	Keep string `json:"keep,omitempty"`
	// Title says what is counted.
	Title string `json:"title,omitempty"`
}

// Sourced is a live graph of a source's records.
type Sourced struct {
	View    *View
	Counts  *Counts
	source  *source.Source
	options RecipeOptions
}

// durations reads the options' durations: those left out are zero.
func durations(options RecipeOptions) (span time.Duration, bucket time.Duration, keep time.Duration, err error) {
	var problems []error
	read := func(name string, text string) time.Duration {
		if text == "" {
			return 0
		}
		value, err := time.ParseDuration(text)
		if err == nil && value <= 0 {
			err = errors.New("not more than zero")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
		}
		return value
	}
	span, bucket, keep = read("span", options.Span), read("bucket", options.Bucket), read("keep", options.Keep)
	if keep == 0 {
		keep = 24 * time.Hour
	}
	return span, bucket, keep, errors.Join(problems...)
}

// Recipe is the live graph's kind: its options are RecipeOptions, as
// JSON; the source comes before it in the recipe.
func Recipe() recipe.Kind {
	return recipe.KindOf(RecipeKind,
		func() RecipeOptions { return RecipeOptions{} },
		func(app *recipe.App, options RecipeOptions) (recipe.Part, error) {
			from, err := source.Find(app, options.Source)
			if err != nil {
				return nil, err
			}
			span, bucket, keep, err := durations(options)
			if err != nil {
				return nil, err
			}
			counts := NewCounts(CountsOptions{Bucket: bucket, Keep: keep})
			for _, field := range options.Values {
				counts.Declare(field, nil)
			}
			shown := &Sourced{Counts: counts, source: from, options: options,
				View: New(app.Kit, counts, Options{Span: span, Kind: options.Kind, Title: options.Title})}
			from.Follow(shown.count)
			return shown, nil
		})
}

// SourcedOf is the live graph a recipe's part is, false for a part of
// another kind.
func SourcedOf(made recipe.Part) (*Sourced, bool) {
	shown, ok := made.(*Sourced)
	return shown, ok
}

// count counts records as they arrive.
func (shown *Sourced) count(records []source.Record) {
	now := shown.Counts.Now()
	for _, record := range records {
		if len(shown.options.Values) > 0 {
			for _, field := range shown.options.Values {
				if amount, ok := number(record.Values[field]); ok {
					shown.Counts.RecordN(field, now, amount)
				}
			}
			continue
		}
		name := shown.source.Name()
		if shown.options.Series != "" {
			if value := fmt.Sprint(record.Values[shown.options.Series]); record.Values[shown.options.Series] != nil {
				name = value
			}
		}
		shown.Counts.Record(name, now)
	}
}

// number is a value as a number, when it is one.
func number(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case fmt.Stringer:
		parsed, err := strconv.ParseFloat(typed.String(), 64)
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed, err == nil
	}
	return 0, false
}

func (shown *Sourced) Widget() widget.PreferredSizeLocateableWidget { return shown.View }

// Register registers the graph.
func (shown *Sourced) Register(window *pixframe.Window) { shown.View.Register(window) }

// Actions: the graph's keys are its own.
func (shown *Sourced) Actions() []pixframe.Action { return nil }

// Summary says what is counted, or what went wrong.
func (shown *Sourced) Summary() string {
	if problem := shown.source.Problem(); problem != "" {
		return problem
	}
	return shown.source.Summary()
}
