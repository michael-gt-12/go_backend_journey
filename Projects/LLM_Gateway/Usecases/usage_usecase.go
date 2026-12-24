package usecases

import (
	"context"
	"fmt"
	"time"

	domain "llmgateway/Domain"
)

type usageUsecase struct {
	repo domain.UsageRepository
}

// NewUsageUsecase constructs a domain.UsageUsecase.
func NewUsageUsecase(repo domain.UsageRepository) domain.UsageUsecase {
	return &usageUsecase{repo: repo}
}

func (u *usageUsecase) GetTenantUsage(ctx context.Context, tenantID string, from, to time.Time) ([]domain.ModelUsageSummary, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("%w: 'to' must not be before 'from'", domain.ErrInvalidInput)
	}
	return u.repo.GetTenantUsage(ctx, tenantID, from, to)
}

func (u *usageUsecase) GetAdminUsage(ctx context.Context, from, to time.Time) ([]domain.AdminUsageSummary, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("%w: 'to' must not be before 'from'", domain.ErrInvalidInput)
	}
	return u.repo.GetAdminUsage(ctx, from, to)
}
