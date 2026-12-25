package sheet

import (
	stdimage "image"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/widgets"
)

const (
	// mostHelpLines is how high the help at the foot gets.
	mostHelpLines = 5
	// mostWrapped is how many texts are kept wrapped.
	mostWrapped = 1000
)

// wrapping keeps texts broken into lines for one width: they are asked for
// at every frame.
type wrapping struct {
	width  int
	height float64
	lines  map[string][]string
}

// wrap breaks a text into lines that fit the help.
func (sheet *Sheet) wrap(value string) []string {
	width := sheet.widget.Rect.Dx() - int(2*sheet.inset())
	if width <= 0 {
		return []string{value}
	}
	kept := &sheet.wrapped
	if kept.lines == nil || kept.width != width || kept.height != sheet.lineHeight() || len(kept.lines) > mostWrapped {
		*kept = wrapping{width: width, height: sheet.lineHeight(), lines: map[string][]string{}}
	}
	lines, there := kept.lines[value]
	if !there {
		lines = strings.Split(widgets.WrapWords(value, float64(width), *sheet.face), "\n")
		kept.lines[value] = lines
	}
	return lines
}

// measure settles how many lines the help has room for: as many as the
// longest of any row needs, so that the rows stay where they are while the
// mouse goes over them. A low sheet keeps two thirds for its rows.
func (sheet *Sheet) measure() {
	most := 1
	walk(sheet.roots, func(each *entry) {
		need := 0
		if value := sheet.cut(each); value != "" {
			need = len(sheet.wrap(value))
		}
		// What is said when a value is set and when it is not both have room.
		longest := 0
		for _, value := range []string{"", "x"} {
			like := *each
			like.Value = value
			longest = max(longest, len(sheet.wrap(helpOf(&like))))
		}
		most = max(most, need+longest)
	})
	if high := sheet.widget.Rect.Dy(); high > 0 {
		most = min(most, max(1, int(float64(high)/3/sheet.lineHeight())))
	}
	sheet.helpLines = min(most, mostHelpLines)
}

// cut is a row's value when its cell is too narrow to read it in, or "".
func (sheet *Sheet) cut(each *entry) string {
	if each.folds() || each.adder {
		return ""
	}
	switch each.Kind {
	case Toggle, Colour, Slider, Date:
		return ""
	}
	value, _ := shown(each.Row)
	room := float64(sheet.widget.Rect.Dx()-sheet.nameWidth()-sheet.barSize()) - 3*sheet.inset()
	// What is typed is drawn in the other face.
	face := sheet.mono
	if each.Kind == Choice || each.Kind == Checklist {
		face = sheet.face
		// The arrow of its list.
		room -= float64(sheet.rowHeight())
	}
	if label := each.buttonLabel(); label != "" {
		room -= text.Advance(label, *sheet.face) + 2*sheet.inset()
	}
	if room <= 0 || text.Advance(value, *face) <= room {
		return ""
	}
	return value
}

// drawHelp draws the help at the foot: the value of the row it is about when
// that is cut off, and under it what the row is for.
func (sheet *Sheet) drawHelp(screen *ebiten.Image, area stdimage.Rectangle, border int) {
	theme := sheet.kit.Theme
	fill(screen, stdimage.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+border), theme.Border)
	about := sheet.helped()
	if about < 0 {
		return
	}
	canvas := screen.SubImage(area).(*ebiten.Image)
	lines, whole := sheet.helpShown(about)
	top := float64(area.Min.Y) + float64(border)
	for index, line := range lines {
		colour := theme.Dim
		if index < whole {
			colour = theme.Text
		}
		sheet.drawText(canvas, line, *sheet.face, float64(area.Min.X)+sheet.inset(), top, colour)
		top += sheet.lineHeight()
	}
}

// helpShown are the lines of help about a row, as many as there is room for,
// and how many of them are its value.
func (sheet *Sheet) helpShown(index int) ([]string, int) {
	var lines []string
	if value := sheet.cut(sheet.entries[index]); value != "" && index != sheet.editing {
		lines = append(lines, sheet.wrap(value)...)
	}
	whole := len(lines)
	if help := helpOf(sheet.entries[index]); help != "" {
		lines = append(lines, sheet.wrap(help)...)
	}
	if room := max(1, sheet.helpLines); len(lines) > room {
		lines = lines[:room:room]
		lines[room-1] += "…"
	}
	return lines, whole
}
