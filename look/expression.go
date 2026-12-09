package look

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// A colour in a settings file is an expression:
//
//	"#rrggbb" or "#rrggbbaa"   hex, quoted inside a call or not
//	accent, syntax.keyword     another colour of the theme, or a palette entry
//	mix(a, b, 25%)             25% of the way from a to b
//	alpha(a, 40%)              a, 40% opaque
//	lighten(a, 10%)            a, lighter by 10% of the scale
//	darken(a, 10%)             a, darker by 10% of the scale
//
// Calls nest. mix, lighten and darken work in OKLab.

// colourFunctions are the calls an expression can make: the arguments they
// take, a colour or an amount each, and what they give.
var colourFunctions = map[string]struct {
	arguments []argumentKind
	apply     func(colours []color.NRGBA, amount float64) color.NRGBA
}{
	"mix": {[]argumentKind{colourArgument, colourArgument, amountArgument}, func(colours []color.NRGBA, amount float64) color.NRGBA {
		return mixColours(colours[0], colours[1], amount)
	}},
	"alpha": {[]argumentKind{colourArgument, amountArgument}, func(colours []color.NRGBA, amount float64) color.NRGBA {
		colour := colours[0]
		colour.A = uint8(amount*255 + 0.5)
		return colour
	}},
	"lighten": {[]argumentKind{colourArgument, amountArgument}, func(colours []color.NRGBA, amount float64) color.NRGBA {
		return lightenColour(colours[0], amount)
	}},
	"darken": {[]argumentKind{colourArgument, amountArgument}, func(colours []color.NRGBA, amount float64) color.NRGBA {
		return lightenColour(colours[0], -amount)
	}},
}

type argumentKind int

const (
	colourArgument argumentKind = iota
	amountArgument
)

// expressionHelp ends an error in an expression, saying what one can be.
const expressionHelp = `write "#rrggbb", a colour's name, or mix, alpha, lighten or darken`

// lookup gives the colour a name stands for in an expression.
type lookup func(name string) (color.NRGBA, error)

// evaluate works out the colour an expression gives, asking find for the
// colours it names.
func evaluate(text string, find lookup) (color.NRGBA, error) {
	parse := &expressionParser{text: text, find: find}
	colour, err := parse.colour()
	if err != nil {
		return color.NRGBA{}, err
	}
	parse.skipSpace()
	if parse.position < len(parse.text) {
		return color.NRGBA{}, fmt.Errorf("%q: %q after the colour is not understood", text, parse.text[parse.position:])
	}
	return colour, nil
}

type expressionParser struct {
	text     string
	position int
	find     lookup
}

func (parse *expressionParser) skipSpace() {
	for parse.position < len(parse.text) && unicode.IsSpace(rune(parse.text[parse.position])) {
		parse.position++
	}
}

func (parse *expressionParser) peek() byte {
	if parse.position < len(parse.text) {
		return parse.text[parse.position]
	}
	return 0
}

// colour reads a hex colour, a name, or a call.
func (parse *expressionParser) colour() (color.NRGBA, error) {
	parse.skipSpace()
	switch next := parse.peek(); {
	case next == '"':
		end := strings.IndexByte(parse.text[parse.position+1:], '"')
		if end < 0 {
			return color.NRGBA{}, fmt.Errorf("%q: a quote is not closed", parse.text)
		}
		inner := parse.text[parse.position+1 : parse.position+1+end]
		parse.position += end + 2
		return ParseColour(inner)
	case next == '#':
		start := parse.position
		parse.position++
		for parse.position < len(parse.text) && isHexDigit(parse.text[parse.position]) {
			parse.position++
		}
		return ParseColour(parse.text[start:parse.position])
	case isNameCharacter(next) && !isDigit(next):
		name := parse.name()
		parse.skipSpace()
		if parse.peek() == '(' {
			return parse.call(name)
		}
		return parse.find(name)
	case next == 0:
		return color.NRGBA{}, fmt.Errorf("%q: a colour is missing; %s", parse.text, expressionHelp)
	default:
		return color.NRGBA{}, fmt.Errorf("%q is not a colour; %s", parse.text, expressionHelp)
	}
}

func (parse *expressionParser) name() string {
	start := parse.position
	for parse.position < len(parse.text) && isNameCharacter(parse.text[parse.position]) {
		parse.position++
	}
	return parse.text[start:parse.position]
}

