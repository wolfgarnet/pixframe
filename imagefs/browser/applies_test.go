package browser

import (
	stdimage "image"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/tree"
)

// rowActions are the actions a row is offered in a context menu: of
// those for a row, the ones that apply with the cursor on it.
var rowActions = []string{"View the file", "Save the file as…", "Put a file here…", "Copy the file's path"}

// applying are rowActions that apply now.
func applying(browser *Browser) []string {
	var names []string
	for _, action := range browser.Actions() {
		if slices.Contains(rowActions, action.Name) && action.Applicable() {
			names = append(names, action.Name)
		}
	}
	return names
}

func TestWhatAppliesInAContainer(t *testing.T) {
	tests := []struct {
		name    string
		path    []string
		applies []string
	}{
		{name: "a file in the folder files go in", path: []string{"work", "notes with spaces.txt"}, applies: rowActions},
		{name: "a folder in it", path: []string{"work", "folder"}, applies: []string{"Put a file here…", "Copy the file's path"}},
		{name: "the folder itself", path: []string{"work"}, applies: []string{"Put a file here…", "Copy the file's path"}},
		{name: "a folder elsewhere", path: []string{"etc"}, applies: []string{"Copy the file's path"}},
		{name: "a file elsewhere", path: []string{"etc", "hosts"},
			applies: []string{"View the file", "Save the file as…", "Copy the file's path"}},
		{name: "a link to a folder elsewhere", path: []string{"bin"}, applies: []string{"Copy the file's path"}},
		{name: "a link in the folder files go in, to a folder elsewhere", path: []string{"work", "etc"},
			applies: []string{"Put a file here…", "Copy the file's path"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			browser, _, _ := putBrowser(t, "shop", true)
			for _, folder := range []string{"/work", "/etc", "/usr/bin"} {
				browser.Reveal(folder)
				settle(t, browser)
			}
			browser.files.SetCursor(rowAt(t, browser, test.path...))
			assert.Equal(t, test.applies, applying(browser))
		})
	}
}

func TestWhatAppliesInAnImage(t *testing.T) {
	tests := []struct {
		name    string
		path    []string
		applies []string
	}{
		{name: "a file", path: []string{"etc", "config"}, applies: []string{"View the file", "Save the file as…", "Copy the file's path"}},
		{name: "a link to a file", path: []string{"etc", "link"}, applies: []string{"View the file", "Save the file as…", "Copy the file's path"}},
		{name: "a folder", path: []string{"etc"}, applies: []string{"Copy the file's path"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			browser, _ := openedContents(t, Options{})
			browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
			browser.files.SetCursor(rowAt(t, browser, test.path...))
			assert.Equal(t, test.applies, applying(browser))
		})
	}
}

func TestWhatAppliesWithNothingShown(t *testing.T) {
	browser := localBrowser(t, Options{})
	for _, action := range browser.Actions() {
		switch action.Name {
		case "Open image…", "Open image folder…":
			assert.True(t, action.Applicable(), action.Name)
		default:
			assert.False(t, action.Applicable(), action.Name)
		}
	}
}

func TestARightClickOnAFile(t *testing.T) {
	browser, _, _ := putBrowser(t, "shop", true)
	var opened []stdimage.Point
	browser.OnContext(func(point stdimage.Point) { opened = append(opened, point) })
	row := rowAt(t, browser, "etc")
	browser.files.OnContext(row, stdimage.Pt(30, 40))
	assert.Equal(t, []stdimage.Point{stdimage.Pt(30, 40)}, opened, "a file's row opens it")
	browser.files.OnContext(&tree.Row{Cells: []table.Cell{table.TextCell("Reading…")}}, stdimage.Pt(1, 1))
	require.Len(t, opened, 1, "a row that only says something doesn't")
}
