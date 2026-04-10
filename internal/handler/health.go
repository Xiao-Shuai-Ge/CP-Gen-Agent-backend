package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/service"
)

func healthHandler(app *service.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		st := app.Health(c.Request.Context())
		JSON(c, http.StatusOK, st)
	}
}
