package browser

import (
	"encoding/json"
	stdimage "image"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

// fakeEngine is a stand-in for Docker that has the shop image, and
// counts its saves in a file.
func fakeEngine(t *testing.T) (Engine, string) {
	t.Helper()
	folder := t.TempDir()
	archive := writeShop(t)
	saves := filepath.Join(folder, "saves")
	list, err := imagetest.Script(folder, "list",
		`echo '{"ID":"0a1b2c3d4e5f6789","Repository":"shop","Tag":"1.0","Size":"3kB","CreatedSince":"2 days ago"}'
echo '{"ID":"ffeeddccbbaa","Repository":"<none>","Tag":"<none>","Size":"1MB"}'`)
	require.NoError(t, err)
	save, err := imagetest.Script(folder, "save",
		`echo saved >> '`+saves+`'
[ "$1" = shop:1.0 ] || { echo "Error: No such image: $1" >&2; exit 1; }
cat '`+archive+`'`)
	require.NoError(t, err)
	return Engine{Enabled: true, Engine: imagefs.Engine{List: list, Save: save}}, saves
}

// saveCount is how many times the fake engine saved.
func saveCount(t *testing.T, saves string) int {
	data, err := os.ReadFile(saves)
	if os.IsNotExist(err) {
		return 0
	}
	require.NoError(t, err)
	return len(data) / len("saved\n")
}

func localBrowser(t *testing.T, options Options) *Browser {
	t.Helper()
	browser := New(testKit(t), options)
	t.Cleanup(browser.Close)
	return browser
}

func listed(t *testing.T, browser *Browser) []imagefs.Local {
	t.Helper()
	var images []imagefs.Local
	browser.ListLocal(func(found []imagefs.Local) { images = found })
	return images
}

func TestEngineOptions(t *testing.T) {
	engine, _ := fakeEngine(t)
	without := localBrowser(t, Options{})
	with := localBrowser(t, Options{Engine: engine})
	names := func(browser *Browser) []string {
		var found []string
		for _, action := range browser.Actions() {
			found = append(found, action.Name)
		}
		return found
	}
	assert.NotContains(t, names(without), "Open from Docker…", "off by default")
	assert.Contains(t, names(with), "Open from Docker…")
	without.AskForLocal() // no command line: nothing happens

	data, err := json.Marshal(Options{Engine: Engine{Enabled: true, Engine: imagefs.Engine{Save: "podman save {image}"}}, KeepSaved: "/kept"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"engine":{"enabled":true,"save":"podman save {image}"},"keepSaved":"/kept"}`, string(data))
	data, err = json.Marshal(Options{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(data), "left out when not set")
}

func TestListLocal(t *testing.T) {
	engine, _ := fakeEngine(t)
	browser := localBrowser(t, Options{Engine: engine})
	images := listed(t, browser)
	require.Len(t, images, 2)
	assert.Equal(t, "shop:1.0", images[0].Reference())
	assert.Equal(t, "ffeeddccbbaa", images[1].Reference())

	entries := browser.localEntries(images, "")
	require.Len(t, entries, 2)
	assert.Equal(t, "shop:1.0", entries[0].Label)
	assert.Equal(t, "3kB", entries[0].Hint)
	assert.Equal(t, "0a1b2c3d4e5f6789 · made 2 days ago", entries[0].Detail)
	entries = browser.localEntries(images, "fee")
	require.Len(t, entries, 1)
	assert.Equal(t, "ffeeddccbbaa", entries[0].Label)
	assert.Empty(t, browser.localEntries(images, "nothing"))

	broken := localBrowser(t, Options{Engine: Engine{Enabled: true, Engine: imagefs.Engine{List: filepath.Join(t.TempDir(), "missing")}}})
	assert.Nil(t, listed(t, broken))
	assert.Contains(t, broken.foot.Label, "Not listed: listing images")
}

func TestOpenLocal(t *testing.T) {
	t.Run("through a temporary file, removed when closed", func(t *testing.T) {
		engine, saves := fakeEngine(t)
		temporary := t.TempDir()
		browser := localBrowser(t, Options{Engine: engine, TempDir: temporary})
		browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
		browser.OpenLocal(listed(t, browser)[0])
		require.NotNil(t, browser.Image(), browser.foot.Label)
		assert.Equal(t, "shop:1.0", browser.Image().Name)
		assert.Equal(t, "", browser.Options().Source, "a temporary file is no source to open again")
		assert.Equal(t, 1, saveCount(t, saves))
		written, err := filepath.Glob(filepath.Join(temporary, "image-*.tar"))
		require.NoError(t, err)
		require.Len(t, written, 1)

		browser.Close()
		_, err = os.Stat(written[0])
		assert.True(t, os.IsNotExist(err), "removed with the image")
	})
	t.Run("kept, and found again", func(t *testing.T) {
		engine, saves := fakeEngine(t)
		kept := filepath.Join(t.TempDir(), "kept")
		browser := localBrowser(t, Options{Engine: engine, KeepSaved: kept})
		browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
		local := listed(t, browser)[0]
		browser.OpenLocal(local)
		require.NotNil(t, browser.Image(), browser.foot.Label)
		path := filepath.Join(kept, "shop_1.0-0a1b2c3d4e5f.tar")
		assert.Equal(t, path, browser.Options().Source)
		browser.Close()
		assert.FileExists(t, path, "kept when closed")

		browser.OpenLocal(local)
		require.NotNil(t, browser.Image())
		assert.Equal(t, 1, saveCount(t, saves), "opened from the folder, not saved again")
	})
	t.Run("an engine that fails keeps nothing", func(t *testing.T) {
		engine, _ := fakeEngine(t)
		kept := filepath.Join(t.TempDir(), "kept")
		temporary := t.TempDir()
		browser := localBrowser(t, Options{Engine: engine, KeepSaved: kept, TempDir: temporary})
		browser.OpenLocal(listed(t, browser)[1])
		assert.Nil(t, browser.Image())
		assert.Contains(t, browser.foot.Label, "Not opened: saving ffeeddccbbaa: Error: No such image: ffeeddccbbaa")
		found, err := filepath.Glob(filepath.Join(kept, "*"))
		require.NoError(t, err)
		assert.Empty(t, found)

		browser.options.KeepSaved = ""
		browser.OpenLocal(listed(t, browser)[1])
		found, err = filepath.Glob(filepath.Join(temporary, "*"))
		require.NoError(t, err)
		assert.Empty(t, found, "the temporary file is removed")
	})
}

func TestSavedName(t *testing.T) {
	cases := map[string]imagefs.Local{
		"shop_1.0-0a1b2c3d4e5f.tar":      {Repository: "shop", Tag: "1.0", ID: "sha256:0a1b2c3d4e5f6789"},
		"ghcr.io_owner_shop_2-abc.tar":   {Repository: "ghcr.io/owner/shop", Tag: "2", ID: "abc"},
		"ffeeddccbbaa.tar":               {Repository: "<none>", Tag: "<none>", ID: "ffeeddccbbaa"},
		"localhost_5000_base_latest.tar": {Repository: "localhost:5000/base", Tag: "latest"},
	}
	for want, local := range cases {
		assert.Equal(t, want, SavedName(local))
	}
}
