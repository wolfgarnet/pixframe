package imagefs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

// shop is an image of three layers: a base, a layer that changes, deletes
// and empties a folder, and a layer that adds a log.
var shop = imagetest.Image{
	Name: "shop:1.0",
	Layers: []imagetest.Layer{
		{Compression: imagetest.Gzip, CreatedBy: "ADD base /", Files: []imagetest.File{
			{Path: "etc", Folder: true},
			{Path: "etc/hosts", Content: "localhost"},
			{Path: "etc/motd", Content: "hello"},
			{Path: "usr/bin", Folder: true},
			{Path: "usr/bin/tool", Content: "#!/bin/sh", Mode: 0o755, User: "root", Group: "root"},
			{Path: "usr/bin/link", Symlink: "tool"},
			{Path: "app", Folder: true},
			{Path: "app/old.txt", Content: "old"},
			{Path: "app/data", Folder: true},
			{Path: "app/data/a.txt", Content: "aaa"},
			{Path: "app/data/b.txt", Content: "bb"},
		}},
		{Compression: imagetest.None, CreatedBy: "RUN change", Files: []imagetest.File{
			{Path: "etc/motd", Content: "welcome"},
			{Path: "app/old.txt", Whiteout: true},
			{Path: "app/new.txt", Content: "new"},
			{Path: "app/hard", Link: "app/new.txt"},
			{Path: "app/data", Folder: true, Opaque: true},
			{Path: "app/data/c.txt", Content: "c"},
			{Path: "etc/abs", Symlink: "/etc/hosts"},
		}},
		{Compression: imagetest.Zstd, CreatedBy: "RUN log", Files: []imagetest.File{
			{Path: "var/log/x.log", Content: "log!"},
			{Path: "usr/bin/link", Whiteout: true},
		}},
	},
	Env:          []string{"PATH=/usr/bin"},
	Cmd:          []string{"tool"},
	WorkingDir:   "/app",
	ExposedPorts: []string{"80/tcp"},
	Labels:       map[string]string{"owner": "shop"},
	Steps:        []string{"ENV A=1"},
}

// writers write images in each form a source comes in.
var writers = map[string]func(folder string, images ...imagetest.Image) (string, error){
	"docker archive": func(folder string, images ...imagetest.Image) (string, error) {
		target := filepath.Join(folder, "image.tar")
		return target, imagetest.WriteDocker(target, false, images...)
	},
	"docker archive, gzipped": func(folder string, images ...imagetest.Image) (string, error) {
		target := filepath.Join(folder, "image.tar.gz")
		return target, imagetest.WriteDocker(target, true, images...)
	},
	"OCI layout": func(folder string, images ...imagetest.Image) (string, error) {
		target := filepath.Join(folder, "layout")
		return target, imagetest.WriteLayout(target, images...)
	},
	"OCI layout in a tar": func(folder string, images ...imagetest.Image) (string, error) {
		target := filepath.Join(folder, "layout.tar")
		return target, imagetest.WriteLayoutTar(target, false, images...)
	},
	"OCI layout in a tar, gzipped": func(folder string, images ...imagetest.Image) (string, error) {
		target := filepath.Join(folder, "layout.tar.gz")
		return target, imagetest.WriteLayoutTar(target, true, images...)
	},
}

func loadShop(t *testing.T) *Image {
	t.Helper()
	source, err := writers["OCI layout"](t.TempDir(), shop)
	require.NoError(t, err)
	image, err := Load(context.Background(), source, Options{})
	require.NoError(t, err)
	t.Cleanup(func() { image.Close() })
	return image
}

func readAll(t *testing.T, files fs.FS, name string) string {
	t.Helper()
	data, err := fs.ReadFile(files, name)
	require.NoError(t, err)
	return string(data)
}

