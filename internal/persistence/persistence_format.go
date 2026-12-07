package persistence

import (
	"fmt"
	"path/filepath"
	"strings"
)

func ResolveIndexFormat(
	path string,
	requested string,
) (IndexFormat, error) {
	extension := strings.ToLower(filepath.Ext(path))
	requested = strings.ToLower(strings.TrimSpace(requested))

	var inferred IndexFormat

	switch extension {
	case ".gob":
		inferred = FormatGOB

	case ".sgidx":
		inferred = FormatSGIDX
	}

	switch requested {
	case "", "auto":
		if inferred != "" {
			return inferred, nil
		}

		return FormatSGIDX, nil

	case string(FormatGOB), string(FormatSGIDX):
		format := IndexFormat(requested)

		if inferred != "" && inferred != format {
			return "", fmt.Errorf(
				"index extension %q conflicts with format %q",
				extension,
				format,
			)
		}

		return format, nil

	default:
		return "", fmt.Errorf(
			"%w: %q",
			errUnsupportedIndexFormat,
			requested,
		)
	}
}
