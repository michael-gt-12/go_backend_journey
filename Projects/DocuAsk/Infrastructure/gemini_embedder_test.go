package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGeminiEmbedder_BatchAndQueryTaskTypes(t *testing.T) {
	emb, err := newGeminiEmbedderWithBaseURL("https://gemini.test", "test-key", "gemini-embedding-001", 3, 6000, 5*time.Second)
	require.NoError(t, err)

	emb.httpClient = &http.Client{
		Transport: storageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			require.Equal(t, "test-key", r.Header.Get("x-goog-api-key"))
			switch r.URL.Path {
			case "/v1beta/models/gemini-embedding-001:batchEmbedContents":
				var req geminiBatchEmbedRequest
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				require.Len(t, req.Requests, 2)
				require.Equal(t, "RETRIEVAL_DOCUMENT", req.Requests[0].TaskType)
				require.Equal(t, 3, req.Requests[0].OutputDimensionality)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"embeddings":[{"values":[0.1,0.2,0.3]},{"values":[0.4,0.5,0.6]}]}`)),
				}, nil

			case "/v1beta/models/gemini-embedding-001:embedContent":
				var req geminiEmbedRequest
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				require.Equal(t, "RETRIEVAL_QUERY", req.TaskType)
				require.Equal(t, 3, req.OutputDimensionality)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"embedding":{"values":[0.7,0.8,0.9]}}`)),
				}, nil

			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
				return nil, nil
			}
		}),
	}

	vecs, err := emb.Embed(context.Background(), []string{"doc1", "doc2"})
	require.NoError(t, err)
	require.Len(t, vecs, 2)
	require.Equal(t, []float32{0.1, 0.2, 0.3}, vecs[0])

	qVec, err := emb.EmbedQuery(context.Background(), "search query")
	require.NoError(t, err)
	require.Equal(t, []float32{0.7, 0.8, 0.9}, qVec)
}

func TestGeminiEmbedder_RetriesOn429And500(t *testing.T) {
	emb, err := newGeminiEmbedderWithBaseURL("https://gemini.test", "test-key", "gemini-embedding-001", 2, 6000, 5*time.Second)
	require.NoError(t, err)
	emb.backoffBase = 5 * time.Millisecond
	emb.rateLimitPause = 5 * time.Millisecond

	calls := 0
	emb.httpClient = &http.Client{
		Transport: storageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     http.Header{"Retry-After": []string{""}},
					Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":429}}`)),
				}, nil
			}
			if calls == 2 {
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":500}}`)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{"embedding":{"values":[0.5,0.5]}}`)),
			}, nil
		}),
	}

	vec, err := emb.EmbedQuery(context.Background(), "retry test")
	require.NoError(t, err)
	require.Equal(t, []float32{0.5, 0.5}, vec)
	require.Equal(t, 3, calls)
}
