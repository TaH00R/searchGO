package sgidx

import (
	"math"
	"sync"

	"search-engine/internal/index"
	postingscodec "search-engine/internal/index/postings"
)

type binaryCompactRange struct {
	termStart  int
	termEnd    int
	arenaStart int
	arenaEnd   int
}

func planBinaryCompactRanges(
	src []byte,
	entries []binaryTermEntry,
	postingCount uint64,
	documentCount uint64,
	workers int,
) ([]binaryCompactRange, error) {
	if postingCount > uint64(math.MaxInt)/8 ||
		postingCount > uint64(len(src))/2 {
		return nil, errBinaryTermCount
	}

	if len(entries) == 0 {
		if postingCount != 0 || len(src) != 0 {
			return nil, errBinaryPostingRef
		}

		return nil, nil
	}

	workers = min(max(workers, 1), len(entries))

	ranges := make([]binaryCompactRange, 0, workers)

	var position uint64
	var offset uint64
	var previous string

	startTerm := 0
	startArena := uint64(0)

	remainingWorkers := workers

	target := postingCount / uint64(remainingWorkers)

	if postingCount%uint64(remainingWorkers) != 0 {
		target++
	}

	for i, entry := range entries {
		if entry.Term == "" ||
			(i > 0 && entry.Term <= previous) {
			return nil, errBinaryTermOrder
		}

		count := uint64(entry.Count)

		if count == 0 ||
			count > documentCount ||
			entry.Offset != offset ||
			entry.Offset > uint64(len(src)) ||
			entry.Length > uint64(len(src))-entry.Offset ||
			count > postingCount-position ||
			entry.Length < count*2 ||
			entry.Length > count*10 {
			return nil, errBinaryPostingRef
		}

		position += count
		offset += entry.Length
		previous = entry.Term

		if remainingWorkers <= 1 {
			continue
		}

		remainingTerms := len(entries) - i - 1

		if position-startArena >= target ||
			remainingTerms == remainingWorkers-1 {

			ranges = append(ranges, binaryCompactRange{
				termStart:  startTerm,
				termEnd:    i + 1,
				arenaStart: int(startArena),
				arenaEnd:   int(position),
			})

			startTerm = i + 1
			startArena = position

			remainingWorkers--

			remainingPostings := postingCount - position

			target = remainingPostings /
				uint64(remainingWorkers)

			if remainingPostings%uint64(remainingWorkers) != 0 {
				target++
			}
		}
	}

	if position != postingCount ||
		offset != uint64(len(src)) {
		return nil, errBinaryPostingRef
	}

	if startTerm < len(entries) {
		ranges = append(ranges, binaryCompactRange{
			termStart:  startTerm,
			termEnd:    len(entries),
			arenaStart: int(startArena),
			arenaEnd:   int(position),
		})
	}

	return ranges, nil
}

func decodeBinaryCompactRange(
	src []byte,
	entries []binaryTermEntry,
	arena []index.Posting,
	work binaryCompactRange,
	documentCount uint64,
) error {
	position := work.arenaStart

	for _, entry := range entries[work.termStart:work.termEnd] {
		count := int(entry.Count)
		next := position + count

		start := int(entry.Offset)
		end := int(entry.Offset + entry.Length)

		buffer := arena[position:position:next]

		decoded, err := postingscodec.DecodeInto(
			buffer,
			src[start:end],
			count,
		)

		if err != nil {
			return err
		}

		if uint64(decoded[count-1].DocID) >= documentCount {
			return ErrDocumentID
		}

		position = next
	}

	if position != work.arenaEnd {
		return errBinaryPostingRef
	}

	return nil
}

func decodeBinaryPostingsCompact(
	src []byte,
	entries []binaryTermEntry,
	postingCount uint64,
	documentCount uint64,
	workers int,
) (map[string][]index.Posting, error) {
	if workers <= 1 {
		return decodeBinaryPostings(
			src,
			entries,
			postingCount,
			documentCount,
		)
	}

	ranges, err := planBinaryCompactRanges(
		src,
		entries,
		postingCount,
		documentCount,
		workers,
	)

	if err != nil {
		return nil, err
	}

	if len(ranges) == 0 {
		return make(map[string][]index.Posting), nil
	}

	arena := make([]index.Posting, int(postingCount))
	workerErrors := make([]error, len(ranges))

	var wg sync.WaitGroup

	for i, work := range ranges {
		wg.Add(1)

		go func(i int, work binaryCompactRange) {
			defer wg.Done()

			workerErrors[i] = decodeBinaryCompactRange(
				src,
				entries,
				arena,
				work,
				documentCount,
			)
		}(i, work)
	}

	wg.Wait()

	for _, err := range workerErrors {
		if err != nil {
			return nil, err
		}
	}

	terms := make(map[string][]index.Posting, len(entries))

	position := 0

	for _, entry := range entries {
		next := position + int(entry.Count)

		terms[entry.Term] = arena[position:next:next]

		position = next
	}

	return terms, nil
}
