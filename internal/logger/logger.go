// Package logger prints the lines of a run: one per chunk, plus info, summary,
// debug and dry-run lines.
package logger

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const layout = "2006/01/02 15:04:05"

// indent aligns debug and dry-run lines under the text after "<timestamp> -- ".
var indent = strings.Repeat(" ", len(layout)+len(" -- "))

// Logger writes to Out. Debug lines are printed only when Verbose is set.
type Logger struct {
	Out     io.Writer
	Verbose bool
	Now     func() time.Time // Optional, for tests.
}

// Progress is the state of a chunk, printed on its log line.
type Progress struct {
	Position int64  // Chunk number.
	Chunks   int64  // Number of chunks.
	Total    int64  // Total IDs of the plan, sets the width of Start and End.
	ETA      int64  // Seconds left.
	Start    int64  // First ID or file position.
	End      int64  // Last ID or file position.
	Rows     string // Rows affected, or "-" with dry-run.
}

// Info prints "Chunk Info: <message>".
func (l *Logger) Info(message string) {
	l.line("Chunk Info: " + message)
}

// Summary prints "Chunk Summary: <message>".
func (l *Logger) Summary(message string) {
	l.line("Chunk Summary: " + message)
}

// Chunk prints the line of one chunk.
func (l *Logger) Chunk(p Progress) {
	percentage := fmt.Sprintf("%3.0f", 100*float64(p.Position)/float64(p.Chunks))
	cw, tw := digits(p.Chunks), digits(p.Total)

	l.line(fmt.Sprintf("Chunk: %*d/%d, %s%%, ETA: %02d:%02d:%02d (%*d, %*d), Rows affected: %s",
		cw, p.Position, p.Chunks, percentage,
		p.ETA/3600, p.ETA%3600/60, p.ETA%60,
		tw, p.Start, tw, p.End, p.Rows,
	))
}

// Debug prints message when Verbose is set.
func (l *Logger) Debug(message string) {
	if l.Verbose {
		fmt.Fprintf(l.Out, "%sDebug: %s\n", indent, message)
	}
}

// DryRun prints the SQL that would run.
func (l *Logger) DryRun(sql string) {
	fmt.Fprintf(l.Out, "%sDry-run: %s\n", indent, sql)
}

func (l *Logger) line(message string) {
	now := time.Now
	if l.Now != nil {
		now = l.Now
	}

	fmt.Fprintf(l.Out, "%s -- %s\n", now().Format(layout), message)
}

func digits(n int64) int {
	return len(strconv.FormatInt(n, 10))
}
