// Package cache provides a thin Redis-backed key/value cache.
package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrMiss is returned on cache miss.
var ErrMiss = errors.New("cache miss")

// Client wraps a Redis client.
type Client struct {
	rdb *redis.Client
}

// New constructs a cache Client.
func New(rdb *redis.Client) *Client {
	return &Client{rdb: rdb}
}

// Set stores key with TTL.
func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if err := c.rdb.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("cache.Set: %w", err)
	}
	return nil
}

// Get fetches a key or returns ErrMiss.
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	v, err := c.rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrMiss
	}
	if err != nil {
		return "", fmt.Errorf("cache.Get: %w", err)
	}
	return v, nil
}
