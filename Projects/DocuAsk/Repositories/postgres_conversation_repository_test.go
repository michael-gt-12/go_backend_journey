package repositories

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
)

func TestPostgresConversationRepository_IsolationAndSaveExchange(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping Postgres conversation integration test")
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
	userA, err := authRepo.RegisterUserWithWorkspace(ctx, "conv_alice", "hash_a")
	require.NoError(t, err)
	userB, err := authRepo.RegisterUserWithWorkspace(ctx, "conv_bob", "hash_b")
	require.NoError(t, err)

	convRepo := NewPostgresConversationRepository(pool)
	convID, err := convRepo.EnsureConversation(ctx, userA.ID, "", "What is AI risk?")
	require.NoError(t, err)
	require.NotEmpty(t, convID)

	// User B cannot access User A's conversation.
	_, err = convRepo.EnsureConversation(ctx, userB.ID, convID, "ignored")
	require.ErrorIs(t, err, domain.ErrConversationNotFound)

	msgID, err := convRepo.SaveAskExchange(ctx, domain.SaveAskExchangeParams{
		ConversationID: convID,
		Question:       "What is AI risk?",
		Answer:         "Hallucinations are one risk [1].",
		Retrieved:      []domain.RetrievedChunkRecord{{ChunkID: "chk_1", Score: 0.88}},
		Citations:      []domain.Citation{{ChunkID: "chk_1", DocumentID: "doc_1", DocumentName: "The risk of AI.pdf", Page: 1, Snippet: "hallucinations"}},
		PromptVersion:  "v1",
		LLMModel:       "fake-ask-v1",
		EmbedModel:     "fake-embed-v1",
		RetrievalMS:    12,
		LLMMS:          45,
	})
	require.NoError(t, err)
	require.NotEmpty(t, msgID)

	convs, total, err := convRepo.ListConversations(ctx, userA.ID, domain.ConversationFilter{Page: 1, Limit: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, convs, 1)

	detail, err := convRepo.GetConversation(ctx, userA.ID, convID)
	require.NoError(t, err)
	require.Len(t, detail.Messages, 2)

	// User B cannot read User A's conversation.
	_, err = convRepo.GetConversation(ctx, userB.ID, convID)
	require.ErrorIs(t, err, domain.ErrConversationNotFound)

	recent, err := convRepo.GetRecentMessages(ctx, userA.ID, convID, 6)
	require.NoError(t, err)
	require.Len(t, recent, 2)
}
