package audio

import "testing"

func TestMirrorDoubleStop(t *testing.T) {
	m := &Mirror{quit: make(chan struct{}), done: make(chan error, 1)}
	close(m.done)
	m.Stop()
	m.Stop() // must not panic with close of closed channel
}
