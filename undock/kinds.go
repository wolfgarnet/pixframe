// Package undock takes views out of the app into windows of their own on
// the desktop. Ebiten has one window to a process, so each undocked
// window is the app's own binary started again as a viewer: the app sends
// it a kind and a payload, and the viewer builds the view from them with
// the app's code. A viewer asks the app for what only the app holds, such
// as rows from its one database connection, and the app answers.
//
// The app makes its Kinds once, and gives them both to Serve, first thing
// in main, and to its Host, which opens viewers and answers their asks.
package undock

import (
	"fmt"
	"reflect"
	"strings"
)

// reserved starts the names of the framework's own kinds.
const reserved = "pixframe."

// Kinds are the kinds of window an app undocks: each a name, the type of
// the payload it is sent, and how a viewer builds its view from that.
// Both processes need the same kinds, so the app makes them in one place.
type Kinds struct {
	kinds map[string]kind
}

// kind is a registered kind: how its payload is written, after a check
// of its type, and how a viewer builds from what was written.
type kind struct {
	encode func(payload any) ([]byte, error)
	build  func(viewer *Viewer, body []byte) error
}

// NewKinds makes a set of kinds with the framework's own: snapshots of
// a table and of a chart, and a stream of frames (see Host.OpenTable,
// Host.OpenChart and Host.OpenStream).
func NewKinds() *Kinds {
	kinds := &Kinds{kinds: map[string]kind{}}
	register(kinds, tableKind, buildTable)
	register(kinds, chartKind, buildChart)
	register(kinds, streamKind, buildStream)
	return kinds
}

// Register adds a kind: its name, and how a viewer builds its view from
// the payload. The payload crosses between processes by encoding/gob, so
// its exported fields go and its functions and channels are left behind.
// A name taken, or one starting with "pixframe.", is the app's mistake,
// and panics.
func Register[Payload any](kinds *Kinds, name string, build func(viewer *Viewer, payload Payload) error) {
	if strings.HasPrefix(name, reserved) {
		panic(fmt.Sprintf("undock: %q: names starting with %q are the framework's", name, reserved))
	}
	if _, taken := kinds.kinds[name]; taken {
		panic(fmt.Sprintf("undock: a kind named %q is registered already", name))
	}
	register(kinds, name, build)
}

// register adds a kind with no checks of its name, as the framework's own.
func register[Payload any](kinds *Kinds, name string, build func(viewer *Viewer, payload Payload) error) {
	kinds.kinds[name] = kind{
		encode: func(payload any) ([]byte, error) {
			typed, ok := payload.(Payload)
			if !ok {
				return nil, fmt.Errorf("a %s window is sent a %s, not a %T", name, reflect.TypeFor[Payload](), payload)
			}
			return encode(box[Payload]{Value: typed})
		},
		build: func(viewer *Viewer, body []byte) error {
			var payload box[Payload]
			if err := decode(body, &payload); err != nil {
				return fmt.Errorf("reading what the %s window was sent: %w", name, err)
			}
			return build(viewer, payload.Value)
		},
	}
}
