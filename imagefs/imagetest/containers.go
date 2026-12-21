package imagetest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ContainerScripts are commands that stand for an engine's container
// commands, as imagefs.ContainerCommands takes them: List, Exec, Copy,
// Inspect and Put.
type ContainerScripts struct {
	List    string
	Exec    string
	Copy    string
	Inspect string
	Put     string
}

// ContainerKinds are the containers the scripts can stand for: "gnu"
// (find writes as asked), "busybox" (find has no -printf; ls writes
// full times, as busybox 1.36 does), "old busybox" (ls -e only) and
// "distroless" (neither find nor ls).
var ContainerKinds = []string{"gnu", "busybox", "old busybox", "distroless"}

// WriteContainerFiles writes a container's files under root: etc/hosts,
// etc/motd and etc/passwd (root, and shop at /home/shop), the user's
// home/shop/.profile, work/notes with spaces.txt, usr/bin/tool, an
// empty srv and bin, a link to usr/bin; each made 2026-12-14 16:56:12
// UTC.
func WriteContainerFiles(root string) error {
	for name, content := range map[string]string{
		"etc/hosts":                  "localhost",
		"etc/motd":                   "welcome",
		"etc/passwd":                 "root:x:0:0:root:/root:/bin/sh\nshop:x:1000:1000::/home/shop:/bin/sh\n",
		"home/shop/.profile":         "export PATH",
		"work/notes with spaces.txt": "notes",
		"usr/bin/tool":               "#!/bin/sh",
	} {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return fmt.Errorf("writing the container's files: %w", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return fmt.Errorf("writing the container's files: %w", err)
		}
	}
	for _, step := range []func() error{
		func() error { return os.Chmod(filepath.Join(root, "usr/bin/tool"), 0o755) },
		func() error { return os.Mkdir(filepath.Join(root, "srv"), 0o755) },
		func() error { return os.Symlink("usr/bin", filepath.Join(root, "bin")) },
	} {
		if err := step(); err != nil {
			return fmt.Errorf("writing the container's files: %w", err)
		}
	}
	when := time.Date(2026, 12, 14, 16, 56, 12, 0, time.UTC)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&fs.ModeSymlink != 0 {
			return err
		}
		return os.Chtimes(path, when, when)
	})
	if err != nil {
		return fmt.Errorf("writing the container's files: %w", err)
	}
	return nil
}

// FakeContainers writes scripts into folder that stand for docker over
// the files under root, as the container shop-web-1 (compose app shop,
// service web) of a kind (see ContainerKinds), run as the user shop in
// /work, with a bind mount at /work and a read-only volume at
// /root/.cache. A second container, lonely, is listed too. Put unpacks
// a tar into a folder under root, as cp -a - does.
func FakeContainers(folder string, root string, kind string) (ContainerScripts, error) {
	execs := map[string]string{
		"gnu": `container=$1; shift
[ "$container" = shop-web-1 ] || { echo "Error response from daemon: No such container: $container" >&2; exit 1; }
tool=$1; shift
case $tool in
find) folder=$1; shift; exec find "` + root + `$folder" "$@" ;;
ls) exec ls "$@" ;;
esac`,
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
	}
	exec, ok := execs[kind]
	if !ok {
		return ContainerScripts{}, fmt.Errorf("%q is no kind of container: one of %s", kind, strings.Join(ContainerKinds, ", "))
	}
	var scripts ContainerScripts
	var err error
	write := func(name string, body string) string {
		if err != nil {
			return ""
		}
		var written string
		written, err = Script(folder, name, body)
		return written
	}
	scripts.List = write("ps", `cat <<'END'
{"ID":"0a1b2c3d4e5f","Names":"shop-web-1","Image":"shop:1.0","Status":"Up 2 hours","Labels":"com.docker.compose.project=shop,com.docker.compose.service=web"}
{"ID":"ffeeddccbbaa","Names":"lonely","Image":"alpine","Status":"Up 5 minutes","Labels":""}
END`)
	scripts.Exec = write("exec", exec) + " {container}"
	scripts.Copy = write("cp", `source=${2#*:}
full="`+root+`$source"
[ -e "$full" ] || { echo "Error response from daemon: Could not find the file $source in container ${2%%:*}" >&2; exit 1; }
cd "$(dirname "$full")" && exec tar -chf - "$(basename "$full")"`) + " -L {container}:{path} -"
	scripts.Put = write("put", `[ "$1" = -a ] && [ "$2" = - ] || { echo "put: as cp -a - container:folder" >&2; exit 2; }
container=${3%%:*}
[ "$container" = shop-web-1 ] || { echo "Error response from daemon: No such container: $container" >&2; exit 1; }
folder=${3#*:}
full="`+root+`$folder"
[ -d "$full" ] || { echo "Error response from daemon: Could not find the file $folder in container $container" >&2; exit 1; }
exec tar -xf - -C "$full"`) + " -a - {container}:{folder}"
	scripts.Inspect = write("inspect", `cat <<'END'
[{"Name":"/shop-web-1","Config":{"User":"shop","WorkingDir":"/work"},"Mounts":[
 {"Type":"bind","Source":"/home/me/shop","Destination":"/work","RW":true},
 {"Type":"volume","Source":"/var/lib/docker/volumes/cache/_data","Destination":"/root/.cache/","RW":false}]}]
END`)
	return scripts, err
}
