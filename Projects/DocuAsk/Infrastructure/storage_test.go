package infrastructure

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type storageRoundTripFunc func(*http.Request) (*http.Response, error)

func (f storageRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestLocalObjectStore_Lifecycle(t *testing.T) {
	store, err := NewLocalObjectStore(t.TempDir())
	require.NoError(t, err)

	ctx := context.Background()
	key := "ws_1/doc_1.txt"
	payload := []byte("hello local store")

	require.NoError(t, store.Put(ctx, key, payload))

	got, err := store.Get(ctx, key)
	require.NoError(t, err)
	require.Equal(t, payload, got)

	require.NoError(t, store.Delete(ctx, key))
	require.NoError(t, store.Delete(ctx, key)) // idempotent

	// Path traversal must be rejected.
	require.Error(t, store.Put(ctx, "../../etc/passwd", payload))
}

func TestCloudinaryObjectStore_PutGetDelete(t *testing.T) {
	store, err := NewCloudinaryObjectStore("demo-cloud", "key-123", "secret-456", 5*time.Second)
	require.NoError(t, err)

	var seenUpload, seenGet, seenDelete bool
	store.httpClient = &http.Client{
		Transport: storageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1_1/demo-cloud/raw/upload":
				seenUpload = true
				require.Equal(t, http.MethodPost, r.Method)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"public_id":"ws_1/doc_1.pdf"}`)),
				}, nil
			case "/v1_1/demo-cloud/raw/download":
				seenGet = true
				require.Equal(t, http.MethodGet, r.Method)
				require.Equal(t, "ws_1/doc_1.pdf", r.URL.Query().Get("public_id"))
				require.Equal(t, "upload", r.URL.Query().Get("type"))
				require.NotEmpty(t, r.URL.Query().Get("signature"))
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString("pdf-bytes")),
				}, nil
			case "/v1_1/demo-cloud/raw/destroy":
				seenDelete = true
				require.Equal(t, http.MethodPost, r.Method)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(`{"result":"ok"}`)),
				}, nil
			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
				return nil, nil
			}
		}),
	}

	ctx := context.Background()
	require.NoError(t, store.Put(ctx, "ws_1/doc_1.pdf", []byte("pdf-bytes")))
	got, err := store.Get(ctx, "ws_1/doc_1.pdf")
	require.NoError(t, err)
	require.Equal(t, []byte("pdf-bytes"), got)
	require.NoError(t, store.Delete(ctx, "ws_1/doc_1.pdf"))

	require.True(t, seenUpload && seenGet && seenDelete)
}
