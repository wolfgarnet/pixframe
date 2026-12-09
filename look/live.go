package look

import (
	"image/color"
	"reflect"
)

// Live is a theme whose colours read theme's each time they are used, so
// what is made with it follows when theme changes in place, as when
// another is picked: text drawn, and with the window library, backgrounds
// made from colours. It holds colour fields only; an app's theme with
// more to follow, as maps or lists of colours, sets them in LiveRest.
func Live[T any, P Themed[T]](theme P) T {
	var live T
	source := reflect.ValueOf(theme).Elem()
	target := reflect.ValueOf(&live).Elem()
	for _, field := range colourFields(source.Type()) {
		slot := source.FieldByIndex(field.Index).Addr().Interface().(*color.Color)
		target.FieldByIndex(field.Index).Set(reflect.ValueOf(&liveColour{read: func() color.Color { return *slot }}))
	}
	if rest, ok := any(P(&live)).(interface{ LiveRest(from P) }); ok {
		rest.LiveRest(theme)
	}
	return live
}

// LiveColour is a colour that reads another each time it is used.
func LiveColour(read func() color.Color) color.Color {
	return &liveColour{read: read}
}

// liveColour is a colour read when it is used. A pointer, so it can key
// the window library's maps.
type liveColour struct {
	read func() color.Color
}

func (colour *liveColour) RGBA() (uint32, uint32, uint32, uint32) {
	return colour.read().RGBA()
}
