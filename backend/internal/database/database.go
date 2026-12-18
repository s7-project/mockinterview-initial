// Package database opens the SQL connection and applies schema migrations.
//
// The backend runs on database/sql throughout. Two drivers are registered:
//
//	sqlite    github.com/modernc.org/sqlite (pure Go, no CGO - default for dev)
//	postgres  github.com/jackc/pgx/v5/stdlib (switch by changing DATABASE_URL)
//
// Switching to PostgreSQL is a deployment change, not a code change:
// set DATABASE_URL=postgres://user:pass@host:5432/mockmate and restart.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Open opens the database described by rawURL ("sqlite://path" or
// "postgres://dsn") and verifies the connection.
func Open(ctx context.Context, rawURL string) (*sql.DB, error) {
	scheme, rest, ok := strings.Cut(rawURL, "://")
	if !ok {
		return nil, fmt.Errorf("database: invalid DATABASE_URL %q (want sqlite://path or postgres://dsn)", rawURL)
	}

	var (
		db  *sql.DB
		err error
	)
	switch scheme {
	case "sqlite", "sqlite3":
		// Pragmas via the DSN keep the connection pool well-behaved without
		// extra round-trips: WAL for readers+writer, busy timeout for write
		// contention, foreign keys on (off by default in SQLite).
		dsn := buildSQLiteDSN(rest)
		db, err = sql.Open("sqlite", dsn)
		if err != nil {
			return nil, fmt.Errorf("database: open sqlite: %w", err)
		}
		// A single connection serialises writes and removes "database is
		// locked" entirely - plenty for this workload.
		db.SetMaxOpenConns(1)
	case "postgres", "postgresql":
		db, err = sql.Open("pgx", rawURL)
		if err != nil {
			return nil, fmt.Errorf("database: open postgres: %w", err)
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(10)
		db.SetConnMaxLifetime(30 * time.Minute)
	default:
		return nil, fmt.Errorf("database: unsupported scheme %q (want sqlite or postgres)", scheme)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("database: connect: %w", err)
	}
	return db, nil
}

// buildSQLiteDSN turns a file path into the modernc.org/sqlite DSN with the
// pragmas the app relies on.
func buildSQLiteDSN(path string) string {
	if path == ":memory:" {
		return "file::memory:?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	}
	q := url.Values{}
	q.Set("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	return "file:" + path + "?" + q.Encode()
}
