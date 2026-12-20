package recipe

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/wolfgarnet/pixframe/atomicfile"
)

// kept is what an app keeps between runs: the theme picked, the place
// shown of each tabs and switch, and each part's state, by its ID.
type kept struct {
	Theme string                     `json:"theme,omitempty"`
	Shown map[string]string          `json:"shown,omitempty"`
	Parts map[string]json.RawMessage `json:"parts,omitempty"`
}

// statePath is the file the app keeps its state in.
func (app *App) statePath() string { return filepath.Join(app.Folder, "state.json") }

// readKept reads the state kept; none is no state, not an error.
func readKept(path string) (kept, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return kept{}, nil
	}
	if err != nil {
		return kept{}, fmt.Errorf("reading the state: %w", err)
	}
	var state kept
	if err := json.Unmarshal(data, &state); err != nil {
		return kept{}, fmt.Errorf("reading the state %s: %w", path, err)
	}
	return state, nil
}

// restore shows the places shown last, and gives the parts their state.
// A part's state it can't take is a notice: the part starts as the
// recipe says.
func (app *App) restore() {
	for _, found := range app.choosers {
		if value, ok := app.kept.Shown[found.where]; ok {
			found.show(value)
		}
	}
	for _, part := range app.parts {
		state, ok := app.kept.Parts[part.entry.ID]
		stateful, takes := part.part.(Stateful)
		if !ok || !takes {
			continue
		}
		if err := stateful.SetState(state); err != nil {
			app.Window.Notices.Notify(fmt.Sprintf("%s starts afresh: %s", part.entry.Title(), err.Error()))
		}
	}
}

// Save keeps the app's state: the theme, the places shown, and each
// part's state, whole or not at all.
func (app *App) Save() error {
	state := kept{Theme: app.kept.Theme, Shown: map[string]string{}, Parts: map[string]json.RawMessage{}}
	for _, found := range app.choosers {
		state.Shown[found.where] = strconv.Itoa(app.Shown(found.where))
	}
	var problems []error
	for _, part := range app.parts {
		stateful, ok := part.part.(Stateful)
		if !ok {
			continue
		}
		data, err := json.Marshal(stateful.State())
		if err != nil {
			problems = append(problems, fmt.Errorf("the state of %s: %w", part.entry.ID, err))
			continue
		}
		state.Parts[part.entry.ID] = data
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return errors.Join(append(problems, fmt.Errorf("keeping the state: %w", err))...)
	}
	if err := atomicfile.Write(app.statePath(), data, 0o600); err != nil {
		problems = append(problems, fmt.Errorf("keeping the state: %w", err))
	}
	app.kept = state
	return errors.Join(problems...)
}
