package server

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
)

var staticFS http.Handler

func initStatic() error {
	sub, err := fs.Sub(embeddedFS, "static")
	if err != nil {
		return err
	}
	staticFS = http.StripPrefix("/static/", http.FileServer(http.FS(sub)))
	return nil
}

func staticHandler(c *gin.Context) {
	staticFS.ServeHTTP(c.Writer, c.Request)
}