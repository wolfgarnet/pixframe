package units

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestScanBrackets checks what must not count as a bracket: each source
// balances only when the scanner skips it.
func TestScanBrackets(t *testing.T) {
	testCases := []struct {
		name    string
		kind    way
		source  string
		balance bool
	}{
		{name: "plain", kind: script, source: "f(a[0], { b: 1 });", balance: true},
		{name: "unbalanced", kind: script, source: "f(a;", balance: false},
		{name: "a closer too many", kind: script, source: "f());", balance: false},
		{name: "brackets in strings", kind: script, source: `const a = "(" + '[' + "\"{";`, balance: true},
		{name: "brackets in comments", kind: script, source: "// (\n/* { [ */\nf();", balance: true},
		{name: "a regular expression", kind: script, source: "const re = /[(\\/]+/g;", balance: true},
		{name: "division is not a regular expression", kind: script, source: "const half = (a) / (b) / 2;", balance: true},
		{name: "a regular expression after return", kind: script, source: "function f() { return /}/.test(x); }", balance: true},
		{name: "a template literal", kind: script, source: "const s = `( ${f({ a: [1] })} [`;", balance: true},
		{name: "a template within a template", kind: script, source: "const s = `a ${`b ${c} (`} d`;", balance: true},
		{name: "an apostrophe in JSX text", kind: scriptJSX, source: "const a = <p>Don't (stop</p>;", balance: true},
		{name: "JSX attributes and expressions", kind: scriptJSX, source: "const a = <A b=\"(\" c={{ d: [1] }}>{x ? <B /> : \"}\"}</A>;", balance: true},
		{name: "a fragment", kind: scriptJSX, source: "return <><p>it's</p></>;", balance: true},
		{name: "a generic arrow in TSX", kind: scriptJSX, source: "const f = <T,>(x: T) => [x];", balance: true},
		{name: "a comparison is no element", kind: scriptJSX, source: "if (a < b) { f(); }", balance: true},
		{name: "a TypeScript cast is no element", kind: script, source: "const a = <Foo>(b);", balance: true},
		{name: "a URL in CSS is no comment", kind: css, source: ".a { background: url(http://x/y.png); }", balance: true},
		{name: "a line comment in SCSS", kind: scss, source: "// {\n.a { b: c; }", balance: true},
		{name: "an unclosed block comment", kind: script, source: "/* (", balance: false},
		{name: "an unclosed element", kind: scriptJSX, source: "const a = <p>open", balance: false},
		{name: "an unclosed template", kind: script, source: "const a = `open", balance: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			scan := scanBrackets(testCase.source, dialects[testCase.kind])
			assert.Equal(t, testCase.balance, scan != nil)
		})
	}
}

// TestScanLineStarts checks which lines start in plain code: only those may
// start a statement.
func TestScanLineStarts(t *testing.T) {
	source := strings.Join([]string{
		"const a = `one", // 0
		"two`;",          // 1: in a template
		"/* three",       // 2
		"four */",        // 3: in a comment
		"const b = (",    // 4
		"  <p>",          // 5
		"five",           // 6: JSX text
		"  </p>",         // 7
		");",             // 8
	}, "\n")
	scan := scanBrackets(source, dialects[scriptJSX])
	require.NotNil(t, scan)
	var code, comment []int
	for line, start := range scan.lines {
		if start.code {
			code = append(code, line)
		}
		if start.comment {
			comment = append(comment, line)
		}
	}
	assert.Equal(t, []int{0, 2, 4, 5, 8}, code)
	assert.Equal(t, []int{3}, comment)
}

// component is a small TSX file; each line's index is in its comment.
var component = []string{
	" import { useState } from \"react\";", // 0
	" ",                                    // 1
	" /** Shows a count. */",               // 2
	" export function Counter({ start }: Props) {",  // 3
	"   const [count, setCount] = useState(start);", // 4
	" ",                                // 5
	"   const increase = () => {",      // 6
	"     setCount(count + 1);",        // 7
	"   };",                            // 8
	" ",                                // 9
	"   return (",                      // 10
	"     <button onClick={increase}>", // 11
	"       Don't stop: {count}",       // 12
	"     </button>",                   // 13
	"   );",                            // 14
	" }",                               // 15
	" ",                                // 16
	" export type Props = {",           // 17
	"   start: number;",                // 18
	" };",                              // 19
}

