package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// TicketStatus represents the lifecycle state of a support ticket.
type TicketStatus string

const (
	StatusReceived   TicketStatus = "received"
	StatusProcessing TicketStatus = "processing"
	StatusTriaged    TicketStatus = "triaged"
	StatusNeedsHuman TicketStatus = "needs_human"
	StatusReviewed   TicketStatus = "reviewed"
)

// Category represents the allowed triage categories.
type Category string

const (
	CategoryBilling        Category = "billing"
	CategoryTechnical      Category = "technical"
	CategoryAccount        Category = "account"
	CategoryFeatureRequest Category = "feature_request"
	CategoryOther          Category = "other"
)

// Priority represents the allowed triage priority levels.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// Ticket represents a customer-support ticket received via webhook.
type Ticket struct {
	ID            string
	Subject       string
	Body          string
	CustomerEmail string
	Status        TicketStatus
	Attempts      int
	ClaimedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TriageOutput represents the structured JSON output expected from the LLM.
type TriageOutput struct {
	Category       Category `json:"category"`
	Priority       Priority `json:"priority"`
	Summary        string   `json:"summary"`
	SuggestedReply string   `json:"suggested_reply"`
	Confidence     float64  `json:"confidence"`
}

// TriageResult represents a persisted triage record and optional agent review.
type TriageResult struct {
	ID             string     `json:"id"`
	TicketID       string     `json:"ticket_id"`
	Category       *Category  `json:"category,omitempty"`
	Priority       *Priority  `json:"priority,omitempty"`
	Summary        *string    `json:"summary,omitempty"`
	SuggestedReply *string    `json:"suggested_reply,omitempty"`
	Confidence     *float64   `json:"confidence,omitempty"`
	PromptVersion  *string    `json:"prompt_version,omitempty"`
	Model          *string    `json:"model,omitempty"`
	LatencyMS      *int       `json:"latency_ms,omitempty"`
	FinalCategory  *Category  `json:"final_category,omitempty"`
	FinalPriority  *Priority  `json:"final_priority,omitempty"`
	FinalReply     *string    `json:"final_reply,omitempty"`
	ReviewAction   *string    `json:"review_action,omitempty"`
	ReviewedBy     *string    `json:"reviewed_by,omitempty"`
	ReviewedAt     *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

var (
	ErrInvalidTriageOutput = errors.New("invalid triage output")
)

var validCategories = map[Category]bool{
	CategoryBilling:        true,
	CategoryTechnical:      true,
	CategoryAccount:        true,
	CategoryFeatureRequest: true,
	CategoryOther:          true,
}

var validPriorities = map[Priority]bool{
	PriorityLow:    true,
	PriorityMedium: true,
	PriorityHigh:   true,
	PriorityUrgent: true,
}

// Validate enforces the SRS Section 4.4 rules on TriageOutput.
func (o TriageOutput) Validate() error {
	if !validCategories[o.Category] {
		return fmt.Errorf("%w: invalid category %q", ErrInvalidTriageOutput, o.Category)
	}
	if !validPriorities[o.Priority] {
		return fmt.Errorf("%w: invalid priority %q", ErrInvalidTriageOutput, o.Priority)
	}
	summaryLen := len([]rune(strings.TrimSpace(o.Summary)))
	if summaryLen < 1 || summaryLen > 200 {
		return fmt.Errorf("%w: summary length must be 1-200 characters, got %d", ErrInvalidTriageOutput, summaryLen)
	}
	replyLen := len([]rune(strings.TrimSpace(o.SuggestedReply)))
	if replyLen < 1 || replyLen > 1500 {
		return fmt.Errorf("%w: suggested_reply length must be 1-1500 characters, got %d", ErrInvalidTriageOutput, replyLen)
	}
	if o.Confidence < 0 || o.Confidence > 1 {
		return fmt.Errorf("%w: confidence must be between 0 and 1, got %v", ErrInvalidTriageOutput, o.Confidence)
	}
	return nil
}

