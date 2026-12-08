package Infrastructure

import (
	"errors"
	"fmt"
	"log"
	"net/url"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"task_manager/migrations"

	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
)

func RunMigrations(databaseURL string) error {
	// Parse the existing PostgreSQL connection URL.
	dbURL, err := url.Parse(databaseURL)
	if err != nil {
		return fmt.Errorf("parse database URL: %w", err)
	}

	// golang-migrate's PGX v5 driver requires the pgx5 scheme.
	dbURL.Scheme = "pgx5"

	// Our third migration contains two CREATE INDEX statements.
	// Enable execution of multiple SQL statements in one migration.
	query := dbURL.Query()
	query.Set("x-multi-statement", "true")
	dbURL.RawQuery = query.Encode()

	// Load embedded migration files.
	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("load migration files: %w", err)
	}

	// Initialize the migration engine.
	m, err := migrate.NewWithSourceInstance(
		"iofs",
		source,
		dbURL.String(),
	)
	if err != nil {
		return fmt.Errorf("initialize migration engine: %w", err)
	}

	// Apply all pending migrations.
	migrationErr := m.Up()

	// Close migration resources.
	sourceErr, databaseErr := m.Close()

	if migrationErr != nil && !errors.Is(migrationErr, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", migrationErr)
	}

	if sourceErr != nil {
		return fmt.Errorf("close migration source: %w", sourceErr)
	}

	if databaseErr != nil {
		return fmt.Errorf("close migration database: %w", databaseErr)
	}

	log.Println("database migrations: successfully applied or already up to date")

	return nil
}
