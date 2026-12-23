package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "llmgateway/Domain"
)

func TestFakeClient_DeterministicAndMaxTokens(t *testing.T) {
	c := NewFakeClient()
	req := domain.Request{
		Model: "fake",
		Messages: []domain.Message{
			{Role: "system", Content: "Be concise."},
			{Role: "user", Content: "Hello world"},
		},
		Temperature: 0,
		MaxTokens:   100,
	}

	resp1, err := c.Complete(context.Background(), req)
	require.NoError(t, err)
	resp2, err := c.Complete(context.Background(), req)
	require.NoError(t, err)

	require.Equal(t, resp1, resp2)
	require.Contains(t, resp1.Content, "Hello world")
	require.Greater(t, resp1.InputTokens, 0)
	require.Greater(t, resp1.OutputTokens, 0)

	// Respects MaxTokens cap.
	shortReq := req
	shortReq.MaxTokens = 2
	shortResp, err := c.Complete(context.Background(), shortReq)
	require.NoError(t, err)
	require.LessOrEqual(t, len([]rune(shortResp.Content)), 8)
}

func TestGeminiClient_SuccessAndTypedErrors(t *testing.T) {
	t.Run("success extracts text and usage metadata", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Contains(t, r.URL.Path, "/models/gemini-3.5-flash-lite:generateContent")

			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.NotNil(t, body["systemInstruction"])

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"candidates":[{"content":{"parts":[{"text":"Circuit breaker prevents cascading failures."}]}}],
				"usageMetadata":{"promptTokenCount":14,"candidatesTokenCount":9}
			}`))
		}))
		defer srv.Close()

		c := NewGeminiClient("test-key", srv.URL, 0, 5*time.Second)
		resp, err := c.Complete(context.Background(), domain.Request{
			Model: "gemini-3.5-flash-lite",
			Messages: []domain.Message{
				{Role: "system", Content: "Be concise."},
				{Role: "user", Content: "What is a circuit breaker?"},
			},
			Temperature: 0,
			MaxTokens:   128,
		})
		require.NoError(t, err)
		require.Equal(t, "Circuit breaker prevents cascading failures.", resp.Content)
		require.Equal(t, 14, resp.InputTokens)
		require.Equal(t, 9, resp.OutputTokens)
	})

	t.Run("429 and 5xx are retryable; 400 is permanent", func(t *testing.T) {
		for _, code := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(code)
			}))
			c := NewGeminiClient("test-key", srv.URL, 0, 5*time.Second)
			_, err := c.Complete(context.Background(), domain.Request{
				Model:    "gemini-3.5-flash-lite",
				Messages: []domain.Message{{Role: "user", Content: "hi"}},
			})
			srv.Close()
			require.Error(t, err)
			require.True(t, domain.IsRetryable(err), "status %d should be retryable", code)
			require.False(t, domain.IsPermanent(err))
		}

		srv400 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer srv400.Close()
		c := NewGeminiClient("test-key", srv400.URL, 0, 5*time.Second)
		_, err := c.Complete(context.Background(), domain.Request{
			Model:    "gemini-3.5-flash-lite",
			Messages: []domain.Message{{Role: "user", Content: "hi"}},
		})
		require.Error(t, err)
		require.True(t, domain.IsPermanent(err))
		require.False(t, domain.IsRetryable(err))
	})
}
