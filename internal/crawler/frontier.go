package crawler

type CrawlTask struct {
	URL   string
	Depth int
}

type Frontier struct {
	queue []CrawlTask
	head  int
	seen  map[string]struct{}
}

func NewFrontier() *Frontier {
	return &Frontier{
		queue: make([]CrawlTask, 0),
		head:  0,
		seen:  make(map[string]struct{}),
	}
}

func (f *Frontier) Push(task CrawlTask) bool {
	if _, exists := f.seen[task.URL]; exists {
		return false
	}

	f.seen[task.URL] = struct{}{}
	f.queue = append(f.queue, task)
	return true
}

func (f *Frontier) Pop() (CrawlTask, bool) {
	if f.Empty() {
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
	return len(f.queue) - f.head
}

func (f *Frontier) Empty() bool {
	return f.Len() == 0
}

func (f *Frontier) Seen(targetURL string) bool {
	_, exists := f.seen[targetURL]
	return exists
}

func (f *Frontier) Discovered() int {
	return len(f.seen)
}
