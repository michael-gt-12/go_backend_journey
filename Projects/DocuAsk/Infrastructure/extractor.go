package infrastructure

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"github.com/lu4p/cat/docxtxt"

	domain "docuask/Domain"
)

// DocumentExtractor extracts per-page text from txt, pdf, and docx files (FR-17, FR-18, FR-60).
type DocumentExtractor struct{}

var _ domain.TextExtractor = (*DocumentExtractor)(nil)

// NewDocumentExtractor creates a DocumentExtractor.
func NewDocumentExtractor() *DocumentExtractor {
	return &DocumentExtractor{}
}

func (e *DocumentExtractor) ExtractPages(contentType domain.ContentType, data []byte) ([]domain.ExtractedPage, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: file is empty", domain.ErrInvalidDocumentInput)
	}

	switch contentType {
	case domain.ContentTypeTXT:
		if !utf8.Valid(data) {
			return nil, domain.ErrGarbledExtractedText
		}
		text := strings.TrimSpace(string(data))
		if text == "" {
			return nil, domain.ErrNoExtractableText
		}
		if isGarbled(text) {
			return nil, domain.ErrGarbledExtractedText
		}
		return []domain.ExtractedPage{{Page: 1, Text: text}}, nil

	case domain.ContentTypeDOCX:
		text, err := extractDOCX(data)
		if err != nil {
			return nil, err
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return nil, domain.ErrNoExtractableText
		}
		if isGarbled(text) {
			return nil, domain.ErrGarbledExtractedText
		}
		return []domain.ExtractedPage{{Page: 1, Text: text}}, nil

	case domain.ContentTypePDF:
		return extractPDF(data)

	default:
		return nil, fmt.Errorf("%w: %s", domain.ErrUnsupportedMediaType, contentType)
	}
}

func extractDOCX(data []byte) (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("docx extraction panic: %v", r)
		}
	}()
	return docxtxt.BytesToStr(data)
}

func extractPDF(data []byte) (pages []domain.ExtractedPage, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("pdf extraction panic: %v", r)
		}
	}()

	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open pdf: %w", err)
	}

	numPages := reader.NumPage()
	var totalText strings.Builder
	for pageNum := 1; pageNum <= numPages; pageNum++ {
		p := reader.Page(pageNum)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			return nil, fmt.Errorf("extract pdf page %d: %w", pageNum, err)
		}
		trimmed := strings.TrimSpace(text)
		if trimmed != "" {
			pages = append(pages, domain.ExtractedPage{
				Page: pageNum,
				Text: trimmed,
			})
			totalText.WriteString(trimmed)
		}
	}

	if len(pages) == 0 || strings.TrimSpace(totalText.String()) == "" {
		return nil, domain.ErrNoExtractableText
	}
	if isGarbled(totalText.String()) {
		return nil, domain.ErrGarbledExtractedText
	}

	return pages, nil
}

// isGarbled checks FR-60: >10% replacement characters (U+FFFD) or non-printable runes.
func isGarbled(text string) bool {
	var total, invalid int
	for _, r := range text {
		total++
		if r == unicode.ReplacementChar {
			invalid++
			continue
		}
		if r != '\n' && r != '\r' && r != '\t' && !unicode.IsPrint(r) {
			invalid++
		}
	}
	if total == 0 {
		return true
	}
	return float64(invalid)/float64(total) > 0.10
}
