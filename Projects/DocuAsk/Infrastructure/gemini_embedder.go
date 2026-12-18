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

	domain "docuask/Domain"
)

const (
	defaultGeminiEmbedBaseURL = "https://generativelanguage.googleapis.com"
	defaultGeminiEmbedModel   = "gemini-embedding-001"
	defaultGeminiEmbedDim     = 768
	defaultGeminiEmbedRPM     = 10
)

// GeminiEmbedder calls the Gemini embeddings API with RPM pacing, retries, and 429 backoff (FR-28, FR-29).
type GeminiEmbedder struct {
	baseURL        string
	apiKey         string
	model          string
	dimensions     int
	httpClient     *http.Client
	minInterval    time.Duration
	maxRetries     int
	backoffBase    time.Duration
	rateLimitPause time.Duration

	mu          sync.Mutex
	nextAllowed time.Time
}

var _ domain.Embedder = (*GeminiEmbedder)(nil)
var _ domain.QueryEmbedder = (*GeminiEmbedder)(nil)

// NewGeminiEmbedder constructs a GeminiEmbedder.
func NewGeminiEmbedder(apiKey, model string, dimensions, rpm int, timeout time.Duration) (*GeminiEmbedder, error) {
	return newGeminiEmbedderWithBaseURL(defaultGeminiEmbedBaseURL, apiKey, model, dimensions, rpm, timeout)
}

func newGeminiEmbedderWithBaseURL(baseURL, apiKey, model string, dimensions, rpm int, timeout time.Duration) (*GeminiEmbedder, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errors.New("GEMINI_API_KEY is required when EMBED_PROVIDER=gemini")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultGeminiEmbedModel
	}
	if dimensions <= 0 {
		dimensions = defaultGeminiEmbedDim
	}
	if rpm <= 0 {
		rpm = defaultGeminiEmbedRPM
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultGeminiEmbedBaseURL
	}

	return &GeminiEmbedder{
		baseURL:        baseURL,
		apiKey:         apiKey,
		model:          model,
		dimensions:     dimensions,
		httpClient:     &http.Client{Timeout: timeout},
		minInterval:    time.Minute / time.Duration(rpm),
		maxRetries:     3,
		backoffBase:    time.Second,
		rateLimitPause: 15 * time.Second,
	}, nil
}

func (g *GeminiEmbedder) Dimensions() int {
	return g.dimensions
}

func (g *GeminiEmbedder) Model() string {
	return g.model
}

type geminiEmbedRequest struct {
	Model                string             `json:"model"`
	Content              geminiEmbedContent `json:"content"`
	TaskType             string             `json:"taskType,omitempty"`
	OutputDimensionality int                `json:"outputDimensionality,omitempty"`
}

type geminiEmbedContent struct {
	Parts []geminiEmbedPart `json:"parts"`
}

type geminiEmbedPart struct {
	Text string `json:"text"`
}

type geminiBatchEmbedRequest struct {
	Requests []geminiEmbedRequest `json:"requests"`
}

