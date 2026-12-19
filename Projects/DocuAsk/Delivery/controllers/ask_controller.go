package controllers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	domain "docuask/Domain"
	usecases "docuask/Usecases"
)

// AskController handles POST /ask RAG question answering (FR-38 to FR-46).
type AskController struct {
	usecase usecases.AskUsecase
}

// NewAskController creates an AskController.
func NewAskController(usecase usecases.AskUsecase) *AskController {
	return &AskController{usecase: usecase}
}

// Ask handles POST /ask.
func (ctrl *AskController) Ask(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	var input domain.AskInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON payload"})
		return
	}

	resp, err := ctrl.usecase.Ask(c.Request.Context(), claims.WorkspaceID, claims.UserID, input)
	if err != nil {
		writeAskError(c, err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

func writeAskError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidAskInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrConversationNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidLLMOutput):
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrRateLimited):
		retrySecs := 15
		var rlErr *domain.RateLimitError
		if errors.As(err, &rlErr) && rlErr.RetryAfter > 0 {
			retrySecs = int(rlErr.RetryAfter.Seconds())
			if retrySecs < 1 {
				retrySecs = 1
			}
		}
		c.Header("Retry-After", strconv.Itoa(retrySecs))
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "LLM provider rate limited; please retry"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to answer question"})
	}
}
