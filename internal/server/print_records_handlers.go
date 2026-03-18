package server

import (
	"database/sql"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"cups-web/internal/ipp"
	"cups-web/internal/store"

	"github.com/gin-gonic/gin"
)

type printRecordResponse struct {
	ID         int64  `json:"id"`
	PrinterURI string `json:"printerUri"`
	Filename   string `json:"filename"`
	Pages      int    `json:"pages"`
	Printed    int    `json:"printedPages"`
	JobID      string `json:"jobId"`
	Status     string `json:"status"`
	IsDuplex   bool   `json:"isDuplex"`
	IsColor    bool   `json:"isColor"`
	DuplexMode string `json:"duplexMode"`
	PageSet    string `json:"pageSet"`
	CreatedAt  string `json:"createdAt"`
}

type printRecordStatusResponse struct {
	State   string   `json:"state"`
	Reasons []string `json:"reasons,omitempty"`
	Message string   `json:"message,omitempty"`
}

func printRecordsHandler(c *gin.Context) {
	logRequest(c, "list print records")
	startAt, endAt, err := parseDateRange(c)
	if err != nil {
		logError(c, http.StatusBadRequest, "invalid date range", err)
		return
	}

	var resp []printRecordResponse
	err = appStore.WithTx(c.Request.Context(), true, func(tx *sql.Tx) error {
		records, err := store.ListPrintRecords(c.Request.Context(), tx, store.PrintFilter{
			StartAt: startAt,
			EndAt:   endAt,
		})
		if err != nil {
			return err
		}
		resp = mapPrintRecords(records)
		return nil
	})
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to load records", err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func printRecordFileHandler(c *gin.Context) {
	logRequest(c, "get print record file")
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		logError(c, http.StatusBadRequest, "invalid record id", err)
		return
	}

	var record store.PrintRecord
	err = appStore.WithTx(c.Request.Context(), true, func(tx *sql.Tx) error {
		rec, err := store.GetPrintRecordByID(c.Request.Context(), tx, id)
		if err != nil {
			return err
		}
		record = rec
		return nil
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logError(c, http.StatusNotFound, "record not found", nil)
			return
		}
		logError(c, http.StatusInternalServerError, "failed to load record", err)
		return
	}

	absPath := filepath.Join(uploadDir, filepath.FromSlash(record.StoredPath))
	f, err := os.Open(absPath)
	if err != nil {
		logError(c, http.StatusNotFound, "file not found", err)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		logError(c, http.StatusInternalServerError, "failed to stat file", err)
		return
	}

	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": record.Filename})
	c.Header("Content-Disposition", disposition)
	http.ServeContent(c.Writer, c.Request, record.Filename, stat.ModTime(), f)
}

func parseDateRange(c *gin.Context) (string, string, error) {
	start := c.Query("start")
	end := c.Query("end")
	if start == "" && end == "" {
		return "", "", nil
	}
	var startAt string
	var endAt string
	if start != "" {
		t, err := time.ParseInLocation("2006-01-02", start, time.Local)
		if err != nil {
			return "", "", err
		}
		startAt = t.UTC().Format(time.RFC3339)
	}
	if end != "" {
		t, err := time.ParseInLocation("2006-01-02", end, time.Local)
		if err != nil {
			return "", "", err
		}
		t = t.AddDate(0, 0, 1).Add(-time.Second)
		endAt = t.UTC().Format(time.RFC3339)
	}
	return startAt, endAt, nil
}

func mapPrintRecords(records []store.PrintRecord) []printRecordResponse {
	resp := make([]printRecordResponse, 0, len(records))
	for _, rec := range records {
		jobID := ""
		if rec.JobID.Valid {
			jobID = rec.JobID.String
		}
		printedPages := calcPrintedPages(rec.Pages, rec.PageSet)
		resp = append(resp, printRecordResponse{
			ID:         rec.ID,
			PrinterURI: rec.PrinterURI,
			Filename:   rec.Filename,
			Pages:      rec.Pages,
			Printed:    printedPages,
			JobID:      jobID,
			Status:     rec.Status,
			IsDuplex:   rec.IsDuplex,
			IsColor:    rec.IsColor,
			DuplexMode: rec.DuplexMode,
			PageSet:    rec.PageSet,
			CreatedAt:  rec.CreatedAt,
		})
	}
	return resp
}

func calcPrintedPages(total int, pageSet string) int {
	if total <= 0 {
		return 0
	}
	switch pageSet {
	case "odd":
		return (total + 1) / 2
	case "even":
		return total / 2
	default:
		return total
	}
}

func printRecordStatusHandler(c *gin.Context) {
	logRequest(c, "get print record status")
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		logError(c, http.StatusBadRequest, "invalid record id", err)
		return
	}

	var record store.PrintRecord
	err = appStore.WithTx(c.Request.Context(), true, func(tx *sql.Tx) error {
		rec, err := store.GetPrintRecordByID(c.Request.Context(), tx, id)
		if err != nil {
			return err
		}
		record = rec
		return nil
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logError(c, http.StatusNotFound, "record not found", nil)
			return
		}
		logError(c, http.StatusInternalServerError, "failed to load record", err)
		return
	}

	if !record.JobID.Valid || record.JobID.String == "" {
		c.JSON(http.StatusOK, printRecordStatusResponse{
			State:   "unknown",
			Message: "missing job id",
		})
		return
	}
	if record.JobID.String == "ok" {
		c.JSON(http.StatusOK, printRecordStatusResponse{
			State:   "unknown",
			Message: "job id unavailable",
		})
		return
	}
	if record.JobID.String == "dry-run" {
		c.JSON(http.StatusOK, printRecordStatusResponse{
			State:   "dry-run",
			Message: "dry-run",
		})
		return
	}

	status, err := ipp.GetJobAttributes(record.PrinterURI, record.JobID.String)
	if err != nil {
		c.JSON(http.StatusOK, printRecordStatusResponse{
			State:   "unknown",
			Message: err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, printRecordStatusResponse{
		State:   status.State,
		Reasons: status.Reasons,
	})
}

func printRecordCleanupHandler(c *gin.Context) {
	logRequest(c, "cleanup print record")
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		logError(c, http.StatusBadRequest, "invalid record id", err)
		return
	}

	var record store.PrintRecord
	err = appStore.WithTx(c.Request.Context(), false, func(tx *sql.Tx) error {
		rec, err := store.GetPrintRecordByID(c.Request.Context(), tx, id)
		if err != nil {
			return err
		}
		record = rec
		if err := store.DeletePrintRecord(c.Request.Context(), tx, id); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logError(c, http.StatusNotFound, "record not found", nil)
			return
		}
		logError(c, http.StatusInternalServerError, "failed to delete record", err)
		return
	}

	cancelErr := ""
	if record.JobID.Valid && record.JobID.String != "" && record.JobID.String != "ok" {
		if err := ipp.CancelJob(record.PrinterURI, record.JobID.String); err != nil {
			cancelErr = err.Error()
		}
	}

	if record.StoredPath != "" {
		abs := filepath.Join(uploadDir, filepath.FromSlash(record.StoredPath))
		_ = os.Remove(abs)
		convertedRel := convertedRelPath(record.StoredPath)
		if convertedRel != "" {
			convertedAbs := filepath.Join(uploadDir, filepath.FromSlash(convertedRel))
			_ = os.Remove(convertedAbs)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"ok":          true,
		"cancelError": cancelErr,
	})
}
