package code

import (
	"fmt"
	stdimage "image"
	"image/color"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax"
)

func TestFindingByCase(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		query string
		want  []Match
	}{
		{"small letters find any case", "Foo foo FOO", "foo", []Match{{Start: 0, End: 3}, {Start: 4, End: 7}, {Start: 8, End: 11}}},
		{"a capital makes the case count", "Foo foo FOO", "Foo", []Match{{Start: 0, End: 3}}},
		{"places don't overlap", "aaaa", "aa", []Match{{Start: 0, End: 2}, {Start: 2, End: 4}}},
		{"across lines", "x\nax\n\nxx", "x", []Match{{Line: 0, Start: 0, End: 1}, {Line: 1, Start: 1, End: 2}, {Line: 3, Start: 0, End: 1}, {Line: 3, Start: 1, End: 2}}},
		{"bytes past letters beyond ASCII", "ÆØ øl", "øl", []Match{{Start: 5, End: 8}}},
		{"a letter whose other case is of another length", "İX", "x", []Match{{Start: 2, End: 3}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view, _ := shown(t, test.text)
			assert.Equal(t, len(test.want), view.Find(test.query))
			assert.Equal(t, test.want, view.Matches())
		})
	}
}

func TestFindingBackFirst(t *testing.T) {
	view, _ := shown(t, "zz\n"+numbered(100)+"\nzz\nzz")
	view.Find("zz")
	assert.Equal(t, 3, view.Next(-1), "nothing before the top: round the end")
	view.Find("zz")
	view.scrollTo(50, true)
	assert.Equal(t, 1, view.Next(-1), "the last before what is on show")
}

func TestColoursGiven(t *testing.T) {
	view, _ := shown(t, "")
	file := fileOf("a.go", " func one() {}", "+var two")
	view.SetDiff(file, DiffOptions{})
	assert.NotEmpty(t, view.spans[0], "worked out")
	view.SetDiff(file, DiffOptions{Spans: [][]syntax.Span{}})
	assert.Empty(t, view.spans, "plain, as asked")
	spans := [][]syntax.Span{{{Start: 0, End: 4, Kind: syntax.Number}}, nil}
	view.SetDiff(file, DiffOptions{Spans: spans})
	assert.Equal(t, spans, view.spans)
}

func TestToldOfFolds(t *testing.T) {
	view, _ := shown(t, "")
	view.SetDiff(pattern("+.........."), DiffOptions{Keep: []Lines{}})
	var opened [][]int
	view.OnFolds = func() { opened = append(opened, view.State().Opened) }
	view.OpenFolds(true)
	view.OpenFolds(false)
	view.Reveal(5)
	assert.Equal(t, [][]int{{1}, nil, {1}}, opened)
}

func TestSettingTheChangeInFocus(t *testing.T) {
	view, _ := shown(t, "")
	view.SetDiff(pattern("+"+dots(100)+"+"), DiffOptions{Keep: []Lines{{First: 0, Last: 200}}})
	view.SetChange(1)
	assert.Equal(t, 1, view.Change())
	assert.Zero(t, view.goal, "where it was")
	view.SetChange(2)
	assert.Equal(t, 1, view.Change(), "there is none such")
	view.SetChange(-1)
	assert.Equal(t, -1, view.Change())
}

func TestWhereALineIs(t *testing.T) {
	view, _ := shown(t, "")
	view.SetLocation(stdimage.Rect(10, 20, 2000, 420))
	view.SetDiff(pattern(".-+"+dots(100)), DiffOptions{Keep: []Lines{{First: 0, Last: 50}}})
	rect, ok := view.Where(diff.New, 1)
	require.True(t, ok)
	side, line, ok := view.LineOn(rect.Min.Add(stdimage.Pt(200, rect.Dy()/2)))
	require.True(t, ok)
	assert.Equal(t, diff.New, side)
	assert.Equal(t, 1, line)
	_, ok = view.Where(diff.New, 45)
	assert.False(t, ok, "out of sight")
	_, ok = view.Where(diff.New, 90)
	assert.False(t, ok, "folded")
	_, ok = view.Where(diff.Old, 500)
	assert.False(t, ok, "there is none such")

	view.SetSplit(true)
	left, _ := view.Where(diff.Old, 1)
	right, _ := view.Where(diff.New, 1)
	assert.Equal(t, left.Min.Y, right.Min.Y)
	assert.LessOrEqual(t, left.Max.X, right.Min.X, "each in its pane")
}

func TestNotesWithNoLines(t *testing.T) {
	view, _ := shown(t, "")
	pressed := ""
	view.OnNote = func(note Note) { pressed = note.Key }
	view.SetDiff(&diff.File{OldPath: "a.png", NewPath: "a.png", Binary: true}, DiffOptions{})
	view.SetNotes([]Note{{Key: "old", Line: -1, Body: "one\ntwo"}, {Key: "more", Line: 3, Summary: "s", Body: "b"}})
	assert.Equal(t, []string{"n0=one", "n0:two", "n1=s …"}, shape(view))
	screen := ebiten.NewImage(420, 220)
	assert.NotPanics(t, func() {
		view.Render(screen)
		view.Press(inside(view), false)
		view.NextNote(1)
		view.OpenNotes(true)
		view.SetState(view.State())
		view.SetLocation(stdimage.Rect(0, 0, 900, 220))
		view.Key(ebiten.KeyDown, false, false)
		view.Key(ebiten.KeyEnd, true, false)
		view.Scroll(3, 1)
		view.Menu(inside(view))
		view.Hover(inside(view), true, false)
		view.Render(screen)
	})
	assert.Equal(t, "old", pressed)
}

