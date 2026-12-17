package repositories

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
)

func TestPostgresAuthAndDocumentRepository_Flow(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping Postgres integration test")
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

	authRepo := NewPostgresAuthRepository(pool)
	docRepo := NewPostgresDocumentRepository(pool)

	userA, err := authRepo.RegisterUserWithWorkspace(ctx, "alice", "hash_a")
	require.NoError(t, err)
	require.Equal(t, domain.RoleOwner, userA.Role)

	userB, err := authRepo.RegisterUserWithWorkspace(ctx, "bob", "hash_b")
	require.NoError(t, err)
	require.NotEqual(t, userA.WorkspaceID, userB.WorkspaceID)

	doc, err := docRepo.CreateDocument(ctx, domain.Document{
		WorkspaceID: userA.WorkspaceID,
		UploadedBy:  userA.ID,
		Filename:    "guide.pdf",
		StoredPath:  "docuask/ws/guide.pdf",
		ContentType: domain.ContentTypePDF,
		SizeBytes:   123,
		SHA256:      "sha_abc",
	})
	require.NoError(t, err)
	require.Equal(t, domain.DocStatusUploaded, doc.Status)

	// Workspace B cannot read or delete Workspace A's document.
	_, err = docRepo.GetDocument(ctx, userB.WorkspaceID, doc.ID)
	require.ErrorIs(t, err, domain.ErrDocumentNotFound)
	_, err = docRepo.DeleteDocument(ctx, userB.WorkspaceID, doc.ID)
	require.ErrorIs(t, err, domain.ErrDocumentNotFound)

	// ClaimNextDocument claims once.
	claimed, err := docRepo.ClaimNextDocument(ctx)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	require.Equal(t, doc.ID, claimed.ID)
	require.Equal(t, domain.DocStatusProcessing, claimed.Status)

	none, err := docRepo.ClaimNextDocument(ctx)
	require.NoError(t, err)
	require.Nil(t, none)

	// SaveChunksAndMarkReady stores chunks and sets ready.
	emb := infrastructure.NewFakeEmbedder(768)
	chunks := []domain.TextChunk{{Page: 1, Position: 0, Content: "Probation is 90 days."}}
	vecs, err := emb.Embed(ctx, []string{chunks[0].Content})
	require.NoError(t, err)

	require.NoError(t, docRepo.SaveChunksAndMarkReady(ctx, doc.ID, userA.WorkspaceID, 1, emb.Model(), chunks, vecs))

	readyDoc, err := docRepo.GetDocument(ctx, userA.WorkspaceID, doc.ID)
	require.NoError(t, err)
	require.Equal(t, domain.DocStatusReady, readyDoc.Status)
	require.Equal(t, 1, readyDoc.PageCount)
	require.Equal(t, 1, readyDoc.ChunkCount)
}
