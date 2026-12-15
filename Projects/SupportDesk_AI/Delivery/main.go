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

	"supportdesk_ai/Delivery/controllers"
	"supportdesk_ai/Delivery/routers"
	"supportdesk_ai/Delivery/workers"
	infrastructure "supportdesk_ai/Infrastructure"
	repositories "supportdesk_ai/Repositories"
	usecases "supportdesk_ai/Usecases"
	"supportdesk_ai/migrations"
)

func main() {
	timeout := parseDurationEnv("LLM_TIMEOUT", 60*time.Second)
	geminiRPM := parseIntEnv("GEMINI_RPM", 10)
	workerCount := parseIntEnv("WORKER_COUNT", 2)
	pollInterval := parseDurationEnv("POLL_INTERVAL", 2*time.Second)

	llmClient, err := infrastructure.NewLLMClient(infrastructure.LLMConfig{
		Provider:     os.Getenv("LLM_PROVIDER"),
		OllamaURL:    os.Getenv("OLLAMA_URL"),
		OllamaModel:  os.Getenv("OLLAMA_MODEL"),
		GeminiAPIKey: os.Getenv("GEMINI_API_KEY"),
		GeminiModel:  os.Getenv("GEMINI_MODEL"),
		GeminiRPM:    geminiRPM,
		Timeout:      timeout,
	})
	if err != nil {
		log.Fatalf("invalid LLM configuration: %v", err)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	if webhookSecret == "" {
		log.Fatal("WEBHOOK_SECRET is required")
	}

	accessTTL := parseDurationEnv("ACCESS_TOKEN_TTL", 15*time.Minute)
	refreshTTL := parseDurationEnv("REFRESH_TOKEN_TTL", 168*time.Hour)
	tokenSvc, err := infrastructure.NewJWTService(os.Getenv("JWT_SECRET"), accessTTL)
	if err != nil {
		log.Fatalf("invalid JWT configuration: %v", err)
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

	promptVersion := "v2"
	systemPrompt := ""
	if rawPrompt, err := os.ReadFile("prompts/triage_v2.txt"); err == nil {
		systemPrompt = strings.TrimSpace(string(rawPrompt))
	} else {
		log.Printf("warning: could not read prompts/triage_v2.txt (%v); using built-in default prompt", err)
	}

	ticketRepo := repositories.NewPostgresTicketRepository(pool)
	authRepo := repositories.NewPostgresAuthRepository(pool)
	webhookUC := usecases.NewWebhookUsecase(ticketRepo, 5*time.Second)
	triageUC := usecases.NewTriageUsecaseWithPrompt(llmClient, promptVersion, systemPrompt, timeout)
	authUC := usecases.NewAuthUsecase(authRepo, infrastructure.NewBcryptHasher(), tokenSvc, refreshTTL, 5*time.Second)
	reviewUC := usecases.NewReviewUsecase(ticketRepo, 5*time.Second)

	webhookCtrl := controllers.NewWebhookController(webhookUC, webhookSecret)
	authCtrl := controllers.NewAuthController(authUC, tokenSvc)
	reviewCtrl := controllers.NewReviewController(reviewUC)
	r := routers.SetupRouter(pool, webhookCtrl, authCtrl, reviewCtrl, tokenSvc)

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

	workerPool := workers.NewTriageWorkerPool(ticketRepo, triageUC, workers.TriageWorkerConfig{
		WorkerCount:  workerCount,
		PollInterval: pollInterval,
		JobTimeout:   timeout + 15*time.Second,
	})
	workerPool.Start(ctx)

	go func() {
		log.Printf("SupportDesk AI listening on 0.0.0.0:%s (workers=%d)", port, workerCount)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down SupportDesk AI...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful HTTP shutdown error: %v", err)
	}
	if err := workerPool.StopAndWait(shutdownCtx); err != nil {
		log.Printf("worker pool shutdown timeout: %v", err)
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
