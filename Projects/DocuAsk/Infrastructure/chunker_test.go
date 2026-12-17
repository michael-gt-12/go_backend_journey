package infrastructure

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	domain "docuask/Domain"
)

func TestRuneChunker_EmptyAndWhitespace(t *testing.T) {
	c := NewRuneChunker(500, 800, 80)
	chunks := c.ChunkPages([]domain.ExtractedPage{
		{Page: 1, Text: "   \n\t  "},
	})
	require.Empty(t, chunks)
}

func TestRuneChunker_HugeParagraph(t *testing.T) {
	c := NewRuneChunker(500, 800, 80)
	// Build a single huge unbroken paragraph of ~2,000 runes.
	word := "documentation "
	huge := strings.Repeat(word, 150)
	chunks := c.ChunkPages([]domain.ExtractedPage{{Page: 1, Text: huge}})

	require.GreaterOrEqual(t, len(chunks), 3)
	for i, ch := range chunks {
		require.Equal(t, 1, ch.Page)
		require.Equal(t, i, ch.Position)
		require.LessOrEqual(t, utf8.RuneCountInString(ch.Content), 800)
	}
}

func TestRuneChunker_UnicodeAmharic(t *testing.T) {
	c := NewRuneChunker(100, 200, 20)
	sentence := "ክርስቶስ ማን ነው የሚለውን ጥያቄ በዝርዝር እንመለከታለን። "
	text := strings.Repeat(sentence, 15)

	chunks := c.ChunkPages([]domain.ExtractedPage{
		{Page: 1, Text: text},
		{Page: 2, Text: "ሁለተኛ ገጽ። " + strings.Repeat(sentence, 8)},
	})
	require.GreaterOrEqual(t, len(chunks), 3)

	for i, ch := range chunks {
		require.Equal(t, i, ch.Position)
		require.True(t, utf8.ValidString(ch.Content), "chunk must remain valid UTF-8")
		require.LessOrEqual(t, utf8.RuneCountInString(ch.Content), 200)
	}
	require.Equal(t, 1, chunks[0].Page)
	require.Equal(t, 2, chunks[len(chunks)-1].Page)
}
