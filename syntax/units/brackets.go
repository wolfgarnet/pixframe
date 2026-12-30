package units

import (
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// The bracket ways find units in TypeScript, JavaScript and CSS.
const (
	// Script is TypeScript or JavaScript without JSX.
	Script Way = "script"
	// ScriptJSX is TypeScript or JavaScript that may hold JSX elements.
	ScriptJSX Way = "script-jsx"
	// CSS is a stylesheet: no line comments, since // is part of a URL.
	CSS Way = "css"
	// SCSS is a stylesheet with line comments.
	SCSS Way = "scss"
)

// dialect says what a bracket language has besides brackets, strings and
// block comments.
type dialect struct {
	lineComments bool
	// script languages have regular expressions, template literals,
	// decorators and named declarations.
	script bool
	jsx    bool
}

var dialects = map[Way]dialect{
	Script:    {lineComments: true, script: true},
	ScriptJSX: {lineComments: true, script: true, jsx: true},
	CSS:       {},
	SCSS:      {lineComments: true},
}

// bracketWay is the bracket way for a language, given the file's name:
// TypeScript has JSX only in .tsx files, since a .ts file may cast with
// <Type>; JavaScript may hold JSX in any file.
func bracketWay(language string, name string) (Way, bool) {
	switch language {
	case "typescript":
		if strings.EqualFold(path.Ext(name), ".tsx") {
			return ScriptJSX, true
		}
		return Script, true
	case "javascript", "react":
		return ScriptJSX, true
	case "css":
		return CSS, true
	case "scss", "less":
		return SCSS, true
	}
	return "", false
}

// bracket is one {}, () or [] in code.
type bracket struct {
	span
	parent int
}

// lineStart is the state a line starts in.
type lineStart struct {
	// container is the innermost bracket open at the line's start, -1 for
	// none.
	container int
	// code says the line starts in plain code: not in a string, comment,
	// template literal, JSX, or code embedded in one of those.
	code bool
	// comment says it starts inside a block comment.
	comment bool
}

// bracketScan is a source's brackets and the state each line starts in.
type bracketScan struct {
	brackets []bracket
	lines    []lineStart
	elements []element
}

// element is one JSX element, from its opening tag to its closing one.
type element struct {
	span
	// parent is the element around it, -1 for none.
	parent int
	// tag is its name, "" for a fragment.
	tag string
}

// Scanner modes: the frames on the scanner's stack.
const (
	modeCode = iota
	modeTemplate
	modeTag
	modeChildren
)

type frame struct {
	mode int
	// braces counts the { opened in an embedded code frame, the code of a
	// template's ${} or a JSX {}: its own } ends it.
	braces int
}

type scanner struct {
	source  string
	dialect dialect
	index   int
	open    []int
	frames  []frame
	// operand says the last token could end an operand: a / after it
	// divides and a < compares, rather than starting a regular expression
	// or an element.
	operand bool
	result  *bracketScan
	broken  bool
	// elements are the elements open, innermost last.
	elements []int
}

// scanBrackets scans source; nil when its brackets don't balance or a
// string, comment or element runs to the end, so the caller can fall back.
func scanBrackets(source string, dialect dialect) *bracketScan {
	scanner := &scanner{
		source:  source,
		dialect: dialect,
		frames:  []frame{{mode: modeCode}},
		result:  &bracketScan{lines: []lineStart{{container: -1, code: true}}},
	}
	for scanner.index < len(source) && !scanner.broken {
		switch scanner.top().mode {
		case modeCode:
			scanner.code()
		case modeTemplate:
			scanner.template()
		case modeTag:
			scanner.tag()
		case modeChildren:
			scanner.children()
		}
	}
	if scanner.broken || len(scanner.open) > 0 || len(scanner.frames) > 1 {
		return nil
	}
	return scanner.result
}

func (scanner *scanner) top() *frame { return &scanner.frames[len(scanner.frames)-1] }

func (scanner *scanner) peek(offset int) byte {
	if at := scanner.index + offset; at < len(scanner.source) {
		return scanner.source[at]
	}
	return 0
}

// newline steps over a line end; the next line starts in plain code only
// at the top level, outside every string, comment and element.
func (scanner *scanner) newline(comment bool) {
	scanner.index++
	innermost := -1
	if len(scanner.open) > 0 {
		innermost = scanner.open[len(scanner.open)-1]
	}
	scanner.result.lines = append(scanner.result.lines, lineStart{
		container: innermost,
		code:      !comment && len(scanner.frames) == 1,
		comment:   comment,
	})
}

func (scanner *scanner) code() {
	character := scanner.source[scanner.index]
	switch {
	case character == '\n':
		scanner.newline(false)
	case character == ' ' || character == '\t' || character == '\r':
		scanner.index++
	case character == '/' && scanner.peek(1) == '/' && scanner.dialect.lineComments:
		for scanner.index < len(scanner.source) && scanner.source[scanner.index] != '\n' {
			scanner.index++
		}
	case character == '/' && scanner.peek(1) == '*':
		scanner.blockComment()
	case character == '/' && scanner.dialect.script && !scanner.operand:
		scanner.regex()
		scanner.operand = true
	case character == '"' || character == '\'':
		scanner.quoted(character)
		scanner.operand = true
	case character == '`' && scanner.dialect.script:
		scanner.frames = append(scanner.frames, frame{mode: modeTemplate})
		scanner.index++
	case character == '{' || character == '(' || character == '[':
		parent := -1
		if len(scanner.open) > 0 {
			parent = scanner.open[len(scanner.open)-1]
		}
		line := len(scanner.result.lines) - 1
		scanner.result.brackets = append(scanner.result.brackets, bracket{span: span{first: line, last: -1}, parent: parent})
		scanner.open = append(scanner.open, len(scanner.result.brackets)-1)
		if character == '{' {
			scanner.top().braces++
		}
		scanner.operand = false
		scanner.index++
	case character == '}' && len(scanner.frames) > 1 && scanner.top().braces == 0:
		// The end of a template's ${} or a JSX {}: back to what holds it.
		scanner.frames = scanner.frames[:len(scanner.frames)-1]
		scanner.index++
	case character == '}' || character == ')' || character == ']':
		if len(scanner.open) == 0 {
			scanner.broken = true
			return
		}
		scanner.result.brackets[scanner.open[len(scanner.open)-1]].last = len(scanner.result.lines) - 1
		scanner.open = scanner.open[:len(scanner.open)-1]
		if character == '}' {
			scanner.top().braces--
		}
		scanner.operand = true
		scanner.index++
	case character == '<' && scanner.dialect.jsx && !scanner.operand && scanner.elementStarts():
		scanner.openElement()
	case isWordByte(character):
		start := scanner.index
		for scanner.index < len(scanner.source) && isWordByte(scanner.source[scanner.index]) {
			scanner.index++
		}
		scanner.operand = !beforeExpression[scanner.source[start:scanner.index]]
	default:
		scanner.operand = false
		scanner.index++
	}
}

// beforeExpression are the words after which an expression starts, so a /
// starts a regular expression and a < an element.
var beforeExpression = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true, "new": true,
	"delete": true, "void": true, "throw": true, "case": true, "do": true, "else": true,
	"yield": true, "await": true,
}

