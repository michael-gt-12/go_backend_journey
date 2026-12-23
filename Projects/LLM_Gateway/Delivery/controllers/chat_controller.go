package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"llmgateway/Delivery/middleware"
	domain "llmgateway/Domain"
)

// ChatController handles POST /v1/chat.
type ChatController struct {
	uc domain.ChatUsecase
}

// NewChatController creates a ChatController.
func NewChatController(uc domain.ChatUsecase) *ChatController {
	return &ChatController{uc: uc}
}

func (ctrl *ChatController) Chat(c *gin.Context) {
	var req domain.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	authCtx := domain.AuthContext{
		TenantID: c.GetString(middleware.ContextTenantIDKey),
		KeyID:    c.GetString(middleware.ContextKeyIDKey),
	}
	reqID := c.GetString(middleware.ContextRequestIDKey)

	resp, err := ctrl.uc.Chat(c.Request.Context(), authCtx, reqID, req)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUnknownAlias), errors.Is(err, domain.ErrInvalidInput), errors.Is(err, domain.ErrCostExceeded):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrPromptTooLarge):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrUpstreamUnavailable):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
		return
	}

	c.JSON(http.StatusOK, resp)
}
