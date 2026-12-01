package crawler

import (
	"errors"
	"fmt"
	"sync"
)

type LifecycleState string

const (
	StateIdle     LifecycleState = "idle"
	StateRunning  LifecycleState = "running"
	StatePausing  LifecycleState = "pausing"
	StatePaused   LifecycleState = "paused"
	StateStopping LifecycleState = "stopping"
	StateFinished LifecycleState = "finished"
)

var ErrInvalidLifecycleTransition = errors.New(
	"invalid crawler lifecycle transition",
)

type Lifecycle struct {
	mu      sync.Mutex
	state   LifecycleState
	changed chan struct{}
}

func NewLifecycle() *Lifecycle {
	return &Lifecycle{
		state:   StateIdle,
		changed: make(chan struct{}),
	}
}

func (l *Lifecycle) State() LifecycleState {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.state
}

func (l *Lifecycle) Observe() (
	LifecycleState,
	<-chan struct{},
) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.state, l.changed
}

func (l *Lifecycle) transitionLocked(
	next LifecycleState,
) {
	if l.state == next {
		return
	}

	l.state = next
	close(l.changed)

	l.changed = make(chan struct{})
}

func (l *Lifecycle) transition(
	next LifecycleState,
	allowed ...LifecycleState,
) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, state := range allowed {
		if l.state == state {
			l.transitionLocked(next)
			return nil
		}
	}

	return fmt.Errorf(
		"%w: %s -> %s",
		ErrInvalidLifecycleTransition,
		l.state,
		next,
	)
}

func (l *Lifecycle) start() error {
	return l.transition(
		StateRunning,
		StateIdle,
	)
}

func (l *Lifecycle) Pause() error {
	return l.transition(
		StatePausing,
		StateRunning,
	)
}

func (l *Lifecycle) markPaused() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.state != StatePausing {
		return false
	}

	l.transitionLocked(StatePaused)

	return true
}

func (l *Lifecycle) Resume() error {
	return l.transition(
		StateRunning,
		StatePaused,
		StatePausing,
	)
}

func (l *Lifecycle) Stop() error {
	return l.transition(
		StateStopping,
		StateRunning,
		StatePausing,
		StatePaused,
		StateStopping,
	)
}

func (l *Lifecycle) finish() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.transitionLocked(StateFinished)
}