func isWordByte(character byte) bool {
	return character == '_' || character == '$' || character >= 0x80 ||
		(character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') ||
		(character >= '0' && character <= '9')
}

// elementStarts tells an element's < from a generic's: <T,> and <T extends
// U> are type parameters.
func (scanner *scanner) elementStarts() bool {
	next := scanner.peek(1)
	if next == '>' {
		return true // a fragment
	}
	if !isWordByte(next) || (next >= '0' && next <= '9') {
		return false
	}
	at := scanner.index + 1
	for at < len(scanner.source) && (isWordByte(scanner.source[at]) || scanner.source[at] == '.') {
		at++
	}
	rest := strings.TrimLeft(scanner.source[at:], " \t")
	return !strings.HasPrefix(rest, ",") && !strings.HasPrefix(rest, "extends ")
}

func (scanner *scanner) blockComment() {
	scanner.index += 2
	for scanner.index < len(scanner.source) {
		switch {
		case scanner.source[scanner.index] == '\n':
			scanner.newline(true)
		case strings.HasPrefix(scanner.source[scanner.index:], "*/"):
			scanner.index += 2
			return
		default:
			scanner.index++
		}
	}
	scanner.broken = true
}

// quoted skips a string; one left open ends at its line, as an editor
// shows it, so a stray quote spoils one line, not the file.
func (scanner *scanner) quoted(quote byte) {
	scanner.index++
	for scanner.index < len(scanner.source) {
		switch scanner.source[scanner.index] {
		case '\\':
			scanner.index += 2
			continue
		case quote:
			scanner.index++
			return
		case '\n':
			return
		}
		scanner.index++
	}
}

// regex skips a regular expression: a / inside a class [...] doesn't end
// it. One left open ends at its line.
func (scanner *scanner) regex() {
	scanner.index++
	class := false
	for scanner.index < len(scanner.source) {
		switch scanner.source[scanner.index] {
		case '\\':
			scanner.index += 2
			continue
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				scanner.index++
				for scanner.index < len(scanner.source) && isWordByte(scanner.source[scanner.index]) {
					scanner.index++ // flags
				}
				return
			}
		case '\n':
			return
		}
		scanner.index++
	}
}

