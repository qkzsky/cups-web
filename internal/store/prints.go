package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type PrintRecord struct {
	ID         int64
	PrinterURI string
	Filename   string
	StoredPath string
	Pages      int
	JobID      sql.NullString
	Status     string
	IsDuplex   bool
	IsColor    bool
	DuplexMode string
	PageSet    string
	CreatedAt  string
}

type PrintFilter struct {
	StartAt string
	EndAt   string
	Limit   int
}

func InsertPrintRecord(ctx context.Context, tx *sql.Tx, rec *PrintRecord) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO print_jobs (
		printer_uri, filename, stored_path, pages,
		job_id, status, is_duplex, is_color, duplex_mode, page_set, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.PrinterURI, rec.Filename, rec.StoredPath, rec.Pages,
		rec.JobID, rec.Status, rec.IsDuplex, rec.IsColor, rec.DuplexMode, rec.PageSet, rec.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdatePrintStatus(ctx context.Context, tx *sql.Tx, id int64, status string, jobID string) error {
	_, err := tx.ExecContext(ctx, "UPDATE print_jobs SET status = ?, job_id = ? WHERE id = ?", status, jobID, id)
	return err
}

func GetPrintRecordByID(ctx context.Context, tx *sql.Tx, id int64) (PrintRecord, error) {
	row := tx.QueryRowContext(ctx, `SELECT
		p.id, p.printer_uri, p.filename, p.stored_path, p.pages,
		p.job_id, p.status, p.is_duplex, p.is_color, p.duplex_mode, p.page_set, p.created_at
		FROM print_jobs p
		WHERE p.id = ?`, id)
	var rec PrintRecord
	err := row.Scan(
		&rec.ID, &rec.PrinterURI, &rec.Filename, &rec.StoredPath,
		&rec.Pages, &rec.JobID, &rec.Status, &rec.IsDuplex, &rec.IsColor, &rec.DuplexMode, &rec.PageSet, &rec.CreatedAt,
	)
	return rec, err
}

func ListPrintRecords(ctx context.Context, tx *sql.Tx, filter PrintFilter) ([]PrintRecord, error) {
	args := []interface{}{}
	conds := []string{"1=1"}
	if filter.StartAt != "" {
		conds = append(conds, "p.created_at >= ?")
		args = append(args, filter.StartAt)
	}
	if filter.EndAt != "" {
		conds = append(conds, "p.created_at <= ?")
		args = append(args, filter.EndAt)
	}
	query := fmt.Sprintf(`SELECT
		p.id, p.printer_uri, p.filename, p.stored_path, p.pages,
		p.job_id, p.status, p.is_duplex, p.is_color, p.duplex_mode, p.page_set, p.created_at
		FROM print_jobs p
		WHERE %s
		ORDER BY p.created_at DESC`, strings.Join(conds, " AND "))
	if filter.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, filter.Limit)
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []PrintRecord
	for rows.Next() {
		var rec PrintRecord
		if err := rows.Scan(
			&rec.ID, &rec.PrinterURI, &rec.Filename, &rec.StoredPath,
			&rec.Pages, &rec.JobID, &rec.Status, &rec.IsDuplex, &rec.IsColor, &rec.DuplexMode, &rec.PageSet, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func DeletePrintRecord(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM print_jobs WHERE id = ?", id)
	return err
}
