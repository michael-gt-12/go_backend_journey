package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"supportdesk_ai/Delivery/middleware"
	domain "supportdesk_ai/Domain"
	usecases "supportdesk_ai/Usecases"
)

// ReviewController handles listing, reading, and reviewing support tickets.
type ReviewController struct {
	usecase usecases.ReviewUsecase
}

// NewReviewController creates a ReviewController.
func NewReviewController(usecase usecases.ReviewUsecase) *ReviewController {
	return &ReviewController{usecase: usecase}
}

// ListTickets handles GET /tickets with filtering and pagination headers (FR-22, FR-23).
func (ctrl *ReviewController) ListTickets(c *gin.Context) {
	filter := domain.TicketFilter{
		Page:  1,
		Limit: 10,
	}

	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		s := domain.TicketStatus(raw)
		if !domain.IsValidTicketStatus(s) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status filter"})
			return
		}
		filter.Status = &s
	}

	if raw := strings.TrimSpace(c.Query("category")); raw != "" {
		cat := domain.Category(raw)
		if !domain.IsValidCategory(cat) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid category filter"})
			return
		}
		filter.Category = &cat
	}

	if raw := strings.TrimSpace(c.Query("priority")); raw != "" {
		prio := domain.Priority(raw)
		if !domain.IsValidPriority(prio) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid priority filter"})
			return
		}
		filter.Priority = &prio
	}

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

	items, total, err := ctrl.usecase.ListTickets(c.Request.Context(), filter)
	if err != nil {
		writeReviewError(c, err)
		return
	}

	c.Header("X-Total-Count", strconv.FormatInt(total, 10))
	c.Header("X-Page", strconv.Itoa(filter.Page))
	c.Header("X-Limit", strconv.Itoa(filter.Limit))
	c.JSON(http.StatusOK, items)
}

// GetTicket handles GET /tickets/:id (FR-24).
func (ctrl *ReviewController) GetTicket(c *gin.Context) {
	item, err := ctrl.usecase.GetTicket(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

// ReviewTicket handles PATCH /tickets/:id (FR-25 to FR-27).
func (ctrl *ReviewController) ReviewTicket(c *gin.Context) {
	claimsVal, exists := c.Get(middleware.ContextClaimsKey)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	claims, ok := claimsVal.(domain.AccessClaims)
	if !ok || claims.UserID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var input domain.ReviewTicketInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON payload"})
		return
	}

	updated, err := ctrl.usecase.ReviewTicket(c.Request.Context(), c.Param("id"), claims.UserID, input)
	if err != nil {
		writeReviewError(c, err)
		return
	}

	c.JSON(http.StatusOK, updated)
}

func writeReviewError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidReviewInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrTicketNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrTicketNotReviewable):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
