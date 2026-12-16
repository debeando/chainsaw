// Package mysql runs the statements of a run on a MySQL server.
package mysql

import (
	"context"
	"database/sql"
	"net"
	"strconv"
	"strings"

	driver "github.com/go-sql-driver/mysql"
)

// Config holds the connection settings.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Schema   string
}

// DB is a connection to MySQL with autocommit.
type DB struct {
	db *sql.DB
}

// Open connects to MySQL and checks the connection.
func Open(ctx context.Context, c Config) (*DB, error) {
	cfg := driver.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	cfg.User = c.User
	cfg.Passwd = c.Password
	cfg.DBName = c.Schema
	cfg.ClientFoundRows = true // UPDATE returns matched rows, not only changed ones.

	connector, err := driver.NewConnector(cfg)
	if err != nil {
		return nil, err
	}

	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	return &DB{db: db}, nil
}

// Int runs a query that returns one integer. ok is false when it is NULL.
func (d *DB) Int(ctx context.Context, query string) (n int64, ok bool, err error) {
	var v sql.NullInt64
	if err := d.db.QueryRowContext(ctx, query).Scan(&v); err != nil {
		return 0, false, err
	}

	return v.Int64, v.Valid, nil
}

// Exec runs one statement and returns the rows it matched, or the rows a
// SELECT returned.
func (d *DB) Exec(ctx context.Context, query string) (int64, error) {
	if !isSelect(query) {
		res, err := d.db.ExecContext(ctx, query)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}

	rows, err := d.db.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var n int64
	for rows.Next() {
		n++
	}

	return n, rows.Err()
}

// Close closes the connection.
func (d *DB) Close() error {
	return d.db.Close()
}

func isSelect(query string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(query)), "SELECT")
}