func TestEnclosingBrackets(t *testing.T) {
	source := strings.Join([]string{
		"import { a } from \"a\";",               // 0
		"",                                       // 1
		"// Counts.",                             // 2
		"export function Counter() {",            // 3
		"  const [count] = useState(0);",         // 4
		"  const increase = useCallback(() => {", // 5
		"    setCount(count + 1);",               // 6
		"  }, [count]);",                         // 7
		"  return <p>{count}</p>;",               // 8
		"}",                                      // 9
		"",                                       // 10
		"export class Store {",                   // 11
		"  private items: Item[] = [];",          // 12
		"  async save(item: Item) {",             // 13
		"    this.items.push(item);",             // 14
		"  }",                                    // 15
		"  reset = () => {",                      // 16
		"    this.items = [];",                   // 17
		"  };",                                   // 18
		"}",                                      // 19
		"",                                       // 20
		"describe(\"Store\", () => {",            // 21
		"  it('keeps what\\'s saved', () => {",   // 22
		"    expect(1).toBe(1);",                 // 23
		"  });",                                  // 24
		"});",                                    // 25
		"",                                       // 26
		"export interface Item {",                // 27
		"  id: string;",                          // 28
		"}",                                      // 29
		"export const routes = [",                // 30
		"  \"/a\",",                              // 31
		"];",                                     // 32
		"export default defineConfig({",          // 33
		"  plugins: [],",                         // 34
		"});",                                    // 35
		"window.addEventListener(\"x\", f);",     // 36
	}, "\n")
	testCases := []struct {
		name string
		line int
		want Unit
		ok   bool
	}{
		{"an import is its own statement", 0, Unit{First: 0, Last: 0, Name: "import { a } from \"a\";"}, true},
		{"a blank line is in none", 1, Unit{}, false},
		{"a comment belongs to its function", 2, Unit{First: 2, Last: 9, Name: "function Counter"}, true},
		{"a local value is its function's", 4, Unit{First: 2, Last: 9, Name: "function Counter"}, true},
		{"a handler is a unit", 6, Unit{First: 5, Last: 7, Name: "const increase"}, true},
		{"its closing line too", 7, Unit{First: 5, Last: 7, Name: "const increase"}, true},
		{"JSX is its function's", 8, Unit{First: 2, Last: 9, Name: "function Counter"}, true},
		{"a property is its class's", 12, Unit{First: 11, Last: 19, Name: "class Store"}, true},
		{"a method", 14, Unit{First: 13, Last: 15, Name: "method save"}, true},
		{"an arrow property is a method", 17, Unit{First: 16, Last: 18, Name: "method reset"}, true},
		{"a test, its name whole", 23, Unit{First: 22, Last: 24, Name: "it \"keeps what's saved\""}, true},
		{"a describe", 21, Unit{First: 21, Last: 25, Name: "describe \"Store\""}, true},
		{"an interface", 28, Unit{First: 27, Last: 29, Name: "interface Item"}, true},
		{"a top-level value", 31, Unit{First: 30, Last: 32, Name: "const routes"}, true},
		{"a default export", 34, Unit{First: 33, Last: 35, Name: "export default"}, true},
		{"another statement, by its line", 36, Unit{First: 36, Last: 36, Name: "window.addEventListener(\"x\", f);"}, true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			unit, ok := Enclosing("a.tsx", source, testCase.line, 4)
			assert.Equal(t, testCase.ok, ok)
			assert.Equal(t, testCase.want, unit)
		})
	}
}

func TestEnclosingCSS(t *testing.T) {
	source := strings.Join([]string{
		"/* Buttons */",                 // 0
		".button,",                      // 1
		".link:hover {",                 // 2
		"  color: red;",                 // 3
		"}",                             // 4
		"@media (max-width: 600px) {",   // 5
		"  .button {",                   // 6
		"    background: url(//x.png);", // 7
		"  }",                           // 8
		"}",                             // 9
	}, "\n")
	unit, ok := Enclosing("a.css", source, 7, 4)
	require.True(t, ok)
	assert.Equal(t, Unit{First: 6, Last: 8, Name: ".button"}, unit)

	unit, ok = Enclosing("a.css", source, 3, 4)
	require.True(t, ok)
	assert.Equal(t, 0, unit.First, "the comment above belongs to the rule")
	assert.Equal(t, ".button, .link:hover", unit.Name, "a selector list over lines, whole")
}

func TestScanElements(t *testing.T) {
	source := strings.Join([]string{
		"const a = (",                // 0
		"  <Dialog open>",            // 1
		"    <>",                     // 2
		"      <p>it's {x}</p>",      // 3
		"      <Input",               // 4
		"        value={v}",          // 5
		"      />",                   // 6
		"    </>",                    // 7
		"    {items.map((item) => (", // 8
		"      <Row key={item} />",   // 9
		"    ))}",                    // 10
		"  </Dialog>",                // 11
		");",                         // 12
	}, "\n")
	scan := scanBrackets(source, dialects[scriptJSX])
	require.NotNil(t, scan)
	assert.Equal(t, []element{
		{span: span{1, 11}, parent: -1, tag: "Dialog"},
		{span: span{2, 7}, parent: 0, tag: ""},
		{span: span{3, 3}, parent: 1, tag: "p"},
		{span: span{4, 6}, parent: 1, tag: "Input"},
		{span: span{9, 9}, parent: 0, tag: "Row"},
	}, scan.elements)
}

// page is a component whose markup is longer than its statements.
var page = []string{
	" export function Page() {",          // 0
	"   const [open] = useState(false);", // 1
	"   return (",                        // 2
	"     <Layout>",                      // 3
	"       <Header title=\"x\" />",      // 4
	"       <section>",                   // 5
	"         <h1>Title</h1>",            // 6
	"         <p>Text</p>",               // 7
	"       </section>",                  // 8
	"       <Footer />",                  // 9
	"     </Layout>",                     // 10
	"   );",                              // 11
	" }",                                 // 12
}

func TestEnclosingElements(t *testing.T) {
	source := strings.Join([]string{
		"export function Page() {", // 0
		"  return (",               // 1
		"    <Dialog>",             // 2
		"      <div>",              // 3
		"        <p>a</p>",         // 4
		"      </div>",             // 5
		"    </Dialog>",            // 6
		"  );",                     // 7
		"}",                        // 8
		"const Plain = () => (",    // 9
		"  <div>",                  // 10
		"    <span>b</span>",       // 11
		"  </div>",                 // 12
		");",                       // 13
	}, "\n")
	testCases := []struct {
		name string
		line int
		want Unit
	}{
		{"in a div in a component, the component", 4, Unit{First: 2, Last: 6, Name: "<Dialog>"}},
		{"the component's own line", 2, Unit{First: 2, Last: 6, Name: "<Dialog>"}},
		{"a div alone is no unit: its function", 11, Unit{First: 9, Last: 13, Name: "const Plain"}},
		{"the return line, the function", 1, Unit{First: 0, Last: 8, Name: "function Page"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			unit, ok := Enclosing("a.tsx", source, testCase.line, 4)
			require.True(t, ok)
			assert.Equal(t, testCase.want, unit)
		})
	}
}
