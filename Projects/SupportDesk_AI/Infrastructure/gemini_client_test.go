package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "supportdesk_ai/Domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGeminiClient_Complete_Success(t *testing.T) {
	client, err := newGeminiClientWithBaseURL("https://gemini.test", "test-api-key", "gemini-3.5-flash-lite", 6000, 5*time.Second)
	require.NoError(t, err)

	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/v1beta/models/gemini-3.5-flash-lite:generateContent", r.URL.Path)
			require.Equal(t, "test-api-key", r.Header.Get("x-goog-api-key"))

			var reqBody geminiRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
			require.Equal(t, "application/json", reqBody.GenerationConfig.ResponseMimeType)
			require.NotNil(t, reqBody.SystemInstruction)

			body := `{"candidates":[{"content":{"parts":[{"text":"{\"category\":\"billing\",\"priority\":\"high\",\"summary\":\"Double charge\",\"suggested_reply\":\"We will refund you.\",\"confidence\":0.95}"}]}}]}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewBufferString(body)),
			}, nil
		}),
	}

	resp, err := client.Complete(context.Background(), domain.Request{
		System:      "system prompt",
		Prompt:      "ticket prompt",
		Temperature: 0,
	})
	require.NoError(t, err)
	require.Equal(t, "gemini-3.5-flash-lite", resp.Model)
	require.Contains(t, resp.Content, `"category":"billing"`)
}

func TestGeminiClient_Complete_RateLimited(t *testing.T) {
	client, err := newGeminiClientWithBaseURL("https://gemini.test", "test-api-key", "gemini-3.5-flash-lite", 6000, 5*time.Second)
	require.NoError(t, err)

	client.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     http.Header{"Retry-After": []string{"12"}},
				Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":429,"message":"Resource exhausted"}}`)),
			}, nil
		}),
	}

	_, err = client.Complete(context.Background(), domain.Request{Prompt: "hello"})
	require.Error(t, err)
	require.True(t, errors.Is(err, domain.ErrRateLimited))

	var rlErr *domain.RateLimitError
	require.ErrorAs(t, err, &rlErr)
	require.Equal(t, 12*time.Second, rlErr.RetryAfter)
}

func TestGeminiClient_RequiresAPIKey(t *testing.T) {
	_, err := NewGeminiClient("", "gemini-3.5-flash-lite", 10, 5*time.Second)
	require.Error(t, err)
}
