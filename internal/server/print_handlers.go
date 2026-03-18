package server

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"cups-web/internal/ipp"
	"cups-web/internal/store"

	"github.com/gin-gonic/gin"
)

type printResp struct {
	JobID    string `json:"jobId,omitempty"`
	OK       bool   `json:"ok"`
	Pages    int    `json:"pages"`
	IsDuplex bool   `json:"isDuplex"`
	IsColor  bool   `json:"isColor"`
}

func printHandler(c *gin.Context) {
	logRequest(c, "start print handler")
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

	printer := c.PostForm("printer")
	if printer == "" {
		logError(c, http.StatusBadRequest, "missing printer field", nil)
		return
	}

	isDuplex := c.PostForm("duplex") == "true"
	isColor := c.PostForm("color") == "true"
	dryRun := isTruthy(c.GetHeader("X-Dry-Run")) || isTruthy(c.PostForm("dry_run"))
	pageSel := c.PostForm("pages") // "odd" or "even" for manual duplex
	duplexMode := "simplex"
	pageSet := "all"
	if pageSel == "odd" || pageSel == "even" {
		duplexMode = "manual"
		pageSet = pageSel
		isDuplex = true
	} else if isDuplex {
		duplexMode = "auto"
	}

	storedRel, storedAbs, err := saveUploadedFile(file, fh.Filename, uploadDir)
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to save file", err)
		return
	}

	countCtx, cancel := convertTimeoutContext(c.Request.Context())
	defer cancel()
	printPath := storedAbs
	var printCleanup func()
	printMime := ""
	var pages int
	kind := detectFileKind(storedAbs, fh.Filename)
	forcePDF := pageSel == "odd" || pageSel == "even"
	if forcePDF && kind == fileKindOther {
		_ = os.Remove(storedAbs)
		logError(c, http.StatusBadRequest, "手动双面打印需要 PDF 或可转换的文件（请先转换为 PDF）", nil)
		return
	}
	switch kind {
	case fileKindPDF:
		var err error
		pages, err = countPDFPages(storedAbs)
		if err != nil {
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "failed to read PDF pages", err)
			return
		}
		printMime = "application/pdf"
	case fileKindOffice:
		outPath, cleanup, err := convertOfficeToPDF(countCtx, storedAbs)
		if err != nil {
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "office to PDF conversion failed", err)
			return
		}
		pages, err = countPDFPages(outPath)
		if err != nil {
			cleanup()
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "failed to read converted PDF pages", err)
			return
		}
		_, convertedAbs, err := saveConvertedPDFToUploads(outPath, storedRel, uploadDir)
		if err != nil {
			cleanup()
			_ = os.Remove(storedAbs)
			logError(c, http.StatusInternalServerError, "failed to save converted PDF", err)
			return
		}
		printPath = convertedAbs
		printCleanup = cleanup
		printMime = "application/pdf"
	case fileKindImage:
		outPath, cleanup, err := convertImageToPDF(storedAbs)
		if err != nil {
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "image to PDF conversion failed", err)
			return
		}
		_, convertedAbs, err := saveConvertedPDFToUploads(outPath, storedRel, uploadDir)
		if err != nil {
			cleanup()
			_ = os.Remove(storedAbs)
			logError(c, http.StatusInternalServerError, "failed to save converted PDF", err)
			return
		}
		printPath = convertedAbs
		printCleanup = cleanup
		printMime = "application/pdf"
		pages = 1
	case fileKindText:
		var err error
		pages, err = estimateTextPages(storedAbs)
		if err != nil {
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "failed to estimate text pages", err)
			return
		}
		outPath, cleanup, err := convertTextToPDF(storedAbs)
		if err != nil {
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "text to PDF conversion failed", err)
			return
		}
		_, convertedAbs, err := saveConvertedPDFToUploads(outPath, storedRel, uploadDir)
		if err != nil {
			cleanup()
			_ = os.Remove(storedAbs)
			logError(c, http.StatusInternalServerError, "failed to save converted PDF", err)
			return
		}
		printPath = convertedAbs
		printCleanup = cleanup
		printMime = "application/pdf"
	default:
		var err error
		pages, _, err = countPages(countCtx, storedAbs, fh.Filename)
		if err != nil {
			_ = os.Remove(storedAbs)
			logError(c, http.StatusBadRequest, "failed to read pages", err)
			return
		}
	}
	if pages < 1 {
		pages = 1
	}
	if printCleanup != nil {
		defer printCleanup()
	}

	// Handle page selection for manual duplex printing
	if pageSel == "odd" || pageSel == "even" {
		logRequest(c, fmt.Sprintf("page selection: %s, pages=%d", pageSel, pages))
		// Check if there are pages to print
		if pageSel == "even" && pages < 2 {
			// No even pages (e.g., document has only 1 page), return success early
			c.JSON(http.StatusOK, printResp{
				JobID:    "",
				OK:       true,
				Pages:    0,
				IsDuplex: isDuplex,
				IsColor:  isColor,
			})
			return
		}
	}

	var recordID int64

	err = appStore.WithTx(c.Request.Context(), false, func(tx *sql.Tx) error {
		rec := store.PrintRecord{
			PrinterURI: printer,
			Filename:   fh.Filename,
			StoredPath: storedRel,
			Pages:      pages,
			Status:     "queued",
			IsDuplex:   isDuplex,
			IsColor:    isColor,
			DuplexMode: duplexMode,
			PageSet:    pageSet,
			CreatedAt:  time.Now().UTC().Format(time.RFC3339),
		}
		id, err := store.InsertPrintRecord(c.Request.Context(), tx, &rec)
		if err != nil {
			return err
		}
		recordID = id
		return nil
	})
	if err != nil {
		_ = os.Remove(storedAbs)
		logError(c, http.StatusInternalServerError, "failed to create print record", err)
		return
	}

	job := ""
	status := "printed"
	if dryRun {
		job = "dry-run"
		status = "dry-run"
		logRequest(c, "dry-run enabled, skip sending print job")
	} else {
		f, err := os.Open(printPath)
		if err != nil {
			logError(c, http.StatusInternalServerError, "failed to open print file", err)
			return
		}
		defer f.Close()

		mime := printMime
		if mime == "" {
			mime = fh.Header.Get("Content-Type")
		}
		if mime == "" {
			buf := make([]byte, 512)
			if n, _ := f.Read(buf); n > 0 {
				mime = http.DetectContentType(buf[:n])
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					logError(c, http.StatusInternalServerError, "failed to seek file", err)
					return
				}
			}
		}

		job, err = ipp.SendPrintJob(printer, f, mime, "print", fh.Filename, isDuplex, isColor, pageSel)
		if err != nil {
			logError(c, http.StatusInternalServerError, "print error", err)
			return
		}
		logRequest(c, "print job created: "+job)
	}

	_ = appStore.WithTx(c.Request.Context(), false, func(tx *sql.Tx) error {
		return store.UpdatePrintStatus(c.Request.Context(), tx, recordID, status, job)
	})
	c.JSON(http.StatusOK, printResp{
		JobID:    job,
		OK:       true,
		Pages:    pages,
		IsDuplex: isDuplex,
		IsColor:  isColor,
	})
}

func isTruthy(val string) bool {
	v := strings.TrimSpace(strings.ToLower(val))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
