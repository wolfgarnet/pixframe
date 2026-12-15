package files

import (
	stdimage "image"
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

var none = pixframe.Modifiers{}

// testFolder makes a folder of files and folders:
//
//	.hidden  archive/  drafts/  drafts/old.csv  Beta.csv  alpha.txt  notes.csv
func testFolder(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	for _, name := range []string{"archive", "drafts"} {
		require.NoError(t, os.Mkdir(filepath.Join(folder, name), 0o755))
	}
	for _, name := range []string{".hidden", "Beta.csv", "alpha.txt", "notes.csv", filepath.Join("drafts", "old.csv")} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte("12345"), 0o644))
	}
	return folder
}

func testDialog(t *testing.T) *Dialog {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	dialog := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	dialog.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1000, 800) }
	return dialog
}

func names(entries []Entry) []string {
	var result []string
	for _, entry := range entries {
		result = append(result, entry.Name)
	}
	return result
}

func TestRead(t *testing.T) {
	folder := testFolder(t)
	tests := []struct {
		name    string
		listing Listing
		want    []string
	}{
		{"folders first, case ignored", Listing{}, []string{"archive", "drafts", "alpha.txt", "Beta.csv", "notes.csv"}},
		{"hidden too", Listing{Hidden: true}, []string{"archive", "drafts", ".hidden", "alpha.txt", "Beta.csv", "notes.csv"}},
		{"only folders", Listing{FoldersOnly: true}, []string{"archive", "drafts"}},
		{"by extension", Listing{Extensions: []string{".CSV"}}, []string{"archive", "drafts", "Beta.csv", "notes.csv"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entries, err := Read(folder, test.listing)
			require.NoError(t, err)
			assert.Equal(t, test.want, names(entries))
		})
	}
	entries, err := Read(folder, Listing{})
	require.NoError(t, err)
	assert.True(t, entries[0].Folder)
	assert.Equal(t, int64(5), entries[2].Size)

	_, err = Read(filepath.Join(folder, "missing"), Listing{})
	assert.Error(t, err)
}

func TestResolveAndSize(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("/work", "a.csv"), Resolve("/work", " a.csv "))
	assert.Equal(t, "/tmp/b.csv", Resolve("/work", "/tmp/b.csv"))
	assert.Equal(t, "/b.csv", Resolve("/work", "../b.csv"))
	assert.Equal(t, filepath.Join(home, "c.csv"), Resolve("/work", "~/c.csv"))
	assert.Equal(t, home, Resolve("/work", "~"))

	for bytes, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KB", 5 << 20: "5.0 MB", 3 << 30: "3.0 GB"} {
		assert.Equal(t, want, Size(bytes))
	}
}

func TestCrumbs(t *testing.T) {
	assert.Equal(t, []crumb{{"/", "/"}, {"home/", "/home"}, {"you", "/home/you"}}, crumbs("/home/you"))
	assert.Equal(t, []crumb{{"/", "/"}}, crumbs("/"))
}

func TestPickingAFile(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	var got []string
	dialog.Open(Request{Folder: folder}, func(path string) { got = append(got, path) })
	assert.Equal(t, folder, dialog.Folder())
	assert.Equal(t, 0, dialog.Marked(), "the first entry is marked")

	dialog.Typed('n')
	assert.Equal(t, "notes.csv", dialog.Entries()[dialog.Marked()].Name, "a letter jumps")
	dialog.Typed('a')
	assert.Equal(t, "archive", dialog.Entries()[dialog.Marked()].Name, "round again")
	dialog.Typed('a')
	assert.Equal(t, "alpha.txt", dialog.Entries()[dialog.Marked()].Name, "the same letter again, the next with it")
	dialog.Typed('a')
	assert.Equal(t, "archive", dialog.Entries()[dialog.Marked()].Name)

	dialog.Key(ebiten.KeyArrowDown, none)
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, filepath.Join(folder, "drafts"), dialog.Folder(), "Enter goes into a folder")
	assert.Equal(t, []string{"old.csv"}, names(dialog.Entries()))

	dialog.Key(ebiten.KeyBackspace, none)
	assert.Equal(t, folder, dialog.Folder(), "Backspace goes up")
	assert.Equal(t, "drafts", dialog.Entries()[dialog.Marked()].Name, "the folder left is marked")

	dialog.Key(ebiten.KeyEnd, none)
	dialog.Key(ebiten.KeyEnter, none)
	assert.False(t, dialog.IsOpen())
	assert.Equal(t, []string{filepath.Join(folder, "notes.csv")}, got)
}

