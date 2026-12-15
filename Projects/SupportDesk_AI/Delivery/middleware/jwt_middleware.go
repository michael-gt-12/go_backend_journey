package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	domain "supportdesk_ai/Domain"
)

// ContextClaimsKey is the Gin context key holding the authenticated AccessClaims.
const ContextClaimsKey = "auth_claims"

// JWTAuth requires a valid Bearer access token and aborts with 401 otherwise (FR-4).
func JWTAuth(tokens domain.TokenService) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(authHeader, prefix) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid authorization header"})
			return
		}

		rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, prefix))
		if rawToken == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}

		claims, err := tokens.ParseAccessToken(rawToken)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		c.Set(ContextClaimsKey, claims)
		c.Next()
	}
}
