package controllers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"opsagent/Delivery/middleware"
	domain "opsagent/Domain"
)

// ApprovalController handles manager approval and audit endpoints.
type ApprovalController struct {
	uc domain.ApprovalUsecase
}

// NewApprovalController constructs an ApprovalController.
func NewApprovalController(uc domain.ApprovalUsecase) *ApprovalController {
	return &ApprovalController{uc: uc}
}

func (ctrl *ApprovalController) ListApprovals(c *gin.Context) {
	items, err := ctrl.uc.ListApprovals(c.Request.Context(), c.Query("status"))
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list approvals"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"approvals": items})
}

func (ctrl *ApprovalController) Approve(c *gin.Context) {
	caller := domain.Caller{
		UserID: c.GetString(middleware.ContextUserIDKey),
		Role:   c.GetString(middleware.ContextRoleKey),
	}
	reqID := c.GetString(middleware.ContextRequestIDKey)

	act, refund, err := ctrl.uc.Approve(c.Request.Context(), caller, c.Param("id"), reqID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "pending action not found"})
		case errors.Is(err, domain.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrActionConflict):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to approve action"})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"action": act,
		"refund": refund,
	})
}

type rejectRequest struct {
	Reason string `json:"reason" binding:"required"`
}

func (ctrl *ApprovalController) Reject(c *gin.Context) {
	var req rejectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reject reason is required"})
		return
	}

	caller := domain.Caller{
		UserID: c.GetString(middleware.ContextUserIDKey),
		Role:   c.GetString(middleware.ContextRoleKey),
	}
	reqID := c.GetString(middleware.ContextRequestIDKey)

	act, err := ctrl.uc.Reject(c.Request.Context(), caller, c.Param("id"), req.Reason, reqID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "pending action not found"})
		case errors.Is(err, domain.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		case errors.Is(err, domain.ErrActionConflict):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reject action"})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"action": act})
}

func (ctrl *ApprovalController) ListAudit(c *gin.Context) {
	entries, err := ctrl.uc.ListAudit(c.Request.Context(), c.Query("request_id"), c.Query("conversation_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to query audit log"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"audit": entries})
}
