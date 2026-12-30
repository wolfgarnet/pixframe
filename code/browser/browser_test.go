package browser

import (
	"errors"
	stdimage "image"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

const farm = "package farm\n\nfunc Total() int {\n\treturn 1\n}\n\nfunc Other() {}\n"

func filesAt(paths ...string) []File {
	var made []File
	for _, each := range paths {
		made = append(made, File{Path: each})
	}
	return made
}

// shownRows are the rows on show, set in by depth.
func shownRows(shown *tree.Tree) []string {
	var rows []string
	for _, row := range shown.Shown() {
		rows = append(rows, strings.Repeat("  ", row.Depth())+row.Cells[0].Text)
	}
	return rows
}

func newTree() *Files {
	theme := look.Dark
	made := NewFiles(widgets.Kit{Theme: &theme, Scale: 1})
	made.Tree.SetLocation(stdimage.Rect(0, 0, 400, 600))
	return made
}

func (files *Files) tick() { files.Tree.Update(&widget.UpdateObject{}) }

func TestFoldersOfFiles(t *testing.T) {
	made := newTree()
	made.SetFiles(List{Files: filesAt("b.go", "A.md", "cmd/grasp/main.go", "cmd/grasp/help.go", "docs/x/spec.md", "docs/y.md", "zeta/z.go")})
	assert.Equal(t, []string{"cmd/grasp/", "docs/", "zeta/", "A.md", "b.go"}, shownRows(made.Tree), "folders first, by name, case aside; one that only holds another is one row")

	assert.True(t, made.Show("docs/x/spec.md"))
	assert.Equal(t, []string{"cmd/grasp/", "docs/", "  x/", "    spec.md", "  y.md", "zeta/", "A.md", "b.go"}, shownRows(made.Tree))
	assert.False(t, made.Show("docs/none.md"))
	assert.True(t, made.Show("cmd/"), "a folder joined with the one it holds")
	pick, ok := made.Picked()
	assert.True(t, ok)
	assert.Equal(t, Pick{Path: "cmd/grasp/", Folder: true}, pick)
	assert.True(t, made.Has("b.go"))
	assert.False(t, made.Has("cmd/"))

	before := made.State()
	made.SetFiles(List{Files: filesAt("a/b/c.go", "docs/y.md"), Open: true})
	assert.Equal(t, []string{"a/b/", "  c.go", "docs/", "  y.md"}, shownRows(made.Tree), "every folder open")
	made.SetFiles(List{Files: filesAt("a/b/c.go", "docs/x/spec.md", "docs/y.md")})
	made.SetState(before)
	assert.Equal(t, []string{"a/b/", "docs/", "  x/", "    spec.md", "  y.md"}, shownRows(made.Tree), "as it was, and no more open")

	made.SetFiles(List{Top: "farm", Files: filesAt("docs/y.md")})
	assert.Equal(t, []string{"farm", "  docs/"}, shownRows(made.Tree), "all under one, open to begin with")
	made.Tree.FoldAll()
	made.SetFiles(List{Top: "farm", Files: filesAt("docs/y.md", "z.md")})
	assert.Equal(t, []string{"farm"}, shownRows(made.Tree), "folded by the user it stays so")
}

func TestTheFirstFile(t *testing.T) {
	tests := []struct {
		name  string
		paths []string
		want  string
	}{
		{"a readme", []string{"a.go", "docs/README.md", "ReadMe.txt"}, "ReadMe.txt"},
		{"none", []string{"z.go", "B.go", "docs/README.md"}, "B.go"},
		{"none at the top", []string{"docs/README.md"}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			made := newTree()
			made.SetFiles(List{Files: filesAt(test.paths...)})
			assert.Equal(t, test.want, made.First())
		})
	}
}

