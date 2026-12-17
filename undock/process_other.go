//go:build !unix

package undock

import (
	"errors"
	"io"
)

// errNotHere is undocking where the channel isn't made yet: it needs file
// descriptors past stdin, stdout and stderr, which Windows hasn't.
var errNotHere = errors.New("undocking works on Linux and macOS only, for now")

func startProcess() (connection, error) { return connection{}, errNotHere }

func viewerFiles() (io.Reader, io.WriteCloser, error) { return nil, nil, errNotHere }
