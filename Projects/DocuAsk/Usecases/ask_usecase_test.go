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
	saved         []domain.SaveAskExchangeParams
}

func newStubConvRepo() *stubConvRepo {
	return &stubConvRepo{conversations: make(map[string]string)}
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

func (r *stubConvRepo) SaveAskExchange(_ context.Context, params domain.SaveAskExchangeParams) error {
	r.saved = append(r.saved, params)
	return nil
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

	t.Run("valid cited answer", func(t *testing.T) {
		convRepo := newStubConvRepo()
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), infrastructure.NewFakeClient(), AskConfig{})

		res, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"})
		require.NoError(t, err)
		require.Nil(t, res.Warning)
		require.Len(t, res.Citations, 1)
		require.Equal(t, "chk_1", res.Citations[0].ChunkID)
		require.Equal(t, 1, res.Citations[0].Page)
		require.Len(t, convRepo.saved, 1)
		require.Len(t, convRepo.saved[0].Retrieved, 1)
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
		require.Equal(t, 0, llm.calls, "LLM must not be called when no chunks meet ASK_MIN_SCORE")
		require.Len(t, convRepo.saved, 1)
	})

	t.Run("malformed JSON retries once and returns 502 without saving", func(t *testing.T) {
		convRepo := newStubConvRepo()
		llm := &countingFakeLLM{FakeClient: &infrastructure.FakeClient{CannedContent: "{not-json", Model: "fake"}}
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), llm, AskConfig{})

		_, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What are hallucinations?"})
		require.ErrorIs(t, err, domain.ErrInvalidLLMOutput)
		require.Equal(t, 2, llm.calls, "should retry once on malformed JSON")
		require.Empty(t, convRepo.saved, "invalid output must save nothing")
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
		require.Equal(t, "chk_1", res.Citations[0].ChunkID)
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
		require.Equal(t, "AI systems can hallucinate.", res.Answer)
		require.Empty(t, res.Citations)
		require.NotNil(t, res.Warning)
		require.Equal(t, domain.WarningUngrounded, *res.Warning)
		require.Len(t, convRepo.saved, 1)
		require.NotNil(t, convRepo.saved[0].Warning)
	})

	t.Run("LLM refusal returns no warning and empty citations", func(t *testing.T) {
		convRepo := newStubConvRepo()
		llm := &infrastructure.FakeClient{
			CannedContent: `{"answer":"I could not find this in the documents.","cited":[]}`,
			Model:         "fake",
		}
		uc := NewAskUsecase(&stubSearchRepo{results: sampleChunks}, convRepo, infrastructure.NewFakeEmbedder(768), llm, AskConfig{LLMTimeout: 5 * time.Second})

		res, err := uc.Ask(context.Background(), "ws_1", "usr_1", domain.AskInput{Question: "What is the price?"})
		require.NoError(t, err)
		require.Equal(t, domain.RefusalAnswer, res.Answer)
		require.Empty(t, res.Citations)
		require.Nil(t, res.Warning)
	})
}
