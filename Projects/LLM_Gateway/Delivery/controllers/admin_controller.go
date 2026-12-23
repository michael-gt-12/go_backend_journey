package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	domain "llmgateway/Domain"
)

// AdminController handles tenant and API-key administrative endpoints.
type AdminController struct {
	uc domain.AdminUsecase
}

// NewAdminController creates an AdminController.
func NewAdminController(uc domain.AdminUsecase) *AdminController {
	return &AdminController{uc: uc}
}

type createTenantRequest struct {
	Name              string `json:"name" binding:"required"`
	MonthlyTokenQuota int64  `json:"monthly_token_quota"`
	CacheTTLSeconds   int    `json:"cache_ttl_seconds"`
}

func (ctrl *AdminController) CreateTenant(c *gin.Context) {
	var req createTenantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	tenant, err := ctrl.uc.CreateTenant(c.Request.Context(), req.Name, req.MonthlyTokenQuota, req.CacheTTLSeconds)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrTenantConflict):
			c.JSON(http.StatusConflict, gin.H{"error": "tenant name already exists"})
		case errors.Is(err, domain.ErrInvalidInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create tenant"})
		}
		return
	}
	c.JSON(http.StatusCreated, tenant)
}

func (ctrl *AdminController) CreateAPIKey(c *gin.Context) {
	tenantID := c.Param("id")
	created, err := ctrl.uc.CreateAPIKey(c.Request.Context(), tenantID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "tenant not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create api key"})
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (ctrl *AdminController) RevokeAPIKey(c *gin.Context) {
	keyID := c.Param("id")
	err := ctrl.uc.RevokeAPIKey(c.Request.Context(), keyID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "api key not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to revoke api key"})
		return
	}
	c.Status(http.StatusNoContent)
}
