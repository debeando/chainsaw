package chunker

import (
	"bufio"
	"io"
	"iter"
	"strings"
)

// CountIDs returns how many lines of r are IDs. Other lines are ignored.
func CountIDs(r io.Reader) (int64, error) {
	var n int64

	s := bufio.NewScanner(r)
	for s.Scan() {
		if isID(clean(s.Text())) {
			n++
		}
	}

	return n, s.Err()
}

// Batches yields the IDs of r in batches of size; the last batch can be
// smaller. Lines that are not IDs are ignored. start and end are positions in
// the file (the Nth ID), 0 means no limit, and they skip whole batches.
func Batches(r io.Reader, size, start, end int64) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		var (
			ids []string
			pos int64
		)

		flush := func() bool {
			pos++
			c := Chunk{Position: pos, Start: (pos-1)*size + 1, IDs: ids}
			c.End = c.Start + int64(len(ids)) - 1
			ids = nil

			return outside(c, start, end) || yield(c, nil)
		}

		s := bufio.NewScanner(r)
		for s.Scan() {
			line := clean(s.Text())
			if !isID(line) {
				continue
			}
			ids = append(ids, line)
			if int64(len(ids)) == size && !flush() {
				return
			}
		}
		if err := s.Err(); err != nil {
			yield(Chunk{}, err)
			return
		}
		if len(ids) > 0 {
			flush()
		}
	}
}

func clean(line string) string {
	return strings.ReplaceAll(line, "\r", "")
}

// isID reports whether s is an integer with an optional sign.
func isID(s string) bool {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}
