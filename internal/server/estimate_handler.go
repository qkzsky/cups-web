package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type estimateResp struct {
	Pages     int  `json:"pages"`
	Estimated bool `json:"estimated"`
}

func estimateHandler(c *gin.Context) {
	logRequest(c, "start estimate handler")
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

	tmpPath, cleanup, err := saveTempUpload(file, fh.Filename)
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to save file", err)
		return
	}
	defer cleanup()

	countCtx, cancel := convertTimeoutContext(c.Request.Context())
	defer cancel()
	pages, estimated, err := countPages(countCtx, tmpPath, fh.Filename)
	if err != nil {
		logError(c, http.StatusBadRequest, "failed to read pages", err)
		return
	}
	if pages < 1 {
		pages = 1
	}

	logRequest(c, "estimate completed")
	c.JSON(http.StatusOK, estimateResp{
		Pages:     pages,
		Estimated: estimated,
	})
}