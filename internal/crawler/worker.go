package crawler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

type CrawlStatus uint8

const (
	StatusUnknown CrawlStatus = iota
	StatusSuccess
	StatusBlocked
	StatusFailed
	StatusEmpty
	StatusCancelled
)

type CrawlResult struct {
	Task     CrawlTask
	Status   CrawlStatus
	Document *Document
	Links    []string
	Err      error

	Downloaded  bool
	Bytes       int
	BlockOrigin bool
}

type Worker struct {
	fetcher *Fetcher
	robots  *RobotsManager
	inScope func(string) bool
}

func NewWorker(
	fetcher *Fetcher,
	robots *RobotsManager,
	inScope func(string) bool,
) *Worker {
	return &Worker{
		fetcher: fetcher,
		robots:  robots,
		inScope: inScope,
	}
}

func (w *Worker) Process(
	ctx context.Context,
	task CrawlTask,
) CrawlResult {
	result := CrawlResult{
		Task: task,
	}

	if err := ctx.Err(); err != nil {
		result.Status = StatusCancelled
		result.Err = err

		return result
	}

	if !w.inScope(task.URL) {
		result.Status = StatusBlocked

		return result
	}

	allowed, err := w.robots.AllowedContext(
		ctx,
		task.URL,
	)

	if err != nil {
		if ctx.Err() != nil {
			result.Status = StatusCancelled
			result.Err = ctx.Err()

			return result
		}

		result.Status = StatusBlocked
		result.BlockOrigin = true
		result.Err = err

		return result
	}

	if !allowed {
		result.Status = StatusBlocked

		return result
	}

	if err := w.robots.WaitContext(
		ctx,
		task.URL,
	); err != nil {
		if ctx.Err() != nil {
			result.Status = StatusCancelled
			result.Err = ctx.Err()

			return result
		}

		result.Status = StatusFailed
		result.Err = err

		return result
	}

	response, err := w.fetcher.FetchContext(
		ctx,
		task.URL,
	)

	if err != nil {
		if ctx.Err() != nil {
			result.Status = StatusCancelled
			result.Err = ctx.Err()

			return result
		}

		result.Status = StatusFailed
		result.Err = err

		var statusErr *HTTPStatusError
		if errors.As(err, &statusErr) {
			switch statusErr.StatusCode {
			case http.StatusTooManyRequests,
				http.StatusServiceUnavailable:

				result.BlockOrigin = true
			}
		}

		return result
	}

	result.Downloaded = true
	result.Bytes = len(response.Body)

	if !w.inScope(response.FinalURL) {
		result.Status = StatusBlocked

		return result
	}

	if err := ctx.Err(); err != nil {
		result.Status = StatusCancelled
		result.Err = err

		return result
	}

	parsed, err := Parse(response.Body)

	if err != nil {
		result.Status = StatusFailed
		result.Err = err

		return result
	}

	if err := ctx.Err(); err != nil {
		result.Status = StatusCancelled
		result.Err = err

		return result
	}

	result.Links = ProcessLinks(
		response.FinalURL,
		parsed.Links,
	)

	if strings.TrimSpace(parsed.Text) == "" {
		result.Status = StatusEmpty

		return result
	}

	result.Document = &Document{
		URL:         response.FinalURL,
		Title:       parsed.Title,
		Description: parsed.Description,
		Text:        parsed.Text,
		Links:       result.Links,
		ContentHash: ContentHash(parsed.Text),
		Depth:       task.Depth,
		FetchedAt:   response.FetchedAt,
		Size:        len(response.Body),
	}

	result.Status = StatusSuccess

	return result
}

func (w *Worker) Run(
	ctx context.Context,
	jobs <-chan CrawlTask,
	results chan<- CrawlResult,
	wg *sync.WaitGroup,
) {
	defer wg.Done()

	for {
		select {
		case <-ctx.Done():
			return

		case task, ok := <-jobs:
			if !ok {
				return
			}

			result := w.Process(ctx, task)

			select {
			case results <- result:
				continue
			default:
			}

			select {
			case results <- result:
			case <-ctx.Done():
				return
			}
		}
	}
}

type WorkerPool struct {
	jobs    chan CrawlTask
	results chan CrawlResult
	done    chan struct{}

	closeOnce sync.Once
}

func NewWorkerPool(
	ctx context.Context,
	worker *Worker,
	workerCount int,
	queueSize int,
) (*WorkerPool, error) {
	if worker == nil ||
		worker.fetcher == nil ||
		worker.robots == nil ||
		worker.inScope == nil {

		return nil, fmt.Errorf(
			"invalid worker dependencies",
		)
	}

	if workerCount <= 0 {
		return nil, fmt.Errorf(
			"worker count must be positive",
		)
	}

	if queueSize < 0 {
		return nil, fmt.Errorf(
			"queue size cannot be negative",
		)
	}

	pool := &WorkerPool{
		jobs:    make(chan CrawlTask, queueSize),
		results: make(chan CrawlResult, queueSize),
		done:    make(chan struct{}),
	}

	var wg sync.WaitGroup

	wg.Add(workerCount)

	for i := 0; i < workerCount; i++ {
		go worker.Run(
			ctx,
			pool.jobs,
			pool.results,
			&wg,
		)
	}

	go func() {
		wg.Wait()

		close(pool.results)
		close(pool.done)
	}()

	return pool, nil
}

func (p *WorkerPool) Jobs() chan<- CrawlTask {
	return p.jobs
}

func (p *WorkerPool) Results() <-chan CrawlResult {
	return p.results
}

func (p *WorkerPool) Done() <-chan struct{} {
	return p.done
}

func (p *WorkerPool) CloseJobs() {
	p.closeOnce.Do(func() {
		close(p.jobs)
	})
}
