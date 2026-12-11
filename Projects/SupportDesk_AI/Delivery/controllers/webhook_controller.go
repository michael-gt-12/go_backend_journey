package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	domain "supportdesk_ai/Domain"
	infrastructure "supportdesk_ai/Infrastructure"
	usecases "supportdesk_ai/Usecases"
)

// MaxWebhookBodyBytes is the 64 KB body limit enforced by FR-12.
const MaxWebhookBodyBytes = 64 * 1024

// WebhookController handles incoming signed webhook requests.
type WebhookController struct {
	usecase       usecases.WebhookUsecase
	webhookSecret string
	now           func() time.Time
}

// NewWebhookController creates a WebhookController.
func NewWebhookController(usecase usecases.WebhookUsecase, webhookSecret string) *WebhookController {
	return &WebhookController{
		usecase:       usecase,
		webhookSecret: webhookSecret,
		now:           time.Now,
	}
}

// HandleTicketWebhook verifies HMAC + timestamp, validates payload, and ingests the ticket idempotently.
func (ctrl *WebhookController) HandleTicketWebhook(c *gin.Context) {
	if c.Request.Body == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": infrastructure.ErrMissingWebhookHeaders.Error()})
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(c.Request.Body, MaxWebhookBodyBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
		return
	}
	if len(rawBody) > MaxWebhookBodyBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body exceeds 64 KB limit"})
		return
	}

	ts := c.GetHeader(infrastructure.HeaderWebhookTimestamp)
	sig := c.GetHeader(infrastructure.HeaderWebhookSignature)
	if err := infrastructure.VerifyWebhookSignature(
		ctrl.webhookSecret,
		ts,
		sig,
		rawBody,
		ctrl.now(),
		infrastructure.DefaultWebhookMaxSkew,
	); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}

	var input domain.WebhookTicketInput
	if err := json.Unmarshal(rawBody, &input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON payload"})
		return
	}

	res, err := ctrl.usecase.IngestTicket(c.Request.Context(), input)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidWebhookPayload) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process webhook"})
		return
	}

	if res.Replay {
		c.JSON(http.StatusOK, gin.H{
			"ticket_id": res.TicketID,
			"status":    "already_received",
		})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"ticket_id": res.TicketID,
		"status":    "received",
	})
}

