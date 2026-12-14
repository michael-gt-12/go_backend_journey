package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
)

// GoldenTicket represents one hand-labelled ticket in testdata/golden.json.
type GoldenTicket struct {
	ID               string          `json:"id"`
	Subject          string          `json:"subject"`
	Body             string          `json:"body"`
	CustomerEmail    string          `json:"customer_email"`
	ExpectedCategory domain.Category `json:"expected_category"`
	ExpectedPriority domain.Priority `json:"expected_priority"`
}

// PromptEvalResult holds aggregate metrics for one prompt version.
type PromptEvalResult struct {
	PromptVersion   string
	PromptFile      string
	Model           string
	Total           int
	CategoryCorrect int
	PriorityCorrect int
	InvalidJSON     int
	ProviderErrors  int
	AvgLatencyMS    int
	Mismatches      []TicketMismatch
}

// TicketMismatch records a prediction that differed from the golden label or failed validation.
type TicketMismatch struct {
	ID               string
	ExpectedCategory domain.Category
	GotCategory      domain.Category
	ExpectedPriority domain.Priority
	GotPriority      domain.Priority
	Reason           string
}

func (r PromptEvalResult) CategoryAccuracy() float64 {
	if r.Total == 0 {
		return 0
	}
	return float64(r.CategoryCorrect) * 100 / float64(r.Total)
}

func (r PromptEvalResult) PriorityAccuracy() float64 {
	if r.Total == 0 {
		return 0
	}
	return float64(r.PriorityCorrect) * 100 / float64(r.Total)
}

func (r PromptEvalResult) InvalidJSONRate() float64 {
	if r.Total == 0 {
		return 0
	}
	return float64(r.InvalidJSON) * 100 / float64(r.Total)
}

func main() {
	loadDotEnv(".env")

	defaultProvider := strings.TrimSpace(os.Getenv("LLM_PROVIDER"))
	if defaultProvider == "" {
		defaultProvider = "gemini"
	}

	datasetPath := flag.String("dataset", "testdata/golden.json", "path to golden dataset JSON")
	promptsFlag := flag.String("prompts", "prompts/triage_v1.txt,prompts/triage_v2.txt", "comma-separated prompt files to compare")
	providerFlag := flag.String("provider", defaultProvider, "LLM provider (gemini, ollama, fake)")
	outPath := flag.String("out", "docs/evals.md", "path to write Markdown eval report")
	maxRequests := flag.Int("max-requests", 0, "optional cap on number of tickets evaluated per prompt (0 = all)")
	rpmFlag := flag.Int("rpm", parseIntEnv("GEMINI_RPM", 10), "requests per minute limit for Gemini")
	timeoutFlag := flag.Duration("timeout", parseDurationEnv("LLM_TIMEOUT", 60*time.Second), "per-request LLM timeout")
	flag.Parse()

	tickets, err := loadGoldenDataset(*datasetPath)
	if err != nil {
		log.Fatalf("load dataset: %v", err)
	}
	if *maxRequests > 0 && *maxRequests < len(tickets) {
		tickets = tickets[:*maxRequests]
	}

	llm, err := infrastructure.NewLLMClient(infrastructure.LLMConfig{
		Provider:     *providerFlag,
		OllamaURL:    os.Getenv("OLLAMA_URL"),
		OllamaModel:  os.Getenv("OLLAMA_MODEL"),
		GeminiAPIKey: os.Getenv("GEMINI_API_KEY"),
		GeminiModel:  os.Getenv("GEMINI_MODEL"),
		GeminiRPM:    *rpmFlag,
		Timeout:      *timeoutFlag,
	})
	if err != nil {
		log.Fatalf("init LLM client: %v", err)
	}

	promptFiles := splitCSV(*promptsFlag)
	if len(promptFiles) == 0 {
		log.Fatal("at least one prompt file is required")
	}

	var results []PromptEvalResult
	for _, pf := range promptFiles {
		rawPrompt, err := os.ReadFile(pf)
		if err != nil {
			log.Fatalf("read prompt %s: %v", pf, err)
		}
		version := derivePromptVersion(pf)
		fmt.Printf("Evaluating %s (%s) on %d tickets using provider=%s...\n", pf, version, len(tickets), *providerFlag)
		res := evaluatePrompt(context.Background(), llm, version, pf, strings.TrimSpace(string(rawPrompt)), tickets, *timeoutFlag)
		results = append(results, res)
		fmt.Printf("  -> %s: cat=%.1f%% prio=%.1f%% invalid_json=%.1f%% avg_latency=%dms\n",
			res.PromptVersion, res.CategoryAccuracy(), res.PriorityAccuracy(), res.InvalidJSONRate(), res.AvgLatencyMS)
	}

	report := renderMarkdownReport(*providerFlag, *datasetPath, len(tickets), results, time.Now().UTC())
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		log.Fatalf("create report directory: %v", err)
	}
	if err := os.WriteFile(*outPath, []byte(report), 0o644); err != nil {
		log.Fatalf("write report: %v", err)
	}
	fmt.Printf("Wrote eval report to %s\n", *outPath)
}

