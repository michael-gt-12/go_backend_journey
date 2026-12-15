package routers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"supportdesk_ai/Delivery/controllers"
	"supportdesk_ai/Delivery/middleware"
	domain "supportdesk_ai/Domain"
)

// HealthPinger checks backing service readiness.
type HealthPinger interface {
	Ping(ctx context.Context) error
}

// SetupRouter configures all HTTP routes for SupportDesk AI.
func SetupRouter(
	db HealthPinger,
	webhookCtrl *controllers.WebhookController,
	authCtrl *controllers.AuthController,
	reviewCtrl *controllers.ReviewController,
	tokens domain.TokenService,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) {
		if db != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			if err := db.Ping(ctx); err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	if authCtrl != nil {
		r.POST("/register", authCtrl.Register)
		r.POST("/login", authCtrl.Login)
		r.POST("/refresh", authCtrl.Refresh)
		r.POST("/logout", authCtrl.Logout)
	}

	if webhookCtrl != nil {
		r.POST("/webhooks/tickets", webhookCtrl.HandleTicketWebhook)
	}

	if reviewCtrl != nil && tokens != nil {
		ticketsGroup := r.Group("/tickets")
		ticketsGroup.Use(middleware.JWTAuth(tokens))
		ticketsGroup.GET("", reviewCtrl.ListTickets)
		ticketsGroup.GET("/:id", reviewCtrl.GetTicket)
		ticketsGroup.PATCH("/:id", reviewCtrl.ReviewTicket)
	}

	return r
}
