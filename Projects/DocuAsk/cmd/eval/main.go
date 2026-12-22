package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

	"github.com/jackc/pgx/v5/pgxpool"

	domain "docuask/Domain"
	infrastructure "docuask/Infrastructure"
	repositories "docuask/Repositories"
	usecases "docuask/Usecases"
	"docuask/migrations"
)

// EvalQuestion represents one entry in testdata/eval.json (FR-56, FR-57).
type EvalQuestion struct {
	ID               string   `json:"id"`
	Language         string   `json:"language"`
	Question         string   `json:"question"`
	Answerable       bool     `json:"answerable"`
	ExpectedDocument string   `json:"expected_document"`
	ExpectedPage     int      `json:"expected_page"`
	ExpectedKeywords []string `json:"expected_keywords"`
}

// GroupMetrics tracks evaluation metrics for a slice of questions (overall, English, or Amharic).
type GroupMetrics struct {
	AnswerableTotal int
	HitAt3          int
	Grounded        int
	RefusalTotal    int
	CorrectRefusal  int
	TotalLatencyMS  int64
	TotalQuestions  int
}

func (m GroupMetrics) HitRateAt3() float64 {
	if m.AnswerableTotal == 0 {
		return 0
	}
	return float64(m.HitAt3) * 100 / float64(m.AnswerableTotal)
}

func (m GroupMetrics) GroundedRate() float64 {
	if m.AnswerableTotal == 0 {
		return 0
	}
	return float64(m.Grounded) * 100 / float64(m.AnswerableTotal)
}

func (m GroupMetrics) RefusalRate() float64 {
	if m.RefusalTotal == 0 {
		return 0
	}
	return float64(m.CorrectRefusal) * 100 / float64(m.RefusalTotal)
}

func (m GroupMetrics) AvgLatencyMS() int {
	if m.TotalQuestions == 0 {
		return 0
	}
	return int(m.TotalLatencyMS / int64(m.TotalQuestions))
}

// QuestionOutcome records an individual miss for report diagnostics.
type QuestionOutcome struct {
	ID     string
	Lang   string
	Status string
	Detail string
}

// ChunkRunSummary holds all metrics for one chunk-size evaluation run.
type ChunkRunSummary struct {
	ChunkMaxRunes int
	ChunkMinRunes int
	OverlapRunes  int
	ChunkCount    int
	Overall       GroupMetrics
	English       GroupMetrics
	Amharic       GroupMetrics
	Misses        []QuestionOutcome
}

