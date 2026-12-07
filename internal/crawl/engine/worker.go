package engine

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"

	storage "search-engine/internal/corpus"
	fetch "search-engine/internal/crawl/fetcher"
	"search-engine/internal/crawl/frontier"
	"search-engine/internal/crawl/parser"
	robotrules "search-engine/internal/crawl/robots"
	"search-engine/internal/document"
	"search-engine/internal/urlutil"
)

type CrawlStatus uint8

const (
	StatusUnknown CrawlStatus = iota
	StatusSuccess
	StatusBlocked
	StatusFailed
	StatusEmpty
	StatusCancelled
	StatusRedirected
)

type CrawlResult struct {
	Task     frontier.CrawlTask
	Status   CrawlStatus
	Document *storage.Document
	Links    []string
	Err      error

	Downloaded  bool
	Bytes       int
	BlockOrigin bool
	RedirectURL string
}

type Worker struct {
	fetcher         *fetch.Fetcher
	robots          *robotrules.RobotsManager
	inScope         func(string) bool
	processor       *document.Processor
	maxDocumentSize int
}

func NewWorker(
	fetcher *fetch.Fetcher,
	robots *robotrules.RobotsManager,
	inScope func(string) bool,
) *Worker {
	return NewWorkerWithDocumentConfig(fetcher, robots, inScope, document.DefaultConfig())
}

func NewWorkerWithDocumentConfig(fetcher *fetch.Fetcher, robots *robotrules.RobotsManager, inScope func(string) bool, cfg document.Config) *Worker {
	if cfg.MaxDocumentSize <= 0 {
		cfg.MaxDocumentSize = document.DefaultConfig().MaxDocumentSize
	}
	return &Worker{fetcher: fetcher, robots: robots, inScope: inScope, processor: document.NewProcessor(cfg), maxDocumentSize: cfg.MaxDocumentSize}
}

func (w *Worker) Process(
	ctx context.Context,
	task frontier.CrawlTask,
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

		var statusErr *fetch.HTTPStatusError
		if errors.As(err, &statusErr) && isRedirectStatus(statusErr.StatusCode) {
			destination, redirectErr := resolveRedirect(task.URL, statusErr.Location)
			if redirectErr != nil {
				result.Status = StatusFailed
				result.Err = redirectErr
				return result
			}
			if !w.inScope(destination) {
				result.Status = StatusBlocked
				result.Err = fmt.Errorf("redirect outside crawl scope: %s", destination)
				return result
			}
			result.Status = StatusRedirected
			result.RedirectURL = destination
			return result
		}
		result.Status = StatusFailed
		result.Err = err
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

	if len(response.Body) > w.maxDocumentSize {
		result.Status = StatusFailed
		result.Err = document.ErrDocumentTooLarge
		return result
	}
	root, err := parser.ParseDOM(response.Body)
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
	result.Links = urlutil.ProcessLinks(response.FinalURL, parser.ExtractLinks(root))
	doc, err := w.processor.ProcessNodeMetadata(root, response.FinalURL)
	if cancelErr := ctx.Err(); cancelErr != nil {
		result.Status = StatusCancelled
		result.Err = cancelErr
		return result
	}
	if err != nil {
		if errors.Is(err, document.ErrEmptyHTML) || errors.Is(err, document.ErrEmptyContent) || errors.Is(err, document.ErrNoIndexableTerms) {
			result.Status = StatusEmpty
			return result
		}
		result.Status = StatusFailed
		result.Err = err
		return result
	}
	result.Document = &storage.Document{
		URL: doc.URL, Title: doc.Title, Description: doc.Description, Text: doc.Content,
		Headings: doc.Headings, Language: doc.Language, Length: doc.Length, Fingerprint: hex.EncodeToString(doc.Hash[:]),
		Links: result.Links, ContentHash: storage.ContentHash(doc.Content), Depth: task.Depth, FetchedAt: response.FetchedAt, Size: len(response.Body),
	}

	result.Status = StatusSuccess

	return result
}

func (w *Worker) Run(
	ctx context.Context,
	jobs <-chan frontier.CrawlTask,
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
	jobs    chan frontier.CrawlTask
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
		worker.inScope == nil || worker.processor == nil || worker.maxDocumentSize <= 0 {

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
		jobs:    make(chan frontier.CrawlTask, queueSize),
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

func (p *WorkerPool) Jobs() chan<- frontier.CrawlTask {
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
