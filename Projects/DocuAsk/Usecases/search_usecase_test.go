package usecases

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
)

type stubSearchRepo struct {
	lastWorkspaceID string
	lastModel       string
	lastK           int
	lastMinScore    float64
	results         []domain.SearchResult
}

func (r *stubSearchRepo) SearchChunks(_ context.Context, workspaceID, embedModel string, _ []float32, k int, minScore float64) ([]domain.SearchResult, error) {
	r.lastWorkspaceID = workspaceID
	r.lastModel = embedModel
	r.lastK = k
	r.lastMinScore = minScore
	return r.results, nil
}

func TestSearchUsecase_ValidationAndDefaults(t *testing.T) {
	repo := &stubSearchRepo{
		results: []domain.SearchResult{
			{ChunkID: "c1", DocumentID: "d1", DocumentName: "guide.pdf", Page: 2, Position: 3, Score: 0.85, Text: "Answer"},
		},
	}
	uc := NewSearchUsecase(repo, infrastructure.NewFakeEmbedder(768), 5*time.Second, 5*time.Second)

	_, err := uc.Search(context.Background(), "ws_1", domain.SearchFilter{Query: "   "})
	require.ErrorIs(t, err, domain.ErrInvalidSearchQuery)

	_, err = uc.Search(context.Background(), "ws_1", domain.SearchFilter{Query: strings.Repeat("a", 1001)})
	require.ErrorIs(t, err, domain.ErrInvalidSearchQuery)

	_, err = uc.Search(context.Background(), "ws_1", domain.SearchFilter{Query: "ok", K: 11})
	require.ErrorIs(t, err, domain.ErrInvalidSearchQuery)

	res, err := uc.Search(context.Background(), "ws_1", domain.SearchFilter{Query: "probation period"})
	require.NoError(t, err)
	require.Len(t, res, 1)
	require.Equal(t, "ws_1", repo.lastWorkspaceID)
	require.Equal(t, "fake-embed-v1", repo.lastModel)
	require.Equal(t, 5, repo.lastK)
	require.Equal(t, 0.0, repo.lastMinScore)
}
