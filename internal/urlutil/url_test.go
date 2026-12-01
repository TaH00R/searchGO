package urlutil

import "testing"

func TestNormalizeTrackingParameters(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			"UTM",
			"https://example.com/a?utm_source=google",
			"https://example.com/a",
		},
		{
			"Facebook",
			"https://example.com/a?fbclid=123",
			"https://example.com/a",
		},
		{
			"PreserveID",
			"https://example.com/a?id=42&utm_medium=email",
			"https://example.com/a?id=42",
		},
		{
			"MultipleTrackingParameters",
			"https://example.com/a?gclid=1&fbclid=2&page=3",
			"https://example.com/a?page=3",
		},
		{
			"Uppercase",
			"https://example.com/a?UTM_SOURCE=test",
			"https://example.com/a",
		},
		{
			"PreserveOrder",
			"https://example.com/a?z=1&utm_source=x&a=2",
			"https://example.com/a?z=1&a=2",
		},
		{
			"RepeatedParameters",
			"https://example.com/a?tag=a&tag=b&utm_source=x",
			"https://example.com/a?tag=a&tag=b",
		},
		{
			"PreserveEncoding",
			"https://example.com/a?q=hello%20world&utm_source=x",
			"https://example.com/a?q=hello%20world",
		},
		{
			"PreserveMeaningfulParameters",
			"https://example.com/a?lang=en&page=2&ref=home",
			"https://example.com/a?lang=en&page=2&ref=home",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeURL(tc.input)

			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Errorf(
					"got %q, want %q",
					got,
					tc.want,
				)
			}
		})
	}
}

func TestProcessLinksTrackingDeduplication(t *testing.T) {
	base := "https://example.com/"

	links := []string{
		"/article",
		"/article?utm_source=google",
		"/article?fbclid=123",
		"/article?gclid=456",
		"/article?id=2",
	}

	got := ProcessLinks(base, links)

	if len(got) != 2 {
		t.Fatalf(
			"expected 2 unique links, got %d: %v",
			len(got),
			got,
		)
	}

	if got[0] != base+"article" ||
		got[1] != base+"article?id=2" {

		t.Fatalf("incorrect normalized links: %v", got)
	}
}
