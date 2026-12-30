package diff

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// written is a file's lines with their signs.
func written(file *File) string {
	var out strings.Builder
	for _, line := range file.Lines {
		out.WriteString(map[Kind]string{Context: " ", Added: "+", Removed: "-"}[line.Kind] + line.Text + "|")
	}
	return out.String()
}

func TestBetween(t *testing.T) {
	tests := []struct {
		name   string
		before string
		after  string
		want   string
		status Status
	}{
		{name: "a line replaced", before: "a\nb\nc\n", after: "a\nB\nc\n", want: " a|-b|+B| c|"},
		{name: "the same", before: "a\nb", after: "a\nb\n", want: " a| b|"},
		{name: "a new file", after: "a\nb\n", want: "+a|+b|", status: AddedFile},
		{name: "a file deleted", before: "a\n", want: "-a|", status: DeletedFile},
		{name: "nothing at all", want: ""},
		{name: "line ends of another system", before: "a\r\nb\r\n", after: "a\nb\n", want: " a| b|"},
		{name: "what is removed comes first", before: "a\nb\nc\nd\n", after: "a\nx\ny\nd\n", want: " a|-b|-c|+x|+y| d|"},
		{name: "an added function begins with its own line", before: "one {\n}\n\nthree {\n}\n", after: "one {\n}\n\ntwo {\n}\n\nthree {\n}\n",
			want: " one {| }| |+two {|+}|+| three {| }|"},
		{name: "a line said again goes last", before: "a\na\nb\n", after: "a\na\na\nb\n", want: " a| a|+a| b|"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file := Between("x.go", test.before, test.after)
			assert.Equal(t, test.want, written(file))
			assert.Equal(t, test.status, file.Status)
			assert.Equal(t, "x.go", file.Path())
		})
	}
	assert.True(t, Between("x", "a\x00", "b").Binary)
}

// TestBetweenLeadsFromOneToTheOther tries texts at random: each side is as
// given, numbered in order, and no more lines are changed than need be.
func TestBetweenLeadsFromOneToTheOther(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	text := func() []string {
		lines := make([]string, random.IntN(12))
		for index := range lines {
			lines[index] = string(rune('a' + random.IntN(4)))
		}
		return lines
	}
	for range 5000 {
		before, after := text(), text()
		file := Between("x", strings.Join(before, "\n"), strings.Join(after, "\n"))
		for side, lines := range map[Side][]string{Old: before, New: after} {
			whole := file.Text(side)
			assert.Equal(t, strings.Join(append(lines, ""), "\n"), whole.Source, "%v to %v", before, after)
			for number, index := range whole.Lines {
				assert.Equal(t, number+1, file.Lines[index].Number(side))
				assert.Equal(t, number, whole.Index[index])
			}
		}
		changed := 0
		for _, change := range Changes(file.Lines) {
			changed += change.Added + change.Removed
		}
		assert.Equal(t, len(before)+len(after)-2*common(before, after), changed, "%v to %v", before, after)
		if t.Failed() {
			return
		}
	}
}

// common is the length of the longest lines two texts have in common.
func common(before []string, after []string) int {
	if len(before) == 0 || len(after) == 0 {
		return 0
	}
	lengths := make([][]int, len(before)+1)
	for index := range lengths {
		lengths[index] = make([]int, len(after)+1)
	}
	for one := range before {
		for other := range after {
			if before[one] == after[other] {
				lengths[one+1][other+1] = lengths[one][other] + 1
			} else {
				lengths[one+1][other+1] = max(lengths[one][other+1], lengths[one+1][other])
			}
		}
	}
	return lengths[len(before)][len(after)]
}

func TestBetweenGivesUpInTime(t *testing.T) {
	var before, after strings.Builder
	before.WriteString("same\n")
	after.WriteString("same\n")
	for index := range 100_000 {
		fmt.Fprintf(&before, "old %d\nboth %d\n", index, index%7)
		fmt.Fprintf(&after, "new %d\nboth %d\n", index, index%5)
	}
	began := time.Now()
	file := Between("x", before.String(), after.String())
	assert.Less(t, time.Since(began), 5*time.Second)
	changes := Changes(file.Lines)
	assert.Len(t, changes, 1, "all but the common start is one change")
	assert.Equal(t, 1, changes[0].First)
}

func TestChanges(t *testing.T) {
	file := Between("x", "a\nb\nc\nd\n", "a\nB\nc\nd\ne\nf\n")
	assert.Equal(t, []Change{{First: 1, Last: 2, Added: 1, Removed: 1}, {First: 5, Last: 6, Added: 2}}, Changes(file.Lines))
	assert.Empty(t, Changes(nil))
}
