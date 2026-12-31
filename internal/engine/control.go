package engine

import (
	"errors"
	"sync"
	"time"
)

// ErrCanceled ends the current item because the user canceled the run.
var ErrCanceled = errors.New("canceled")

type signals struct {
	paused, cancel, force bool
	changed               <-chan struct{}
}

// control carries pause, resume and cancel requests to whatever is running.
type control struct {
	mu      sync.Mutex
	s       signals
	ch      chan struct{}
	holding bool // the run is really standing still, not just asked to
}

func newControl() *control {
	c := &control{ch: make(chan struct{})}
	c.s.changed = c.ch
	return c
}

func (c *control) update(f func(*signals)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f != nil {
		f(&c.s)
	}
	close(c.ch)
	c.ch = make(chan struct{})
	c.s.changed = c.ch
}

func (c *control) get() signals {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.s
}

func (c *control) hold(v bool) {
	c.mu.Lock()
	c.holding = v
	c.mu.Unlock()
}

// gate blocks while the run is paused.
func (c *control) gate() error {
	defer c.hold(false)
	for {
		s := c.get()
		if s.cancel {
			return ErrCanceled
		}
		if !s.paused {
			return nil
		}
		c.hold(true)
		<-s.changed
	}
}

// sleep waits, but reacts to cancel at once.
func (c *control) sleep(d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		s := c.get()
		if s.cancel {
			return ErrCanceled
		}
		select {
		case <-t.C:
			return c.gate()
		case <-s.changed:
		}
	}
}
