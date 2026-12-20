package browser

import (
	"encoding/json"
	stdimage "image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

var shop = imagetest.Image{
	Name: "shop:1.0",
	Layers: []imagetest.Layer{
		{CreatedBy: "/bin/sh -c #(nop) ADD file:base in /", Files: []imagetest.File{
			{Path: "etc/hosts", Content: "localhost"},
			{Path: "etc/motd", Content: "hello"},
			{Path: "app/old.txt", Content: "old"},
		}},
		{CreatedBy: "/bin/sh -c apk add tool", Compression: imagetest.Gzip, Files: []imagetest.File{
			{Path: "etc/motd", Content: "welcome"},
			{Path: "app/old.txt", Whiteout: true},
			{Path: "usr/bin/tool", Content: "#!/bin/sh", Mode: 0o755},
			{Path: "usr/bin/link", Symlink: "tool"},
		}},
	},
	Env:    []string{"PATH=/usr/bin", "MODE=shop"},
	Cmd:    []string{"tool", "--serve"},
	Labels: map[string]string{"owner": "shop"},
	Steps:  []string{"ENV MODE=shop"},
}

func testKit(t *testing.T) widgets.Kit {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	return widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face}
}

func writeShop(t *testing.T) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "shop.tar")
	require.NoError(t, imagetest.WriteDocker(source, false, shop))
	return source
}

// opened is a browser of the shop image, read at once.
func opened(t *testing.T, options Options) *Browser {
	t.Helper()
	options.Source = ""
	browser := New(testKit(t), options)
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	browser.layers.SetLocation(stdimage.Rect(0, 0, 400, 600))
	browser.Open(writeShop(t))
	require.NotNil(t, browser.Image(), browser.foot.Label)
	t.Cleanup(browser.Close)
	return browser
}

// shown are the file rows shown: each as its sign and name, indented.
func shown(rows []*tree.Row) []string {
	var lines []string
	for _, row := range rows {
		sign := row.Sign
		if sign == "" {
			sign = " "
		}
		lines = append(lines, sign+strings.Repeat("  ", row.Depth())+row.Cells[0].Text)
	}
	return lines
}

func TestLayers(t *testing.T) {
	browser := opened(t, Options{})
	rows := browser.layers.Rows()
	require.Len(t, rows, 3)
	assert.Equal(t, "All layers", rows[0].Cells[0].Text)
	assert.Equal(t, "shop:1.0", rows[0].Cells[5].Text)
	assert.Equal(t, "ADD file:base in /", rows[1].Cells[5].Text, "the shell docker writes is left out")
	assert.Equal(t, "RUN apk add tool", rows[2].Cells[5].Text)
	assert.Equal(t, "2", rows[2].Cells[2].Text, "tool and link added")
	assert.Equal(t, "1", rows[2].Cells[3].Text, "motd modified")
	assert.Equal(t, "1", rows[2].Cells[4].Text, "old.txt deleted")
	assert.Equal(t, "shop:1.0 · linux/amd64 · ", browser.Summary()[:len("shop:1.0 · linux/amd64 · ")])
	assert.True(t, strings.HasSuffix(browser.Summary(), "· 2 layers"))
}

// All layers shows the merged files; a layer its own, marked by change;
// up to a layer, the image then, what the layer changed marked.
func TestFilesByLayer(t *testing.T) {
	browser := opened(t, Options{})
	browser.files.OpenAll(nil)
	assert.Equal(t, []string{" app/", " etc/", "   hosts", "   motd", " usr/", "   bin/", "     link", "     tool"}, shown(browser.files.Shown()))

	browser.PickLayer(1)
	browser.files.OpenAll(nil)
	assert.Equal(t, []string{" app/", "−  old.txt", " etc/", "~  motd", "+usr/", "+  bin/", "+    link", "+    tool"}, shown(browser.files.Shown()), "usr is new in this layer, if only as bin's folder")
	old := browser.files.Find([]string{"app", "old.txt"})
	assert.True(t, old.Struck)
	assert.Equal(t, browser.kit.Theme.Dim, browser.files.Find([]string{"app"}).Colour, "only the folder of what changed")

	browser.SetUpToLayer(true)
	browser.files.OpenAll(nil)
	assert.Equal(t, []string{" app/", " etc/", "   hosts", "~  motd", "+usr/", "+  bin/", "+    link", "+    tool"}, shown(browser.files.Shown()))
	browser.SetOnlyChanged(true)
	browser.files.OpenAll(nil)
	assert.Equal(t, []string{" etc/", "~  motd", "+usr/", "+  bin/", "+    link", "+    tool"}, shown(browser.files.Shown()))

	browser.PickLayer(-1)
	assert.Equal(t, -1, browser.Layer())
	assert.Len(t, browser.files.Rows(), 3, "all layers: OnlyChanged means nothing")
}

// What was open, and the cursor, stay as another layer is picked where
// their paths are still there.
func TestPickingALayerKeepsWhatIsOpen(t *testing.T) {
	browser := opened(t, Options{})
	etc := browser.files.Find([]string{"etc"})
	browser.files.Open(etc, true)
	browser.files.SetCursor(browser.files.Find([]string{"etc", "motd"}))
	browser.PickLayer(1)
	assert.Equal(t, "motd", browser.files.Cursor().Key)
	assert.True(t, browser.files.Opened(browser.files.Find([]string{"etc"})))
}

