package history

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/menu"
)

// document is a value a test changes through its history, on a clock of
// its own.
type document struct {
	History
	value string
	time  time.Time
}

func newDocument() *document {
	document := &document{time: time.Unix(0, 0)}
	document.now = func() time.Time { return document.time }
	return document
}

func (document *document) set(value string, join string) {
	before := document.value
	document.value = value
	document.Add(Step{Name: "Set " + value, Join: join,
		Undo: func() { document.value = before }, Redo: func() { document.value = value }})
}

func TestUndoAndRedo(t *testing.T) {
	document := newDocument()
	document.Undo()
	document.Redo()
	assert.False(t, document.CanUndo())
	document.set("a", "")
	document.set("b", "")
	assert.Equal(t, "Set b", document.UndoName())
	document.Undo()
	assert.Equal(t, "a", document.value)
	assert.Equal(t, "Set a", document.UndoName())
	assert.Equal(t, "Set b", document.RedoName())
	document.Undo()
	assert.Equal(t, "", document.value)
	document.Redo()
	document.Redo()
	assert.Equal(t, "b", document.value)
	assert.False(t, document.CanRedo())
	document.Undo()
	document.set("c", "")
	assert.False(t, document.CanRedo(), "a new change lets go of what was undone")
	document.Undo()
	assert.Equal(t, "a", document.value)
}

func TestJoining(t *testing.T) {
	tests := []struct {
		name    string
		between func(document *document)
		join    string
		want    string // what one undo leads back to
	}{
		{"soon after, to the same", func(*document) {}, "size", ""},
		{"to another", func(*document) {}, "colour", "a"},
		{"later", func(document *document) { document.time = document.time.Add(2 * JoinWithin) }, "size", "a"},
		{"after a break", func(document *document) { document.Break() }, "size", "a"},
		{"after a save", func(document *document) { document.MarkSaved() }, "size", "a"},
		{"after an undo and a redo", func(document *document) { document.Undo(); document.Redo() }, "size", "a"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := newDocument()
			document.set("a", "size")
			test.between(document)
			document.set("b", test.join)
			document.Undo()
			assert.Equal(t, test.want, document.value)
			document.Redo()
			assert.Equal(t, "b", document.value)
		})
	}
	document := newDocument()
	document.set("a", "")
	document.set("b", "")
	document.Undo()
	assert.Equal(t, "a", document.value, "no join, no joining")
}

func TestUnsaved(t *testing.T) {
	tests := []struct {
		name string
		do   func(document *document)
		want bool
	}{
		{"new", func(*document) {}, false},
		{"changed", func(document *document) { document.set("a", "") }, true},
		{"undone back", func(document *document) { document.set("a", ""); document.Undo() }, false},
		{"saved", func(document *document) { document.set("a", ""); document.MarkSaved() }, false},
		{"undone past the save", func(document *document) { document.set("a", ""); document.MarkSaved(); document.Undo() }, true},
		{"and redone", func(document *document) {
			document.set("a", "")
			document.MarkSaved()
			document.Undo()
			document.Redo()
		}, false},
		{"the save let go of", func(document *document) {
			document.set("a", "")
			document.MarkSaved()
			document.Undo()
			document.set("b", "")
		}, true},
		{"the save past the limit", func(document *document) {
			document.Limit = 2
			for _, value := range []string{"a", "b", "c"} {
				document.set(value, "")
			}
			document.Undo()
			document.Undo()
		}, true},
		{"cleared", func(document *document) { document.set("a", ""); document.Clear() }, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := newDocument()
			test.do(document)
			assert.Equal(t, test.want, document.Unsaved())
		})
	}
}

func TestLimit(t *testing.T) {
	document := newDocument()
	document.Limit = 2
	for _, value := range []string{"a", "b", "c"} {
		document.set(value, "")
	}
	for document.CanUndo() {
		document.Undo()
	}
	assert.Equal(t, "a", document.value)
}

func TestAStepTellingOfItsChangeAddsNone(t *testing.T) {
	document := newDocument()
	told := 0
	document.OnChange = func() { told++ }
	document.Add(Step{Name: "one", Undo: func() { document.set("told", "") }})
	document.Undo()
	assert.False(t, document.CanUndo())
	assert.True(t, document.CanRedo())
	assert.Equal(t, 2, told)
	document.Redo()
	assert.True(t, document.CanUndo(), "a step with no Redo func still steps")
}

func TestKeys(t *testing.T) {
	control := pixframe.Modifiers{Control: true}
	document := newDocument()
	document.set("a", "")
	document.Key(ebiten.KeyZ, pixframe.Modifiers{})
	assert.Equal(t, "a", document.value)
	document.Key(ebiten.KeyZ, control)
	assert.Equal(t, "", document.value)
	document.Key(ebiten.KeyY, control)
	assert.Equal(t, "a", document.value)
	document.Key(ebiten.KeyZ, control)
	document.Key(ebiten.KeyZ, pixframe.Modifiers{Control: true, Shift: true})
	assert.Equal(t, "a", document.value)
	document.Register(&pixframe.Window{})
}

func TestItems(t *testing.T) {
	document := newDocument()
	items := document.Items()
	assert.Equal(t, "&Undo", items[0].Name)
	assert.True(t, items[0].Off)
	assert.True(t, items[1].Off)
	document.set("a", "")
	actions := menu.Actions([]menu.Menu{{Name: "Edit", Items: document.Items()}})
	if assert.Len(t, actions, 1, "Redo is off") {
		assert.Equal(t, "Undo: Set a", actions[0].Name)
		actions[0].Run()
	}
	assert.Equal(t, "", document.value)
	assert.Equal(t, "&Redo: Set a", document.Items()[1].Name)
}
