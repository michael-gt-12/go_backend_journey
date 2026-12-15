package usecases

import (
	"context"
	"fmt"
	"strings"
	"time"

	domain "supportdesk_ai/Domain"
)

// ReviewUsecase handles listing, reading, and reviewing support tickets.
type ReviewUsecase interface {
	ListTickets(ctx context.Context, filter domain.TicketFilter) ([]domain.TicketWithTriage, int64, error)
	GetTicket(ctx context.Context, ticketID string) (domain.TicketWithTriage, error)
	ReviewTicket(ctx context.Context, ticketID, reviewerID string, input domain.ReviewTicketInput) (domain.TicketWithTriage, error)
}

type reviewUsecase struct {
	repo      domain.ReviewRepository
	dbTimeout time.Duration
	now       func() time.Time
}

// NewReviewUsecase creates a ReviewUsecase.
func NewReviewUsecase(repo domain.ReviewRepository, dbTimeout time.Duration) ReviewUsecase {
	if dbTimeout <= 0 {
		dbTimeout = 5 * time.Second
	}
	return &reviewUsecase{
		repo:      repo,
		dbTimeout: dbTimeout,
		now:       time.Now,
	}
}

func (u *reviewUsecase) ListTickets(ctx context.Context, filter domain.TicketFilter) ([]domain.TicketWithTriage, int64, error) {
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.Limit == 0 {
		filter.Limit = 10
	}
	if filter.Page < 1 || filter.Limit < 1 || filter.Limit > 100 {
		return nil, 0, fmt.Errorf("%w: invalid pagination parameters", domain.ErrInvalidReviewInput)
	}
	if filter.Status != nil && !domain.IsValidTicketStatus(*filter.Status) {
		return nil, 0, fmt.Errorf("%w: invalid status filter", domain.ErrInvalidReviewInput)
	}
	if filter.Category != nil && !domain.IsValidCategory(*filter.Category) {
		return nil, 0, fmt.Errorf("%w: invalid category filter", domain.ErrInvalidReviewInput)
	}
	if filter.Priority != nil && !domain.IsValidPriority(*filter.Priority) {
		return nil, 0, fmt.Errorf("%w: invalid priority filter", domain.ErrInvalidReviewInput)
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	items, total, err := u.repo.ListTickets(dbCtx, filter)
	if err != nil {
		return nil, 0, err
	}
	if items == nil {
		items = []domain.TicketWithTriage{}
	}
	return items, total, nil
}

func (u *reviewUsecase) GetTicket(ctx context.Context, ticketID string) (domain.TicketWithTriage, error) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return domain.TicketWithTriage{}, domain.ErrTicketNotFound
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	return u.repo.GetTicketWithTriage(dbCtx, ticketID)
}

func (u *reviewUsecase) ReviewTicket(ctx context.Context, ticketID, reviewerID string, input domain.ReviewTicketInput) (domain.TicketWithTriage, error) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return domain.TicketWithTriage{}, domain.ErrTicketNotFound
	}
	input.Action = strings.TrimSpace(input.Action)
	if input.Reply != nil {
		trimmed := strings.TrimSpace(*input.Reply)
		input.Reply = &trimmed
	}
	if err := input.Validate(); err != nil {
		return domain.TicketWithTriage{}, err
	}

	dbCtx, cancel := context.WithTimeout(ctx, u.dbTimeout)
	defer cancel()

	return u.repo.ReviewTicket(dbCtx, ticketID, reviewerID, input, u.now())
}
