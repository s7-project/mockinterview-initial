package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/s7-project/mockinterview-initial/backend/internal/domain"
)

// Users owns the users table.
type Users struct{ db *sql.DB }

func NewUsers(db *sql.DB) *Users { return &Users{db: db} }

const userColumns = "id, full_name, email, password_hash, created_at"

func scanUser(row interface{ Scan(...any) error }) (*domain.User, error) {
	var (
		u         domain.User
		createdAt string
	)
	if err := row.Scan(&u.ID, &u.FullName, &u.Email, &u.PasswordHash, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t, err := parseTime(createdAt)
	if err != nil {
		return nil, err
	}
	u.CreatedAt = t
	return &u, nil
}

// Create inserts a user and returns it with the generated id and timestamp.
func (r *Users) Create(ctx context.Context, u domain.User) (domain.User, error) {
	createdAt := time.Now().UTC()
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO users (full_name, email, password_hash, created_at)
		VALUES (?, ?, ?, ?)
		RETURNING id`,
		u.FullName, u.Email, u.PasswordHash, formatTime(createdAt),
	).Scan(&u.ID)
	if err != nil {
		return domain.User{}, err
	}
	u.CreatedAt = createdAt
	return u, nil
}

// ByEmail fetches a user by (case-normalised) email.
func (r *Users) ByEmail(ctx context.Context, email string) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE email = ?`, email)
	return scanUser(row)
}

// ByID fetches a user by primary key.
func (r *Users) ByID(ctx context.Context, id int64) (*domain.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	return scanUser(row)
}
