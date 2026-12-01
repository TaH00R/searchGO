package crawler

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MemoryFrontierAdapter provides lifecycle
// management around the existing memory frontier.
type MemoryFrontierAdapter struct {
	mu sync.Mutex

	frontier *Frontier

	// Tasks currently reserved by the coordinator.
	inProgress map[string]CrawlTask

	// Number of unique URLs discovered per origin.
	originDiscovered map[string]int
}

// NewMemoryFrontierAdapter creates an in-memory
// implementation of the common frontier contract.
func NewMemoryFrontierAdapter(
	capacity int,
) (*MemoryFrontierAdapter, error) {
	if capacity <= 0 {
		return nil, fmt.Errorf(
			"invalid memory frontier capacity",
		)
	}

	return &MemoryFrontierAdapter{
		frontier: NewBoundedFrontier(capacity),

		inProgress: make(
			map[string]CrawlTask,
		),

		originDiscovered: make(
			map[string]int,
		),
	}, nil
}

// Verify interface compatibility at compile time.
var _ TaskFrontier = (*MemoryFrontierAdapter)(nil)

// PushBatch inserts unique tasks while respecting
// the global discovery capacity.
func (m *MemoryFrontierAdapter) PushBatch(
	ctx context.Context,
	tasks []CrawlTask,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	// Validate all tasks before modifying the queue.
	for _, task := range tasks {
		if err := validatePersistentTask(task); err != nil {
			return 0, err
		}
	}

	m.mu.Lock()

	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	inserted := 0

	for _, task := range tasks {
		if m.frontier.Discovered() >=
			m.frontier.Capacity() {

			break
		}

		if m.frontier.Push(task) {
			m.originDiscovered[task.Origin]++

			inserted++
		}
	}

	return inserted, nil
}

// Push inserts a newly discovered task.
func (m *MemoryFrontierAdapter) Push(
	ctx context.Context,
	task CrawlTask,
) (bool, error) {
	inserted, err := m.PushBatch(
		ctx,
		[]CrawlTask{task},
	)

	return inserted == 1, err
}

// Seen reports whether the URL has previously
// been discovered.
func (m *MemoryFrontierAdapter) Seen(
	ctx context.Context,
	targetURL string,
) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.frontier.Seen(targetURL), nil
}

// Discovered returns the total unique URL count.
func (m *MemoryFrontierAdapter) Discovered(
	ctx context.Context,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.frontier.Discovered(), nil
}

// OriginDiscovered returns the number of unique
// URLs discovered for a particular origin.
func (m *MemoryFrontierAdapter) OriginDiscovered(
	ctx context.Context,
	origin string,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.originDiscovered[origin], nil
}

// Len returns the number of waiting tasks.
func (m *MemoryFrontierAdapter) Len(
	ctx context.Context,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.frontier.Len(), nil
}

// Empty reports whether the waiting queue is empty.
func (m *MemoryFrontierAdapter) Empty(
	ctx context.Context,
) (bool, error) {
	count, err := m.Len(ctx)

	if err != nil {
		return false, err
	}

	return count == 0, nil
}

// Capacity returns the configured discovery limit.
func (m *MemoryFrontierAdapter) Capacity() int {
	return m.frontier.Capacity()
}

// makeOriginExclusions converts origin exclusions
// into a constant-time lookup map.
func makeOriginExclusions(
	origins []string,
) map[string]struct{} {
	excluded := make(
		map[string]struct{},
		len(origins),
	)

	for _, origin := range origins {
		excluded[origin] = struct{}{}
	}

	return excluded
}

// Claim reserves the next eligible memory task
// and records its in-progress state.
func (m *MemoryFrontierAdapter) Claim(
	ctx context.Context,
	now time.Time,
	excludedOrigins []string,
) (CrawlTask, bool, error) {
	if err := ctx.Err(); err != nil {
		return CrawlTask{}, false, err
	}

	excluded := makeOriginExclusions(
		excludedOrigins,
	)

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return CrawlTask{}, false, err
	}

	task, ok := m.frontier.PopEligible(
		func(task CrawlTask) bool {
			if _, blocked := excluded[task.Origin]; blocked {
				return false
			}

			return !task.RetryAt.After(now)
		},
	)

	if !ok {
		return CrawlTask{}, false, nil
	}

	m.inProgress[task.URL] = task

	return task, true, nil
}

