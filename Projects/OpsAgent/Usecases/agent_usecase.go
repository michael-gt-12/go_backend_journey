package usecases

import (
	"context"
	"encoding/json"
	"fmt"

	domain "opsagent/Domain"
)

// AgentConfig configures loop limits for AgentUsecase.
type AgentConfig struct {
	SystemPrompt string
	MaxSteps     int
}

// AgentUsecase runs the model -> tool call -> tool result -> final answer loop.
type AgentUsecase struct {
	llm   domain.LLMClient
	tools domain.ToolExecutor
	cfg   AgentConfig
}

// NewAgentUsecase constructs an AgentUsecase.
func NewAgentUsecase(llm domain.LLMClient, tools domain.ToolExecutor, cfg AgentConfig) *AgentUsecase {
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = 6
	}
	return &AgentUsecase{
		llm:   llm,
		tools: tools,
		cfg:   cfg,
	}
}

// Run executes a single-turn agent loop until the model returns a final answer with no tool calls (FR-14).
func (u *AgentUsecase) Run(ctx context.Context, caller domain.Caller, userMessage string) (domain.AgentRunResult, error) {
	messages := []domain.Message{
		{Role: "user", Content: userMessage},
	}
	var records []domain.ToolCallRecord

	for step := 1; step <= u.cfg.MaxSteps; step++ {
		resp, err := u.llm.Complete(ctx, domain.Request{
			System:   u.cfg.SystemPrompt,
			Messages: messages,
			Tools:    u.tools.Specs(),
		})
		if err != nil {
			return domain.AgentRunResult{}, fmt.Errorf("%w: %v", domain.ErrUpstreamError, err)
		}

		if len(resp.ToolCalls) == 0 {
			return domain.AgentRunResult{
				Answer:     resp.Content,
				ToolCalls:  records,
				StopReason: "completed",
			}, nil
		}

		messages = append(messages, domain.Message{
			Role:      "assistant",
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
			Raw:       resp.Raw,
		})

		for _, tc := range resp.ToolCalls {
			result, execErr := u.tools.Execute(ctx, caller, tc.Name, tc.Args)
			status := "ok"
			isError := false
			var payload string
			if execErr != nil {
				status = "error"
				isError = true
				errBytes, _ := json.Marshal(map[string]string{"error": execErr.Error()})
				payload = string(errBytes)
			} else {
				resBytes, marshalErr := json.Marshal(result)
				if marshalErr != nil {
					status = "error"
					isError = true
					errBytes, _ := json.Marshal(map[string]string{"error": marshalErr.Error()})
					payload = string(errBytes)
				} else {
					payload = string(resBytes)
				}
			}

			records = append(records, domain.ToolCallRecord{
				Name:   tc.Name,
				Status: status,
			})
			messages = append(messages, domain.Message{
				Role: "tool",
				ToolResult: &domain.ToolResult{
					CallID:  tc.ID,
					Name:    tc.Name,
					Content: payload,
					IsError: isError,
				},
			})
		}
	}

	return domain.AgentRunResult{
		Answer:     "Stopped after reaching maximum reasoning steps.",
		ToolCalls:  records,
		StopReason: "max_steps",
	}, nil
}
