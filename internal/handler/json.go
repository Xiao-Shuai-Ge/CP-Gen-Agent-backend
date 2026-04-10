package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// JSON 统一成功响应。
func JSON(c *gin.Context, status int, body any) {
	c.JSON(status, body)
}

// JSONError 统一错误响应。
func JSONError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

// AbortJSONError 写入错误并中止后续中间件。
func AbortJSONError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

// BindJSON 解析 JSON，失败时返回 400。
func BindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		AbortJSONError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return false
	}
	return true
}
