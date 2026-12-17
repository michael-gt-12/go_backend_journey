package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "docuask/Domain"
)

// PostgresAuthRepository implements domain.AuthRepository using pgxpool.
type PostgresAuthRepository struct {
	pool *pgxpool.Pool
}

var _ domain.AuthRepository = (*PostgresAuthRepository)(nil)

// NewPostgresAuthRepository creates a PostgreSQL-backed AuthRepository.
func NewPostgresAuthRepository(pool *pgxpool.Pool) *PostgresAuthRepository {
	return &PostgresAuthRepository{pool: pool}
}

// RegisterUserWithWorkspace creates a new workspace and its owner user atomically (FR-1).
func (r *PostgresAuthRepository) RegisterUserWithWorkspace(ctx context.Context, username, passwordHash string) (domain.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, fmt.Errorf("begin register tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var workspaceID string
	err = tx.QueryRow(ctx,
		`INSERT INTO workspaces (name) VALUES ($1) RETURNING id::text`,
		username+"'s workspace",
	).Scan(&workspaceID)
	if err != nil {
		return domain.User{}, fmt.Errorf("insert workspace: %w", err)
	}

	var u domain.User
	var roleStr string
	err = tx.QueryRow(ctx, `
		INSERT INTO users (workspace_id, username, password_hash, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, workspace_id::text, username, password_hash, role, created_at
	`, workspaceID, username, passwordHash, string(domain.RoleOwner)).Scan(
		&u.ID,
		&u.WorkspaceID,
		&u.Username,
		&u.PasswordHash,
		&roleStr,
		&u.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.User{}, domain.ErrDuplicateUsername
		}
		return domain.User{}, fmt.Errorf("insert user: %w", err)
	}
	u.Role = domain.UserRole(roleStr)

	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, fmt.Errorf("commit register tx: %w", err)
	}
	return u, nil
}

func (r *PostgresAuthRepository) GetUserByUsername(ctx context.Context, username string) (domain.User, error) {
	var u domain.User
	var roleStr string
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, username, password_hash, role, created_at
		FROM users
		WHERE username = $1
	`, username).Scan(
		&u.ID,
		&u.WorkspaceID,
		&u.Username,
		&u.PasswordHash,
		&roleStr,
		&u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("get user by username: %w", err)
	}
	u.Role = domain.UserRole(roleStr)
	return u, nil
}

func (r *PostgresAuthRepository) SaveRefreshToken(ctx context.Context, token domain.RefreshToken) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, token.TokenHash, token.UserID, token.ExpiresAt)
	if err != nil {
		return fmt.Errorf("save refresh token: %w", err)
	}
	return nil
}

func (r *PostgresAuthRepository) RotateRefreshToken(ctx context.Context, oldHash string, newToken domain.RefreshToken, now time.Time) (domain.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, fmt.Errorf("begin refresh tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID string
	var expiresAt time.Time
	err = tx.QueryRow(ctx, `
		DELETE FROM refresh_tokens
		WHERE token_hash = $1
		RETURNING user_id::text, expires_at
	`, oldHash).Scan(&userID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrInvalidRefreshToken
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("delete old refresh token: %w", err)
	}

	if !expiresAt.After(now) {
		_ = tx.Commit(ctx)
		return domain.User{}, domain.ErrInvalidRefreshToken
	}

	var u domain.User
	var roleStr string
	err = tx.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, username, password_hash, role, created_at
		FROM users
		WHERE id = $1
	`, userID).Scan(
		&u.ID,
		&u.WorkspaceID,
		&u.Username,
		&u.PasswordHash,
		&roleStr,
		&u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrInvalidRefreshToken
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("load refresh user: %w", err)
	}
	u.Role = domain.UserRole(roleStr)

	_, err = tx.Exec(ctx, `
		INSERT INTO refresh_tokens (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, newToken.TokenHash, u.ID, newToken.ExpiresAt)
	if err != nil {
		return domain.User{}, fmt.Errorf("insert rotated refresh token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, fmt.Errorf("commit refresh tx: %w", err)
	}
	return u, nil
}

func (r *PostgresAuthRepository) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete refresh token: %w", err)
	}
	return nil
}
