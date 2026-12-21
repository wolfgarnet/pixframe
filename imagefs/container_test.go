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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

// fakeContainers is an engine whose commands are scripts standing for
// docker over a folder, the container's files, of a kind (see
// imagetest.ContainerKinds); and that folder.
func fakeContainers(t *testing.T, kind string) (Engine, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root")
	require.NoError(t, imagetest.WriteContainerFiles(root))
	scripts, err := imagetest.FakeContainers(t.TempDir(), root, kind)
	require.NoError(t, err)
	return Engine{ContainerCommands: ContainerCommands{List: scripts.List, Exec: scripts.Exec, Copy: scripts.Copy, Inspect: scripts.Inspect,
		Put: scripts.Put}}, root
}

func TestContainersListed(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	containers, err := engine.Containers(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []Container{
		{ID: "0a1b2c3d4e5f", Name: "shop-web-1", Image: "shop:1.0", Status: "Up 2 hours", Project: "shop", Service: "web"},
		{ID: "ffeeddccbbaa", Name: "lonely", Image: "alpine", Status: "Up 5 minutes"},
	}, containers)
	assert.Equal(t, "shop/web", containers[0].Label())
	assert.Equal(t, "lonely", containers[1].Label())

	podman, err := parseContainers([]byte(`[{"Id":"abc","Names":["db"],"Image":"postgres","State":"running",
		"Labels":{"com.docker.compose.project":"shop","com.docker.compose.service":"db"}}]`))
	require.NoError(t, err)
	assert.Equal(t, []Container{{ID: "abc", Name: "db", Image: "postgres", Status: "running", Project: "shop", Service: "db"}}, podman)
}

func TestAFolderListedByFind(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	live := engine.Live("shop-web-1")
	entries, err := live.List(context.Background(), "/")
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Path)
	}
	assert.Equal(t, []string{"bin", "etc", "home", "srv", "usr", "work"}, names)
	assert.Equal(t, Symlink, entries[0].Kind)
	assert.Equal(t, "usr/bin", entries[0].Target)
	assert.Equal(t, Folder, entries[1].Kind)
	assert.Equal(t, fs.ModeDir|0o755, entries[1].Mode)

	entries, err = live.List(context.Background(), "bin")
	require.NoError(t, err)
	require.Len(t, entries, 1, "a link to a folder lists where it points")
	tool := entries[0]
	assert.Equal(t, "bin/tool", tool.Path)
	assert.Equal(t, File, tool.Kind)
	assert.Equal(t, int64(9), tool.Size)
	assert.Equal(t, fs.FileMode(0o755), tool.Mode)
	assert.Equal(t, time.Date(2026, 12, 14, 16, 56, 12, 0, time.UTC), tool.Modified)
	assert.Equal(t, findLister, live.lister)

	entries, err = live.List(context.Background(), "work")
	require.NoError(t, err)
	assert.Equal(t, "work/notes with spaces.txt", entries[0].Path)

	_, err = live.List(context.Background(), "nowhere")
	assert.ErrorContains(t, err, "listing /nowhere/")
	assert.Equal(t, findLister, live.lister, "a folder missing isn't the way missing")

	_, err = engine.Live("gone").List(context.Background(), "/")
	assert.ErrorContains(t, err, "No such container: gone")
}

func TestAFolderListedByBusybox(t *testing.T) {
	for kind, way := range map[string]lister{"busybox": fullTimeLister, "old busybox": oldBusyboxLister} {
		t.Run(kind, func(t *testing.T) {
			engine, _ := fakeContainers(t, kind)
			live := engine.Live("tiny")
			entries, err := live.List(context.Background(), "etc")
			require.NoError(t, err)
			assert.Equal(t, way, live.lister, "find tried first")
			require.Len(t, entries, 5)
			byName := map[string]*Entry{}
			for _, entry := range entries {
				byName[entry.Name()] = entry
			}
			assert.Equal(t, int64(9), byName["hosts"].Size)
			assert.Equal(t, time.Date(2026, 12, 14, 16, 56, 12, 0, time.UTC), byName["hosts"].Modified)
			assert.Equal(t, time.Date(2026, 12, 4, 16, 56, 12, 0, time.UTC), byName["motd name"].Modified, "its zone or a padded day read")
			assert.Equal(t, Device, byName["null"].Kind)
			assert.Equal(t, int64(0), byName["null"].Size)
			assert.Equal(t, fs.ModeDir|fs.ModeSticky|0o777, byName["tmp"].Mode)
			assert.Equal(t, "/usr/share/zoneinfo/UTC", byName["localtime"].Target)

			_, err = live.List(context.Background(), "nowhere")
			assert.ErrorContains(t, err, "No such file or directory")
		})
	}
}

