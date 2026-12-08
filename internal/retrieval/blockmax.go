package retrieval

import (
	"context"
	"fmt"
	"math"
)

const DefaultBlockSize = 128

type scoreBlock struct {
	lastDoc uint32
	upper   float64
}

type BlockMaxRanker struct {
	ranker     *BM25Ranker
	blockSize  int
	blocks     map[string][]scoreBlock
	blockCount int
	safe       bool
}

type BlockMaxStats struct {
	DocumentsScored  int
	PivotSelections  int
	IteratorAdvances int
	PostingsSkipped  int
	BlocksSkipped    int
	RangesSkipped    int
}

type BlockMaxResponse struct {
	Results []SearchResult
	Stats   BlockMaxStats
}

func NewBlockMaxRanker(
	ranker *BM25Ranker,
	blockSize int,
) (*BlockMaxRanker, error) {
	if ranker == nil {
		return nil, fmt.Errorf("nil BM25 ranker")
	}

	if blockSize <= 0 {
		return nil, fmt.Errorf("invalid block size: %d", blockSize)
	}

	r := &BlockMaxRanker{
		ranker:    ranker,
		blockSize: blockSize,
		blocks:    make(map[string][]scoreBlock, ranker.index.VocabularySize()),
		safe:      true,
	}

	if ranker.averageLength == 0 {
		r.safe = false
		return r, nil
	}

	totalBlocks := 0
	for _, postings := range ranker.index.Terms() {
		if postings.Len() != 0 {
			totalBlocks += 1 + (postings.Len()-1)/blockSize
		}
	}
	arena := make([]scoreBlock, totalBlocks)
	offset := 0
	for term, postings := range ranker.index.Terms() {
		if postings.Len() == 0 {
			continue
		}

		weight := BM25IDF(
			ranker.documentCount,
			postings.Len(),
		) * (ranker.config.K1 + 1)

		if !(weight >= 0 && weight <= math.MaxFloat64) {
			r.safe = false
			continue
		}

		count := 1 + (postings.Len()-1)/blockSize
		blocks := arena[offset : offset : offset+count]
		offset += count

		for start := 0; start < postings.Len(); {
			end := start + min(blockSize, postings.Len()-start)
			upper := 0.0

			for i := start; i < end; i++ {
				posting := postings.At(i)
				score := ranker.scorePosting(
					posting,
					weight,
				)

				if !(score >= 0 && score <= math.MaxFloat64) {
					r.safe = false
					continue
				}

				if score > upper {
					upper = score
				}
			}

			blocks = append(blocks, scoreBlock{
				lastDoc: postings.At(end - 1).DocID,
				upper:   upper,
			})

			start = end
		}

		r.blocks[term] = blocks
		r.blockCount += len(blocks)
	}

	return r, nil
}

func (r *BlockMaxRanker) BlockCount() int {
	return r.blockCount
}

func (r *BlockMaxRanker) BlockSize() int {
	return r.blockSize
}

func (r *BlockMaxRanker) prepare(
	terms []string,
) ([]weightedIterator, [][]scoreBlock) {
	iterators := make(
		[]weightedIterator,
		0,
		len(terms),
	)

	blocks := make(
		[][]scoreBlock,
		0,
		len(terms),
	)

	for _, term := range terms {
		postings := r.ranker.index.Postings(term)

		if postings.Len() == 0 {
			continue
		}

		weight := BM25IDF(
			r.ranker.documentCount,
			postings.Len(),
		) * (r.ranker.config.K1 + 1)

		iterators = append(
			iterators,
			weightedIterator{
				iterator: NewPostingIterator(postings),
				weight:   weight,
			},
		)

		blocks = append(
			blocks,
			r.blocks[term],
		)
	}

	return iterators, blocks
}

func (r *BlockMaxRanker) blockRange(
	iterators []weightedIterator,
	blocks [][]scoreBlock,
) (uint32, float64, bool) {
	var end uint32
	found := false

	for i := range iterators {
		it := &iterators[i].iterator

		if !it.Valid() {
			continue
		}

		blockIndex := it.position / r.blockSize
		block := blocks[i][blockIndex]

		if !found || block.lastDoc < end {
			end = block.lastDoc
			found = true
		}
	}

	if !found {
		return 0, 0, false
	}

	upper := 0.0

	for i := range iterators {
		it := &iterators[i].iterator

		if !it.Valid() || it.DocID() > end {
			continue
		}

		blockIndex := it.position / r.blockSize
		upper += blocks[i][blockIndex].upper
	}

	return end, upper, true
}

