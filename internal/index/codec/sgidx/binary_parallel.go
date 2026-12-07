package sgidx

import (
	"math"
	"sync"

	"search-engine/internal/index"
	postingscodec "search-engine/internal/index/postings"
)

type binaryPostingTask struct {
	inputStart int
	inputEnd   int
	arenaStart int
	arenaEnd   int
}

type binaryPostingRange struct {
	start int
	end   int
}

func planBinaryPostingTasks(
	src []byte,
	entries []binaryTermEntry,
	postingCount uint64,
	documentCount uint64,
) ([]binaryPostingTask, error) {
	if postingCount > uint64(math.MaxInt)/8 ||
		postingCount > uint64(len(src))/2 {
		return nil, errBinaryTermCount
	}

	tasks := make([]binaryPostingTask, len(entries))

	var offset uint64
	var position uint64
	var previous string

	for i, entry := range entries {
		if entry.Term == "" ||
			(i > 0 && entry.Term <= previous) {
			return nil, errBinaryTermOrder
		}

		if entry.Count == 0 ||
			uint64(entry.Count) > documentCount ||
			entry.Offset != offset ||
			entry.Offset > uint64(len(src)) ||
			entry.Length > uint64(len(src))-entry.Offset ||
			uint64(entry.Count) > postingCount-position ||
			entry.Length < uint64(entry.Count)*2 ||
			entry.Length > uint64(entry.Count)*10 {
			return nil, errBinaryPostingRef
		}

		next := position + uint64(entry.Count)
		end := offset + entry.Length

		tasks[i] = binaryPostingTask{
			inputStart: int(offset),
			inputEnd:   int(end),
			arenaStart: int(position),
			arenaEnd:   int(next),
		}

		offset = end
		position = next
		previous = entry.Term
	}

	if position != postingCount ||
		offset != uint64(len(src)) {
		return nil, errBinaryPostingRef
	}

	return tasks, nil
}

func partitionBinaryPostingTasks(
	tasks []binaryPostingTask,
	workers int,
) []binaryPostingRange {
	if len(tasks) == 0 {
		return nil
	}

	workers = min(max(workers, 1), len(tasks))

	ranges := make([]binaryPostingRange, 0, workers)

	start := 0
	remaining := tasks[len(tasks)-1].arenaEnd

	for worker := 0; worker < workers; worker++ {
		workersLeft := workers - worker

		if workersLeft == 1 {
			ranges = append(ranges, binaryPostingRange{
				start: start,
				end:   len(tasks),
			})

			break
		}

		target := remaining / workersLeft

		if remaining%workersLeft != 0 {
			target++
		}

		maxEnd := len(tasks) - (workersLeft - 1)

		end := start
		count := 0

		for end < maxEnd {
			task := tasks[end]
			count += task.arenaEnd - task.arenaStart
			end++

			if count >= target {
				break
			}
		}

		ranges = append(ranges, binaryPostingRange{
			start: start,
			end:   end,
		})

		remaining -= count
		start = end
	}

	return ranges
}

func decodeBinaryPostingRange(
	src []byte,
	arena []index.Posting,
	tasks []binaryPostingTask,
	documentCount uint64,
) error {
	for _, task := range tasks {
		count := task.arenaEnd - task.arenaStart

		buffer := arena[task.arenaStart:task.arenaStart:task.arenaEnd]

		decoded, err := postingscodec.DecodeInto(
			buffer,
			src[task.inputStart:task.inputEnd],
			count,
		)

		if err != nil {
			return err
		}

		if uint64(decoded[count-1].DocID) >= documentCount {
			return ErrDocumentID
		}
	}

	return nil
}

func decodeBinaryPostingsParallel(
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

	tasks, err := planBinaryPostingTasks(
		src,
		entries,
		postingCount,
		documentCount,
	)

	if err != nil {
		return nil, err
	}

	if len(tasks) == 0 {
		return make(map[string][]index.Posting), nil
	}

	ranges := partitionBinaryPostingTasks(tasks, workers)
	arena := make([]index.Posting, int(postingCount))

	workerErrors := make([]error, len(ranges))

	var wg sync.WaitGroup

	for i, work := range ranges {
		wg.Add(1)

		go func(i int, work binaryPostingRange) {
			defer wg.Done()

			workerErrors[i] = decodeBinaryPostingRange(
				src,
				arena,
				tasks[work.start:work.end],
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

	for i, entry := range entries {
		task := tasks[i]

		terms[entry.Term] = arena[task.arenaStart:task.arenaEnd:task.arenaEnd]
	}

	return terms, nil
}
