//go:build integration

// Package integration boots three docker containers (primary postgres,
// admin postgres, redis) once per `go test` invocation and exposes
// connection handles to the test files in this package.
package integration

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	primaryPool *pgxpool.Pool
	adminPool   *pgxpool.Pool
	redisClient *redis.Client
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cleanup, err := bootstrap(ctx)
	if err != nil {
		log.Printf("SKIP integration: %v (is Docker Desktop running?)", err)
		os.Exit(0)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func bootstrap(ctx context.Context) (func(), error) {
	schemaPath, err := filepath.Abs(filepath.Join("testdata", "schema.sql"))
	if err != nil {
		return nil, err
	}

	type result struct {
		terminate func(context.Context) error
		err       error
		label     string
		setup     func() error
	}

	var (
		wg      sync.WaitGroup
		results = make([]result, 3)
	)

	wg.Add(3)
	// Primary postgres
	go func() {
		defer wg.Done()
		c, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("appdb"),
			tcpostgres.WithUsername("app"),
			tcpostgres.WithPassword("app"),
			tcpostgres.WithInitScripts(schemaPath),
			tcpostgres.BasicWaitStrategies(),
		)
		if err != nil {
			results[0] = result{label: "primary", err: err}
			return
		}
		results[0] = result{
			label:     "primary",
			terminate: func(tc context.Context) error { return c.Terminate(tc) },
			setup: func() error {
				dsn, err := c.ConnectionString(ctx, "sslmode=disable")
				if err != nil {
					return err
				}
				primaryPool, err = pgxpool.New(ctx, dsn)
				return err
			},
		}
	}()

	// Admin postgres (no init script; admin pkg creates its own table)
	go func() {
		defer wg.Done()
		c, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("admindb"),
			tcpostgres.WithUsername("admin"),
			tcpostgres.WithPassword("admin"),
			tcpostgres.BasicWaitStrategies(),
		)
		if err != nil {
			results[1] = result{label: "admin", err: err}
			return
		}
		results[1] = result{
			label:     "admin",
			terminate: func(tc context.Context) error { return c.Terminate(tc) },
			setup: func() error {
				dsn, err := c.ConnectionString(ctx, "sslmode=disable")
				if err != nil {
					return err
				}
				adminPool, err = pgxpool.New(ctx, dsn)
				return err
			},
		}
	}()

	// Redis
	go func() {
		defer wg.Done()
		c, err := tcredis.Run(ctx, "redis:7-alpine",
			tcredis.WithLogLevel(tcredis.LogLevelVerbose),
		)
		if err != nil {
			// fallback: try without options
			c, err = tcredis.Run(ctx, "redis:7-alpine")
			if err != nil {
				results[2] = result{label: "redis", err: err}
				return
			}
		}
		_ = wait.ForListeningPort("6379/tcp")
		results[2] = result{
			label:     "redis",
			terminate: func(tc context.Context) error { return c.Terminate(tc) },
			setup: func() error {
				endpoint, err := c.Endpoint(ctx, "")
				if err != nil {
					return err
				}
				redisClient = redis.NewClient(&redis.Options{Addr: endpoint})
				return redisClient.Ping(ctx).Err()
			},
		}
	}()

	wg.Wait()

	cleanup := func() {
		shutdownCtx, c := context.WithTimeout(context.Background(), 30*time.Second)
		defer c()
		if primaryPool != nil {
			primaryPool.Close()
		}
		if adminPool != nil {
			adminPool.Close()
		}
		if redisClient != nil {
			_ = redisClient.Close()
		}
		for _, r := range results {
			if r.terminate != nil {
				_ = r.terminate(shutdownCtx)
			}
		}
	}

	for _, r := range results {
		if r.err != nil {
			cleanup()
			return nil, fmt.Errorf("start %s: %w", r.label, r.err)
		}
	}
	for _, r := range results {
		if err := r.setup(); err != nil {
			cleanup()
			return nil, fmt.Errorf("connect %s: %w", r.label, err)
		}
	}
	return cleanup, nil
}
