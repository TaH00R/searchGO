package crawler

import (
	"strings"
	"testing"
)

func TestTrapDetection(t *testing.T) {
	policy := DefaultTrapPolicy()

	tests := []struct {
		name string
		url  string
		want TrapReason
	}{
		{
			"ValidArticle",
			"https://example.com/article",
			TrapNone,
		},
		{
			"ValidPagination",
			"https://example.com/articles?page=5",
			TrapNone,
		},
		{
			"PaginationTrap",
			"https://example.com/articles?page=5000",
			TrapPagination,
		},
		{
			"RecursivePath",
			"https://example.com/a/a/a/a/",
			TrapRepeatedPath,
		},
		{
			"DeepPath",
			"https://example.com/" +
				strings.Repeat("a/b/c/d/e/f/g/", 3),
			TrapPathTooDeep,
		},
		{
			"LongURL",
			"https://example.com/" +
				strings.Repeat("x", 3000),
			TrapURLTooLong,
		},
		{
			"ExcessiveParameters",
			"https://example.com/?" +
				"a=1&b=2&c=3&d=4&e=5&f=6&g=7&h=8&i=9",
			TrapTooManyParameters,
		},
		{
			"RepeatedParameters",
			"https://example.com/?tag=" +
				strings.Repeat("a&tag=", 9) + "a",
			TrapTooManyParameters,
		},
		{
			"InvalidURL",
			"not-a-url",
			TrapInvalidURL,
		},
		{
			"UnsupportedScheme",
			"ftp://example.com/file",
			TrapInvalidURL,
		},
		{
			"ValidID",
			"https://example.com/article?id=999999",
			TrapNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := policy.Detect(tt.url)

			if got != tt.want {
				t.Errorf(
					"got %q, want %q",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestTrapDisabledLimits(t *testing.T) {
	policy := TrapPolicy{}

	target := "https://example.com/a/a/a/a/?page=999999"

	if got := policy.Detect(target); got != TrapNone {
		t.Fatalf(
			"disabled policy rejected URL: %s",
			got,
		)
	}
}

func TestTrapPolicyValidation(t *testing.T) {
	policy := DefaultTrapPolicy()

	if err := policy.Validate(); err != nil {
		t.Fatal(err)
	}

	policy.MaxURLLength = -1

	if policy.Validate() == nil {
		t.Fatal("negative limit accepted")
	}
}
