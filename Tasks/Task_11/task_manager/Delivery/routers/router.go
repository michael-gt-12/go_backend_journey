package routers

import (
	"github.com/gin-gonic/gin"

	"task_manager/Delivery/controllers"
	"task_manager/Infrastructure"
	"task_manager/Usecases"
)

// RateLimits holds the optional rate limit middleware.
type RateLimits struct {
	General gin.HandlerFunc // protected routes, per user
	Auth    gin.HandlerFunc // /login and /register, per IP
}

// SetupRouter registers all routes and attaches the auth middleware.
// reassignUC may be nil (DB_DRIVER=mongo); then POST /tasks/reassign is not registered.
func SetupRouter(h *controllers.Controller, jwtService *Infrastructure.JWTService, reassignUC Usecases.ReassignUsecase, limits ...RateLimits) *gin.Engine {
	r := gin.Default()
	// We run without a reverse proxy, so ignore X-Forwarded-For: otherwise a
	// client could fake its IP and dodge the limiter.
	_ = r.SetTrustedProxies(nil)

	// Public routes
	public := r.Group("/")
	if len(limits) > 0 {
		public.Use(limits[0].Auth)
	}
	public.POST("/register", h.Register)
	public.POST("/login", h.Login)

	// Session routes: the refresh token in the body is the credential, so no
	// JWT needed. They use the general (per-IP here) limit, not the strict
	// login limit, so a client refreshing every 15 minutes is never blocked.
	session := r.Group("/")
	if len(limits) > 0 {
		session.Use(limits[0].General)
	}
	session.POST("/refresh", h.Refresh)
	session.POST("/logout", h.Logout)

	// Any logged-in user. Task ownership (own tasks only, admins see all)
	// is enforced in the usecase layer, not here.
	auth := r.Group("/")
	auth.Use(Infrastructure.AuthMiddleware(jwtService))
	if len(limits) > 0 {
		auth.Use(limits[0].General) // after auth, so it can limit per user
	}
	auth.GET("/tasks", h.GetTasks)
	auth.GET("/tasks/:id", h.GetTask)
	auth.POST("/tasks", h.CreateTask)
	auth.PUT("/tasks/:id", h.UpdateTask)
	auth.DELETE("/tasks/:id", h.DeleteTask)

	// Admin only
	admin := auth.Group("/")
	admin.Use(Infrastructure.AdminOnly())
	admin.POST("/promote/:id", h.Promote)
	if reassignUC != nil {
		admin.POST("/tasks/reassign", controllers.ReassignHandler(reassignUC))
	}

	return r
}
