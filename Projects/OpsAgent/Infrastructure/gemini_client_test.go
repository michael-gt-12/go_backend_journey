package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "opsagent/Domain"
)

func TestGeminiClient_FunctionCallingAndThoughtSignature(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))

		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(`{
				"candidates":[{
					"content":{
						"role":"model",
						"parts":[{
							"thoughtSignature":"sig_abc_123",
							"functionCall":{"name":"get_order","args":{"order_number":1042}}
						}]
					}
				}],
				"usageMetadata":{"promptTokenCount":20,"candidatesTokenCount":10}
			}`))
			return
		}

		// Turn 2 must preserve thoughtSignature verbatim inside contents[1] (FR-13).
		rawBody, _ := json.Marshal(body)
		require.Contains(t, string(rawBody), `"thoughtSignature":"sig_abc_123"`)
		require.Contains(t, string(rawBody), `"functionResponse"`)

		_, _ = w.Write([]byte(`{
			"candidates":[{
				"content":{"role":"model","parts":[{"text":"Order 1042 is shipped."}]}
			}],
			"usageMetadata":{"promptTokenCount":35,"candidatesTokenCount":8}
		}`))
	}))
	defer srv.Close()

	c := NewGeminiClient("test-key", "gemini-3.5-flash-lite", srv.URL, 5*time.Second)

	resp1, err := c.Complete(context.Background(), domain.Request{
		System:   "You are OpsAgent.",
		Messages: []domain.Message{{Role: "user", Content: "Where is order 1042?"}},
		Tools: []domain.ToolSpec{{
			Name:        "get_order",
			Description: "Look up an order",
			Schema:      json.RawMessage(`{"type":"object","properties":{"order_number":{"type":"integer"}},"required":["order_number"]}`),
		}},
	})
	require.NoError(t, err)
	require.Len(t, resp1.ToolCalls, 1)
	require.Equal(t, "get_order", resp1.ToolCalls[0].Name)
	require.NotNil(t, resp1.Raw)

	resp2, err := c.Complete(context.Background(), domain.Request{
		System: "You are OpsAgent.",
		Messages: []domain.Message{
			{Role: "user", Content: "Where is order 1042?"},
			{Role: "assistant", ToolCalls: resp1.ToolCalls, Raw: resp1.Raw},
			{Role: "tool", ToolResult: &domain.ToolResult{CallID: resp1.ToolCalls[0].ID, Name: "get_order", Content: `{"status":"shipped"}`}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, "Order 1042 is shipped.", resp2.Content)
	require.Equal(t, 35, resp2.InputTokens)
}

func TestGeminiClient_RetriesAndReturnsUpstreamUnavailable(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := NewGeminiClient("test-key", "gemini-3.5-flash-lite", srv.URL, 2*time.Second)
	c.retryDelay = time.Millisecond

	_, err := c.Complete(context.Background(), domain.Request{
		Messages: []domain.Message{{Role: "user", Content: "hi"}},
	})
	require.ErrorIs(t, err, domain.ErrUpstreamUnavailable)
	require.Equal(t, int32(3), atomic.LoadInt32(&attempts))
}
