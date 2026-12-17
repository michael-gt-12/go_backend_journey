package infrastructure

import (
	"strings"
	"unicode"
	"unicode/utf8"

	domain "docuask/Domain"
)

// RuneChunker splits extracted pages into overlapping rune-bounded chunks (FR-20, FR-21).
type RuneChunker struct {
	MinRunes     int
	MaxRunes     int
	OverlapRunes int
}

var _ domain.TextChunker = (*RuneChunker)(nil)

// NewRuneChunker creates a RuneChunker with defaults (500-800 runes, 80-rune overlap).
func NewRuneChunker(minRunes, maxRunes, overlapRunes int) *RuneChunker {
	if minRunes <= 0 {
		minRunes = 500
	}
	if maxRunes <= 0 {
		maxRunes = 800
	}
	if maxRunes < minRunes {
		maxRunes = minRunes
	}
	if overlapRunes < 0 {
		overlapRunes = 0
	}
	if overlapRunes >= maxRunes {
		overlapRunes = maxRunes / 8
	}
	return &RuneChunker{
		MinRunes:     minRunes,
		MaxRunes:     maxRunes,
		OverlapRunes: overlapRunes,
	}
}

func (c *RuneChunker) ChunkPages(pages []domain.ExtractedPage) []domain.TextChunk {
	var chunks []domain.TextChunk
	pos := 0

	for _, page := range pages {
		text := strings.TrimSpace(page.Text)
		if text == "" {
			continue
		}

		units := c.splitToUnits(text)
		pageChunks := c.packUnits(units)
		for _, ch := range pageChunks {
			trimmed := strings.TrimSpace(ch)
			if trimmed == "" {
				continue
			}
			chunks = append(chunks, domain.TextChunk{
				Page:     page.Page,
				Position: pos,
				Content:  trimmed,
			})
			pos++
		}
	}

	return chunks
}

// splitToUnits splits text by paragraphs first, then sentences (including Ethiopic '።'), then spaces.
func (c *RuneChunker) splitToUnits(text string) []string {
	paragraphs := splitParagraphs(text)
	var units []string

	for _, para := range paragraphs {
		if utf8.RuneCountInString(para) <= c.MaxRunes {
			units = append(units, para)
			continue
		}

		sentences := splitSentences(para)
		for _, sent := range sentences {
			if utf8.RuneCountInString(sent) <= c.MaxRunes {
				units = append(units, sent)
				continue
			}
			units = append(units, splitBySpaceOrRunes(sent, c.MaxRunes)...)
		}
	}
	return units
}

func (c *RuneChunker) packUnits(units []string) []string {
	var out []string
	var cur []rune

	flush := func() {
		if len(cur) == 0 {
			return
		}
		out = append(out, string(cur))
		if c.OverlapRunes > 0 {
			if len(cur) > c.OverlapRunes {
				cur = append([]rune(nil), cur[len(cur)-c.OverlapRunes:]...)
			} else {
				cur = append([]rune(nil), cur...)
			}
		} else {
			cur = nil
		}
	}

	for _, u := range units {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		uRunes := []rune(u)

		// If adding u would exceed MaxRunes and we already have content, flush first.
		sepLen := 0
		if len(cur) > 0 {
			sepLen = 1
		}
		if len(cur) > 0 && len(cur)+sepLen+len(uRunes) > c.MaxRunes {
			flush()
			// If overlap + u still exceeds MaxRunes, drop overlap so u fits cleanly.
			if len(cur) > 0 && len(cur)+1+len(uRunes) > c.MaxRunes {
				cur = nil
			}
		}

		if len(cur) > 0 {
			cur = append(cur, ' ')
		}
		cur = append(cur, uRunes...)
	}

	if len(cur) > 0 {
		trimmed := strings.TrimSpace(string(cur))
		if trimmed != "" && (len(out) == 0 || trimmed != out[len(out)-1]) {
			out = append(out, trimmed)
		}
	}

	return out
}

func splitParagraphs(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	raw := strings.Split(normalized, "\n\n")
	var out []string
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitSentences(text string) []string {
	var out []string
	var buf strings.Builder
	runes := []rune(text)
	for i, r := range runes {
		buf.WriteRune(r)
		if r == '.' || r == '!' || r == '?' || r == '።' {
			// Split if at end or followed by whitespace.
			if i+1 == len(runes) || unicode.IsSpace(runes[i+1]) {
				s := strings.TrimSpace(buf.String())
				if s != "" {
					out = append(out, s)
				}
				buf.Reset()
			}
		}
	}
	if s := strings.TrimSpace(buf.String()); s != "" {
		out = append(out, s)
	}
	return out
}

func splitBySpaceOrRunes(text string, maxRunes int) []string {
	words := strings.Fields(text)
	var out []string
	var cur []rune

	for _, w := range words {
		wRunes := []rune(w)
		if len(wRunes) > maxRunes {
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = nil
			}
			for start := 0; start < len(wRunes); start += maxRunes {
				end := start + maxRunes
				if end > len(wRunes) {
					end = len(wRunes)
				}
				out = append(out, string(wRunes[start:end]))
			}
			continue
		}
		if len(cur) > 0 && len(cur)+1+len(wRunes) > maxRunes {
			out = append(out, string(cur))
			cur = nil
		}
		if len(cur) > 0 {
			cur = append(cur, ' ')
		}
		cur = append(cur, wRunes...)
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}