// Every form reads to the same files, and the files are a sound fs.FS.
func TestEveryForm(t *testing.T) {
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			source, err := write(folder, shop)
			require.NoError(t, err)
			refs, err := List(source, Options{TempDir: folder})
			require.NoError(t, err)
			require.Len(t, refs, 1)
			assert.Equal(t, "shop:1.0", refs[0].Name)
			assert.Equal(t, "linux/amd64", refs[0].Platform)
			assert.Equal(t, 3, refs[0].Layers)
			assert.Positive(t, refs[0].Size)

			image, err := Load(context.Background(), source, Options{TempDir: folder})
			require.NoError(t, err)
			defer image.Close()
			files := image.FS()
			assert.Equal(t, "welcome", readAll(t, files, "etc/motd"))
			assert.Equal(t, "localhost", readAll(t, files, "etc/abs"), "an absolute symlink")
			assert.Equal(t, "new", readAll(t, files, "app/hard"), "a hard link")
			assert.Equal(t, "log!", readAll(t, files, "var/log/x.log"), "from a zstd layer")
			assert.Equal(t, "#!/bin/sh", readAll(t, files, "usr/bin/tool"), "from a gzip layer")
			require.NoError(t, fstest.TestFS(files, "etc/hosts", "etc/motd", "etc/abs", "usr/bin/tool",
				"app/new.txt", "app/hard", "app/data/c.txt", "var/log/x.log"))
		})
	}
}

