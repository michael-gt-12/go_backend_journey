package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	domain "opsagent/Domain"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// GeminiClient calls Gemini generateContent with function calling and preserves
// raw model turns (including thoughtSignature) verbatim (FR-13).
type GeminiClient struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
	maxRetries int
	retryDelay time.Duration
}

// NewGeminiClient constructs a GeminiClient.
func NewGeminiClient(apiKey, model, baseURL string, timeout time.Duration) *GeminiClient {
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	if model == "" {
		model = "gemini-3.5-flash-lite"
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &GeminiClient{
		apiKey:     strings.TrimSpace(apiKey),
		model:      strings.TrimSpace(model),
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: timeout},
		maxRetries: 2,
		retryDelay: 250 * time.Millisecond,
	}
}

type geminiGenerateRequest struct {
	SystemInstruction *geminiContent    `json:"systemInstruction,omitempty"`
	Contents          []json.RawMessage `json:"contents"`
	Tools             []geminiToolGroup `json:"tools,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
	ThoughtSignature string                  `json:"thoughtSignature,omitempty"`
}

type geminiFunctionCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type geminiFunctionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type geminiToolGroup struct {
	FunctionDeclarations []geminiFuncDecl `json:"functionDeclarations"`
}

type geminiFuncDecl struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type geminiGenerateResponse struct {
	Candidates []struct {
		Content json.RawMessage `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
}

// Complete sends a multi-turn function-calling request to Gemini with retries on 429/5xx.
func (c *GeminiClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if c.apiKey == "" {
		return domain.Response{}, fmt.Errorf("%w: GEMINI_API_KEY is not configured", domain.ErrUpstreamUnavailable)
	}

	payload, err := buildGeminiRequest(req)
	if err != nil {
		return domain.Response{}, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return domain.Response{}, err
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", c.baseURL, c.model, c.apiKey)

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if ctx.Err() != nil {
			return domain.Response{}, ctx.Err()
		}

		resp, retryable, callErr := c.doOnce(ctx, endpoint, bodyBytes)
		if callErr == nil {
			return resp, nil
		}
		lastErr = callErr
		if !retryable || attempt == c.maxRetries {
			break
		}

		timer := time.NewTimer(c.retryDelay * time.Duration(1<<attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return domain.Response{}, ctx.Err()
		case <-timer.C:
		}
	}

	return domain.Response{}, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, lastErr)
}

func (c *GeminiClient) doOnce(ctx context.Context, endpoint string, bodyBytes []byte) (domain.Response, bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return domain.Response{}, false, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return domain.Response{}, true, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return domain.Response{}, true, err
	}

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return domain.Response{}, true, fmt.Errorf("gemini status %d", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return domain.Response{}, false, fmt.Errorf("gemini rejected request with status %d: %s", resp.StatusCode, string(respBytes))
	}

	var parsed geminiGenerateResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return domain.Response{}, true, fmt.Errorf("decode gemini response: %w", err)
	}

	out := domain.Response{
		InputTokens:  parsed.UsageMetadata.PromptTokenCount,
		OutputTokens: parsed.UsageMetadata.CandidatesTokenCount,
	}

	if len(parsed.Candidates) > 0 && len(parsed.Candidates[0].Content) > 0 {
		rawContent := parsed.Candidates[0].Content
		out.Raw = rawContent

		var content geminiContent
		if err := json.Unmarshal(rawContent, &content); err != nil {
			return domain.Response{}, true, fmt.Errorf("decode candidate content: %w", err)
		}

		var textBuf strings.Builder
		for i, p := range content.Parts {
			if p.Text != "" {
				textBuf.WriteString(p.Text)
			}
			if p.FunctionCall != nil {
				args := p.FunctionCall.Args
				if len(bytes.TrimSpace(args)) == 0 {
					args = json.RawMessage(`{}`)
				}
				out.ToolCalls = append(out.ToolCalls, domain.ToolCall{
					ID:   fmt.Sprintf("call_%d", i+1),
					Name: p.FunctionCall.Name,
					Args: args,
				})
			}
		}
		out.Content = textBuf.String()
	}

	return out, false, nil
}

func buildGeminiRequest(req domain.Request) (geminiGenerateRequest, error) {
	out := geminiGenerateRequest{}
	if strings.TrimSpace(req.System) != "" {
		out.SystemInstruction = &geminiContent{
			Parts: []geminiPart{{Text: req.System}},
		}
	}

	if len(req.Tools) > 0 {
		decls := make([]geminiFuncDecl, 0, len(req.Tools))
		for _, t := range req.Tools {
			decls = append(decls, geminiFuncDecl{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  stripAdditionalProperties(t.Schema),
			})
		}
		out.Tools = []geminiToolGroup{{FunctionDeclarations: decls}}
	}

	for _, m := range req.Messages {
		switch m.Role {
		case "user":
			b, err := json.Marshal(geminiContent{
				Role:  "user",
				Parts: []geminiPart{{Text: m.Content}},
			})
			if err != nil {
				return out, err
			}
			out.Contents = append(out.Contents, b)

		case "assistant":
			if raw, ok := m.Raw.(json.RawMessage); ok && len(bytes.TrimSpace(raw)) > 0 {
				// Preserve Gemini's exact model turn including thoughtSignature (FR-13).
				out.Contents = append(out.Contents, raw)
				continue
			}
			parts := make([]geminiPart, 0, 1+len(m.ToolCalls))
			if m.Content != "" {
				parts = append(parts, geminiPart{Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				parts = append(parts, geminiPart{
					FunctionCall: &geminiFunctionCall{
						Name: tc.Name,
						Args: tc.Args,
					},
				})
			}
			b, err := json.Marshal(geminiContent{
				Role:  "model",
				Parts: parts,
			})
			if err != nil {
				return out, err
			}
			out.Contents = append(out.Contents, b)

		case "tool":
			if m.ToolResult == nil {
				continue
			}
			b, err := json.Marshal(geminiContent{
				Role: "user",
				Parts: []geminiPart{{
					FunctionResponse: &geminiFunctionResponse{
						Name: m.ToolResult.Name,
						Response: map[string]any{
							"content":  m.ToolResult.Content,
							"is_error": m.ToolResult.IsError,
						},
					},
				}},
			})
			if err != nil {
				return out, err
			}
			out.Contents = append(out.Contents, b)
		}
	}

	return out, nil
}

// stripAdditionalProperties removes "additionalProperties" because Gemini's
// functionDeclarations.parameters subset rejects it with 400 INVALID_ARGUMENT.
func stripAdditionalProperties(raw json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	delete(m, "additionalProperties")
	cleaned, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return cleaned
}
