package crawler

import (
	"sync"
	"time"
)

type CrawlTask struct {
	URL     string
	Depth   int
	Origin  string
	Retries int
	RetryAt time.Time
}

type Frontier struct {
	mu       sync.RWMutex
	queue    []CrawlTask
	head     int
	seen     map[string]struct{}
	capacity int
}

func NewFrontier() *Frontier {
	return NewBoundedFrontier(0)
}

func NewBoundedFrontier(capacity int) *Frontier {
	if capacity < 0 {
		panic("frontier capacity cannot be negative")
	}

	return &Frontier{
		queue:    make([]CrawlTask, 0),
		seen:     make(map[string]struct{}),
		capacity: capacity,
	}
}

func (f *Frontier) Push(task CrawlTask) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, exists := f.seen[task.URL]; exists {
		return false
	}

	if f.capacity > 0 &&
		len(f.queue)-f.head >= f.capacity {
		return false
	}

	f.seen[task.URL] = struct{}{}
	f.queue = append(f.queue, task)

	return true
}

func (f *Frontier) Requeue(task CrawlTask) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, exists := f.seen[task.URL]; !exists {
		return false
	}

	if f.capacity > 0 &&
		len(f.queue)-f.head >= f.capacity {
		return false
	}

	f.queue = append(f.queue, task)

	return true
}

func (f *Frontier) NextReadyAt(
	readyAt func(CrawlTask) time.Time,
) (time.Time, bool) {

	f.mu.RLock()
	defer f.mu.RUnlock()

	var earliest time.Time
	found := false

	for i := f.head; i < len(f.queue); i++ {
		next := readyAt(f.queue[i])

		if !found || next.Before(earliest) {
			earliest = next
			found = true
		}
	}

	return earliest, found
}

func (f *Frontier) Pop() (CrawlTask, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.head == len(f.queue) {
		return CrawlTask{}, false
	}

	task := f.queue[f.head]

	f.queue[f.head] = CrawlTask{}
	f.head++

	if f.head == len(f.queue) {
		f.queue = f.queue[:0]
		f.head = 0

	} else if f.head >= 1024 &&
		f.head >= len(f.queue)/2 {

		f.queue = append(
			[]CrawlTask(nil),
			f.queue[f.head:]...,
		)

		f.head = 0
	}

	return task, true
}

func (f *Frontier) Len() int {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return len(f.queue) - f.head
}

func (f *Frontier) Empty() bool {
	return f.Len() == 0
}

func (f *Frontier) Seen(targetURL string) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()

	_, exists := f.seen[targetURL]

	return exists
}

func (f *Frontier) Discovered() int {
	f.mu.RLock()
	defer f.mu.RUnlock()

	return len(f.seen)
}

func (f *Frontier) Capacity() int {
	return f.capacity
}

func (f *Frontier) PopEligible(
	eligible func(CrawlTask) bool,
) (CrawlTask, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for i := f.head; i < len(f.queue); i++ {
		task := f.queue[i]

		if !eligible(task) {
			continue
		}

		copy(f.queue[i:], f.queue[i+1:])

		last := len(f.queue) - 1
		f.queue[last] = CrawlTask{}
		f.queue = f.queue[:last]

		if f.head == len(f.queue) {
			f.queue = f.queue[:0]
			f.head = 0
		}

		return task, true
	}

	return CrawlTask{}, false
}

// NextEligibleAt returns the earliest retry
// deadline among tasks accepted by the filter.
func (f *Frontier) NextEligibleAt(
	eligible func(CrawlTask) bool,
) (time.Time, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	var earliest time.Time
	found := false

	for i := f.head; i < len(f.queue); i++ {
		task := f.queue[i]

		if !eligible(task) {
			continue
		}

		if !found ||
			task.RetryAt.Before(earliest) {

			earliest = task.RetryAt
			found = true
		}
	}

	return earliest, found
}
