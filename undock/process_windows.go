package undock

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

// startProcess starts the app's binary again as a viewer. Its ends of the
// channel, and the extra files, are handles it inherits, named in the
// environment; it inherits no others.
func startProcess(extra []*os.File) (connection, error) {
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
	closeAll := func() {
		toViewer.Close()
		fromViewer.Close()
		fromApp.Close()
		toApp.Close()
	}
	var handles []syscall.Handle
	var numbers []uintptr
	for _, file := range append([]*os.File{toViewer, fromViewer}, extra...) {
		handle := file.Fd()
		// Go hands a child only handles already marked to be inherited.
		if err := windows.SetHandleInformation(windows.Handle(handle), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			closeAll()
			return connection{}, fmt.Errorf("handing the window its files: %w", err)
		}
		handles = append(handles, syscall.Handle(handle))
		numbers = append(numbers, handle)
	}
	command := exec.Command(binary)
	command.Env = append(os.Environ(), environment+"=1", handlesEnvironment+"="+formatHandles(numbers))
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: handles}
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

// handed are the handles the app gave the viewer, read once: the
// variable is cleared, so nothing the viewer starts takes them.
var handed = sync.OnceValues(func() ([]uintptr, error) {
	handles, err := parseHandles(os.Getenv(handlesEnvironment))
	_ = os.Unsetenv(handlesEnvironment)
	return handles, err
})

// viewerFiles are the viewer's ends of the channel.
func viewerFiles() (io.Reader, io.WriteCloser, error) {
	handles, err := handed()
	if err != nil {
		return nil, nil, err
	}
	if len(handles) < 2 {
		return nil, nil, errors.New("started as a window, but with no channel to the app")
	}
	return os.NewFile(handles[0], "from the app"), os.NewFile(handles[1], "to the app"), nil
}

// viewerMemory maps the frames' memory the app gave the viewer.
func viewerMemory(size int) ([]byte, error) {
	handles, err := handed()
	if err != nil {
		return nil, err
	}
	if len(handles) < 3 {
		return nil, errors.New("started with no frames' memory")
	}
	file := os.NewFile(handles[2], "frames")
	defer file.Close()
	return mapMemory(file, size)
}
