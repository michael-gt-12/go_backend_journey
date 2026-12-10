package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
)

func TestTriageTicket_WithFakeClient(t *testing.T) {
	tests := []struct {
		name      string
		client    *infrastructure.FakeClient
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
			name: "malformed json returns ErrInvalidTriageOutput",
			client: &infrastructure.FakeClient{
				CannedContent: "{not-json",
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

