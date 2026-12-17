package undock

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pair is two channels joined: what one sends, the other receives.
func pair() (*channel, *channel) {
	leftReads, rightWrites := io.Pipe()
	rightReads, leftWrites := io.Pipe()
	return newChannel(leftReads, leftWrites), newChannel(rightReads, rightWrites)
}

// gated holds writes back until it is opened.
type gated struct {
	open   chan struct{}
	writer io.WriteCloser
}

func (gate *gated) Write(data []byte) (int, error) {
	<-gate.open
	return gate.writer.Write(data)
}

func (gate *gated) Close() error { return gate.writer.Close() }

func TestMessagesCross(t *testing.T) {
	left, right := pair()
	require.NoError(t, left.send(message{Kind: askMessage, ID: 7, Name: "rows", Body: []byte("hello")}))
	got, err := right.next()
	require.NoError(t, err)
	assert.Equal(t, message{Kind: askMessage, ID: 7, Name: "rows", Body: []byte("hello")}, got)
}

func TestALargeMessageLetsSmallOnesPass(t *testing.T) {
	gate := &gated{open: make(chan struct{})}
	reads, writes := io.Pipe()
	gate.writer = writes
	sender := newChannel(bytes.NewReader(nil), gate)
	receiver := newChannel(reads, nopCloser{io.Discard})

	large := bytes.Repeat([]byte("x"), 3*chunkSize+5)
	require.NoError(t, sender.send(message{Kind: payloadMessage, Body: large}))
	require.NoError(t, sender.send(message{Kind: askMessage, ID: 1}))
	close(gate.open)

	first, err := receiver.next()
	require.NoError(t, err)
	assert.Equal(t, askMessage, first.Kind, "the small message goes between the large one's chunks")
	second, err := receiver.next()
	require.NoError(t, err)
	assert.Equal(t, large, second.Body)
}

func TestClosingEndsTheOtherSide(t *testing.T) {
	left, right := pair()
	require.NoError(t, left.send(message{Kind: askMessage}))
	left.close()
	assert.ErrorIs(t, left.send(message{Kind: askMessage}), errClosed, "nothing is sent once closed")

	got, err := right.next()
	require.NoError(t, err, "what was in line still goes")
	assert.Equal(t, askMessage, got.Kind)
	_, err = right.next()
	assert.ErrorIs(t, err, errClosed)
	_, gone := right.received()
	assert.True(t, gone)
	left.flushed()
}

func TestNonsenseEndsTheChannel(t *testing.T) {
	receiver := newChannel(bytes.NewReader([]byte{0, 0, 0, 1, 1, 0xff, 0xff, 0xff, 0xff}), nopCloser{io.Discard})
	assert.Eventually(t, func() bool {
		_, gone := receiver.received()
		return gone
	}, time.Second, time.Millisecond, "a frame longer than a chunk is refused")
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