func TestTellingOfPicksOnly(t *testing.T) {
	made := newTree()
	var told []string
	made.OnPick = func(pick Pick) { told = append(told, pick.Path) }
	made.SetFiles(List{Files: filesAt("a/b.go", "c.go")})
	made.tick()
	made.Show("a/b.go")
	made.tick()
	assert.Empty(t, told, "listed and shown, not picked")
	made.Show("c.go")
	made.Tree.SetCursor(made.rows["a/b.go"])
	made.tick()
	made.Tree.SetCursor(made.rows["c.go"])
	made.tick()
	assert.Equal(t, []string{"a/b.go", "c.go"}, told, "also right after one shown")
	made.Restyle()
	made.tick()
	assert.Len(t, told, 2)
}

func TestSigns(t *testing.T) {
	made := newTree()
	made.SetFiles(List{Files: []File{{Path: "a", Change: Added}, {Path: "b", Change: Changed, Note: "generated"}, {Path: "c.go", Change: Gone}, {Path: "d"}}})
	var signs []string
	for _, row := range made.Tree.Rows() {
		signs = append(signs, row.Sign)
		assert.Equal(t, row.Sign != "", row.Colour != nil)
		assert.Equal(t, row.Sign == "−", row.Struck)
	}
	assert.Equal(t, []string{"+", "~", "−", ""}, signs)
	assert.Equal(t, "generated", made.Tree.Rows()[1].Note)
}

