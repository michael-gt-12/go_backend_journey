package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
)

type memoryReviewRepo struct {
	tickets map[string]domain.TicketWithTriage
	order   []string
}

func newMemoryReviewRepo(items ...domain.TicketWithTriage) *memoryReviewRepo {
	r := &memoryReviewRepo{
		tickets: make(map[string]domain.TicketWithTriage, len(items)),
	}
	for _, item := range items {
		r.tickets[item.ID] = item
		r.order = append(r.order, item.ID)
	}
	return r
}

func (r *memoryReviewRepo) ListTickets(_ context.Context, filter domain.TicketFilter) ([]domain.TicketWithTriage, int64, error) {
	var matched []domain.TicketWithTriage
	for _, id := range r.order {
		item := r.tickets[id]
		if filter.Status != nil && item.Status != *filter.Status {
			continue
		}
		if filter.Category != nil {
			if item.Triage == nil || item.Triage.Category == nil || *item.Triage.Category != *filter.Category {
				continue
			}
		}
		if filter.Priority != nil {
			if item.Triage == nil || item.Triage.Priority == nil || *item.Triage.Priority != *filter.Priority {
				continue
			}
		}
		matched = append(matched, item)
	}
	total := int64(len(matched))
	start := (filter.Page - 1) * filter.Limit
	if start >= len(matched) {
		return []domain.TicketWithTriage{}, total, nil
	}
	end := start + filter.Limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *memoryReviewRepo) GetTicketWithTriage(_ context.Context, ticketID string) (domain.TicketWithTriage, error) {
	item, ok := r.tickets[ticketID]
	if !ok {
		return domain.TicketWithTriage{}, domain.ErrTicketNotFound
	}
	return item, nil
}

func (r *memoryReviewRepo) ReviewTicket(_ context.Context, ticketID, reviewerID string, input domain.ReviewTicketInput, reviewedAt time.Time) (domain.TicketWithTriage, error) {
	item, ok := r.tickets[ticketID]
	if !ok {
		return domain.TicketWithTriage{}, domain.ErrTicketNotFound
	}
	if item.Status == domain.StatusReceived || item.Status == domain.StatusProcessing {
		return domain.TicketWithTriage{}, domain.ErrTicketNotReviewable
	}
	if item.Status == domain.StatusNeedsHuman {
		if input.Action != domain.ReviewActionEdit || input.Category == nil || input.Priority == nil || input.Reply == nil {
			return domain.TicketWithTriage{}, domain.ErrInvalidReviewInput
		}
		res := &domain.TriageResult{
			ID:            "tr_human",
			TicketID:      ticketID,
			FinalCategory: input.Category,
			FinalPriority: input.Priority,
			FinalReply:    input.Reply,
			ReviewAction:  &input.Action,
			ReviewedBy:    &reviewerID,
			ReviewedAt:    &reviewedAt,
		}
		item.Triage = res
		item.Status = domain.StatusReviewed
		r.tickets[ticketID] = item
		return item, nil
	}

	res := *item.Triage
	if input.Action == domain.ReviewActionAccept {
		res.FinalCategory = res.Category
		res.FinalPriority = res.Priority
		res.FinalReply = res.SuggestedReply
	} else {
		if input.Category != nil {
			res.FinalCategory = input.Category
		} else {
			res.FinalCategory = res.Category
		}
		if input.Priority != nil {
			res.FinalPriority = input.Priority
		} else {
			res.FinalPriority = res.Priority
		}
		if input.Reply != nil {
			res.FinalReply = input.Reply
		} else {
			res.FinalReply = res.SuggestedReply
		}
	}
	res.ReviewAction = &input.Action
	res.ReviewedBy = &reviewerID
	res.ReviewedAt = &reviewedAt
	item.Triage = &res
	item.Status = domain.StatusReviewed
	r.tickets[ticketID] = item
	return item, nil
}

