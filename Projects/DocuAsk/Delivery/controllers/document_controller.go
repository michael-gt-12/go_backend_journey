package controllers

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"docuask/Delivery/middleware"
	domain "docuask/Domain"
	usecases "docuask/Usecases"
)

// DocumentController handles document upload, listing, reading, and deletion.
type DocumentController struct {
	usecase        usecases.DocumentUsecase
	maxUploadBytes int64
}

// NewDocumentController creates a DocumentController.
func NewDocumentController(usecase usecases.DocumentUsecase, maxUploadBytes int64) *DocumentController {
	if maxUploadBytes <= 0 {
		maxUploadBytes = 10 * 1024 * 1024
	}
	return &DocumentController{
		usecase:        usecase,
		maxUploadBytes: maxUploadBytes,
	}
}

// Upload handles POST /documents (FR-7 to FR-12).
func (ctrl *DocumentController) Upload(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, ctrl.maxUploadBytes+64*1024)
	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "uploaded file exceeds max size limit"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required"})
		return
	}

	if fileHeader.Size == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "uploaded file is empty"})
		return
	}
	if fileHeader.Size > ctrl.maxUploadBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "uploaded file exceeds max size limit"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to open uploaded file"})
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, ctrl.maxUploadBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read uploaded file"})
		return
	}
	if int64(len(data)) > ctrl.maxUploadBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "uploaded file exceeds max size limit"})
		return
	}

	res, err := ctrl.usecase.Upload(c.Request.Context(), claims.WorkspaceID, claims.UserID, fileHeader.Filename, data)
	if err != nil {
		writeDocumentError(c, err)
		return
	}

	if res.Duplicate {
		c.JSON(http.StatusOK, gin.H{
			"document_id": res.Document.ID,
			"status":      res.Document.Status,
			"duplicate":   true,
		})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"document_id": res.Document.ID,
		"status":      res.Document.Status,
	})
}

// List handles GET /documents (FR-13).
func (ctrl *DocumentController) List(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	filter := domain.DocumentFilter{Page: 1, Limit: 10}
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

	docs, total, err := ctrl.usecase.List(c.Request.Context(), claims.WorkspaceID, filter)
	if err != nil {
		writeDocumentError(c, err)
		return
	}

	c.Header("X-Total-Count", strconv.FormatInt(total, 10))
	c.Header("X-Page", strconv.Itoa(filter.Page))
	c.Header("X-Limit", strconv.Itoa(filter.Limit))
	c.JSON(http.StatusOK, docs)
}

// Get handles GET /documents/:id (FR-14).
func (ctrl *DocumentController) Get(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	doc, err := ctrl.usecase.Get(c.Request.Context(), claims.WorkspaceID, c.Param("id"))
	if err != nil {
		writeDocumentError(c, err)
		return
	}
	c.JSON(http.StatusOK, doc)
}

// Delete handles DELETE /documents/:id (FR-15).
func (ctrl *DocumentController) Delete(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	if err := ctrl.usecase.Delete(c.Request.Context(), claims.WorkspaceID, c.Param("id")); err != nil {
		writeDocumentError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func extractClaims(c *gin.Context) (domain.AccessClaims, bool) {
	val, exists := c.Get(middleware.ContextClaimsKey)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return domain.AccessClaims{}, false
	}
	claims, ok := val.(domain.AccessClaims)
	if !ok || claims.UserID == "" || claims.WorkspaceID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return domain.AccessClaims{}, false
	}
	return claims, true
}

func writeDocumentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidDocumentInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrUnsupportedMediaType):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrDocumentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
