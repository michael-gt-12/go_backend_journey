package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	domain "llmgateway/Domain"
)

// PostgresUsageRepository persists and aggregates usage_events in PostgreSQL.
type PostgresUsageRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresUsageRepository constructs a PostgresUsageRepository.
func NewPostgresUsageRepository(pool *pgxpool.Pool) *PostgresUsageRepository {
	return &PostgresUsageRepository{pool: pool}
}

func (r *PostgresUsageRepository) RecordUsageEvent(ctx context.Context, e domain.UsageEvent) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO usage_events (
			request_id, tenant_id, key_id, alias, provider, model,
			input_tokens, output_tokens, cost_microusd, latency_ms, status, cache_hit
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`,
		e.RequestID, e.TenantID, e.KeyID, e.Alias, e.Provider, e.Model,
		e.InputTokens, e.OutputTokens, e.CostMicroUSD, e.LatencyMS, e.Status, e.CacheHit,
	)
	if err != nil {
		return fmt.Errorf("insert usage event: %w", err)
	}
	return nil
}

func (r *PostgresUsageRepository) GetTenantMonthlyTokens(ctx context.Context, tenantID string, monthStart time.Time) (int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(input_tokens + output_tokens), 0)::bigint
		FROM usage_events
		WHERE tenant_id = $1 AND created_at >= $2
	`, tenantID, monthStart.UTC()).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("sum monthly tokens: %w", err)
	}
	return total, nil
}

func (r *PostgresUsageRepository) GetTenantUsage(ctx context.Context, tenantID string, from, to time.Time) ([]domain.ModelUsageSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			provider,
			model,
			COUNT(*)::bigint AS requests,
			COALESCE(SUM(CASE WHEN cache_hit THEN 1 ELSE 0 END), 0)::bigint AS cache_hits,
			COALESCE(SUM(input_tokens), 0)::bigint AS input_tokens,
			COALESCE(SUM(output_tokens), 0)::bigint AS output_tokens,
			COALESCE(SUM(cost_microusd), 0)::bigint AS cost_microusd
		FROM usage_events
		WHERE tenant_id = $1 AND created_at >= $2 AND created_at <= $3
		GROUP BY provider, model
		ORDER BY provider ASC, model ASC
	`, tenantID, from.UTC(), to.UTC())
	if err != nil {
		return nil, fmt.Errorf("query tenant usage: %w", err)
	}
	defer rows.Close()

	var out []domain.ModelUsageSummary
	for rows.Next() {
		var s domain.ModelUsageSummary
		if err := rows.Scan(
			&s.Provider, &s.Model, &s.Requests, &s.CacheHits,
			&s.InputTokens, &s.OutputTokens, &s.CostMicroUSD,
		); err != nil {
			return nil, fmt.Errorf("scan tenant usage: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tenant usage: %w", err)
	}
	if out == nil {
		out = []domain.ModelUsageSummary{}
	}
	return out, nil
}

func (r *PostgresUsageRepository) GetAdminUsage(ctx context.Context, from, to time.Time) ([]domain.AdminUsageSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			t.id,
			t.name,
			u.provider,
			u.model,
			COUNT(*)::bigint AS requests,
			COALESCE(SUM(CASE WHEN u.cache_hit THEN 1 ELSE 0 END), 0)::bigint AS cache_hits,
			COALESCE(SUM(u.input_tokens), 0)::bigint AS input_tokens,
			COALESCE(SUM(u.output_tokens), 0)::bigint AS output_tokens,
			COALESCE(SUM(u.cost_microusd), 0)::bigint AS cost_microusd
		FROM usage_events u
		JOIN tenants t ON t.id = u.tenant_id
		WHERE u.created_at >= $1 AND u.created_at <= $2
		GROUP BY t.id, t.name, u.provider, u.model
		ORDER BY t.name ASC, u.provider ASC, u.model ASC
	`, from.UTC(), to.UTC())
	if err != nil {
		return nil, fmt.Errorf("query admin usage: %w", err)
	}
	defer rows.Close()

	var out []domain.AdminUsageSummary
	for rows.Next() {
		var s domain.AdminUsageSummary
		if err := rows.Scan(
			&s.TenantID, &s.TenantName, &s.Provider, &s.Model,
			&s.Requests, &s.CacheHits, &s.InputTokens, &s.OutputTokens, &s.CostMicroUSD,
		); err != nil {
			return nil, fmt.Errorf("scan admin usage: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin usage: %w", err)
	}
	if out == nil {
		out = []domain.AdminUsageSummary{}
	}
	return out, nil
}
