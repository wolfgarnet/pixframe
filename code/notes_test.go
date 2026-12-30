package code

import (
	"encoding/json"
	"fmt"
	stdimage "image"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/look"
)

// shape names each row: a line by its place ("3", or "1/2" side by side),
// "fold", and a note's by its number and text.
func shape(view *View) []string {
	var result []string
	for _, each := range view.rows {
		switch {
		case each.fold:
			result = append(result, "fold")
		case each.noted && each.head:
			result = append(result, fmt.Sprintf("n%d=%s", each.note, each.text))
		case each.noted:
			result = append(result, fmt.Sprintf("n%d:%s", each.note, each.text))
		case view.paired:
			cell := func(index int) string {
				if index < 0 {
					return "_"
				}
				return fmt.Sprint(index)
			}
			result = append(result, cell(each.old)+"/"+cell(each.new))
		default:
			result = append(result, fmt.Sprint(each.line()))
		}
	}
	return result
}

func TestWhereNotesGo(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		notes   []Note
		split   bool
		want    string
	}{
		{"under its line, closed", ".+.", []Note{{Line: 1, Summary: "why?", Body: "why?"}}, false, "0 1 n0=why? … 2"},
		{"open, its body follows", ".+.", []Note{{Line: 1, Summary: "a", Body: "one\ntwo", Open: true}}, false, "0 1 n0=a n0:one n0:two 2"},
		{"open with a heading of its own", ".+", []Note{{Line: 1, Summary: "a", OpenSummary: "b", Body: "c", Open: true}}, false, "0 1 n0=b n0:c"},
		{"a body alone always shows", ".+", []Note{{Line: 0, Body: "one\ntwo"}}, false, "0 n0=one n0:two 1"},
		{"a summary alone has no more", ".+", []Note{{Line: 0, Summary: "a"}}, false, "0 n0=a 1"},
		{"with no line, or one there isn't, on top", ".+", []Note{{Line: 1, Body: "a"}, {Line: -1, Body: "b"}, {Line: 9, Body: "c"}}, false, "n1=b n2=c 0 1 n0=a"},
		{"its line isn't folded", "+..........", []Note{{Line: 8, Body: "a"}}, false, "0 1 2 fold 8 n0=a 9 10"},
		{"nor are those it is about", "+..........", []Note{{Line: 8, Scope: true, First: 6, Body: "a"}}, false, "0 1 2 fold 6 7 8 n0=a 9 10"},
		{"of the old side", "-+", []Note{{Line: 0, Old: true, Body: "a"}, {Line: 0, Body: "b"}}, false, "0 n0=a 1 n1=b"},
		{"side by side, under the row with either", "-+.", []Note{{Line: 0, Old: true, Body: "a"}, {Line: 0, Body: "b"}}, true, "0/1 n0=a n1=b 2/2"},
		{"side by side, before the next pair", "--++", []Note{{Line: 1, Body: "a"}}, true, "0/2 1/3 n0=a"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view, _ := shown(t, "")
			view.SetLocation(stdimage.Rect(10, 10, 1210, 210))
			view.SetSplit(test.split)
			file := pattern(test.pattern)
			view.SetDiff(file, DiffOptions{Keep: near(file), MinFold: 3})
			view.SetNotes(test.notes)
			assert.Equal(t, test.want, strings.Join(shape(view), " "))
		})
	}
}

