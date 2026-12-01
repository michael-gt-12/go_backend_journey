package controllers

import (
	"errors"
	"log"
	"net/http"

	"task_manager/Domain"
	"task_manager/Usecases"

	"github.com/gin-gonic/gin"
)

// roleContextKey is the key your auth middleware uses to store the caller's
// role in the Gin context (c.Set("role", ...)). Change it if yours differs.
const roleContextKey = "role"

type reassignRequest struct {
	FromUserID string `json:"from_user_id" binding:"required"`
	ToUserID   string `json:"to_user_id" binding:"required"`
}

// ReassignHandler handles POST /tasks/reassign (admin only).
//
//	200 {"moved": N}        success (N may be 0)
//	400 {"error": "..."}    bad body, invalid ids, same user
//	403 {"error": "..."}    caller is not an admin
//	404 {"error": "..."}    one of the users does not exist
//	500 {"error": "..."}    anything else (no SQL details leaked)
func ReassignHandler(uc Usecases.ReassignUsecase) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req reassignRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "from_user_id and to_user_id are required"})
			return
		}

		moved, err := uc.ReassignTasks(c.Request.Context(), c.GetString(roleContextKey), req.FromUserID, req.ToUserID)
		if err != nil {
			switch {
			case errors.Is(err, Domain.ErrReassignForbidden):
				c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			case errors.Is(err, Domain.ErrReassignInvalidID), errors.Is(err, Domain.ErrReassignSameUser):
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			case errors.Is(err, Domain.ErrReassignUserNotFound):
				c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			default:
				log.Printf("reassign tasks failed: %v", err) // details stay in the server log
				c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			}
			return
		}

		c.JSON(http.StatusOK, gin.H{"moved": moved})
	}
}
