package imagefs

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAFilePut(t *testing.T) {
	when := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		folder  string
		file    string
		content string
		size    int64
		problem string
	}{
		{name: "a new file", folder: "/work", file: "notes.md", content: "new", size: 3},
		{name: "a file replaced", folder: "/work", file: "notes with spaces.txt", content: "newer", size: 5},
		{name: "the root", folder: "/", file: "top", content: "x", size: 1},
		{name: "no folder", folder: "/nowhere", file: "notes.md", content: "new", size: 3, problem: "Could not find the file /nowhere"},
		{name: "a name with a folder", folder: "/work", file: "../etc/motd", content: "new", size: 3, problem: "invalid argument"},
		{name: "a name of none", folder: "/work", file: "..", content: "new", size: 3, problem: "invalid argument"},
		{name: "content short", folder: "/work", file: "short", content: "ab", size: 3, problem: "EOF"},
		{name: "content grown", folder: "/work", file: "grown", content: "abcd", size: 3, problem: "grew"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine, root := fakeContainers(t, "gnu")
			err := engine.Live("shop-web-1").Put(context.Background(), test.folder, test.file,
				strings.NewReader(test.content), test.size, when)
			if test.problem != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.problem)
				return
			}
			require.NoError(t, err)
			written := filepath.Join(root, test.folder, test.file)
			data, err := os.ReadFile(written)
			require.NoError(t, err)
			assert.Equal(t, test.content, string(data))
			info, err := os.Stat(written)
			require.NoError(t, err)
			assert.True(t, info.ModTime().Equal(when), "made when the file was")
		})
	}
}

func TestAFilePutInAContainerNotThere(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	err := engine.Live("gone").Put(context.Background(), "/work", "notes.md", strings.NewReader("new"), 3, time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "putting /work/notes.md: Error response from daemon: No such container: gone")
}

// TestAFilePutByDocker puts a file in a container of a real engine: it
// is the container's user's, and a link in its way is replaced, not
// written through. Skipped where Docker can't be reached, or has no
// image to run (PIXFRAME_TEST_IMAGE, ubuntu:24.04 by default).
func TestAFilePutByDocker(t *testing.T) {
	image := os.Getenv("PIXFRAME_TEST_IMAGE")
	if image == "" {
		image = "ubuntu:24.04"
	}
	docker := func(arguments ...string) (string, error) {
		var output bytes.Buffer
		command := exec.Command("docker", arguments...)
		command.Stdout, command.Stderr = &output, &output
		err := command.Run()
		return strings.TrimSpace(output.String()), err
	}
	if _, err := docker("image", "inspect", image); err != nil {
		t.Skipf("no Docker to put a file with, or no %s in it", image)
	}
	name := "pixframe-put-test-" + strings.ReplaceAll(t.Name(), "/", "-")
	docker("rm", "-f", name)
	_, err := docker("run", "-d", "--name", name, "--user", "1234:1234", "--entrypoint", "sleep", image, "120")
	require.NoError(t, err)
	t.Cleanup(func() { docker("rm", "-f", name) })
	_, err = docker("exec", name, "sh", "-c", "mkdir /tmp/put && echo secret > /tmp/outside && ln -s /tmp/outside /tmp/put/notes.md")
	require.NoError(t, err)

	err = Engine{}.Live(name).Put(context.Background(), "/tmp/put", "notes.md", strings.NewReader("new\n"), 4, time.Now())
	require.NoError(t, err)

	listed, err := docker("exec", name, "stat", "-c", "%F %u:%g %a", "/tmp/put/notes.md")
	require.NoError(t, err)
	assert.Equal(t, "regular file 1234:1234 644", listed, "the container's user's, the link replaced")
	outside, err := docker("exec", name, "cat", "/tmp/outside")
	require.NoError(t, err)
	assert.Equal(t, "secret", outside, "not written through the link")

	_, err = docker("exec", name, "mkdir", "/tmp/put/folder")
	require.NoError(t, err)
	err = Engine{}.Live(name).Put(context.Background(), "/tmp/put", "folder", strings.NewReader("new\n"), 4, time.Now())
	require.Error(t, err, "a folder by the name refused")
}

// A large file put in a container not there says the engine's words, not
// the closed pipe its tar was written to.
func TestALargeFilePutInAContainerNotThere(t *testing.T) {
	engine, _ := fakeContainers(t, "gnu")
	size := int64(8 << 20)
	err := engine.Live("gone").Put(context.Background(), "/work", "large", bytes.NewReader(make([]byte, size)), size, time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "No such container: gone")
}
