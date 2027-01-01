package repositories

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"opsagent/Delivery/controllers"
	"opsagent/Delivery/routers"
	domain "opsagent/Domain"
	infrastructure "opsagent/Infrastructure"
	tools "opsagent/Tools"
	usecases "opsagent/Usecases"
)

func TestApprovalAndAuditFlow_Integration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping approval/audit integration test")
	}
	toolsDBURL := os.Getenv("TOOLS_DATABASE_URL")
	if toolsDBURL == "" {
		toolsDBURL = dbURL
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	roPool, err := pgxpool.New(ctx, toolsDBURL)
	require.NoError(t, err)
	defer roPool.Close()

	adminDBURL := os.Getenv("MIGRATE_DATABASE_URL")
	if adminDBURL == "" {
		adminDBURL = dbURL
	}
	adminPool, err := pgxpool.New(ctx, adminDBURL)
	require.NoError(t, err)
	defer adminPool.Close()

	_, err = adminPool.Exec(ctx, "TRUNCATE TABLE refunds, pending_actions, tool_calls, messages, conversations, users RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	opsRepo := NewPostgresOpsRepository(roPool)
	userRepo := NewPostgresUserRepository(pool)
	convRepo := NewPostgresConversationRepository(pool)
	approvalRepo := NewPostgresApprovalRepository(pool)
	auditRepo := NewPostgresAuditRepository(pool)

	reg := tools.NewRegistry()
	reg.MustRegister(tools.NewGetOrderTool(opsRepo))
	reg.MustRegister(tools.NewGetStockTool(opsRepo))
	reg.MustRegister(tools.NewDraftRefundTool(opsRepo))

	fakeLLM := infrastructure.NewFakeClient(
		// Staff run 1: draft_refund on order 1042 -> final answer.
		domain.Response{
			ToolCalls: []domain.ToolCall{{
				ID:   "c1",
				Name: "draft_refund",
				Args: json.RawMessage(`{"order_number":1042,"amount_cents":5000,"reason":"Late delivery"}`),
			}},
		},
		domain.Response{Content: "Drafted a $50.00 refund for order 1042, awaiting manager approval."},
		// Staff run 2: another draft_refund for reject test.
		domain.Response{
			ToolCalls: []domain.ToolCall{{
				ID:   "c2",
				Name: "draft_refund",
				Args: json.RawMessage(`{"order_number":1042,"amount_cents":2000,"reason":"Duplicate request"}`),
			}},
		},
		domain.Response{Content: "Drafted a $20.00 refund, awaiting manager approval."},
		// Manager run 3: self-requested refund for FR-29a test.
		domain.Response{
			ToolCalls: []domain.ToolCall{{
				ID:   "c3",
				Name: "draft_refund",
				Args: json.RawMessage(`{"order_number":1042,"amount_cents":1000,"reason":"Self request"}`),
			}},
		},
		domain.Response{Content: "Drafted your $10.00 refund, awaiting another manager."},
	)

	hasher := infrastructure.NewBcryptHasher(4)
	jwtSvc := infrastructure.NewHS256JWTService("e2e-secret", time.Hour)
	authUC := usecases.NewAuthUsecase(userRepo, hasher, jwtSvc)
	chatUC := usecases.NewAgentUsecase(fakeLLM, reg, convRepo, usecases.AgentConfig{MaxSteps: 6})
	chatUC.SetApprovalAndAudit(approvalRepo, auditRepo)
	approvalUC := usecases.NewApprovalUsecase(approvalRepo, auditRepo)

	gin.SetMode(gin.TestMode)
	r := routers.SetupRouter(routers.RouterDeps{
		JWTService:         jwtSvc,
		AuthController:     controllers.NewAuthController(authUC),
		ChatController:     controllers.NewChatController(chatUC),
		ApprovalController: controllers.NewApprovalController(approvalUC),
	})

	// Register manager (1st user) and staff (2nd user).
	mgrTok := registerAndLogin(t, r, "mgr_e2e", "password123")
	staffTok := registerAndLogin(t, r, "staff_e2e", "password123")

	// 1. Staff drafts refund -> pending_action_id returned, 0 rows in refunds table.
	wDraft := doAuthedJSON(r, http.MethodPost, "/chat", staffTok, `{"message":"Refund $50 on order 1042 for late delivery"}`)
	require.Equal(t, http.StatusOK, wDraft.Code)
	var chat1 domain.ChatResponse
	require.NoError(t, json.Unmarshal(wDraft.Body.Bytes(), &chat1))
	require.NotNil(t, chat1.PendingActionID)
	action1ID := *chat1.PendingActionID

	var refundCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM refunds`).Scan(&refundCount))
	require.Equal(t, 0, refundCount, "refund must NOT execute before manager approval")

	// 2. Staff cannot list or approve -> 403.
	require.Equal(t, http.StatusForbidden, doAuthedJSON(r, http.MethodGet, "/approvals", staffTok, "").Code)
	require.Equal(t, http.StatusForbidden, doAuthedJSON(r, http.MethodPost, "/approvals/"+action1ID+"/approve", staffTok, "").Code)

	// 3. Manager lists pending -> sees action1ID, approves -> 200 and 1 row in refunds.
	wList := doAuthedJSON(r, http.MethodGet, "/approvals?status=pending", mgrTok, "")
	require.Equal(t, http.StatusOK, wList.Code)
	require.Contains(t, wList.Body.String(), action1ID)

	wApprove := doAuthedJSON(r, http.MethodPost, "/approvals/"+action1ID+"/approve", mgrTok, "")
	require.Equal(t, http.StatusOK, wApprove.Code)
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM refunds WHERE action_id = $1`, action1ID).Scan(&refundCount))
	require.Equal(t, 1, refundCount)

	// 4. Second approve or reject returns 409 (FR-28).
	require.Equal(t, http.StatusConflict, doAuthedJSON(r, http.MethodPost, "/approvals/"+action1ID+"/approve", mgrTok, "").Code)
	require.Equal(t, http.StatusConflict, doAuthedJSON(r, http.MethodPost, "/approvals/"+action1ID+"/reject", mgrTok, `{"reason":"too late"}`).Code)

	// 5. Reject flow (FR-29).
	wDraft2 := doAuthedJSON(r, http.MethodPost, "/chat", staffTok, `{"message":"Refund $20 on order 1042"}`)
	require.Equal(t, http.StatusOK, wDraft2.Code)
	var chat2 domain.ChatResponse
	require.NoError(t, json.Unmarshal(wDraft2.Body.Bytes(), &chat2))
	require.NotNil(t, chat2.PendingActionID)

	wReject := doAuthedJSON(r, http.MethodPost, "/approvals/"+*chat2.PendingActionID+"/reject", mgrTok, `{"reason":"duplicate"}`)
	require.Equal(t, http.StatusOK, wReject.Code)
	require.Contains(t, wReject.Body.String(), `"status":"rejected"`)
	require.Contains(t, wReject.Body.String(), `"reject_reason":"duplicate"`)

	// 6. Manager cannot approve their own drafted action -> 403 (FR-29a).
	wSelf := doAuthedJSON(r, http.MethodPost, "/chat", mgrTok, `{"message":"Refund $10 for myself"}`)
	require.Equal(t, http.StatusOK, wSelf.Code)
	var chat3 domain.ChatResponse
	require.NoError(t, json.Unmarshal(wSelf.Body.Bytes(), &chat3))
	require.NotNil(t, chat3.PendingActionID)
	require.Equal(t, http.StatusForbidden, doAuthedJSON(r, http.MethodPost, "/approvals/"+*chat3.PendingActionID+"/approve", mgrTok, "").Code)

	// 7. Audit log tells the whole story per conversation_id (question -> tool_run -> draft -> approve -> execute) and is append-only (FR-30, FR-31, FR-32).
	wConv1Audit := doAuthedJSON(r, http.MethodGet, "/audit?conversation_id="+chat1.ConversationID, mgrTok, "")
	require.Equal(t, http.StatusOK, wConv1Audit.Code)
	var conv1Resp struct {
		Audit []domain.AuditEntry `json:"audit"`
	}
	require.NoError(t, json.Unmarshal(wConv1Audit.Body.Bytes(), &conv1Resp))
	var events1 []string
	for _, e := range conv1Resp.Audit {
		events1 = append(events1, e.Event)
	}
	require.Equal(t, []string{"question_asked", "action_drafted", "tool_run", "action_approved", "action_executed"}, events1)
	require.Contains(t, string(conv1Resp.Audit[0].Details), "Refund $50 on order 1042 for late delivery")
	require.Contains(t, string(conv1Resp.Audit[2].Details), `"order_number":1042`)

	wConv2Audit := doAuthedJSON(r, http.MethodGet, "/audit?conversation_id="+chat2.ConversationID, mgrTok, "")
	require.Equal(t, http.StatusOK, wConv2Audit.Code)
	require.Contains(t, wConv2Audit.Body.String(), "action_rejected")

	_, err = pool.Exec(ctx, `UPDATE audit_log SET event = 'tampered'`)
	require.Error(t, err, "audit_log must reject UPDATE (FR-31)")
	var pgErr *pgconn.PgError
	if os.Getenv("MIGRATE_DATABASE_URL") != "" {
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "42501", pgErr.Code, "ops_app must fail with insufficient_privilege")
	}
	_, err = pool.Exec(ctx, `DELETE FROM audit_log`)
	require.Error(t, err, "audit_log must reject DELETE (FR-31)")

	// ops_app only has column-level UPDATE (status) on orders, never total_cents.
	_, err = pool.Exec(ctx, `UPDATE orders SET total_cents = 0 WHERE number = 1042`)
	require.Error(t, err)
	if os.Getenv("MIGRATE_DATABASE_URL") != "" {
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "42501", pgErr.Code)
	}
}

func registerAndLogin(t *testing.T, r *gin.Engine, username, password string) string {
	t.Helper()
	creds := `{"username":"` + username + `","password":"` + password + `"}`
	wReg := httptest.NewRecorder()
	r.ServeHTTP(wReg, httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(creds)))
	require.Equal(t, http.StatusCreated, wReg.Code)

	wLog := httptest.NewRecorder()
	r.ServeHTTP(wLog, httptest.NewRequest(http.MethodPost, "/login", bytes.NewBufferString(creds)))
	require.Equal(t, http.StatusOK, wLog.Code)
	var res struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal(wLog.Body.Bytes(), &res))
	return res.AccessToken
}

func doAuthedJSON(r *gin.Engine, method, path, token, body string) *httptest.ResponseRecorder {
	var buf *bytes.Buffer
	if body != "" {
		buf = bytes.NewBufferString(body)
	} else {
		buf = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, path, buf)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