func evaluatePrompt(
	ctx context.Context,
	llm domain.LLMClient,
	version, promptFile, systemPrompt string,
	tickets []GoldenTicket,
	timeout time.Duration,
) PromptEvalResult {
	res := PromptEvalResult{
		PromptVersion: version,
		PromptFile:    promptFile,
		Total:         len(tickets),
	}

	var totalLatency int64
	var latencySamples int64

	for _, t := range tickets {
		prompt := fmt.Sprintf(
			"Triage the following support ticket.\n<ticket>\nSubject: %s\nCustomer: %s\nBody:\n%s\n</ticket>",
			strings.TrimSpace(t.Subject),
			strings.TrimSpace(t.CustomerEmail),
			strings.TrimSpace(t.Body),
		)

		start := time.Now()
		resp, err := completeWithRateLimitRetry(ctx, llm, domain.Request{
			System:      systemPrompt,
			Prompt:      prompt,
			Temperature: 0,
		}, timeout)
		elapsedMS := time.Since(start).Milliseconds()

		if err != nil {
			res.ProviderErrors++
			res.InvalidJSON++
			res.Mismatches = append(res.Mismatches, TicketMismatch{
				ID:               t.ID,
				ExpectedCategory: t.ExpectedCategory,
				ExpectedPriority: t.ExpectedPriority,
				Reason:           err.Error(),
			})
			continue
		}

		if res.Model == "" && resp.Model != "" {
			res.Model = resp.Model
		}
		totalLatency += elapsedMS
		latencySamples++

		var out domain.TriageOutput
		if err := json.Unmarshal([]byte(strings.TrimSpace(resp.Content)), &out); err != nil {
			res.InvalidJSON++
			res.Mismatches = append(res.Mismatches, TicketMismatch{
				ID:               t.ID,
				ExpectedCategory: t.ExpectedCategory,
				ExpectedPriority: t.ExpectedPriority,
				Reason:           fmt.Sprintf("invalid json: %v", err),
			})
			continue
		}
		if err := out.Validate(); err != nil {
			res.InvalidJSON++
			res.Mismatches = append(res.Mismatches, TicketMismatch{
				ID:               t.ID,
				ExpectedCategory: t.ExpectedCategory,
				GotCategory:      out.Category,
				ExpectedPriority: t.ExpectedPriority,
				GotPriority:      out.Priority,
				Reason:           err.Error(),
			})
			continue
		}

		catOK := out.Category == t.ExpectedCategory
		prioOK := out.Priority == t.ExpectedPriority
		if catOK {
			res.CategoryCorrect++
		}
		if prioOK {
			res.PriorityCorrect++
		}
		if !catOK || !prioOK {
			res.Mismatches = append(res.Mismatches, TicketMismatch{
				ID:               t.ID,
				ExpectedCategory: t.ExpectedCategory,
				GotCategory:      out.Category,
				ExpectedPriority: t.ExpectedPriority,
				GotPriority:      out.Priority,
				Reason:           "label mismatch",
			})
		}
	}

	if latencySamples > 0 {
		res.AvgLatencyMS = int(totalLatency / latencySamples)
	}
	return res
}

