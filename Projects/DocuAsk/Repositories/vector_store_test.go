package repositories

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	infrastructure "docuask/Infrastructure"
)

func TestPgvector_StoreAndRetrieveNearestNeighbour(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping pgvector integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx))

	cleanup := func() {
		_, _ = pool.Exec(context.Background(), "TRUNCATE TABLE messages, conversations, chunks, documents, refresh_tokens, users, workspaces RESTART IDENTITY CASCADE")
	}
	cleanup()
	t.Cleanup(func() {
		cleanup()
		pool.Close()
	})

	var wsID, userID, docID string
	err = pool.QueryRow(ctx, `INSERT INTO workspaces (name) VALUES ('test-ws') RETURNING id::text`).Scan(&wsID)
	require.NoError(t, err)
	err = pool.QueryRow(ctx, `INSERT INTO users (workspace_id, username, password_hash, role) VALUES ($1, 'alice', 'hash', 'owner') RETURNING id::text`, wsID).Scan(&userID)
	require.NoError(t, err)
	err = pool.QueryRow(ctx, `
		INSERT INTO documents (workspace_id, uploaded_by, filename, stored_path, content_type, size_bytes, sha256, status)
		VALUES ($1, $2, 'handbook.txt', 'uuid_handbook.txt', 'txt', 100, 'sha_test_1', 'ready')
		RETURNING id::text
	`, wsID, userID).Scan(&docID)
	require.NoError(t, err)

	emb := infrastructure.NewFakeEmbedder(768)
	store := NewVectorStore(pool)

	texts := []string{
		"The probation period for new employees is 90 days from start date.",
		"Annual leave policy grants 20 paid vacation days per calendar year.",
		"Webhook signatures use HMAC SHA-256 with a timestamp header.",
	}
	vecs, err := emb.Embed(ctx, texts)
	require.NoError(t, err)
	for i, txt := range texts {
		_, err := store.InsertChunk(ctx, docID, wsID, 1, i, txt, emb.Model(), vecs[i])
		require.NoError(t, err)
	}

	qVecs, err := emb.Embed(ctx, []string{"How long is the probation period for new employees?"})
	require.NoError(t, err)

	results, err := store.SearchNearest(ctx, wsID, emb.Model(), qVecs[0], 1)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, texts[0], results[0].Content)
	require.Greater(t, results[0].Score, 0.0)

	// FR-31: Startup dimension check passes on 768 and fails on mismatch.
	require.NoError(t, store.CheckEmbeddingDimension(ctx, 768))
	require.Error(t, store.CheckEmbeddingDimension(ctx, 1536))

	// FR-35: SearchChunks returns ready chunks in same workspace and isolates other workspaces.
	searchRes, err := store.SearchChunks(ctx, wsID, emb.Model(), qVecs[0], 5, 0.0)
	require.NoError(t, err)
	require.NotEmpty(t, searchRes)
	require.Equal(t, "handbook.txt", searchRes[0].DocumentName)
	require.Equal(t, texts[0], searchRes[0].Text)

	otherRes, err := store.SearchChunks(ctx, "00000000-0000-0000-0000-000000000000", emb.Model(), qVecs[0], 5, 0.0)
	require.NoError(t, err)
	require.Empty(t, otherRes)
}
