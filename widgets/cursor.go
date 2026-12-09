package widgets

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/goreview/coreframe/textedit/editor"
)

// TextBoxAt says a text box shown in the tree under root is at a point, so
// the window can show the text cursor over it. A panel closed is out of
// the tree, so only what shows is looked at.
func TextBoxAt(root widget.PreferredSizeLocateableWidget, point stdimage.Point) bool {
	if !root.GetWidget().IsVisible() {
		return false
	}
	switch root.(type) {
	case *widget.TextInput, *editor.Editor:
		return point.In(root.GetWidget().Rect)
	}
	parent, ok := root.(interface {
		Children() []widget.PreferredSizeLocateableWidget
	})
	if !ok {
		return false
	}
	for _, child := range parent.Children() {
		if TextBoxAt(child, point) {
			return true
		}
	}
	return false
}