func TestEscapeAndHidden(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	chosen := false
	dialog.Open(Request{Folder: folder}, func(string) { chosen = true })
	dialog.Key(ebiten.KeyEnd, none)
	dialog.Key(ebiten.KeyH, pixframe.Modifiers{Control: true})
	assert.True(t, dialog.ShowsHidden())
	assert.Contains(t, names(dialog.Entries()), ".hidden")
	assert.Equal(t, "notes.csv", dialog.Entries()[dialog.Marked()].Name, "the entry marked stays marked")
	dialog.Key(ebiten.KeyEscape, none)
	assert.False(t, dialog.IsOpen())
	assert.False(t, chosen)
}

func TestAFolderThatCantBeRead(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	dialog.Open(Request{Folder: filepath.Join(folder, "gone", "deeper")}, nil)
	assert.Equal(t, folder, dialog.Folder(), "a missing start gives way to the nearest folder above")
	assert.False(t, dialog.Go(filepath.Join(folder, "gone")))
	assert.Contains(t, dialog.Problem(), "it isn't there")
	assert.Equal(t, folder, dialog.Folder(), "it stays where it was")
}

func TestTypingAPath(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	var got string
	dialog.Open(Request{Folder: folder}, func(path string) { got = path })
	dialog.Key(ebiten.KeyL, pixframe.Modifiers{Control: true})
	assert.Equal(t, folder+string(filepath.Separator), dialog.Field())
	for _, character := range "drafts" {
		dialog.Typed(character)
	}
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, filepath.Join(folder, "drafts"), dialog.Folder())
	assert.Empty(t, dialog.Field(), "the field goes once there")

	dialog.Key(ebiten.KeyL, pixframe.Modifiers{Control: true})
	for _, character := range "nowhere" {
		dialog.Typed(character)
	}
	dialog.Key(ebiten.KeyEnter, none)
	assert.Contains(t, dialog.Problem(), "No folder")
	dialog.Key(ebiten.KeyEscape, none)
	assert.True(t, dialog.IsOpen(), "Escape leaves the field first")
	assert.Empty(t, dialog.Field())

	dialog.Key(ebiten.KeyL, pixframe.Modifiers{Control: true})
	for _, character := range "old.csv" {
		dialog.Typed(character)
	}
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, filepath.Join(folder, "drafts", "old.csv"), got, "a file is taken")
}

func TestSaving(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	var got []string
	saved := func(path string) { got = append(got, path) }

	dialog.Open(Request{Kind: SaveFile, Folder: folder, Name: "report.csv", Extensions: []string{".csv"}}, saved)
	assert.Equal(t, []string{"archive", "drafts", "Beta.csv", "notes.csv"}, names(dialog.Entries()))
	for _, character := range "sales" {
		dialog.Typed(character)
	}
	assert.Equal(t, "sales.csv", dialog.Field(), "typing replaces the name, the extension kept")
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, []string{filepath.Join(folder, "sales.csv")}, got)

	got = nil
	dialog.Open(Request{Kind: SaveFile, Folder: folder, Extensions: []string{".csv"}}, saved)
	for _, character := range "drafts" {
		dialog.Typed(character)
	}
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, filepath.Join(folder, "drafts"), dialog.Folder(), "a folder's name goes into it")
	assert.Empty(t, dialog.Field())
	dialog.Key(ebiten.KeyBackspace, none)
	assert.Equal(t, folder, dialog.Folder(), "Backspace in an empty name goes up")

	for _, character := range "notes" {
		dialog.Typed(character)
	}
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, filepath.Join(folder, "notes.csv"), dialog.Replacing(), "the extension added, and saving over it asked")
	dialog.Key(ebiten.KeyEscape, none)
	assert.True(t, dialog.IsOpen())
	assert.Empty(t, dialog.Replacing(), "Escape doesn't replace")
	dialog.Key(ebiten.KeyEnter, none)
	dialog.Typed('y')
	assert.Equal(t, []string{filepath.Join(folder, "notes.csv")}, got)

	got = nil
	dialog.Open(Request{Kind: SaveFile, Folder: folder}, saved)
	dialog.Key(ebiten.KeyEnd, none) // in the field
	dialog.Key(ebiten.KeyArrowDown, none)
	dialog.Key(ebiten.KeyArrowDown, none)
	dialog.Key(ebiten.KeyArrowDown, none)
	dialog.Key(ebiten.KeyTab, none)
	assert.Equal(t, "Beta.csv", dialog.Field(), "Tab takes the name of the file marked")
	dialog.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
	for _, character := range "/nowhere/x" {
		dialog.Typed(character)
	}
	dialog.Key(ebiten.KeyEnter, none)
	assert.Contains(t, dialog.Problem(), "No folder")
	assert.Empty(t, got)
}

