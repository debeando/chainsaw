package chunker

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

const idsFile = "1\n2\nfoo\n3\r\n\n+4\n-5\n6x\n+\n7\n"

func TestCountIDs(t *testing.T) {
	got, err := CountIDs(strings.NewReader(idsFile))
	if err != nil {
		t.Fatal(err)
	}
	if got != 6 {
		t.Errorf("CountIDs = %d, want 6", got)
	}
}

func TestBatches(t *testing.T) {
	tests := []struct {
		name       string
		start, end int64
		want       []string
	}{
		{"all, last batch smaller", 0, 0, []string{"1 1-2 [1 2]", "2 3-4 [3 +4]", "3 5-6 [-5 7]"}},
		{"start skips whole batches", 3, 0, []string{"2 3-4 [3 +4]", "3 5-6 [-5 7]"}},
		{"start inside a batch keeps it", 4, 0, []string{"2 3-4 [3 +4]", "3 5-6 [-5 7]"}},
		{"end skips whole batches", 0, 2, []string{"1 1-2 [1 2]"}},
		{"start and end", 2, 3, []string{"1 1-2 [1 2]", "2 3-4 [3 +4]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for c, err := range Batches(strings.NewReader(idsFile), 2, tt.start, tt.end) {
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, fmt.Sprintf("%d %d-%d %v", c.Position, c.Start, c.End, c.IDs))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBatchesReadError(t *testing.T) {
	boom := errors.New("boom")
	var got error
	for _, err := range Batches(iotest.ErrReader(boom), 2, 0, 0) {
		got = err
	}
	if !errors.Is(got, boom) {
		t.Errorf("got %v, want %v", got, boom)
	}
}

func TestIsID(t *testing.T) {
	for s, want := range map[string]bool{
		"1": true, "+12": true, "-3": true, "007": true,
		"": false, "+": false, "+-1": false, "1.5": false, " 1": false, "a1": false,
	} {
		if got := isID(s); got != want {
			t.Errorf("isID(%q) = %v, want %v", s, got, want)
		}
	}
}
