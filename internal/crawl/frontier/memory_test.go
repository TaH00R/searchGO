package frontier

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFrontier(t *testing.T) {
	f := NewFrontier()

	f.Push(CrawlTask{
		URL:   "https://example.com/a",
		Depth: 0,
	})

	f.Push(CrawlTask{
		URL:   "https://example.com/b",
		Depth: 1,
	})

	added := f.Push(CrawlTask{
		URL:   "https://example.com/a",
		Depth: 2,
	})

	if added {
		t.Fatal("duplicate URL was accepted")
	}

	if f.Len() != 2 {
		t.Fatal("expected 2 pending tasks")
	}

	task, ok := f.Pop()

	if !ok || task.URL != "https://example.com/a" {
		t.Fatal("FIFO order violated")
	}

	task, ok = f.Pop()

	if !ok || task.URL != "https://example.com/b" {
		t.Fatal("FIFO order violated")
	}

	if !f.Empty() {
		t.Fatal("frontier should be empty")
	}

	if f.Discovered() != 2 {
		t.Fatal("expected 2 discovered URLs")
	}

	if !f.Seen("https://example.com/a") {
		t.Fatal("processed URL was forgotten")
	}

	if _, ok := f.Pop(); ok {
		t.Fatal("empty frontier returned a task")
	}
}

func TestFrontierConcurrentPush(t *testing.T) {
	f := NewFrontier()

	var wg sync.WaitGroup

	const workers = 32
	const urls = 100

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for j := 0; j < urls; j++ {
				f.Push(CrawlTask{
					URL: fmt.Sprintf(
						"https://example.com/%d", j,
					),
					Depth: 0,
				})
			}
		}()
	}

	wg.Wait()

	if f.Len() != urls {
		t.Fatalf(
			"expected %d tasks, got %d",
			urls, f.Len(),
		)
	}

	if f.Discovered() != urls {
		t.Fatalf(
			"expected %d discovered URLs, got %d",
			urls, f.Discovered(),
		)
	}
}

func TestFrontierConcurrentPop(t *testing.T) {
	f := NewFrontier()

	const total = 1000
	const workers = 32

	for i := 0; i < total; i++ {
		f.Push(CrawlTask{
			URL: fmt.Sprintf(
				"https://example.com/%d", i,
			),
		})
	}

	var wg sync.WaitGroup
	var count atomic.Int64
	var popped sync.Map

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for {
				task, ok := f.Pop()

				if !ok {
					return
				}

				if _, exists := popped.LoadOrStore(
					task.URL, struct{}{},
				); exists {
					t.Errorf(
						"duplicate pop: %s",
						task.URL,
					)
				}

				count.Add(1)
			}
		}()
	}

	wg.Wait()

	if count.Load() != total {
		t.Fatalf(
			"expected %d pops, got %d",
			total, count.Load(),
		)
	}

	if !f.Empty() {
		t.Fatal("frontier should be empty")
	}

	if f.Discovered() != total {
		t.Fatal("seen URLs should be preserved")
	}
}

func TestFrontierCapacity(t *testing.T) {
	f := NewBoundedFrontier(2)

	if f.Capacity() != 2 {
		t.Fatal("incorrect frontier capacity")
	}

	if !f.Push(CrawlTask{
		URL: "https://example.com/a",
	}) {
		t.Fatal("failed to insert first URL")
	}

	if !f.Push(CrawlTask{
		URL: "https://example.com/b",
	}) {
		t.Fatal("failed to insert second URL")
	}

	task := CrawlTask{
		URL: "https://example.com/c",
	}

	if f.Push(task) {
		t.Fatal("accepted URL despite full frontier")
	}

	if f.Seen(task.URL) {
		t.Fatal("rejected URL should not be marked seen")
	}

	if f.Len() != 2 {
		t.Fatal("frontier exceeded capacity")
	}

	if f.Discovered() != 2 {
		t.Fatal("rejected URL increased discovered count")
	}

	if _, ok := f.Pop(); !ok {
		t.Fatal("failed to remove task")
	}

	if !f.Push(task) {
		t.Fatal("URL should be accepted after freeing space")
	}

	if f.Len() != 2 {
		t.Fatal("expected 2 pending tasks")
	}

	if f.Discovered() != 3 {
		t.Fatal("expected 3 discovered URLs")
	}
}