func TestPickingAFolder(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	var got string
	dialog.Open(Request{Kind: PickFolder, Folder: folder}, func(path string) { got = path })
	assert.Equal(t, []string{"archive", "drafts"}, names(dialog.Entries()))
	dialog.Key(ebiten.KeyArrowDown, none)
	dialog.Key(ebiten.KeyEnter, none)
	assert.Equal(t, filepath.Join(folder, "drafts"), dialog.Folder())
	dialog.Key(ebiten.KeyEnter, pixframe.Modifiers{Control: true})
	assert.Equal(t, filepath.Join(folder, "drafts"), got, "ctrl+Enter takes the folder shown")
}

func TestMouse(t *testing.T) {
	folder := testFolder(t)
	dialog := testDialog(t)
	var got string
	dialog.Open(Request{Kind: SaveFile, Folder: folder}, func(path string) { got = path })
	layout := dialog.layOut()
	row := func(index int) stdimage.Point {
		return stdimage.Pt(layout.list.Min.X+10, layout.list.Min.Y+int(dialog.lineHeight()*(float64(index)+0.5)))
	}
	dialog.Pointer(row(3), true)
	assert.Equal(t, 3, dialog.Marked())
	assert.Equal(t, "Beta.csv", dialog.Field(), "a file clicked names it")
	assert.Equal(t, pixframe.CursorPointer, dialog.CursorAt(row(3)))
	assert.True(t, dialog.inField(layout.field.Min.Add(stdimage.Pt(2, 2))))

	dialog.Pointer(row(1), true)
	dialog.Pointer(row(1), false)
	dialog.Pointer(row(1), true)
	assert.Equal(t, filepath.Join(folder, "drafts"), dialog.Folder(), "a double click goes into a folder")

	layout = dialog.layOut()
	dialog.Pointer(layout.crumbs[len(layout.crumbs)-2].Min.Add(stdimage.Pt(1, 1)), true)
	assert.Equal(t, folder, dialog.Folder(), "a part of the path goes there")

	dialog.Pointer(layout.places[0].Min.Add(stdimage.Pt(1, 1)), true)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, home, dialog.Folder(), "the first place is home")
	dialog.Key(ebiten.KeyDigit2, pixframe.Modifiers{Alt: true})
	assert.Equal(t, folder, dialog.Folder(), "alt+2 the folder it started in")

	dialog.Pointer(layout.cancel.Min.Add(stdimage.Pt(1, 1)), true)
	assert.False(t, dialog.IsOpen())
	assert.Empty(t, got)
}

func TestDrawAndRegister(t *testing.T) {
	folder := testFolder(t)
	for range 40 {
		require.NoError(t, os.MkdirAll(filepath.Join(folder, "many", filepath.Base(t.TempDir())), 0o755))
	}
	dialog := testDialog(t)
	dialog.Places = []Place{{Name: "Drafts", Path: filepath.Join(folder, "drafts")}}
	var window pixframe.Window
	dialog.Register(&window)
	assert.Nil(t, window.TopOverlay())
	dialog.Open(Request{Kind: SaveFile, Folder: filepath.Join(folder, "many")}, nil)
	require.NotNil(t, window.TopOverlay())
	screen := ebiten.NewImage(1000, 800)
	for _, step := range []func(){
		func() {},
		func() { dialog.Scroll(10) },
		func() { dialog.Key(ebiten.KeyL, pixframe.Modifiers{Control: true}) },
		func() { dialog.Go(folder); dialog.field.SetText("notes.csv"); dialog.Enter() },
	} {
		step()
		window.Draw(screen)
	}
	assert.NotEmpty(t, dialog.Replacing())
	assert.Equal(t, []string{"Home", "Started in", "Drafts"}, placeNames(dialog.places()))
	require.NoError(t, window.Update())
}

func placeNames(places []Place) []string {
	var result []string
	for _, place := range places {
		result = append(result, place.Name)
	}
	return result
}

func TestShorten(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	assert.Equal(t, "short.csv", shorten("short.csv", 500, face))
	long := shorten("a-very-long-name-for-a-file-of-sales.csv", 100, face)
	assert.Contains(t, long, "…")
	assert.LessOrEqual(t, text.Advance(long, face), 100.0)
}
