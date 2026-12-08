package retrieval

import (
	"reflect"
	"testing"
)

func TestGroupedIntersection(t *testing.T) {
	tests := []struct {
		name  string
		left  []uint32
		right []uint32
		want  []uint32
	}{
		{
			"Overlap",
			[]uint32{1, 2, 3, 7},
			[]uint32{2, 3, 5, 7, 9},
			[]uint32{2, 3, 7},
		},
		{
			"Disjoint",
			[]uint32{1, 3, 5},
			[]uint32{2, 4, 6},
			nil,
		},
		{
			"Identical",
			[]uint32{1, 2, 3},
			[]uint32{1, 2, 3},
			[]uint32{1, 2, 3},
		},
		{
			"EmptyLeft",
			nil,
			[]uint32{1, 2},
			nil,
		},
		{
			"EmptyRight",
			[]uint32{1, 2},
			nil,
			nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			left := append([]uint32(nil), tt.left...)

			got, err := intersectGroups(
				t.Context(),
				left,
				tt.right,
			)

			if err != nil {
				t.Fatal(err)
			}

			if len(got) == 0 && len(tt.want) == 0 {
				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
