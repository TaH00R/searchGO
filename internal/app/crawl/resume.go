package crawl

import (
	"context"
	"errors"
	"fmt"
	"os"

	corpus "search-engine/internal/corpus"
	frontierdb "search-engine/internal/crawl/frontier"
)

func openResumeFrontier(
	ctx context.Context,
	path string,
	capacity int,
) (*frontierdb.SQLiteFrontier, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf(
			"frontier is not a regular file",
		)
	}

	return frontierdb.NewSQLiteFrontier(
		ctx,
		path,
		capacity,
	)
}

func recoverCorpus(
	ctx context.Context,
	frontier *frontierdb.SQLiteFrontier,
	output string,
	fingerprint string,
) (*corpus.Storage, error) {
	if err := frontier.ValidateCorpus(
		ctx,
		output,
		fingerprint,
	); err != nil {
		return nil, err
	}

	recovery, err := corpus.InspectDocumentStorage(
		output,
	)

	if err != nil {
		return nil, err
	}

	storage, err := corpus.OpenRecoveredStorage(
		output,
	)

	if err != nil {
		return nil, err
	}

	reconciled, err := frontier.ReconcileDocuments(
		ctx,
		recovery,
	)

	if err != nil {
		return nil, errors.Join(
			err,
			storage.Close(),
		)
	}

	released, err := frontier.Recover(ctx)

	if err != nil {
		return nil, errors.Join(
			err,
			storage.Close(),
		)
	}

	fmt.Printf(
		"Recovered documents: %d\n",
		storage.Count(),
	)

	fmt.Printf(
		"Reconciled documents: %d\n",
		reconciled,
	)

	fmt.Printf(
		"Recovered interrupted tasks: %d\n",
		released,
	)

	return storage, nil
}
