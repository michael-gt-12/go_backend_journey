package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
	usecases "supportdesk_ai/Usecases"
)

type stubTicketRepo struct {
	events  map[string]string
	tickets int
}

func newStubTicketRepo() *stubTicketRepo {
	return &stubTicketRepo{events: make(map[string]string)}
}

func (r *stubTicketRepo) IngestWebhookTicket(_ context.Context, input domain.WebhookTicketInput) (domain.WebhookIngestResult, error) {
	if existing, ok := r.events[input.EventID]; ok {
		return domain.WebhookIngestResult{TicketID: existing, Replay: true}, nil
	}
	r.tickets++
	id := "tkt_" + strconv.Itoa(r.tickets)
	r.events[input.EventID] = id
	return domain.WebhookIngestResult{TicketID: id, Replay: false}, nil
}

func (r *stubTicketRepo) ClaimNextTicket(_ context.Context) (*domain.Ticket, error) {
	return nil, nil
}

func (r *stubTicketRepo) SaveTriageSuccess(_ context.Context, _ string, _ domain.TriageResult) error {
	return nil
}

func (r *stubTicketRepo) MarkTicketNeedsHuman(_ context.Context, _ string) error {
	return nil
}

func (r *stubTicketRepo) RequeueTicketForRetry(_ context.Context, _ string, _ bool) error {
	return nil
}

func (r *stubTicketRepo) RecoverStuckTickets(_ context.Context, _ time.Duration) (int64, error) {
	return 0, nil
}

func setupWebhookTestRouter(secret string, fixedNow time.Time) (*gin.Engine, *stubTicketRepo) {
	gin.SetMode(gin.TestMode)
	repo := newStubTicketRepo()
	uc := usecases.NewWebhookUsecase(repo, 2*time.Second)
	ctrl := NewWebhookController(uc, secret)
	ctrl.now = func() time.Time { return fixedNow }

	r := gin.New()
	r.POST("/webhooks/tickets", ctrl.HandleTicketWebhook)
	return r, repo
}

func TestWebhookController_SignedAndReplay(t *testing.T) {
	secret := "super-secret"
	now := time.Unix(1700000000, 0)
	r, repo := setupWebhookTestRouter(secret, now)

	body := []byte(`{"event_id":"evt_1001","subject":"Charged twice","body":"Two payments on my card","customer_email":"cust@example.com"}`)
	ts := strconv.FormatInt(now.Unix(), 10)
	sig := infrastructure.ComputeWebhookSignature(secret, ts, body)

	// First request -> 202 Accepted
	req := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(body))
	req.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
	req.Header.Set(infrastructure.HeaderWebhookSignature, sig)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusAccepted, w.Code)
	var firstResp map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &firstResp))
	require.Equal(t, "tkt_1", firstResp["ticket_id"])
	require.Equal(t, 1, repo.tickets)

	// Replay -> 200 OK with same ticket_id, no new ticket created
	req2 := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(body))
	req2.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
	req2.Header.Set(infrastructure.HeaderWebhookSignature, sig)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)

	require.Equal(t, http.StatusOK, w2.Code)
	var replayResp map[string]string
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &replayResp))
	require.Equal(t, "tkt_1", replayResp["ticket_id"])
	require.Equal(t, 1, repo.tickets)
}

func TestWebhookController_SecurityAndValidation(t *testing.T) {
	secret := "super-secret"
	now := time.Unix(1700000000, 0)
	r, repo := setupWebhookTestRouter(secret, now)

	validBody := []byte(`{"event_id":"evt_2","subject":"Help","body":"Issue","customer_email":"cust@example.com"}`)
	ts := strconv.FormatInt(now.Unix(), 10)
	validSig := infrastructure.ComputeWebhookSignature(secret, ts, validBody)

	t.Run("bad signature returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(validBody))
		req.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
		req.Header.Set(infrastructure.HeaderWebhookSignature, "badhex")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("tampered body returns 401", func(t *testing.T) {
		tampered := []byte(`{"event_id":"evt_2","subject":"Tampered","body":"Issue","customer_email":"cust@example.com"}`)
		req := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(tampered))
		req.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
		req.Header.Set(infrastructure.HeaderWebhookSignature, validSig)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("stale timestamp returns 401", func(t *testing.T) {
		staleTS := strconv.FormatInt(now.Add(-6*time.Minute).Unix(), 10)
		staleSig := infrastructure.ComputeWebhookSignature(secret, staleTS, validBody)
		req := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(validBody))
		req.Header.Set(infrastructure.HeaderWebhookTimestamp, staleTS)
		req.Header.Set(infrastructure.HeaderWebhookSignature, staleSig)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid payload returns 400", func(t *testing.T) {
		badPayload := []byte(`{"event_id":"evt_3","subject":"","body":"Issue","customer_email":"not-an-email"}`)
		sig := infrastructure.ComputeWebhookSignature(secret, ts, badPayload)
		req := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(badPayload))
		req.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
		req.Header.Set(infrastructure.HeaderWebhookSignature, sig)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("oversized body returns 413", func(t *testing.T) {
		huge := []byte(strings.Repeat("a", MaxWebhookBodyBytes+1))
		req := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(huge))
		req.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
		req.Header.Set(infrastructure.HeaderWebhookSignature, validSig)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	})

	require.Equal(t, 0, repo.tickets)
}

