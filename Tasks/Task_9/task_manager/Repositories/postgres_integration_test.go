package Repositories

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"task_manager/Domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/suite"
)

// Integration tests against a REAL, separate Postgres database.
//
//	TEST_DATABASE_URL=postgres://postgres:PASSWORD@localhost:5432/taskmanager_test
//
// The database name MUST contain "test": the suite drops and recreates the
// public schema before running, so it refuses to touch anything else.
// MIGRATIONS_DIR (optional) defaults to ../migrations.
// Without TEST_DATABASE_URL the tests are skipped.

type PostgresIntegrationSuite struct {
	suite.Suite
	pool *pgxpool.Pool
}

func TestPostgresIntegration(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration tests")
	}
	suite.Run(t, new(PostgresIntegrationSuite))
}

func (s *PostgresIntegrationSuite) SetupSuite() {
	url := os.Getenv("TEST_DATABASE_URL")

	cfg, err := pgx.ParseConfig(url)
	s.Require().NoError(err)
	s.Require().Contains(strings.ToLower(cfg.Database), "test",
		"refusing to run: TEST_DATABASE_URL must point to a database whose name contains 'test'")

	ctx := context.Background()
	s.pool, err = pgxpool.New(ctx, url)
	s.Require().NoError(err)
	s.Require().NoError(s.pool.Ping(ctx))

	// Fresh schema, then apply every *.up.sql in order.
	_, err = s.pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`, pgx.QueryExecModeSimpleProtocol)
	s.Require().NoError(err)

	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = filepath.Join("..", "migrations")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	s.Require().NoError(err)
	s.Require().NotEmpty(files, "no *.up.sql files found in %s", dir)
	sort.Strings(files)
	for _, f := range files {
		sqlText, err := os.ReadFile(f)
		s.Require().NoError(err)
		_, err = s.pool.Exec(ctx, string(sqlText), pgx.QueryExecModeSimpleProtocol)
		s.Require().NoError(err, "applying %s", f)
	}
}

func (s *PostgresIntegrationSuite) TearDownSuite() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *PostgresIntegrationSuite) SetupTest() {
	_, err := s.pool.Exec(context.Background(), `TRUNCATE tasks, users RESTART IDENTITY CASCADE`)
	s.Require().NoError(err)
}

// ---------- helpers ----------

func (s *PostgresIntegrationSuite) insertUser(username string) string {
	var id string
	err := s.pool.QueryRow(context.Background(),
		`INSERT INTO users (username, password_hash, role) VALUES ($1, 'hash', 'user') RETURNING id::text`,
		username).Scan(&id)
	s.Require().NoError(err)
	return id
}

func (s *PostgresIntegrationSuite) insertTasks(userID string, n int) {
	for i := 0; i < n; i++ {
		_, err := s.pool.Exec(context.Background(),
			`INSERT INTO tasks (user_id, title, due_date, status)
			 VALUES ($1, 'task', now() + interval '1 day', 'pending')`, userID)
		s.Require().NoError(err)
	}
}

func (s *PostgresIntegrationSuite) countTasks(userID string) int {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM tasks WHERE user_id = $1`, userID).Scan(&n)
	s.Require().NoError(err)
	return n
}

// ---------- reassign (atomic transaction) ----------

func (s *PostgresIntegrationSuite) TestReassignMovesAllTasks() {
	a, b := s.insertUser("alice"), s.insertUser("bob")
	s.insertTasks(a, 3)
	s.insertTasks(b, 1)

	moved, err := reassignTasks(context.Background(), s.pool, a, b, nil)

	s.NoError(err)
	s.Equal(3, moved)
	s.Equal(0, s.countTasks(a))
	s.Equal(4, s.countTasks(b))
}

func (s *PostgresIntegrationSuite) TestReassignUserWithoutTasksMovesZero() {
	a, b := s.insertUser("alice"), s.insertUser("bob")
	s.insertTasks(b, 2)

	moved, err := reassignTasks(context.Background(), s.pool, a, b, nil)

	s.NoError(err)
	s.Equal(0, moved)
	s.Equal(2, s.countTasks(b))
}

// The rollback proof: the UPDATE succeeds, then a "later step" fails.
// Nothing may have changed afterwards.
func (s *PostgresIntegrationSuite) TestReassignRollsBackWhenLaterStepFails() {
	a, b := s.insertUser("alice"), s.insertUser("bob")
	s.insertTasks(a, 3)
	s.insertTasks(b, 1)

	boom := errors.New("simulated failure after the update")
	moved, err := reassignTasks(context.Background(), s.pool, a, b, func() error { return boom })

	s.ErrorIs(err, boom)
	s.Equal(0, moved)
	s.Equal(3, s.countTasks(a), "A's tasks must still belong to A")
	s.Equal(1, s.countTasks(b), "B must not have received anything")
}

func (s *PostgresIntegrationSuite) TestReassignMissingTargetUserChangesNothing() {
	a := s.insertUser("alice")
	s.insertTasks(a, 3)

	moved, err := reassignTasks(context.Background(), s.pool, a, "99999999-9999-9999-9999-999999999999", nil)

	s.ErrorIs(err, Domain.ErrReassignUserNotFound)
	s.Equal(0, moved)
	s.Equal(3, s.countTasks(a))
}

func (s *PostgresIntegrationSuite) TestReassignMissingSourceUserChangesNothing() {
	b := s.insertUser("bob")
	s.insertTasks(b, 2)

	moved, err := reassignTasks(context.Background(), s.pool, "99999999-9999-9999-9999-999999999999", b, nil)

	s.ErrorIs(err, Domain.ErrReassignUserNotFound)
	s.Equal(0, moved)
	s.Equal(2, s.countTasks(b))
}

// ---------- unique username (error code 23505 -> 409 in the API) ----------

func (s *PostgresIntegrationSuite) TestDuplicateUsernameViolatesUniqueConstraint() {
	s.insertUser("alice")

	_, err := s.pool.Exec(context.Background(),
		`INSERT INTO users (username, password_hash, role) VALUES ('alice', 'hash', 'user')`)

	var pgErr *pgconn.PgError
	s.Require().True(errors.As(err, &pgErr), "expected a *pgconn.PgError, got %v", err)
	s.Equal("23505", pgErr.Code)
}

/*
STILL TO ADD to this suite (needs your repository constructors, so I did not
guess them): create+read, owner filtering, pagination + status filter, and
ClaimDueTasks. Pattern: build your PostgresTaskRepository from s.pool, call it,
then assert with s.countTasks / SELECTs like the tests above.
*/
