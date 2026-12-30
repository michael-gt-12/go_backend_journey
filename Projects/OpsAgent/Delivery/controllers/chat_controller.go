package controllers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"opsagent/Delivery/middleware"
	domain "opsagent/Domain"
)

// ChatController handles POST /chat and GET /conversations/:id.
type ChatController struct {
	uc domain.ChatUsecase
}

// NewChatController constructs a ChatController.
func NewChatController(uc domain.ChatUsecase) *ChatController {
	return &ChatController{uc: uc}
}

func (ctrl *ChatController) Chat(c *gin.Context) {
	var req domain.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	caller := domain.Caller{
		UserID: c.GetString(middleware.ContextUserIDKey),
		Role:   c.GetString(middleware.ContextRoleKey),
	}
	reqID := c.GetString(middleware.ContextRequestIDKey)

	resp, err := ctrl.uc.Chat(c.Request.Context(), caller, reqID, req)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "conversation not found"})
		case errors.Is(err, domain.ErrMessageTooLarge):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrUpstreamUnavailable), errors.Is(err, domain.ErrUpstreamError):
			slog.Warn("chat upstream unavailable", "request_id", reqID, "error", err.Error())
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent service unavailable"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
		return
	}

	c.JSON(http.StatusOK, resp)
}

func (ctrl *ChatController) GetConversation(c *gin.Context) {
	caller := domain.Caller{
		UserID: c.GetString(middleware.ContextUserIDKey),
		Role:   c.GetString(middleware.ContextRoleKey),
	}
	detail, err := ctrl.uc.GetConversation(c.Request.Context(), caller, c.Param("id"))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "conversation not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load conversation"})
		return
	}
	c.JSON(http.StatusOK, detail)
}
