package domain

import "context"

// Request represents a prompt sent to an LLM provider.
type Request struct {
	System      string
	Prompt      string
	Temperature float64
}

// Response represents the raw completion returned by an LLM provider.
type Response struct {
	Content string
	Model   string
}

// LLMClient abstracts LLM text generation across Fake, Ollama, and Gemini providers.
type LLMClient interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

