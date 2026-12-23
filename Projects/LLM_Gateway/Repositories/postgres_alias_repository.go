package repositories

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	domain "llmgateway/Domain"
)

// PostgresAliasRepository resolves model aliases from alias_targets, models, and providers.
type PostgresAliasRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAliasRepository creates a PostgresAliasRepository.
func NewPostgresAliasRepository(pool *pgxpool.Pool) *PostgresAliasRepository {
	return &PostgresAliasRepository{pool: pool}
}

func (r *PostgresAliasRepository) GetTargetsByAlias(ctx context.Context, alias string) ([]domain.AliasTarget, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT at.alias, at.position, p.name, m.name, m.input_price_per_mtok::float8, m.output_price_per_mtok::float8
		FROM alias_targets at
		JOIN models m ON m.id = at.model_id
		JOIN providers p ON p.id = m.provider_id
		WHERE at.alias = $1 AND p.enabled = true
		ORDER BY at.position ASC
	`, alias)
	if err != nil {
		return nil, fmt.Errorf("query alias targets: %w", err)
	}
	defer rows.Close()

	var targets []domain.AliasTarget
	for rows.Next() {
		var t domain.AliasTarget
		if err := rows.Scan(
			&t.Alias, &t.Position, &t.Provider, &t.Model,
			&t.InputPricePerMTok, &t.OutputPricePerMTok,
		); err != nil {
			return nil, fmt.Errorf("scan alias target: %w", err)
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate alias targets: %w", err)
	}
	return targets, nil
}