func (scanner *scanner) template() {
	character := scanner.source[scanner.index]
	switch {
	case character == '\\':
		scanner.index += 2
	case character == '`':
		scanner.frames = scanner.frames[:len(scanner.frames)-1]
		scanner.operand = true
		scanner.index++
	case character == '$' && scanner.peek(1) == '{':
		scanner.frames = append(scanner.frames, frame{mode: modeCode})
		scanner.index += 2
	case character == '\n':
		scanner.newline(false)
	default:
		scanner.index++
	}
}

// tag scans an element's opening tag, up to its > or />.
func (scanner *scanner) tag() {
	character := scanner.source[scanner.index]
	switch {
	case character == '\n':
		scanner.newline(false)
	case character == '{':
		scanner.frames = append(scanner.frames, frame{mode: modeCode})
		scanner.index++
	case character == '"' || character == '\'':
		// An attribute's string has no escapes and may run over lines.
		scanner.index++
		for scanner.index < len(scanner.source) && scanner.source[scanner.index] != character {
			if scanner.source[scanner.index] == '\n' {
				scanner.newline(false)
				continue
			}
			scanner.index++
		}
		scanner.index++
	case character == '/' && scanner.peek(1) == '>':
		scanner.frames = scanner.frames[:len(scanner.frames)-1]
		scanner.index += 2
		scanner.elementEnded()
	case character == '>':
		scanner.top().mode = modeChildren
		scanner.index++
	default:
		scanner.index++
	}
}

// children scans an element's content, up to its closing tag.
func (scanner *scanner) children() {
	character := scanner.source[scanner.index]
	switch {
	case character == '\n':
		scanner.newline(false)
	case character == '{':
		scanner.frames = append(scanner.frames, frame{mode: modeCode})
		scanner.index++
	case character == '<' && scanner.peek(1) == '/':
		for scanner.index < len(scanner.source) && scanner.source[scanner.index] != '>' {
			if scanner.source[scanner.index] == '\n' {
				scanner.newline(false)
				continue
			}
			scanner.index++
		}
		scanner.index++
		scanner.frames = scanner.frames[:len(scanner.frames)-1]
		scanner.elementEnded()
	case character == '<':
		scanner.openElement()
	default:
		scanner.index++
	}
}

// openElement starts an element at its <, noting its tag.
func (scanner *scanner) openElement() {
	at := scanner.index + 1
	for at < len(scanner.source) && (isWordByte(scanner.source[at]) || strings.IndexByte(".:-", scanner.source[at]) >= 0) {
		at++
	}
	parent := -1
	if len(scanner.elements) > 0 {
		parent = scanner.elements[len(scanner.elements)-1]
	}
	scanner.result.elements = append(scanner.result.elements, element{
		span:   span{first: len(scanner.result.lines) - 1, last: -1},
		parent: parent,
		tag:    scanner.source[scanner.index+1 : at],
	})
	scanner.elements = append(scanner.elements, len(scanner.result.elements)-1)
	scanner.frames = append(scanner.frames, frame{mode: modeTag})
	scanner.index++
}

// elementEnded closes the innermost element and goes back to what holds
// it: in code, it was an operand.
func (scanner *scanner) elementEnded() {
	if count := len(scanner.elements); count > 0 {
		scanner.result.elements[scanner.elements[count-1]].last = len(scanner.result.lines) - 1
		scanner.elements = scanner.elements[:count-1]
	}
	if scanner.top().mode == modeCode {
		scanner.operand = true
	}
}

// statement is a unit: a statement, declaration, member, property or rule
// that starts a line in a bracket or at the top level.
type statement struct {
	// span runs from the comments and decorators above it to its last line.
	span
	// head is its first line of code.
	head int
	// container is the bracket it is directly in, -1 for the top level.
	container int
	// parent is the statement around it, -1 for none.
	parent int
	// element says it is a JSX element; tag is its name.
	element bool
	tag     string
}

