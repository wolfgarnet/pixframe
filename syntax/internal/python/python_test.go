package python

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// written writes tokens as their texts, a letter for the kind before each;
// a logical line's end is "/".
func written(source string) string {
	var parts []string
	for _, token := range Tokens(source) {
		if token.Kind == Newline {
			parts = append(parts, "/")
			continue
		}
		parts = append(parts, string("/ndsco."[token.Kind])+source[token.Start:token.End])
	}
	return strings.Join(parts, " ")
}

func TestTokens(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"names, numbers and operators", "x1 = 0x1F + 1_0.5e-3j", "nx1 o= d0x1F o+ d1_0.5e-3j"},
		{"hexadecimal ends before a sign", "0xE+1", "d0xE o+ d1"},
		{"a name in letters of any kind", "blåbær = ø", "nblåbær o= nø"},
		{"long operators", "a **= b // c := d -> ...", "na o**= nb o// nc o:= nd o-> o..."},
		{"lines in brackets are one", "f(\n  a, # c\n  b)\nc", "nf .( na ., c# c nb .) / nc"},
		{"a line continued", "a + \\\n  b\nc", "na o+ nb / nc"},
		{"a line continued, carriage returns", "a + \\\r\n  b\r\nc # d\r\n", "na o+ nb / nc c# d /"},
		{"a string with a quote escaped", `'a\'b' "#"`, `s'a\'b' s"#"`},
		{"a raw string", `r"\d\"" x`, `sr"\d\"" nx`},
		{"a string over lines", "\"\"\"a\n\"b\" (\n\"\"\"\nc", "s\"\"\"a\n\"b\" (\n\"\"\" / nc"},
		{"a string left open ends at its line", "a = 'b\nc", "na o= s'b / nc"},
		{"a name before a string that is no prefix", `in"a"`, `nin s"a"`},
		{"fields", `f"a {b.c!r:>10} {{d}}" e`, `sf"a  .{ nb .. nc o! nr .: s>10 .} s {{d}}" ne`},
		{"a field in a format", `f"{a:{b}.2f}"`, `sf" .{ na .: .{ nb .} s.2f .} s"`},
		{"brackets and quotes in a field", `f"{a["b"]:x}"`, `sf" .{ na .[ s"b" .] .: sx .} s"`},
		{"a character by its name", `f"\N{EM DASH}{a}"`, `sf"\N{EM DASH} .{ na .} s"`},
		{"a field left open ends at its line", "f'{a\nb", "sf' .{ na / nb"},
		{"a format left open", "f'{a:x' b\nc", "sf' .{ na .: sx s' nb / nc"},
		{"a bracket left open ends at a statement", "a = (b,\ndef c(): pass", "na o= .( nb ., / ndef nc .( .) .: npass"},
		{"and at an async one", "a = (b\nasync def c(): pass", "na o= .( nb / nasync ndef nc .( .) .: npass"},
		{"but not at async for", "[a\nasync for a in b]\nc", ".[ na nasync nfor na nin nb .] / nc"},
		{"brackets closed too often", "a))\nb", "na .) .) / nb"},
		{"bytes that are no text", "a \xff b", "na nb"},
		{"a page's end", "a\n\f\nb", "na / / nb"},
		{"nothing", "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, written(test.source))
		})
	}
}

func FuzzTokens(f *testing.F) {
	for _, seed := range []string{"f\"{a:{b}}\"", "f'''{\n(''' )", "(\nclass\n\\", "rb'\\", "f'\\N{", "async"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		end := 0
		for _, token := range Tokens(source) {
			// A line ended for a statement's sake is the byte before it.
			if token.Start < end || token.End <= token.Start || token.End > len(source) {
				t.Fatalf("token %v after %d in %q", token, end, source)
			}
			end = token.End
		}
	})
}