type geminiEmbedResponse struct {
	Embedding *struct {
		Values []float32 `json:"values"`
	} `json:"embedding,omitempty"`
	Embeddings []struct {
		Values []float32 `json:"values"`
	} `json:"embeddings,omitempty"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// Embed embeds document chunks using taskType=RETRIEVAL_DOCUMENT via batchEmbedContents.
func (g *GeminiEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return [][]float32{}, nil
	}

	reqs := make([]geminiEmbedRequest, 0, len(texts))
	for _, txt := range texts {
		reqs = append(reqs, geminiEmbedRequest{
			Model:                "models/" + g.model,
			Content:              geminiEmbedContent{Parts: []geminiEmbedPart{{Text: txt}}},
			TaskType:             "RETRIEVAL_DOCUMENT",
			OutputDimensionality: g.dimensions,
		})
	}

	bodyBytes, err := json.Marshal(geminiBatchEmbedRequest{Requests: reqs})
	if err != nil {
		return nil, fmt.Errorf("marshal gemini batch embed request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:batchEmbedContents", g.baseURL, g.model)
	resp, err := g.doWithRetry(ctx, endpoint, bodyBytes)
	if err != nil {
		return nil, err
	}

	if len(resp.Embeddings) != len(texts) {
		return nil, fmt.Errorf("gemini returned %d embeddings for %d texts", len(resp.Embeddings), len(texts))
	}

	out := make([][]float32, len(resp.Embeddings))
	for i, e := range resp.Embeddings {
		if len(e.Values) != g.dimensions {
			return nil, fmt.Errorf("gemini returned %d dimensions at index %d, expected %d", len(e.Values), i, g.dimensions)
		}
		out[i] = e.Values
	}
	return out, nil
}

// EmbedQuery embeds a search/ask query using taskType=RETRIEVAL_QUERY via embedContent.
func (g *GeminiEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	payload := geminiEmbedRequest{
		Model:                "models/" + g.model,
		Content:              geminiEmbedContent{Parts: []geminiEmbedPart{{Text: query}}},
		TaskType:             "RETRIEVAL_QUERY",
		OutputDimensionality: g.dimensions,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini query embed request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:embedContent", g.baseURL, g.model)
	resp, err := g.doWithRetry(ctx, endpoint, bodyBytes)
	if err != nil {
		return nil, err
	}
	if resp.Embedding == nil || len(resp.Embedding.Values) != g.dimensions {
		return nil, fmt.Errorf("gemini returned invalid query embedding dimensions")
	}
	return resp.Embedding.Values, nil
}

func (g *GeminiEmbedder) doWithRetry(ctx context.Context, endpoint string, bodyBytes []byte) (geminiEmbedResponse, error) {
	rateRetries := 0
	errRetries := 0

	for {
		if err := g.waitTurn(ctx); err != nil {
			return geminiEmbedResponse{}, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return geminiEmbedResponse{}, fmt.Errorf("build gemini embed request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", g.apiKey)

		resp, err := g.httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return geminiEmbedResponse{}, ctx.Err()
			}
			if errRetries >= g.maxRetries {
				return geminiEmbedResponse{}, fmt.Errorf("call gemini embed: %w", err)
			}
			backoff := g.backoffBase * (1 << errRetries)
			errRetries++
			if !sleepEmbedCtx(ctx, backoff) {
				return geminiEmbedResponse{}, ctx.Err()
			}
			continue
		}

		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			return geminiEmbedResponse{}, fmt.Errorf("read gemini embed response: %w", readErr)
		}

		// FR-29: On 429, wait and retry instead of failing the document.
		if resp.StatusCode == http.StatusTooManyRequests {
			if rateRetries >= 5 {
				return geminiEmbedResponse{}, errors.New("gemini embed rate limited after repeated retries")
			}
			pause := parseEmbedRetryAfter(resp.Header.Get("Retry-After"))
			if pause <= 0 {
				pause = g.rateLimitPause
			}
			rateRetries++
			if !sleepEmbedCtx(ctx, pause) {
				return geminiEmbedResponse{}, ctx.Err()
			}
			continue
		}

		if resp.StatusCode >= 500 && errRetries < g.maxRetries {
			backoff := g.backoffBase * (1 << errRetries)
			errRetries++
			if !sleepEmbedCtx(ctx, backoff) {
				return geminiEmbedResponse{}, ctx.Err()
			}
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return geminiEmbedResponse{}, fmt.Errorf("gemini embed returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}

		var parsed geminiEmbedResponse
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return geminiEmbedResponse{}, fmt.Errorf("decode gemini embed response: %w", err)
		}
		if parsed.Error != nil {
			return geminiEmbedResponse{}, fmt.Errorf("gemini embed error (%d %s): %s", parsed.Error.Code, parsed.Error.Status, parsed.Error.Message)
		}
		return parsed, nil
	}
}

func (g *GeminiEmbedder) waitTurn(ctx context.Context) error {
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

func sleepEmbedCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func parseEmbedRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	return 0
}