func folderOf(contents map[string]string) Folder {
	made := fstest.MapFS{}
	for name, text := range contents {
		made[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return Folder{FS: made}
}

// opened is a browser of a source, its files listed.
func opened(t *testing.T, source Source) *Browser {
	t.Helper()
	theme := look.Dark
	browser := New(widgets.Kit{Theme: &theme, Scale: 1}, Layout{})
	browser.Open(source)
	wait(t, browser)
	browser.Files.Tree.SetLocation(stdimage.Rect(0, 0, 300, 600))
	browser.View.SetLocation(stdimage.Rect(300, 0, 1200, 200))
	return browser
}

func wait(t *testing.T, browser *Browser) {
	t.Helper()
	require.Eventually(t, func() bool { browser.poll(); return !browser.Listing() }, 5*time.Second, time.Millisecond)
}

func pick(t *testing.T, browser *Browser, path ...string) {
	t.Helper()
	row := browser.Files.Tree.Find(path)
	require.NotNil(t, row, path)
	browser.Files.Tree.SetCursor(row)
	browser.Files.tick()
}

func TestPickingAFile(t *testing.T) {
	source := folderOf(map[string]string{"farm/total.go": farm, "README.md": "# Farm\n"})
	browser := opened(t, source)
	var picks []Pick
	var shown []string
	browser.OnPick = func(pick Pick) { picks = append(picks, pick) }
	browser.OnShow = func(path string) { shown = append(shown, path) }

	pick(t, browser, "README.md")
	pick(t, browser, "farm/")
	assert.Equal(t, "README.md", browser.Shown(), "a folder has no text: the file stays")
	pick(t, browser, "farm/", "total.go")
	assert.Equal(t, "farm/total.go", browser.Shown())
	assert.Equal(t, farm, browser.View.Text())
	pick(t, browser, "README.md")
	pick(t, browser, "farm/", "total.go", "func Total:2")
	first, last, ok := browser.View.Picked()
	assert.True(t, ok, "in a file that wasn't on show")
	assert.Equal(t, []int{2, 4}, []int{first, last})
	assert.Equal(t, "func Total", picks[4].Unit.Name)
	pick(t, browser, "farm/", "total.go")
	_, _, ok = browser.View.Picked()
	assert.False(t, ok, "the file, not a part of it")
	assert.Len(t, picks, 6)
	assert.Equal(t, []string{"README.md", "farm/total.go", "README.md", "farm/total.go"}, shown)

	assert.True(t, browser.Back())
	assert.Equal(t, "README.md", browser.Shown())
	picked, _ := browser.Files.Picked()
	assert.Equal(t, "README.md", picked.Path, "the tree follows")
	browser.Files.tick()
	assert.Len(t, picks, 6, "going back picks nothing")
	assert.True(t, browser.Back())
	assert.True(t, browser.Back())
	assert.False(t, browser.Back())
	assert.True(t, browser.Forward())
	assert.True(t, browser.Forward())
	assert.True(t, browser.Forward())
	assert.False(t, browser.Forward())
	assert.Equal(t, "farm/total.go", browser.Shown())
}

func TestWhatChangedOnDisk(t *testing.T) {
	source := folderOf(map[string]string{"farm/total.go": farm + strings.Repeat("// more\n", 90), "a.go": "package a\n"})
	browser := opened(t, source)
	browser.Show("farm/total.go")
	browser.View.SetState(browserAt(40))
	pick(t, browser, "farm/", "total.go", "func Other:6")
	assert.False(t, browser.Refresh(), "nothing changed")

	files, ok := source.FS.(fstest.MapFS)
	require.True(t, ok)
	browser.View.SetState(browserAt(40))
	files["farm/total.go"] = &fstest.MapFile{Data: []byte("// New.\n" + farm + strings.Repeat("// more\n", 90))}
	files["b.go"] = &fstest.MapFile{Data: []byte("package b\n")}
	unit, _ := browser.Files.Picked()
	browser.Reload()
	wait(t, browser)
	assert.True(t, strings.HasPrefix(browser.View.Text(), "// New."))
	assert.Equal(t, 40, browser.View.State().Line, "where the reader was")
	assert.True(t, browser.Files.Has("b.go"))
	first, _, ok := browser.now(*unit.Unit)
	assert.True(t, ok)
	assert.Equal(t, 7, first, "a function is found where it is now")

	delete(files, "farm/total.go")
	browser.Reload()
	wait(t, browser)
	assert.Error(t, browser.Unread())
	assert.Empty(t, browser.View.Text())
}

func TestWhatCantBeShown(t *testing.T) {
	source := folderOf(map[string]string{"large.txt": strings.Repeat("x", 100), "picture.png": "\x00\x01", "latin.txt": "\xe6", "a.txt": "a"})
	source.MostBytes = 50
	browser := opened(t, source)
	for path, want := range map[string]error{"large.txt": ErrLarge, "picture.png": ErrBinary, "latin.txt": ErrBinary} {
		assert.False(t, browser.Show(path))
		assert.ErrorIs(t, browser.Unread(), want)
		assert.Empty(t, browser.View.Text())
	}
	assert.True(t, browser.Show("a.txt"))
	assert.NoError(t, browser.Unread())
	assert.False(t, browser.Show("../a.txt"), "never out of the folder")

	broken := opened(t, failing{})
	assert.EqualError(t, broken.Problem(), "no such folder")
	assert.NotPanics(t, func() { broken.Container.Render(ebiten.NewImage(900, 600)) })
	broken.Open(nil)
	assert.NoError(t, broken.Problem())
	assert.False(t, broken.Listing())
	assert.False(t, broken.Show("a"))
}

type failing struct{}

func (failing) List() (List, error)          { return List{}, errors.New("no such folder") }
func (failing) Read(string) (Content, error) { return Content{}, errors.New("no such file") }

func TestStateOfABrowser(t *testing.T) {
	source := folderOf(map[string]string{"farm/total.go": farm + strings.Repeat("// more\n", 90), "a.go": "package a\n"})
	browser := opened(t, source)
	browser.Show("farm/total.go")
	browser.View.SetState(browserAt(30))
	state := browser.State()

	theme := look.Dark
	again := New(widgets.Kit{Theme: &theme, Scale: 1}, Layout{Width: 200})
	again.Open(source)
	again.View.SetLocation(stdimage.Rect(300, 0, 1200, 200))
	again.SetState(state)
	assert.Equal(t, state, again.State(), "kept until the files are listed")
	wait(t, again)
	assert.Equal(t, "farm/total.go", again.Shown())
	assert.Equal(t, 30, again.View.State().Line)
	assert.Equal(t, []string{"farm/", "  total.go", "a.go"}, shownRows(again.Files.Tree))

	state.Shown = "gone.go"
	again.Clear()
	again.SetState(state)
	assert.Empty(t, again.Shown())
}

func TestFilesOfAFolder(t *testing.T) {
	source := folderOf(map[string]string{".git/config": "", ".env": "", "a.go": "", "b/c.go": "", "node_modules/x/y.js": "", "b/d.min.js": ""})
	source.Ignore = []string{"node_modules", "*.min.js"}
	paths := func(list List, err error) []string {
		require.NoError(t, err)
		var found []string
		for _, each := range list.Files {
			found = append(found, each.Path)
		}
		return found
	}
	assert.Equal(t, []string{"a.go", "b/c.go"}, paths(source.List()))
	source.Hidden = true
	assert.Equal(t, []string{".env", ".git/config", "a.go", "b/c.go"}, paths(source.List()))
	source.Most = 2
	list, err := source.List()
	assert.Len(t, paths(list, err), 2)
	assert.True(t, list.More)
	source.Most = 4
	list, _ = source.List()
	assert.False(t, list.More, "just as many")
}

func TestFilesOfADiff(t *testing.T) {
	renamed := diff.Between("new.go", "package a\n", "package b\n")
	renamed.Status, renamed.OldPath = diff.Renamed, "old.go"
	browser := opened(t, Diff{diff.Between("farm/a.go", "", farm), diff.Between("farm/b.go", farm, ""), renamed})
	assert.Equal(t, []string{"farm/", "  a.go", "  b.go", "new.go"}, shownRows(browser.Files.Tree), "all to be seen")
	assert.Equal(t, []File{{Path: "farm/a.go", Change: Added}, {Path: "farm/b.go", Change: Gone}, {Path: "new.go", Change: Changed, Note: "was old.go"}}, browser.Files.List().Files)

	pick(t, browser, "farm/", "a.go", "func Total:2")
	assert.Equal(t, 1, browser.View.Changes())
	first, last, _ := browser.View.Picked()
	assert.Equal(t, []int{2, 4}, []int{first, last})
	assert.Nil(t, browser.Files.Tree.Find([]string{"farm/", "b.go", "func Total:2"}), "one gone doesn't open")
	browser.Renew(Diff{diff.Between("farm/a.go", farm, farm+"// more\n")})
	wait(t, browser)
	assert.Len(t, browser.Files.List().Files, 1)
	assert.Contains(t, browser.View.Text(), "// more")
	assert.False(t, browser.Show("new.go"), "not changed any more")
}

func TestGoingBackPastNothing(t *testing.T) {
	browser := opened(t, folderOf(map[string]string{"a.go": "package a\n", "b.go": "package b\n"}))
	browser.Show("a.go")
	browser.Clear()
	assert.Empty(t, browser.Shown())
	assert.True(t, browser.Back())
	assert.Equal(t, "a.go", browser.Shown())
	assert.True(t, browser.Forward())
	assert.Empty(t, browser.Shown())
	browser.Show("b.go")
	assert.True(t, browser.Back())
	assert.Equal(t, "a.go", browser.Shown())
}

func TestInAnOverlay(t *testing.T) {
	for name, over := range map[string]bool{"in the overlay": true, "under it": false} {
		t.Run(name, func(t *testing.T) {
			theme := look.Dark
			window := &pixframe.Window{}
			window.AddOverlay(pixframe.Overlay{Open: func() bool { return true }, Update: func() {}, Draw: func(*ebiten.Image) {}})
			made := New(widgets.Kit{Theme: &theme, Scale: 1}, Layout{})
			made.View.Keys = func() bool { return true }
			if over {
				made.RegisterOver(window)
			} else {
				made.Register(window)
			}
			made.Open(Folder{FS: fstest.MapFS{"farm.go": {Data: []byte(farm)}}})
			require.Eventually(t, func() bool {
				require.NoError(t, window.Update())
				return !made.Listing()
			}, time.Second, time.Millisecond, "the files are taken either way")
			assert.Equal(t, over, made.View.HasKeys())
			made.Files.Tree.SetLocation(stdimage.Rect(0, 0, 300, 600))
			made.Files.Tree.SetFilter("x")
			assert.True(t, made.Escape())
			assert.False(t, made.Escape(), "nothing left to clear")
		})
	}
}
