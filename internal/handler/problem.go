package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/repository"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/service"
)

type createProblemRequest struct {
	Title string `json:"title" binding:"required"`
	Brief string `json:"brief"`
}

func createProblemHandler(app *service.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req createProblemRequest
		if !BindJSON(c, &req) {
			return
		}
		p, err := app.CreateProblem(c.Request.Context(), service.CreateProblemInput{
			Title: req.Title,
			Brief: req.Brief,
		})
		if err != nil {
			if errors.Is(err, repository.ErrUnavailable) {
				JSONError(c, http.StatusServiceUnavailable, "database_unavailable", "database is not configured or unavailable")
				return
			}
			JSONError(c, http.StatusInternalServerError, "internal_error", "failed to create problem")
			return
		}
		JSON(c, http.StatusCreated, p)
	}
}
