package usecases

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domain "supportdesk_ai/Domain"
)

// AuthUsecase handles user registration, login, token refresh, and logout.
type AuthUsecase interface {
	Register(ctx context.Context, username, password string, caller *domain.AccessClaims) (domain.User, error)
	Login(ctx context.Context, username, password string) (domain.AuthTokens, error)
	Refresh(ctx context.Context, rawRefreshToken string) (domain.AuthTokens, error)
	Logout(ctx context.Context, rawRefreshToken string) error
}

type authUsecase struct {
	repo       domain.AuthRepository
	hasher     domain.PasswordHasher
	tokens     domain.TokenService
	refreshTTL time.Duration
	dbTimeout  time.Duration
	now        func() time.Time
}

// NewAuthUsecase creates an AuthUsecase.
func NewAuthUsecase(
	repo domain.AuthRepository,
	hasher domain.PasswordHasher,
	tokens domain.TokenService,
	refreshTTL time.Duration,
	dbTimeout time.Duration,
) AuthUsecase {
	if refreshTTL <= 0 {
		refreshTTL = 7 * 24 * time.Hour
	}
	if dbTimeout <= 0 {
		dbTimeout = 5 * time.Second
	}
	return &authUsecase{
		repo:       repo,
		hasher:     hasher,
		tokens:     tokens,
		refreshTTL: refreshTTL,
		dbTimeout:  dbTimeout,
		now:        time.Now,
	}
}

func (u *authUsecase) Register(ctx context.Context, username, password string, caller *domain.AccessClaims) (domain.User, error) {
	username = strings.TrimSpace(username)
	if n := len([]rune(username)); n < 3 || n > 64 {
		return domain.User{}, fmt.Errorf("%w: username must be 3-64 characters", domain.ErrInvalidAuthInput)
	}
	if len(password) < 8 || len(password) > 72 {
		return domain.User{}, fmt.Errorf("%w: password must be 8-72 bytes", domain.ErrInvalidAuthInput)
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	count, err := u.repo.CountUsers(dbCtx)
	if err != nil {
		return domain.User{}, err
	}
	if count > 0 {
		if caller == nil {
			return domain.User{}, domain.ErrUnauthorized
		}
		if caller.Role != domain.RoleAdmin {
			return domain.User{}, domain.ErrForbidden
		}
	}

	hash, err := u.hasher.Hash(password)
	if err != nil {
		return domain.User{}, fmt.Errorf("hash password: %w", err)
	}

	isAdminCaller := caller != nil && caller.Role == domain.RoleAdmin
	return u.repo.RegisterUser(dbCtx, username, hash, isAdminCaller)
}

func (u *authUsecase) Login(ctx context.Context, username, password string) (domain.AuthTokens, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return domain.AuthTokens{}, fmt.Errorf("%w: username and password are required", domain.ErrInvalidAuthInput)
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	user, err := u.repo.GetUserByUsername(dbCtx, username)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return domain.AuthTokens{}, domain.ErrInvalidCredentials
		}
		return domain.AuthTokens{}, err
	}

	if err := u.hasher.Compare(user.PasswordHash, password); err != nil {
		return domain.AuthTokens{}, domain.ErrInvalidCredentials
	}

	return u.issueTokenPair(dbCtx, user)
}

func (u *authUsecase) Refresh(ctx context.Context, rawRefreshToken string) (domain.AuthTokens, error) {
	rawRefreshToken = strings.TrimSpace(rawRefreshToken)
	if rawRefreshToken == "" {
		return domain.AuthTokens{}, fmt.Errorf("%w: refresh_token is required", domain.ErrInvalidAuthInput)
	}

	oldHash := u.tokens.HashRefreshToken(rawRefreshToken)
	newRaw, newHash, err := u.tokens.GenerateRefreshToken()
	if err != nil {
		return domain.AuthTokens{}, err
	}

	now := u.now()
	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	user, err := u.repo.RotateRefreshToken(dbCtx, oldHash, domain.RefreshToken{
		TokenHash: newHash,
		ExpiresAt: now.Add(u.refreshTTL),
	}, now)
	if err != nil {
		return domain.AuthTokens{}, err
	}

	accessToken, expiresIn, err := u.tokens.GenerateAccessToken(user)
	if err != nil {
		return domain.AuthTokens{}, err
	}

	return domain.AuthTokens{
		AccessToken:  accessToken,
		RefreshToken: newRaw,
		ExpiresIn:    expiresIn,
	}, nil
}

func (u *authUsecase) Logout(ctx context.Context, rawRefreshToken string) error {
	rawRefreshToken = strings.TrimSpace(rawRefreshToken)
	if rawRefreshToken == "" {
		return fmt.Errorf("%w: refresh_token is required", domain.ErrInvalidAuthInput)
	}

	hash := u.tokens.HashRefreshToken(rawRefreshToken)
	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	return u.repo.DeleteRefreshToken(dbCtx, hash)
}

func (u *authUsecase) issueTokenPair(ctx context.Context, user domain.User) (domain.AuthTokens, error) {
	accessToken, expiresIn, err := u.tokens.GenerateAccessToken(user)
	if err != nil {
		return domain.AuthTokens{}, err
	}

	rawRefresh, hashRefresh, err := u.tokens.GenerateRefreshToken()
	if err != nil {
		return domain.AuthTokens{}, err
	}

	if err := u.repo.SaveRefreshToken(ctx, domain.RefreshToken{
		TokenHash: hashRefresh,
		UserID:    user.ID,
		ExpiresAt: u.now().Add(u.refreshTTL),
	}); err != nil {
		return domain.AuthTokens{}, err
	}

	return domain.AuthTokens{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresIn:    expiresIn,
	}, nil
}
