package sgidx

import "runtime"

const (
	binaryMaxAutoWorkers    = 8
	binaryPostingsPerWorker = 200_000
)

func selectBinaryWorkers(
	postingCount uint64,
	termCount int,
	processors int,
) int {
	if termCount <= 1 || processors <= 1 {
		return 1
	}

	workers := min(
		binaryMaxAutoWorkers,
		processors,
		termCount,
	)

	workloadWorkers := postingCount / binaryPostingsPerWorker

	if workloadWorkers < uint64(workers) {
		workers = int(workloadWorkers)
	}

	return max(workers, 1)
}

func automaticBinaryWorkers(
	postingCount uint64,
	termCount int,
) int {
	return selectBinaryWorkers(
		postingCount,
		termCount,
		runtime.GOMAXPROCS(0),
	)
}
