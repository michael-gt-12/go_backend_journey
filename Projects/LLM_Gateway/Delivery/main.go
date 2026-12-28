package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"llmgateway/Delivery/controllers"
	"llmgateway/Delivery/routers"
	domain "llmgateway/Domain"
	infrastructure "llmgateway/Infrastructure"
	repositories "llmgateway/Repositories"
	usecases "llmgateway/Usecases"
	"llmgateway/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := envOrDefault("PORT", "8080")
	databaseURL := mustEnv(logger, "DATABASE_URL")
	redisURL := mustEnv(logger, "REDIS_URL")
	adminToken := mustEnv(logger, "ADMIN_TOKEN")
	geminiAPIKey := os.Getenv("GEMINI_API_KEY")
	geminiRPM := envIntOrDefault("GEMINI_RPM", 10)
	rateLimitRPM := envIntOrDefault("RATE_LIMIT_RPM", 60)
	maxOutputTokens := envIntOrDefault("MAX_OUTPUT_TOKENS", 1024)
	maxPromptChars := envIntOrDefault("MAX_PROMPT_CHARS", 20000)
	maxRequestCostUSD := envFloatOrDefault("MAX_REQUEST_COST_USD", 0.05)
	maxAttempts := envIntOrDefault("MAX_ATTEMPTS", 3)
	breakerFailures := envIntOrDefault("BREAKER_FAILURES", 5)
	breakerCooldown := envDurationOrDefault("BREAKER_COOLDOWN", 30*time.Second)
	requestTimeout := envDurationOrDefault("REQUEST_TIMEOUT", 60*time.Second)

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

	applied, err := infrastructure.RunMigrations(migrations.FS, databaseURL)
	if err != nil {
		logger.Error("run migrations", "error", err.Error())
		os.Exit(1)
	}
	if applied {
		logger.Info("database migrations applied")
	}

	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		logger.Error("parse redis url", "error", err.Error())
		os.Exit(1)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()

	tenantRepo := repositories.NewPostgresTenantRepository(pool)
	aliasRepo := repositories.NewPostgresAliasRepository(pool)
	usageRepo := repositories.NewPostgresUsageRepository(pool)
	rateLimiter := infrastructure.NewRedisRateLimiter(redisClient, rateLimitRPM, logger)
	metrics := infrastructure.NewPrometheusMetrics()
	breakers := infrastructure.NewBreakerRegistry(breakerFailures, breakerCooldown, logger)
	breakers.SetStateObserver(metrics.SetBreakerState)
	cache := infrastructure.NewRedisCache(redisClient, logger)

	clients := map[string]domain.LLMClient{
		"fake":   infrastructure.NewFakeClient(),
		"gemini": infrastructure.NewGeminiClient(geminiAPIKey, "", geminiRPM, requestTimeout),
	}

	adminUC := usecases.NewAdminUsecase(tenantRepo)
	chatUC := usecases.NewChatUsecase(aliasRepo, tenantRepo, usageRepo, rateLimiter, breakers, cache, metrics, clients, usecases.ChatConfig{
		MaxOutputTokens:   maxOutputTokens,
		MaxPromptChars:    maxPromptChars,
		MaxRequestCostUSD: maxRequestCostUSD,
		MaxAttempts:       maxAttempts,
		RequestTimeout:    requestTimeout,
	})
	usageUC := usecases.NewUsageUsecase(usageRepo)

	router := routers.SetupRouter(routers.RouterDeps{
		AdminToken:      adminToken,
		Logger:          logger,
		MetricsHandler:  metrics.Handler(),
		AdminUsecase:    adminUC,
		AdminController: controllers.NewAdminController(adminUC),
		ChatController:  controllers.NewChatController(chatUC),
		UsageController: controllers.NewUsageController(usageUC),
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
		logger.Info("llm gateway listening", "port", port)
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

func envFloatOrDefault(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
	}
	return def
}