// statements finds the units of a scanned source. A statement starts a
// line that starts directly in its bracket, at the least indentation of
// that bracket's lines; deeper lines continue it. Closing lines belong to
// what they close, and comments and decorators to what follows them.
func statements(source string, scan *bracketScan, dialect dialect) []statement {
	lines := strings.Split(source, "\n")
	direct := make([][]int, len(scan.brackets)+1) // by container + 1
	for line, start := range scan.lines {
		if start.code && line < len(lines) && strings.TrimSpace(lines[line]) != "" {
			direct[start.container+1] = append(direct[start.container+1], line)
		}
	}
	attached := func(line int) bool {
		if scan.lines[line].comment {
			return true
		}
		trimmed := strings.TrimSpace(lines[line])
		return strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") ||
			(dialect.lineComments && strings.HasPrefix(trimmed, "//")) ||
			(dialect.script && strings.HasPrefix(trimmed, "@"))
	}

	var all []statement
	// byContainer lists each container's statements, in order, to find the
	// statement around a bracket.
	byContainer := make([][]int, len(scan.brackets)+1)
	parentOf := make([]int, len(scan.brackets)) // the statement around a bracket
	for container := -1; container < len(scan.brackets); container++ {
		parent := -1
		if container >= 0 {
			parent = coverAt(all, byContainer[scan.brackets[container].parent+1], scan.brackets[container].first)
			if parent < 0 && scan.brackets[container].parent >= 0 {
				parent = parentOf[scan.brackets[container].parent]
			}
			parentOf[container] = parent
		}
		candidates := direct[container+1]
		indent := -1
		for _, line := range candidates {
			if !closesLine(lines[line]) && !attached(line) {
				if columns := indentOf(lines[line]); indent < 0 || columns < indent {
					indent = columns
				}
			}
		}
		if indent < 0 {
			continue
		}
		floor, end := 0, len(lines)-1
		if container >= 0 {
			bounds := scan.brackets[container]
			floor = bounds.first + 1
			end = bounds.last
			if closesLine(lines[bounds.last]) {
				end = bounds.last - 1
			}
		}
		var found []statement
		previous := ""
		for _, line := range candidates {
			// In a stylesheet, a selector list runs over lines: a line after
			// one ending in a comma continues it.
			continues := !dialect.script && strings.HasSuffix(previous, ",")
			if !attached(line) {
				previous = strings.TrimSpace(lines[line])
			}
			if continues || closesLine(lines[line]) || attached(line) || indentOf(lines[line]) != indent {
				continue
			}
			first := line
			lowest := floor
			if len(found) > 0 {
				lowest = found[len(found)-1].head + 1
			}
			for first-1 >= lowest && strings.TrimSpace(lines[first-1]) != "" && attached(first-1) &&
				scan.lines[first-1].container == container {
				first--
			}
			found = append(found, statement{span: span{first: first}, head: line, container: container, parent: parent})
		}
		for index := range found {
			last := end
			if index+1 < len(found) {
				last = found[index+1].first - 1
			}
			// Blank lines and comments at its own level after it, a section
			// heading say, belong to neither statement.
			for last > found[index].head && (strings.TrimSpace(lines[last]) == "" ||
				(attached(last) && scan.lines[last].container == container)) {
				last--
			}
			found[index].last = max(last, found[index].head)
		}
		for _, each := range found {
			byContainer[container+1] = append(byContainer[container+1], len(all))
			all = append(all, each)
		}
	}
	return all
}

// coverAt is the statement among indices whose span holds line, -1 for
// none.
func coverAt(all []statement, indices []int, line int) int {
	at := sort.Search(len(indices), func(index int) bool { return all[indices[index]].last >= line })
	if at < len(indices) && all[indices[at]].first <= line {
		return indices[at]
	}
	return -1
}

