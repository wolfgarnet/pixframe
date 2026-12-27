package markdown

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCutIntoBlocks(t *testing.T) {
	source := "# Title\n\nA paragraph.\n\n```go\nfunc main() {}\n```\n\nBetween.\n\n```mermaid\ngraph TD\n  A --> B\n```\n~~~\nopen to the end"
	assert.Equal(t, []Block{
		{Kind: TextBlock, Source: "# Title\n\nA paragraph.", Line: 1},
		{Kind: CodeBlock, Source: "```go\nfunc main() {}\n```", Line: 5, Language: "go"},
		{Kind: TextBlock, Source: "Between.", Line: 9},
		{Kind: DiagramBlock, Source: "graph TD\n  A --> B", Line: 11, Language: "mermaid"},
		{Kind: CodeBlock, Source: "~~~\nopen to the end", Line: 15},
	}, Blocks(source))
	assert.Empty(t, Blocks("\n\n"))
	assert.Equal(t, []Block{{Kind: CodeBlock, Source: "```mermaid\ngraph TD\n  A -->", Line: 1, Language: "mermaid"}},
		Blocks("```mermaid\ngraph TD\n  A -->"), "a diagram still being written is code")
	assert.Equal(t, []Block{{Kind: DiagramBlock, Source: "graph LR", Line: 1, Language: "mermaid"}}[0].Kind,
		Blocks("``` Mermaid {.class}\ngraph LR\n```")[0].Kind, "the language read as written, cased any way")
}

func TestClickableLinks(t *testing.T) {
	var targets []string
	style := Style{Link: "#0000ff", Dim: "#888888", Targets: &targets}
	shown := Render("See [the guide](docs/guide.md), <https://example.com> and https://go.dev/x.", style)
	assert.Equal(t, "See [link=0]the guide[/link], [link=1]https://example.com[/link] and [link=2]https://go.dev/x[/link].", shown)
	assert.Equal(t, []string{"docs/guide.md", "https://example.com", "https://go.dev/x"}, targets)

	plain := Render("See [the guide](docs/guide.md).", Style{Link: "#0000ff", Dim: "#888888"})
	assert.Equal(t, "See [color=#0000ff]the guide[/color][color=#888888] (docs/guide.md)[/color].", plain, "not clickable: the address shows")
}
