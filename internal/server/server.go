package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"cups-web/internal/ipp"
	"cups-web/internal/logger"
	"cups-web/internal/store"

	"github.com/gin-gonic/gin"
)

func Run() {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = filepath.Join("data", "cups-web.db")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		logger.Fatal("failed to create data dir", err, nil)
	}
	var err error
	appStore, err = store.Open(context.Background(), dbPath)
	if err != nil {
		logger.Fatal("failed to open database", err, nil)
	}

	uploadDir = os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		logger.Fatal("failed to create uploads dir", err, nil)
	}

	// Initialize templates and static files
	if err := initTemplates(); err != nil {
		logger.Fatal("failed to load templates", err, nil)
	}
	if err := initStatic(); err != nil {
		logger.Fatal("failed to load static files", err, nil)
	}

	// Set gin to release mode for production
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	// Main page
	r.GET("/", indexHandler)

	// Static files
	r.GET("/static/*filepath", staticHandler)

	// API routes
	api := r.Group("/api")
	{
		api.GET("/printers", printersHandler)
		api.POST("/print", printHandler)
		api.POST("/convert", convertHandler)
		api.POST("/estimate", estimateHandler)
		api.GET("/print-records", printRecordsHandler)
		api.GET("/print-records/:id/file", printRecordFileHandler)
		api.GET("/print-records/:id/status", printRecordStatusHandler)
		api.DELETE("/print-records/:id", printRecordCleanupHandler)
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	startMaintenance(appStore, uploadDir)

	fmt.Println("listening on", addr)
	if err := srv.ListenAndServe(); err != nil {
		logger.Fatal("server failed", err, nil)
	}
}

func indexHandler(c *gin.Context) {
	if c.Request.URL.Path != "/" {
		c.Status(http.StatusNotFound)
		return
	}
	if err := renderIndex(c.Writer); err != nil {
		c.Status(http.StatusInternalServerError)
	}
}

func printersHandler(c *gin.Context) {
	logRequest(c, "list printers")
	cupsHost := os.Getenv("CUPS_HOST")
	if cupsHost == "" {
		cupsHost = "localhost"
	}

	printers, err := ipp.ListPrinters(cupsHost)
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to list printers", err)
		return
	}

	c.JSON(http.StatusOK, printers)
}
