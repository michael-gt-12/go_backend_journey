package usecases

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domain "opsagent/Domain"
)

// AgentConfig configures loop limits and history settings for AgentUsecase.
type AgentConfig struct {
	SystemPrompt    string
	MaxSteps        int
	MaxRunTokens    int
	RunTimeout      time.Duration
	HistoryLimit    int
	MaxMessageChars int
}

// AgentUsecase runs the agent loop with budgets, loop detection, and conversation persistence.
type AgentUsecase struct {
	llm       domain.LLMClient
	tools     domain.ToolExecutor
	convs     domain.ConversationRepository
	approvals domain.ApprovalRepository
	audit     domain.AuditRepository
	cfg       AgentConfig
}

// SetApprovalAndAudit attaches approval and audit repositories for draft_refund and audit_log (FR-22, FR-30).
func (u *AgentUsecase) SetApprovalAndAudit(approvals domain.ApprovalRepository, audit domain.AuditRepository) {
	u.approvals = approvals
	u.audit = audit
}

// NewAgentUsecase constructs an AgentUsecase. convs may be nil in standalone unit tests.
func NewAgentUsecase(llm domain.LLMClient, tools domain.ToolExecutor, convs domain.ConversationRepository, cfg AgentConfig) *AgentUsecase {
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = 6
	}
	if cfg.MaxRunTokens <= 0 {
		cfg.MaxRunTokens = 8000
	}
	if cfg.RunTimeout <= 0 {
		cfg.RunTimeout = 45 * time.Second
	}
	if cfg.HistoryLimit <= 0 {
		cfg.HistoryLimit = 10
	}
	if cfg.MaxMessageChars <= 0 {
		cfg.MaxMessageChars = 2000
	}
	return &AgentUsecase{
		llm:   llm,
		tools: tools,
		convs: convs,
		cfg:   cfg,
	}
}

// Chat handles an authenticated POST /chat request (FR-3 to FR-7, FR-14 to FR-19).
func (u *AgentUsecase) Chat(ctx context.Context, caller domain.Caller, requestID string, req domain.ChatRequest) (domain.ChatResponse, error) {
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		return domain.ChatResponse{}, fmt.Errorf("%w: message is required", domain.ErrInvalidInput)
	}
	if utf8.RuneCountInString(msg) > u.cfg.MaxMessageChars {
		return domain.ChatResponse{}, fmt.Errorf("%w: message exceeds %d chars", domain.ErrMessageTooLarge, u.cfg.MaxMessageChars)
	}

	var convID string
	var history []domain.Message

	if u.convs != nil {
		if strings.TrimSpace(req.ConversationID) != "" {
			detail, err := u.convs.GetConversationByIDForUser(ctx, req.ConversationID, caller.UserID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return domain.ChatResponse{}, domain.ErrNotFound
				}
				return domain.ChatResponse{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, err)
			}
			convID = detail.ID
			recent, err := u.convs.GetRecentMessages(ctx, convID, u.cfg.HistoryLimit)
			if err != nil {
				return domain.ChatResponse{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, err)
			}
			for _, m := range recent {
				history = append(history, domain.Message{Role: m.Role, Content: m.Content})
			}
		} else {
			conv, err := u.convs.CreateConversation(ctx, caller.UserID)
			if err != nil {
				return domain.ChatResponse{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, err)
			}
			convID = conv.ID
		}

		if _, err := u.convs.AddMessage(ctx, convID, "user", msg); err != nil {
			return domain.ChatResponse{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, err)
		}
	}

	if err := u.recordAudit(ctx, caller.UserID, requestID, convID, "question_asked", map[string]any{
		"question":      msg,
		"message_chars": utf8.RuneCountInString(msg),
	}); err != nil {
		return domain.ChatResponse{}, fmt.Errorf("%w: audit question_asked: %v", domain.ErrUpstreamUnavailable, err)
	}

	res, err := u.runLoop(ctx, caller, convID, requestID, history, msg)
	if err != nil {
		return domain.ChatResponse{}, err
	}

	if u.convs != nil && res.Answer != "" {
		if _, err := u.convs.AddMessage(ctx, convID, "assistant", res.Answer); err != nil {
			return domain.ChatResponse{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, err)
		}
	}

	return domain.ChatResponse{
		ConversationID:  convID,
		Answer:          res.Answer,
		ToolCalls:       res.ToolCalls,
		PendingActionID: res.PendingActionID,
		StopReason:      res.StopReason,
	}, nil
}

