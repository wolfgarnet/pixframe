package sheet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/atomicfile"
	"github.com/wolfgarnet/pixframe/recipe"
)

// RecipeKind is the settings' kind's name in a recipe.
const RecipeKind = "github.com/wolfgarnet/pixframe/sheet"

// FileOptions say which settings a sheet edits, and the file they are
// kept in.
type FileOptions struct {
	// File is the JSON file the settings are kept in: an object of each
	// row's value by its path ("contact.phone"), a toggle's as true or
	// false and a number's as a number. A leading ~ is the home folder;
	// one not there yet is made when saved.
	File string `json:"file"`
	// Rows are the settings as the sheet shows them; their values are
	// what they are until the file says otherwise. Lists aren't kept.
	Rows []Row `json:"rows"`
}

// Settings are a sheet's rows kept in a JSON file: read when made, saved
// whole, reverted, and asked about before quitting while changed.
type Settings struct {
	*Sheet
	path   string
	rows   []Row
	window *pixframe.Window
}

// NewSettings makes a sheet of rows and reads their values from the file
// at path; one not there leaves them as they are. path is the system's:
// see recipe.Path for a recipe's.
func NewSettings(sheet *Sheet, path string, rows []Row) (*Settings, error) {
	var problems []error
	walkRows(rows, "", func(where string, row Row) {
		if row.Kind == List {
			problems = append(problems, fmt.Errorf("rows: %s is a list, and lists aren't kept", where))
		}
	})
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	settings := &Settings{Sheet: sheet, path: path, rows: rows}
	if err := settings.read(); err != nil {
		return nil, err
	}
	return settings, nil
}

// walkRows visits rows and the rows of their groups, with their paths.
func walkRows(rows []Row, prefix string, visit func(path string, row Row)) {
	for _, row := range rows {
		path := prefix + row.Name
		visit(path, row)
		if row.Kind == Group {
			walkRows(row.Rows, path+".", visit)
		}
	}
}

// read puts the rows as they are given, then the file's values over
// them: what is judged changed against.
func (settings *Settings) read() error {
	settings.SetRows(settings.rows)
	data, err := os.ReadFile(settings.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", settings.path, err)
	}
	var kept map[string]any
	if err := json.Unmarshal(data, &kept); err != nil {
		return fmt.Errorf("reading %s: %w", settings.path, err)
	}
	for path, value := range kept {
		switch typed := value.(type) {
		case string:
			settings.Set(path, typed)
		case bool:
			settings.Set(path, strconv.FormatBool(typed))
		case float64:
			settings.Set(path, strconv.FormatFloat(typed, 'f', -1, 64))
		}
	}
	settings.MarkSaved()
	return nil
}

// Path is the file the settings are kept in.
func (settings *Settings) Path() string { return settings.path }

// Save writes every row's value to the file, whole or not at all. A row
// whose value is wrong keeps them all from being saved.
func (settings *Settings) Save() error {
	kept := map[string]any{}
	var problems []string
	walkRows(settings.rows, "", func(path string, row Row) {
		if row.Kind == Group {
			return
		}
		if problem := settings.Problem(path); problem != "" {
			problems = append(problems, row.label()+": "+problem)
			return
		}
		value, _ := settings.Value(path)
		kept[path] = typedValue(row.Kind, value)
	})
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return fmt.Errorf("writing %s: %w", settings.path, err)
	}
	if err := atomicfile.Write(settings.path, append(data, '\n'), 0o644); err != nil {
		return err
	}
	settings.MarkSaved()
	return nil
}

// typedValue is a value as JSON keeps it: a toggle as a bool, a number as
// a number, else text.
func typedValue(kind Kind, value string) any {
	switch kind {
	case Toggle:
		if value == Yes || value == No {
			return value == Yes
		}
	case Integer, Decimal, Slider:
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			return number
		}
	}
	return value
}

// SaveAndSay saves, and says so, or what went wrong, in a notice.
func (settings *Settings) SaveAndSay() {
	if err := settings.Save(); err != nil {
		settings.say("Not saved: " + err.Error())
		return
	}
	settings.say("Saved " + filepath.Base(settings.path))
}

// Revert puts back the values the file has.
func (settings *Settings) Revert() {
	if err := settings.read(); err != nil {
		settings.say("Not read again: " + err.Error())
		return
	}
	settings.say("Back to " + filepath.Base(settings.path) + " as saved")
}

func (settings *Settings) say(message string) {
	if settings.window != nil {
		settings.window.Notices.Notify(message)
	}
}

// Register registers the sheet.
func (settings *Settings) Register(window *pixframe.Window) {
	settings.window = window
	settings.Sheet.Register(window)
}

// Actions are what can be done with the settings.
func (settings *Settings) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Save", Key: "ctrl+s", Run: settings.SaveAndSay},
		{Name: "Revert to saved", Run: settings.Revert},
	}
}

// Summary says which file the settings are kept in, and how many are
// changed, for the status bar.
func (settings *Settings) Summary() string {
	name := filepath.Base(settings.path)
	switch changed := len(settings.Modified()); changed {
	case 0:
		return name
	case 1:
		return name + " — 1 changed"
	default:
		return fmt.Sprintf("%s — %d changed", name, changed)
	}
}

// Unsaved names the file while a setting is changed, so quitting asks
// first.
func (settings *Settings) Unsaved() []string {
	if len(settings.Modified()) > 0 {
		return []string{filepath.Base(settings.path)}
	}
	return nil
}

// Recipe is the settings' kind: its options are FileOptions, as JSON;
// the file is needed.
func Recipe() recipe.Kind {
	return recipe.KindOf(RecipeKind,
		func() FileOptions { return FileOptions{} },
		func(app *recipe.App, options FileOptions) (recipe.Part, error) {
			if options.File == "" {
				return nil, errors.New("file: missing")
			}
			settings, err := NewSettings(New(app.Kit, nil), recipe.Path(options.File), options.Rows)
			if err != nil {
				return nil, err
			}
			return &part{Settings: settings}, nil
		})
}

// part is the settings as a recipe's part.
type part struct {
	*Settings
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return shown.Sheet }

// SettingsOf is the settings a recipe's part is, false for a part of
// another kind.
func SettingsOf(made recipe.Part) (*Settings, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.Settings, true
}