func TestBarsBesideEachOther(t *testing.T) {
	about := func(first int, last int) placed { return placed{from: first, at: last} }
	tests := []struct {
		name  string
		notes []placed
		want  []int
	}{
		{"apart: the same place", []placed{about(0, 2), about(5, 6)}, []int{0, 0}},
		{"overlapping: beside", []placed{about(0, 4), about(3, 6)}, []int{0, 1}},
		{"one freed is taken again", []placed{about(0, 1), about(1, 5), about(3, 3)}, []int{0, 1, 0}},
		{"by line, not the order given", []placed{about(4, 8), about(0, 5)}, []int{1, 0}},
		{"more than there is room for", []placed{about(0, 9), about(0, 9), about(0, 9), about(0, 9)}, []int{0, 1, 2, 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			giveSlots(test.notes)
			var got []int
			for _, each := range test.notes {
				got = append(got, each.slot)
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{"", []string{""}},
		{"one two three", []string{"one two", "three"}},
		{"abcdefghijkl", []string{"abcdefgh", "ijkl"}},
		{"one\n\ntwo", []string{"one", "", "two"}},
		{"  if x {\n\ty", []string{"  if x {", "    y"}},
		{"exactly8 on", []string{"exactly8", "on"}},
		{"      longwords", []string{"      lo", "ngwords"}},
		{"æøå æøå æøå", []string{"æøå æøå", "æøå"}},
	}
	for _, test := range tests {
		assert.Equal(t, test.want, wrap(test.text, 8, 4), test.text)
	}
}

func TestOpeningNotes(t *testing.T) {
	view, _ := shown(t, numbered(6))
	var pressed []string
	view.OnNote = func(note Note) { pressed = append(pressed, note.Key) }
	notes := []Note{{Key: "a", Line: 1, Summary: "sum", Body: "body"}, {Key: "b", Line: 3, Body: "always"}}
	view.SetNotes(notes)
	assert.Equal(t, notes, view.Notes())
	assert.True(t, view.Hover(at(view, 2), false, false), "the hand")
	view.Press(at(view, 2), false)
	assert.Equal(t, "0 1 n0=sum n0:body 2 3 n1=always 4 5", strings.Join(shape(view), " "))
	_, _, ok := view.Picked()
	assert.False(t, ok)
	view.Press(at(view, 6), false)
	assert.Equal(t, []string{"a", "b"}, pressed)

	state := view.State()
	data, err := json.Marshal(state)
	require.NoError(t, err)
	assert.JSONEq(t, `{"notes": {"a": true}}`, string(data))
	view.SetNotes(notes)
	assert.Len(t, view.rows, 9, "set again, it is still open")
	view.OpenNotes(false)
	assert.Len(t, view.rows, 8)
	assert.True(t, view.anyNote(false))
	assert.False(t, view.anyNote(true))
	view.SetState(state)
	assert.Len(t, view.rows, 9)
	place := view.Place()
	view.OpenNotes(false)
	view.Restore(place)
	assert.Len(t, view.rows, 8, "going back leaves the notes")
	view.SetText("b.go", "x\ny")
	assert.Empty(t, view.Notes(), "gone with their text")
	assert.Zero(t, view.NextNote(1))
	view.SetDiff(diff.Between("a", "\x00", ""), DiffOptions{})
	view.SetNotes([]Note{{Line: -1, Body: "a"}})
	assert.NotPanics(t, func() { view.NextNote(1); view.State(); view.Render(ebiten.NewImage(420, 220)) }, "a file with no lines")
}

func TestNotesAreNoLines(t *testing.T) {
	view, _ := shown(t, "one\ntwo\nthree")
	view.SetNotes([]Note{{Line: -1, Body: "top"}, {Line: 0, Body: "a\nb"}})
	_, ok := view.LineAt(at(view, 0))
	assert.False(t, ok)
	line, _ := view.LineAt(at(view, 1))
	assert.Equal(t, 0, line)
	view.Press(at(view, 1), false)
	view.Drag(at(view, 3))
	assert.Equal(t, "one", view.PickedText(), "over a note: to the line before")
	view.Drag(at(view, 4))
	assert.Equal(t, "one\ntwo", view.PickedText())
	view.Pick(0, 0)
	view.Key(ebiten.KeyDown, false, false)
	assert.Equal(t, "two", view.PickedText(), "keys go past them")
	view.Key(ebiten.KeyHome, false, false)
	assert.Equal(t, "one", view.PickedText())
}

func TestGoingThroughNotes(t *testing.T) {
	view, _ := shown(t, numbered(200))
	view.SetNotes([]Note{
		{Key: "later", Line: 150, Scope: true, First: 145, Summary: "a", Body: "b"},
		{Line: 20, Body: "c"},
		{Key: "long", Line: 60, Body: strings.Repeat("d\n", 90)},
	})
	assert.Equal(t, 1, view.NextNote(1), "in the order given")
	assert.True(t, view.noteOpen(0))
	assert.LessOrEqual(t, view.goal, float64(view.rowOf(145)))
	assert.Equal(t, 2, view.NextNote(1))
	assert.InDelta(t, 20, view.goal, float64(view.shownRows()))
	assert.Equal(t, 3, view.NextNote(1))
	assert.Equal(t, "long", view.noteKey(view.noteAt(int(view.goal))), "one longer than the view: from its beginning")
	assert.Equal(t, 1, view.NextNote(1), "round the end")
	assert.Equal(t, 3, view.NextNote(-1))
	assert.False(t, view.ShowNote("none"))
	assert.True(t, view.ShowNote("#1"))
	assert.Equal(t, 1, view.noteOn)
	top := view.goal
	view.scrollTo(top, true)
	line := view.rows[int(top)].line()
	view.OpenNotes(true)
	assert.Equal(t, line, view.rows[int(view.top)].line(), "the top stays")
}

func TestNotesWrapToTheView(t *testing.T) {
	view, _ := shown(t, "one\ntwo")
	view.SetNotes([]Note{{Line: 0, Body: strings.Repeat("word ", 30)}})
	narrow := len(view.rows)
	view.SetLocation(stdimage.Rect(10, 10, 1210, 210))
	assert.Less(t, len(view.rows), narrow)
}

func TestSpots(t *testing.T) {
	view := beside(t, fileOf("a.txt", " one two", "-three", " four"), DiffOptions{})
	view.SetNotes([]Note{{Line: 0, Body: "note"}})
	view.Decoration = &Decoration{Room: 3}
	var spots []Spot
	view.OnMenuAt = func(spot Spot, _ stdimage.Point) { spots = append(spots, spot) }
	view.SelectText(Selection{First: 0, Start: 4, Last: 0, End: 7})
	view.Menu(in(view, diff.New, 0, 5))
	view.Menu(in(view, diff.New, 0, 1))
	view.Menu(in(view, diff.Old, 1, 1))
	view.Menu(in(view, diff.Old, 2, 1))
	view.Menu(in(view, diff.New, 2, 1))
	view.Menu(stdimage.Pt(12, at(view, 3).Y))
	view.Menu(at(view, 9))
	require.Len(t, spots, 7)
	assert.Equal(t, "two", spots[0].Selected)
	assert.Equal(t, "two", spots[0].Name.Text)
	assert.Equal(t, -1, spots[0].Change)
	assert.Empty(t, spots[1].Selected, "beside what is selected")
	assert.Equal(t, Spot{Line: -1, Change: -1, Note: "#0"}, spots[2])
	assert.Equal(t, diff.Old, spots[3].Side)
	assert.Equal(t, 1, spots[3].Line)
	assert.Equal(t, 0, spots[3].Change)
	assert.Equal(t, "three", spots[3].Selected, "picked first")
	assert.Equal(t, 0, view.Change(), "and in focus")
	assert.Equal(t, -1, spots[4].Line, "the empty half")
	assert.Equal(t, 0, spots[4].Change)
	assert.True(t, spots[5].Beside)
	assert.Equal(t, 2, spots[5].Line)
	assert.Equal(t, Spot{Line: -1, Change: -1}, spots[6], "past the end")
	_, ok := view.SpotAt(stdimage.Pt(0, 0))
	assert.False(t, ok)
}

func TestTheAppFirst(t *testing.T) {
	view, _ := shown(t, numbered(100))
	view.Decoration = &Decoration{Room: 2}
	view.TakePress = func(spot Spot, _ stdimage.Point) bool { return spot.Beside }
	assert.True(t, view.taken(stdimage.Pt(12, at(view, 1).Y)))
	assert.False(t, view.taken(at(view, 1)))
	assert.False(t, view.taken(stdimage.Pt(0, 0)))
	view.TakePress = func(Spot, stdimage.Point) bool { return true }
	assert.False(t, view.taken(stdimage.Pt(view.downSpan().Track.Min.X+1, 50)), "the scrollbar is the view's")
	view.TakeKey = func(key ebiten.Key, _ bool, _ bool) bool { return key == ebiten.KeyDown }
	assert.True(t, view.Key(ebiten.KeyDown, false, false))
	_, _, ok := view.Picked()
	assert.False(t, ok)
	view.Key(ebiten.KeyHome, false, false)
	_, _, ok = view.Picked()
	assert.True(t, ok)
}

func TestDecorating(t *testing.T) {
	view := beside(t, fileOf("a.go", " package a", "-var a = 1", "-var b = 1", "+var c = 1"), DiffOptions{})
	left := view.panes()[0].left
	var besides, behinds []Drawn
	view.Decoration = &Decoration{
		Room:   4,
		Beside: func(_ *ebiten.Image, line Drawn) { besides = append(besides, line) },
		Behind: func(_ *ebiten.Image, line Drawn) { behinds = append(behinds, line) },
		Fades:  func(line Drawn) bool { return line.Change == 0 },
	}
	assert.InDelta(t, left+4*view.letter(), view.panes()[0].left, 0.01)
	view.SetNotes([]Note{
		{Line: 1, Scope: true, First: 0, Label: "a long label", Tone: ToneWarning, Summary: "a", Body: "b", Open: true},
		{Line: 1, Old: true, Scope: true, First: 1, Tone: "unheard of", Body: "c"},
	})
	view.HighlightNote("#1")
	view.GoToChange(0)
	view.Palette = func() Palette {
		return Palette{Notes: map[Tone]NoteColours{ToneWarning: {Label: look.Dark.Accent}}}
	}
	screen := ebiten.NewImage(1220, 220)
	view.Render(screen)
	require.Len(t, besides, 3, "a row each")
	assert.Equal(t, []bool{false, true, false}, []bool{besides[0].Begins, besides[1].Begins, besides[2].Begins})
	assert.Equal(t, int(4*view.letter()), besides[0].Rect.Dx())
	require.Len(t, behinds, 5, "a line each: one is on both sides")
	assert.Equal(t, diff.Old, behinds[2].Side)
	assert.Equal(t, 1, behinds[2].Line)
	view.SetSplit(false)
	assert.NotPanics(t, func() { view.Render(screen) })
}

func TestNotesRead(t *testing.T) {
	light, dark := look.Light, look.Dark
	for name, theme := range map[string]*look.Theme{"light": &light, "dark": &dark} {
		for tone, colours := range PaletteOf(theme).Notes {
			assert.GreaterOrEqual(t, contrast(theme.Text, colours.Ground), 4.5, "%s: text of %q", name, tone)
			assert.GreaterOrEqual(t, contrast(colours.Label, colours.Ground), 3.0, "%s: label of %q", name, tone)
			assert.GreaterOrEqual(t, contrast(theme.Dim, colours.Ground), 3.0, "%s: closed %q", name, tone)
		}
	}
}

func TestNotesOfARecipe(t *testing.T) {
	path := t.TempDir() + "/a.txt"
	require.NoError(t, writeFile(path, "one\ntwo\n"))
	written, _ := json.Marshal(path)
	made, err := partOf(t, `{"file": `+string(written)+`, "notes": [{"line": 1, "tone": "talk", "label": "why", "body": "because"}]}`)
	require.NoError(t, err)
	shown := made.(*part)
	assert.Equal(t, []Note{{Line: 1, Tone: ToneTalk, Label: "why", Body: "because"}}, shown.Notes())
	shown.Actions()[0].Run()
	assert.Len(t, shown.Notes(), 1, "read again")
}