func main() {
	loadDotEnv(".env")

	docsDir := flag.String("docs", "testdata/docs", "directory containing evaluation documents")
	evalPath := flag.String("eval", "testdata/eval.json", "path to evaluation questions JSON")
	outPath := flag.String("out", "docs/evals.md", "path to write Markdown eval report")
	embedProv := flag.String("embed-provider", envOrDefault("EMBED_PROVIDER", "gemini"), "embedding provider (gemini, fake)")
	llmProv := flag.String("llm-provider", envOrDefault("LLM_PROVIDER", "gemini"), "LLM provider (gemini, fake)")
	chunkSizesFlag := flag.String("chunk-sizes", "800,500", "comma-separated max chunk sizes in runes to compare")
	topK := flag.Int("k", parseIntEnv("ASK_TOP_K", 5), "top-k chunks for /ask retrieval")
	minScore := flag.Float64("min-score", parseFloatEnv("ASK_MIN_SCORE", 0.3), "minimum similarity score for /ask")
	maxQuestions := flag.Int("max-questions", 0, "optional cap on number of questions (0 = all)")
	flag.Parse()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	questions, err := loadEvalDataset(*evalPath)
	if err != nil {
		log.Fatalf("load eval dataset: %v", err)
	}
	if *maxQuestions > 0 && *maxQuestions < len(questions) {
		questions = questions[:*maxQuestions]
	}

	embedDim := parseIntEnv("EMBED_DIM", 768)
	rpm := parseIntEnv("GEMINI_RPM", 10)
	timeout := parseDurationEnv("LLM_TIMEOUT", 60*time.Second)

	embedder, err := infrastructure.NewEmbedder(infrastructure.EmbedderConfig{
		Provider:   *embedProv,
		Dimensions: embedDim,
		APIKey:     os.Getenv("GEMINI_API_KEY"),
		Model:      os.Getenv("EMBED_MODEL"),
		RPM:        rpm,
		Timeout:    timeout,
	})
	if err != nil {
		log.Fatalf("init embedder: %v", err)
	}

	llm, err := infrastructure.NewLLMClient(infrastructure.LLMConfig{
		Provider: *llmProv,
		APIKey:   os.Getenv("GEMINI_API_KEY"),
		Model:    os.Getenv("GEMINI_MODEL"),
		RPM:      rpm,
		Timeout:  timeout,
	})
	if err != nil {
		log.Fatalf("init llm: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	if _, err := infrastructure.RunMigrations(migrations.FS, databaseURL); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	chunkSizes := parseChunkSizes(*chunkSizesFlag)
	var summaries []ChunkRunSummary

	for _, maxRunes := range chunkSizes {
		minRunes := maxRunes * 5 / 8
		overlap := maxRunes / 10
		fmt.Printf("Running eval with chunk size %d-%d runes (overlap=%d) using embed=%s, llm=%s...\n",
			minRunes, maxRunes, overlap, *embedProv, *llmProv)

		summary, err := runSingleEval(ctx, pool, embedder, llm, *docsDir, questions, minRunes, maxRunes, overlap, *topK, *minScore, timeout)
		if err != nil {
			log.Fatalf("eval chunk_max=%d failed: %v", maxRunes, err)
		}
		summaries = append(summaries, summary)
		fmt.Printf("  -> Overall: hit@3=%.1f%% grounded=%.1f%% refusal=%.1f%% avg_latency=%dms\n",
			summary.Overall.HitRateAt3(), summary.Overall.GroundedRate(), summary.Overall.RefusalRate(), summary.Overall.AvgLatencyMS())
		fmt.Printf("     EN: hit@3=%.1f%% grounded=%.1f%% | AM: hit@3=%.1f%% grounded=%.1f%%\n",
			summary.English.HitRateAt3(), summary.English.GroundedRate(), summary.Amharic.HitRateAt3(), summary.Amharic.GroundedRate())
	}

	report := renderEvalReport(*embedProv, embedder.Model(), *llmProv, envOrDefault("GEMINI_MODEL", "gemini-3.5-flash-lite"), *minScore, len(questions), summaries, time.Now().UTC())
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		log.Fatalf("create report dir: %v", err)
	}
	if err := os.WriteFile(*outPath, []byte(report), 0o644); err != nil {
		log.Fatalf("write eval report: %v", err)
	}
	fmt.Printf("Wrote eval report to %s\n", *outPath)
}

func runSingleEval(
	ctx context.Context,
	pool *pgxpool.Pool,
	embedder domain.Embedder,
	llm domain.LLMClient,
	docsDir string,
	questions []EvalQuestion,
	minRunes, maxRunes, overlap int,
	topK int,
	minScore float64,
	timeout time.Duration,
) (ChunkRunSummary, error) {
	authRepo := repositories.NewPostgresAuthRepository(pool)
	docRepo := repositories.NewPostgresDocumentRepository(pool)
	vectorStore := repositories.NewVectorStore(pool)
	convRepo := repositories.NewPostgresConversationRepository(pool)

	user, err := authRepo.RegisterUserWithWorkspace(ctx, fmt.Sprintf("eval_%d_%d", maxRunes, time.Now().UnixNano()), "eval-hash")
	if err != nil {
		return ChunkRunSummary{}, fmt.Errorf("create temp workspace: %w", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1`, user.WorkspaceID)
	}()

	extractor := infrastructure.NewDocumentExtractor()
	chunker := infrastructure.NewRuneChunker(minRunes, maxRunes, overlap)

	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return ChunkRunSummary{}, fmt.Errorf("read docs dir: %w", err)
	}

	totalChunks := 0
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		var ct domain.ContentType
		switch ext {
		case ".pdf":
			ct = domain.ContentTypePDF
		case ".docx":
			ct = domain.ContentTypeDOCX
		case ".txt":
			ct = domain.ContentTypeTXT
		default:
			continue
		}

		data, err := os.ReadFile(filepath.Join(docsDir, e.Name()))
		if err != nil {
			return ChunkRunSummary{}, err
		}
		pages, err := extractor.ExtractPages(ct, data)
		if err != nil {
			return ChunkRunSummary{}, fmt.Errorf("extract %s: %w", e.Name(), err)
		}
		chunks := chunker.ChunkPages(pages)

		sum := sha256.Sum256(data)
		doc, err := docRepo.CreateDocument(ctx, domain.Document{
			WorkspaceID: user.WorkspaceID,
			UploadedBy:  user.ID,
			Filename:    e.Name(),
			StoredPath:  "eval/" + e.Name(),
			ContentType: ct,
			SizeBytes:   int64(len(data)),
			SHA256:      hex.EncodeToString(sum[:]),
		})
		if err != nil {
			return ChunkRunSummary{}, err
		}

		texts := make([]string, len(chunks))
		for i, ch := range chunks {
			texts[i] = ch.Content
		}
		vecs, err := embedder.Embed(ctx, texts)
		if err != nil {
			return ChunkRunSummary{}, fmt.Errorf("embed %s: %w", e.Name(), err)
		}

		maxPage := 1
		for _, p := range pages {
			if p.Page > maxPage {
				maxPage = p.Page
			}
		}
		if err := docRepo.SaveChunksAndMarkReady(ctx, doc.ID, user.WorkspaceID, maxPage, embedder.Model(), chunks, vecs); err != nil {
			return ChunkRunSummary{}, err
		}
		totalChunks += len(chunks)
	}

	askPrompt := ""
	if raw, err := os.ReadFile("prompts/ask_v1.txt"); err == nil {
		askPrompt = strings.TrimSpace(string(raw))
	}
	askUC := usecases.NewAskUsecase(vectorStore, convRepo, embedder, llm, usecases.AskConfig{
		TopK:          topK,
		MinScore:      minScore,
		PromptVersion: "v1",
		SystemPrompt:  askPrompt,
		EmbedTimeout:  timeout,
		LLMTimeout:    timeout,
		DBTimeout:     10 * time.Second,
	})

	summary := ChunkRunSummary{
		ChunkMinRunes: minRunes,
		ChunkMaxRunes: maxRunes,
		OverlapRunes:  overlap,
		ChunkCount:    totalChunks,
	}

	for _, q := range questions {
		start := time.Now()

		// 1. Check hit-rate@3 for answerable questions.
		hit3 := false
		if q.Answerable {
			var qVec []float32
			if qe, ok := embedder.(domain.QueryEmbedder); ok {
				qVec, err = qe.EmbedQuery(ctx, q.Question)
			} else {
				var vs [][]float32
				vs, err = embedder.Embed(ctx, []string{q.Question})
				if len(vs) > 0 {
					qVec = vs[0]
				}
			}
			if err != nil {
				return ChunkRunSummary{}, fmt.Errorf("embed eval question %s: %w", q.ID, err)
			}
			top3, err := vectorStore.SearchChunks(ctx, user.WorkspaceID, embedder.Model(), qVec, 3, 0.0)
			if err != nil {
				return ChunkRunSummary{}, err
			}
			for _, r := range top3 {
				if r.DocumentName == q.ExpectedDocument && r.Page == q.ExpectedPage {
					hit3 = true
					break
				}
			}
		}

		// 2. Run full RAG /ask.
		resp, err := askUC.Ask(ctx, user.WorkspaceID, user.ID, domain.AskInput{Question: q.Question})
		elapsedMS := time.Since(start).Milliseconds()

		recordMetrics := func(gm *GroupMetrics) {
			gm.TotalQuestions++
			gm.TotalLatencyMS += elapsedMS
			if q.Answerable {
				gm.AnswerableTotal++
				if hit3 {
					gm.HitAt3++
				}
				if err == nil && resp.Warning == nil && len(resp.Citations) > 0 && containsAnyKeyword(resp.Answer, q.ExpectedKeywords) {
					gm.Grounded++
				}
			} else {
				gm.RefusalTotal++
				if err == nil && strings.TrimSpace(resp.Answer) == domain.RefusalAnswer {
					gm.CorrectRefusal++
				}
			}
		}

		recordMetrics(&summary.Overall)
		if q.Language == "am" {
			recordMetrics(&summary.Amharic)
		} else {
			recordMetrics(&summary.English)
		}

		if err != nil {
			summary.Misses = append(summary.Misses, QuestionOutcome{ID: q.ID, Lang: q.Language, Status: "error", Detail: err.Error()})
		} else if q.Answerable && (!hit3 || resp.Warning != nil || len(resp.Citations) == 0 || !containsAnyKeyword(resp.Answer, q.ExpectedKeywords)) {
			summary.Misses = append(summary.Misses, QuestionOutcome{
				ID:     q.ID,
				Lang:   q.Language,
				Status: "miss",
				Detail: fmt.Sprintf("hit@3=%v cites=%d warning=%v", hit3, len(resp.Citations), resp.Warning != nil),
			})
		} else if !q.Answerable && strings.TrimSpace(resp.Answer) != domain.RefusalAnswer {
			summary.Misses = append(summary.Misses, QuestionOutcome{
				ID:     q.ID,
				Lang:   q.Language,
				Status: "false_answer",
				Detail: "expected refusal, got: " + truncateEval(resp.Answer, 80),
			})
		}
	}

	return summary, nil
}

func renderEvalReport(
	embedProv, embedModel, llmProv, llmModel string,
	minScore float64,
	totalQuestions int,
	summaries []ChunkRunSummary,
	generatedAt time.Time,
) string {
	var b strings.Builder
	b.WriteString("# DocuAsk — RAG Evaluation Report\n\n")
	b.WriteString(fmt.Sprintf("- **Generated:** %s\n", generatedAt.Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("- **Embedder:** `%s` (`%s`)\n", embedProv, embedModel))
	b.WriteString(fmt.Sprintf("- **LLM:** `%s` (`%s`)\n", llmProv, llmModel))
	b.WriteString(fmt.Sprintf("- **Dataset:** `testdata/eval.json` (%d questions) · `ASK_MIN_SCORE=%.2f`\n\n", totalQuestions, minScore))

	b.WriteString("## Chunk Size Comparison (Overall)\n\n")
	b.WriteString("| Chunk Size (runes) | Chunks | Hit-Rate@3 | Grounded Rate | Correct Refusal Rate | Avg Latency |\n")
	b.WriteString("| ------------------ | ------ | ---------- | ------------- | -------------------- | ----------- |\n")
	for _, s := range summaries {
		b.WriteString(fmt.Sprintf("| %d–%d (overlap %d) | %d | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %d ms |\n",
			s.ChunkMinRunes, s.ChunkMaxRunes, s.OverlapRunes, s.ChunkCount,
			s.Overall.HitRateAt3(), s.Overall.HitAt3, s.Overall.AnswerableTotal,
			s.Overall.GroundedRate(), s.Overall.Grounded, s.Overall.AnswerableTotal,
			s.Overall.RefusalRate(), s.Overall.CorrectRefusal, s.Overall.RefusalTotal,
			s.Overall.AvgLatencyMS(),
		))
	}

	b.WriteString("\n## English vs Amharic Breakdown\n\n")
	b.WriteString("| Chunk Size | Language | Hit-Rate@3 | Grounded Rate | Correct Refusal Rate |\n")
	b.WriteString("| ---------- | -------- | ---------- | ------------- | -------------------- |\n")
	for _, s := range summaries {
		b.WriteString(fmt.Sprintf("| %d–%d | English (`en`) | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %.1f%% (%d/%d) |\n",
			s.ChunkMinRunes, s.ChunkMaxRunes,
			s.English.HitRateAt3(), s.English.HitAt3, s.English.AnswerableTotal,
			s.English.GroundedRate(), s.English.Grounded, s.English.AnswerableTotal,
			s.English.RefusalRate(), s.English.CorrectRefusal, s.English.RefusalTotal,
		))
		b.WriteString(fmt.Sprintf("| %d–%d | Amharic (`am`) | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %.1f%% (%d/%d) |\n",
			s.ChunkMinRunes, s.ChunkMaxRunes,
			s.Amharic.HitRateAt3(), s.Amharic.HitAt3, s.Amharic.AnswerableTotal,
			s.Amharic.GroundedRate(), s.Amharic.Grounded, s.Amharic.AnswerableTotal,
			s.Amharic.RefusalRate(), s.Amharic.CorrectRefusal, s.Amharic.RefusalTotal,
		))
	}

	for _, s := range summaries {
		b.WriteString(fmt.Sprintf("\n## Diagnostics (%d–%d runes)\n\n", s.ChunkMinRunes, s.ChunkMaxRunes))
		if len(s.Misses) == 0 {
			b.WriteString("All questions passed.\n")
			continue
		}
		b.WriteString("| Question ID | Lang | Status | Detail |\n")
		b.WriteString("| ----------- | ---- | ------ | ------ |\n")
		for _, m := range s.Misses {
			b.WriteString(fmt.Sprintf("| `%s` | `%s` | `%s` | %s |\n", m.ID, m.Lang, m.Status, m.Detail))
		}
	}

	return b.String()
}

func containsAnyKeyword(answer string, keywords []string) bool {
	if len(keywords) == 0 {
		return true
	}
	lower := strings.ToLower(answer)
	for _, kw := range keywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func loadEvalDataset(path string) ([]EvalQuestion, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []EvalQuestion
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, errors.New("eval dataset is empty")
	}
	return items, nil
}

func parseChunkSizes(raw string) []int {
	var out []int
	for _, part := range strings.Split(raw, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 100 {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return []int{800, 500}
	}
	return out
}

func truncateEval(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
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

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseIntEnv(key string, fallback int) int {
	if raw := os.Getenv(key); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func parseFloatEnv(key string, fallback float64) float64 {
	if raw := os.Getenv(key); raw != "" {
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			return f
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
