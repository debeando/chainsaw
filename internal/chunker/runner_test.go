package chunker

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/debeando/mysql-chunker/internal/logger"
)

// fakeExec returns rows[i] for the i-th statement and records them.
type fakeExec struct {
	rows []int64
	err  error
	sqls []string
}

func (f *fakeExec) Exec(_ context.Context, sql string) (int64, error) {
	f.sqls = append(f.sqls, sql)
	if f.err != nil {
		return 0, f.err
	}
	n := f.rows[0]
	f.rows = f.rows[1:]
	return n, nil
}

// fakeClock starts at a fixed time and moves only when Wait is called.
type fakeClock struct {
	t     time.Time
	steps []time.Duration // How far each Wait moves the clock.
}

func (c *fakeClock) Now() time.Time { return c.t }

func (c *fakeClock) Wait(context.Context, time.Duration) error {
	if len(c.steps) > 0 {
		c.t = c.t.Add(c.steps[0])
		c.steps = c.steps[1:]
	}
	return nil
}

func newRunner(exec Executor, clock *fakeClock, out *strings.Builder) *Runner {
	return &Runner{
		Executor: exec,
		Log:      &logger.Logger{Out: out, Now: clock.Now},
		Plan:     NewPlan(25, 10),
		Template: "UPDATE [TABLE] SET a=1 WHERE id BETWEEN [START] AND [END]",
		Table:    "foo",
		Now:      clock.Now,
		Wait:     clock.Wait,
	}
}

func lines(s string) []string {
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func TestRun(t *testing.T) {
	var out strings.Builder
	exec := &fakeExec{rows: []int64{10, 7, 0, -1, 0}}
	clock := &fakeClock{t: time.Date(2026, 12, 16, 19, 9, 49, 0, time.Local)}
	r := newRunner(exec, clock, &out)

	total, err := r.Run(t.Context(), r.Plan.Ranges(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if total != 17 {
		t.Errorf("total = %d, want 17", total)
	}

	want := []string{
		"2026/12/16 19:09:49 -- Chunk: 1/5,  20%, ETA: 00:00:00 ( 1, 10), Rows affected: 10",
		"2026/12/16 19:09:49 -- Chunk: 2/5,  40%, ETA: 00:00:00 (11, 20), Rows affected: 7",
		"2026/12/16 19:09:49 -- Chunk: 3/5,  60%, ETA: 00:00:00 (21, 30), Rows affected: 0",
		"2026/12/16 19:09:49 -- Chunk: 4/5,  80%, ETA: 00:00:00 (31, 40), Rows affected: 0",
		"2026/12/16 19:09:49 -- Chunk: 5/5, 100%, ETA: 00:00:00 (41, 50), Rows affected: 0",
	}
	if got := lines(out.String()); !slices.Equal(got, want) {
		t.Errorf("output:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if exec.sqls[1] != "UPDATE foo SET a=1 WHERE id BETWEEN 11 AND 20" {
		t.Errorf("second SQL = %q", exec.sqls[1])
	}
}

func TestRunETA(t *testing.T) {
	var out strings.Builder
	exec := &fakeExec{rows: []int64{1, 1, 1, 1, 1}}
	// Seconds per chunk: 4, 0, 0, 3. Moving average, rounded up: 2, 1, 1, 2.
	clock := &fakeClock{
		t:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local),
		steps: []time.Duration{4 * time.Second, 0, 0, 3 * time.Second},
	}
	r := newRunner(exec, clock, &out)

	if _, err := r.Run(t.Context(), r.Plan.Ranges(0, 0)); err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, l := range lines(out.String()) {
		eta, _, _ := strings.Cut(strings.SplitN(l, "ETA: ", 2)[1], " ")
		got = append(got, eta)
	}
	// ETA = (chunks - position - 1) * average.
	want := []string{"00:00:00", "00:00:06", "00:00:02", "00:00:01", "00:00:00"}
	if !slices.Equal(got, want) {
		t.Errorf("ETA = %v, want %v", got, want)
	}
}

func TestRunDryRun(t *testing.T) {
	var out strings.Builder
	clock := &fakeClock{t: time.Date(2026, 12, 16, 19, 9, 49, 0, time.Local)}
	r := newRunner(nil, clock, &out)
	r.DryRun = true

	total, err := r.Run(t.Context(), r.Plan.Ranges(0, 15))
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Errorf("total = %d, want 0", total)
	}

	want := []string{
		"2026/12/16 19:09:49 -- Chunk: 1/5,  20%, ETA: 00:00:00 ( 1, 10), Rows affected: -",
		"                       Dry-run: UPDATE foo SET a=1 WHERE id BETWEEN 1 AND 10",
		"2026/12/16 19:09:49 -- Chunk: 2/5,  40%, ETA: 00:00:00 (11, 15), Rows affected: -",
		"                       Dry-run: UPDATE foo SET a=1 WHERE id BETWEEN 11 AND 15",
	}
	if got := lines(out.String()); !slices.Equal(got, want) {
		t.Errorf("output:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRunDebug(t *testing.T) {
	var out strings.Builder
	clock := &fakeClock{t: time.Date(2026, 12, 16, 19, 9, 49, 0, time.Local)}
	r := newRunner(&fakeExec{rows: []int64{3}}, clock, &out)
	r.Log.Verbose = true

	if _, err := r.Run(t.Context(), r.Plan.Ranges(0, 5)); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"                       Debug: UPDATE foo SET a=1 WHERE id BETWEEN 1 AND 5",
		"                       Debug: Rows Matched: 3",
		"2026/12/16 19:09:49 -- Chunk: 1/5,  20%, ETA: 00:00:00 ( 1,  5), Rows affected: 3",
	}
	if got := lines(out.String()); !slices.Equal(got, want) {
		t.Errorf("output:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRunError(t *testing.T) {
	var out strings.Builder
	boom := errors.New("boom")
	r := newRunner(&fakeExec{err: boom}, &fakeClock{}, &out)

	_, err := r.Run(t.Context(), r.Plan.Ranges(0, 0))
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if want := "SQL: UPDATE foo SET a=1 WHERE id BETWEEN 1 AND 10\nSQL Error: boom"; err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}
	if out.Len() != 0 {
		t.Errorf("a failed chunk must not be logged, got %q", out.String())
	}
}

func TestRunCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var out strings.Builder
	r := newRunner(&fakeExec{rows: []int64{1, 1, 1, 1, 1}}, &fakeClock{}, &out)
	r.Wait = nil // Real sleep, which returns the context error.
	r.Sleep = time.Hour

	total, err := r.Run(ctx, r.Plan.Ranges(0, 0))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1 (the chunk that ran before the wait)", total)
	}
}
