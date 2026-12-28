package widgets

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
)

// A part built with a zoom's kit grows with the zoom; one built with the
// kit beside it doesn't.
func TestZoomGrowsItsPartAlone(t *testing.T) {
	theme := look.Dark
	kit := Kit{Theme: &theme, Scale: 1}
	zoom := NewZoom(kit)
	build := func(kit Kit) *Section {
		section := kit.Section("Plants")
		section.Body().AddChild(kit.PropertyRow("Name", kit.PropertyValue("Fern")).Container())
		return section
	}
	zoomed, beside := build(zoom.Kit()), build(kit)
	zoom.Part(zoomed.Container())
	width, height := zoomed.Container().PreferredSize()
	besideWidth, besideHeight := beside.Container().PreferredSize()
	require.Positive(t, width)

	var told []float64
	zoom.OnChange = func(factor float64) { told = append(told, factor) }
	zoom.Set(2)
	grownWidth, grownHeight := zoomed.Container().PreferredSize()
	assert.InDelta(t, 2, float64(grownWidth)/float64(width), 0.3, "wider by the zoom")
	assert.InDelta(t, 2, float64(grownHeight)/float64(height), 0.3, "taller by the zoom")
	assert.InDelta(t, 2*TextSize, sizeOf(t, zoom.Kit().TextFace()), 0.001)
	stillWidth, stillHeight := beside.Container().PreferredSize()
	assert.Equal(t, []int{besideWidth, besideHeight}, []int{stillWidth, stillHeight}, "the rest of the window stays")
	assert.Equal(t, 1.0, kit.Factor())
	assert.Equal(t, []float64{2}, told)
}

func TestZoomSteps(t *testing.T) {
	zoom := NewZoom(Kit{Scale: 1})
	tests := []struct {
		name   string
		change func()
		factor float64
	}{
		{"a step in", func() { zoom.Step(1) }, 1.1},
		{"two more", func() { zoom.Step(2) }, 1.3},
		{"from between steps, rounded to them", func() { zoom.Set(1.24); zoom.Step(1) }, 1.3},
		{"out", func() { zoom.Step(-5) }, 0.8},
		{"no further than the least", func() { zoom.Step(-20) }, LeastZoom},
		{"nor the most", func() { zoom.Set(10) }, MostZoom},
		{"reset", func() { zoom.Reset() }, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.change()
			assert.InDelta(t, test.factor, zoom.Factor(), 1e-9)
			assert.InDelta(t, test.factor, zoom.Kit().Factor(), 1e-9, "the kit's scale times the factor")
		})
	}
}

// A zoom follows the kit it is over: on a monitor of another density it
// stays the same share larger.
func TestZoomFollowsTheWindowsScale(t *testing.T) {
	scaling := NewScaling(1, goMonoAt(t))
	kit := Kit{Scale: 1, Scaling: scaling}
	zoom := NewZoom(kit)
	zoom.Set(1.5)
	assert.InDelta(t, 1.5*14, sizeOf(t, zoom.Kit().TextFace()), 0.001, "the kit's own face, by the factor")
	assert.InDelta(t, 1.5*12, sizeOf(t, zoom.Kit().MonoFace()), 0.001)
	scaling.Set(2)
	assert.InDelta(t, 3.0, zoom.Kit().Factor(), 1e-9)
	assert.InDelta(t, 3*14, sizeOf(t, zoom.Kit().TextFace()), 0.001)
	assert.Equal(t, 1.5, zoom.Factor(), "the factor its own")
}

// A kit given its own face is zoomed in that face.
func TestZoomKeepsTheKitsFace(t *testing.T) {
	plain, err := fonts.Face(1, 13)
	require.NoError(t, err)
	face := text.Face(plain)
	zoom := NewZoom(Kit{Scale: 1, Text: &face})
	held := zoom.Kit().TextFace()
	zoom.Set(2)
	grown, ok := (*held).(*text.GoTextFace)
	require.True(t, ok, "made again in place: a part holding it draws with the new")
	assert.InDelta(t, 26, grown.Size, 0.001)
	assert.Same(t, plain.Source, grown.Source, "the same font")
}
