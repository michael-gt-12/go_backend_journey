package usecases

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
)

type inMemoryTicketRepo struct {
	events  map[string]string
	tickets map[string]domain.Ticket
	nextID  int
}

func newInMemoryTicketRepo() *inMemoryTicketRepo {
	return &inMemoryTicketRepo{
		events:  make(map[string]string),
		tickets: make(map[string]domain.Ticket),
	}
}

func (r *inMemoryTicketRepo) IngestWebhookTicket(_ context.Context, input domain.WebhookTicketInput) (domain.WebhookIngestResult, error) {
	if existingID, ok := r.events[input.EventID]; ok {
		return domain.WebhookIngestResult{TicketID: existingID, Replay: true}, nil
	}
	r.nextID++
	id := "tkt_" + string(rune('0'+r.nextID))
	r.tickets[id] = domain.Ticket{
		ID:            id,
		Subject:       input.Subject,
		Body:          input.Body,
		CustomerEmail: input.CustomerEmail,
		Status:        domain.StatusReceived,
	}
	r.events[input.EventID] = id
	return domain.WebhookIngestResult{TicketID: id, Replay: false}, nil
}

func (r *inMemoryTicketRepo) ClaimNextTicket(_ context.Context) (*domain.Ticket, error) {
	return nil, nil
}

func (r *inMemoryTicketRepo) SaveTriageSuccess(_ context.Context, _ string, _ domain.TriageResult) error {
	return nil
}

func (r *inMemoryTicketRepo) MarkTicketNeedsHuman(_ context.Context, _ string) error {
	return nil
}

func (r *inMemoryTicketRepo) RequeueTicketForRetry(_ context.Context, _ string, _ bool) error {
	return nil
}

func (r *inMemoryTicketRepo) RecoverStuckTickets(_ context.Context, _ time.Duration) (int64, error) {
	return 0, nil
}

func TestWebhookUsecase_IngestTicket_Idempotency(t *testing.T) {
	repo := newInMemoryTicketRepo()
	uc := NewWebhookUsecase(repo, 2*time.Second)

	input := domain.WebhookTicketInput{
		EventID:       "evt_1001",
		Subject:       "Charged twice",
		Body:          "I see two charges on my statement.",
		CustomerEmail: "customer@example.com",
	}

	first, err := uc.IngestTicket(context.Background(), input)
	require.NoError(t, err)
	require.False(t, first.Replay)
	require.NotEmpty(t, first.TicketID)
	require.Len(t, repo.tickets, 1)

	second, err := uc.IngestTicket(context.Background(), input)
	require.NoError(t, err)
	require.True(t, second.Replay)
	require.Equal(t, first.TicketID, second.TicketID)
	require.Len(t, repo.tickets, 1)
}

func TestWebhookUsecase_IngestTicket_Validation(t *testing.T) {
	repo := newInMemoryTicketRepo()
	uc := NewWebhookUsecase(repo, 2*time.Second)

	tests := []struct {
		name  string
		input domain.WebhookTicketInput
	}{
		{
			name: "missing event_id",
			input: domain.WebhookTicketInput{
				Subject:       "Help",
				Body:          "Need help",
				CustomerEmail: "a@b.com",
			},
		},
		{
			name: "event_id too long",
			input: domain.WebhookTicketInput{
				EventID:       strings.Repeat("a", 101),
				Subject:       "Help",
				Body:          "Need help",
				CustomerEmail: "a@b.com",
			},
		},
		{
			name: "empty subject",
			input: domain.WebhookTicketInput{
				EventID:       "evt_1",
				Subject:       "   ",
				Body:          "Need help",
				CustomerEmail: "a@b.com",
			},
		},
		{
			name: "empty body",
			input: domain.WebhookTicketInput{
				EventID:       "evt_1",
				Subject:       "Help",
				Body:          "",
				CustomerEmail: "a@b.com",
			},
		},
		{
			name: "invalid email",
			input: domain.WebhookTicketInput{
				EventID:       "evt_1",
				Subject:       "Help",
				Body:          "Need help",
				CustomerEmail: "not-an-email",
			},
		},
		{
			name: "display name email rejected",
			input: domain.WebhookTicketInput{
				EventID:       "evt_1",
				Subject:       "Help",
				Body:          "Need help",
				CustomerEmail: "User <user@example.com>",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := uc.IngestTicket(context.Background(), tc.input)
			require.Error(t, err)
			require.True(t, errors.Is(err, domain.ErrInvalidWebhookPayload))
			require.Empty(t, repo.tickets)
		})
	}
}

