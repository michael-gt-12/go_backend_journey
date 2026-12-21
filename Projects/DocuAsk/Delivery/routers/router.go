package routers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"docuask/Delivery/controllers"
	"docuask/Delivery/middleware"
	domain "docuask/Domain"
)

// HealthPinger checks backing service readiness.
type HealthPinger interface {
	Ping(ctx context.Context) error
}

// SetupRouter configures all HTTP routes for DocuAsk.
func SetupRouter(
	db HealthPinger,
	authCtrl *controllers.AuthController,
	docCtrl *controllers.DocumentController,
	searchCtrl *controllers.SearchController,
	askCtrl *controllers.AskController,
	convCtrl *controllers.ConversationController,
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

	r.GET("/demo", func(c *gin.Context) {
		c.File("web/demo.html")
	})

	if authCtrl != nil {
		r.POST("/register", authCtrl.Register)
		r.POST("/login", authCtrl.Login)
		r.POST("/refresh", authCtrl.Refresh)
		r.POST("/logout", authCtrl.Logout)
	}

	if docCtrl != nil && tokens != nil {
		docs := r.Group("/documents")
		docs.Use(middleware.JWTAuth(tokens))
		docs.POST("", docCtrl.Upload)
		docs.GET("", docCtrl.List)
		docs.GET("/:id", docCtrl.Get)
		docs.DELETE("/:id", docCtrl.Delete)
	}

	if searchCtrl != nil && tokens != nil {
		r.GET("/search", middleware.JWTAuth(tokens), searchCtrl.Search)
	}

	if askCtrl != nil && tokens != nil {
		r.POST("/ask", middleware.JWTAuth(tokens), askCtrl.Ask)
		r.POST("/ask/stream", middleware.JWTAuth(tokens), askCtrl.AskStream)
	}

	if convCtrl != nil && tokens != nil {
		convs := r.Group("/conversations")
		convs.Use(middleware.JWTAuth(tokens))
		convs.GET("", convCtrl.List)
		convs.GET("/:id", convCtrl.Get)
	}

	return r
}
