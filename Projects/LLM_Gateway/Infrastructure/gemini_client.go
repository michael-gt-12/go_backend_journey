package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	domain "llmgateway/Domain"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// GeminiClient calls the Gemini generateContent REST API and returns typed errors.
type GeminiClient struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client

	mu          sync.Mutex
	minInterval time.Duration
	lastCall    time.Time
}

// NewGeminiClient constructs a GeminiClient. rpm <= 0 disables local pacing.
func NewGeminiClient(apiKey, baseURL string, rpm int, timeout time.Duration) *GeminiClient {
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	var interval time.Duration
	if rpm > 0 {
		interval = time.Minute / time.Duration(rpm)
	}
	return &GeminiClient{
		apiKey:      strings.TrimSpace(apiKey),
		baseURL:     strings.TrimRight(baseURL, "/"),
		httpClient:  &http.Client{Timeout: timeout},
		minInterval: interval,
	}
}

type geminiRequest struct {
	SystemInstruction *geminiContent        `json:"systemInstruction,omitempty"`
	Contents          []geminiContent       `json:"contents"`
	GenerationConfig  *geminiGenerationCfg  `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenerationCfg struct {
	Temperature     float64 `json:"temperature"`
	MaxOutputTokens int     `json:"maxOutputTokens,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
}

// Complete sends a chat completion request to Gemini and extracts content + token counts.
func (c *GeminiClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if c.apiKey == "" {
		return domain.Response{}, domain.NewPermanentError(http.StatusBadRequest, "gemini api key is not configured", nil)
	}
	if req.Model == "" {
		return domain.Response{}, domain.NewPermanentError(http.StatusBadRequest, "gemini model is required", nil)
	}

	if err := c.waitPace(ctx); err != nil {
		return domain.Response{}, domain.NewRetryableError(0, "gemini rate pacing cancelled", err)
	}

	payload := buildGeminiPayload(req)
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return domain.Response{}, domain.NewPermanentError(0, "marshal gemini request", err)
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", c.baseURL, req.Model, c.apiKey)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return domain.Response{}, domain.NewPermanentError(0, "build gemini request", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return domain.Response{}, classifyNetErr("gemini request failed", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return domain.Response{}, domain.NewRetryableError(resp.StatusCode, "read gemini response", err)
	}

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return domain.Response{}, domain.NewRetryableError(resp.StatusCode, fmt.Sprintf("gemini returned status %d", resp.StatusCode), nil)
	}
	if resp.StatusCode >= 400 {
		return domain.Response{}, domain.NewPermanentError(resp.StatusCode, fmt.Sprintf("gemini rejected request with status %d", resp.StatusCode), nil)
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return domain.Response{}, domain.NewRetryableError(resp.StatusCode, "decode gemini response", err)
	}

	var out strings.Builder
	if len(parsed.Candidates) > 0 {
		for _, p := range parsed.Candidates[0].Content.Parts {
			out.WriteString(p.Text)
		}
	}

	return domain.Response{
		Content:      out.String(),
		Model:        req.Model,
		InputTokens:  parsed.UsageMetadata.PromptTokenCount,
		OutputTokens: parsed.UsageMetadata.CandidatesTokenCount,
	}, nil
}

func buildGeminiPayload(req domain.Request) geminiRequest {
	var sysParts []geminiPart
	var contents []geminiContent

	for _, m := range req.Messages {
		if m.Role == "system" {
			sysParts = append(sysParts, geminiPart{Text: m.Content})
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		contents = append(contents, geminiContent{
			Role:  role,
			Parts: []geminiPart{{Text: m.Content}},
		})
	}

	out := geminiRequest{
		Contents: contents,
		GenerationConfig: &geminiGenerationCfg{
			Temperature:     req.Temperature,
			MaxOutputTokens: req.MaxTokens,
		},
	}
	if len(sysParts) > 0 {
		out.SystemInstruction = &geminiContent{Parts: sysParts}
	}
	return out
}

func (c *GeminiClient) waitPace(ctx context.Context) error {
	if c.minInterval <= 0 {
		return nil
	}
	c.mu.Lock()
	now := time.Now()
	wait := time.Duration(0)
	if !c.lastCall.IsZero() {
		nextAllowed := c.lastCall.Add(c.minInterval)
		if nextAllowed.After(now) {
			wait = nextAllowed.Sub(now)
		}
	}
	c.lastCall = now.Add(wait)
	c.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func classifyNetErr(msg string, err error) error {
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return domain.NewRetryableError(0, msg, err)
	}
	return domain.NewRetryableError(0, msg, err)
}