func TestAContainerWithNoLister(t *testing.T) {
	engine, _ := fakeContainers(t, "distroless")
	live := engine.Live("shop-web-1")
	_, err := live.List(context.Background(), "/")
	assert.True(t, errors.Is(err, ErrNoLister), err)
	_, err = live.List(context.Background(), "etc")
	assert.True(t, errors.Is(err, ErrNoLister), "known after the first")

	_, reader, err := live.Read(context.Background(), "etc/hosts")
	require.NoError(t, err, "read by path all the same")
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "localhost", string(data))
	require.NoError(t, reader.Close())
}

func TestAFileRead(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	live := engine.Live("shop-web-1")
	entry, reader, err := live.Read(context.Background(), "/bin/tool")
	require.NoError(t, err)
	assert.Equal(t, "bin/tool", entry.Path)
	assert.Equal(t, int64(9), entry.Size)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "#!/bin/sh", string(data), "through the link")
	require.NoError(t, reader.Close())

	_, reader, err = live.Read(context.Background(), "etc/motd")
	require.NoError(t, err)
	require.NoError(t, reader.Close(), "closed before the end")

	_, _, err = live.Read(context.Background(), "etc/nothing")
	assert.ErrorContains(t, err, "Could not find the file /etc/nothing")
	_, _, err = live.Read(context.Background(), "etc")
	assert.ErrorContains(t, err, "it is a folder")
}

func TestInspected(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	inspected, err := engine.Live("shop-web-1").Inspect(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "shop", inspected.User)
	assert.Equal(t, "/work", inspected.WorkingDir)
	assert.Len(t, inspected.Mounts, 2)
}

func TestMounts(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	mounts, err := engine.Live("shop-web-1").Mounts(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []Mount{
		{Destination: "root/.cache", Source: "/var/lib/docker/volumes/cache/_data", Kind: "volume", ReadOnly: true},
		{Destination: "work", Source: "/home/me/shop", Kind: "bind"},
	}, mounts)
}

func TestAContainerAsAnFS(t *testing.T) {
	engine, root := fakeContainers(t, "gnu")
	require.NoError(t, os.Remove(filepath.Join(root, "bin")), "fstest wants no links")
	files := engine.Live("shop-web-1").FS(context.Background())
	require.NoError(t, fstest.TestFS(files, "etc/hosts", "etc/motd", "usr/bin/tool", "work/notes with spaces.txt", "srv"))
	data, err := fs.ReadFile(files, "etc/motd")
	require.NoError(t, err)
	assert.Equal(t, "welcome", string(data))
	_, err = fs.Stat(files, "etc/nothing")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestCommandWords(t *testing.T) {
	words, err := commandWords("podman exec -i", map[string]string{"{container}": "web"}, []string{"ls"})
	require.NoError(t, err)
	assert.Equal(t, []string{"podman", "exec", "-i", "web", "ls"}, words, "the container added where it isn't named")
	words, err = commandWords("docker cp {container}:{path} -", map[string]string{"{container}": "web", "{path}": "/a b"}, nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"docker", "cp", "web:/a b", "-"}, words)
}

func TestAFolderFilledAsListed(t *testing.T) {
	root := LiveRoot()
	root.SetChildren([]*Entry{{Path: "etc", Kind: Folder}, {Path: "motd", Size: 7}})
	etc := root.Child("etc")
	etc.SetChildren([]*Entry{{Path: "etc/hosts", Size: 9}})
	assert.Equal(t, int64(7), root.Child("motd").Size())
	assert.Equal(t, etc, root.Lookup("etc"))

	root.SetChildren([]*Entry{{Path: "etc", Kind: Folder, Mode: fs.ModeDir | 0o700}, {Path: "new", Kind: File}})
	assert.Same(t, etc, root.Child("etc"), "a folder still a folder keeps what it holds")
	assert.Equal(t, fs.ModeDir|0o700, etc.Entry.Mode)
	assert.NotNil(t, root.Lookup("etc/hosts"))
	assert.Nil(t, root.Child("motd"), "gone when no longer listed")
	assert.Same(t, root, etc.Parent())
}
