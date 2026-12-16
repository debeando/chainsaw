// Package chunker splits a run into chunks and executes them one by one. It
// knows nothing about MySQL: statements go through an Executor.
package chunker

import "iter"

// Plan holds the numbers that define the chunks of a run.
type Plan struct {
	Count  int64 // Max ID in the table, or number of IDs in the file.
	Size   int64 // IDs per chunk (--chunk).
	Delta  int64 // Extra IDs after Count, two chunks, for rows added meanwhile.
	Total  int64 // Count + Delta.
	Chunks int64 // Number of chunks to cover Total.
}

// NewPlan returns the plan for count IDs in chunks of size. size must be > 0.
func NewPlan(count, size int64) Plan {
	delta := size * 2
	total := count + delta

	return Plan{
		Count:  count,
		Size:   size,
		Delta:  delta,
		Total:  total,
		Chunks: (total + size - 1) / size,
	}
}

// Chunk is one statement to run: a range of IDs, or a batch of IDs from a file.
type Chunk struct {
	Position int64    // 1-based, counting skipped chunks too.
	Start    int64    // First ID of the range, or position in the file.
	End      int64    // Last ID of the range, or position in the file.
	IDs      []string // Batch of IDs, only in file mode.
}

// Ranges yields the ID ranges of the plan. start and end limit the IDs, both
// inclusive, and 0 means no limit. They are applied inside the first and last
// chunk too, so no ID outside them is touched.
func (p Plan) Ranges(start, end int64) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		for pos := int64(1); pos <= p.Chunks; pos++ {
			c := Chunk{Position: pos, Start: (pos-1)*p.Size + 1, End: pos * p.Size}
			if outside(c, start, end) {
				continue
			}
			if start > 0 {
				c.Start = max(c.Start, start)
			}
			if end > 0 {
				c.End = min(c.End, end)
			}
			if !yield(c, nil) {
				return
			}
		}
	}
}

// outside reports whether c is entirely before start or after end.
func outside(c Chunk, start, end int64) bool {
	return (start > 0 && c.End < start) || (end > 0 && c.Start > end)
}
