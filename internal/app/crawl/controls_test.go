package crawl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	crawler "search-engine/internal/crawl/engine"
)

type mockCrawlController struct {
	state               crawler.LifecycleState
	pause, resume, stop int
	err                 error
}

func (m *mockCrawlController) State() crawler.LifecycleState { return m.state }
func (m *mockCrawlController) Pause() error {
	m.pause++
	if m.err == nil {
		m.state = crawler.StatePausing
	}
	return m.err
}
func (m *mockCrawlController) Resume() error {
	m.resume++
	if m.err == nil {
		m.state = crawler.StateRunning
	}
	return m.err
}
func (m *mockCrawlController) Stop() error {
	m.stop++
	if m.err == nil {
		m.state = crawler.StateStopping
	}
	return m.err
}

func TestInteractiveControlsSequence(t *testing.T) {
	m := &mockCrawlController{state: crawler.StateRunning}
	var output bytes.Buffer
	runInteractiveControls(context.Background(), m, strings.NewReader("status\n PAUSE \nstatus\nReSuMe\nunknown\nstop\npause\n"), &output)
	if m.pause != 1 || m.resume != 1 || m.stop != 1 || m.state != crawler.StateStopping {
		t.Fatalf("wrong commands: %+v", m)
	}
	for _, expected := range []string{"State: running", "pause requested", "State: pausing", "resume requested", "Unknown command: unknown", "stop requested"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("missing %q", expected)
		}
	}
}

func TestInteractiveControlsTransitionError(t *testing.T) {
	m := &mockCrawlController{state: crawler.StateRunning, err: errors.New("invalid transition")}
	var output bytes.Buffer
	runInteractiveControls(context.Background(), m, strings.NewReader("pause\nresume\nstop\nstatus\n"), &output)
	if strings.Count(output.String(), "invalid transition") != 3 || !strings.Contains(output.String(), "State: running") {
		t.Fatal(output.String())
	}
}

func TestInteractiveControlsInactive(t *testing.T) {
	for _, tc := range []struct {
		name      string
		state     crawler.LifecycleState
		cancelled bool
		input     string
	}{
		{"eof", crawler.StateRunning, false, ""},
		{"cancelled", crawler.StateRunning, true, "pause\nstop\n"},
		{"finished", crawler.StateFinished, false, "pause\nstop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancelled {
				cancel()
			}
			m := &mockCrawlController{state: tc.state}
			var output bytes.Buffer
			runInteractiveControls(ctx, m, strings.NewReader(tc.input), &output)
			if m.pause+m.resume+m.stop != 0 {
				t.Fatal("unexpected control")
			}
		})
	}
}

func TestCancellationOnly(t *testing.T) {
	failure := errors.New("storage failure")
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{nil, false}, {context.Canceled, true}, {fmt.Errorf("wrapped: %w", context.Canceled), true},
		{errors.Join(context.Canceled, nil), true}, {errors.Join(context.Canceled, failure), false},
		{context.DeadlineExceeded, false}, {failure, false},
	} {
		if cancellationOnly(tc.err) != tc.want {
			t.Fatalf("incorrect classification: %v", tc.err)
		}
	}
}
