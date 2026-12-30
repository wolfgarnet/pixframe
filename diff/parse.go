package diff

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ErrShort is a diff that leaves out lines between a file's changes. Its
// sides can't be put together, so it can't be coloured or folded.
var ErrShort = errors.New("the diff doesn't hold the whole file: make it with all lines around the changes, as git diff -U1000000 does")

// longestLine is the longest line read, in bytes.
const longestLine = 64 << 20

// Parse reads a unified diff, git's or another tool's. It is to hold files
// whole; one seen to leave lines out is ErrShort. Lines left out after a
// file's last change can't be seen, and are missing at its end.
func Parse(reader io.Reader) ([]*File, error) {
	parser := &parser{}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1<<20), longestLine)
	for scanner.Scan() {
		if err := parser.line(scanner.Text()); err != nil {
			return nil, err
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading the diff: %w", err)
	}
	if parser.oldLeft > 0 || parser.newLeft > 0 {
		return nil, fmt.Errorf("%s: the diff ends in the middle of it", parser.file.Path())
	}
	for _, file := range parser.files {
		switch {
		case file.Status == AddedFile, file.Status == Modified && file.OldPath == "" && file.NewPath != "":
			file.Status, file.OldPath = AddedFile, ""
		case file.Status == DeletedFile, file.Status == Modified && file.NewPath == "" && file.OldPath != "":
			file.Status, file.NewPath = DeletedFile, ""
		}
	}
	return parser.files, nil
}

type parser struct {
	files []*File
	file  *File
	// oldLine and newLine are the next line's numbers, oldLeft and newLeft
	// how many of the hunk are still to come: a removed line may read as
	// the header of a file.
	oldLine int
	newLine int
	oldLeft int
	newLeft int
	// hunks is how many the file has had.
	hunks int
}

func (parser *parser) begin(oldPath string, newPath string) {
	parser.file = &File{OldPath: oldPath, NewPath: newPath}
	parser.files = append(parser.files, parser.file)
	parser.hunks = 0
}

func (parser *parser) line(text string) error {
	if parser.oldLeft > 0 || parser.newLeft > 0 {
		if parser.body(text) {
			return nil
		}
		return fmt.Errorf("%s: a line of the diff is none: %q", parser.file.Path(), cut(text))
	}
	if strings.HasPrefix(text, "diff --git ") {
		parser.begin(splitGitHeader(strings.TrimPrefix(text, "diff --git ")))
		return nil
	}
	if strings.HasPrefix(text, "--- ") && (parser.file == nil || parser.hunks > 0) {
		parser.begin("", "") // another tool's diff names files here alone
	}
	if parser.file == nil {
		return nil
	}
	return parser.header(text)
}

func cut(text string) string {
	if runes := []rune(text); len(runes) > 40 {
		return string(runes[:40]) + "…"
	}
	return text
}

// body reads a line of a hunk.
func (parser *parser) body(text string) bool {
	sign, rest := byte(' '), ""
	if text != "" { // some tools cut the space of an empty line
		sign, rest = text[0], text[1:]
	}
	line := Line{Text: rest}
	switch sign {
	case ' ':
		line.Kind = Context
	case '+':
		line.Kind = Added
	case '-':
		line.Kind = Removed
	default:
		return sign == '\\' // "\ No newline at end of file"
	}
	if line.On(Old) {
		line.Old = parser.oldLine
		parser.oldLine++
		parser.oldLeft--
	}
	if line.On(New) {
		line.New = parser.newLine
		parser.newLine++
		parser.newLeft--
	}
	parser.file.Lines = append(parser.file.Lines, line)
	return true
}

func (parser *parser) header(text string) error {
	file := parser.file
	switch {
	case strings.HasPrefix(text, "@@ "):
		return parser.hunk(text)
	case strings.HasPrefix(text, "new file mode"):
		file.Status = AddedFile
	case strings.HasPrefix(text, "deleted file mode"):
		file.Status = DeletedFile
	case strings.HasPrefix(text, "rename from "):
		file.Status, file.OldPath = Renamed, unquote(strings.TrimPrefix(text, "rename from "))
	case strings.HasPrefix(text, "rename to "):
		file.Status, file.NewPath = Renamed, unquote(strings.TrimPrefix(text, "rename to "))
	case strings.HasPrefix(text, "--- "):
		file.OldPath = sidePath(strings.TrimPrefix(text, "--- "), "a/")
	case strings.HasPrefix(text, "+++ "):
		file.NewPath = sidePath(strings.TrimPrefix(text, "+++ "), "b/")
	case strings.HasPrefix(text, "Binary files "):
		file.Binary = true
		switch {
		case strings.HasSuffix(text, " and /dev/null differ"):
			file.Status = DeletedFile
		case strings.HasPrefix(text, "Binary files /dev/null "):
			file.Status = AddedFile
		}
	}
	return nil
}

// hunk reads "@@ -a,b +c,d @@ …".
func (parser *parser) hunk(text string) error {
	fields := strings.Fields(text)
	if len(fields) < 3 {
		return fmt.Errorf("%s: a hunk's header is none: %q", parser.file.Path(), cut(text))
	}
	oldFirst, oldCount, oldFine := hunkRange(fields[1], "-")
	newFirst, newCount, newFine := hunkRange(fields[2], "+")
	if !oldFine || !newFine {
		return fmt.Errorf("%s: a hunk's header is none: %q", parser.file.Path(), cut(text))
	}
	// One that goes on where the last ended leaves nothing out.
	oldNext, newNext := max(parser.oldLine, 1), max(parser.newLine, 1)
	if parser.hunks == 0 {
		oldNext, newNext = 1, 1
	}
	if oldFirst > oldNext || newFirst > newNext {
		return fmt.Errorf("%s: %w", parser.file.Path(), ErrShort)
	}
	parser.hunks++
	parser.oldLine, parser.oldLeft = oldFirst, oldCount
	parser.newLine, parser.newLeft = newFirst, newCount
	return nil
}

func hunkRange(field string, sign string) (first int, count int, ok bool) {
	numbers, found := strings.CutPrefix(field, sign)
	if !found {
		return 0, 0, false
	}
	start, length, counted := strings.Cut(numbers, ",")
	first, err := strconv.Atoi(start)
	if err != nil {
		return 0, 0, false
	}
	count = 1
	if counted {
		if count, err = strconv.Atoi(length); err != nil {
			return 0, 0, false
		}
	}
	if count == 0 {
		first++ // an empty side is told by the line before it
	}
	return first, count, first >= 0 && count >= 0
}

// sidePath reads the path of a --- or +++ line; /dev/null is none.
func sidePath(text string, prefix string) string {
	// A tab ends the path, before a time or, from git, before nothing.
	text, _, _ = strings.Cut(text, "\t")
	text = unquote(text)
	if text == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(text, prefix)
}

// splitGitHeader reads "a/x b/y". A path holding " b/" makes it unsure, so
// it only counts for files no other line names.
func splitGitHeader(text string) (string, string) {
	if strings.HasPrefix(text, `"`) {
		return "", "" // quoted: other lines name it
	}
	before, after, found := strings.Cut(text, " b/")
	if !found {
		return "", ""
	}
	return strings.TrimPrefix(before, "a/"), after
}

func unquote(text string) string {
	if strings.HasPrefix(text, `"`) {
		if unquoted, err := strconv.Unquote(text); err == nil {
			return unquoted
		}
	}
	return text
}
