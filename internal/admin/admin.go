// Package admin provides an audit/admin repository on a separate DB instance.
package admin

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo is the admin-DB repository.
type Repo struct {
	pool *pgxpool.Pool
}

// New constructs an admin Repo.
func New(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// EnsureSchema creates the verifications table if missing.
func (r *Repo) EnsureSchema(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS verifications(
			user_id   BIGINT PRIMARY KEY,
			verified  BOOLEAN NOT NULL DEFAULT FALSE
		)`)
	if err != nil {
		return fmt.Errorf("admin.EnsureSchema: %w", err)
	}
	return nil
}

// MarkVerified upserts a verification record.
func (r *Repo) MarkVerified(ctx context.Context, userID int64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO verifications(user_id, verified) VALUES($1, TRUE)
		ON CONFLICT (user_id) DO UPDATE SET verified = EXCLUDED.verified`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("admin.MarkVerified: %w", err)
	}
	return nil
}

// IsVerified reports whether the user has been verified.
func (r *Repo) IsVerified(ctx context.Context, userID int64) (bool, error) {
	var v bool
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(verified, FALSE) FROM verifications WHERE user_id=$1`,
		userID,
	).Scan(&v)
	if err != nil {
		// treat missing row as not verified
		return false, nil
	}
	return v, nil
}