func completeWithRateLimitRetry(ctx context.Context, llm domain.LLMClient, req domain.Request, timeout time.Duration) (domain.Response, error) {
	const maxRateRetries = 3
	for attempt := 0; attempt <= maxRateRetries; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		resp, err := llm.Complete(callCtx, req)
		cancel()

		if err == nil {
			return resp, nil
		}
		if !errors.Is(err, domain.ErrRateLimited) || attempt == maxRateRetries {
			return domain.Response{}, err
		}

		pause := 15 * time.Second
		var rlErr *domain.RateLimitError
		if errors.As(err, &rlErr) && rlErr.RetryAfter > 0 {
			pause = rlErr.RetryAfter
		}
		timer := time.NewTimer(pause)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return domain.Response{}, ctx.Err()
		}
	}
	return domain.Response{}, errors.New("unreachable")
}

func renderMarkdownReport(provider, datasetPath string, ticketCount int, results []PromptEvalResult, generatedAt time.Time) string {
	var b strings.Builder
	b.WriteString("# SupportDesk AI — Prompt Evaluation Report\n\n")
	b.WriteString(fmt.Sprintf("- **Generated:** %s\n", generatedAt.Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("- **Provider:** `%s`\n", provider))
	b.WriteString(fmt.Sprintf("- **Dataset:** `%s` (%d tickets)\n\n", datasetPath, ticketCount))

	b.WriteString("## Prompt Comparison\n\n")
	b.WriteString("| Prompt | Model | Tickets | Category Accuracy | Priority Accuracy | Invalid JSON Rate | Avg Latency |\n")
	b.WriteString("| ------ | ----- | ------- | ----------------- | ----------------- | ----------------- | ----------- |\n")
	for _, r := range results {
		model := r.Model
		if model == "" {
			model = "-"
		}
		b.WriteString(fmt.Sprintf("| `%s` | `%s` | %d | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %d ms |\n",
			r.PromptVersion,
			model,
			r.Total,
			r.CategoryAccuracy(), r.CategoryCorrect, r.Total,
			r.PriorityAccuracy(), r.PriorityCorrect, r.Total,
			r.InvalidJSONRate(), r.InvalidJSON, r.Total,
			r.AvgLatencyMS,
		))
	}

	if len(results) > 0 {
		best := results[0]
		for _, r := range results[1:] {
			bestScore := best.CategoryCorrect + best.PriorityCorrect - best.InvalidJSON
			curScore := r.CategoryCorrect + r.PriorityCorrect - r.InvalidJSON
			if curScore > bestScore {
				best = r
			}
		}
		b.WriteString(fmt.Sprintf("\n**Selected prompt:** `%s` (`%s`)\n", best.PromptVersion, best.PromptFile))
	}

	for _, r := range results {
		b.WriteString(fmt.Sprintf("\n## Details: `%s`\n\n", r.PromptVersion))
		if len(r.Mismatches) == 0 {
			b.WriteString("No mismatches or invalid responses.\n")
			continue
		}
		b.WriteString("| Ticket ID | Expected | Got | Reason |\n")
		b.WriteString("| --------- | -------- | --- | ------ |\n")
		for _, m := range r.Mismatches {
			got := "-"
			if m.GotCategory != "" || m.GotPriority != "" {
				got = fmt.Sprintf("%s / %s", m.GotCategory, m.GotPriority)
			}
			b.WriteString(fmt.Sprintf("| `%s` | `%s / %s` | `%s` | %s |\n",
				m.ID, m.ExpectedCategory, m.ExpectedPriority, got, m.Reason))
		}
	}

	return b.String()
}

func loadGoldenDataset(path string) ([]GoldenTicket, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tickets []GoldenTicket
	if err := json.Unmarshal(raw, &tickets); err != nil {
		return nil, err
	}
	if len(tickets) == 0 {
		return nil, errors.New("golden dataset is empty")
	}
	return tickets, nil
}

func derivePromptVersion(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if idx := strings.LastIndex(base, "_"); idx >= 0 && idx+1 < len(base) {
		return base[idx+1:]
	}
	return base
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, strings.TrimSpace(v))
		}
	}
}

func parseIntEnv(key string, fallback int) int {
	if raw := os.Getenv(key); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func parseDurationEnv(key string, fallback time.Duration) time.Duration {
	if raw := os.Getenv(key); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d
		}
	}
	return fallback
}
