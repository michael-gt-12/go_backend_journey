package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	domain "docuask/Domain"
)

const (
	defaultGeminiLLMBaseURL = "https://generativelanguage.googleapis.com"
	defaultGeminiLLMModel   = "gemini-3.5-flash-lite"
	defaultGeminiLLMRPM     = 10
)

// GeminiClient calls the Gemini generateContent API with RPM pacing and 429 retry/backoff (FR-55).
type GeminiClient struct {
	baseURL        string
	apiKey         string
	model          string
	httpClient     *http.Client
	minInterval    time.Duration
	rateLimitPause time.Duration
	maxRateRetries int

	mu          sync.Mutex
	nextAllowed time.Time
}

var _ domain.LLMClient = (*GeminiClient)(nil)

// NewGeminiClient constructs a GeminiClient.
func NewGeminiClient(apiKey, model string, rpm int, timeout time.Duration) (*GeminiClient, error) {
	return newGeminiClientWithBaseURL(defaultGeminiLLMBaseURL, apiKey, model, rpm, timeout)
}

func newGeminiClientWithBaseURL(baseURL, apiKey, model string, rpm int, timeout time.Duration) (*GeminiClient, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errors.New("GEMINI_API_KEY is required when LLM_PROVIDER=gemini")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultGeminiLLMModel
	}
	if rpm <= 0 {
		rpm = defaultGeminiLLMRPM
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultGeminiLLMBaseURL
	}

	return &GeminiClient{
		baseURL:        baseURL,
		apiKey:         apiKey,
		model:          model,
		httpClient:     &http.Client{Timeout: timeout},
		minInterval:    time.Minute / time.Duration(rpm),
		rateLimitPause: 5 * time.Second,
		maxRateRetries: 2,
	}, nil
}

type geminiLLMRequest struct {
	SystemInstruction *geminiLLMContent         `json:"systemInstruction,omitempty"`
	Contents          []geminiLLMContent        `json:"contents"`
	GenerationConfig  geminiLLMGenerationConfig `json:"generationConfig"`
}

type geminiLLMContent struct {
	Role  string          `json:"role,omitempty"`
	Parts []geminiLLMPart `json:"parts"`
}

type geminiLLMPart struct {
	Text string `json:"text"`
}

type geminiLLMGenerationConfig struct {
	Temperature      float64 `json:"temperature"`
	ResponseMimeType string  `json:"responseMimeType,omitempty"`
}

type geminiLLMResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiLLMPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

func (g *GeminiClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	payload := geminiLLMRequest{
		Contents: []geminiLLMContent{
			{Role: "user", Parts: []geminiLLMPart{{Text: req.Prompt}}},
		},
		GenerationConfig: geminiLLMGenerationConfig{
			Temperature:      req.Temperature,
			ResponseMimeType: "application/json",
		},
	}
	if strings.TrimSpace(req.System) != "" {
		payload.SystemInstruction = &geminiLLMContent{
			Parts: []geminiLLMPart{{Text: req.System}},
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return domain.Response{}, fmt.Errorf("marshal gemini request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", g.baseURL, g.model)

	for rateAttempt := 0; ; rateAttempt++ {
		if err := g.waitTurn(ctx); err != nil {
			return domain.Response{}, err
		}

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
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			return domain.Response{}, fmt.Errorf("read gemini response: %w", readErr)
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := parseEmbedRetryAfter(resp.Header.Get("Retry-After"))
			pause := retryAfter
			if pause <= 0 {
				pause = g.rateLimitPause
			}
			if rateAttempt >= g.maxRateRetries || !sleepEmbedCtx(ctx, pause) {
				if retryAfter <= 0 {
					retryAfter = g.rateLimitPause
				}
				return domain.Response{}, &domain.RateLimitError{
					RetryAfter: retryAfter,
					Message:    "gemini HTTP 429 quota exceeded",
				}
			}
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return domain.Response{}, fmt.Errorf("gemini returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}

		var parsed geminiLLMResponse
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
		return domain.Response{Content: content, Model: g.model}, nil
	}
}

func (g *GeminiClient) Stream(ctx context.Context, req domain.Request, onToken func(token string) error) error {
	resp, err := g.Complete(ctx, req)
	if err != nil {
		return err
	}
	return onToken(resp.Content)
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
	if !sleepEmbedCtx(ctx, delay) {
		return ctx.Err()
	}
	return nil
}
