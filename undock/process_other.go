//go:build !unix && !windows

package undock

import (
	"errors"
	"io"
	"os"
)

// errNotHere is undocking where the channel isn't made: it is on Unix and
// Windows.
var errNotHere = errors.New("undocking works on Linux, macOS and Windows only")

func startProcess(extra []*os.File) (connection, error) { return connection{}, errNotHere }

func viewerFiles() (io.Reader, io.WriteCloser, error) { return nil, nil, errNotHere }

func newMemory(size int) (*os.File, []byte, error) { return nil, nil, errNotHere }

func mapMemory(file *os.File, size int) ([]byte, error) { return nil, errNotHere }

func unmapMemory(memory []byte) {}

func viewerMemory(size int) ([]byte, error) { return nil, errNotHere }

func duplicate(file *os.File) (*os.File, error) { return nil, errNotHere }
