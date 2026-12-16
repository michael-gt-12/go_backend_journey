package infrastructure

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func cosineSimilarity(a, b []float32) float64 {
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	return dot
}

func TestFakeEmbedder_DeterministicAndSimilarWords(t *testing.T) {
	emb := NewFakeEmbedder(768)
	require.Equal(t, 768, emb.Dimensions())
	require.Equal(t, "fake-embed-v1", emb.Model())

	vecs1, err := emb.Embed(context.Background(), []string{
		"Reset password and two factor authentication",
		"Forgot password and two factor code",
		"Monthly billing invoice VAT receipt",
	})
	require.NoError(t, err)
	require.Len(t, vecs1, 3)
	require.Len(t, vecs1[0], 768)

	vecs2, err := emb.Embed(context.Background(), []string{
		"Reset password and two factor authentication",
	})
	require.NoError(t, err)
	require.Equal(t, vecs1[0], vecs2[0], "same text must produce identical vector")

	simRelated := cosineSimilarity(vecs1[0], vecs1[1])
	simUnrelated := cosineSimilarity(vecs1[0], vecs1[2])
	require.Greater(t, simRelated, simUnrelated, "similar word sets should have higher cosine similarity")
}

func TestFakeEmbedder_UnicodeAmharic(t *testing.T) {
	emb := NewFakeEmbedder(768)
	vecs, err := emb.Embed(context.Background(), []string{"የይለፍ ቃል ዳግም ማስጀመር"})
	require.NoError(t, err)
	require.Len(t, vecs, 1)
	require.Len(t, vecs[0], 768)
}
