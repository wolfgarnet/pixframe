package datepicker

import (
	"encoding/json"
	stdimage "image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// beneath is options for a picker hanging from a field at a place.
func beneath(field stdimage.Rectangle) Options {
	return Options{Show: Beneath, Under: func() stdimage.Rectangle { return field }}
}

func TestPlacedBeneath(t *testing.T) {
	tests := []struct {
		name  string
		field stdimage.Rectangle
		check func(t *testing.T, box stdimage.Rectangle, field stdimage.Rectangle)
	}{
		{"below, at its left edge", stdimage.Rect(100, 50, 300, 74), func(t *testing.T, box stdimage.Rectangle, field stdimage.Rectangle) {
			assert.Equal(t, field.Max.Y, box.Min.Y)
			assert.Equal(t, field.Min.X, box.Min.X)
		}},
		{"above, with no room below", stdimage.Rect(100, 760, 300, 784), func(t *testing.T, box stdimage.Rectangle, field stdimage.Rectangle) {
			assert.Equal(t, field.Min.Y, box.Max.Y)
		}},
		{"moved in from the right edge", stdimage.Rect(950, 50, 990, 74), func(t *testing.T, box stdimage.Rectangle, field stdimage.Rectangle) {
			assert.Equal(t, 1000, box.Max.X)
			assert.Equal(t, field.Max.Y, box.Min.Y)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			picker := testPicker(t)
			picker.Open(beneath(test.field), nil)
			require.True(t, picker.Beneath())
			box := picker.layOut().box
			test.check(t, box, test.field)
			assert.True(t, box.In(stdimage.Rect(0, 0, 1000, 800)), "inside the window")
		})
	}
}

// Beneath a field the picker has no title of its own, unless given one,
// and is shorter for it.
func TestNoTitleBeneath(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	modal := picker.layOut()
	field := stdimage.Rect(100, 50, 300, 74)
	picker.Open(beneath(field), nil)
	hanging := picker.layOut()
	assert.False(t, picker.showsTitle())
	assert.Less(t, hanging.box.Dy(), modal.box.Dy())
	assert.Equal(t, hanging.titleTop, float64(hanging.previous.Min.Y), "the header goes first")

	options := beneath(field)
	options.Title = "Planted"
	picker.Open(options, nil)
	assert.True(t, picker.showsTitle())
	assert.Equal(t, modal.box.Dy(), picker.layOut().box.Dy())
}

// A press outside cancels; inside, it picks as in a modal.
func TestAPressOutsideCancelsBeneath(t *testing.T) {
	picker := testPicker(t)
	cancelled := false
	options := beneath(stdimage.Rect(100, 50, 300, 74))
	options.Cancelled = func() { cancelled = true }
	var got Date
	picker.Open(options, func(selection Selection) { got = selection.Date })
	click(picker, dayPoint(t, picker, december(3)))
	assert.Equal(t, december(3), got)

	picker.Open(options, nil)
	click(picker, stdimage.Pt(900, 700))
	assert.False(t, picker.IsOpen())
	assert.True(t, cancelled)
}

// The picker follows what it hangs from as it moves.
func TestFollowsWhatItHangsFrom(t *testing.T) {
	picker := testPicker(t)
	field := stdimage.Rect(100, 50, 300, 74)
	picker.Open(Options{Show: Beneath, Under: func() stdimage.Rectangle { return field }}, nil)
	field = field.Add(stdimage.Pt(40, 100))
	assert.Equal(t, stdimage.Pt(140, 174), picker.layOut().box.Min)
}

// Shown beneath nothing, as from JSON alone, the picker is a modal.
func TestBeneathNothingIsAModal(t *testing.T) {
	var options Options
	require.NoError(t, json.Unmarshal([]byte(`{"show": "beneath"}`), &options))
	assert.Equal(t, Beneath, options.Show)
	picker := testPicker(t)
	picker.Open(options, nil)
	assert.False(t, picker.Beneath())
	click(picker, stdimage.Pt(2, 2))
	assert.True(t, picker.IsOpen(), "a modal stays")

	written, err := json.Marshal(Options{Show: Beneath})
	require.NoError(t, err)
	assert.JSONEq(t, `{"show": "beneath"}`, string(written))
	assert.Error(t, json.Unmarshal([]byte(`{"show": "aside"}`), &options))
}
