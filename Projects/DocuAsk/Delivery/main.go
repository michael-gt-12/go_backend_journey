package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"docuask/Delivery/controllers"
	"docuask/Delivery/routers"
	"docuask/Delivery/workers"
	infrastructure "docuask/Infrastructure"
	repositories "docuask/Repositories"
	usecases "docuask/Usecases"
	"docuask/migrations"
)

func main() {
	embedDim := parseIntEnv("EMBED_DIM", 768)
	embedBatchSize := parseIntEnv("EMBED_BATCH_SIZE", 32)
	geminiRPM := parseIntEnv("GEMINI_RPM", 10)
	llmTimeout := parseDurationEnv("LLM_TIMEOUT", 60*time.Second)
	maxUploadMB := parseIntEnv("MAX_UPLOAD_MB", 10)
	maxUploadBytes := int64(maxUploadMB) * 1024 * 1024
	workerCount := parseIntEnv("WORKER_COUNT", 2)
	pollInterval := parseDurationEnv("POLL_INTERVAL", 2*time.Second)
	accessTTL := parseDurationEnv("ACCESS_TOKEN_TTL", 15*time.Minute)
	refreshTTL := parseDurationEnv("REFRESH_TOKEN_TTL", 168*time.Hour)

	askTopK := parseIntEnv("ASK_TOP_K", 5)
	askMinScore := parseFloatEnv("ASK_MIN_SCORE", 0.3)
	historyMessages := parseIntEnv("HISTORY_MESSAGES", 6)

	llmClient, err := infrastructure.NewLLMClient(infrastructure.LLMConfig{
		Provider: os.Getenv("LLM_PROVIDER"),
		APIKey:   os.Getenv("GEMINI_API_KEY"),
		Model:    os.Getenv("GEMINI_MODEL"),
		RPM:      geminiRPM,
		Timeout:  llmTimeout,
	})
	if err != nil {
		log.Fatalf("invalid LLM configuration: %v", err)
	}

	embedder, err := infrastructure.NewEmbedder(infrastructure.EmbedderConfig{
		Provider:   os.Getenv("EMBED_PROVIDER"),
		Dimensions: embedDim,
		APIKey:     os.Getenv("GEMINI_API_KEY"),
		Model:      os.Getenv("EMBED_MODEL"),
		RPM:        geminiRPM,
		Timeout:    llmTimeout,
	})
	if err != nil {
		log.Fatalf("invalid embedder configuration: %v", err)
	}
	log.Printf("DocuAsk embedder initialized (model=%s, dims=%d)", embedder.Model(), embedder.Dimensions())

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	tokenSvc, err := infrastructure.NewJWTService(os.Getenv("JWT_SECRET"), accessTTL)
	if err != nil {
		log.Fatalf("invalid JWT configuration: %v", err)
	}

	objectStore, err := infrastructure.NewObjectStore(infrastructure.StorageConfig{
		Provider:            os.Getenv("STORAGE_PROVIDER"),
		UploadDir:           os.Getenv("UPLOAD_DIR"),
		CloudinaryCloudName: os.Getenv("CLOUDINARY_CLOUD_NAME"),
		CloudinaryAPIKey:    os.Getenv("CLOUDINARY_API_KEY"),
		CloudinaryAPISecret: os.Getenv("CLOUDINARY_API_SECRET"),
		Timeout:             30 * time.Second,
	})
	if err != nil {
		log.Fatalf("invalid storage configuration: %v", err)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()

	pool, err := pgxpool.New(startupCtx, databaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(startupCtx); err != nil {
		log.Fatalf("ping database: %v", err)
	}

	if applied, err := infrastructure.RunMigrations(migrations.FS, databaseURL); err != nil {
		log.Fatalf("database migrations failed: %v", err)
	} else if applied {
		log.Println("database migrations applied")
	} else {
		log.Println("database migrations up to date")
	}

	vectorStore := repositories.NewVectorStore(pool)
	if err := vectorStore.CheckEmbeddingDimension(startupCtx, embedder.Dimensions()); err != nil {
		log.Fatalf("embedding dimension check failed: %v", err)
	}

	authRepo := repositories.NewPostgresAuthRepository(pool)
	docRepo := repositories.NewPostgresDocumentRepository(pool)
	convRepo := repositories.NewPostgresConversationRepository(pool)

	askPrompt := readPromptFile("prompts/ask_v1.txt")
	askStreamPrompt := readPromptFile("prompts/ask_stream_v1.txt")
	rewritePrompt := readPromptFile("prompts/rewrite_v1.txt")

	authUC := usecases.NewAuthUsecase(authRepo, infrastructure.NewBcryptHasher(), tokenSvc, refreshTTL, 5*time.Second)
	docUC := usecases.NewDocumentUsecase(docRepo, objectStore, maxUploadBytes, 5*time.Second, 30*time.Second)
	searchUC := usecases.NewSearchUsecase(vectorStore, embedder, llmTimeout, 5*time.Second)
	askUC := usecases.NewAskUsecase(vectorStore, convRepo, embedder, llmClient, usecases.AskConfig{
		TopK:            askTopK,
		MinScore:        askMinScore,
		HistoryMessages: historyMessages,
		PromptVersion:   "v1",
		SystemPrompt:    askPrompt,
		StreamPrompt:    askStreamPrompt,
		RewritePrompt:   rewritePrompt,
		LLMModelName:    os.Getenv("GEMINI_MODEL"),
		EmbedTimeout:    llmTimeout,
		LLMTimeout:      llmTimeout,
		DBTimeout:       5 * time.Second,
	})
	convUC := usecases.NewConversationUsecase(convRepo, 5*time.Second)

	authCtrl := controllers.NewAuthController(authUC)
	docCtrl := controllers.NewDocumentController(docUC, maxUploadBytes)
	searchCtrl := controllers.NewSearchController(searchUC)
	askCtrl := controllers.NewAskController(askUC)
	convCtrl := controllers.NewConversationController(convUC)

	r := routers.SetupRouter(pool, authCtrl, docCtrl, searchCtrl, askCtrl, convCtrl, tokenSvc)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:              "0.0.0.0:" + port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	workerPool := workers.NewIngestionWorkerPool(
		docRepo,
		docRepo,
		objectStore,
		infrastructure.NewDocumentExtractor(),
		infrastructure.NewRuneChunker(500, 800, 80),
		embedder,
		workers.IngestionWorkerConfig{
			WorkerCount:    workerCount,
			PollInterval:   pollInterval,
			EmbedBatchSize: embedBatchSize,
		},
	)
	workerPool.Start(ctx)

	go func() {
		log.Printf("DocuAsk listening on 0.0.0.0:%s (workers=%d)", port, workerCount)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down DocuAsk...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful HTTP shutdown error: %v", err)
	}
	if err := workerPool.StopAndWait(shutdownCtx); err != nil {
		log.Printf("ingestion worker shutdown timeout: %v", err)
	}
}

func parseDurationEnv(key string, fallback time.Duration) time.Duration {
	if raw := os.Getenv(key); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func parseIntEnv(key string, fallback int) int {
	if raw := os.Getenv(key); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func parseFloatEnv(key string, fallback float64) float64 {
	if raw := os.Getenv(key); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

func readPromptFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("warning: could not read %s (%v); using built-in default prompt", path, err)
		return ""
	}
	return strings.TrimSpace(string(raw))
}
