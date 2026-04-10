package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/service"
)

// RegisterRoutes 注册 API 路由。
func RegisterRoutes(r *gin.Engine, app *service.App) {
	v1 := r.Group("/api/v1")
	{
		v1.GET("/health", healthHandler(app))
		v1.POST("/problems", createProblemHandler(app))
		v1.POST("/sandbox/run", runSandboxHandler(app))
	}
}