func (r *BlockMaxRanker) advance(
	iterators []weightedIterator,
	target uint32,
	inclusive bool,
	stats *BlockMaxStats,
) {
	for i := range iterators {
		it := &iterators[i].iterator

		if !it.Valid() {
			continue
		}

		if inclusive {
			if it.DocID() > target {
				continue
			}
		} else if it.DocID() >= target {
			continue
		}

		before := it.position

		if inclusive {
			if target == ^uint32(0) {
				it.position = it.postings.Len()
			} else {
				it.Advance(target + 1)
			}
		} else {
			it.Advance(target)
		}

		after := it.position

		stats.IteratorAdvances++
		stats.PostingsSkipped += after - before

		beforeBlock := before / r.blockSize
		afterBlock := after / r.blockSize

		if after == it.postings.Len() &&
			after%r.blockSize != 0 {
			afterBlock++
		}

		stats.BlocksSkipped += afterBlock - beforeBlock
	}
}

func (r *BlockMaxRanker) fallback(terms []string, limit int) BlockMaxResponse {
	response, _ := r.fallbackContext(context.Background(), terms, limit)
	return response
}
func (r *BlockMaxRanker) fallbackContext(ctx context.Context, terms []string, limit int) (BlockMaxResponse, error) {
	response, err := r.ranker.ExecuteReferenceContext(ctx, terms, SearchOptions{Mode: "or", Rank: "bm25", Limit: limit})
	if err != nil {
		return BlockMaxResponse{}, err
	}
	return BlockMaxResponse{Results: response.Results, Stats: BlockMaxStats{DocumentsScored: response.TotalMatches}}, nil
}
func (r *BlockMaxRanker) SearchTopK(terms []string, limit int) BlockMaxResponse {
	response, _ := r.SearchTopKContext(context.Background(), terms, limit)
	return response
}
func (r *BlockMaxRanker) SearchTopKContext(
	ctx context.Context,
	terms []string,
	limit int,
) (BlockMaxResponse, error) {
	if err := ctx.Err(); err != nil {
		return BlockMaxResponse{}, err
	}
	if limit <= 0 ||
		r.ranker.documentCount == 0 {
		return BlockMaxResponse{}, nil
	}

	if !r.safe {
		return r.fallbackContext(ctx, terms, limit)
	}

	terms = uniqueQueryTerms(terms)

	iterators, blocks := r.prepare(terms)

	if len(iterators) == 0 {
		return BlockMaxResponse{}, nil
	}

	h := newResultHeap(
		min(limit, r.ranker.documentCount),
	)

	cursors := make(
		[]wandCursor,
		0,
		len(iterators),
	)

	stats := BlockMaxStats{}

	checkpoint := newCancellationCheckpoint(ctx)
	for {
		if err := checkpoint.Check(); err != nil {
			return BlockMaxResponse{}, err
		}
		threshold, full := h.Threshold()

		if full {
			end, upper, found := r.blockRange(
				iterators,
				blocks,
			)

			if !found {
				break
			}

			if upper < threshold {
				r.advance(
					iterators,
					end,
					true,
					&stats,
				)

				stats.RangesSkipped++
				continue
			}
		}

		cursors = collectWANDCursors(
			iterators,
			cursors,
		)

		if len(cursors) == 0 {
			break
		}

		pivot, found := selectWANDPivot(
			iterators,
			cursors,
			threshold,
			full,
		)

		if !found {
			break
		}

		stats.PivotSelections++

		if cursors[0].docID != pivot {
			r.advance(
				iterators,
				pivot,
				false,
				&stats,
			)

			continue
		}

		score := r.ranker.scoreWANDCandidate(
			iterators,
			pivot,
		)

		stats.DocumentsScored++

		h.Offer(SearchResult{
			DocID: pivot,
			Score: score,
		})
	}

	if err := ctx.Err(); err != nil {
		return BlockMaxResponse{}, err
	}
	return BlockMaxResponse{
		Results: h.Results(),
		Stats:   stats,
	}, nil
}
