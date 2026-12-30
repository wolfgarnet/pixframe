package diff

import (
	"slices"
	"strings"
)

// mostEdits is the most lines added and removed that are looked for between
// two texts. Past it, all between their common start and end is one change:
// two texts that far apart read no better for being matched up.
const mostEdits = 1500

// Between is the change from one text to another, of a file with a name.
// With no text before it is an added file, with none after a deleted one.
func Between(name string, before string, after string) *File {
	file := &File{OldPath: name, NewPath: name}
	switch {
	case before == "" && after != "":
		file.Status, file.OldPath = AddedFile, ""
	case after == "" && before != "":
		file.Status, file.NewPath = DeletedFile, ""
	}
	if strings.IndexByte(before, 0) >= 0 || strings.IndexByte(after, 0) >= 0 {
		file.Binary = true
		return file
	}
	oldLines, newLines := split(before), split(after)
	kinds := edits(oldLines, newLines)
	settle(kinds, oldLines, newLines)
	oldNext, newNext := 0, 0
	for _, kind := range kinds {
		line := Line{Kind: kind}
		if line.On(Old) {
			line.Text = oldLines[oldNext]
			oldNext++
			line.Old = oldNext
		}
		if line.On(New) {
			line.Text = newLines[newNext]
			newNext++
			line.New = newNext
		}
		file.Lines = append(file.Lines, line)
	}
	return file
}

func split(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for index, line := range lines {
		lines[index] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// edits are the kinds of line that lead from the old lines to the new.
func edits(oldLines []string, newLines []string) []Kind {
	first := 0
	for first < min(len(oldLines), len(newLines)) && oldLines[first] == newLines[first] {
		first++
	}
	last := 0
	for last < min(len(oldLines), len(newLines))-first && oldLines[len(oldLines)-1-last] == newLines[len(newLines)-1-last] {
		last++
	}
	kinds := make([]Kind, first, len(oldLines)+len(newLines))
	kinds = append(kinds, shortest(numbered(oldLines[first:len(oldLines)-last], newLines[first:len(newLines)-last]))...)
	return append(kinds, make([]Kind, last)...)
}

// numbered gives each different line a number, which compares faster.
func numbered(oldLines []string, newLines []string) ([]int, []int) {
	known := map[string]int{}
	number := func(lines []string) []int {
		numbers := make([]int, len(lines))
		for index, line := range lines {
			if _, ok := known[line]; !ok {
				known[line] = len(known)
			}
			numbers[index] = known[line]
		}
		return numbers
	}
	return number(oldLines), number(newLines)
}

// shortest is Myers' algorithm: the fewest lines removed and added. furthest
// holds, for each diagonal, how far along the old lines a number of edits
// reaches; the rows of it are kept to walk back through.
func shortest(oldLines []int, newLines []int) []Kind {
	oldCount, newCount := len(oldLines), len(newLines)
	replaced := func() []Kind {
		return append(slices.Repeat([]Kind{Removed}, oldCount), slices.Repeat([]Kind{Added}, newCount)...)
	}
	if oldCount == 0 || newCount == 0 {
		return replaced()
	}
	most := min(oldCount+newCount, mostEdits)
	furthest := make([]int32, 2*most+3)
	middle := most + 1
	var rows [][]int32
	for count := 0; count <= most; count++ {
		rows = append(rows, slices.Clone(furthest[middle-count-1:middle+count+2]))
		for diagonal := -count; diagonal <= count; diagonal += 2 {
			var along int
			if diagonal == -count || diagonal != count && furthest[middle+diagonal-1] < furthest[middle+diagonal+1] {
				along = int(furthest[middle+diagonal+1])
			} else {
				along = int(furthest[middle+diagonal-1]) + 1
			}
			down := along - diagonal
			for along < oldCount && down < newCount && oldLines[along] == newLines[down] {
				along++
				down++
			}
			furthest[middle+diagonal] = int32(along)
			if along >= oldCount && down >= newCount {
				return walkBack(rows, oldCount, newCount)
			}
		}
	}
	return replaced()
}

// walkBack follows the rows from the end of both texts to their start.
func walkBack(rows [][]int32, along int, down int) []Kind {
	var kinds []Kind
	for count := len(rows) - 1; count > 0; count-- {
		row, middle := rows[count], count+1
		diagonal := along - down
		from := diagonal - 1
		if diagonal == -count || diagonal != count && row[middle+diagonal-1] < row[middle+diagonal+1] {
			from = diagonal + 1
		}
		before := int(row[middle+from])
		for along > before && down > before-from {
			kinds = append(kinds, Context)
			along--
			down--
		}
		if from > diagonal {
			kinds = append(kinds, Added)
			down--
		} else {
			kinds = append(kinds, Removed)
			along--
		}
	}
	for ; along > 0; along-- {
		kinds = append(kinds, Context)
	}
	slices.Reverse(kinds)
	return kinds
}

// settle puts changes the way they read best: in each, what is removed
// before what is added, and one that only adds or only removes as far down
// as it goes, so an added function begins with its own first line.
func settle(kinds []Kind, oldLines []string, newLines []string) {
	oldNext, newNext := 0, 0
	for index := 0; index < len(kinds); {
		if kinds[index] == Context {
			index++
			oldNext++
			newNext++
			continue
		}
		last, removed := index, 0
		for ; last < len(kinds) && kinds[last] != Context; last++ {
			if kinds[last] == Removed {
				removed++
			}
		}
		added := last - index - removed
		lines, next := newLines, newNext
		if removed > 0 {
			lines, next = oldLines, oldNext
		}
		if removed == 0 || added == 0 {
			for count := last - index; last < len(kinds) && kinds[last] == Context && lines[next] == lines[next+count]; last++ {
				kinds[index], kinds[last] = Context, kinds[index]
				index++
				next++
				oldNext++
				newNext++
			}
			// Meeting the next change, they are one, and settled as one.
			if last < len(kinds) && kinds[last] != Context {
				continue
			}
		} else {
			for place := index; place < last; place++ {
				kinds[place] = Added
				if place-index < removed {
					kinds[place] = Removed
				}
			}
		}
		index = last
		oldNext += removed
		newNext += added
	}
}
