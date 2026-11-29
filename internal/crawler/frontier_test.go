package crawler

import "testing"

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
