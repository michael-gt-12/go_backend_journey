package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	infrastructure "opsagent/Infrastructure"
	repositories "opsagent/Repositories"
	tools "opsagent/Tools"
	"opsagent/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := envOrDefault("PORT", "8080")
	databaseURL := mustEnv(logger, "DATABASE_URL")
	toolsDatabaseURL := envOrDefault("TOOLS_DATABASE_URL", databaseURL)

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

	toolsPool, err := pgxpool.New(startupCtx, toolsDatabaseURL)
	if err != nil {
		logger.Error("connect tools postgres", "error", err.Error())
		os.Exit(1)
	}
	defer toolsPool.Close()

	opsRepo := repositories.NewPostgresOpsRepository(toolsPool)
	registry := tools.NewRegistry()
	registry.MustRegister(tools.NewGetOrderTool(opsRepo))
	registry.MustRegister(tools.NewGetStockTool(opsRepo))

	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) {
		if err := pool.Ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("opsagent listening", "port", port)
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
