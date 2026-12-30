// Package diff holds changes to text files as plain data: a file's lines,
// each unchanged, added or removed. They are read from a unified diff with
// Parse, or worked out from two texts with Between. It knows nothing of git
// or of any widget.
package diff

import "strings"

// Side is one of the two texts a change is between.
type Side int

const (
	// New is the text as it is after the change.
	New Side = iota
	// Old is the text as it was before.
	Old
)

// Kind says which sides a line is on.
type Kind int

const (
	// Context is an unchanged line, on both sides.
	Context Kind = iota
	// Added is on the new side alone.
	Added
	// Removed is on the old side alone.
	Removed
)

// Line is a line of a file's change. Old and New are its numbers on each
// side, from 1 as a diff counts them; 0 on a side it isn't on.
type Line struct {
	Kind Kind
	Old  int
	New  int
	Text string
}

// On says whether the line is on a side.
func (line Line) On(side Side) bool {
	if side == Old {
		return line.Kind != Added
	}
	return line.Kind != Removed
}

// Number is the line's number on a side, from 1; 0 when it isn't on it.
func (line Line) Number(side Side) int {
	if side == Old {
		return line.Old
	}
	return line.New
}

// Status is how a file changed.
type Status int

const (
	Modified Status = iota
	AddedFile
	DeletedFile
	Renamed
)

// Letter is the one letter git gives the status.
func (status Status) Letter() string {
	switch status {
	case AddedFile:
		return "A"
	case DeletedFile:
		return "D"
	case Renamed:
		return "R"
	default:
		return "M"
	}
}

// File is a changed file, whole: its unchanged lines are there too. OldPath
// is "" for one added, and NewPath for one deleted.
type File struct {
	OldPath string
	NewPath string
	Status  Status
	Binary  bool
	Lines   []Line
}

// Path is the name to show: the new path, or a deleted file's old one.
func (file *File) Path() string {
	if file.NewPath != "" {
		return file.NewPath
	}
	return file.OldPath
}

// Text is one side of a file, put together from its lines.
type Text struct {
	Source string
	// Lines are where each of the side's lines is in File.Lines.
	Lines []int
	// Index is the reverse: each of File.Lines' line on this side, from 0,
	// or -1 when it isn't on it.
	Index []int
}

// Text is the file as it is on a side.
func (file *File) Text(side Side) Text {
	var source strings.Builder
	text := Text{Index: make([]int, len(file.Lines))}
	for index, line := range file.Lines {
		if !line.On(side) {
			text.Index[index] = -1
			continue
		}
		text.Index[index] = len(text.Lines)
		text.Lines = append(text.Lines, index)
		source.WriteString(line.Text)
		source.WriteByte('\n')
	}
	text.Source = source.String()
	return text
}

// Change is a run of added and removed lines with none unchanged between.
// First and Last are places in File.Lines, the last included.
type Change struct {
	First   int
	Last    int
	Added   int
	Removed int
}

// Changes are the changes among lines, in order.
func Changes(lines []Line) []Change {
	var changes []Change
	for index := 0; index < len(lines); index++ {
		if lines[index].Kind == Context {
			continue
		}
		change := Change{First: index}
		for ; index < len(lines) && lines[index].Kind != Context; index++ {
			if lines[index].Kind == Added {
				change.Added++
			} else {
				change.Removed++
			}
		}
		change.Last = index - 1
		changes = append(changes, change)
	}
	return changes
}
