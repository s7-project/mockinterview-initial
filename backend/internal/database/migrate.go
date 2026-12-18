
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

// Migrate applies embedded SQL migrations for the given dialect.
// Supported dialects: sqlite and postgres.
func Migrate(db *sql.DB, dialect string) error {
	if dialect != "sqlite" && dialect != "postgres" {
		return fmt.Errorf("migrations: unknown dialect %q", dialect)
	}

	// Create migration bookkeeping table.
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name       TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)
	`)
	if err != nil {
		return fmt.Errorf("migrations: create bookkeeping table: %w", err)
	}

	dir := "migrations/" + dialect

	entries, err := migrationsFS.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("migrations: read %s: %w", dir, err)
	}

	// Collect migration filenames.
	var names []string

	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}

	sort.Strings(names)

	// Apply migrations in filename order.
	for _, name := range names {
		applied, err := isApplied(db, name, dialect)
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

		if err := apply(db, name, string(content), dialect); err != nil {
			return err
		}
	}

	return nil
}

// placeholder returns the correct SQL placeholder for each database.
func placeholder(dialect string, index int) string {
	if dialect == "postgres" {
		return fmt.Sprintf("$%d", index)
	}

	return "?"
}

// isApplied checks whether a migration has already been executed.
func isApplied(db *sql.DB, name, dialect string) (bool, error) {
	query := `SELECT 1 FROM schema_migrations WHERE name = ` +
		placeholder(dialect, 1)

	var one int

	err := db.QueryRow(query, name).Scan(&one)

	switch {
	case err == sql.ErrNoRows:
		return false, nil

	case err != nil:
		return false, fmt.Errorf(
			"migrations: check %s: %w",
			name,
			err,
		)

	default:
		return true, nil
	}
}

// apply executes one migration inside a transaction.
func apply(db *sql.DB, name, script, dialect string) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("migrations: begin %s: %w", name, err)
	}

	defer tx.Rollback()

	statements := splitSQL(script)

	for i, stmt := range statements {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf(
				"migrations: %s: statement %d [%q]: %w",
				name,
				i+1,
				firstLine(stmt),
				err,
			)
		}
	}

	query := `INSERT INTO schema_migrations (name, applied_at)
		VALUES (` + placeholder(dialect, 1) + `, ` +
		placeholder(dialect, 2) + `)`

	_, err = tx.Exec(
		query,
		name,
		time.Now().UTC().Format(time.RFC3339),
	)

	if err != nil {
		return fmt.Errorf("migrations: record %s: %w", name, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrations: commit %s: %w", name, err)
	}

	return nil
}

// splitSQL separates SQL statements using semicolons.
// Assumes semicolons do not occur inside SQL strings or comments.
func splitSQL(script string) []string {
	var (
		statements []string
		current    strings.Builder
	)

	for _, line := range strings.Split(script, "\n") {
		trimmed := strings.TrimSpace(line)

		// Ignore full-line SQL comments.
		if strings.HasPrefix(trimmed, "--") {
			continue
		}

		current.WriteString(line)
		current.WriteByte('\n')

		// A semicolon at the end of a line terminates a statement.
		if strings.HasSuffix(trimmed, ";") {
			stmt := strings.TrimSpace(current.String())
			stmt = strings.TrimSuffix(stmt, ";")

			if stmt != "" {
				statements = append(statements, stmt)
			}

			current.Reset()
		}
	}

	// Include any remaining SQL.
	if rest := strings.TrimSpace(current.String()); rest != "" {
		statements = append(statements, rest)
	}

	return statements
}

// firstLine returns a shortened SQL statement for error messages.
func firstLine(stmt string) string {
	if i := strings.IndexByte(stmt, '\n'); i > 0 {
		stmt = stmt[:i]
	}

	if len(stmt) > 80 {
		stmt = stmt[:80] + "..."
	}

	return stmt
}
