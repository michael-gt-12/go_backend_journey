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

// SearchController handles GET /search semantic chunk retrieval (FR-33 to FR-36).
type SearchController struct {
	usecase usecases.SearchUsecase
}

// NewSearchController creates a SearchController.
func NewSearchController(usecase usecases.SearchUsecase) *SearchController {
	return &SearchController{usecase: usecase}
}

// Search handles GET /search?q=&k=&min_score=.
func (ctrl *SearchController) Search(c *gin.Context) {
	claims, ok := extractClaims(c)
	if !ok {
		return
	}

	filter := domain.SearchFilter{
		Query:    c.Query("q"),
		K:        5,
		MinScore: 0.0,
	}

	if raw := strings.TrimSpace(c.Query("k")); raw != "" {
		k, err := strconv.Atoi(raw)
		if err != nil || k < 1 || k > 10 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid k parameter (must be 1-10)"})
			return
		}
		filter.K = k
	}

	if raw := strings.TrimSpace(c.Query("min_score")); raw != "" {
		ms, err := strconv.ParseFloat(raw, 64)
		if err != nil || ms < -1.0 || ms > 1.0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid min_score parameter"})
			return
		}
		filter.MinScore = ms
	}

	results, err := ctrl.usecase.Search(c.Request.Context(), claims.WorkspaceID, filter)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidSearchQuery) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "search failed"})
		return
	}

	c.JSON(http.StatusOK, results)
}
