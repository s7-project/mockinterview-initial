package database

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"
)

//go:embed migrations
var migrationsFS embed.FS

// Migrate applies the embedded SQL migrations for the given dialect
// ("sqlite" or "postgres") and records each applied file in the
// schema_migrations table. Migrations run at startup, exactly once, in
// filename order - so a freshly cloned repo boots with a ready schema and
// `git pull && make backend` is the whole upgrade procedure.
//
// Add a migration by creating the next numbered file in BOTH
// migrations/sqlite/ and migrations/postgres/. Keep dialect files equivalent:
// they must produce the same logical schema. Statements are split on ";"
// (none of our SQL puts ";" inside string literals) so the same runner works
// with both the SQLite and the PostgreSQL drivers.
func Migrate(db *sql.DB, dialect string) error {
	if dialect != "sqlite" && dialect != "postgres" {
		return fmt.Errorf("migrations: unknown dialect %q", dialect)
	}

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
                name       TEXT PRIMARY KEY,
                applied_at TEXT NOT NULL
        )`); err != nil {
		return fmt.Errorf("migrations: create bookkeeping table: %w", err)
	}

	dir := "migrations/" + dialect
	entries, err := migrationsFS.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("migrations: read %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		applied, err := isApplied(db, name)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		content, err := fs.ReadFile(migrationsFS, dir+"/"+name)
		if err != nil {
			return fmt.Errorf("migrations: read %s: %w", name, err)
		}
		if err := apply(db, name, string(content)); err != nil {
			return err
		}
	}
	return nil
}

func isApplied(db *sql.DB, name string) (bool, error) {
	var one int
	err := db.QueryRow(`SELECT 1 FROM schema_migrations WHERE name = ?`, name).Scan(&one)
	switch {
	case err == sql.ErrNoRows:
		return false, nil
	case err != nil:
		return false, fmt.Errorf("migrations: check %s: %w", name, err)
	default:
		return true, nil
	}
}

func apply(db *sql.DB, name, script string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("migrations: begin %s: %w", name, err)
	}
	defer tx.Rollback()

	for _, stmt := range splitSQL(script) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrations: %s: %q: %w", name, firstLine(stmt), err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`,
		name, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("migrations: record %s: %w", name, err)
	}
	return tx.Commit()
}

// splitSQL breaks a migration file into individual statements and strips
// full-line comments.
func splitSQL(script string) []string {
	var (
		stmts []string
		cur   []string
	)
	for line := range strings.SplitSeq(script, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		cur = append(cur, line)
		if strings.HasSuffix(trimmed, ";") {
			stmt := strings.TrimSpace(strings.TrimSuffix(strings.Join(cur, "\n"), ";"))
			if stmt != "" {
				stmts = append(stmts, stmt)
			}
			cur = nil
		}
	}
	if rest := strings.TrimSpace(strings.Join(cur, "\n")); rest != "" {
		stmts = append(stmts, rest)
	}
	return stmts
}

func firstLine(stmt string) string {
	if i := strings.IndexByte(stmt, '\n'); i > 0 {
		stmt = stmt[:i]
	}
	if len(stmt) > 60 {
		stmt = stmt[:60] + "..."
	}
	return stmt
}
