package sgidx

import (
	"errors"
	"fmt"
)

var errBinaryResourceLimit = errors.New(
	"SGIDX resource limit exceeded",
)

type BinaryLoadLimits struct {
	MaxFileSize   uint64
	MaxDocuments  uint64
	MaxTerms      uint64
	MaxPostings   uint64
	MaxTermLength uint64
	MaxTermBytes  uint64
}

func DefaultBinaryLoadLimits() BinaryLoadLimits {
	return BinaryLoadLimits{
		MaxFileSize:   1 << 30,
		MaxDocuments:  2_000_000,
		MaxTerms:      5_000_000,
		MaxPostings:   250_000_000,
		MaxTermLength: 64 << 10,
		MaxTermBytes:  128 << 20,
	}
}

func (limits BinaryLoadLimits) validate(
	h binaryHeader,
) error {
	switch {
	case h.FileSize > limits.MaxFileSize:
		return fmt.Errorf(
			"%w: file size",
			errBinaryResourceLimit,
		)

	case h.DocumentCount > limits.MaxDocuments:
		return fmt.Errorf(
			"%w: document count",
			errBinaryResourceLimit,
		)

	case h.TermCount > limits.MaxTerms:
		return fmt.Errorf(
			"%w: term count",
			errBinaryResourceLimit,
		)

	case h.PostingCount > limits.MaxPostings:
		return fmt.Errorf(
			"%w: posting count",
			errBinaryResourceLimit,
		)
	}

	return nil
}
