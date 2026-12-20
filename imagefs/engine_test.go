package imagefs

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		command string
		words   []string
	}{
		{"docker image ls", []string{"docker", "image", "ls"}},
		{DefaultList, []string{"docker", "image", "ls", "--format", "{{json .}}"}},
		{`podman  save "my image"`, []string{"podman", "save", "my image"}},
		{`a 'b'"c" ''`, []string{"a", "bc", ""}},
		{"\ttool\t", []string{"tool"}},
	}
	for _, test := range cases {
		t.Run(test.command, func(t *testing.T) {
			words, err := splitCommand(test.command)
			require.NoError(t, err)
			assert.Equal(t, test.words, words)
		})
	}
	for _, broken := range []string{"", "  ", "docker 'save"} {
		_, err := splitCommand(broken)
		assert.Error(t, err, broken)
	}
}

func TestParseImages(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   []Local
	}{
		{
			name: "docker",
			output: `{"Containers":"N/A","CreatedAt":"2026-12-01 10:00:00 +0100 CET","CreatedSince":"3 weeks ago","ID":"0a1b2c3d4e5f","Repository":"shop","Tag":"1.0","Size":"77.9MB"}
{"CreatedSince":"2 days ago","ID":"ffeeddccbbaa","Repository":"<none>","Tag":"<none>","Size":"1.2GB"}

`,
			want: []Local{
				{Repository: "shop", Tag: "1.0", ID: "0a1b2c3d4e5f", Created: "3 weeks ago", Size: "77.9MB", Bytes: 77_900_000},
				{Repository: "<none>", Tag: "<none>", ID: "ffeeddccbbaa", Created: "2 days ago", Size: "1.2GB", Bytes: 1_200_000_000},
			},
		},
		{
			name:   "podman",
			output: `[{"Id":"abc","Names":["localhost/shop:2.0"],"Size":5850000,"CreatedAt":"2026-12-01T10:00:00Z"},{"Id":"def","Names":["registry:5000/base"],"Size":12}]`,
			want: []Local{
				{Repository: "localhost/shop", Tag: "2.0", ID: "abc", Created: "2026-12-01T10:00:00Z", Size: "5.8MB", Bytes: 5_850_000},
				{Repository: "registry:5000/base", ID: "def", Size: "12B", Bytes: 12},
			},
		},
		{name: "none", output: "\n", want: []Local{}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			images, err := parseImages([]byte(test.output))
			require.NoError(t, err)
			assert.Equal(t, test.want, images)
		})
	}
	_, err := parseImages([]byte("not json"))
	assert.Error(t, err)
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"77.9MB": 77_900_000, "5.85 MB": 5_850_000, "1.5kB": 1500, "2GiB": 2 << 30,
		"12B": 12, "1234": 1234, "": 0, "lots": 0, "N/A": 0,
	}
	for size, want := range cases {
		assert.Equal(t, want, parseSize(size), size)
	}
}

func TestReference(t *testing.T) {
	assert.Equal(t, "shop:1.0", Local{Repository: "shop", Tag: "1.0", ID: "abc"}.Reference())
	assert.Equal(t, "shop", Local{Repository: "shop", Tag: "<none>", ID: "abc"}.Reference())
	assert.Equal(t, "abc", Local{Repository: "<none>", Tag: "<none>", ID: "abc"}.Reference())
}

func TestEngine(t *testing.T) {
	folder := t.TempDir()
	archive := filepath.Join(folder, "shop.tar")
	require.NoError(t, imagetest.WriteDocker(archive, false, shop))
	script := func(name string, body string) string {
		command, err := imagetest.Script(folder, name, body)
		require.NoError(t, err)
		return command
	}
	list := script("list", `echo '{"ID":"abc","Repository":"shop","Tag":"1.0","Size":"2kB"}'`)
	save := script("save", `[ "$1" = shop:1.0 ] || { echo "No such image: $1" >&2; exit 1; }; cat '`+archive+`'`)
	ctx := context.Background()

	t.Run("lists", func(t *testing.T) {
		images, err := Engine{List: list}.Images(ctx)
		require.NoError(t, err)
		require.Len(t, images, 1)
		assert.Equal(t, "shop:1.0", images[0].Reference())
		assert.Equal(t, int64(2000), images[0].Bytes)
	})
	t.Run("saves as a stream", func(t *testing.T) {
		stream, err := Engine{Save: save}.Saving(ctx, "shop:1.0")
		require.NoError(t, err)
		data, err := io.ReadAll(stream)
		require.NoError(t, err)
		require.NoError(t, stream.Close())
		want, err := os.ReadFile(archive)
		require.NoError(t, err)
		assert.Equal(t, want, data)
	})
	t.Run("puts the image where it says", func(t *testing.T) {
		stream, err := Engine{Save: script("named", `echo "$1 $2"`) + " {image} after"}.Saving(ctx, "shop:1.0")
		require.NoError(t, err)
		data, err := io.ReadAll(stream)
		require.NoError(t, err)
		require.NoError(t, stream.Close())
		assert.Equal(t, "shop:1.0 after\n", string(data))
	})
	t.Run("says why it failed", func(t *testing.T) {
		stream, err := Engine{Save: save}.Saving(ctx, "gone:1")
		require.NoError(t, err)
		_, err = io.ReadAll(stream)
		require.Error(t, err, "the read fails, so nothing takes what was read for the image")
		assert.Contains(t, err.Error(), "saving gone:1: No such image: gone:1")
		assert.Equal(t, err, stream.Close())

		_, err = Engine{List: script("broken", `echo "Cannot connect to the daemon" >&2; exit 1`)}.Images(ctx)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "listing images: Cannot connect to the daemon")
	})
	t.Run("a command not found", func(t *testing.T) {
		_, err := Engine{List: filepath.Join(folder, "missing")}.Images(ctx)
		assert.Error(t, err)
		_, err = Engine{Save: filepath.Join(folder, "missing")}.Saving(ctx, "shop:1.0")
		assert.Error(t, err)
	})
	t.Run("stops when cancelled or closed early", func(t *testing.T) {
		slow := script("slow", `echo start; exec sleep 30`)
		cancelled, cancel := context.WithCancel(ctx)
		stream, err := Engine{Save: slow}.Saving(cancelled, "shop:1.0")
		require.NoError(t, err)
		started := time.Now()
		cancel()
		io.ReadAll(stream)
		stream.Close()
		assert.Less(t, time.Since(started), 10*time.Second)

		stream, err = Engine{Save: slow}.Saving(ctx, "shop:1.0")
		require.NoError(t, err)
		buffer := make([]byte, 3)
		_, err = stream.Read(buffer)
		require.NoError(t, err)
		started = time.Now()
		assert.NoError(t, stream.Close(), "closed early is no failure")
		assert.Less(t, time.Since(started), 10*time.Second)
	})
}
