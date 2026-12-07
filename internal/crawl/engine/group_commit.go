package engine

import (
	"context"
	"fmt"
	"log"
	"time"

	storage "search-engine/internal/corpus"
	frontierdb "search-engine/internal/crawl/frontier"
)

const (
	groupCommitSize  = 16
	groupCommitDelay = 10 * time.Millisecond
)

type groupCommitBuffer struct {
	results  []CrawlResult
	deadline time.Time
}

func (g *groupCommitBuffer) Add(result CrawlResult) {
	if len(g.results) == 0 {
		g.deadline = time.Now().Add(groupCommitDelay)
	}

	g.results = append(g.results, result)
}

func (g *groupCommitBuffer) Len() int {
	return len(g.results)
}

func (g *groupCommitBuffer) Reset() {
	clear(g.results)
	g.results = g.results[:0]
	g.deadline = time.Time{}
}

func (g *groupCommitBuffer) Ready(
	now time.Time,
) bool {
	return g.Len() >= groupCommitSize ||
		(g.Len() > 0 && !now.Before(g.deadline))
}

func (c *Crawler) commitResultGroup(
	ctx context.Context,
	results []CrawlResult,
	stats *AtomicCrawlStats,
) error {
	if len(results) == 0 {
		return nil
	}

	frontier, ok := c.frontier.(*frontierdb.SQLiteFrontier)
	if !ok {
		return fmt.Errorf(
			"group commit requires SQLite frontier",
		)
	}

	for _, result := range results {
		switch result.Status {
		case StatusSuccess:
			if result.Document == nil {
				return fmt.Errorf(
					"successful result missing document",
				)
			}

		case StatusEmpty:

		default:
			return fmt.Errorf(
				"unsupported group result status: %d",
				result.Status,
			)
		}
	}

	acks := make(
		[]frontierdb.TaskAcknowledgement,
		0,
		len(results),
	)

	stored := 0
	duplicates := 0
	emptyPages := 0

	for _, result := range results {
		if err := c.discoverLinks(
			ctx,
			result.Links,
			result.Task.Depth+1,
			stats,
		); err != nil {
			return err
		}

		ack := frontierdb.TaskAcknowledgement{
			URL: result.Task.URL,
		}

		if result.Status == StatusEmpty {
			emptyPages++
			acks = append(acks, ack)
			continue
		}

		if c.storage.Count() >= uint64(c.config.MaxPages) {
			return fmt.Errorf(
				"group commit document limit exceeded",
			)
		}

		doc := *result.Document

		if c.config.ManagedCorpus {
			if err := validatePersistentDocument(
				doc,
				result.Task.URL,
				c.storage.Count()+1,
			); err != nil {
				return err
			}
		}

		saved, err := c.storage.Save(doc)

		if err != nil {
			return fmt.Errorf(
				"saving grouped document: %w",
				err,
			)
		}

		if saved {
			stored++

			if c.config.ManagedCorpus {
				ack.DocumentID = c.storage.Count()
				ack.ContentHash = storage.ContentHash(doc.Text)
			}
		} else {
			duplicates++
		}

		acks = append(acks, ack)
	}

	if stored > 0 {
		if err := c.storage.Sync(); err != nil {
			return fmt.Errorf(
				"synchronizing document group: %w",
				err,
			)
		}
	}

	if err := frontier.CompleteBatch(
		ctx,
		acks,
	); err != nil {
		return fmt.Errorf(
			"acknowledging document group: %w",
			err,
		)
	}

	for _, result := range results {
		if result.Downloaded {
			stats.RecordDownload(result.Bytes)
		}
	}

	for i := 0; i < stored; i++ {
		stats.IncStored()
	}

	for i := 0; i < duplicates; i++ {
		stats.IncDuplicates()
	}

	for i := 0; i < emptyPages; i++ {
		stats.IncEmptyPages()
	}

	log.Printf(
		"[COMMIT] tasks=%d stored=%d duplicates=%d empty=%d total=%d/%d",
		len(results),
		stored,
		duplicates,
		emptyPages,
		c.totalStored(stats),
		c.config.MaxPages,
	)

	return nil
}
