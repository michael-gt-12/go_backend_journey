package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrTicketNotFound      = errors.New("ticket not found")
	ErrTicketNotReviewable = errors.New("ticket cannot be reviewed in its current status")
	ErrInvalidReviewInput  = errors.New("invalid review input")
)

const (
	ReviewActionAccept = "accept"
	ReviewActionEdit   = "edit"
)

// TicketFilter specifies filtering and pagination for GET /tickets (FR-22).
type TicketFilter struct {
	Status   *TicketStatus
	Category *Category
	Priority *Priority
	Page     int
	Limit    int
}

// TicketWithTriage pairs a Ticket with its latest TriageResult (if any).
type TicketWithTriage struct {
	ID            string        `json:"id"`
	Subject       string        `json:"subject"`
	Body          string        `json:"body"`
	CustomerEmail string        `json:"customer_email"`
	Status        TicketStatus  `json:"status"`
	Attempts      int           `json:"attempts"`
	ClaimedAt     *time.Time    `json:"claimed_at,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
	Triage        *TriageResult `json:"triage,omitempty"`
}

// ReviewTicketInput represents an agent's accept/edit review action (FR-25 to FR-27).
type ReviewTicketInput struct {
	Action   string    `json:"action"`
	Category *Category `json:"category,omitempty"`
	Priority *Priority `json:"priority,omitempty"`
	Reply    *string   `json:"reply,omitempty"`
}

// IsValidTicketStatus reports whether s is one of the 5 allowed ticket statuses.
func IsValidTicketStatus(s TicketStatus) bool {
	switch s {
	case StatusReceived, StatusProcessing, StatusTriaged, StatusNeedsHuman, StatusReviewed:
		return true
	default:
		return false
	}
}

// IsValidCategory reports whether c is an allowed triage category.
func IsValidCategory(c Category) bool {
	return validCategories[c]
}

// IsValidPriority reports whether p is an allowed triage priority.
func IsValidPriority(p Priority) bool {
	return validPriorities[p]
}

// Validate checks basic structural validity of ReviewTicketInput.
func (r ReviewTicketInput) Validate() error {
	action := strings.TrimSpace(r.Action)
	if action != ReviewActionAccept && action != ReviewActionEdit {
		return ErrInvalidReviewInput
	}
	if r.Category != nil && !IsValidCategory(*r.Category) {
		return ErrInvalidReviewInput
	}
	if r.Priority != nil && !IsValidPriority(*r.Priority) {
		return ErrInvalidReviewInput
	}
	if r.Reply != nil {
		n := len([]rune(strings.TrimSpace(*r.Reply)))
		if n < 1 || n > 1500 {
			return ErrInvalidReviewInput
		}
	}
	return nil
}

// ReviewRepository defines persistence operations for listing, reading, and reviewing tickets.
type ReviewRepository interface {
	ListTickets(ctx context.Context, filter TicketFilter) ([]TicketWithTriage, int64, error)
	GetTicketWithTriage(ctx context.Context, ticketID string) (TicketWithTriage, error)
	ReviewTicket(ctx context.Context, ticketID, reviewerID string, input ReviewTicketInput, reviewedAt time.Time) (TicketWithTriage, error)
}
