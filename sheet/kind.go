package sheet

import (
	"fmt"
	"slices"
)

// kindNames are the kinds as JSON writes them, in their order.
var kindNames = []string{"text", "integer", "decimal", "date", "id", "choice", "checklist",
	"toggle", "group", "list", "duration", "colour", "slider"}

// String is the kind's name, as JSON writes it.
func (kind Kind) String() string {
	if kind >= 0 && int(kind) < len(kindNames) {
		return kindNames[kind]
	}
	return fmt.Sprintf("kind %d", int(kind))
}

// MarshalText writes the kind by name, so rows read as plain data.
func (kind Kind) MarshalText() ([]byte, error) {
	if kind < 0 || int(kind) >= len(kindNames) {
		return nil, fmt.Errorf("sheet: no kind %d", int(kind))
	}
	return []byte(kindNames[kind]), nil
}

// UnmarshalText reads a kind by name: "text", "toggle", "slider", ….
func (kind *Kind) UnmarshalText(text []byte) error {
	index := slices.Index(kindNames, string(text))
	if index < 0 {
		return fmt.Errorf("sheet: %q is no kind of row: one of %v", string(text), kindNames)
	}
	*kind = Kind(index)
	return nil
}
