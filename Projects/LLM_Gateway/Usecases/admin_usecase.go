package usecases

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	domain "llmgateway/Domain"
)

type adminUsecase struct {
	repo domain.TenantRepository
}

// NewAdminUsecase constructs a domain.AdminUsecase.
func NewAdminUsecase(repo domain.TenantRepository) domain.AdminUsecase {
	return &adminUsecase{repo: repo}
}

func (u *adminUsecase) CreateTenant(ctx context.Context, name string, monthlyTokenQuota int64, cacheTTLSeconds int) (domain.Tenant, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || monthlyTokenQuota < 0 || cacheTTLSeconds < 0 {
		return domain.Tenant{}, fmt.Errorf("%w: valid name, non-negative quota and cache_ttl_seconds are required", domain.ErrInvalidInput)
	}
	return u.repo.CreateTenant(ctx, trimmed, monthlyTokenQuota, cacheTTLSeconds)
}

func (u *adminUsecase) CreateAPIKey(ctx context.Context, tenantID string) (domain.CreatedAPIKey, error) {
	if strings.TrimSpace(tenantID) == "" {
		return domain.CreatedAPIKey{}, domain.ErrNotFound
	}
	if _, err := u.repo.GetTenantByID(ctx, tenantID); err != nil {
		return domain.CreatedAPIKey{}, err
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return domain.CreatedAPIKey{}, fmt.Errorf("generate api key: %w", err)
	}

	rawKey := "gw_" + base64.RawURLEncoding.EncodeToString(rawBytes)
	keyHash := hashAPIKey(rawKey)
	prefix := rawKey[:11]

	stored, err := u.repo.CreateAPIKey(ctx, tenantID, keyHash, prefix)
	if err != nil {
		return domain.CreatedAPIKey{}, err
	}
	return domain.CreatedAPIKey{
		APIKey: stored,
		Key:    rawKey,
	}, nil
}

func (u *adminUsecase) RevokeAPIKey(ctx context.Context, keyID string) error {
	if strings.TrimSpace(keyID) == "" {
		return domain.ErrNotFound
	}
	return u.repo.RevokeAPIKey(ctx, keyID)
}

func (u *adminUsecase) AuthenticateKey(ctx context.Context, rawKey string) (domain.AuthContext, error) {
	if !strings.HasPrefix(rawKey, "gw_") || len(rawKey) < 16 {
		return domain.AuthContext{}, domain.ErrUnauthorized
	}
	return u.repo.LookupActiveKeyByHash(ctx, hashAPIKey(rawKey))
}

func hashAPIKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}
