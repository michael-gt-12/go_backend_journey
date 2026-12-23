package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "llmgateway/Domain"
)

// PostgresTenantRepository implements domain.TenantRepository using PostgreSQL.
type PostgresTenantRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresTenantRepository creates a PostgresTenantRepository.
func NewPostgresTenantRepository(pool *pgxpool.Pool) *PostgresTenantRepository {
	return &PostgresTenantRepository{pool: pool}
}

func (r *PostgresTenantRepository) CreateTenant(ctx context.Context, name string, monthlyTokenQuota int64, cacheTTLSeconds int) (domain.Tenant, error) {
	var t domain.Tenant
	err := r.pool.QueryRow(ctx, `
		INSERT INTO tenants (name, monthly_token_quota, cache_ttl_seconds)
		VALUES ($1, $2, $3)
		RETURNING id, name, monthly_token_quota, cache_ttl_seconds, created_at
	`, name, monthlyTokenQuota, cacheTTLSeconds).Scan(
		&t.ID, &t.Name, &t.MonthlyTokenQuota, &t.CacheTTLSeconds, &t.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.Tenant{}, domain.ErrTenantConflict
		}
		return domain.Tenant{}, fmt.Errorf("create tenant: %w", err)
	}
	return t, nil
}

func (r *PostgresTenantRepository) GetTenantByID(ctx context.Context, tenantID string) (domain.Tenant, error) {
	var t domain.Tenant
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, monthly_token_quota, cache_ttl_seconds, created_at
		FROM tenants
		WHERE id = $1
	`, tenantID).Scan(
		&t.ID, &t.Name, &t.MonthlyTokenQuota, &t.CacheTTLSeconds, &t.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || isInvalidUUIDErr(err) {
			return domain.Tenant{}, domain.ErrNotFound
		}
		return domain.Tenant{}, fmt.Errorf("get tenant: %w", err)
	}
	return t, nil
}

func (r *PostgresTenantRepository) CreateAPIKey(ctx context.Context, tenantID, keyHash, prefix string) (domain.APIKey, error) {
	var k domain.APIKey
	err := r.pool.QueryRow(ctx, `
		INSERT INTO api_keys (tenant_id, key_hash, prefix)
		VALUES ($1, $2, $3)
		RETURNING id, tenant_id, prefix, revoked_at, created_at
	`, tenantID, keyHash, prefix).Scan(
		&k.ID, &k.TenantID, &k.Prefix, &k.RevokedAt, &k.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "22P02") {
			return domain.APIKey{}, domain.ErrNotFound
		}
		return domain.APIKey{}, fmt.Errorf("create api key: %w", err)
	}
	return k, nil
}

func (r *PostgresTenantRepository) RevokeAPIKey(ctx context.Context, keyID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE api_keys
		SET revoked_at = now()
		WHERE id = $1 AND revoked_at IS NULL
	`, keyID)
	if err != nil {
		if isInvalidUUIDErr(err) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("revoke api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresTenantRepository) LookupActiveKeyByHash(ctx context.Context, keyHash string) (domain.AuthContext, error) {
	var ac domain.AuthContext
	err := r.pool.QueryRow(ctx, `
		SELECT tenant_id, id
		FROM api_keys
		WHERE key_hash = $1 AND revoked_at IS NULL
	`, keyHash).Scan(&ac.TenantID, &ac.KeyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AuthContext{}, domain.ErrUnauthorized
		}
		return domain.AuthContext{}, fmt.Errorf("lookup api key: %w", err)
	}
	return ac, nil
}

func isInvalidUUIDErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}
