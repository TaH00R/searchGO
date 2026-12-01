package crawler

import (
	"errors"
	"sync"
	"testing"
)

func TestLifecycleTransitions(t *testing.T) {
	l := NewLifecycle()

	if l.State() != StateIdle {
		t.Fatal("expected idle state")
	}

	if err := l.start(); err != nil {
		t.Fatal(err)
	}

	if l.State() != StateRunning {
		t.Fatal("expected running state")
	}

	if err := l.Pause(); err != nil {
		t.Fatal(err)
	}

	if l.State() != StatePausing {
		t.Fatal("expected pausing state")
	}

	if !l.markPaused() {
		t.Fatal("pause completion rejected")
	}

	if l.State() != StatePaused {
		t.Fatal("expected paused state")
	}

	if err := l.Resume(); err != nil {
		t.Fatal(err)
	}

	if l.State() != StateRunning {
		t.Fatal("resume failed")
	}

	if err := l.Stop(); err != nil {
		t.Fatal(err)
	}

	if l.State() != StateStopping {
		t.Fatal("expected stopping state")
	}

	l.finish()

	if l.State() != StateFinished {
		t.Fatal("expected finished state")
	}
}

func TestLifecycleInvalidTransitions(t *testing.T) {
	l := NewLifecycle()

	operations := []func() error{
		l.Pause,
		l.Resume,
		l.Stop,
	}

	for _, operation := range operations {
		if err := operation(); !errors.Is(
			err,
			ErrInvalidLifecycleTransition,
		) {
			t.Fatalf(
				"expected transition error, got %v",
				err,
			)
		}
	}

	if l.State() != StateIdle {
		t.Fatal("invalid transition changed state")
	}

	if err := l.start(); err != nil {
		t.Fatal(err)
	}

	if err := l.start(); !errors.Is(
		err,
		ErrInvalidLifecycleTransition,
	) {
		t.Fatal("duplicate start accepted")
	}

	l.finish()

	if err := l.Resume(); !errors.Is(
		err,
		ErrInvalidLifecycleTransition,
	) {
		t.Fatal("finished crawler was resumed")
	}
}

func TestLifecycleNotifications(t *testing.T) {
	l := NewLifecycle()

	state, changed := l.Observe()

	if state != StateIdle {
		t.Fatal("incorrect initial state")
	}

	if err := l.start(); err != nil {
		t.Fatal(err)
	}

	select {
	case <-changed:
		// Notification received.
	default:
		t.Fatal("missing transition notification")
	}

	state, next := l.Observe()

	if state != StateRunning {
		t.Fatal("incorrect running state")
	}

	select {
	case <-next:
		t.Fatal("new notification channel closed")
	default:
	}

	if err := l.Pause(); err != nil {
		t.Fatal(err)
	}

	select {
	case <-next:
		// Notification received.
	default:
		t.Fatal("missing pause notification")
	}
}

func TestLifecycleCancelPause(t *testing.T) {
	l := NewLifecycle()

	if err := l.start(); err != nil {
		t.Fatal(err)
	}

	if err := l.Pause(); err != nil {
		t.Fatal(err)
	}

	if err := l.Resume(); err != nil {
		t.Fatal(err)
	}

	if l.markPaused() {
		t.Fatal("stale pause was completed")
	}

	if l.State() != StateRunning {
		t.Fatal("resume was overwritten")
	}
}

func TestLifecycleStopDuringPause(t *testing.T) {
	l := NewLifecycle()

	if err := l.start(); err != nil {
		t.Fatal(err)
	}

	if err := l.Pause(); err != nil {
		t.Fatal(err)
	}

	if err := l.Stop(); err != nil {
		t.Fatal(err)
	}

	if l.markPaused() {
		t.Fatal("pause overwrote stop request")
	}

	if l.State() != StateStopping {
		t.Fatal("stop request was lost")
	}

	// Repeated stop requests are harmless.
	if err := l.Stop(); err != nil {
		t.Fatal(err)
	}

	l.finish()

	if l.State() != StateFinished {
		t.Fatal("cleanup completion failed")
	}
}

func TestLifecycleConcurrentAccess(t *testing.T) {
	l := NewLifecycle()

	if err := l.start(); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for i := 0; i < 32; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < 1000; j++ {
				_ = l.Pause()
				_ = l.Resume()

				l.State()
				l.Observe()
			}
		}()
	}

	wg.Wait()

	if err := l.Stop(); err != nil {
		t.Fatal(err)
	}

	l.finish()

	if l.State() != StateFinished {
		t.Fatal("incorrect final state")
	}
}
