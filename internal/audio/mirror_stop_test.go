package audio

import (
	"testing"
	"time"
)

func TestMirrorSlowDriverDoesNotBlockStop(t *testing.T) {
	m := &Mirror{quit: make(chan struct{}), done: make(chan error, 1)}
	defer close(m.done)
	returned := make(chan struct{})
	go func() { m.Stop(); close(returned) }()
	select {
	case <-returned:
		select {
		case <-m.quit:
		default:
			t.Fatal("worker not signalled")
		}
	case <-time.After(time.Second):
		t.Fatal("stop blocked on driver cleanup")
	}
}

func TestMirrorDoubleStop(t *testing.T) {
	m := &Mirror{quit: make(chan struct{}), done: make(chan error, 1)}
	close(m.done)
	m.Stop()
	m.Stop() // must not panic with close of closed channel
}
