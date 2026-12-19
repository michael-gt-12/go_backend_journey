package infrastructure

import (
	"fmt"
	"strings"
	"time"

	domain "docuask/Domain"
)

// LLMConfig holds LLM provider selection and connection settings (FR-55).
type LLMConfig struct {
	Provider string
	APIKey   string
	Model    string
	RPM      int
	Timeout  time.Duration
}

// NewLLMClient builds the configured LLMClient (FR-55). An unknown value stops startup.
func NewLLMClient(cfg LLMConfig) (domain.LLMClient, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "fake"
	}

	switch provider {
	case "fake":
		return NewFakeClient(), nil
	case "gemini":
		return NewGeminiClient(cfg.APIKey, cfg.Model, cfg.RPM, cfg.Timeout)
	default:
		return nil, fmt.Errorf("unknown LLM_PROVIDER %q (must be fake or gemini)", cfg.Provider)
	}
}
