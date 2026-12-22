package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEvalDataset_MeetsRequirements(t *testing.T) {
	items, err := loadEvalDataset("../../testdata/eval.json")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(items), 20)

	amharicAnswerable := 0
	outOfScope := 0
	for _, it := range items {
		if it.Answerable && it.Language == "am" {
			amharicAnswerable++
		}
		if !it.Answerable {
			outOfScope++
		}
	}
	require.GreaterOrEqual(t, amharicAnswerable, 5)
	require.GreaterOrEqual(t, outOfScope, 5)
}

func TestContainsAnyKeywordAndReport(t *testing.T) {
	require.True(t, containsAnyKeyword("AI tools can cause hallucinations.", []string{"hallucinations", "fact check"}))
	require.False(t, containsAnyKeyword("No match here.", []string{"hallucinations"}))

	report := renderEvalReport(
		"fake", "fake-embed-v1", "fake", "fake-ask-v1", 0.3, 22,
		[]ChunkRunSummary{
			{
				ChunkMinRunes: 500, ChunkMaxRunes: 800, OverlapRunes: 80, ChunkCount: 31,
				Overall: GroupMetrics{AnswerableTotal: 16, HitAt3: 16, Grounded: 15, RefusalTotal: 6, CorrectRefusal: 6, TotalLatencyMS: 11000, TotalQuestions: 22},
				English: GroupMetrics{AnswerableTotal: 10, HitAt3: 10, Grounded: 9, RefusalTotal: 5, CorrectRefusal: 5},
				Amharic: GroupMetrics{AnswerableTotal: 6, HitAt3: 6, Grounded: 6, RefusalTotal: 1, CorrectRefusal: 1},
			},
		},
		time.Unix(1700000000, 0).UTC(),
	)
	require.True(t, strings.Contains(report, "## Chunk Size Comparison (Overall)"))
	require.True(t, strings.Contains(report, "## English vs Amharic Breakdown"))
	require.True(t, strings.Contains(report, "100.0% (16/16)"))
}
