package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
)

func TestGoldenDatasetHasAtLeast30Tickets(t *testing.T) {
	tickets, err := loadGoldenDataset("../../testdata/golden.json")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(tickets), 30)
}

func TestEvaluatePrompt_ComputesMetricsAndReport(t *testing.T) {
	tickets := []GoldenTicket{
		{
			ID:               "g1",
			Subject:          "Double charge",
			Body:             "Charged twice",
			CustomerEmail:    "a@b.com",
			ExpectedCategory: domain.CategoryBilling,
			ExpectedPriority: domain.PriorityHigh,
		},
		{
			ID:               "g2",
			Subject:          "App down",
			Body:             "500 error",
			CustomerEmail:    "b@b.com",
			ExpectedCategory: domain.CategoryTechnical,
			ExpectedPriority: domain.PriorityUrgent,
		},
	}

	// FakeClient always returns billing / high, so g1 matches both and g2 misses both.
	res := evaluatePrompt(context.Background(), infrastructure.NewFakeClient(), "v1", "prompts/triage_v1.txt", "system", tickets, 2*time.Second)
	require.Equal(t, 2, res.Total)
	require.Equal(t, 1, res.CategoryCorrect)
	require.Equal(t, 1, res.PriorityCorrect)
	require.Equal(t, 0, res.InvalidJSON)
	require.InDelta(t, 50.0, res.CategoryAccuracy(), 0.01)
	require.InDelta(t, 50.0, res.PriorityAccuracy(), 0.01)

	badRes := evaluatePrompt(context.Background(), &infrastructure.FakeClient{CannedContent: "{bad-json", Model: "fake"}, "v2", "prompts/triage_v2.txt", "system", tickets, 2*time.Second)
	require.Equal(t, 2, badRes.InvalidJSON)
	require.InDelta(t, 100.0, badRes.InvalidJSONRate(), 0.01)

	report := renderMarkdownReport("fake", "testdata/golden.json", 2, []PromptEvalResult{res, badRes}, time.Unix(1700000000, 0).UTC())
	require.True(t, strings.Contains(report, "## Prompt Comparison"))
	require.True(t, strings.Contains(report, "**Selected prompt:** `v1`"))
}
