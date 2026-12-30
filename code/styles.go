package code

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
)

// styledFace is the face for a style, as wide as the plain one: Go Mono's
// when the kit's letters are of its width, else the plain one, so columns
// stay in line.
func (view *View) styledFace(style look.Style) text.Face {
	plain, ok := view.face().(*text.GoTextFace)
	if style == 0 || !ok {
		return view.face()
	}
	if view.styledSize != plain.Size || view.styled == nil {
		view.styled, view.styledSize = map[look.Style]text.Face{}, plain.Size
	}
	face, ok := view.styled[style]
	if !ok {
		face = plain
		if made, err := fonts.Face(style, plain.Size); err == nil && math.Abs(text.Advance("x", made)-view.letter()) < 0.01 {
			face = made
		}
		view.styled[style] = face
	}
	return face
}

func (view *View) style(kind syntax.Kind, base syntax.Kind) look.Style {
	if view.Style == nil {
		return 0
	}
	return view.Style(kind, base)
}

// rescaled puts the view right after its letters changed size: the row at
// the top stays there, and the line picked in sight, if it was.
func (view *View) rescaled() {
	shown := view.shownBefore
	view.fit()
	if view.cursor >= 0 && len(view.rows) > 0 {
		row := view.rowOf(view.sides[view.pickSide][view.cursor])
		if at := float64(row); at >= view.goal && at < view.goal+float64(shown) && !view.rows[row].fold {
			view.scrollTo(max(view.goal, at-float64(view.shownRows()-1)), true)
		}
	}
	view.keepInRange()
}
