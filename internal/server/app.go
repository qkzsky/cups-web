package server

import (
	"cups-web/internal/logger"
	"cups-web/internal/store"

	"github.com/gin-gonic/gin"
)

var appStore *store.Store
var uploadDir string

// logError logs an error with request context and returns JSON response
func logError(c *gin.Context, code int, msg string, err error) {
	fields := map[string]string{
		"method": c.Request.Method,
		"path":   c.Request.URL.Path,
	}
	if err != nil {
		logger.Error(msg, err, fields)
		c.JSON(code, gin.H{"error": msg + ": " + err.Error()})
	} else {
		logger.Error(msg, nil, fields)
		c.JSON(code, gin.H{"error": msg})
	}
}

// logRequest logs request info
func logRequest(c *gin.Context, msg string) {
	logger.Info(msg, map[string]string{
		"method": c.Request.Method,
		"path":   c.Request.URL.Path,
	})
}
