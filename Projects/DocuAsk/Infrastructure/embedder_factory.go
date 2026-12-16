package infrastructure

import (
	"fmt"
	"strings"
	"time"

	domain "docuask/Domain"
)

// EmbedderConfig holds embedder provider selection and settings.
type EmbedderConfig struct {
	Provider   string
	Dimensions int
	APIKey     string
	Model      string
	RPM        int
	Timeout    time.Duration
}

// NewEmbedder builds the configured Embedder (FR-30). An unknown provider returns an error.
func NewEmbedder(cfg EmbedderConfig) (domain.Embedder, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "fake"
	}

	switch provider {
	case "fake":
		return NewFakeEmbedder(cfg.Dimensions), nil
	case "gemini":
		return nil, fmt.Errorf("gemini embedder is scheduled for Day 49; use EMBED_PROVIDER=fake for now")
	default:
		return nil, fmt.Errorf("unknown EMBED_PROVIDER %q (must be fake or gemini)", cfg.Provider)
	}
}
