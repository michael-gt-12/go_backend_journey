package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	domain "docuask/Domain"
	usecases "docuask/Usecases"
)

// ConversationController handles GET /conversations and GET /conversations/:id (FR-50).
type ConversationController struct {
	usecase usecases.ConversationUsecase
}

// NewConversationController creates a ConversationController.
func NewConversationController(usecase usecases.ConversationUsecase) *ConversationController {
	return &ConversationController{usecase: usecase}
}

func (ctrl *ConversationController) List(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	filter := domain.ConversationFilter{Page: 1, Limit: 10}
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil || page < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid page parameter"})
			return
		}
		filter.Page = page
	}
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid limit parameter (must be 1-100)"})
			return
		}
		filter.Limit = limit
	}

	convs, total, err := ctrl.usecase.List(c.Request.Context(), claims.UserID, filter)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidAskInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list conversations"})
		return
	}

	c.Header("X-Total-Count", strconv.FormatInt(total, 10))
	c.Header("X-Page", strconv.Itoa(filter.Page))
	c.Header("X-Limit", strconv.Itoa(filter.Limit))
	c.JSON(http.StatusOK, convs)
}

func (ctrl *ConversationController) Get(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	detail, err := ctrl.usecase.Get(c.Request.Context(), claims.UserID, c.Param("id"))
	if err != nil {
		if errors.Is(err, domain.ErrConversationNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get conversation"})
		return
	}
	c.JSON(http.StatusOK, detail)
}
