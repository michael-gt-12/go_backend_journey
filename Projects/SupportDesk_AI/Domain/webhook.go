package domain

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

var (
	// ErrInvalidWebhookPayload indicates a webhook payload failed validation.
	ErrInvalidWebhookPayload = errors.New("invalid webhook payload")
)

// WebhookTicketInput represents the incoming payload from POST /webhooks/tickets.
type WebhookTicketInput struct {
	EventID       string `json:"event_id"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	CustomerEmail string `json:"customer_email"`
}

// Validate enforces the SRS Section 4.2 payload limits.
func (w WebhookTicketInput) Validate() error {
	eventID := strings.TrimSpace(w.EventID)
	if n := len([]rune(eventID)); n < 1 || n > 100 {
		return fmt.Errorf("%w: event_id length must be 1-100 characters, got %d", ErrInvalidWebhookPayload, n)
	}

	subject := strings.TrimSpace(w.Subject)
	if n := len([]rune(subject)); n < 1 || n > 200 {
		return fmt.Errorf("%w: subject length must be 1-200 characters, got %d", ErrInvalidWebhookPayload, n)
	}

	body := strings.TrimSpace(w.Body)
	if n := len([]rune(body)); n < 1 || n > 10000 {
		return fmt.Errorf("%w: body length must be 1-10000 characters, got %d", ErrInvalidWebhookPayload, n)
	}

	email := strings.TrimSpace(w.CustomerEmail)
	if email == "" {
		return fmt.Errorf("%w: customer_email is required", ErrInvalidWebhookPayload)
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || !strings.Contains(parsed.Address, "@") {
		return fmt.Errorf("%w: customer_email must be a valid email address", ErrInvalidWebhookPayload)
	}

	return nil
}

// WebhookIngestResult reports the ticket created or matched by an idempotent webhook.
type WebhookIngestResult struct {
	TicketID string
	Replay   bool
}

// TicketRepository defines persistence operations for tickets, webhook events, and triage results.
type TicketRepository interface {
	IngestWebhookTicket(ctx context.Context, input WebhookTicketInput) (WebhookIngestResult, error)
	ClaimNextTicket(ctx context.Context) (*Ticket, error)
	SaveTriageSuccess(ctx context.Context, ticketID string, result TriageResult) error
	MarkTicketNeedsHuman(ctx context.Context, ticketID string) error
	RequeueTicketForRetry(ctx context.Context, ticketID string, decrementAttempt bool) error
	RecoverStuckTickets(ctx context.Context, staleAfter time.Duration) (int64, error)
}

