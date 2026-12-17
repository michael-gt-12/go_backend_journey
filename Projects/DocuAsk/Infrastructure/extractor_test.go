package infrastructure

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
)

func TestDocumentExtractor_TXT(t *testing.T) {
	ext := NewDocumentExtractor()
	pages, err := ext.ExtractPages(domain.ContentTypeTXT, []byte("Hello DocuAsk!\nSecond line."))
	require.NoError(t, err)
	require.Len(t, pages, 1)
	require.Equal(t, 1, pages[0].Page)
	require.Contains(t, pages[0].Text, "Hello DocuAsk!")
}

func TestDocumentExtractor_TestDocs(t *testing.T) {
	ext := NewDocumentExtractor()

	t.Run("The risk of AI.pdf", func(t *testing.T) {
		path := filepath.Join("..", "testdata", "docs", "The risk of AI.pdf")
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			t.Skip("The risk of AI.pdf not present")
		}
		require.NoError(t, err)

		pages, err := ext.ExtractPages(domain.ContentTypePDF, data)
		require.NoError(t, err)
		require.NotEmpty(t, pages)
		t.Logf("The risk of AI.pdf extracted %d non-empty pages; page 1 preview: %.120s", len(pages), pages[0].Text)
	})

	t.Run("Amharic.pdf", func(t *testing.T) {
		path := filepath.Join("..", "testdata", "docs", "Amharic.pdf")
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			t.Skip("Amharic.pdf not present")
		}
		require.NoError(t, err)

		pages, err := ext.ExtractPages(domain.ContentTypePDF, data)
		if err != nil {
			t.Logf("Amharic.pdf extraction failed: %v", err)
		} else {
			t.Logf("Amharic.pdf extracted %d non-empty pages; page 1 preview: %.120s", len(pages), pages[0].Text)
		}
		require.NoError(t, err)
		require.NotEmpty(t, pages)
	})
}
