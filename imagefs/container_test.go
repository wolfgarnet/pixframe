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

// fakeContainers is an engine whose commands are scripts that stand for
// docker over a folder: the container's files. kind is "gnu" (find
// writes as asked), "busybox" (find has no -printf; ls writes as
// busybox does) or "distroless" (neither find nor ls).
func fakeContainers(t *testing.T, kind string) (Engine, string) {
	t.Helper()
	scripts := t.TempDir()
	root := filepath.Join(t.TempDir(), "root")
	for name, content := range map[string]string{
		"etc/hosts":                  "localhost",
		"etc/motd":                   "welcome",
		"work/notes with spaces.txt": "notes",
		"usr/bin/tool":               "#!/bin/sh",
	} {
		full := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	require.NoError(t, os.Chmod(filepath.Join(root, "usr/bin/tool"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(root, "srv"), 0o755))
	require.NoError(t, os.Symlink("usr/bin", filepath.Join(root, "bin")))
	when := time.Date(2026, 12, 14, 16, 56, 12, 0, time.UTC)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&fs.ModeSymlink != 0 {
			return err
		}
		return os.Chtimes(path, when, when)
	}))

	list, err := imagetest.Script(scripts, "ps", `cat <<'END'
{"ID":"0a1b2c3d4e5f","Names":"shop-web-1","Image":"shop:1.0","Status":"Up 2 hours","Labels":"com.docker.compose.project=shop,com.docker.compose.service=web"}
{"ID":"ffeeddccbbaa","Names":"lonely","Image":"alpine","Status":"Up 5 minutes","Labels":""}
END`)
	require.NoError(t, err)
	exec := map[string]string{
		"gnu": `container=$1; shift
[ "$container" = shop-web-1 ] || { echo "Error response from daemon: No such container: $container" >&2; exit 1; }
tool=$1; shift
case $tool in
find) folder=$1; shift; exec find "` + root + `$folder" "$@" ;;
ls) exec ls "$@" ;;
esac`,
		// As busybox 1.36 writes, which has --full-time.
		"busybox": `case $2 in
find) echo "find: unrecognized: -printf" >&2; echo "BusyBox v1.36.1 multi-call binary." >&2; exit 1 ;;
ls) case "$*" in
  *--full-time*" /etc/") printf '%s\n' 'total 12' \
    '-rw-r--r--    1 0        0                9 2026-12-14 16:56:12 +0000 hosts' \
    '-rw-r--r--    1 0        0                7 2026-12-04 18:56:12 +0200 motd name' \
    'crw-rw-rw-    1 0        0           1,   3 2026-12-14 16:56:12 +0000 null' \
    'drwxrwxrwt    2 0        0               40 2026-12-14 16:56:12 +0000 tmp' \
    'lrwxrwxrwx    1 0        0               12 2026-12-14 16:56:12 +0000 localtime -> /usr/share/zoneinfo/UTC' ;;
  *--full-time*) echo "ls: /nowhere/: No such file or directory" >&2; exit 1 ;;
  esac ;;
esac`,
		// As older busybox writes, with -e and no --full-time.
		"old busybox": `case $2 in
find) echo "find: unrecognized: -printf" >&2; exit 1 ;;
ls) case "$*" in
  *--full-time*) echo "ls: unrecognized option: full-time" >&2; exit 1 ;;
  *" /etc/") printf '%s\n' \
    '-rw-r--r--    1 0        0                9 Mon Dec 14 16:56:12 2026 hosts' \
    '-rw-r--r--    1 0        0                7 Fri Dec  4 16:56:12 2026 motd name' \
    'crw-rw-rw-    1 0        0           1,   3 Mon Dec 14 16:56:12 2026 null' \
    'drwxrwxrwt    2 0        0               40 Mon Dec 14 16:56:12 2026 tmp' \
    'lrwxrwxrwx    1 0        0               12 Mon Dec 14 16:56:12 2026 localtime -> /usr/share/zoneinfo/UTC' ;;
  *) echo "ls: /nowhere/: No such file or directory" >&2; exit 1 ;;
  esac ;;
esac`,
		"distroless": `echo 'OCI runtime exec failed: exec failed: unable to start container process: exec: "'$2'": executable file not found in $PATH: unknown' >&2; exit 126`,
	}[kind]
	execScript, err := imagetest.Script(scripts, "exec", exec)
	require.NoError(t, err)
	copyScript, err := imagetest.Script(scripts, "cp", `source=${2#*:}
full="`+root+`$source"
[ -e "$full" ] || { echo "Error response from daemon: Could not find the file $source in container ${2%%:*}" >&2; exit 1; }
cd "$(dirname "$full")" && exec tar -chf - "$(basename "$full")"`)
	require.NoError(t, err)
	inspect, err := imagetest.Script(scripts, "inspect", `cat <<'END'
[{"Name":"/shop-web-1","Mounts":[
 {"Type":"bind","Source":"/home/me/shop","Destination":"/work","RW":true},
 {"Type":"volume","Source":"/var/lib/docker/volumes/cache/_data","Destination":"/root/.cache/","RW":false}]}]
END`)
	require.NoError(t, err)
	return Engine{ContainerCommands: ContainerCommands{
		List: list, Exec: execScript + " {container}", Copy: copyScript + " -L {container}:{path} -", Inspect: inspect,
	}}, root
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
	assert.Equal(t, []string{"bin", "etc", "srv", "usr", "work"}, names)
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
