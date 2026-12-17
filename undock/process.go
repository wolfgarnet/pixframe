//go:build unix

package undock

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// The viewer's ends of the channel: what it reads from the app, and
// writes to it. Past stdin, stdout and stderr, which stay the process's
// own: the app's code runs in the viewer, and what it prints mustn't land
// in the channel.
const (
	viewerReads  = 3
	viewerWrites = 4
)

// startProcess starts the app's binary again as a viewer.
func startProcess() (connection, error) {
	binary, err := os.Executable()
	if err != nil {
		return connection{}, fmt.Errorf("finding the app's binary: %w", err)
	}
	toViewer, fromApp, err := os.Pipe()
	if err != nil {
		return connection{}, fmt.Errorf("making the pipe to the window: %w", err)
	}
	toApp, fromViewer, err := os.Pipe()
	if err != nil {
		toViewer.Close()
		fromApp.Close()
		return connection{}, fmt.Errorf("making the pipe from the window: %w", err)
	}
	command := exec.Command(binary)
	command.Env = append(os.Environ(), environment+"=1")
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.ExtraFiles = []*os.File{toViewer, fromViewer}
	err = command.Start()
	// The viewer's ends are its own now, or no one's.
	toViewer.Close()
	fromViewer.Close()
	if err != nil {
		fromApp.Close()
		toApp.Close()
		return connection{}, fmt.Errorf("starting %s: %w", binary, err)
	}
	return connection{reader: toApp, writer: fromApp, wait: command.Wait}, nil
}

// viewerFiles are the viewer's ends of the channel.
func viewerFiles() (io.Reader, io.WriteCloser, error) {
	reader := os.NewFile(viewerReads, "from the app")
	writer := os.NewFile(viewerWrites, "to the app")
	if reader == nil || writer == nil {
		return nil, nil, errors.New("started as a window, but with no channel to the app")
	}
	return reader, writer, nil
}
