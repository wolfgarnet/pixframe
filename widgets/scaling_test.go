package widgets

import (
	"image/color"
	"runtime"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
)

// goMonoAt is a face maker: Go Mono at 14 points, and at 12 for the
// monospaced face.
func goMonoAt(t *testing.T) func(scale float64) (text.Face, text.Face) {
	return func(scale float64) (text.Face, text.Face) {
		plain, err := fonts.Face(0, 14*scale)
		require.NoError(t, err)
		mono, err := fonts.Face(0, 12*scale)
		require.NoError(t, err)
		return plain, mono
	}
}

// sizeOf is a Go Mono face's size.
func sizeOf(t *testing.T, face *text.Face) float64 {
	goFace, ok := (*face).(*text.GoTextFace)
	require.True(t, ok)
	return goFace.Size
}

func TestAScalingChangesEveryCopyOfTheKit(t *testing.T) {
	scaling := NewScaling(1, goMonoAt(t))
	kit := Kit{Scale: 1, Scaling: scaling}
	copied := kit
	held := kit.TextFace()
	var told []string
	scaling.OnRescale(func() { told = append(told, "first") })
	stop := scaling.OnRescale(func() { told = append(told, "second") })
	scaling.OnRescale(func() {
		assert.InDelta(t, 14*scaling.Scale(), sizeOf(t, held), 0.001, "told after the faces are made again")
		told = append(told, "third")
	})

	scaling.Set(2)
	assert.Equal(t, 2.0, copied.Factor(), "a copy made before follows")
	assert.Same(t, held, copied.TextFace(), "the same face, made again in place")
	assert.InDelta(t, 28.0, sizeOf(t, held), 0.001)
	assert.InDelta(t, 24.0, sizeOf(t, copied.MonoFace()), 0.001)
	assert.Equal(t, []string{"first", "second", "third"}, told, "in the order asked")

	told = nil
	scaling.Set(2)
	scaling.Set(0)
	assert.Empty(t, told, "the same scale, or none, changes nothing")

	stop()
	scaling.Set(1.5)
	assert.Equal(t, []string{"first", "third"}, told, "a part gone isn't told")
}

func TestFactor(t *testing.T) {
	tests := []struct {
		name   string
		kit    Kit
		factor float64
	}{
		{name: "a fixed scale", kit: Kit{Scale: 2}, factor: 2},
		{name: "a scaling's, over the fixed", kit: Kit{Scale: 2, Scaling: NewScaling(1.5, nil)}, factor: 1.5},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.factor, test.kit.Factor())
		})
	}
	kit := Kit{Scaling: NewScaling(1, nil)}
	assert.InDelta(t, TextSize, sizeOf(t, kit.TextFace()), 0.001, "without faces, Go Mono at the scale")
	kit.Scaling.Set(2)
	assert.InDelta(t, 2*TextSize, sizeOf(t, kit.TextFace()), 0.001)
	assert.NotPanics(t, func() { Kit{Scale: 1}.OnRescale(func() {})() }, "no scaling: nothing to tell")
}

// TestWhatIsBuiltFollowsTheScale makes each part built of widgets at one
// scale, sets twice that, and has it laid out again: it grows to about
// twice the size, its sizes and its face alike.
func TestWhatIsBuiltFollowsTheScale(t *testing.T) {
	tests := []struct {
		name  string
		build func(kit Kit) widget.PreferredSizeLocateableWidget
	}{
		{name: "card", build: func(kit Kit) widget.PreferredSizeLocateableWidget {
			card := kit.Card()
			card.AddChild(kit.CardTitle("Plants", kit.FlatButton("Rename", "", nil)))
			return card
		}},
		{name: "chips", build: func(kit Kit) widget.PreferredSizeLocateableWidget {
			return kit.Chips(nil, kit.Chip("Fern", color.White), kit.Chip("Moss", nil))
		}},
		{name: "segmented", build: func(kit Kit) widget.PreferredSizeLocateableWidget {
			return kit.Segmented([]Choice{{Label: "Edit", Value: "edit"}, {Label: "View", Value: "view"}}, "edit", nil).Container()
		}},
		{name: "tabs", build: func(kit Kit) widget.PreferredSizeLocateableWidget {
			tabs := kit.Tabs(nil)
			tabs.Add(Tab{Label: "Rules", Value: "rules", Group: "Game"})
			tabs.Add(Tab{Label: "Waves", Value: "waves", Group: "Game"})
			return tabs.Container()
		}},
		{name: "section and rows", build: func(kit Kit) widget.PreferredSizeLocateableWidget {
			section := kit.Section("Plants")
			section.Body().AddChild(kit.PropertyRow("Name", kit.PropertyValue("Fern")).Container())
			return section.Container()
		}},
		{name: "strip", build: func(kit Kit) widget.PreferredSizeLocateableWidget {
			return kit.Strip(TopLeft, kit.FlatButton("Fit", "", nil))
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			theme := look.Dark
			kit := Kit{Theme: &theme, Scale: 1, Scaling: NewScaling(1, goMonoAt(t))}
			built := test.build(kit)
			width, height := built.PreferredSize()
			require.Positive(t, width)
			kit.Scaling.Set(2)
			Relayout(built)
			grownWidth, grownHeight := built.PreferredSize()
			assert.InDelta(t, 2, float64(grownWidth)/float64(width), 0.3, "wider by the scale")
			assert.InDelta(t, 2, float64(grownHeight)/float64(height), 0.3, "taller by the scale")
		})
	}
}

func TestSizesGiven(t *testing.T) {
	theme := look.Dark
	kit := Kit{Theme: &theme, Scale: 1, Scaling: NewScaling(1, nil)}
	insets := kit.Insets(10, 8, 4, 2)
	pixels := kit.Pixels(12)
	tip := kit.Tooltip("What it does")
	kit.Scaling.Set(1.5)
	assert.Equal(t, widget.Insets{Left: 15, Right: 12, Top: 6, Bottom: 3}, *insets)
	assert.Equal(t, 18, *pixels)
	assert.Equal(t, 30, tip.Offset.Y, "the tooltip's offset")

	fixed := Kit{Theme: &theme, Scale: 2}
	assert.Equal(t, widget.Insets{Left: 20, Right: 20, Top: 20, Bottom: 20}, *fixed.InsetsSimple(10), "without a scaling, at the scale given")
}

func TestWhatIsLetGoIsLetGo(t *testing.T) {
	scaling := NewScaling(1, nil)
	kit := Kit{Scaling: scaling}
	kept := kit.Insets(1, 1, 1, 1)
	func() {
		for range 100 {
			_ = kit.Insets(2, 2, 2, 2)
		}
	}()
	runtime.GC()
	scaling.Set(2)
	assert.Less(t, len(scaling.rescales), 50, "the insets let go are let go")
	assert.Equal(t, 2, kept.Left, "the insets held are kept")
}