// Whiteouts and opaque folders take away what is below.
func TestWhiteouts(t *testing.T) {
	image := loadShop(t)
	files := image.Files()
	assert.Nil(t, files.Lookup("app/old.txt"), "deleted")
	assert.Nil(t, files.Lookup("usr/bin/link"), "a symlink deleted")
	data := files.Lookup("app/data")
	require.NotNil(t, data)
	var names []string
	for _, child := range data.Children() {
		names = append(names, child.Name())
	}
	assert.Equal(t, []string{"c.txt"}, names, "the opaque folder hides a.txt and b.txt")
	_, err := fs.Stat(image.FS(), "app/old.txt")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

// Each layer says what it added, modified and deleted, and its own view
// shows them.
func TestChanges(t *testing.T) {
	image := loadShop(t)
	require.Len(t, image.Layers, 3)
	base, change, log := image.Layers[0], image.Layers[1], image.Layers[2]
	assert.Equal(t, 11, base.Added)
	assert.Equal(t, 0, base.Modified)

	own := change.Files()
	assert.Equal(t, Modified, own.Lookup("etc/motd").Entry.Change)
	assert.Equal(t, Added, own.Lookup("app/new.txt").Entry.Change)
	assert.Equal(t, Deleted, own.Lookup("app/old.txt").Entry.Change)
	assert.Equal(t, Deleted, own.Lookup("app/data/a.txt").Entry.Change, "emptied by the opaque folder")
	assert.Equal(t, int64(3), own.Lookup("app/data/a.txt").Entry.Size, "a deletion keeps what it took away")
	assert.True(t, own.Lookup("app/data").Entry.Opaque)
	assert.Equal(t, Modified, own.Lookup("app/data").Entry.Change)
	assert.Equal(t, Unchanged, own.Lookup("app").Entry.Change, "only the parent of what changed")
	assert.Equal(t, 4, change.Added, "new.txt, hard, c.txt, abs")
	assert.Equal(t, 2, change.Modified, "motd and the opaque folder")
	assert.Equal(t, 3, change.Deleted, "old.txt, a.txt, b.txt")

	assert.Equal(t, Added, log.Files().Lookup("var").Entry.Change, "a folder only implied is new too")
	assert.Equal(t, Deleted, log.Files().Lookup("usr/bin/link").Entry.Change)
	assert.Equal(t, Symlink, log.Files().Lookup("usr/bin/link").Entry.Kind)
	assert.Equal(t, 1, log.Added, "the log; its folders are implied")
	assert.Equal(t, 1, log.Deleted)

	assert.Equal(t, Gzip, base.Compression)
	assert.Equal(t, Uncompressed, change.Compression)
	assert.Equal(t, Zstd, log.Compression)
	assert.Equal(t, int64(len("hello")+len("localhost")+len("#!/bin/sh")+len("old")+3+2), base.FilesSize)
}

// A layer's own view, as an fs.FS, leaves its deletions out.
func TestALayersFS(t *testing.T) {
	image := loadShop(t)
	files := image.FSOf(image.Layers[1].Files())
	assert.Equal(t, "welcome", readAll(t, files, "etc/motd"))
	_, err := fs.Stat(files, "app/old.txt")
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = fs.Stat(files, "etc/hosts")
	assert.ErrorIs(t, err, fs.ErrNotExist, "not in this layer")
}

// UpTo is the image as it was after a layer.
func TestUpTo(t *testing.T) {
	image := loadShop(t)
	base := image.FSOf(image.UpTo(0))
	assert.Equal(t, "hello", readAll(t, base, "etc/motd"))
	assert.Equal(t, "old", readAll(t, base, "app/old.txt"))
	assert.Equal(t, "#!/bin/sh", readAll(t, base, "usr/bin/link"), "the link, not yet deleted")
	assert.Nil(t, image.UpTo(1).Lookup("var"))
	assert.Nil(t, image.Files().Lookup("app/old.txt"), "and is gone from the image")
	assert.Equal(t, "welcome", readAll(t, image.FS(), "etc/motd"), "the image itself is as it was")
}

func TestSizes(t *testing.T) {
	image := loadShop(t)
	files := image.Files()
	assert.Equal(t, int64(len("c")), files.Lookup("app/data").Size())
	assert.Equal(t, int64(len("new")+len("new")+len("c")), files.Lookup("app").Size(), "a hard link counts its file's size")
	assert.Equal(t, 3, files.Lookup("app").Files())
	var sum int64
	files.Walk(func(node *Node) bool {
		if !node.IsFolder() {
			sum += node.Size()
		}
		return true
	})
	assert.Equal(t, sum, files.Size())
}

func TestConfigAndHistory(t *testing.T) {
	image := loadShop(t)
	config := image.Config
	assert.Equal(t, []string{"PATH=/usr/bin"}, config.Env)
	assert.Equal(t, []string{"tool"}, config.Cmd)
	assert.Equal(t, "/app", config.WorkingDir)
	assert.Equal(t, []string{"80/tcp"}, config.ExposedPorts)
	assert.Equal(t, "shop", config.Labels["owner"])
	assert.Equal(t, "linux", config.OS)
	require.Len(t, config.History, 4)
	assert.Equal(t, 0, config.History[0].Layer)
	assert.Equal(t, 2, config.History[2].Layer)
	assert.Equal(t, -1, config.History[3].Layer, "ENV makes no layer")
	assert.Equal(t, "RUN change", image.Layers[1].Command)
	assert.Equal(t, imagetest.Created, image.Layers[1].Created)
	assert.NotEmpty(t, image.Layers[0].DiffID)
	assert.NotEmpty(t, image.Layers[0].Digest)
}

func TestEntries(t *testing.T) {
	image := loadShop(t)
	tool := image.Files().Lookup("usr/bin/tool").Entry
	assert.Equal(t, File, tool.Kind)
	assert.Equal(t, fs.FileMode(0o755), tool.Mode)
	assert.Equal(t, "root", tool.User)
	assert.Equal(t, 0, tool.Layer)
	assert.Equal(t, imagetest.Created, tool.Modified.UTC())
	assert.Equal(t, "tool", tool.Name())

	files := image.FS().(interface {
		fs.ReadLinkFS
	})
	target, err := files.ReadLink("etc/abs")
	require.NoError(t, err)
	assert.Equal(t, "/etc/hosts", target)
	info, err := files.Lstat("etc/abs")
	require.NoError(t, err)
	assert.Equal(t, fs.ModeSymlink, info.Mode().Type())
	assert.Equal(t, HardLink, image.Files().Lookup("app/hard").Entry.Kind)

	_, err = image.OpenEntry(image.Layers[1].Files().Lookup("app/old.txt").Entry)
	assert.ErrorIs(t, err, fs.ErrNotExist, "a deletion has nothing to read")
	_, err = image.OpenEntry(image.Files().Lookup("etc").Entry)
	assert.ErrorContains(t, err, "is a folder")
}

// A source of several images and platforms lists them all, and the
// options pick one.
func TestPicking(t *testing.T) {
	arm := shop
	arm.Architecture, arm.Variant = "arm64", "v8"
	arm.Layers = shop.Layers[:1]
	other := imagetest.Image{Name: "other:2", Layers: []imagetest.Layer{{Files: []imagetest.File{{Path: "x", Content: "x"}}}}}
	source, err := writers["OCI layout"](t.TempDir(), shop, arm, other)
	require.NoError(t, err)
	refs, err := List(source, Options{})
	require.NoError(t, err)
	require.Len(t, refs, 3)
	assert.Equal(t, "linux/arm64/v8", refs[1].Platform)

	tests := []struct {
		name    string
		options Options
		layers  int
		problem string
	}{
		{"by platform", Options{Image: "shop:1.0", Platform: "linux/arm64"}, 1, ""},
		{"by tag", Options{Image: "other:2"}, 1, ""},
		{"by ID", Options{Image: refs[2].ID[7:19]}, 1, ""},
		{"no such tag", Options{Image: "nope"}, 0, `has no image "nope"; it has shop:1.0 (linux/amd64), shop:1.0 (linux/arm64/v8), other:2 (linux/amd64)`},
		{"no such platform", Options{Platform: "linux/s390x"}, 0, "has no image for linux/s390x"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			image, err := Load(context.Background(), source, test.options)
			if test.problem != "" {
				assert.ErrorContains(t, err, test.problem)
				return
			}
			require.NoError(t, err)
			defer image.Close()
			assert.Len(t, image.Layers, test.layers)
		})
	}
}

