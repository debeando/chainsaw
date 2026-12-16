package chunker

import (
	"slices"
	"testing"
)

func TestNewPlan(t *testing.T) {
	got := NewPlan(1234, 100)
	want := Plan{Count: 1234, Size: 100, Delta: 200, Total: 1434, Chunks: 15}
	if got != want {
		t.Errorf("NewPlan(1234, 100) = %+v, want %+v", got, want)
	}

	if got := NewPlan(800, 100).Chunks; got != 10 {
		t.Errorf("exact division: Chunks = %d, want 10", got)
	}
}

func TestRanges(t *testing.T) {
	type r struct{ pos, start, end int64 }

	tests := []struct {
		name       string
		start, end int64
		want       []r
	}{
		{"all", 0, 0, []r{{1, 1, 10}, {2, 11, 20}, {3, 21, 30}, {4, 31, 40}, {5, 41, 50}}},
		{"start inside a chunk", 25, 0, []r{{3, 25, 30}, {4, 31, 40}, {5, 41, 50}}},
		{"end inside a chunk", 0, 15, []r{{1, 1, 10}, {2, 11, 15}}},
		{"start and end in one chunk", 12, 18, []r{{2, 12, 18}}},
		{"start on a boundary", 21, 30, []r{{3, 21, 30}}},
		{"beyond the plan", 100, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []r
			for c, err := range NewPlan(30, 10).Ranges(tt.start, tt.end) {
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, r{c.Position, c.Start, c.End})
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRangesStopsWhenAsked(t *testing.T) {
	n := 0
	for range NewPlan(100, 10).Ranges(0, 0) {
		n++
		if n == 2 {
			break
		}
	}
	if n != 2 {
		t.Errorf("got %d chunks, want 2", n)
	}
}
