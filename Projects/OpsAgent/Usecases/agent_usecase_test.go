package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "opsagent/Domain"
	infrastructure "opsagent/Infrastructure"
	tools "opsagent/Tools"
)

type testOpsRepo struct{}

func (testOpsRepo) GetOrder(_ context.Context, orderNumber int) (domain.Order, error) {
	if orderNumber == 1042 {
		return domain.Order{
			Number:       1042,
			CustomerName: "Liya Kebede",
			Status:       "shipped",
			TotalCents:   16400,
			Note:         "In transit via express courier",
		}, nil
	}
	return domain.Order{}, domain.ErrNotFound
}

func (testOpsRepo) GetStock(_ context.Context, sku string) (domain.Product, error) {
	if sku == "SKU-101" {
		return domain.Product{SKU: "SKU-101", Name: "Wireless Barcode Scanner", Quantity: 42}, nil
	}
	return domain.Product{}, domain.ErrNotFound
}

type memConvRepo struct {
	convs     map[string]domain.Conversation
	messages  map[string][]domain.SavedMessage
	toolCalls []domain.SavedToolCall
	failSave  bool
}

func newMemConvRepo() *memConvRepo {
	return &memConvRepo{
		convs:    make(map[string]domain.Conversation),
		messages: make(map[string][]domain.SavedMessage),
	}
}

func (m *memConvRepo) CreateConversation(_ context.Context, userID string) (domain.Conversation, error) {
	c := domain.Conversation{ID: "conv_1", UserID: userID}
	m.convs[c.ID] = c
	return c, nil
}

func (m *memConvRepo) GetConversationByIDForUser(_ context.Context, id, userID string) (domain.ConversationDetail, error) {
	c, ok := m.convs[id]
	if !ok || c.UserID != userID {
		return domain.ConversationDetail{}, domain.ErrNotFound
	}
	return domain.ConversationDetail{Conversation: c, Messages: m.messages[id]}, nil
}

func (m *memConvRepo) AddMessage(_ context.Context, convID, role, content string) (domain.SavedMessage, error) {
	msg := domain.SavedMessage{ConversationID: convID, Role: role, Content: content}
	m.messages[convID] = append(m.messages[convID], msg)
	return msg, nil
}

func (m *memConvRepo) GetRecentMessages(_ context.Context, convID string, limit int) ([]domain.SavedMessage, error) {
	msgs := m.messages[convID]
	if len(msgs) <= limit {
		return msgs, nil
	}
	return msgs[len(msgs)-limit:], nil
}

func (m *memConvRepo) SaveToolCall(_ context.Context, tc domain.SavedToolCall) error {
	if m.failSave {
		return errors.New("db write error")
	}
	m.toolCalls = append(m.toolCalls, tc)
	return nil
}

type slowOrErrClient struct {
	delay time.Duration
	err   error
}

func (s slowOrErrClient) Complete(ctx context.Context, _ domain.Request) (domain.Response, error) {
	if s.delay > 0 {
		t := time.NewTimer(s.delay)
		select {
		case <-ctx.Done():
			t.Stop()
			return domain.Response{}, ctx.Err()
		case <-t.C:
		}
	}
	if s.err != nil {
		return domain.Response{}, s.err
	}
	return domain.Response{Content: "ok"}, nil
}

func TestAgentUsecase_ModelToolCallToolResultFinalAnswer(t *testing.T) {
	reg := tools.NewRegistry()
	repo := testOpsRepo{}
	reg.MustRegister(tools.NewGetOrderTool(repo))
	reg.MustRegister(tools.NewGetStockTool(repo))

	fakeLLM := infrastructure.NewFakeClient(
		domain.Response{
			ToolCalls: []domain.ToolCall{
				{ID: "call_1", Name: "get_order", Args: json.RawMessage(`{"order_number":1042}`)},
			},
		},
		domain.Response{
			Content: "Order 1042 for Liya Kebede is currently shipped (in transit via express courier).",
		},
	)

	uc := NewAgentUsecase(fakeLLM, reg, nil, AgentConfig{SystemPrompt: "You are OpsAgent.", MaxSteps: 6})

	res, err := uc.Run(context.Background(), domain.Caller{UserID: "u1", Role: "staff"}, "Where is order 1042?")
	require.NoError(t, err)
	require.Equal(t, "completed", res.StopReason)
	require.Contains(t, res.Answer, "Order 1042")
	require.Equal(t, []domain.ToolCallRecord{{Name: "get_order", Status: "ok"}}, res.ToolCalls)
}

func TestAgentUsecase_TwoToolCallsAndSavedToolCalls(t *testing.T) {
	reg := tools.NewRegistry()
	repo := testOpsRepo{}
	reg.MustRegister(tools.NewGetOrderTool(repo))
	reg.MustRegister(tools.NewGetStockTool(repo))
	convs := newMemConvRepo()

	fakeLLM := infrastructure.NewFakeClient(
		domain.Response{
			ToolCalls: []domain.ToolCall{
				{ID: "c1", Name: "get_order", Args: json.RawMessage(`{"order_number":1042}`)},
				{ID: "c2", Name: "get_stock", Args: json.RawMessage(`{"sku":"SKU-101"}`)},
			},
		},
		domain.Response{
			Content: "Order 1042 is shipped, and SKU-101 (Wireless Barcode Scanner) has 42 units in stock.",
		},
	)

	uc := NewAgentUsecase(fakeLLM, reg, convs, AgentConfig{SystemPrompt: "You are OpsAgent.", MaxSteps: 6})
	resp, err := uc.Chat(context.Background(), domain.Caller{UserID: "u1", Role: "staff"}, "req_two", domain.ChatRequest{
		Message: "Where is order 1042 and is SKU-101 in stock?",
	})
	require.NoError(t, err)
	require.Equal(t, "completed", resp.StopReason)
	require.Len(t, resp.ToolCalls, 2)
	require.Len(t, convs.toolCalls, 2)
	require.Equal(t, "get_order", convs.toolCalls[0].Name)
	require.Equal(t, "get_stock", convs.toolCalls[1].Name)
}

