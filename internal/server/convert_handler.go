package server

import (
	"io"
	"net/http"
	"os"
	"path/filepath"

	"cups-web/internal/logger"
	"github.com/gin-gonic/gin"
)

func convertHandler(c *gin.Context) {
	logRequest(c, "start convert handler")
	// Expect multipart form
	if err := c.Request.ParseMultipartForm(64 << 20); err != nil {
		logError(c, http.StatusBadRequest, "invalid multipart form", err)
		return
	}
	file, fh, err := c.Request.FormFile("file")
	if err != nil {
		logError(c, http.StatusBadRequest, "missing file field", err)
		return
	}
	defer file.Close()

	inPath, cleanup, err := saveTempUpload(file, fh.Filename)
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to save file", err)
		return
	}
	defer cleanup()

	ctx, cancel := convertTimeoutContext(c.Request.Context())
	defer cancel()
	outPath, outCleanup, err := convertOfficeToPDF(ctx, inPath)
	if err != nil {
		logError(c, http.StatusInternalServerError, "conversion failed", err)
		return
	}
	defer outCleanup()

	base := filepath.Base(fh.Filename)
	ext := filepath.Ext(base)
	name := base[0 : len(base)-len(ext)]

	// Stream PDF back
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", "attachment; filename=\""+name+".pdf\"")
	pdfFile, err := os.Open(outPath)
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to open converted file", err)
		return
	}
	defer pdfFile.Close()
	if _, err := io.Copy(c.Writer, pdfFile); err != nil {
		logger.Error("failed to stream converted file", err, map[string]string{
			"method": c.Request.Method,
			"path":   c.Request.URL.Path,
		})
		return
	}
	logRequest(c, "convert completed: "+fh.Filename)
}
