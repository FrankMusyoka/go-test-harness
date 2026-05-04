// Package store provides the primary user repository backed by PostgreSQL.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// User represents an application user.
type User struct {
	ID    int64
	Email string
}

// ErrNotFound is returned when a lookup yields no rows.
var ErrNotFound = errors.New("user not found")

// Repo is the primary-DB user repository.
type Repo struct {
	pool *pgxpool.Pool
}

// New constructs a Repo bound to the given pool.
func New(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// Create inserts a user and returns the generated ID.
func (r *Repo) Create(ctx context.Context, email string) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`INSERT INTO users(email) VALUES($1) RETURNING id, email`,
		email,
	).Scan(&u.ID, &u.Email)
	if err != nil {
		return User{}, fmt.Errorf("store.Create: %w", err)
	}
	return u, nil
}

// Get fetches a user by ID.
func (r *Repo) Get(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`SELECT id, email FROM users WHERE id=$1`, id,
	).Scan(&u.ID, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("store.Get: %w", err)
	}
	return u, nil
}
