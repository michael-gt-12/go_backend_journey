package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
)

type stubConvRepo struct {
	nextID        int
	conversations map[string]string
	messages      map[string][]domain.Message
	saved         []domain.SaveAskExchangeParams
}

func newStubConvRepo() *stubConvRepo {
	return &stubConvRepo{
		conversations: make(map[string]string),
		messages:      make(map[string][]domain.Message),
	}
}

func (r *stubConvRepo) EnsureConversation(_ context.Context, userID, conversationID, _ string) (string, error) {
	if conversationID == "" {
		r.nextID++
		id := "conv_" + string(rune('0'+r.nextID))
		r.conversations[id] = userID
		return id, nil
	}
	owner, ok := r.conversations[conversationID]
	if !ok || owner != userID {
		return "", domain.ErrConversationNotFound
	}
	return conversationID, nil
}

func (r *stubConvRepo) SaveAskExchange(_ context.Context, params domain.SaveAskExchangeParams) (string, error) {
	r.saved = append(r.saved, params)
	r.messages[params.ConversationID] = append(r.messages[params.ConversationID],
		domain.Message{Role: "user", Content: params.Question, StandaloneQuestion: params.StandaloneQuestion},
		domain.Message{Role: "assistant", Content: params.Answer, Citations: params.Citations, Warning: params.Warning},
	)
	return "msg_" + string(rune('0'+len(r.saved))), nil
}

func (r *stubConvRepo) ListConversations(_ context.Context, _ string, _ domain.ConversationFilter) ([]domain.Conversation, int64, error) {
	return nil, 0, nil
}

func (r *stubConvRepo) GetConversation(_ context.Context, _, _ string) (domain.ConversationDetail, error) {
	return domain.ConversationDetail{}, nil
}

func (r *stubConvRepo) GetRecentMessages(_ context.Context, _, conversationID string, limit int) ([]domain.Message, error) {
	msgs := r.messages[conversationID]
	if len(msgs) > limit {
		return msgs[len(msgs)-limit:], nil
	}
	return msgs, nil
}

type countingFakeLLM struct {
	*infrastructure.FakeClient
	calls int
}

func (c *countingFakeLLM) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	c.calls++
	return c.FakeClient.Complete(ctx, req)
}

func TestAskUsecase_Cases(t *testing.T) {
	sampleChunks := []domain.SearchResult{
		{
			ChunkID:      "chk_1",
			DocumentID:   "doc_1",
			DocumentName: "The risk of AI.pdf",
			Page:         1,
			Position:     0,
			Score:        0.78,
			Text:         "Inaccurate responses are called hallucinations.",
		},
	}

	t.Run("valid cited answer and follow-up rewrite", func(t *testing.T) {
		convRepo := newStubConvRepo()
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), infrastructure.NewFakeClient(), AskConfig{})

		res, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"})
		require.NoError(t, err)
		require.Nil(t, res.Warning)
		require.Len(t, res.Citations, 1)
		require.Nil(t, convRepo.saved[0].StandaloneQuestion)

		// Follow-up in same conversation triggers query rewrite (FR-51).
		_, err = uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{
			Question:       "How do we prevent them?",
			ConversationID: res.ConversationID,
		})
		require.NoError(t, err)
		require.NotNil(t, convRepo.saved[1].StandaloneQuestion)
	})

	t.Run("no context refusal skips LLM", func(t *testing.T) {
		convRepo := newStubConvRepo()
		llm := &countingFakeLLM{FakeClient: infrastructure.NewFakeClient()}
		uc := NewAskUsecase(&stubSearchRepo{results: nil}, convRepo, infrastructure.NewFakeEmbedder(768), llm, AskConfig{})

		res, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "Who won the World Cup?"})
		require.NoError(t, err)
		require.Equal(t, domain.RefusalAnswer, res.Answer)
		require.Empty(t, res.Citations)
		require.Nil(t, res.Warning)
		require.Equal(t, 0, llm.calls)
	})

	t.Run("malformed JSON retries once and returns 502 without saving", func(t *testing.T) {
		convRepo := newStubConvRepo()
		llm := &countingFakeLLM{FakeClient: &infrastructure.FakeClient{CannedContent: "{not-json", Model: "fake"}}
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), llm, AskConfig{})

		_, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"})
		require.ErrorIs(t, err, domain.ErrInvalidLLMOutput)
		require.Equal(t, 2, llm.calls)
		require.Empty(t, convRepo.saved)
	})

	t.Run("invalid citation numbers dropped while valid ones kept", func(t *testing.T) {
		convRepo := newStubConvRepo()
		llm := &infrastructure.FakeClient{
			CannedContent: `{"answer":"Hallucinations are inaccurate outputs [1].","cited":[1,99,0]}`,
			Model:         "fake",
		}
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), llm, AskConfig{})

		res, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"})
		require.NoError(t, err)
		require.Nil(t, res.Warning)
		require.Len(t, res.Citations, 1)
	})

	t.Run("non-refusal with no valid citations returns ungrounded warning", func(t *testing.T) {
		convRepo := newStubConvRepo()
		llm := &infrastructure.FakeClient{
			CannedContent: `{"answer":"AI systems can hallucinate.","cited":[99]}`,
			Model:         "fake",
		}
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), llm, AskConfig{})

		res, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"})
		require.NoError(t, err)
		require.Empty(t, res.Citations)
		require.NotNil(t, res.Warning)
		require.Equal(t, domain.WarningUngrounded, *res.Warning)
	})

	t.Run("streaming tokens, citations, and client disconnect cancellation (FR-47, FR-48, FR-49)", func(t *testing.T) {
		convRepo := newStubConvRepo()
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), infrastructure.NewFakeClient(), AskConfig{})

		var tokens []string
		var gotCitations []domain.Citation
		var gotDone bool

		err := uc.AskStream(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"}, StreamCallbacks{
			OnToken:     func(tok string) error { tokens = append(tokens, tok); return nil },
			OnCitations: func(cites []domain.Citation, warn *string) error { gotCitations = cites; require.Nil(t, warn); return nil },
			OnDone:      func(cid, mid string) error { gotDone = cid != "" && mid != ""; return nil },
		})
		require.NoError(t, err)
		require.NotEmpty(t, tokens)
		require.Len(t, gotCitations, 1)
		require.True(t, gotDone)

		// Slow stream cancelled when client disconnects (FR-48).
		slowLLM := &infrastructure.FakeClient{
			StreamTokens: []string{"one ", "two ", "three ", "four"},
			TokenDelay:   40 * time.Millisecond,
		}
		slowUC := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, newStubConvRepo(), infrastructure.NewFakeEmbedder(768), slowLLM, AskConfig{})
		ctx, cancel := context.WithTimeout(context.Background(), 55*time.Millisecond)
		defer cancel()

		var received int
		err = slowUC.AskStream(ctx, "ws_1", "usr_1", domain.AskInput{Question: "slow?"}, StreamCallbacks{
			OnToken: func(_ string) error { received++; return nil },
		})
		require.Error(t, err)
		require.Less(t, received, 4, "stream must stop when client context cancels")
	})
}