func TestOneNumberWhereNothingChanged(t *testing.T) {
	view, _ := shown(t, "")
	view.SetDiff(pattern("..."), DiffOptions{})
	plain := view.gutter()
	view.SetDiff(pattern(".+."), DiffOptions{})
	assert.Greater(t, view.gutter(), plain)
}

func TestAPaletteOfAnApps(t *testing.T) {
	red, blue := color.NRGBA{R: 0xff, A: 0xff}, color.NRGBA{B: 0xff, A: 0xff}
	view, _ := shown(t, "")
	view.SetDiff(fileOf("a.txt", "-one two", "+one six", " end", "+new", " end", "-gone"), DiffOptions{})
	view.Palette = func() Palette {
		return Palette{WordText: red, Row: blue, Line: blue, Lead: red, Found: red, Number: blue, Changed: blue, Faded: func(color.Color) color.Color { return red }}
	}
	palette := view.palette()
	assert.Equal(t, red, view.faded(palette, blue))
	assert.Equal(t, blue, palette.tick(view.changes[0]), "both adds and removes")
	assert.Equal(t, palette.AddedSign, palette.tick(view.changes[1]))
	assert.Equal(t, palette.RemovedSign, palette.tick(view.changes[2]))
	assert.NotNil(t, palette.Fold, "what is left out is the theme's")

	ticked := 0
	view.Decoration = &Decoration{Tick: func(change int) color.Color {
		ticked++
		if change == 0 {
			return red
		}
		return nil
	}, Fades: func(line Drawn) bool { return line.Change == 1 }}
	view.Find("end")
	view.Next(1)
	view.Hover(inside(view), true, false)
	assert.Equal(t, 0, view.hoverRow)
	screen := ebiten.NewImage(420, 220)
	assert.NotPanics(t, func() { view.Render(screen) })
	assert.Equal(t, 3, ticked)
	assert.True(t, seen(red))
	assert.False(t, seen(nil))
	assert.False(t, seen(color.NRGBA{R: 1}), "seen through")
}

// dots is so many unchanged lines of a pattern.
func dots(count int) string { return strings.Repeat(".", count) }

// inside is a point on the first row, over its code.
func inside(view *View) stdimage.Point {
	return view.widget.Rect.Min.Add(stdimage.Pt(int(view.panes()[0].left)-view.widget.Rect.Min.X+3, 5))
}

func TestAChangeGoneToBeforeItHasAPlace(t *testing.T) {
	for _, before := range []int{2, 100} {
		view, _ := shown(t, "")
		place := view.widget.Rect
		view.SetLocation(stdimage.Rectangle{})
		view.SetDiff(pattern(dots(before)+"+"+dots(100)), DiffOptions{Keep: []Lines{{First: 0, Last: 300}}})
		view.GoToChange(0)
		view.SetLocation(place)
		rect, ok := view.Where(diff.New, before)
		assert.True(t, ok)
		assert.Greater(t, rect.Min.Y, place.Min.Y, "what is above it shows too")
		view.scrollTo(float64(before+5), true)
		view.SetLocation(place)
		assert.InDelta(t, float64(before+5), view.top, 0.01, "only the first time")
	}
}

func TestCuttingAtWords(t *testing.T) {
	words := []diff.Range{{Start: 2, End: 4}, {Start: 6, End: 9}}
	tests := []struct {
		name  string
		from  int
		end   int
		words []diff.Range
		want  []string
	}{
		{"none", 0, 5, nil, []string{"0-5"}},
		{"into and out of each", 0, 10, words, []string{"0-2", "2-4 word", "4-6", "6-9 word", "9-10"}},
		{"beginning within one", 3, 5, words, []string{"3-4 word", "4-5"}},
		{"ending within one", 4, 7, words, []string{"4-6", "6-7 word"}},
		{"all within one", 7, 8, words, []string{"7-8 word"}},
		{"past them all", 9, 12, words, []string{"9-12"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for from := test.from; from < test.end; {
				cut, inWord := cutAtWord(test.words, from, test.end)
				each := fmt.Sprintf("%d-%d", from, cut)
				if inWord {
					each += " word"
				}
				got, from = append(got, each), cut
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestANoticeInPlaceOfAText(t *testing.T) {
	view, _ := shown(t, "a\nb")
	view.SetNotice("picture.png", "It isn't text")
	assert.Equal(t, "picture.png", view.Name())
	assert.Empty(t, view.Text())
	assert.Zero(t, view.Lines())
	assert.NotPanics(t, func() { view.Render(ebiten.NewImage(500, 300)); view.Press(at(view, 0), false) })
	_, _, ok := view.Picked()
	assert.False(t, ok)
}
