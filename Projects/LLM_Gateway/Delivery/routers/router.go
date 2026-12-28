package routers

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"llmgateway/Delivery/controllers"
	"llmgateway/Delivery/middleware"
	domain "llmgateway/Domain"
)

// RouterDeps bundles dependencies for SetupRouter.
type RouterDeps struct {
	AdminToken      string
	Logger          *slog.Logger
	MetricsHandler  http.Handler
	AdminUsecase    domain.AdminUsecase
	AdminController *controllers.AdminController
	ChatController  *controllers.ChatController
	UsageController *controllers.UsageController
	HealthCheck     func(ctx context.Context) error
}

// SetupRouter configures all HTTP routes and middleware.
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

	if deps.MetricsHandler != nil {
		r.GET("/metrics", middleware.AdminAuthMiddleware(deps.AdminToken), gin.WrapH(deps.MetricsHandler))
	}

	admin := r.Group("/admin")
	admin.Use(middleware.AdminAuthMiddleware(deps.AdminToken))
	{
		admin.POST("/tenants", deps.AdminController.CreateTenant)
		admin.POST("/tenants/:id/keys", deps.AdminController.CreateAPIKey)
		admin.DELETE("/keys/:id", deps.AdminController.RevokeAPIKey)
		if deps.UsageController != nil {
			admin.GET("/usage", deps.UsageController.GetAdminUsage)
		}
	}

	keyAuth := middleware.APIKeyAuthMiddleware(deps.AdminUsecase)
	if deps.UsageController != nil {
		r.GET("/usage", keyAuth, deps.UsageController.GetTenantUsage)
	}

	v1 := r.Group("/v1")
	v1.Use(keyAuth)
	{
		v1.POST("/chat", deps.ChatController.Chat)
	}

	return r
}
