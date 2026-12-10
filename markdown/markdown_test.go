package markdown

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// style marks each colour with a letter, so expectations stay readable.
var style = Style{Heading: "H", Strong: "S", Emphasis: "E", Code: "C", Link: "L", Dim: "D"}

func tag(name string, text string) string { return "[color=" + name + "]" + text + "[/color]" }

func TestInline(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"plain", "just text", "just text"},
		{"strong", "a **bold** b", "a " + tag("S", "bold") + " b"},
		{"strong underscores", "__bold__", tag("S", "bold")},
		{"emphasis", "an *em* word", "an " + tag("E", "em") + " word"},
		{"emphasis underscores", "an _em_ word", "an " + tag("E", "em") + " word"},
		{"snake_case stays", "call some_function_name now", "call some_function_name now"},
		{"a lone star stays", "2 * 3 = 6", "2 * 3 = 6"},
		{"strong holding emphasis keeps one colour", "**a *b* c**", tag("S", "a b c")},
		{"code", "run `go test` now", "run " + tag("C", "go test") + " now"},
		{"code keeps marks", "`a *b* c`", tag("C", "a *b* c")},
		{"double backtick code", "``a ` b``", tag("C", "a ` b")},
		{"strikethrough", "~~old~~ new", tag("D", "old") + " new"},
		{"link", "see [the docs](https://example.com/docs)", "see " + tag("L", "the docs") + tag("D", " (https://example.com/docs)")},
		{"link to itself", "[https://example.com](https://example.com)", tag("L", "https://example.com")},
		{"link to an anchor", "[below](#usage)", tag("L", "below")},
		{"autolink", "<https://example.com>", tag("L", "https://example.com")},
		{"bare URL", "at https://example.com/a. Then", "at " + tag("L", "https://example.com/a") + ". Then"},
		{"image", "![logo](logo.png)", tag("D", "[image: logo]")},
		{"HTML image", `<img width="200" alt="Screenshot" src="a.png">`, tag("D", "[image: Screenshot]")},
		{"mention", "thanks @alice", "thanks " + tag("L", "@alice")},
		{"issue reference", "fixes #123.", "fixes " + tag("L", "#123") + "."},
		{"no mention inside a word", "mail a@b.c", "mail a@b.c"},
		{"team mention", "cc @org/team-a", "cc " + tag("L", "@org/team-a")},
		{"a hash and letters is no reference", "colour #fff", "colour #fff"},
		{"escapes", `\*not em\*`, "*not em*"},
		{"HTML tags dropped", "a <b>bold</b> b<br>", "a bold b"},
		{"BBCode in text is kept as text", "[color=#ff0000]red[/color]", "[ color=#ff0000]red[ /color]"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, Render(test.source, style))
		})
	}
}

func TestBlocks(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"top heading is underlined", "# Summary", []string{tag("H", "Summary"), tag("D", "═══════")}},
		{"other headings are not", "text\n### Notes ###", []string{"text", "", tag("H", "Notes")}},
		{"setext heading", "Summary\n=======", []string{tag("H", "Summary"), tag("D", "═══════")}},
		{"setext second level", "Notes\n-----", []string{tag("H", "Notes")}},
		{"bullets", "- one\n* two\n  + nested", []string{tag("D", "•") + " one", tag("D", "•") + " two", "  " + tag("D", "•") + " nested"}},
		{"task list", "- [ ] todo\n- [x] done", []string{tag("D", "[ ]") + " todo", tag("D", "[x]") + " done"}},
		{"ordered", "1. first\n2) second", []string{tag("D", "1.") + " first", tag("D", "2)") + " second"}},
		{"quote", "> quoted **text**", []string{tag("D", "│ ") + "quoted " + tag("S", "text")}},
		{"rule", "---", []string{tag("D", strings.Repeat("─", ruleWidth))}},
		{"a list item is not a setext heading", "- item\n---", []string{tag("D", "•") + " item", tag("D", strings.Repeat("─", ruleWidth))}},
		{"code block", "```go\nx := *y\n```\nafter", []string{tag("C", "    x := *y"), "after"}},
		{"unclosed code block runs to the end", "~~~\ncode", []string{tag("C", "    code")}},
		{"comments dropped", "<!-- template\nhint -->\nreal", []string{"real"}},
		{"line breaks kept", "one\ntwo", []string{"one", "two"}},
		{"blank lines collapse", "one\n\n\n\ntwo\n\n", []string{"one", "", "two"}},
		{"tag-only lines dropped", "<details>\n<summary>More</summary>\n\ninside\n</details>", []string{"More", "", "inside"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, strings.Join(test.want, "\n"), Render(test.source, style))
		})
	}
}

func TestText(t *testing.T) {
	assert.Equal(t, tag("D", "› why *not*?"), Text("› why *not*?", "D"), "no Markdown read")
	assert.Equal(t, tag("D", "[\u00a0link]x"), Text("[link]x", "D"))
	assert.Equal(t, "as is", Text("as is", ""))
}

func TestTable(t *testing.T) {
	source := "| Name | Value |\n|------|:-----:|\n| a | `x\\|y` |\n| longer | 2 |"
	lines := strings.Split(Render(source, style), "\n")
	assert.Len(t, lines, 4)
	assert.Equal(t, tag("S", "Name")+"  "+tag("D", " │ ")+tag("S", "Value"), lines[0], "columns padded to the widest")
	assert.Equal(t, tag("D", "───────┼──────"), lines[1])
	assert.Equal(t, "a     "+tag("D", " │ ")+tag("C", "x|y"), lines[2], "an escaped pipe stays in its cell")
	assert.Equal(t, "longer"+tag("D", " │ ")+"2", lines[3])
}

func TestKeepBrackets(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"a bracket and a space keep their width", "[ / ]", "[ / ]"},
		{"a bracket before a letter", "[x]", "[ x]"},
		{"no bracket", "ctrl+c", "ctrl+c"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, KeepBrackets(test.value))
		})
	}
}
