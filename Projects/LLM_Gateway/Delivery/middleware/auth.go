package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	domain "llmgateway/Domain"
)

const (
	ContextRequestIDKey = "request_id"
	ContextTenantIDKey  = "tenant_id"
	ContextKeyIDKey     = "key_id"
)

// RequestIDMiddleware attaches a unique request ID to context and X-Request-ID header.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		buf := make([]byte, 12)
		_, _ = rand.Read(buf)
		reqID := "req_" + hex.EncodeToString(buf)
		c.Set(ContextRequestIDKey, reqID)
		c.Header("X-Request-ID", reqID)
		c.Next()
	}
}

// RequestLoggerMiddleware logs every HTTP request in structured JSON with request_id.
// It never logs Authorization headers, API keys, admin tokens, prompts, or answers (FR-37, FR-38).
func RequestLoggerMiddleware(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		attrs := []any{
			"request_id", c.GetString(ContextRequestIDKey),
			"method", c.Request.Method,
			"path", c.FullPath(),
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
		}
		if tenantID := c.GetString(ContextTenantIDKey); tenantID != "" {
			attrs = append(attrs, "tenant_id", tenantID)
		}
		if keyID := c.GetString(ContextKeyIDKey); keyID != "" {
			attrs = append(attrs, "key_id", keyID)
		}
		logger.Info("http request", attrs...)
	}
}

// AdminAuthMiddleware enforces constant-time Bearer token authentication for admin routes.
func AdminAuthMiddleware(adminToken string) gin.HandlerFunc {
	expected := []byte(adminToken)
	return func(c *gin.Context) {
		token, ok := extractBearerToken(c.GetHeader("Authorization"))
		if !ok || len(expected) == 0 || subtle.ConstantTimeCompare([]byte(token), expected) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	}
}

// APIKeyAuthMiddleware authenticates client Bearer gw_... keys and populates tenant_id and key_id.
func APIKeyAuthMiddleware(adminUC domain.AdminUsecase) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawKey, ok := extractBearerToken(c.GetHeader("Authorization"))
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		authCtx, err := adminUC.AuthenticateKey(c.Request.Context(), rawKey)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Set(ContextTenantIDKey, authCtx.TenantID)
		c.Set(ContextKeyIDKey, authCtx.KeyID)
		c.Next()
	}
}

func extractBearerToken(header string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", false
	}
	return token, true
}
