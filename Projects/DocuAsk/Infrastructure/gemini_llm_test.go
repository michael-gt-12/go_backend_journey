package infrastructure

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
)

func TestGeminiClient_CompleteAndRateLimit(t *testing.T) {
	client, err := newGeminiClientWithBaseURL("https://gemini.test", "test-key", "gemini-3.5-flash-lite", 6000, 5*time.Second)
	require.NoError(t, err)
	client.rateLimitPause = 5 * time.Millisecond
	client.maxRateRetries = 1

	calls := 0
	client.httpClient = &http.Client{
		Transport: storageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"candidates":[{"content":{"parts":[{"text":"{\"answer\":\"42\",\"cited\":[1]}"}]}}]}`)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     http.Header{"Retry-After": []string{"10"}},
				Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":429}}`)),
			}, nil
		}),
	}

	resp, err := client.Complete(context.Background(), domain.Request{System: "sys", Prompt: "q"})
	require.NoError(t, err)
	require.Equal(t, `{"answer":"42","cited":[1]}`, resp.Content)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = client.Complete(ctx, domain.Request{Prompt: "q2"})
	require.ErrorIs(t, err, domain.ErrRateLimited)
}

func TestGeminiClient_StreamSSE(t *testing.T) {
	client, err := newGeminiClientWithBaseURL("https://gemini.test", "test-key", "gemini-3.5-flash-lite", 6000, 5*time.Second)
	require.NoError(t, err)

	sseBody := "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hello \"}]}}]}\n\n" +
		"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"world [1].\"}]}}]}\n\n"

	client.httpClient = &http.Client{
		Transport: storageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, "/v1beta/models/gemini-3.5-flash-lite:streamGenerateContent", r.URL.Path)
			require.Equal(t, "sse", r.URL.Query().Get("alt"))
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(bytes.NewBufferString(sseBody)),
			}, nil
		}),
	}

	var tokens []string
	err = client.Stream(context.Background(), domain.Request{System: "sys", Prompt: "q"}, func(tok string) error {
		tokens = append(tokens, tok)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"Hello ", "world [1]."}, tokens)
}