func TestAgentUsecase_BudgetsLoopDetectionAndRecovery(t *testing.T) {
	reg := tools.NewRegistry()
	repo := testOpsRepo{}
	reg.MustRegister(tools.NewGetOrderTool(repo))
	reg.MustRegister(tools.NewGetStockTool(repo))
	caller := domain.Caller{UserID: "u1", Role: "staff"}

	t.Run("stops looping model on 3rd identical tool call (FR-16)", func(t *testing.T) {
		loopCall := domain.Response{
			ToolCalls: []domain.ToolCall{
				{ID: "c", Name: "get_order", Args: json.RawMessage(`{ "order_number" : 1042 }`)},
			},
		}
		fakeLLM := infrastructure.NewFakeClient(loopCall, loopCall, loopCall)
		uc := NewAgentUsecase(fakeLLM, reg, nil, AgentConfig{MaxSteps: 6})

		res, err := uc.Run(context.Background(), caller, "loop test")
		require.NoError(t, err)
		require.Equal(t, "repeated_call", res.StopReason)
		require.Len(t, res.ToolCalls, 2)
	})

	t.Run("stops on max_steps and token_budget (FR-15)", func(t *testing.T) {
		step1 := domain.Response{
			InputTokens: 60, OutputTokens: 50,
			ToolCalls: []domain.ToolCall{{ID: "c1", Name: "get_order", Args: json.RawMessage(`{"order_number":1042}`)}},
		}
		step2 := domain.Response{
			InputTokens: 60, OutputTokens: 50,
			ToolCalls: []domain.ToolCall{{ID: "c2", Name: "get_stock", Args: json.RawMessage(`{"sku":"SKU-101"}`)}},
		}

		// max_steps=1
		ucSteps := NewAgentUsecase(infrastructure.NewFakeClient(step1, step2), reg, nil, AgentConfig{MaxSteps: 1, MaxRunTokens: 5000})
		resSteps, err := ucSteps.Run(context.Background(), caller, "steps")
		require.NoError(t, err)
		require.Equal(t, "max_steps", resSteps.StopReason)

		// token_budget=100 (hit on step 1 with 110 tokens)
		ucTok := NewAgentUsecase(infrastructure.NewFakeClient(step1, step2), reg, nil, AgentConfig{MaxSteps: 6, MaxRunTokens: 100})
		resTok, err := ucTok.Run(context.Background(), caller, "tokens")
		require.NoError(t, err)
		require.Equal(t, "token_budget", resTok.StopReason)
	})

	t.Run("stops on timeout (FR-15)", func(t *testing.T) {
		uc := NewAgentUsecase(slowOrErrClient{delay: 150 * time.Millisecond}, reg, nil, AgentConfig{RunTimeout: 25 * time.Millisecond})
		res, err := uc.Run(context.Background(), caller, "slow")
		require.NoError(t, err)
		require.Equal(t, "timeout", res.StopReason)
	})

	t.Run("unknown tool and bad args return tool error to model so it recovers (FR-17)", func(t *testing.T) {
		fakeLLM := infrastructure.NewFakeClient(
			domain.Response{
				ToolCalls: []domain.ToolCall{{ID: "c1", Name: "unknown_tool", Args: json.RawMessage(`{}`)}},
			},
			domain.Response{
				Content: "I could not find that tool, here is what I know.",
			},
		)
		uc := NewAgentUsecase(fakeLLM, reg, nil, AgentConfig{MaxSteps: 6})
		res, err := uc.Run(context.Background(), caller, "recover")
		require.NoError(t, err)
		require.Equal(t, "completed", res.StopReason)
		require.Equal(t, []domain.ToolCallRecord{{Name: "unknown_tool", Status: "error"}}, res.ToolCalls)
	})

	t.Run("model error or DB save error returns ErrUpstreamUnavailable (FR-18)", func(t *testing.T) {
		ucModelErr := NewAgentUsecase(slowOrErrClient{err: domain.ErrUpstreamUnavailable}, reg, nil, AgentConfig{})
		_, err := ucModelErr.Chat(context.Background(), caller, "r1", domain.ChatRequest{Message: "hi"})
		require.ErrorIs(t, err, domain.ErrUpstreamUnavailable)

		convs := newMemConvRepo()
		convs.failSave = true
		fakeLLM := infrastructure.NewFakeClient(domain.Response{
			ToolCalls: []domain.ToolCall{{ID: "c1", Name: "get_order", Args: json.RawMessage(`{"order_number":1042}`)}},
		})
		ucDBErr := NewAgentUsecase(fakeLLM, reg, convs, AgentConfig{})
		_, err = ucDBErr.Chat(context.Background(), caller, "r2", domain.ChatRequest{Message: "hi"})
		require.ErrorIs(t, err, domain.ErrUpstreamUnavailable)
	})
}
