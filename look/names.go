package look

import (
	"fmt"
	"image/color"
	"reflect"
	"strconv"
	"strings"
)

// ColourNames are the names a theme's single colours go by in the settings
// files, in the type's order: each colour field's name, lower case first,
// the embedded Theme's included, then the extra colours' names.
func ColourNames[T any]() []string {
	var names []string
	for _, field := range colourFields(reflect.TypeFor[T]()) {
		names = append(names, fieldName(field.Name))
	}
	var zero T
	if extended, ok := any(zero).(Extended); ok {
		names = append(names, extended.ExtraColourNames()...)
	}
	return names
}

// ColourOf is the colour a name gives in theme; false for a name that
// isn't one.
func ColourOf[T any](theme T, name string) (color.Color, bool) {
	value := reflect.ValueOf(theme)
	for _, field := range colourFields(value.Type()) {
		if fieldName(field.Name) == name {
			colour, _ := value.FieldByIndex(field.Index).Interface().(color.Color)
			return colour, true
		}
	}
	if extended, ok := any(theme).(Extended); ok {
		return extended.ExtraColour(name)
	}
	return nil, false
}

// setColour sets the colour a name from ColourNames gives.
func setColour[T any](theme *T, name string, colour color.Color) {
	target := reflect.ValueOf(theme).Elem()
	for _, field := range colourFields(target.Type()) {
		if fieldName(field.Name) == name {
			target.FieldByIndex(field.Index).Set(reflect.ValueOf(&colour).Elem())
			return
		}
	}
	if extended, ok := any(theme).(ExtendedSetter); ok {
		extended.SetExtraColour(name, colour)
	}
}

// colourFields are a theme type's colour fields, those of embedded
// structs included: reflect.VisibleFields, as the type's own fields alone
// would leave out the embedded Theme's.
func colourFields(kind reflect.Type) []reflect.StructField {
	var fields []reflect.StructField
	for _, field := range reflect.VisibleFields(kind) {
		if field.Type == colourType && field.IsExported() && !field.Anonymous {
			fields = append(fields, field)
		}
	}
	return fields
}

var colourType = reflect.TypeFor[color.Color]()

// fieldName is a field's name as the settings files write it.
func fieldName(field string) string {
	return strings.ToLower(field[:1]) + field[1:]
}

// roleDefaults are the roles an app's theme has follow its own colours,
// none when it doesn't say.
func roleDefaults[T any]() map[string]string {
	var zero T
	if roled, ok := any(zero).(Roled); ok {
		return roled.RoleDefaults()
	}
	return nil
}

// WithRoles is theme with every role set to the colour it follows, for an
// app's built-in themes, written without their roles.
func WithRoles[T any](theme T) T {
	for role, follows := range roleDefaults[T]() {
		if colour, ok := ColourOf(theme, follows); ok {
			setColour(&theme, role, colour)
		}
	}
	return theme
}

// FollowsDefault says whether a role of theme is still the colour it
// follows, so a theme written out can leave it out and keep following.
// False for a name that is no role.
func FollowsDefault[T any](theme T, role string) bool {
	follows, ok := roleDefaults[T]()[role]
	if !ok {
		return false
	}
	own, _ := ColourOf(theme, role)
	followed, _ := ColourOf(theme, follows)
	return own != nil && followed != nil && nrgba(own) == nrgba(followed)
}

// ParseColour reads "#rrggbb", or "#rrggbbaa" with how opaque it is.
func ParseColour(text string) (color.NRGBA, error) {
	digits, ok := strings.CutPrefix(strings.TrimSpace(text), "#")
	if ok && (len(digits) == 6 || len(digits) == 8) {
		if value, err := strconv.ParseUint(digits, 16, 32); err == nil {
			if len(digits) == 6 {
				value = value<<8 | 0xff
			}
			return color.NRGBA{uint8(value >> 24), uint8(value >> 16), uint8(value >> 8), uint8(value)}, nil
		}
	}
	return color.NRGBA{}, fmt.Errorf("%q is not a colour; write it as \"#rrggbb\" or \"#rrggbbaa\"", text)
}

// Format writes a colour as a settings file does: "#rrggbb", or with how
// opaque it is when it isn't wholly.
func Format(colour color.Color) string {
	value := nrgba(colour)
	if value.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", value.R, value.G, value.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", value.R, value.G, value.B, value.A)
}

func nrgba(colour color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(colour).(color.NRGBA)
}
