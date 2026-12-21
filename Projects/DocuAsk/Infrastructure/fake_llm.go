package infrastructure

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	domain "docuask/Domain"
)

// FakeClient is a deterministic LLMClient for tests, CI, and demo deployments (FR-54).
type FakeClient struct {
	CannedContent string
	Err           error
	Model         string
	StreamTokens  []string
	TokenDelay    time.Duration
}

var _ domain.LLMClient = (*FakeClient)(nil)

// NewFakeClient creates a FakeClient that returns a deterministic grounded answer citing [1].
func NewFakeClient() *FakeClient {
	return &FakeClient{Model: "fake-ask-v1"}
}

func (f *FakeClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if err := ctx.Err(); err != nil {
		return domain.Response{}, err
	}
	if f.Err != nil {
		return domain.Response{}, f.Err
	}
	model := f.Model
	if model == "" {
		model = "fake-ask-v1"
	}
	if f.CannedContent != "" {
		return domain.Response{Content: f.CannedContent, Model: model}, nil
	}

	if strings.Contains(req.System, "standalone_question") {
		raw, _ := json.Marshal(domain.RewriteModelOutput{
			StandaloneQuestion: "Rewritten standalone question based on conversation history",
		})
		return domain.Response{Content: string(raw), Model: model}, nil
	}

	out := domain.AskModelOutput{
		Answer: "Based on the retrieved document excerpt, this is a deterministic grounded answer [1].",
		Cited:  []int{1},
	}
	raw, _ := json.Marshal(out)
	return domain.Response{
		Content: string(raw),
		Model:   model,
	}, nil
}

func (f *FakeClient) Stream(ctx context.Context, _ domain.Request, onToken func(token string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.Err != nil {
		return f.Err
	}

	tokens := f.StreamTokens
	if len(tokens) == 0 {
		if f.CannedContent != "" {
			tokens = strings.SplitAfter(f.CannedContent, " ")
			if len(tokens) == 0 {
				tokens = []string{f.CannedContent}
			}
		} else {
			tokens = []string{"Based on ", "the retrieved document, ", "this is a grounded ", "answer [1]."}
		}
	}

	for _, tok := range tokens {
		if f.TokenDelay > 0 {
			timer := time.NewTimer(f.TokenDelay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			}
		} else if err := ctx.Err(); err != nil {
			return err
		}

		if err := onToken(tok); err != nil {
			return err
		}
	}
	return nil
}