// Progress counts up to the total; a cancelled load stops.
func TestProgressAndCancel(t *testing.T) {
	source, err := writers["docker archive"](t.TempDir(), shop)
	require.NoError(t, err)
	var last, total int64
	image, err := Load(context.Background(), source, Options{Progress: func(read int64, all int64) { last, total = read, all }})
	require.NoError(t, err)
	image.Close()
	assert.Positive(t, total)
	assert.Equal(t, total, last)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Load(ctx, source, Options{})
	assert.ErrorIs(t, err, context.Canceled)
}

// Broken sources say what is wrong and where.
func TestBrokenSources(t *testing.T) {
	t.Run("a layer that doesn't match its digest", func(t *testing.T) {
		source, err := writers["OCI layout"](t.TempDir(), shop)
		require.NoError(t, err)
		image, err := Load(context.Background(), source, Options{})
		require.NoError(t, err)
		digest := image.Layers[1].Digest
		image.Close()
		blob := filepath.Join(source, filepath.FromSlash(blobName(digest)))
		data, err := os.ReadFile(blob)
		require.NoError(t, err)
		data[600] ^= 0xff
		require.NoError(t, os.WriteFile(blob, data, 0o644))
		_, err = Load(context.Background(), source, Options{})
		assert.ErrorContains(t, err, "layer 2")
		assert.ErrorContains(t, err, "doesn't match")
	})
	t.Run("a missing layer", func(t *testing.T) {
		source, err := writers["OCI layout"](t.TempDir(), shop)
		require.NoError(t, err)
		image, err := Load(context.Background(), source, Options{})
		require.NoError(t, err)
		digest := image.Layers[0].Digest
		image.Close()
		require.NoError(t, os.Remove(filepath.Join(source, filepath.FromSlash(blobName(digest)))))
		_, err = Load(context.Background(), source, Options{})
		assert.ErrorContains(t, err, "layer 1")
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
	t.Run("an archive cut short", func(t *testing.T) {
		source, err := writers["docker archive"](t.TempDir(), shop)
		require.NoError(t, err)
		info, err := os.Stat(source)
		require.NoError(t, err)
		require.NoError(t, os.Truncate(source, info.Size()/2))
		_, err = Load(context.Background(), source, Options{})
		assert.Error(t, err)
	})
	t.Run("not an image", func(t *testing.T) {
		_, err := Load(context.Background(), t.TempDir(), Options{})
		assert.ErrorContains(t, err, "holds no image")
		empty := filepath.Join(t.TempDir(), "empty.tar")
		require.NoError(t, os.WriteFile(empty, make([]byte, 1024), 0o644))
		_, err = Load(context.Background(), empty, Options{})
		assert.ErrorContains(t, err, "holds no image")
	})
	t.Run("a closed image", func(t *testing.T) {
		image := loadShop(t)
		require.NoError(t, image.Close())
		_, err := image.Open("etc/motd")
		assert.Error(t, err)
	})
}

// Contents read from a gzip layer and from one in place agree, as many
// times as asked.
func TestReadingTwice(t *testing.T) {
	image := loadShop(t)
	for range 2 {
		reader, err := image.Open("usr/bin/tool")
		require.NoError(t, err)
		data, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		assert.Equal(t, "#!/bin/sh", string(data))
	}
	_, err := image.Open("nowhere")
	assert.True(t, errors.Is(err, fs.ErrNotExist))
}

// Reading a file stops with its context.
func TestOpenEntryStops(t *testing.T) {
	image := loadShop(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, name := range []string{"usr/bin/tool", "etc/motd", "var/log/x.log"} {
		reader, err := image.OpenEntryContext(ctx, image.Files().Lookup(name).Entry)
		if err == nil {
			_, err = io.ReadAll(reader)
			reader.Close()
		}
		assert.ErrorIs(t, err, context.Canceled, name)
	}
}
