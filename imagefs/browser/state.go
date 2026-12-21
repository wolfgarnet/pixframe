package browser

import (
	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/tree"
)

// State is how the user left the browser: the image open, the views
// switched, the layer picked and the files as they had them (folders
// open, sort, filter, widths). Plain data, kept between runs.
type State struct {
	// Source is the image open; "" for none, or one from the engine not
	// kept.
	Source string `json:"source,omitempty"`
	// Container is the running container open, by its name; "" for
	// none.
	Container   string `json:"container,omitempty"`
	UpToLayer   bool   `json:"upToLayer,omitempty"`
	OnlyChanged bool   `json:"onlyChanged,omitempty"`
	// Layer is the layer picked, -1 for all.
	Layer int        `json:"layer"`
	Files tree.State `json:"files"`
}

// State is how the user has the browser now; while its image is still
// being opened, the state given for it.
func (browser *Browser) State() State {
	if browser.pending != nil {
		return *browser.pending
	}
	container := ""
	if browser.live != nil {
		container = browser.live.files.Container()
	}
	return State{
		Container:   container,
		Source:      browser.source,
		UpToLayer:   browser.options.UpToLayer,
		OnlyChanged: browser.options.OnlyChanged,
		Layer:       browser.layer,
		Files:       browser.files.State(),
	}
}

// SetState puts the browser as a State has it. Its image is opened, now
// if the browser is registered, else when it is, and the layer and the
// files are put as they were once it is read; with none, the image shown
// is closed. With a container the options open, a state of another is
// ignored.
func (browser *Browser) SetState(state State) {
	browser.options.UpToLayer = state.UpToLayer
	browser.options.OnlyChanged = state.OnlyChanged
	browser.options.Source = state.Source
	if open := browser.options.Engine.Containers.Open; open != "" && browser.options.Engine.Containers.Enabled {
		// The one container: a state of another, or of an image, is
		// ignored.
		if state.Container != open {
			return
		}
	}
	if state.Container != "" && browser.options.Engine.Containers.Enabled {
		browser.pending = &state
		if browser.window != nil {
			browser.OpenContainer(imagefs.Container{Name: state.Container})
		}
		return
	}
	if state.Source == "" {
		// None open, as the user left it.
		browser.pending = nil
		browser.Close()
		return
	}
	browser.pending = &state
	if browser.window != nil {
		browser.Open(state.Source)
	}
}

// applyPending puts the state given for an image, once it is open. An
// image other than the one it was for drops it.
func (browser *Browser) applyPending(path string) bool {
	pending := browser.pending
	browser.pending = nil
	if pending == nil || pending.Source != path {
		return false
	}
	browser.PickLayer(pending.Layer)
	browser.files.SetState(pending.Files)
	browser.foot.Label = browser.footText()
	return true
}

// HelpKeys are the browser's keys, for the app's help page; with
// ContainersOnly, not the layers'.
func (browser *Browser) HelpKeys() []help.Key {
	var keys []help.Key
	if !browser.options.ContainersOnly {
		keys = append(keys, help.Key{Key: "a layer, on the left", Does: "its own files, marked + ~ −; All layers: the image"})
	}
	return append(keys, []help.Key{
		{Key: "→ ← * and a letter", Does: "in the files: open, fold, open all, jump by name"},
		{Key: "/", Does: "filter the files by name"},
		{Key: "enter on a file", Does: "its contents: text by lines, or hex"},
		{Key: "enter on a link to a folder", Does: "go where it points; alt+← back"},
		{Key: "h, ctrl+s, ctrl+c", Does: "in a file: hex or text, save as, copy its path"},
		{Key: "esc", Does: "close the file, or stop an image opening"},
		{Key: "enter on a mount, on the left", Does: "in a container: go to its folder"},
		{Key: "f5", Does: "in a container: read its open folders again"},
	}...)
}
