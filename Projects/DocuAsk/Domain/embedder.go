package domain

import "context"

// Embedder converts text slices into fixed-dimension embedding vectors (FR-26).
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Dimensions() int
	Model() string
}