func TestFrontierConcurrentAccess(t *testing.T) {
	f := NewFrontier()

	var wg sync.WaitGroup

	const workers = 16
	const iterations = 1000

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for j := 0; j < iterations; j++ {
				url := fmt.Sprintf(
					"https://example.com/%d/%d",
					id, j,
				)

				if !f.Push(CrawlTask{URL: url}) {
					t.Errorf("failed to push URL: %s", url)
					continue
				}

				if !f.Seen(url) {
					t.Errorf("URL not found: %s", url)
				}

				f.Len()
				f.Discovered()
				f.Empty()

				if _, ok := f.Pop(); !ok {
					t.Error("unexpected empty frontier")
				}
			}
		}(i)
	}

	wg.Wait()

	expected := workers * iterations

	if f.Discovered() != expected {
		t.Fatalf(
			"expected %d discovered URLs, got %d",
			expected, f.Discovered(),
		)
	}

	if !f.Empty() {
		t.Fatal("frontier should be empty")
	}
}

func TestFrontierPopEligible(t *testing.T) {
	f := NewFrontier()

	f.Push(CrawlTask{URL: "https://a.com/1"})
	f.Push(CrawlTask{URL: "https://a.com/2"})
	f.Push(CrawlTask{URL: "https://b.com/1"})

	task, ok := f.PopEligible(func(task CrawlTask) bool {
		return task.URL == "https://b.com/1"
	})

	if !ok || task.URL != "https://b.com/1" {
		t.Fatal("eligible task was not selected")
	}

	if f.Len() != 2 {
		t.Fatal("incorrect remaining task count")
	}

	task, ok = f.Pop()

	if !ok || task.URL != "https://a.com/1" {
		t.Fatal("remaining FIFO order was violated")
	}

	task, ok = f.Pop()

	if !ok || task.URL != "https://a.com/2" {
		t.Fatal("remaining task was lost")
	}

	if f.Discovered() != 3 {
		t.Fatal("discovered count changed")
	}
}

func TestFrontierRequeue(t *testing.T) {
	f := NewFrontier()

	task := CrawlTask{
		URL:    "https://example.com/a",
		Origin: "https://example.com",
	}

	if !f.Push(task) {
		t.Fatal("initial push failed")
	}

	task, ok := f.Pop()

	if !ok {
		t.Fatal("initial pop failed")
	}

	task.Retries++
	task.RetryAt = time.Now().Add(time.Second)

	if !f.Requeue(task) {
		t.Fatal("requeue failed")
	}

	if f.Discovered() != 1 {
		t.Fatal("requeue increased discovered count")
	}

	if f.Len() != 1 {
		t.Fatal("incorrect frontier length")
	}

	got, ok := f.Pop()

	if !ok || got != task {
		t.Fatal("retry metadata was lost")
	}
}

func TestFrontierRequeueUnknown(t *testing.T) {
	f := NewFrontier()

	task := CrawlTask{
		URL: "https://example.com/unknown",
	}

	if f.Requeue(task) {
		t.Fatal("unknown URL was requeued")
	}

	if !f.Empty() {
		t.Fatal("frontier should be empty")
	}
}

func TestFrontierRequeueCapacity(t *testing.T) {
	f := NewBoundedFrontier(1)

	first := CrawlTask{
		URL: "https://example.com/a",
	}

	second := CrawlTask{
		URL: "https://example.com/b",
	}

	if !f.Push(first) {
		t.Fatal("first push failed")
	}

	f.Pop()

	if !f.Push(second) {
		t.Fatal("second push failed")
	}

	if f.Requeue(first) {
		t.Fatal("frontier capacity exceeded")
	}
}

func TestFrontierDelayedTask(t *testing.T) {
	f := NewFrontier()

	now := time.Now()

	delayed := CrawlTask{
		URL:     "https://example.com/a",
		Retries: 1,
		RetryAt: now.Add(time.Minute),
	}

	ready := CrawlTask{
		URL: "https://example.com/b",
	}

	f.Push(delayed)
	f.Push(ready)

	eligible := func(task CrawlTask) bool {
		return !task.RetryAt.After(now)
	}

	task, ok := f.PopEligible(eligible)

	if !ok || task.URL != ready.URL {
		t.Fatal("ready task was not selected")
	}

	if _, ok := f.PopEligible(eligible); ok {
		t.Fatal("delayed task dispatched too early")
	}

	now = now.Add(2 * time.Minute)

	task, ok = f.PopEligible(eligible)

	if !ok || task.URL != delayed.URL {
		t.Fatal("delayed task did not become eligible")
	}
}

func TestFrontierNextReadyAt(t *testing.T) {
	f := NewFrontier()

	now := time.Now()

	delays := []time.Duration{
		8 * time.Second,
		3 * time.Second,
		12 * time.Second,
	}

	for i, delay := range delays {
		f.Push(CrawlTask{
			URL: fmt.Sprintf(
				"https://example.com/%d", i,
			),
			RetryAt: now.Add(delay),
		})
	}

	got, ok := f.NextReadyAt(
		func(task CrawlTask) time.Time {
			return task.RetryAt
		},
	)

	want := now.Add(3 * time.Second)

	if !ok || !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
