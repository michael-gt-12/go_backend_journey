package usecases

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domain "docuask/Domain"
)

// SearchUsecase performs semantic chunk search scoped to a workspace.
type SearchUsecase interface {
	Search(ctx context.Context, workspaceID string, filter domain.SearchFilter) ([]domain.SearchResult, error)
}

type searchUsecase struct {
	repo         domain.SearchRepository
	embedder     domain.Embedder
	embedTimeout time.Duration
	dbTimeout    time.Duration
}

// NewSearchUsecase creates a SearchUsecase.
func NewSearchUsecase(
	repo domain.SearchRepository,
	embedder domain.Embedder,
	embedTimeout time.Duration,
	dbTimeout time.Duration,
) SearchUsecase {
	if embedTimeout <= 0 {
		embedTimeout = 30 * time.Second
	}
	if dbTimeout <= 0 {
		dbTimeout = 5 * time.Second
	}
	return &searchUsecase{
		repo:         repo,
		embedder:     embedder,
		embedTimeout: embedTimeout,
		dbTimeout:    dbTimeout,
	}
}

func (u *searchUsecase) Search(ctx context.Context, workspaceID string, filter domain.SearchFilter) ([]domain.SearchResult, error) {
	q := strings.TrimSpace(filter.Query)
	if n := utf8.RuneCountInString(q); n < 1 || n > 1000 {
		return nil, fmt.Errorf("%w: q must be 1-1000 characters", domain.ErrInvalidSearchQuery)
	}
	if filter.K == 0 {
		filter.K = 5
	}
	if filter.K < 1 || filter.K > 10 {
		return nil, fmt.Errorf("%w: k must be between 1 and 10", domain.ErrInvalidSearchQuery)
	}
	if filter.MinScore < -1.0 || filter.MinScore > 1.0 {
		return nil, fmt.Errorf("%w: min_score must be between -1.0 and 1.0", domain.ErrInvalidSearchQuery)
	}

	embedCtx, cancelEmbed := context.WithTimeout(ctx, u.embedTimeout)
	defer cancelEmbed()

	var queryVec []float32
	if qe, ok := u.embedder.(domain.QueryEmbedder); ok {
		vec, err := qe.EmbedQuery(embedCtx, q)
		if err != nil {
			return nil, fmt.Errorf("embed search query: %w", err)
		}
		queryVec = vec
	} else {
		vecs, err := u.embedder.Embed(embedCtx, []string{q})
		if err != nil {
			return nil, fmt.Errorf("embed search query: %w", err)
		}
		if len(vecs) != 1 {
			return nil, fmt.Errorf("embedder returned %d vectors for query", len(vecs))
		}
		queryVec = vecs[0]
	}

	dbCtx, cancelDB := context.WithTimeout(ctx, u.dbTimeout)
	defer cancelDB()

	results, err := u.repo.SearchChunks(dbCtx, workspaceID, u.embedder.Model(), queryVec, filter.K, filter.MinScore)
	if err != nil {
		return nil, err
	}
	if results == nil {
		results = []domain.SearchResult{}
	}
	return results, nil
}
