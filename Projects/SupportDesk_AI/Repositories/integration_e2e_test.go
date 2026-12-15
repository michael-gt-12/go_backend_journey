package repositories_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"supportdesk_ai/Delivery/controllers"
	"supportdesk_ai/Delivery/routers"
	"supportdesk_ai/Delivery/workers"
	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
	repositories "supportdesk_ai/Repositories"
	usecases "supportdesk_ai/Usecases"
)

func TestEndToEnd_WebhookWorkerAndReview_WithFakeClient(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping end-to-end Postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx))

	cleanup := func() {
		_, _ = pool.Exec(context.Background(), "TRUNCATE TABLE triage_results, webhook_events, tickets, refresh_tokens, users RESTART IDENTITY CASCADE")
	}
	cleanup()
	t.Cleanup(func() {
		cleanup()
		pool.Close()
	})

	const webhookSecret = "e2e-webhook-secret"
	tokenSvc, err := infrastructure.NewJWTService("e2e-jwt-secret", 15*time.Minute)
	require.NoError(t, err)

	ticketRepo := repositories.NewPostgresTicketRepository(pool)
	authRepo := repositories.NewPostgresAuthRepository(pool)

	webhookUC := usecases.NewWebhookUsecase(ticketRepo, 5*time.Second)
	triageUC := usecases.NewTriageUsecase(infrastructure.NewFakeClient(), 5*time.Second)
	authUC := usecases.NewAuthUsecase(authRepo, infrastructure.NewBcryptHasher(), tokenSvc, 24*time.Hour, 5*time.Second)
	reviewUC := usecases.NewReviewUsecase(ticketRepo, 5*time.Second)

	gin.SetMode(gin.TestMode)
	r := routers.SetupRouter(
		pool,
		controllers.NewWebhookController(webhookUC, webhookSecret),
		controllers.NewAuthController(authUC, tokenSvc),
		controllers.NewReviewController(reviewUC),
		tokenSvc,
	)

	workerPool := workers.NewTriageWorkerPool(ticketRepo, triageUC, workers.TriageWorkerConfig{
		WorkerCount:      1,
		PollInterval:     20 * time.Millisecond,
		RecoveryInterval: time.Minute,
	})
	workerPool.Start(ctx)
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutCancel()
		_ = workerPool.StopAndWait(shutCtx)
	}()

	// 1. Register first user (admin) and login.
	wReg := httptest.NewRecorder()
	r.ServeHTTP(wReg, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"e2e_admin","password":"password123"}`)))
	require.Equal(t, http.StatusCreated, wReg.Code)

	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(`{"username":"e2e_admin","password":"password123"}`)))
	require.Equal(t, http.StatusOK, wLogin.Code)
	var tokens domain.AuthTokens
	require.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &tokens))

	// 2. Send signed webhook -> 202 Accepted.
	rawBody := []byte(`{"event_id":"evt_e2e_fake_1","subject":"Charged twice","body":"Please refund duplicate charge.","customer_email":"cust@example.com"}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := infrastructure.ComputeWebhookSignature(webhookSecret, ts, rawBody)

	reqHook := httptest.NewRequest(http.MethodPost, "/webhooks/tickets", bytes.NewReader(rawBody))
	reqHook.Header.Set(infrastructure.HeaderWebhookTimestamp, ts)
	reqHook.Header.Set(infrastructure.HeaderWebhookSignature, sig)
	wHook := httptest.NewRecorder()
	r.ServeHTTP(wHook, reqHook)
	require.Equal(t, http.StatusAccepted, wHook.Code)

	var hookResp map[string]string
	require.NoError(t, json.Unmarshal(wHook.Body.Bytes(), &hookResp))
	ticketID := hookResp["ticket_id"]
	require.NotEmpty(t, ticketID)

	// 3. Wait for worker pool (FakeClient) to triage the ticket.
	require.Eventually(t, func() bool {
		reqGet := httptest.NewRequest(http.MethodGet, "/tickets/"+ticketID, nil)
		reqGet.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
		wGet := httptest.NewRecorder()
		r.ServeHTTP(wGet, reqGet)
		if wGet.Code != http.StatusOK {
			return false
		}
		var item domain.TicketWithTriage
		if err := json.Unmarshal(wGet.Body.Bytes(), &item); err != nil {
			return false
		}
		return item.Status == domain.StatusTriaged && item.Triage != nil
	}, 5*time.Second, 25*time.Millisecond)

	// 4. Review with edit and verify original model output is preserved (FR-25, FR-26).
	reqPatch := httptest.NewRequest(http.MethodPatch, "/tickets/"+ticketID, bytes.NewBufferString(`{"action":"edit","category":"billing","priority":"urgent","reply":"Escalated refund."}`))
	reqPatch.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	wPatch := httptest.NewRecorder()
	r.ServeHTTP(wPatch, reqPatch)
	require.Equal(t, http.StatusOK, wPatch.Code)

	var reviewed domain.TicketWithTriage
	require.NoError(t, json.Unmarshal(wPatch.Body.Bytes(), &reviewed))
	require.Equal(t, domain.StatusReviewed, reviewed.Status)
	require.NotNil(t, reviewed.Triage)
	require.Equal(t, domain.PriorityHigh, *reviewed.Triage.Priority)       // original FakeClient output preserved
	require.Equal(t, domain.PriorityUrgent, *reviewed.Triage.FinalPriority) // agent edit stored separately
	require.Equal(t, "Escalated refund.", *reviewed.Triage.FinalReply)
}
