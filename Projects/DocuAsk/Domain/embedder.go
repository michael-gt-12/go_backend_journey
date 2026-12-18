package domain

import "context"

// Embedder converts text slices into fixed-dimension embedding vectors (FR-26).
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Dimensions() int
	Model() string
}

// QueryEmbedder optionally differentiates query embeddings from document chunk embeddings (FR-28).
type QueryEmbedder interface {
	Embedder
	EmbedQuery(ctx context.Context, query string) ([]float32, error)
}
