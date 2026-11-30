package routers

import (
	"github.com/gin-gonic/gin"

	"task_manager/Delivery/controllers"
	"task_manager/Infrastructure"
	"task_manager/Usecases"
)

// SetupRouter registers all routes and attaches the auth middleware.
// reassignUC may be nil (DB_DRIVER=mongo); then POST /tasks/reassign is not registered.
func SetupRouter(h *controllers.Controller, jwtService *Infrastructure.JWTService, reassignUC Usecases.ReassignUsecase) *gin.Engine {
	r := gin.Default()

	// Public routes
	r.POST("/register", h.Register)
	r.POST("/login", h.Login)

	// Any logged-in user. Task ownership (own tasks only, admins see all)
	// is enforced in the usecase layer, not here.
	auth := r.Group("/")
	auth.Use(Infrastructure.AuthMiddleware(jwtService))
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
