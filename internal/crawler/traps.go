package crawler

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type TrapPolicy struct {
	MaxURLLength        int
	MaxPathSegments     int
	MaxQueryParameters  int
	MaxRepeatedSegments int
	MaxPageNumber       int
}

func DefaultTrapPolicy() TrapPolicy {
	return TrapPolicy{
		MaxURLLength:        2048,
		MaxPathSegments:     20,
		MaxQueryParameters:  8,
		MaxRepeatedSegments: 3,
		MaxPageNumber:       1000,
	}
}

type TrapReason string

const (
	TrapNone TrapReason = ""

	TrapInvalidURL TrapReason = "invalid_url"

	TrapURLTooLong TrapReason = "url_too_long"

	TrapPathTooDeep TrapReason = "path_too_deep"

	TrapTooManyParameters TrapReason = "too_many_parameters"

	TrapRepeatedPath TrapReason = "repeated_path"

	TrapPagination TrapReason = "pagination_limit"
)

func (p TrapPolicy) Detect(rawURL string) TrapReason {
	if p.MaxURLLength > 0 &&
		len(rawURL) > p.MaxURLLength {

		return TrapURLTooLong
	}

	u, err := url.Parse(rawURL)

	if err != nil ||
		u.Hostname() == "" ||
		(u.Scheme != "http" && u.Scheme != "https") {

		return TrapInvalidURL
	}

	segments := strings.Split(
		strings.Trim(u.Path, "/"),
		"/",
	)

	counts := make(map[string]int)

	depth := 0

	for _, segment := range segments {
		if segment == "" {
			continue
		}

		depth++

		if p.MaxPathSegments > 0 &&
			depth > p.MaxPathSegments {

			return TrapPathTooDeep
		}

		counts[segment]++

		if p.MaxRepeatedSegments > 0 &&
			counts[segment] > p.MaxRepeatedSegments {

			return TrapRepeatedPath
		}
	}

	query, err := url.ParseQuery(u.RawQuery)

	if err != nil {
		return TrapInvalidURL
	}

	parameterCount := 0

	for _, values := range query {
		parameterCount += len(values)
	}

	if p.MaxQueryParameters > 0 &&
		parameterCount > p.MaxQueryParameters {

		return TrapTooManyParameters
	}

	for key, values := range query {
		switch strings.ToLower(key) {
		case "page", "pageno", "page_number", "pagenumber":

			for _, value := range values {
				page, err := strconv.ParseUint(
					value,
					10,
					64,
				)

				if p.MaxPageNumber > 0 &&
					err == nil &&
					page > uint64(p.MaxPageNumber) {

					return TrapPagination
				}
			}
		}
	}

	return TrapNone
}

func (p TrapPolicy) Validate() error {
	if p.MaxURLLength < 0 ||
		p.MaxPathSegments < 0 ||
		p.MaxQueryParameters < 0 ||
		p.MaxRepeatedSegments < 0 ||
		p.MaxPageNumber < 0 {

		return fmt.Errorf(
			"trap policy limits cannot be negative",
		)
	}

	return nil
}
