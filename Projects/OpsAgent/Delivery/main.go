package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"opsagent/Delivery/controllers"
	"opsagent/Delivery/routers"
	domain "opsagent/Domain"
	infrastructure "opsagent/Infrastructure"
	repositories "opsagent/Repositories"
	tools "opsagent/Tools"
	usecases "opsagent/Usecases"
	"opsagent/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := envOrDefault("PORT", "8080")
	databaseURL := mustEnv(logger, "DATABASE_URL")
	migrateDatabaseURL := envOrDefault("MIGRATE_DATABASE_URL", databaseURL)
	toolsDatabaseURL := envOrDefault("TOOLS_DATABASE_URL", databaseURL)
	jwtSecret := mustEnv(logger, "JWT_SECRET")

	llmProvider := strings.ToLower(envOrDefault("LLM_PROVIDER", "fake"))
	geminiAPIKey := os.Getenv("GEMINI_API_KEY")
	geminiModel := envOrDefault("GEMINI_MODEL", "gemini-3.5-flash-lite")

	maxSteps := envIntOrDefault("MAX_STEPS", 6)
	maxRunTokens := envIntOrDefault("MAX_RUN_TOKENS", 8000)
	runTimeout := envDurationOrDefault("RUN_TIMEOUT", 45*time.Second)
	historyLimit := envIntOrDefault("HISTORY_LIMIT", 10)
	maxMessageChars := envIntOrDefault("MAX_MESSAGE_CHARS", 2000)

	systemPrompt := loadPromptOrDefault("prompts/system_v1.txt", "You are OpsAgent, an internal operations assistant.")

	startupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(startupCtx, databaseURL)
	if err != nil {
		logger.Error("connect postgres", "error", err.Error())
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(startupCtx); err != nil {
		logger.Error("ping postgres", "error", err.Error())
		os.Exit(1)
	}

	applied, err := infrastructure.RunMigrations(migrations.FS, migrateDatabaseURL)
	if err != nil {
		logger.Error("run migrations", "error", err.Error())
		os.Exit(1)
	}
	if applied {
		logger.Info("database migrations applied")
	}

	toolsPool, err := pgxpool.New(startupCtx, toolsDatabaseURL)
	if err != nil {
		logger.Error("connect tools postgres", "error", err.Error())
		os.Exit(1)
	}
	defer toolsPool.Close()

	opsRepo := repositories.NewPostgresOpsRepository(toolsPool)
	userRepo := repositories.NewPostgresUserRepository(pool)
	convRepo := repositories.NewPostgresConversationRepository(pool)
	approvalRepo := repositories.NewPostgresApprovalRepository(pool)
	auditRepo := repositories.NewPostgresAuditRepository(pool)

	registry := tools.NewRegistry()
	registry.MustRegister(tools.NewGetOrderTool(opsRepo))
	registry.MustRegister(tools.NewGetStockTool(opsRepo))
	registry.MustRegister(tools.NewDraftRefundTool(opsRepo))

	var llmClient domain.LLMClient
	switch llmProvider {
	case "gemini":
		llmClient = infrastructure.NewGeminiClient(geminiAPIKey, geminiModel, "", runTimeout)
	default:
		llmClient = infrastructure.NewFakeClient()
	}

	hasher := infrastructure.NewBcryptHasher(0)
	jwtSvc := infrastructure.NewHS256JWTService(jwtSecret, 24*time.Hour)
	authUC := usecases.NewAuthUsecase(userRepo, hasher, jwtSvc)
	chatUC := usecases.NewAgentUsecase(llmClient, registry, convRepo, usecases.AgentConfig{
		SystemPrompt:    systemPrompt,
		MaxSteps:        maxSteps,
		MaxRunTokens:    maxRunTokens,
		RunTimeout:      runTimeout,
		HistoryLimit:    historyLimit,
		MaxMessageChars: maxMessageChars,
	})
	chatUC.SetApprovalAndAudit(approvalRepo, auditRepo)
	approvalUC := usecases.NewApprovalUsecase(approvalRepo, auditRepo)

	router := routers.SetupRouter(routers.RouterDeps{
		Logger:             logger,
		JWTService:         jwtSvc,
		AuthController:     controllers.NewAuthController(authUC),
		ChatController:     controllers.NewChatController(chatUC),
		ApprovalController: controllers.NewApprovalController(approvalUC),
		HealthCheck: func(ctx context.Context) error {
			return pool.Ping(ctx)
		},
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("opsagent listening", "port", port, "llm_provider", llmProvider)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err.Error())
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err.Error())
	}
}

func loadPromptOrDefault(path, def string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return def
	}
	return string(b)
}

func mustEnv(logger *slog.Logger, key string) string {
	val := os.Getenv(key)
	if val == "" {
		logger.Error("missing required environment variable", "key", key)
		os.Exit(1)
	}
	return val
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envIntOrDefault(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return def
}

func envDurationOrDefault(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return def
}