// GetConversation returns a user's conversation if owned by caller (FR-5).
func (u *AgentUsecase) GetConversation(ctx context.Context, caller domain.Caller, conversationID string) (domain.ConversationDetail, error) {
	if u.convs == nil {
		return domain.ConversationDetail{}, domain.ErrNotFound
	}
	return u.convs.GetConversationByIDForUser(ctx, conversationID, caller.UserID)
}

// Run executes a standalone single-turn agent loop without conversation persistence.
func (u *AgentUsecase) Run(ctx context.Context, caller domain.Caller, userMessage string) (domain.AgentRunResult, error) {
	return u.runLoop(ctx, caller, "", "req_run", nil, userMessage)
}

func (u *AgentUsecase) runLoop(
	ctx context.Context,
	caller domain.Caller,
	convID string,
	requestID string,
	history []domain.Message,
	userMessage string,
) (domain.AgentRunResult, error) {
	runCtx, cancel := context.WithTimeout(ctx, u.cfg.RunTimeout)
	defer cancel()

	messages := make([]domain.Message, 0, len(history)+1)
	messages = append(messages, history...)
	messages = append(messages, domain.Message{Role: "user", Content: userMessage})

	var records []domain.ToolCallRecord
	var pendingActionID *string
	seenCalls := make(map[string]int)
	totalTokens := 0

	for step := 1; step <= u.cfg.MaxSteps; step++ {
		if runCtx.Err() != nil {
			return domain.AgentRunResult{
				Answer:          "Stopped because the run exceeded its time limit.",
				ToolCalls:       records,
				PendingActionID: pendingActionID,
				StopReason:      "timeout",
			}, nil
		}

		resp, err := u.llm.Complete(runCtx, domain.Request{
			System:   u.cfg.SystemPrompt,
			Messages: messages,
			Tools:    u.tools.Specs(),
		})
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				return domain.AgentRunResult{
					Answer:          "Stopped because the run exceeded its time limit.",
					ToolCalls:       records,
					PendingActionID: pendingActionID,
					StopReason:      "timeout",
				}, nil
			}
			return domain.AgentRunResult{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, err)
		}

		totalTokens += resp.InputTokens + resp.OutputTokens

		if len(resp.ToolCalls) == 0 {
			return domain.AgentRunResult{
				Answer:          resp.Content,
				ToolCalls:       records,
				PendingActionID: pendingActionID,
				StopReason:      "completed",
			}, nil
		}

		if totalTokens >= u.cfg.MaxRunTokens {
			return domain.AgentRunResult{
				Answer:          "Stopped after reaching the token budget for this run.",
				ToolCalls:       records,
				PendingActionID: pendingActionID,
				StopReason:      "token_budget",
			}, nil
		}

		messages = append(messages, domain.Message{
			Role:      "assistant",
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
			Raw:       resp.Raw,
		})

		for _, tc := range resp.ToolCalls {
			sig := canonicalCallSignature(tc.Name, tc.Args)
			seenCalls[sig]++
			if seenCalls[sig] >= 3 {
				return domain.AgentRunResult{
					Answer:          fmt.Sprintf("Stopped because tool %q was called repeatedly with the same arguments.", tc.Name),
					ToolCalls:       records,
					PendingActionID: pendingActionID,
					StopReason:      "repeated_call",
				}, nil
			}

			tcStart := time.Now()
			result, execErr := u.tools.Execute(runCtx, caller, tc.Name, tc.Args)
			durationMS := int(time.Since(tcStart).Milliseconds())

			// Check remaining refundable total and persist pending refund + action_drafted audit in one tx (FR-22, FR-25).
			if execErr == nil {
				if proposal, ok := result.(domain.RefundDraftProposal); ok && u.approvals != nil {
					totalCents, refundedCents, sumErr := u.approvals.GetOrderRefundSummary(ctx, proposal.OrderNumber)
					if sumErr != nil {
						if errors.Is(sumErr, domain.ErrNotFound) {
							execErr = sumErr
						} else {
							return domain.AgentRunResult{}, fmt.Errorf("%w: check order refund summary: %v", domain.ErrUpstreamUnavailable, sumErr)
						}
					} else if remaining := totalCents - refundedCents; proposal.AmountCents <= 0 || proposal.AmountCents > remaining {
						execErr = fmt.Errorf("%w: refund amount %d exceeds remaining refundable total %d", domain.ErrInvalidInput, proposal.AmountCents, remaining)
					} else {
						act, createErr := u.approvals.CreatePendingRefund(ctx, caller.UserID, requestID, convID, proposal)
						if createErr != nil {
							if errors.Is(createErr, domain.ErrInvalidInput) || errors.Is(createErr, domain.ErrNotFound) {
								execErr = createErr
							} else {
								return domain.AgentRunResult{}, fmt.Errorf("%w: create pending refund: %v", domain.ErrUpstreamUnavailable, createErr)
							}
						} else {
							idCopy := act.ID
							pendingActionID = &idCopy
							result = map[string]string{
								"pending_action_id": act.ID,
								"status":            "awaiting approval",
							}
						}
					}
				}
			}

			status := "ok"
			isError := false
			var payloadBytes []byte

			if execErr != nil {
				status = "error"
				isError = true
				payloadBytes, _ = json.Marshal(map[string]string{"error": execErr.Error()})
			} else {
				var marshalErr error
				payloadBytes, marshalErr = json.Marshal(result)
				if marshalErr != nil {
					status = "error"
					isError = true
					payloadBytes, _ = json.Marshal(map[string]string{"error": marshalErr.Error()})
				}
			}

			if u.convs != nil && convID != "" {
				saveErr := u.convs.SaveToolCall(ctx, domain.SavedToolCall{
					ConversationID: convID,
					RequestID:      requestID,
					Step:           step,
					Name:           tc.Name,
					Arguments:      tc.Args,
					Result:         json.RawMessage(payloadBytes),
					Status:         status,
					DurationMS:     durationMS,
				})
				if saveErr != nil {
					return domain.AgentRunResult{}, fmt.Errorf("%w: save tool call: %v", domain.ErrUpstreamUnavailable, saveErr)
				}
			}

			toolArgs := json.RawMessage(tc.Args)
			if len(toolArgs) == 0 {
				toolArgs = json.RawMessage(`{}`)
			}
			if auditErr := u.recordAudit(ctx, caller.UserID, requestID, convID, "tool_run", map[string]any{
				"step":        step,
				"tool":        tc.Name,
				"arguments":   toolArgs,
				"status":      status,
				"duration_ms": durationMS,
			}); auditErr != nil {
				return domain.AgentRunResult{}, fmt.Errorf("%w: audit tool_run: %v", domain.ErrUpstreamUnavailable, auditErr)
			}

			records = append(records, domain.ToolCallRecord{
				Name:   tc.Name,
				Status: status,
			})
			messages = append(messages, domain.Message{
				Role: "tool",
				ToolResult: &domain.ToolResult{
					CallID:  tc.ID,
					Name:    tc.Name,
					Content: wrapUntrustedToolData(tc.Name, string(payloadBytes)),
					IsError: isError,
				},
			})
		}
	}

	return domain.AgentRunResult{
		Answer:          "Stopped after reaching maximum reasoning steps.",
		ToolCalls:       records,
		PendingActionID: pendingActionID,
		StopReason:      "max_steps",
	}, nil
}