// call reads a call's arguments, after its name, and applies it.
func (parse *expressionParser) call(name string) (color.NRGBA, error) {
	function, ok := colourFunctions[name]
	if !ok {
		return color.NRGBA{}, fmt.Errorf("%q: there is no %s(…); use mix, alpha, lighten or darken", parse.text, name)
	}
	parse.position++ // (
	var colours []color.NRGBA
	amount := 0.0
	for index, kind := range function.arguments {
		if index > 0 {
			parse.skipSpace()
			if parse.peek() != ',' {
				return color.NRGBA{}, fmt.Errorf("%q: %s takes %d arguments", parse.text, name, len(function.arguments))
			}
			parse.position++
		}
		switch kind {
		case colourArgument:
			colour, err := parse.colour()
			if err != nil {
				return color.NRGBA{}, err
			}
			colours = append(colours, colour)
		case amountArgument:
			value, err := parse.amount()
			if err != nil {
				return color.NRGBA{}, fmt.Errorf("%q: %s: %w", parse.text, name, err)
			}
			amount = value
		}
	}
	parse.skipSpace()
	if parse.peek() != ')' {
		return color.NRGBA{}, fmt.Errorf("%q: %s takes %d arguments, then )", parse.text, name, len(function.arguments))
	}
	parse.position++
	return function.apply(colours, amount), nil
}

// amount reads a percentage, as 25%, and gives it from 0 to 1.
func (parse *expressionParser) amount() (float64, error) {
	parse.skipSpace()
	start := parse.position
	for parse.position < len(parse.text) && (isDigit(parse.text[parse.position]) || parse.text[parse.position] == '.') {
		parse.position++
	}
	if parse.peek() != '%' {
		return 0, errNotPercent
	}
	parse.position++
	return Percent(parse.text[start:parse.position])
}

// errNotPercent is a percentage written wrong.
var errNotPercent = errors.New("write an amount as a percentage from 0% to 100%, as 25%")

// Percent reads "25%" and gives 0.25.
func Percent(text string) (float64, error) {
	digits, ok := strings.CutSuffix(strings.TrimSpace(text), "%")
	if !ok {
		return 0, errNotPercent
	}
	value, err := strconv.ParseFloat(digits, 64)
	if err != nil || value < 0 || value > 100 {
		return 0, errNotPercent
	}
	return value / 100, nil
}

// FormatPercent writes an amount from 0 to 1 as Percent reads it, to a
// tenth of a percent.
func FormatPercent(amount float64) string {
	return strconv.FormatFloat(math.Round(amount*1000)/10, 'f', -1, 64) + "%"
}

func isDigit(character byte) bool { return character >= '0' && character <= '9' }

func isHexDigit(character byte) bool {
	return isDigit(character) || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')
}

// isNameCharacter is a character a name can hold: syntax.keyword has a dot.
func isNameCharacter(character byte) bool {
	return isDigit(character) || character == '_' || character == '-' || character == '.' ||
		(character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

// nameSpan is where a name an expression refers to sits in it.
type nameSpan struct {
	start, end int
}

// nameSpans finds the names an expression refers to: not the functions it
// calls, nor what is inside quotes or hex. It reads any text, valid or not.
func nameSpans(text string) []nameSpan {
	var spans []nameSpan
	for position := 0; position < len(text); {
		character := text[position]
		switch {
		case character == '"':
			end := strings.IndexByte(text[position+1:], '"')
			if end < 0 {
				return spans
			}
			position += end + 2
		case character == '#':
			position++
			for position < len(text) && isHexDigit(text[position]) {
				position++
			}
		case isDigit(character):
			for position < len(text) && (isDigit(text[position]) || text[position] == '.') {
				position++
			}
		case isNameCharacter(character):
			start := position
			for position < len(text) && isNameCharacter(text[position]) {
				position++
			}
			after := position
			for after < len(text) && unicode.IsSpace(rune(text[after])) {
				after++
			}
			if after >= len(text) || text[after] != '(' {
				spans = append(spans, nameSpan{start, position})
			}
		default:
			position++
		}
	}
	return spans
}

// References are the names an expression refers to, in order.
func References(text string) []string {
	var names []string
	for _, span := range nameSpans(text) {
		names = append(names, text[span.start:span.end])
	}
	return names
}

// Rename writes an expression with every reference to old made to new.
func Rename(text string, old string, new string) string {
	spans := nameSpans(text)
	for index := len(spans) - 1; index >= 0; index-- {
		span := spans[index]
		if text[span.start:span.end] == old {
			text = text[:span.start] + new + text[span.end:]
		}
	}
	return text
}