func TestFoot(t *testing.T) {
	browser := opened(t, Options{})
	browser.files.SetCursor(browser.files.Find([]string{"usr", "bin", "tool"}))
	foot := browser.footText()
	assert.Contains(t, foot, "/usr/bin/tool")
	assert.Contains(t, foot, "9 B")
	assert.Contains(t, foot, "-rwxr-xr-x")
	assert.Contains(t, foot, "from layer 2")
	browser.files.SetCursor(browser.files.Find([]string{"usr", "bin", "link"}))
	assert.Contains(t, browser.footText(), "symlink to tool")
	browser.files.SetCursor(browser.files.Find([]string{"etc"}))
	assert.Contains(t, browser.footText(), "folder of 2 files, 16 B")

	browser.PickLayer(1)
	browser.files.SetCursor(browser.files.Find([]string{"app", "old.txt"}))
	assert.Contains(t, browser.footText(), "deleted in layer 2")
}

func TestColumnsFromOptions(t *testing.T) {
	browser := opened(t, Options{Columns: []string{"layer", "size", "nonsense", "size"}})
	var names []string
	for _, column := range browser.files.Columns() {
		names = append(names, column.Name)
	}
	assert.Equal(t, []string{"Name", "Layer", "Size"}, names, "the name first, the unknown and the twice left out")
	tool := browser.files.Find([]string{"usr", "bin", "tool"})
	assert.Equal(t, "2", tool.Cells[1].Text)
	assert.Equal(t, "9 B", tool.Cells[2].Text)
}

func TestDetails(t *testing.T) {
	browser := opened(t, Options{})
	shownDetail := Details(browser.Image(), browser.Source())
	assert.Equal(t, "shop:1.0", shownDetail.Title)
	values := map[string]string{}
	for _, section := range shownDetail.Sections {
		for _, field := range section.Fields {
			values[section.Name+"/"+field.Label] = field.Value
		}
	}
	assert.Equal(t, "tool --serve", values["Runs/Command"])
	assert.Equal(t, "shop", values["Environment/MODE"])
	assert.Equal(t, "shop", values["Labels/owner"])
	assert.Contains(t, values["History/2. 2026-01-02 03:04:05"], "RUN apk add tool  (layer 2,")
	assert.Equal(t, "ENV MODE=shop", values["History/3. 2026-01-02 03:04:05"])
	_, hasEntrypoint := values["Runs/Entrypoint"]
	assert.False(t, hasEntrypoint, "empty fields are left out")
	browser.ShowDetails()
	assert.True(t, browser.details.IsOpen())
}

// Options are plain data: they cross JSON whole, and give back what the
// user changed.
func TestOptions(t *testing.T) {
	options := Options{Source: "a.tar", Platform: "linux/arm64", UpToLayer: true, Columns: []string{"size"}}
	data, err := json.Marshal(options)
	require.NoError(t, err)
	assert.JSONEq(t, `{"source":"a.tar","platform":"linux/arm64","upToLayer":true,"columns":["size"]}`, string(data))
	browser := opened(t, Options{})
	browser.SetOnlyChanged(true)
	assert.True(t, browser.Options().OnlyChanged)
	assert.NotEmpty(t, browser.Options().Source)
}

// With a window, an image is read off its goroutine behind a block, and
// taken in by the poll; one that can't be read is a notice, and the image
// shown stays.
func TestOpenBehindABlock(t *testing.T) {
	kit := testKit(t)
	window := &pixframe.Window{Theme: kit.Theme}
	browser := New(kit, Options{Source: writeShop(t)})
	var told []*imagefs.Image
	browser.OnImage = func(image *imagefs.Image) { told = append(told, image) }
	browser.Register(window)
	assert.True(t, browser.Loading())
	assert.NotNil(t, window.ShownBlock())
	assert.Contains(t, browser.Summary(), "Opening shop.tar")
	waitLoaded(t, browser)
	assert.Nil(t, window.ShownBlock())
	require.NotNil(t, browser.Image())
	require.Len(t, told, 1)

	browser.Open(filepath.Join(t.TempDir(), "missing.tar"))
	waitLoaded(t, browser)
	assert.Contains(t, window.Notices.Notice(), "Not opened")
	assert.NotNil(t, browser.Image(), "the image shown stays")

	browser.Open(writeShop(t))
	window.CancelBlock()
	assert.False(t, browser.Loading(), "Escape cancels")
	browser.Close()
	assert.Nil(t, browser.Image())
	assert.Nil(t, told[len(told)-1])
}

func waitLoaded(t *testing.T, browser *Browser) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for browser.Loading() {
		require.True(t, time.Now().Before(deadline), "still loading")
		browser.poll()
		time.Sleep(time.Millisecond)
	}
}

// Drawn, with an image and without, the browser draws without fault.
func TestDraws(t *testing.T) {
	browser := opened(t, Options{})
	browser.PickLayer(1)
	browser.files.OpenAll(nil)
	screen := ebiten.NewImage(800, 600)
	browser.files.Render(screen)
	browser.layers.Render(screen)
	browser.Close()
	browser.files.Render(screen)
	assert.Contains(t, browser.footText(), "No image")
}
