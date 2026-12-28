package syntax

import "strings"

// highlightJSON colours keys, strings, numbers and the literals true, false
// and null. It forgives what strict JSON refuses — comments, trailing commas,
// broken lines — since files mapped to JSON by name often carry them.
func highlightJSON(source string, lines *liner) {
	type pending struct {
		start int
		end   int
		valid bool
	}
	// A string is a key when a colon follows it, so it waits for the next
	// token before taking a colour.
	var lastString pending
	flush := func(key bool) {
		if !lastString.valid {
			return
		}
		kind := String
		if key {
			kind = Function
		}
		lines.add(lastString.start, lastString.end, kind)
		lastString.valid = false
	}

	for index := 0; index < len(source); {
		character := source[index]
		switch {
		case character == ' ' || character == '\t' || character == '\n' || character == '\r':
			index++
		case character == '"':
			flush(false)
			end := jsonStringEnd(source, index)
			lastString = pending{start: index, end: end, valid: true}
			index = end
		case strings.HasPrefix(source[index:], "//"):
			end := len(source)
			if newline := strings.IndexByte(source[index:], '\n'); newline >= 0 {
				end = index + newline
			}
			// Spans go in order, so a key with a comment before its colon,
			// which is rare, colours as a string.
			flush(false)
			lines.add(index, end, Comment)
			index = end
		case strings.HasPrefix(source[index:], "/*"):
			end := len(source)
			if close := strings.Index(source[index+2:], "*/"); close >= 0 {
				end = index + 2 + close + 2
			}
			flush(false)
			lines.add(index, end, Comment)
			index = end
		case character == ':':
			flush(true)
			lines.addAs(index, index+1, Punctuation, Plain)
			index++
		case character == '{' || character == '}' || character == '[' || character == ']' || character == ',':
			flush(false)
			lines.addAs(index, index+1, Punctuation, Plain)
			index++
		case character == '-' || (character >= '0' && character <= '9'):
			flush(false)
			end := index + 1
			for end < len(source) && isNumberPart(source[end]) {
				end++
			}
			lines.add(index, end, Number)
			index = end
		case isLetter(character):
			flush(false)
			end := index + 1
			for end < len(source) && isLetter(source[end]) {
				end++
			}
			switch source[index:end] {
			case "true", "false", "null":
				lines.addAs(index, end, Constant, Builtin)
			}
			index = end
		default:
			flush(false)
			index++
		}
	}
	flush(false)
}

// jsonStringEnd is the end of the string starting at start: past its closing
// quote, or at the end of the line when it has none.
func jsonStringEnd(source string, start int) int {
	for index := start + 1; index < len(source); index++ {
		switch source[index] {
		case '\\':
			if index+1 < len(source) && source[index+1] != '\n' {
				index++
			}
		case '"':
			return index + 1
		case '\n':
			return index
		}
	}
	return len(source)
}

func isNumberPart(character byte) bool {
	return (character >= '0' && character <= '9') || character == '.' ||
		character == 'e' || character == 'E' || character == '+' || character == '-'
}

func isLetter(character byte) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || character == '_'
}
