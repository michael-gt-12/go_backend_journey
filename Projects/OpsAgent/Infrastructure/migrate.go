package infrastructure

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// RunMigrations applies embedded SQL migrations to Postgres using pgx/v5.
func RunMigrations(migrationsFS fs.FS, databaseURL string) (bool, error) {
	src, err := iofs.New(migrationsFS, ".")
	if err != nil {
		return false, fmt.Errorf("open embedded migrations: %w", err)
	}

	pgxURL := databaseURL
	if strings.HasPrefix(pgxURL, "postgres://") {
		pgxURL = "pgx5://" + strings.TrimPrefix(pgxURL, "postgres://")
	} else if strings.HasPrefix(pgxURL, "postgresql://") {
		pgxURL = "pgx5://" + strings.TrimPrefix(pgxURL, "postgresql://")
	}

	m, err := migrate.NewWithSourceInstance("iofs", src, pgxURL)
	if err != nil {
		return false, fmt.Errorf("init migrator: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil {
		if errors.Is(err, migrate.ErrNoChange) {
			return false, nil
		}
		return false, fmt.Errorf("apply migrations: %w", err)
	}
	return true, nil
}
