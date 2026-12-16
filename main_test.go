package main

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	driver "github.com/go-sql-driver/mysql"
)

// These tests run the whole command against MYSQL_TEST_DSN, for example
// root:admin@tcp(127.0.0.1:3306)/, and are skipped without it.

type env struct {
	db     *sql.DB
	schema string
	args   []string // Connection flags.
	pass   string
}

// newEnv creates a schema with table foo (ids 1..250, status 1 when id is a
// multiple of 3) and an empty table, nothing, dropped at the end.
func newEnv(t *testing.T) *env {
	t.Helper()

	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN not set")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	schema := fmt.Sprintf("mysql_chunker_test_%d", rand.Uint32())
	for _, q := range []string{
		"CREATE DATABASE " + schema,
		"CREATE TABLE " + schema + ".foo (id INT PRIMARY KEY, status INT NOT NULL)",
		"CREATE TABLE " + schema + ".nothing (id INT PRIMARY KEY, status INT NOT NULL)",
		"INSERT INTO " + schema + ".foo WITH RECURSIVE s(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM s WHERE n < 250) SELECT n, n % 3 = 0 FROM s",
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { db.Exec("DROP DATABASE " + schema) })

	return &env{
		db:     db,
		schema: schema,
		args:   []string{"--host=" + host, "--port=" + port, "--user=" + cfg.User, "--schema=" + schema, "--sleep=0"},
		pass:   cfg.Passwd,
	}
}

// run runs the command with the connection flags plus args and returns its
// output with timestamps and ETA masked.
func (e *env) run(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out strings.Builder
	getenv := func(k string) string {
		if k == "MYSQL_PWD" {
			return e.pass
		}
		return ""
	}
	prompt := func() (string, error) { t.Fatal("unexpected password prompt"); return "", nil }

	err := run(t.Context(), append(append([]string{"mysql-chunker"}, e.args...), args...), getenv, prompt, &out)

	return mask(out.String()), err
}

var (
	timestamp = regexp.MustCompile(`(?m)^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d`)
	eta       = regexp.MustCompile(`ETA: \d\d:\d\d:\d\d`)
)

func mask(s string) string {
	s = timestamp.ReplaceAllString(s, "TS")
	return eta.ReplaceAllString(s, "ETA: --:--:--")
}

