package routers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"llmgateway/Delivery/controllers"
	"llmgateway/Delivery/middleware"
	domain "llmgateway/Domain"
)

// RouterDeps bundles dependencies for SetupRouter.
type RouterDeps struct {
	AdminToken      string
	AdminUsecase    domain.AdminUsecase
	AdminController *controllers.AdminController
	ChatController  *controllers.ChatController
	HealthCheck     func(ctx context.Context) error
}

// SetupRouter configures all HTTP routes and middleware.
func SetupRouter(deps RouterDeps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestIDMiddleware())

	r.GET("/healthz", func(c *gin.Context) {
		if deps.HealthCheck != nil {
			if err := deps.HealthCheck(c.Request.Context()); err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	admin := r.Group("/admin")
	admin.Use(middleware.AdminAuthMiddleware(deps.AdminToken))
	{
		admin.POST("/tenants", deps.AdminController.CreateTenant)
		admin.POST("/tenants/:id/keys", deps.AdminController.CreateAPIKey)
		admin.DELETE("/keys/:id", deps.AdminController.RevokeAPIKey)
	}

	v1 := r.Group("/v1")
	v1.Use(middleware.APIKeyAuthMiddleware(deps.AdminUsecase))
	{
		v1.POST("/chat", deps.ChatController.Chat)
	}

	return r
}