func TestReviewUsecase_ListAndFilter(t *testing.T) {
	catBill := domain.CategoryBilling
	catTech := domain.CategoryTechnical
	prioHigh := domain.PriorityHigh
	prioUrg := domain.PriorityUrgent
	sum := "Summary"
	rep := "Reply"

	repo := newMemoryReviewRepo(
		domain.TicketWithTriage{
			ID: "t1", Subject: "Bill", Status: domain.StatusTriaged,
			Triage: &domain.TriageResult{Category: &catBill, Priority: &prioHigh, Summary: &sum, SuggestedReply: &rep},
		},
		domain.TicketWithTriage{
			ID: "t2", Subject: "Tech", Status: domain.StatusTriaged,
			Triage: &domain.TriageResult{Category: &catTech, Priority: &prioUrg, Summary: &sum, SuggestedReply: &rep},
		},
	)
	uc := NewReviewUsecase(repo, 2*time.Second)

	items, total, err := uc.ListTickets(context.Background(), domain.TicketFilter{
		Category: &catTech,
		Page:     1,
		Limit:    10,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "t2", items[0].ID)

	_, _, err = uc.ListTickets(context.Background(), domain.TicketFilter{Page: 1, Limit: 101})
	require.ErrorIs(t, err, domain.ErrInvalidReviewInput)
}

func TestReviewUsecase_ReviewRules(t *testing.T) {
	catBill := domain.CategoryBilling
	catTech := domain.CategoryTechnical
	prioHigh := domain.PriorityHigh
	prioUrg := domain.PriorityUrgent
	sum := "Original summary"
	origReply := "Original reply"
	editedReply := "Updated reply"

	repo := newMemoryReviewRepo(
		domain.TicketWithTriage{ID: "t_rec", Status: domain.StatusReceived},
		domain.TicketWithTriage{ID: "t_nh", Status: domain.StatusNeedsHuman},
		domain.TicketWithTriage{
			ID: "t_tri", Status: domain.StatusTriaged,
			Triage: &domain.TriageResult{
				ID: "tr1", TicketID: "t_tri",
				Category: &catBill, Priority: &prioHigh,
				Summary: &sum, SuggestedReply: &origReply,
			},
		},
	)
	uc := NewReviewUsecase(repo, 2*time.Second)
	ctx := context.Background()

	// Reviewing received ticket -> 409 ErrTicketNotReviewable (FR-27).
	_, err := uc.ReviewTicket(ctx, "t_rec", "agent_1", domain.ReviewTicketInput{Action: domain.ReviewActionAccept})
	require.ErrorIs(t, err, domain.ErrTicketNotReviewable)

	// Reviewing needs_human with accept -> 400 ErrInvalidReviewInput (FR-27).
	_, err = uc.ReviewTicket(ctx, "t_nh", "agent_1", domain.ReviewTicketInput{Action: domain.ReviewActionAccept})
	require.ErrorIs(t, err, domain.ErrInvalidReviewInput)

	// Reviewing needs_human with edit + all fields -> succeeds.
	nhRes, err := uc.ReviewTicket(ctx, "t_nh", "agent_1", domain.ReviewTicketInput{
		Action:   domain.ReviewActionEdit,
		Category: &catTech,
		Priority: &prioUrg,
		Reply:    &editedReply,
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusReviewed, nhRes.Status)
	require.Equal(t, catTech, *nhRes.Triage.FinalCategory)

	// Reviewing triaged ticket with edit preserves original model output (FR-26).
	triRes, err := uc.ReviewTicket(ctx, "t_tri", "agent_1", domain.ReviewTicketInput{
		Action:   domain.ReviewActionEdit,
		Category: &catTech,
		Priority: &prioUrg,
		Reply:    &editedReply,
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusReviewed, triRes.Status)
	require.Equal(t, catBill, *triRes.Triage.Category)
	require.Equal(t, origReply, *triRes.Triage.SuggestedReply)
	require.Equal(t, catTech, *triRes.Triage.FinalCategory)
	require.Equal(t, editedReply, *triRes.Triage.FinalReply)
}
