package query

import (
	"reflect"
	"testing"
)

func TestExpansion(t *testing.T) {
	v := testVocabulary()

	tests := []struct {
		name     string
		input    []string
		groups   [][]string
		expanded bool
	}{
		{
			"Exact",
			[]string{"york"},
			[][]string{{"york"}},
			false,
		},
		{
			"Prefix",
			[]string{"yor"},
			[][]string{{"york", "yorker", "yorkshire"}},
			true,
		},
		{
			"MultipleGroups",
			[]string{"apple", "yor"},
			[][]string{
				{"apple"},
				{"york", "yorker", "yorkshire"},
			},
			true,
		},
		{
			"ShortPrefix",
			[]string{"yo"},
			[][]string{{"yo"}},
			false,
		},
		{
			"Unknown",
			[]string{"zzzz"},
			[][]string{{"zzzz"}},
			false,
		},
		{
			"Duplicate",
			[]string{"yor", "yor"},
			[][]string{{"york", "yorker", "yorkshire"}},
			true,
		},
		{
			"Empty",
			nil,
			[][]string{},
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := v.Expand(tt.input)

			if !reflect.DeepEqual(got.Groups, tt.groups) {
				t.Fatalf(
					"groups: got %v, want %v",
					got.Groups,
					tt.groups,
				)
			}

			if got.Expanded != tt.expanded {
				t.Fatalf(
					"expanded: got %v, want %v",
					got.Expanded,
					tt.expanded,
				)
			}
		})
	}
}

func TestExpansionLimit(t *testing.T) {
	v := benchmarkVocabulary(1000)

	result := v.Expand([]string{"term"})

	if len(result.Groups) != 1 {
		t.Fatal("expected one group")
	}

	if len(result.Groups[0]) != MaxExpansions {
		t.Fatalf(
			"expected %d expansions, got %d",
			MaxExpansions,
			len(result.Groups[0]),
		)
	}
}
