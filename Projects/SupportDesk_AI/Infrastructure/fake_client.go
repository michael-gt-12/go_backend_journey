package infrastructure

import (
	"context"
	"encoding/json"
	"strings"

	domain "supportdesk_ai/Domain"
)

// FakeClient is a deterministic LLMClient used in tests, CI, and demo deployments.
type FakeClient struct {
	// CannedContent overrides the default JSON response when non-empty.
	CannedContent string
	// Err forces Complete to return an error when non-nil.
	Err   error
	Model string
}

var _ domain.LLMClient = (*FakeClient)(nil)

// NewFakeClient creates a FakeClient with sensible defaults.
func NewFakeClient() *FakeClient {
	return &FakeClient{Model: "fake-triage-v1"}
}

// Complete returns a deterministic JSON triage response based on simple keyword matching.
func (f *FakeClient) Complete(ctx context.Context, _ domain.Request) (domain.Response, error) {
	if err := ctx.Err(); err != nil {
		return domain.Response{}, err
	}
	if f.Err != nil {
		return domain.Response{}, f.Err
	}
	model := f.Model
	if model == "" {
		model = "fake-triage-v1"
	}
	if f.CannedContent != "" {
		return domain.Response{Content: f.CannedContent, Model: model}, nil
	}

	out := domain.TriageOutput{
		Category:       domain.CategoryBilling,
		Priority:       domain.PriorityHigh,
		Summary:        "Customer reports a billing or payment issue requiring review.",
		SuggestedReply: "Thank you for reaching out. We are reviewing your billing details and will follow up shortly.",
		Confidence:     0.92,
	}
	raw, _ := json.Marshal(out)
	return domain.Response{
		Content: string(raw),
		Model:   model,
	}, nil
}

// NewFakeClientWithKeywords returns a FakeClient that adapts its canned response to the prompt text.
// Useful for local demo runs when LLM_PROVIDER=fake.
func DefaultFakeOutputForPrompt(prompt string) domain.TriageOutput {
	lower := strings.ToLower(prompt)
	switch {
	case strings.Contains(lower, "charge") || strings.Contains(lower, "refund") || strings.Contains(lower, "invoice"):
		return domain.TriageOutput{
			Category:       domain.CategoryBilling,
			Priority:       domain.PriorityHigh,
			Summary:        "Billing or duplicate charge reported by customer.",
			SuggestedReply: "Thanks for letting us know about the billing issue. Our team is checking your account and will resolve any incorrect charge.",
			Confidence:     0.92,
		}
	case strings.Contains(lower, "down") || strings.Contains(lower, "crash") || strings.Contains(lower, "error"):
		return domain.TriageOutput{
			Category:       domain.CategoryTechnical,
			Priority:       domain.PriorityUrgent,
			Summary:        "Technical outage or application error reported.",
			SuggestedReply: "We are investigating the technical issue you reported and will update you as soon as possible.",
			Confidence:     0.90,
		}
	default:
		return domain.TriageOutput{
			Category:       domain.CategoryOther,
			Priority:       domain.PriorityMedium,
			Summary:        "General customer support inquiry.",
			SuggestedReply: "Thank you for contacting support. An agent will review your request and reply shortly.",
			Confidence:     0.80,
		}
	}
}