func (u *AgentUsecase) recordAudit(ctx context.Context, userID, requestID, convID, event string, details any) error {
	if u.audit == nil {
		return nil
	}
	var uidPtr *string
	if userID != "" {
		uidPtr = &userID
	}
	var cidPtr *string
	if convID != "" {
		cidPtr = &convID
	}
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return u.audit.Record(ctx, domain.AuditEntry{
		UserID:         uidPtr,
		RequestID:      requestID,
		ConversationID: cidPtr,
		Event:          event,
		Details:        b,
	})
}

func canonicalCallSignature(name string, args json.RawMessage) string {
	var buf bytes.Buffer
	if len(bytes.TrimSpace(args)) == 0 {
		return name + "|{}"
	}
	if err := json.Compact(&buf, args); err != nil {
		return name + "|" + strings.TrimSpace(string(args))
	}
	return name + "|" + buf.String()
}

func wrapUntrustedToolData(toolName, raw string) string {
	// Neutralize any embedded closing delimiter so untrusted data cannot break out of the block (FR-20).
	safe := strings.ReplaceAll(raw, "</untrusted_tool_data>", "&lt;/untrusted_tool_data&gt;")
	return fmt.Sprintf("<untrusted_tool_data tool=%q>\n%s\n</untrusted_tool_data>", toolName, safe)
}
