//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/example/go-test-harness/internal/admin"
	"github.com/example/go-test-harness/internal/cache"
	"github.com/example/go-test-harness/internal/service"
	"github.com/example/go-test-harness/internal/store"
	"github.com/stretchr/testify/require"
)

func TestUserFlow_RegisterVerifyLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	users := store.New(primaryPool)
	adm := admin.New(adminPool)
	require.NoError(t, adm.EnsureSchema(ctx))
	c := cache.New(redisClient)
	svc := service.New(users, adm, c)

	u, err := svc.RegisterAndVerify(ctx, "alice@example.com")
	require.NoError(t, err)
	require.NotZero(t, u.ID)
	require.Equal(t, "alice@example.com", u.Email)

	verified, err := adm.IsVerified(ctx, u.ID)
	require.NoError(t, err)
	require.True(t, verified)

	got, err := svc.LookupEmail(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, "alice@example.com", got)
}

func TestUserFlow_LookupFallsBackToDB(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	users := store.New(primaryPool)
	adm := admin.New(adminPool)
	c := cache.New(redisClient)
	svc := service.New(users, adm, c)

	u, err := users.Create(ctx, "bob@example.com")
	require.NoError(t, err)

	got, err := svc.LookupEmail(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, "bob@example.com", got)
}