// closesLine says a line starts by closing something: its bracket, tag or
// element.
func closesLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && (strings.ContainsRune("})]", rune(trimmed[0])) || strings.HasPrefix(trimmed, "</") || strings.HasPrefix(trimmed, "/>"))
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// units are a scanned source's statements and, under them, its JSX
// elements that run over lines: a change deep in a long return shows its
// element rather than all the markup.
func units(source string, scan *bracketScan, dialect dialect) []statement {
	all := statements(source, scan, dialect)
	statementCount := len(all)
	unitOf := make([]int, len(scan.elements)) // an element's unit, -1 for one line
	for index, each := range scan.elements {
		unitOf[index] = -1
		if each.last <= each.first {
			continue
		}
		parent := -1
		if each.parent >= 0 {
			parent = unitOf[each.parent]
		} else {
			parent = innermostStatement(all[:statementCount], each.first, each.last)
		}
		unitOf[index] = len(all)
		all = append(all, statement{span: each.span, head: each.first, container: -1, parent: parent, element: true, tag: each.tag})
	}
	return all
}

// innermostStatement is the smallest unit holding lines first to last, -1
// for none. Of two the same size the later wins: it is the deeper, or an
// element over the statement that starts with it.
func innermostStatement(all []statement, first int, last int) int {
	innermost := -1
	for index, candidate := range all {
		if candidate.first <= first && candidate.last >= last &&
			(innermost < 0 || candidate.size() <= all[innermost].size()) {
			innermost = index
		}
	}
	return innermost
}

// bracketFinder finds the statements around a change.
type bracketFinder struct {
	statements []statement
	maxLines   int
}

func newBracketFinder(source string, kind Way, maxLines int) *bracketFinder {
	dialect := dialects[kind]
	scan := scanBrackets(source, dialect)
	if scan == nil {
		return nil
	}
	found := units(source, scan, dialect)
	if len(found) == 0 {
		return nil
	}
	return &bracketFinder{statements: found, maxLines: maxLines}
}

// around starts at the innermost statement holding the whole change and
// widens a level at a time while the wider one still fits the cap. The
// first line of each statement around it that didn't fit stays, so a hook
// shows under its component's line.
func (finder *bracketFinder) around(first int, last int) ([]span, bool) {
	chosen := innermostStatement(finder.statements, first, last)
	if chosen < 0 {
		return nil, false
	}
	whole := finder.statements[chosen].size() <= finder.maxLines
	if whole {
		for parent := finder.statements[chosen].parent; parent >= 0 && finder.statements[parent].size() <= finder.maxLines; parent = finder.statements[parent].parent {
			chosen = parent
		}
	}
	unit := finder.statements[chosen]
	spans := []span{unit.span}
	if !whole {
		// Even the innermost is too long: its first line names it, and
		// fixed lines show the change.
		spans = []span{{unit.head, unit.head}}
	}
	for parent := unit.parent; parent >= 0; parent = finder.statements[parent].parent {
		head := finder.statements[parent].head
		spans = append(spans, span{head, head})
	}
	return spans, whole
}

// enclosingBrackets is the innermost named unit around a line: a function,
// class, type, method, test or rule, else the top-level statement, named by
// its first line.
func enclosingBrackets(source string, kind Way, line int) (Unit, bool) {
	dialect := dialects[kind]
	scan := scanBrackets(source, dialect)
	if scan == nil {
		return Unit{}, false
	}
	all := units(source, scan, dialect)
	at := innermostStatement(all, line, line)
	if at < 0 {
		return Unit{}, false
	}
	lines := strings.Split(source, "\n")
	top := at
	for current := at; current >= 0; current = all[current].parent {
		if name := statementName(all, current, lines, dialect); name != "" {
			unit := all[current]
			return Unit{First: unit.first, Last: unit.last, Name: name}, true
		}
		top = current
	}
	unit := all[top]
	return Unit{First: unit.first, Last: unit.last, Name: headText(lines[unit.head])}, true
}

// outlineBrackets are the named units at the top level, and those directly
// in a class.
func outlineBrackets(source string, kind Way) []Unit {
	dialect := dialects[kind]
	scan := scanBrackets(source, dialect)
	if scan == nil {
		return nil
	}
	all := units(source, scan, dialect)
	lines := strings.Split(source, "\n")
	var found []Unit
	for index, each := range all {
		member := dialect.script && !each.element && inClass(all, each, lines)
		if each.parent >= 0 && !member {
			continue
		}
		if name := statementName(all, index, lines, dialect); name != "" {
			found = append(found, Unit{First: each.first, Last: each.last, Name: cut(name)})
		}
	}
	sort.SliceStable(found, func(first int, second int) bool { return found[first].First < found[second].First })
	return found
}

// headText is a statement's first line as a name: trimmed, without the
// bracket it opens.
func headText(line string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "{"))
}

