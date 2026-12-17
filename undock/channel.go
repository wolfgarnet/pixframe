package undock

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
)

// chunkSize is the most of a message a frame carries. A large message
// goes in chunks, with small messages between them, so an ask never waits
// behind a large payload or answer.
const chunkSize = 1 << 20

// frameHeader is a frame's stream (4 bytes), whether it is the message's
// last (1), and its length (4).
const frameHeader = 9

// errClosed is sending on, or waiting for, a channel that is closed.
var errClosed = errors.New("the other window is gone")

// channel carries messages both ways between the app and a viewer, each
// cut into frames. One goroutine writes, sending from every message
// waiting in turn; one reads, and keeps what came until the UI takes it.
type channel struct {
	writer io.WriteCloser

	lock    sync.Mutex
	changed *sync.Cond
	// queue are the messages being sent, the next to send a frame first;
	// stream numbers them.
	queue  []*outgoing
	stream uint32
	// closing says no more is sent: the writer closes once all is.
	closing bool
	// broken says writing failed: the other side is gone.
	broken bool
	// inbox is what came and wasn't taken; ended says the other side
	// closed, or sent what couldn't be read.
	inbox []message
	ended bool
	// written is closed when the writer has stopped.
	written chan struct{}
}

// outgoing is a message being sent, and how much of it is.
type outgoing struct {
	stream uint32
	data   []byte
	sent   int
}

func newChannel(reader io.Reader, writer io.WriteCloser) *channel {
	link := &channel{writer: writer, written: make(chan struct{})}
	link.changed = sync.NewCond(&link.lock)
	go link.write()
	go link.read(reader)
	return link
}

// send puts a message in line to send. Any goroutine may send.
func (link *channel) send(sent message) error {
	data, err := encode(sent)
	if err != nil {
		return fmt.Errorf("writing a message: %w", err)
	}
	link.lock.Lock()
	defer link.lock.Unlock()
	if link.closing || link.broken {
		return errClosed
	}
	link.stream++
	link.queue = append(link.queue, &outgoing{stream: link.stream, data: data})
	link.changed.Broadcast()
	return nil
}

// received takes what came, and whether the other side has gone: once it
// has, nothing more comes.
func (link *channel) received() ([]message, bool) {
	link.lock.Lock()
	defer link.lock.Unlock()
	taken := link.inbox
	link.inbox = nil
	return taken, link.ended
}

// next waits for the next message, as a viewer does for what to show
// before it has a window.
func (link *channel) next() (message, error) {
	link.lock.Lock()
	defer link.lock.Unlock()
	for len(link.inbox) == 0 && !link.ended {
		link.changed.Wait()
	}
	if len(link.inbox) == 0 {
		return message{}, errClosed
	}
	first := link.inbox[0]
	link.inbox = slices.Delete(link.inbox, 0, 1)
	return first, nil
}

// close sends what is in line, then closes the writer, so the other side
// reads to its end. It doesn't wait: see flushed.
func (link *channel) close() {
	link.lock.Lock()
	defer link.lock.Unlock()
	link.closing = true
	link.changed.Broadcast()
}

// flushed waits until the writer has stopped: all sent, or the other side
// gone. A process waits before it exits, or what is in line is lost.
func (link *channel) flushed() {
	<-link.written
}

func (link *channel) write() {
	defer close(link.written)
	defer link.writer.Close()
	link.lock.Lock()
	defer link.lock.Unlock()
	for {
		for len(link.queue) == 0 && !link.closing {
			link.changed.Wait()
		}
		if len(link.queue) == 0 {
			return
		}
		next := link.queue[0]
		link.queue = link.queue[1:]
		end := min(next.sent+chunkSize, len(next.data))
		last := end == len(next.data)
		link.lock.Unlock()
		err := writeFrame(link.writer, next.stream, last, next.data[next.sent:end])
		link.lock.Lock()
		if err != nil {
			link.broken = true
			link.queue = nil
			link.changed.Broadcast()
			return
		}
		next.sent = end
		if !last {
			// To the back, so what waits behind it goes first.
			link.queue = append(link.queue, next)
		}
	}
}

func writeFrame(writer io.Writer, stream uint32, last bool, chunk []byte) error {
	frame := make([]byte, frameHeader, frameHeader+len(chunk))
	binary.BigEndian.PutUint32(frame[0:4], stream)
	if last {
		frame[4] = 1
	}
	binary.BigEndian.PutUint32(frame[5:9], uint32(len(chunk)))
	_, err := writer.Write(append(frame, chunk...))
	return err
}

func (link *channel) read(reader io.Reader) {
	defer link.end()
	partial := map[uint32][]byte{}
	header := make([]byte, frameHeader)
	for {
		if _, err := io.ReadFull(reader, header); err != nil {
			return
		}
		stream := binary.BigEndian.Uint32(header[0:4])
		last := header[4] == 1
		length := int(binary.BigEndian.Uint32(header[5:9]))
		if length > chunkSize {
			return
		}
		data := partial[stream]
		start := len(data)
		data = slices.Grow(data, length)[:start+length]
		if _, err := io.ReadFull(reader, data[start:]); err != nil {
			return
		}
		if !last {
			partial[stream] = data
			continue
		}
		delete(partial, stream)
		var got message
		if err := decode(data, &got); err != nil {
			return
		}
		link.lock.Lock()
		link.inbox = append(link.inbox, got)
		link.changed.Broadcast()
		link.lock.Unlock()
	}
}

func (link *channel) end() {
	link.lock.Lock()
	defer link.lock.Unlock()
	link.ended = true
	link.changed.Broadcast()
}
