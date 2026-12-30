package routers

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"opsagent/Delivery/controllers"
	"opsagent/Delivery/middleware"
	domain "opsagent/Domain"
)

// RouterDeps bundles dependencies for SetupRouter.
type RouterDeps struct {
	Logger         *slog.Logger
	JWTService     domain.JWTService
	AuthController *controllers.AuthController
	ChatController *controllers.ChatController
	HealthCheck    func(ctx context.Context) error
}

// SetupRouter configures all OpsAgent HTTP routes.
func SetupRouter(deps RouterDeps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.RequestLoggerMiddleware(deps.Logger))

	r.GET("/healthz", func(c *gin.Context) {
		if deps.HealthCheck != nil {
			if err := deps.HealthCheck(c.Request.Context()); err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	r.POST("/register", deps.AuthController.Register)
	r.POST("/login", deps.AuthController.Login)

	authed := r.Group("/")
	authed.Use(middleware.JWTAuthMiddleware(deps.JWTService))
	{
		authed.POST("/chat", deps.ChatController.Chat)
		authed.GET("/conversations/:id", deps.ChatController.GetConversation)
	}

	return r
}