var (
	functionPattern  = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:declare\s+)?(?:async\s+)?function\s*\*?\s*([\w$]+)?`)
	classPattern     = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:declare\s+)?(?:abstract\s+)?class\s+([\w$]+)`)
	typePattern      = regexp.MustCompile(`^(?:export\s+)?(?:declare\s+)?(?:const\s+)?(interface|type|enum|namespace|module)\s+([\w$.]+)\s*(?:[=<{]|extends\b|$)`)
	variablePattern  = regexp.MustCompile(`^(?:export\s+)?(?:declare\s+)?(const|let|var)\s+([\w$]+|\[[^\]]*\]|\{[^}]*\})`)
	testPattern      = regexp.MustCompile("^(describe|it|test)(?:\\.[\\w$]+)*\\s*\\(\\s*(['\"`])")
	memberPattern    = regexp.MustCompile(`^(?:(?:public|private|protected|static|async|readonly|override|abstract|declare|get|set)\s+)*\*?\s*(#?[\w$]+)\s*(?:<[^>]*>)?\s*\(`)
	arrowPattern     = regexp.MustCompile(`^(?:(?:public|private|protected|static|readonly|override)\s+)*(#?[\w$]+)\s*(?::[^=]*)?=\s*(?:async\s*)?(?:\([^)]*\)|[\w$]+)\s*(?::[^=]*)?=>`)
	defaultPattern   = regexp.MustCompile(`^export\s+default\b`)
	memberNotKeyword = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true, "function": true}
)

// statementName names a statement that is a unit worth asking about, ""
// for one that isn't.
func statementName(all []statement, index int, lines []string, dialect dialect) string {
	unit := all[index]
	if unit.element {
		// A component is worth asking about; a div is part of what holds it.
		if unit.tag != "" && (strings.Contains(unit.tag, ".") || unicode.IsUpper(rune(unit.tag[0]))) {
			return "<" + unit.tag + ">"
		}
		return ""
	}
	head := strings.TrimSpace(lines[unit.head])
	if !dialect.script {
		// A rule, named by its selectors, which may run over lines.
		var selectors []string
		for line := unit.head; line <= unit.last; line++ {
			text := strings.TrimSpace(lines[line])
			if before, _, found := strings.Cut(text, "{"); found {
				return strings.TrimSpace(strings.Join(append(selectors, before), " "))
			}
			selectors = append(selectors, text)
		}
		return ""
	}
	if match := functionPattern.FindStringSubmatch(head); match != nil {
		if match[1] == "" {
			return "function"
		}
		return "function " + match[1]
	}
	if match := classPattern.FindStringSubmatch(head); match != nil {
		return "class " + match[1]
	}
	if match := typePattern.FindStringSubmatch(head); match != nil {
		return match[1] + " " + match[2]
	}
	if match := testPattern.FindStringSubmatchIndex(head); match != nil {
		return head[match[2]:match[3]] + " \"" + quotedText(head[match[5]-1:]) + "\""
	}
	if match := variablePattern.FindStringSubmatch(head); match != nil {
		// A value is a unit at the top level; inside a function only a
		// function is, a handler or a hook, not every local.
		if unit.parent < 0 || strings.Contains(head, "=>") || strings.Contains(head, "function") {
			return match[1] + " " + match[2]
		}
		return ""
	}
	if inClass(all, unit, lines) {
		if match := arrowPattern.FindStringSubmatch(head); match != nil {
			return "method " + match[1]
		}
		if match := memberPattern.FindStringSubmatch(head); match != nil && !memberNotKeyword[match[1]] {
			if match[1] == "constructor" {
				return "constructor"
			}
			return "method " + match[1]
		}
	}
	if unit.parent < 0 && defaultPattern.MatchString(head) {
		return "export default"
	}
	return ""
}

// inClass says a statement is a member of a class: the statement around
// its bracket declares one.
func inClass(all []statement, unit statement, lines []string) bool {
	if unit.parent < 0 {
		return false
	}
	return classPattern.MatchString(strings.TrimSpace(lines[all[unit.parent].head]))
}

// quotedText is the text of the string literal text starts with, up to its
// closing quote or the end of the line.
func quotedText(text string) string {
	quote := text[0]
	var result strings.Builder
	for index := 1; index < len(text); index++ {
		switch text[index] {
		case '\\':
			if index+1 < len(text) {
				index++
				result.WriteByte(text[index])
			}
			continue
		case quote:
			return result.String()
		}
		result.WriteByte(text[index])
	}
	return result.String()
}
