package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "supportdesk_ai/Domain"
)

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"
	defaultGeminiModel   = "gemini-3.5-flash-lite"
	defaultGeminiRPM     = 10
)

// GeminiClient calls the Google Gemini generateContent API with RPM pacing and 429 handling.
type GeminiClient struct {
	baseURL     string
	apiKey      string
	model       string
	httpClient  *http.Client
	minInterval time.Duration

	mu          sync.Mutex
	nextAllowed time.Time
}

var _ domain.LLMClient = (*GeminiClient)(nil)

// NewGeminiClient constructs a GeminiClient (FR-38).
func NewGeminiClient(apiKey, model string, rpm int, timeout time.Duration) (*GeminiClient, error) {
	return newGeminiClientWithBaseURL(defaultGeminiBaseURL, apiKey, model, rpm, timeout)
}

func newGeminiClientWithBaseURL(baseURL, apiKey, model string, rpm int, timeout time.Duration) (*GeminiClient, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errors.New("GEMINI_API_KEY is required when LLM_PROVIDER=gemini")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultGeminiModel
	}
	if rpm <= 0 {
		rpm = defaultGeminiRPM
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}

	return &GeminiClient{
		baseURL:     baseURL,
		apiKey:      apiKey,
		model:       model,
		httpClient:  &http.Client{Timeout: timeout},
		minInterval: time.Minute / time.Duration(rpm),
	}, nil
}

type geminiRequest struct {
	SystemInstruction *geminiContent         `json:"systemInstruction,omitempty"`
	Contents          []geminiContent        `json:"contents"`
	GenerationConfig  geminiGenerationConfig `json:"generationConfig"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenerationConfig struct {
	Temperature      float64 `json:"temperature"`
	ResponseMimeType string  `json:"responseMimeType"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

func (g *GeminiClient) waitTurn(ctx context.Context) error {
	if g.minInterval <= 0 {
		return nil
	}

	g.mu.Lock()
	now := time.Now()
	waitUntil := g.nextAllowed
	if waitUntil.Before(now) {
		waitUntil = now
	}
	g.nextAllowed = waitUntil.Add(g.minInterval)
	delay := waitUntil.Sub(now)
	g.mu.Unlock()

	if delay <= 0 {
		return nil
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Complete sends a prompt to Gemini and returns the raw JSON text response.
func (g *GeminiClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	if err := g.waitTurn(ctx); err != nil {
		return domain.Response{}, err
	}

	payload := geminiRequest{
		Contents: []geminiContent{
			{
				Role:  "user",
				Parts: []geminiPart{{Text: req.Prompt}},
			},
		},
		GenerationConfig: geminiGenerationConfig{
			Temperature:      req.Temperature,
			ResponseMimeType: "application/json",
		},
	}
	if strings.TrimSpace(req.System) != "" {
		payload.SystemInstruction = &geminiContent{
			Parts: []geminiPart{{Text: req.System}},
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return domain.Response{}, fmt.Errorf("marshal gemini request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", g.baseURL, g.model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return domain.Response{}, fmt.Errorf("build gemini request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return domain.Response{}, fmt.Errorf("call gemini: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.Response{}, fmt.Errorf("read gemini response: %w", err)
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		return domain.Response{}, &domain.RateLimitError{
			RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
			Message:    "gemini HTTP 429 quota exceeded",
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.Response{}, fmt.Errorf("gemini returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return domain.Response{}, fmt.Errorf("decode gemini response: %w", err)
	}
	if parsed.Error != nil {
		return domain.Response{}, fmt.Errorf("gemini error (%d %s): %s", parsed.Error.Code, parsed.Error.Status, parsed.Error.Message)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return domain.Response{}, errors.New("gemini returned empty candidates")
	}

	content := strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text)
	if content == "" {
		return domain.Response{}, errors.New("gemini returned empty content")
	}

	return domain.Response{
		Content: content,
		Model:   g.model,
	}, nil
}

func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return 0
}
