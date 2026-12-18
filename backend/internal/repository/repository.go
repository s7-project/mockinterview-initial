// Package repository is the only place that knows SQL.
//
// It maps rows to domain types and nothing else - no business rules, no HTTP.
// All timestamps are stored as UTC RFC 3339 text (see the migration files for
// why), so both SQLite and PostgreSQL work with the same queries.
package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// ErrNotFound is returned when a row does not exist (or, for owned rows,
// exists but belongs to a different user).
var ErrNotFound = errors.New("record not found")

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// nullStringToPtr converts a nullable TEXT column into a *string.
func nullStringToPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}

// ptrToNullString is the inverse of nullStringToPtr.
func ptrToNullString(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

// nullTimeToPtr converts a nullable timestamp column into a *time.Time.
func nullTimeToPtr(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid {
		return nil, nil
	}
	t, err := parseTime(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// marshalJSONColumn serialises a value for storage in a JSON TEXT column.
func marshalJSONColumn(v any) (sql.NullString, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return sql.NullString{}, err
	}
	return sql.NullString{String: string(b), Valid: true}, nil
}

// unmarshalJSONColumn parses a JSON TEXT column into out; NULL stays a no-op.
func unmarshalJSONColumn(ns sql.NullString, out any) error {
	if !ns.Valid {
		return nil
	}
	return json.Unmarshal([]byte(ns.String), out)
}
