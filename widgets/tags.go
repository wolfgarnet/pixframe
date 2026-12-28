package widgets

import "strings"

// TagSpan is a run of the tags drawn in front of a value, in one colour:
// a tag's name, in the theme's tag colour, or the brackets, commas and
// spaces around the names, in the text's own colour.
type TagSpan struct {
	Text string
	Tag  bool
}

// TagSpans are tags as drawn in front of a value, "[resent, frozen] ",
// in their runs; none for no tags.
func TagSpans(tags []string) []TagSpan {
	if len(tags) == 0 {
		return nil
	}
	spans := []TagSpan{{Text: "["}}
	for index, tag := range tags {
		if index > 0 {
			spans = append(spans, TagSpan{Text: ", "})
		}
		spans = append(spans, TagSpan{Text: tag, Tag: true})
	}
	return append(spans, TagSpan{Text: "] "})
}

// TagsPrefix is the tags as drawn in front of a value, as one text.
func TagsPrefix(tags []string) string {
	var prefix strings.Builder
	for _, span := range TagSpans(tags) {
		prefix.WriteString(span.Text)
	}
	return prefix.String()
}

// SplitTags splits a line that starts with the tags' prefix, perhaps cut
// or wrapped short of it, into the prefix's runs the line holds and the
// rest of the line, such as the value or an ellipsis.
func SplitTags(line string, tags []string) ([]TagSpan, string) {
	runes := []rune(line)
	at := 0
	var spans []TagSpan
	for _, span := range TagSpans(tags) {
		start := at
		for _, character := range span.Text {
			if at >= len(runes) || runes[at] != character {
				break
			}
			at++
		}
		if at > start {
			spans = append(spans, TagSpan{Text: string(runes[start:at]), Tag: span.Tag})
		}
		if at-start < len([]rune(span.Text)) {
			break
		}
	}
	return spans, string(runes[at:])
}
