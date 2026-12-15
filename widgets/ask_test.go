package widgets

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAsk(t *testing.T) {
	bounds := stdimage.Rect(0, 0, 800, 600)
	tests := []struct {
		name   string
		risky  bool
		answer func(ask *Ask)
		yes    bool
	}{
		{"Enter says yes", false, func(ask *Ask) { ask.Key(ebiten.KeyEnter) }, true},
		{"Escape says no", false, func(ask *Ask) { ask.Key(ebiten.KeyEscape) }, false},
		{"Enter says no to a risky question", true, func(ask *Ask) { ask.Key(ebiten.KeyEnter) }, false},
		{"the first letter of yes", true, func(ask *Ask) { ask.Typed('Q') }, true},
		{"the first letter of no", true, func(ask *Ask) { ask.Typed('s') }, false},
		{"another letter does nothing", true, func(ask *Ask) { ask.Typed('x'); ask.Key(ebiten.KeyEscape) }, false},
		{"the yes button", true, func(ask *Ask) { ask.Pointer(ask.layOut(bounds).yes.Min.Add(stdimage.Pt(2, 2)), true, bounds) }, true},
		{"the no button", false, func(ask *Ask) { ask.Pointer(ask.layOut(bounds).no.Min.Add(stdimage.Pt(2, 2)), true, bounds) }, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ask := NewAsk(testKit(t))
			ran := false
			ask.Open(Question{Title: "Quit without saving?", Text: "Notes has changes that are not saved.", Yes: "Quit", No: "Stay", Risky: test.risky}, func() { ran = true })
			require.True(t, ask.IsOpen())
			ask.Draw(ebiten.NewImage(800, 600), bounds)
			test.answer(ask)
			assert.False(t, ask.IsOpen())
			assert.Equal(t, test.yes, ran)
		})
	}
}

func TestAskDefaultsAndHint(t *testing.T) {
	bounds := stdimage.Rect(0, 0, 800, 600)
	ask := NewAsk(testKit(t))
	ask.Open(Question{Title: "Sure?"}, nil)
	assert.Equal(t, "Yes", ask.Asked().Yes)
	assert.Equal(t, "No", ask.Asked().No)
	assert.Equal(t, "Enter: yes · Esc: no", ask.hint())
	assert.True(t, ask.OnButton(ask.layOut(bounds).no.Min.Add(stdimage.Pt(1, 1)), bounds))
	assert.False(t, ask.OnButton(stdimage.Pt(1, 1), bounds))
	ask.Open(Question{Title: "Quit?", Yes: "Quit", No: "Stay", Risky: true}, nil)
	assert.Equal(t, "q: quit · Enter or Esc: stay", ask.hint())
	ask.Answer(true) // with no yes to run
	assert.False(t, ask.IsOpen())
}
