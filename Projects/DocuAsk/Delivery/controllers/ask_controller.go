package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	domain "docuask/Domain"
	usecases "docuask/Usecases"
)

// AskController handles POST /ask and POST /ask/stream (FR-38 to FR-49).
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

// AskStream handles POST /ask/stream using Server-Sent Events (FR-47 to FR-49).
func (ctrl *AskController) AskStream(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	var input domain.AskInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON payload"})
		return
	}

	started := false
	err := ctrl.usecase.AskStream(c.Request.Context(), claims.WorkspaceID, claims.UserID, input, usecases.StreamCallbacks{
		OnStart: func() {
			started = true
			c.Header("Content-Type", "text/event-stream")
			c.Header("Cache-Control", "no-cache")
			c.Header("Connection", "keep-alive")
			c.Header("X-Accel-Buffering", "no")
			c.Status(http.StatusOK)
			c.Writer.Flush()
		},
		OnToken: func(token string) error {
			return writeSSEEvent(c, "token", gin.H{"text": token})
		},
		OnCitations: func(citations []domain.Citation, warning *string) error {
			return writeSSEEvent(c, "citations", gin.H{
				"citations": citations,
				"warning":   warning,
			})
		},
		OnDone: func(conversationID, messageID string) error {
			return writeSSEEvent(c, "done", gin.H{
				"conversation_id": conversationID,
				"message_id":      messageID,
			})
		},
	})
	if err != nil {
		if !started {
			writeAskError(c, err)
			return
		}
		if c.Request.Context().Err() == nil {
			_ = writeSSEEvent(c, "error", gin.H{"error": err.Error()})
		}
	}
}

func writeSSEEvent(c *gin.Context, event string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, raw); err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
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
