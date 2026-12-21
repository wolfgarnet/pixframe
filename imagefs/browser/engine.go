package browser

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/atomicfile"
	"github.com/wolfgarnet/pixframe/command"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/palette"
)

// Engine is the local Docker or Podman the browser opens images from:
// its commands, and whether "Open from Docker…" is offered. Its JSON is
// flat: {"enabled": true, "list": "…", "save": "…", "containers":
// {…}}.
type Engine struct {
	// Enabled offers "Open from Docker…"; off by default, as an app may
	// run where there is no engine.
	Enabled bool `json:"enabled,omitempty"`
	imagefs.Engine
	// Containers offers running containers, read live, and says how.
	Containers Containers `json:"containers,omitzero"`
}

// AskForLocal lists the engine's images and asks in the command line for
// one to open. With no Commands, it does nothing.
func (browser *Browser) AskForLocal() {
	if browser.Commands == nil {
		return
	}
	browser.ListLocal(func(images []imagefs.Local) {
		browser.Commands.Pick(&command.Pick{
			Heading: "Open a local image",
			Entries: func(typed string) []command.Entry { return browser.localEntries(images, typed) },
		})
	})
}

// ListLocal lists the engine's images behind the block, and gives them to
// listed; none, or a failure, is a notice instead.
func (browser *Browser) ListLocal(listed func(images []imagefs.Local)) {
	engine := browser.options.Engine.Engine
	browser.start("Listing the local images", "", func(ctx context.Context, started *job) func() {
		images, err := engine.Images(ctx)
		return func() {
			switch {
			case err != nil:
				browser.problem("Not listed: " + err.Error())
			case len(images) == 0:
				browser.say("There are no local images")
			default:
				listed(images)
			}
		}
	})
}

// localEntries are the images whose names match typed, best first, as
// the engine lists them when nothing is typed.
func (browser *Browser) localEntries(images []imagefs.Local, typed string) []command.Entry {
	type match struct {
		entry command.Entry
		score int
	}
	var matches []match
	for _, local := range images {
		reference := local.Reference()
		score, positions, ok := palette.Match(typed, reference)
		if !ok {
			continue
		}
		detail := local.ID
		if local.Created != "" {
			detail += " · made " + local.Created
		}
		matches = append(matches, match{score: score, entry: command.Entry{
			Label:     reference,
			Positions: positions,
			Hint:      local.Size,
			Detail:    detail,
			Fit:       command.FitMatch,
			Run:       func() { browser.OpenLocal(local) },
		}})
	}
	if typed != "" {
		slices.SortStableFunc(matches, func(first match, second match) int { return cmp.Compare(second.score, first.score) })
	}
	entries := make([]command.Entry, len(matches))
	for index, found := range matches {
		entries[index] = found.entry
	}
	return entries
}

// OpenLocal opens an image the engine has: the engine writes it out, and
// it is read as any archive is, behind the block, Escape cancelling
// both. It is written to a temporary file, removed once the image is
// closed, or with KeepSaved to that folder, where opening it again finds
// it.
func (browser *Browser) OpenLocal(local imagefs.Local) {
	reference := local.Reference()
	kept := ""
	if browser.options.KeepSaved != "" {
		kept = filepath.Join(browser.options.KeepSaved, SavedName(local))
		if _, err := os.Stat(kept); err == nil {
			browser.Open(kept)
			return
		}
	}
	engine := browser.options.Engine.Engine
	options := browser.loadOptions()
	tempDir := browser.options.TempDir
	browser.start("Saving "+reference, reference, func(ctx context.Context, started *job) func() {
		path, err := saveLocal(ctx, engine, local, kept, tempDir, started)
		var image *imagefs.Image
		if err == nil {
			started.say("Reading " + reference)
			options.Progress = started.progress
			image, err = imagefs.Load(ctx, path, options)
		}
		if err == nil && ctx.Err() != nil {
			// Cancelled as it ended: nothing will show it.
			image.Close()
			err = ctx.Err()
		}
		if err != nil && kept == "" && path != "" {
			os.Remove(path)
		}
		return func() {
			if err != nil {
				browser.problem("Not opened: " + err.Error())
				return
			}
			browser.show(image)
			browser.source = kept
			if kept == "" {
				browser.temporary = path
			}
		}
	})
}

// saveLocal has the engine write an image to kept, or with none to a
// temporary file, and says where. When the engine failed, its error says
// why better than the write's.
func saveLocal(ctx context.Context, engine imagefs.Engine, local imagefs.Local, kept string, tempDir string, started *job) (string, error) {
	stream, err := engine.Saving(ctx, local.Reference())
	if err != nil {
		return "", err
	}
	counted := &counting{reader: stream, started: started, total: local.Bytes}
	if kept != "" {
		// Whole or not at all: a save cut short isn't found next time.
		if err := atomicfile.WriteFrom(kept, counted, 0o644); err != nil {
			return kept, cmp.Or(stream.Close(), err)
		}
		if err := stream.Close(); err != nil {
			return kept, err
		}
		forgetOlder(kept, local)
		return kept, nil
	}
	file, err := os.CreateTemp(tempDir, "image-*.tar")
	if err != nil {
		stream.Close()
		return "", fmt.Errorf("saving %s: %w", local.Reference(), err)
	}
	if _, err := io.Copy(file, counted); err != nil {
		file.Close()
		return file.Name(), cmp.Or(stream.Close(), err)
	}
	if err := file.Close(); err != nil {
		stream.Close()
		return file.Name(), fmt.Errorf("saving %s: %w", local.Reference(), err)
	}
	return file.Name(), stream.Close()
}

// forgetOlder removes the builds of an image's reference kept before
// this one, so a tag rebuilt often doesn't fill the disk. A failure
// leaves them: they take room, but harm nothing.
func forgetOlder(kept string, local imagefs.Local) {
	folder, name := filepath.Split(kept)
	prefix := safeName(local.Reference()) + "-"
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		other := entry.Name()
		id, ok := strings.CutSuffix(strings.TrimPrefix(other, prefix), ".tar")
		if other == name || !strings.HasPrefix(other, prefix) || !ok || !shortID(id) {
			continue
		}
		os.Remove(filepath.Join(folder, other))
	}
}

// shortID says whether text is an image ID as SavedName shortens it.
func shortID(text string) bool {
	if len(text) != 12 {
		return false
	}
	for _, character := range text {
		if !strings.ContainsRune("0123456789abcdef", character) {
			return false
		}
	}
	return true
}

// SavedName is the name an image is kept by in KeepSaved: its reference
// and its ID, so a tag moved to a new image isn't taken for the old.
func SavedName(local imagefs.Local) string {
	safe := safeName
	name := safe(local.Reference())
	id := strings.TrimPrefix(local.ID, "sha256:")
	if len(id) > 12 {
		id = id[:12]
	}
	if id != "" && id != local.Reference() {
		name += "-" + safe(id)
	}
	return name + ".tar"
}

// safeName is a name with what a file's name can't hold as _.
func safeName(name string) string {
	return strings.Map(func(character rune) rune {
		switch {
		case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z',
			character >= '0' && character <= '9', character == '.', character == '-':
			return character
		}
		return '_'
	}, name)
}

// forgetTemporary removes the file an image from the engine was written
// to, once the image is closed.
func (browser *Browser) forgetTemporary() {
	if browser.temporary != "" {
		os.Remove(browser.temporary)
		browser.temporary = ""
	}
}
