package usecases

import (
	"context"
	"strings"
	"time"

	domain "supportdesk_ai/Domain"
)

// WebhookUsecase handles idempotent ticket ingestion from signed webhooks.
type WebhookUsecase interface {
	IngestTicket(ctx context.Context, input domain.WebhookTicketInput) (domain.WebhookIngestResult, error)
}

type webhookUsecase struct {
	repo    domain.TicketRepository
	timeout time.Duration
}

// NewWebhookUsecase creates a WebhookUsecase backed by the given TicketRepository.
func NewWebhookUsecase(repo domain.TicketRepository, timeout time.Duration) WebhookUsecase {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &webhookUsecase{
		repo:    repo,
		timeout: timeout,
	}
}

func (u *webhookUsecase) IngestTicket(ctx context.Context, input domain.WebhookTicketInput) (domain.WebhookIngestResult, error) {
	normalized := domain.WebhookTicketInput{
		EventID:       strings.TrimSpace(input.EventID),
		Subject:       strings.TrimSpace(input.Subject),
		Body:          strings.TrimSpace(input.Body),
		CustomerEmail: strings.TrimSpace(input.CustomerEmail),
	}
	if err := normalized.Validate(); err != nil {
		return domain.WebhookIngestResult{}, err
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.timeout)
	defer cancel()

	return u.repo.IngestWebhookTicket(dbCtx, normalized)
}

