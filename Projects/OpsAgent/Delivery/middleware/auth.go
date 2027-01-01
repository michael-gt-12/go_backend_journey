package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	domain "opsagent/Domain"
)

const (
	ContextRequestIDKey = "request_id"
	ContextUserIDKey    = "user_id"
	ContextRoleKey      = "role"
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

// RequestLoggerMiddleware logs requests in structured JSON without leaking tokens or passwords (FR-33).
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
		if uid := c.GetString(ContextUserIDKey); uid != "" {
			attrs = append(attrs, "user_id", uid)
		}
		logger.Info("http request", attrs...)
	}
}

// JWTAuthMiddleware parses Bearer JWT and populates user_id and role strictly from the token (FR-2).
func JWTAuthMiddleware(jwtSvc domain.JWTService) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.SplitN(strings.TrimSpace(c.GetHeader("Authorization")), " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		caller, err := jwtSvc.ParseToken(strings.TrimSpace(parts[1]))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Set(ContextUserIDKey, caller.UserID)
		c.Set(ContextRoleKey, caller.Role)
		c.Next()
	}
}

// RequireRole restricts a route group to callers with the specified role (e.g. "manager").
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString(ContextRoleKey) != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}
