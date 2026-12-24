package controllers

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"llmgateway/Delivery/middleware"
	domain "llmgateway/Domain"
)

// UsageController handles GET /usage and GET /admin/usage.
type UsageController struct {
	uc domain.UsageUsecase
}

// NewUsageController constructs a UsageController.
func NewUsageController(uc domain.UsageUsecase) *UsageController {
	return &UsageController{uc: uc}
}

func (ctrl *UsageController) GetTenantUsage(c *gin.Context) {
	from, to, err := parseTimeRange(c.Query("from"), c.Query("to"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tenantID := c.GetString(middleware.ContextTenantIDKey)
	items, err := ctrl.uc.GetTenantUsage(c.Request.Context(), tenantID, from, to)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to query usage"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"from":  from.UTC().Format(time.RFC3339),
		"to":    to.UTC().Format(time.RFC3339),
		"usage": items,
	})
}

func (ctrl *UsageController) GetAdminUsage(c *gin.Context) {
	from, to, err := parseTimeRange(c.Query("from"), c.Query("to"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	items, err := ctrl.uc.GetAdminUsage(c.Request.Context(), from, to)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to query admin usage"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"from":  from.UTC().Format(time.RFC3339),
		"to":    to.UTC().Format(time.RFC3339),
		"usage": items,
	})
}

func parseTimeRange(fromStr, toStr string) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := now

	if fromStr != "" {
		parsed, err := parseTimestamp(fromStr, false)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("invalid 'from' timestamp (use RFC3339 or YYYY-MM-DD)")
		}
		from = parsed
	}
	if toStr != "" {
		parsed, err := parseTimestamp(toStr, true)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("invalid 'to' timestamp (use RFC3339 or YYYY-MM-DD)")
		}
		to = parsed
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, errors.New("'to' must not be before 'from'")
	}
	return from, to, nil
}

func parseTimestamp(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		if endOfDay {
			return t.UTC().Add(24*time.Hour - time.Nanosecond), nil
		}
		return t.UTC(), nil
	}
	return time.Time{}, errors.New("invalid timestamp")
}
