// Package service orchestrates the store, admin, and cache packages.
package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/example/go-test-harness/internal/admin"
	"github.com/example/go-test-harness/internal/cache"
	"github.com/example/go-test-harness/internal/store"
)

// Service exposes high-level user flows.
type Service struct {
	Users  *store.Repo
	Admins *admin.Repo
	Cache  *cache.Client
}

// New constructs a Service.
func New(u *store.Repo, a *admin.Repo, c *cache.Client) *Service {
	return &Service{Users: u, Admins: a, Cache: c}
}

// RegisterAndVerify creates a user, marks verified, caches profile.
func (s *Service) RegisterAndVerify(ctx context.Context, email string) (store.User, error) {
	u, err := s.Users.Create(ctx, email)
	if err != nil {
		return store.User{}, err
	}
	if err := s.Admins.MarkVerified(ctx, u.ID); err != nil {
		return store.User{}, err
	}
	key := profileKey(u.ID)
	if err := s.Cache.Set(ctx, key, u.Email, 5*time.Minute); err != nil {
		return store.User{}, err
	}
	return u, nil
}

// LookupEmail returns the cached email; falls back to primary DB on miss.
func (s *Service) LookupEmail(ctx context.Context, id int64) (string, error) {
	if v, err := s.Cache.Get(ctx, profileKey(id)); err == nil {
		return v, nil
	}
	u, err := s.Users.Get(ctx, id)
	if err != nil {
		return "", fmt.Errorf("service.LookupEmail: %w", err)
	}
	_ = s.Cache.Set(ctx, profileKey(id), u.Email, 5*time.Minute)
	return u.Email, nil
}

func profileKey(id int64) string {
	return "profile:" + strconv.FormatInt(id, 10)
}
