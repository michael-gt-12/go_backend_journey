package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	infrastructure "docuask/Infrastructure"
)

func main() {
	embedDim := 768
	if raw := os.Getenv("EMBED_DIM"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			embedDim = parsed
		}
	}

	embedder, err := infrastructure.NewEmbedder(infrastructure.EmbedderConfig{
		Provider:   os.Getenv("EMBED_PROVIDER"),
		Dimensions: embedDim,
	})
	if err != nil {
		log.Fatalf("invalid embedder configuration: %v", err)
	}
	log.Printf("DocuAsk embedder initialized (model=%s, dims=%d)", embedder.Model(), embedder.Dimensions())

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	srv := &http.Server{
		Addr:              "0.0.0.0:" + port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("DocuAsk listening on 0.0.0.0:%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
