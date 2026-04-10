package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/service"
)

type runSandboxRequest struct {
	Language string `json:"language" binding:"required"`
	Code     string `json:"code" binding:"required"`
	Input    string `json:"input"`
}

func runSandboxHandler(app *service.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req runSandboxRequest
		if !BindJSON(c, &req) {
			return
		}
		out, err := app.RunSandboxCode(c.Request.Context(), service.RunSandboxCodeInput{
			Language: req.Language,
			Code:     req.Code,
			Input:    req.Input,
		})
		if err != nil {
			if errors.Is(err, service.ErrInvalidArgument) {
				JSONError(c, http.StatusBadRequest, "invalid_request", err.Error())
				return
			}
			if errors.Is(err, service.ErrSandboxDisabled) {
				JSONError(c, http.StatusServiceUnavailable, "sandbox_unavailable", "sandbox is not configured or not implemented")
				return
			}
			slog.Error("sandbox run failed", "err", err)
			JSONError(c, http.StatusInternalServerError, "internal_error", "failed to run sandbox")
			return
		}
		JSON(c, http.StatusOK, out)
	}
}