func (e *env) count(t *testing.T, where string) int {
	t.Helper()
	var n int
	if err := e.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+e.schema+".foo WHERE "+where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunRange(t *testing.T) {
	e := newEnv(t)

	out, err := e.run(t, "--table=foo", "--template=examples/template_1.tsql", "--chunk=100", "--start=50", "--end=220")
	if err != nil {
		t.Fatal(err)
	}

	want := `TS -- Chunk Info: Max rows in table/file: 250, Delta: 200, Total: 450, Chunk size: 100, Number of chunks: 5
TS -- Chunk: 1/5,  20%, ETA: --:--:-- ( 50, 100), Rows affected: 34
TS -- Chunk: 2/5,  40%, ETA: --:--:-- (101, 200), Rows affected: 67
TS -- Chunk: 3/5,  60%, ETA: --:--:-- (201, 220), Rows affected: 13
TS -- Chunk Summary: Total rows affected: 114
`
	if out != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	// Only ids 50..220 changed; ids outside the range keep status 0 or 1.
	if got := e.count(t, "status = 1 AND id BETWEEN 50 AND 220"); got != 171 {
		t.Errorf("rows updated in range = %d, want 171", got)
	}
	if got := e.count(t, "status = 1 AND (id < 50 OR id > 220)"); got != 26 {
		t.Errorf("rows with status 1 outside range = %d, want 26 (untouched)", got)
	}
}

func TestRunFileIDs(t *testing.T) {
	e := newEnv(t)
	ids := writeFile(t, "ids.txt", "3\n6\nnot an id\n7\r\n8\n9\n")

	out, err := e.run(t, "--table=foo", "--template=examples/template_2.tsql", "--fileids="+ids, "--chunk=2")
	if err != nil {
		t.Fatal(err)
	}

	want := `Waiting...
TS -- Chunk Info: Max rows in table/file: 5, Delta: 4, Total: 9, Chunk size: 2, Number of chunks: 5
TS -- Chunk: 1/5,  20%, ETA: --:--:-- (1, 2), Rows affected: 2
TS -- Chunk: 2/5,  40%, ETA: --:--:-- (3, 4), Rows affected: 0
TS -- Chunk: 3/5,  60%, ETA: --:--:-- (5, 5), Rows affected: 1
TS -- Chunk Summary: Total rows affected: 3
`
	if out != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	if got := e.count(t, "status = 2"); got != 3 {
		t.Errorf("rows with status 2 = %d, want 3", got)
	}
}

func TestRunDryRun(t *testing.T) {
	e := newEnv(t)

	out, err := e.run(t, "--table=foo", "--template=examples/template_1.tsql", "--chunk=200", "--end=300", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}

	// The template ends with a newline, which becomes a trailing space.
	want := "TS -- Chunk Info: Max rows in table/file: 250, Delta: 400, Total: 650, Chunk size: 200, Number of chunks: 4\n" +
		"TS -- Chunk: 1/4,  25%, ETA: --:--:-- (  1, 200), Rows affected: -\n" +
		"                       Dry-run: UPDATE foo SET status = 1 WHERE id BETWEEN 1 AND 200 AND status <> 1 \n" +
		"TS -- Chunk: 2/4,  50%, ETA: --:--:-- (201, 300), Rows affected: -\n" +
		"                       Dry-run: UPDATE foo SET status = 1 WHERE id BETWEEN 201 AND 300 AND status <> 1 \n" +
		"TS -- Chunk Summary: Total rows affected: 0\n"
	if out != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	if got := e.count(t, "status = 1"); got != 83 {
		t.Errorf("dry-run changed rows: status 1 = %d, want 83", got)
	}
}

func TestRunEmptyTable(t *testing.T) {
	e := newEnv(t)

	out, err := e.run(t, "--table=nothing", "--template=examples/template_1.tsql")
	if err != nil {
		t.Fatal(err)
	}
	if want := "TS -- Chunk Summary: Table " + e.schema + ".nothing is empty, nothing to do.\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestRunErrors(t *testing.T) {
	e := newEnv(t)
	noIDs := writeFile(t, "ids.txt", "foo\n\n")

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--table=foo"}, "Missing --schema, --table or --template"},
		{[]string{"--table=foo", "--template=missing.tsql"}, "Could not open template: missing.tsql"},
		{[]string{"--table=foo", "--template=examples/template_2.tsql"}, "SQL template not contain [START] variable."},
		{[]string{"--table=foo", "--template=examples/template_1.tsql", "--fileids=missing.txt"}, "Could not open file with in ID's: missing.txt"},
		{[]string{"--table=nope", "--template=examples/template_1.tsql"}, "SQL Error: "},
		{[]string{"--table=foo", "--template=examples/template_1.tsql", "--password=wrong"}, "Could not connect to MySQL: "},
	}
	for _, tt := range tests {
		_, err := e.run(t, tt.args...)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: got %v, want %q", tt.args, err, tt.want)
		}
	}

	out, err := e.run(t, "--table=foo", "--template=examples/template_2.tsql", "--fileids="+noIDs)
	if err != nil || !strings.Contains(out, "has no IDs, nothing to do.") {
		t.Errorf("file without IDs: out %q, err %v", out, err)
	}
}

func TestRunHelp(t *testing.T) {
	var out strings.Builder
	if err := run(t.Context(), []string{"mysql-chunker", "--help"}, os.Getenv, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Usage: mysql-chunker") {
		t.Errorf("help output: %q", out.String())
	}
}
