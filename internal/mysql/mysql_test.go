package mysql

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"strconv"
	"testing"

	driver "github.com/go-sql-driver/mysql"
)

// testDB connects to MYSQL_TEST_DSN, for example root:admin@tcp(127.0.0.1:3306)/,
// and creates a schema with table foo (ids 1..10, status 1 when id is even)
// that is dropped at the end. The test is skipped without MYSQL_TEST_DSN.
func testDB(t *testing.T) (*DB, Config) {
	t.Helper()

	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN not set")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}

	admin, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })

	schema := fmt.Sprintf("mysql_chunker_test_%d", rand.Uint32())
	for _, q := range []string{
		"CREATE DATABASE " + schema,
		"CREATE TABLE " + schema + ".foo (id INT PRIMARY KEY, status INT NOT NULL)",
		"CREATE TABLE " + schema + ".nothing (id INT PRIMARY KEY)",
		"INSERT INTO " + schema + ".foo VALUES (1,0),(2,1),(3,0),(4,1),(5,0),(6,1),(7,0),(8,1),(9,0),(10,1)",
	} {
		if _, err := admin.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { admin.Exec("DROP DATABASE " + schema) })

	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		t.Fatal(err)
	}
	portN, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Host: host, Port: portN, User: cfg.User, Password: cfg.Passwd, Schema: schema}

	db, err := Open(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	return db, c
}

func TestExec(t *testing.T) {
	db, _ := testDB(t)

	tests := []struct {
		sql  string
		want int64
	}{
		// Matched rows, not only changed ones: ids 1..4, two already have status 1.
		{"UPDATE foo SET status = 1 WHERE id BETWEEN 1 AND 4", 4},
		{"  select id FROM foo WHERE status = 1", 7}, // 1..4 and 6, 8, 10
		{"DELETE FROM foo WHERE id > 8", 2},
		{"UPDATE foo SET status = 2 WHERE id > 100", 0},
	}
	for _, tt := range tests {
		got, err := db.Exec(t.Context(), tt.sql)
		if err != nil {
			t.Fatalf("%s: %v", tt.sql, err)
		}
		if got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.sql, got, tt.want)
		}
	}

	if _, err := db.Exec(t.Context(), "UPDATE nope SET a = 1"); err == nil {
		t.Error("missing table: want an error")
	}
}

func TestInt(t *testing.T) {
	db, _ := testDB(t)

	n, ok, err := db.Int(t.Context(), "SELECT MAX(id) FROM foo")
	if err != nil || !ok || n != 10 {
		t.Errorf("MAX(id) = %d, %v, %v; want 10, true, nil", n, ok, err)
	}

	_, ok, err = db.Int(t.Context(), "SELECT MAX(id) FROM nothing")
	if err != nil || ok {
		t.Errorf("empty table: ok = %v, err = %v; want false, nil", ok, err)
	}
}

func TestOpenWrongPassword(t *testing.T) {
	_, c := testDB(t)
	c.Password += "-wrong"

	if _, err := Open(t.Context(), c); err == nil {
		t.Error("want an error")
	}
}
