package infrastructure

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	domain "llmgateway/Domain"
)

// FakeClient is a deterministic LLMClient used in tests, CI, and the chat-fake alias.
type FakeClient struct{}

// NewFakeClient creates a deterministic FakeClient.
func NewFakeClient() *FakeClient {
	return &FakeClient{}
}

// Complete returns a deterministic response and token counts without calling any external API.
func (c *FakeClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if err := ctx.Err(); err != nil {
		return domain.Response{}, domain.NewRetryableError(0, "context cancelled", err)
	}

	var lastUser string
	var totalRunes int
	for _, m := range req.Messages {
		totalRunes += utf8.RuneCountInString(m.Content)
		if m.Role == "user" {
			lastUser = strings.TrimSpace(m.Content)
		}
	}

	model := req.Model
	if model == "" {
		model = "fake"
	}

	content := fmt.Sprintf("fake response (%s): %s", model, lastUser)
	maxChars := req.MaxTokens * 4
	if maxChars > 0 && utf8.RuneCountInString(content) > maxChars {
		runes := []rune(content)
		content = string(runes[:maxChars])
	}

	inputTokens := (totalRunes + 3) / 4
	if inputTokens < 1 {
		inputTokens = 1
	}
	outputTokens := (utf8.RuneCountInString(content) + 3) / 4
	if outputTokens < 1 {
		outputTokens = 1
	}

	return domain.Response{
		Content:      content,
		Model:        model,
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
	}, nil
}
