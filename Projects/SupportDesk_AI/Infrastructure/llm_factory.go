package infrastructure

import (
	"fmt"
	"strings"
	"time"

	domain "supportdesk_ai/Domain"
)

// LLMConfig holds provider selection and connection settings.
type LLMConfig struct {
	Provider    string
	OllamaURL   string
	OllamaModel string
	Timeout     time.Duration
}

// NewLLMClient builds the configured LLMClient (FR-31). An unknown provider returns an error.
func NewLLMClient(cfg LLMConfig) (domain.LLMClient, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "fake"
	}

	switch provider {
	case "fake":
		return NewFakeClient(), nil
	case "ollama":
		return NewOllamaClient(cfg.OllamaURL, cfg.OllamaModel, cfg.Timeout)
	case "gemini":
		return nil, fmt.Errorf("gemini provider is scheduled for Day 44; use LLM_PROVIDER=fake or ollama for now")
	default:
		return nil, fmt.Errorf("unknown LLM_PROVIDER %q (must be fake, ollama, or gemini)", cfg.Provider)
	}
}

