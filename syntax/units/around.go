package units

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// Span is an inclusive range of lines, 0-based.
type Span struct {
	First int
	Last  int
}

// Limits cap the units a Finder gives whole, in lines, and say how wide a
// tab is where indentation is measured. A zero one is DefaultLimits'.
type Limits struct {
	Go          int
	Python      int
	JSON        int
	Brackets    int
	Indentation int
	TabWidth    int
}

// DefaultLimits are the limits unless told otherwise.
var DefaultLimits = Limits{Go: 150, Python: 150, JSON: 40, Brackets: 150, Indentation: 40, TabWidth: 4}

func (limits Limits) orDefaults() Limits {
	or := func(value int, fallback int) int {
		if value == 0 {
			return fallback
		}
		return value
	}
	return Limits{
		Go:          or(limits.Go, DefaultLimits.Go),
		Python:      or(limits.Python, DefaultLimits.Python),
		JSON:        or(limits.JSON, DefaultLimits.JSON),
		Brackets:    or(limits.Brackets, DefaultLimits.Brackets),
		Indentation: or(limits.Indentation, DefaultLimits.Indentation),
		TabWidth:    or(limits.TabWidth, DefaultLimits.TabWidth),
	}
}

// Finder finds what of a source to show around some of its lines, as around
// a change. The source is read once, for any number of them.
type Finder struct {
	finder finder
}

// finder finds the units around lines, and says whether they are whole.
type finder interface {
	around(first int, last int) ([]span, bool)
}

// NewFinder reads a source. One that a way can't read, as JSON that doesn't
// balance, is read by indentation; an empty one, or a way not known, has no
// units.
func NewFinder(kind Way, source string, limits Limits) *Finder {
	if source == "" {
		return &Finder{}
	}
	limits = limits.orDefaults()
	switch kind {
	case Go:
		if found := newGoFinder(source, limits.Go); found != nil {
			return &Finder{finder: found}
		}
	case Python:
		if found := newPythonFinder(source, limits.Python); found != nil {
			return &Finder{finder: found}
		}
	case JSON:
		if found := newJSONFinder(source, limits.JSON); found != nil {
			return &Finder{finder: found}
		}
	case Script, ScriptJSX, CSS, SCSS:
		if found := newBracketFinder(source, kind, limits.Brackets); found != nil {
			return &Finder{finder: found}
		}
	case Indentation:
	default:
		return &Finder{}
	}
	blocks := newIndentationFinder(source, limits.TabWidth)
	blocks.maxLines = limits.Indentation
	return &Finder{finder: blocks}
}

// Around are the lines worth showing around lines first to last: the unit
// they are in, wider while the wider one keeps to its limit, and the first
// lines of what holds it where those name it. Of a unit too long only the
// lines that name it are given. whole says the units are shown whole; when
// not, some lines around first and last should be shown too.
func (finder *Finder) Around(first int, last int) (spans []Span, whole bool) {
	if finder.finder == nil {
		return nil, false
	}
	found, whole := finder.finder.around(first, last)
	for _, each := range found {
		spans = append(spans, Span{First: each.first, Last: each.last})
	}
	return spans, whole
}

// goFinder knows the line span of every top-level declaration, doc comment
// included.
type goFinder struct {
	declarations []span
	maxLines     int
}

// newGoFinder parses source; nil when it yields no declarations at all, so
// the caller can fall back. A file with syntax errors still gives the
// declarations the parser could read.
func newGoFinder(source string, maxLines int) *goFinder {
	fileSet := token.NewFileSet()
	file, _ := parser.ParseFile(fileSet, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	line := func(position token.Pos) int { return fileSet.Position(position).Line - 1 }
	finder := &goFinder{maxLines: maxLines}
	for _, declaration := range file.Decls {
		var doc *ast.CommentGroup
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			doc = typed.Doc
		case *ast.GenDecl:
			doc = typed.Doc
		case *ast.BadDecl:
			continue
		}
		start := declaration.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		finder.declarations = append(finder.declarations, span{first: line(start), last: line(declaration.End())})
	}
	if len(finder.declarations) == 0 {
		return nil
	}
	return finder
}

func (finder *goFinder) around(first int, last int) ([]span, bool) {
	var spans []span
	whole := true
	for _, declaration := range finder.declarations {
		if declaration.last < first || declaration.first > last {
			continue
		}
		if declaration.size() <= finder.maxLines {
			spans = append(spans, declaration)
			continue
		}
		// Too long to show whole: its first and last line still say which
		// declaration this is.
		whole = false
		spans = append(spans, span{declaration.first, declaration.first}, span{declaration.last, declaration.last})
	}
	return spans, whole && len(spans) > 0
}

// container is one {} or [] and the index of the container around it.
type container struct {
	span
	parent int
}

type jsonFinder struct {
	containers []container
	maxLines   int
}

// newJSONFinder scans the brackets of source, skipping strings; nil when they
// do not balance.
func newJSONFinder(source string, maxLines int) *jsonFinder {
	finder := &jsonFinder{maxLines: maxLines}
	var open []int
	line := 0
	inString := false
	for index := 0; index < len(source); index++ {
		character := source[index]
		switch {
		case character == '\n':
			line++
		case inString && character == '\\':
			index++
		case character == '"':
			inString = !inString
		case inString:
		case character == '{' || character == '[':
			parent := -1
			if len(open) > 0 {
				parent = open[len(open)-1]
			}
			finder.containers = append(finder.containers, container{span: span{first: line, last: -1}, parent: parent})
			open = append(open, len(finder.containers)-1)
		case character == '}' || character == ']':
			if len(open) == 0 {
				return nil
			}
			finder.containers[open[len(open)-1]].last = line
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 || len(finder.containers) == 0 {
		return nil
	}
	return finder
}

// around starts at the innermost container holding the whole change and
// widens a level at a time while the wider container still fits the cap.
func (finder *jsonFinder) around(first int, last int) ([]span, bool) {
	innermost := -1
	for index, candidate := range finder.containers {
		if candidate.first <= first && candidate.last >= last {
			if innermost < 0 || candidate.size() <= finder.containers[innermost].size() {
				innermost = index
			}
		}
	}
	if innermost < 0 {
		return nil, false
	}
	chosen := finder.containers[innermost]
	if chosen.size() > finder.maxLines {
		// Even the innermost is too long: keep its opening line, which
		// names it, and let fixed lines show the change.
		return []span{{chosen.first, chosen.first}}, false
	}
	for chosen.parent >= 0 && finder.containers[chosen.parent].size() <= finder.maxLines {
		chosen = finder.containers[chosen.parent]
	}
	return []span{chosen.span}, true
}
