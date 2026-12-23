package repositories

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "llmgateway/Domain"
)

func TestPostgresTenantAndAliasRepository_Integration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping Postgres integration test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	_, err = pool.Exec(ctx, "TRUNCATE TABLE usage_events, api_keys, tenants RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	tenantRepo := NewPostgresTenantRepository(pool)
	aliasRepo := NewPostgresAliasRepository(pool)

	// Seeded aliases must resolve in order.
	fakeTargets, err := aliasRepo.GetTargetsByAlias(ctx, "chat-fake")
	require.NoError(t, err)
	require.Len(t, fakeTargets, 1)
	require.Equal(t, "fake", fakeTargets[0].Provider)

	defaultTargets, err := aliasRepo.GetTargetsByAlias(ctx, "chat-default")
	require.NoError(t, err)
	require.Len(t, defaultTargets, 2)
	require.Equal(t, "gemini", defaultTargets[0].Provider)
	require.Equal(t, 1, defaultTargets[0].Position)
	require.Equal(t, 2, defaultTargets[1].Position)

	// Create tenant and duplicate conflict.
	tenant, err := tenantRepo.CreateTenant(ctx, "acme-app", 100000, 300)
	require.NoError(t, err)
	_, err = tenantRepo.CreateTenant(ctx, "acme-app", 100000, 300)
	require.ErrorIs(t, err, domain.ErrTenantConflict)

	// Issue, lookup, and revoke key.
	key, err := tenantRepo.CreateAPIKey(ctx, tenant.ID, "sha256_hash_value", "gw_abcdef12")
	require.NoError(t, err)

	authCtx, err := tenantRepo.LookupActiveKeyByHash(ctx, "sha256_hash_value")
	require.NoError(t, err)
	require.Equal(t, tenant.ID, authCtx.TenantID)
	require.Equal(t, key.ID, authCtx.KeyID)

	require.NoError(t, tenantRepo.RevokeAPIKey(ctx, key.ID))
	_, err = tenantRepo.LookupActiveKeyByHash(ctx, "sha256_hash_value")
	require.ErrorIs(t, err, domain.ErrUnauthorized)
}