// NextReadyAt returns the earliest waiting
// deadline outside excluded origins.
func (m *MemoryFrontierAdapter) NextReadyAt(
	ctx context.Context,
	excludedOrigins []string,
) (time.Time, bool, error) {
	if err := ctx.Err(); err != nil {
		return time.Time{}, false, err
	}

	excluded := makeOriginExclusions(
		excludedOrigins,
	)

	m.mu.Lock()
	defer m.mu.Unlock()

	readyAt, found := m.frontier.NextEligibleAt(
		func(task CrawlTask) bool {
			_, blocked := excluded[task.Origin]

			return !blocked
		},
	)

	return readyAt, found, nil
}

// finishTask removes a claimed task from the
// in-progress collection.
func (m *MemoryFrontierAdapter) finishTask(
	ctx context.Context,
	targetURL string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	if _, exists := m.inProgress[targetURL]; !exists {
		return fmt.Errorf(
			"%w: %s",
			ErrInvalidTaskState,
			targetURL,
		)
	}

	delete(
		m.inProgress,
		targetURL,
	)

	return nil
}

// Complete marks a claimed task as processed.
func (m *MemoryFrontierAdapter) Complete(
	ctx context.Context,
	targetURL string,
) error {
	return m.finishTask(ctx, targetURL)
}

// Fail terminates a permanently failed task.
func (m *MemoryFrontierAdapter) Fail(
	ctx context.Context,
	targetURL string,
	cause error,
) error {
	return m.finishTask(ctx, targetURL)
}

// Block terminates a policy-rejected task.
func (m *MemoryFrontierAdapter) Block(
	ctx context.Context,
	targetURL string,
	reason string,
) error {
	return m.finishTask(ctx, targetURL)
}

// ScheduleRetry returns a claimed task to the
// waiting queue with an updated retry deadline.
func (m *MemoryFrontierAdapter) ScheduleRetry(
	ctx context.Context,
	targetURL string,
	retryAt time.Time,
	cause error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if retryAt.IsZero() ||
		retryAt.UnixMilli() <= 0 {

		return fmt.Errorf(
			"invalid retry deadline",
		)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	task, exists := m.inProgress[targetURL]

	if !exists {
		return fmt.Errorf(
			"%w: %s",
			ErrInvalidTaskState,
			targetURL,
		)
	}

	task.Retries++
	task.RetryAt = retryAt

	if !m.frontier.Requeue(task) {
		return fmt.Errorf(
			"unable to requeue task: %s",
			targetURL,
		)
	}

	delete(
		m.inProgress,
		targetURL,
	)

	return nil
}

// Release returns an interrupted task to the
// waiting queue without consuming another retry.
func (m *MemoryFrontierAdapter) Release(
	ctx context.Context,
	targetURL string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	task, exists := m.inProgress[targetURL]

	if !exists {
		return fmt.Errorf(
			"%w: %s",
			ErrInvalidTaskState,
			targetURL,
		)
	}

	if !m.frontier.Requeue(task) {
		return fmt.Errorf(
			"unable to release task: %s",
			targetURL,
		)
	}

	delete(
		m.inProgress,
		targetURL,
	)

	return nil
}

// Recover returns all outstanding memory claims
// to the waiting queue.
//
// Call only when no workers are active.
func (m *MemoryFrontierAdapter) Recover(
	ctx context.Context,
) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	recovered := 0

	for targetURL, task := range m.inProgress {
		if !m.frontier.Requeue(task) {
			return recovered, fmt.Errorf(
				"unable to recover task: %s",
				targetURL,
			)
		}

		delete(
			m.inProgress,
			targetURL,
		)

		recovered++
	}

	return recovered, nil
}

// Close releases resources associated with the
// memory frontier.
//
// No external resources require closing.
func (m *MemoryFrontierAdapter) Close() error {
	return nil
}
