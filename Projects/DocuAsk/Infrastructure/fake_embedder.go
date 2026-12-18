package infrastructure

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
	"unicode"

	domain "docuask/Domain"
)

const (
	defaultFakeEmbedDim   = 768
	defaultFakeEmbedModel = "fake-embed-v1"
)

// FakeEmbedder produces deterministic, L2-normalized vectors from word hashes (FR-27).
// Identical text yields the exact same vector, and shared words yield higher cosine similarity.
type FakeEmbedder struct {
	dims  int
	model string
}

var _ domain.Embedder = (*FakeEmbedder)(nil)
var _ domain.QueryEmbedder = (*FakeEmbedder)(nil)

// NewFakeEmbedder creates a FakeEmbedder with the given dimensions (default 768).
func NewFakeEmbedder(dims int) *FakeEmbedder {
	if dims <= 0 {
		dims = defaultFakeEmbedDim
	}
	return &FakeEmbedder{
		dims:  dims,
		model: defaultFakeEmbedModel,
	}
}

func (f *FakeEmbedder) Dimensions() int {
	return f.dims
}

func (f *FakeEmbedder) Model() string {
	return f.model
}

func (f *FakeEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	out := make([][]float32, len(texts))
	for i, text := range texts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[i] = f.embedOne(text)
	}
	return out, nil
}

// EmbedQuery embeds a single search or ask query deterministically.
func (f *FakeEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.embedOne(query), nil
}

func (f *FakeEmbedder) embedOne(text string) []float32 {
	vec := make([]float32, f.dims)
	tokens := tokenizeForFakeEmbed(text)
	if len(tokens) == 0 {
		vec[0] = 1.0
		return vec
	}

	for _, tok := range tokens {
		h := fnv.New64a()
		_, _ = h.Write([]byte(tok))
		sum := h.Sum64()
		idx := int(sum % uint64(f.dims))
		vec[idx] += 1.0
	}

	var normSq float64
	for _, v := range vec {
		normSq += float64(v) * float64(v)
	}
	if normSq == 0 {
		vec[0] = 1.0
		return vec
	}
	norm := float32(math.Sqrt(normSq))
	for i := range vec {
		vec[i] /= norm
	}
	return vec
}

func tokenizeForFakeEmbed(text string) []string {
	lower := strings.ToLower(text)
	return strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
