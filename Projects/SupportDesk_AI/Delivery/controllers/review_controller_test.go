package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"supportdesk_ai/Delivery/middleware"
	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
	usecases "supportdesk_ai/Usecases"
)

type stubReviewRepo struct {
	items map[string]domain.TicketWithTriage
	order []string
}

func (r *stubReviewRepo) ListTickets(_ context.Context, filter domain.TicketFilter) ([]domain.TicketWithTriage, int64, error) {
	var out []domain.TicketWithTriage
	for _, id := range r.order {
		it := r.items[id]
		if filter.Status != nil && it.Status != *filter.Status {
			continue
		}
		if filter.Category != nil && (it.Triage == nil || it.Triage.Category == nil || *it.Triage.Category != *filter.Category) {
			continue
		}
		if filter.Priority != nil && (it.Triage == nil || it.Triage.Priority == nil || *it.Triage.Priority != *filter.Priority) {
			continue
		}
		out = append(out, it)
	}
	return out, int64(len(out)), nil
}

func (r *stubReviewRepo) GetTicketWithTriage(_ context.Context, ticketID string) (domain.TicketWithTriage, error) {
	it, ok := r.items[ticketID]
	if !ok {
		return domain.TicketWithTriage{}, domain.ErrTicketNotFound
	}
	return it, nil
}

func (r *stubReviewRepo) ReviewTicket(_ context.Context, ticketID, reviewerID string, input domain.ReviewTicketInput, reviewedAt time.Time) (domain.TicketWithTriage, error) {
	it, ok := r.items[ticketID]
	if !ok {
		return domain.TicketWithTriage{}, domain.ErrTicketNotFound
	}
	if it.Status == domain.StatusReceived || it.Status == domain.StatusProcessing {
		return domain.TicketWithTriage{}, domain.ErrTicketNotReviewable
	}
	res := *it.Triage
	if input.Action == domain.ReviewActionAccept {
		res.FinalCategory = res.Category
		res.FinalPriority = res.Priority
		res.FinalReply = res.SuggestedReply
	} else {
		res.FinalCategory = input.Category
		res.FinalPriority = input.Priority
		res.FinalReply = input.Reply
	}
	res.ReviewAction = &input.Action
	res.ReviewedBy = &reviewerID
	res.ReviewedAt = &reviewedAt
	it.Triage = &res
	it.Status = domain.StatusReviewed
	r.items[ticketID] = it
	return it, nil
}

func TestReviewController_JWTAndEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens, err := infrastructure.NewJWTService("test-jwt-secret", 15*time.Minute)
	require.NoError(t, err)
	jwtToken, _, err := tokens.GenerateAccessToken(domain.User{ID: "usr_agent_1", Username: "agent1", Role: domain.RoleAgent})
	require.NoError(t, err)

	catBill := domain.CategoryBilling
	prioHigh := domain.PriorityHigh
	sum := "Double charge"
	rep := "We will refund."

	repo := &stubReviewRepo{
		order: []string{"t1", "t2"},
		items: map[string]domain.TicketWithTriage{
			"t1": {
				ID: "t1", Subject: "Charged twice", Status: domain.StatusTriaged,
				Triage: &domain.TriageResult{
					ID: "tr1", TicketID: "t1",
					Category: &catBill, Priority: &prioHigh,
					Summary: &sum, SuggestedReply: &rep,
				},
			},
			"t2": {ID: "t2", Subject: "Pending", Status: domain.StatusReceived},
		},
	}

	ctrl := NewReviewController(usecases.NewReviewUsecase(repo, 2*time.Second))
	r := gin.New()
	grp := r.Group("/tickets")
	grp.Use(middleware.JWTAuth(tokens))
	grp.GET("", ctrl.ListTickets)
	grp.GET("/:id", ctrl.GetTicket)
	grp.PATCH("/:id", ctrl.ReviewTicket)

	// Unauthenticated request -> 401 (FR-4).
	wUnauth := httptest.NewRecorder()
	r.ServeHTTP(wUnauth, httptest.NewRequest(http.MethodGet, "/tickets", nil))
	require.Equal(t, http.StatusUnauthorized, wUnauth.Code)

	// Invalid filter -> 400 (FR-22).
	wBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodGet, "/tickets?limit=999", nil)
	reqBad.Header.Set("Authorization", "Bearer "+jwtToken)
	r.ServeHTTP(wBad, reqBad)
	require.Equal(t, http.StatusBadRequest, wBad.Code)

	// List with filter -> 200 + pagination headers (FR-23).
	wList := httptest.NewRecorder()
	reqList := httptest.NewRequest(http.MethodGet, "/tickets?status=triaged&page=1&limit=10", nil)
	reqList.Header.Set("Authorization", "Bearer "+jwtToken)
	r.ServeHTTP(wList, reqList)
	require.Equal(t, http.StatusOK, wList.Code)
	require.Equal(t, "1", wList.Header().Get("X-Total-Count"))
	require.Equal(t, "1", wList.Header().Get("X-Page"))
	require.Equal(t, "10", wList.Header().Get("X-Limit"))

	// Unknown ID -> 404 (FR-24).
	w404 := httptest.NewRecorder()
	req404 := httptest.NewRequest(http.MethodGet, "/tickets/unknown", nil)
	req404.Header.Set("Authorization", "Bearer "+jwtToken)
	r.ServeHTTP(w404, req404)
	require.Equal(t, http.StatusNotFound, w404.Code)

	// Review received ticket -> 409 (FR-27).
	w409 := httptest.NewRecorder()
	req409 := httptest.NewRequest(http.MethodPatch, "/tickets/t2", bytes.NewBufferString(`{"action":"accept"}`))
	req409.Header.Set("Authorization", "Bearer "+jwtToken)
	r.ServeHTTP(w409, req409)
	require.Equal(t, http.StatusConflict, w409.Code)

	// Accept triaged ticket -> 200 (FR-25, FR-26).
	wAccept := httptest.NewRecorder()
	reqAccept := httptest.NewRequest(http.MethodPatch, "/tickets/t1", bytes.NewBufferString(`{"action":"accept"}`))
	reqAccept.Header.Set("Authorization", "Bearer "+jwtToken)
	r.ServeHTTP(wAccept, reqAccept)
	require.Equal(t, http.StatusOK, wAccept.Code)

	var updated domain.TicketWithTriage
	require.NoError(t, json.Unmarshal(wAccept.Body.Bytes(), &updated))
	require.Equal(t, domain.StatusReviewed, updated.Status)
	require.Equal(t, "usr_agent_1", *updated.Triage.ReviewedBy)
	require.Equal(t, catBill, *updated.Triage.FinalCategory)
}
