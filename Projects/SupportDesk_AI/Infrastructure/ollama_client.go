package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	domain "supportdesk_ai/Domain"
)

// OllamaClient calls a local Ollama instance over HTTP (/api/chat).
type OllamaClient struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

var _ domain.LLMClient = (*OllamaClient)(nil)

// NewOllamaClient creates an OllamaClient targeting baseURL and model.
func NewOllamaClient(baseURL, model string, timeout time.Duration) (*OllamaClient, error) {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "http://localhost:11434"
	}
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("OLLAMA_MODEL is required when LLM_PROVIDER=ollama")
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &OllamaClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		httpClient: &http.Client{Timeout: timeout},
	}, nil
}

type ollamaChatRequest struct {
	Model    string              `json:"model"`
	Messages []ollamaChatMessage `json:"messages"`
	Stream   bool                `json:"stream"`
	Format   string              `json:"format,omitempty"`
	Options  map[string]any      `json:"options,omitempty"`
}

type ollamaChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatResponse struct {
	Model   string            `json:"model"`
	Message ollamaChatMessage `json:"message"`
	Error   string            `json:"error,omitempty"`
}

// Complete sends a chat completion request to Ollama and requests JSON output.
func (c *OllamaClient) Complete(ctx context.Context, req domain.Request) (domain.Response, error) {
	messages := make([]ollamaChatMessage, 0, 2)
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, ollamaChatMessage{Role: "system", Content: req.System})
	}
	messages = append(messages, ollamaChatMessage{Role: "user", Content: req.Prompt})

	payload := ollamaChatRequest{
		Model:    c.model,
		Messages: messages,
		Stream:   false,
		Format:   "json",
		Options: map[string]any{
			"temperature": req.Temperature,
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return domain.Response{}, fmt.Errorf("marshal ollama request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(bodyBytes))
	if err != nil {
		return domain.Response{}, fmt.Errorf("create ollama request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return domain.Response{}, fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.Response{}, fmt.Errorf("read ollama response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.Response{}, fmt.Errorf("ollama returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed ollamaChatResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return domain.Response{}, fmt.Errorf("decode ollama response: %w", err)
	}
	if parsed.Error != "" {
		return domain.Response{}, fmt.Errorf("ollama error: %s", parsed.Error)
	}

	modelName := parsed.Model
	if modelName == "" {
		modelName = c.model
	}
	return domain.Response{
		Content: parsed.Message.Content,
		Model:   modelName,
	}, nil
}

