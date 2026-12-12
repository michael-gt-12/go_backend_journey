package usecases

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
)

type sequenceLLMClient struct {
	responses []domain.Response
	errs      []error
	prompts   []string
	calls     int
}

func (s *sequenceLLMClient) Complete(_ context.Context, req domain.Request) (domain.Response, error) {
	idx := s.calls
	s.calls++
	s.prompts = append(s.prompts, req.Prompt)
	if idx < len(s.errs) && s.errs[idx] != nil {
		return domain.Response{}, s.errs[idx]
	}
	if idx < len(s.responses) {
		return s.responses[idx], nil
	}
	return domain.Response{}, errors.New("unexpected call")
}

func TestTriageTicket_WithFakeClient(t *testing.T) {
	tests := []struct {
		name      string
		client    domain.LLMClient
		wantErr   error
		wantCat   domain.Category
		wantPrio  domain.Priority
		wantModel string
	}{
		{
			name:      "valid deterministic response",
			client:    infrastructure.NewFakeClient(),
			wantCat:   domain.CategoryBilling,
			wantPrio:  domain.PriorityHigh,
			wantModel: "fake-triage-v1",
		},
		{
			name: "malformed json retries once and returns ErrInvalidTriageOutput",
			client: &infrastructure.FakeClient{
				CannedContent: "{not-json",
				Model:         "fake-triage-v1",
			},
			wantErr: domain.ErrInvalidTriageOutput,
		},
		{
			name: "partial json missing required fields returns ErrInvalidTriageOutput",
			client: &infrastructure.FakeClient{
				CannedContent: `{"category":"billing","priority":"high"}`,
				Model:         "fake-triage-v1",
			},
			wantErr: domain.ErrInvalidTriageOutput,
		},
		{
			name: "invalid category fails validation",
			client: &infrastructure.FakeClient{
				CannedContent: `{"category":"unknown","priority":"high","summary":"s","suggested_reply":"r","confidence":0.8}`,
				Model:         "fake-triage-v1",
			},
			wantErr: domain.ErrInvalidTriageOutput,
		},
		{
			name: "provider error is propagated",
			client: &infrastructure.FakeClient{
				Err: errors.New("upstream unavailable"),
			},
			wantErr: errors.New("upstream unavailable"),
		},
		{
			name: "rate limit error is propagated immediately",
			client: &infrastructure.FakeClient{
				Err: &domain.RateLimitError{RetryAfter: 10 * time.Second},
			},
			wantErr: domain.ErrRateLimited,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := NewTriageUsecase(tc.client, 5*time.Second)
			outcome, err := uc.TriageTicket(context.Background(), domain.Ticket{
				ID:            "tkt-1",
				Subject:       "Charged twice this month",
				Body:          "I see two payments on my statement.",
				CustomerEmail: "customer@example.com",
			})

			if tc.wantErr != nil {
				require.Error(t, err)
				if errors.Is(tc.wantErr, domain.ErrInvalidTriageOutput) {
					require.ErrorIs(t, err, domain.ErrInvalidTriageOutput)
				}
				if errors.Is(tc.wantErr, domain.ErrRateLimited) {
					require.ErrorIs(t, err, domain.ErrRateLimited)
				}
				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantCat, outcome.Output.Category)
			require.Equal(t, tc.wantPrio, outcome.Output.Priority)
			require.Equal(t, tc.wantModel, outcome.Model)
			require.Equal(t, "v1", outcome.PromptVersion)
		})
	}
}

func TestTriageTicket_RetriesOnceWithValidationError(t *testing.T) {
	client := &sequenceLLMClient{
		responses: []domain.Response{
			{Content: `{"category":"billing","priority":"high"}`, Model: "test-model"},
			{Content: `{"category":"billing","priority":"high","summary":"Double charge","suggested_reply":"We are refunding it.","confidence":0.9}`, Model: "test-model"},
		},
	}

	uc := NewTriageUsecase(client, 5*time.Second)
	outcome, err := uc.TriageTicket(context.Background(), domain.Ticket{
		ID:            "tkt-retry",
		Subject:       "Charged twice",
		Body:          "Please refund",
		CustomerEmail: "a@b.com",
	})
	require.NoError(t, err)
	require.Equal(t, 2, client.calls)
	require.True(t, strings.Contains(client.prompts[1], "previous response was invalid"))
	require.Equal(t, domain.CategoryBilling, outcome.Output.Category)
}
