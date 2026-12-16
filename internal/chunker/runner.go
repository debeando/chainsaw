package chunker

import (
	"context"
	"fmt"
	"iter"
	"strconv"
	"time"

	"github.com/debeando/mysql-chunker/internal/logger"
)

// Executor runs one statement and returns the rows it affected (matched), or
// the rows a SELECT returned.
type Executor interface {
	Exec(ctx context.Context, query string) (int64, error)
}

// Runner executes the chunks of a plan, logs one line per chunk and waits
// Sleep between chunks.
type Runner struct {
	Executor Executor // Not used with DryRun.
	Log      *logger.Logger
	Plan     Plan
	Template Template
	Table    string
	Sleep    time.Duration
	DryRun   bool

	// Optional, for tests.
	Now  func() time.Time
	Wait func(context.Context, time.Duration) error
}

// Run executes the chunks and returns the total rows affected. It stops at the
// first error.
func (r *Runner) Run(ctx context.Context, chunks iter.Seq2[Chunk, error]) (int64, error) {
	now, wait := r.Now, r.Wait
	if now == nil {
		now = time.Now
	}
	if wait == nil {
		wait = sleep
	}

	var total, duration, eta int64 // duration and eta in seconds

	for c, err := range chunks {
		if err != nil {
			return total, err
		}

		started := now()
		rows, err := r.chunk(ctx, c, eta)
		if err != nil {
			return total, err
		}
		total += rows

		if err := wait(ctx, r.Sleep); err != nil {
			return total, err
		}

		// Moving average of whole seconds per chunk, sleep included.
		elapsed := now().Unix() - started.Unix()
		duration = (elapsed + duration + 1) / 2
		eta = (r.Plan.Chunks - c.Position - 1) * duration
	}

	return total, nil
}

// chunk runs one chunk and logs it, with the rows affected at the end.
func (r *Runner) chunk(ctx context.Context, c Chunk, eta int64) (int64, error) {
	sql := r.Template.Render(r.Table, c)
	line := logger.Progress{
		Position: c.Position,
		Chunks:   r.Plan.Chunks,
		Total:    r.Plan.Total,
		ETA:      eta,
		Start:    c.Start,
		End:      c.End,
	}

	if r.DryRun {
		line.Rows = "-"
		r.Log.Chunk(line)
		r.Log.DryRun(sql)
		return 0, nil
	}

	r.Log.Debug(sql)
	rows, err := r.Executor.Exec(ctx, sql)
	if err != nil {
		return 0, fmt.Errorf("SQL: %s\nSQL Error: %w", sql, err)
	}
	rows = max(rows, 0)
	r.Log.Debug("Rows Matched: " + strconv.FormatInt(rows, 10))

	line.Rows = strconv.FormatInt(rows, 10)
	r.Log.Chunk(line)

	return rows, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}

	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
