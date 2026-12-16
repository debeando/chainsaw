package logger

import (
	"strings"
	"testing"
	"time"
)

func newLogger(verbose bool) (*Logger, *strings.Builder) {
	var out strings.Builder
	now := func() time.Time { return time.Date(2026, 12, 16, 9, 5, 7, 0, time.Local) }
	return &Logger{Out: &out, Verbose: verbose, Now: now}, &out
}

func TestLines(t *testing.T) {
	l, out := newLogger(false)

	l.Info("hello")
	l.Summary("Total rows affected: 7")
	l.DryRun("SELECT 1")
	l.Debug("hidden")

	want := "2026/12/16 09:05:07 -- Chunk Info: hello\n" +
		"2026/12/16 09:05:07 -- Chunk Summary: Total rows affected: 7\n" +
		"                       Dry-run: SELECT 1\n"
	if got := out.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDebug(t *testing.T) {
	l, out := newLogger(true)
	l.Debug("SELECT 1")

	if got, want := out.String(), "                       Debug: SELECT 1\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestChunk(t *testing.T) {
	tests := []struct {
		p    Progress
		want string
	}{
		{
			Progress{Position: 3, Chunks: 15, Total: 1434, ETA: 0, Start: 201, End: 300, Rows: "67"},
			"2026/12/16 09:05:07 -- Chunk:  3/15,  20%, ETA: 00:00:00 ( 201,  300), Rows affected: 67\n",
		},
		{
			Progress{Position: 1, Chunks: 3, Total: 30, ETA: 3*3600 + 25*60 + 9, Start: 1, End: 10, Rows: "-"},
			"2026/12/16 09:05:07 -- Chunk: 1/3,  33%, ETA: 03:25:09 ( 1, 10), Rows affected: -\n",
		},
		{
			// 2/3 = 66.67% rounds to 67; 1/8 = 12.5% rounds half to even, as in Perl.
			Progress{Position: 2, Chunks: 3, Total: 9, Start: 4, End: 6, Rows: "0"},
			"2026/12/16 09:05:07 -- Chunk: 2/3,  67%, ETA: 00:00:00 (4, 6), Rows affected: 0\n",
		},
		{
			Progress{Position: 1, Chunks: 8, Total: 8, Start: 1, End: 1, Rows: "1"},
			"2026/12/16 09:05:07 -- Chunk: 1/8,  12%, ETA: 00:00:00 (1, 1), Rows affected: 1\n",
		},
	}
	for _, tt := range tests {
		l, out := newLogger(false)
		l.Chunk(tt.p)
		if got := out.String(); got != tt.want {
			t.Errorf("got  %q\nwant %q", got, tt.want)
		}
	}
}
