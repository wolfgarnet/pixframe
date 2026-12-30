package code

import "strings"

// wrap breaks a text into lines of at most so many columns: at the last space
// that fits, or within a word longer than a line. Leading spaces stay, so
// code in it keeps its shape.
func wrap(text string, columns int, tabWidth int) []string {
	columns = max(columns, 1)
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		expanded, _ := expand(line, 0, tabWidth)
		letters := []rune(strings.TrimRight(expanded, " "))
		indent := 0
		for indent < len(letters) && letters[indent] == ' ' {
			indent++
		}
		for len(letters) > columns {
			cut, next := columns, columns
			// Not within the indentation: that would leave an empty line.
			for at := columns; at > indent; at-- {
				if letters[at] == ' ' {
					cut, next = at, at+1
					break
				}
			}
			lines = append(lines, strings.TrimRight(string(letters[:cut]), " "))
			letters = letters[next:]
			for len(letters) > 0 && letters[0] == ' ' {
				letters = letters[1:]
			}
			indent = 0
		}
		lines = append(lines, string(letters))
	}
	return lines
}
