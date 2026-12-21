package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed finance_project_entries.sql
var financeProjectEntriesSQL string

var ErrFinanceProjectHasEntries = errors.New("finance project has entries")
var ErrInvalidFinanceEntryEdit = errors.New("invalid finance entry edit")
var ErrStaleFinanceEntry = errors.New("stale finance entry revision")

const financeProjectEntriesFK = "finance_project_entries_project_fk"

func financeProjectEntryFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23001") && pgErr.ConstraintName == financeProjectEntriesFK
}

type ApprovedCashRequest struct {
	ID           int64  `json:"id"`
	PICID        string `json:"pic_id"`
	Item         string `json:"item"`
	Description  string `json:"description"`
	Amount       string `json:"amount"`
	Date         string `json:"date"`
	DecisionNote string `json:"decision_note"`
}

type FinanceProjectEntry struct {
	ApprovedRequest *ApprovedCashRequest `json:"approved_request,omitempty"`
	ID              int64                `json:"id"`
	Kind            string               `json:"kind"`
	PICID           string               `json:"picId"`
	Date            string               `json:"date"`
	Sequence        int                  `json:"sequence"`
	Item            string               `json:"item"`
	Description     string               `json:"description"`
	Amount          string               `json:"amount"`
	HasAttachment   bool                 `json:"hasAttachment"`
	Revision        int64                `json:"revision"`
}

type FinanceCashExpense struct {
	FinanceProjectEntry
	ProjectID      int64  `json:"projectId"`
	ProjectName    string `json:"projectName"`
	AttachmentType string `json:"-"`
}

func (db *Database) ListFinanceCashExpenses(ctx context.Context, projectID int64, limit, offset int) ([]FinanceCashExpense, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT e.id, e.kind, e.pic_id, to_char(e.entry_date, 'YYYY-MM-DD'),
		e.sequence, e.item, e.description, e.amount::text, e.attachment IS NOT NULL, e.revision,
		p.id, p.name, COALESCE(e.attachment_type, '')
		FROM finance_project_entries e JOIN finance_projects p ON p.id=e.project_id
		WHERE e.kind IN ('in', 'out') AND ($1::integer=0 OR e.project_id=$1)
		ORDER BY e.entry_date DESC, e.sequence DESC, e.id DESC LIMIT NULLIF($2, 0) OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []FinanceCashExpense{}
	for rows.Next() {
		var e FinanceCashExpense
		if err := rows.Scan(&e.ID, &e.Kind, &e.PICID, &e.Date, &e.Sequence, &e.Item, &e.Description,
			&e.Amount, &e.HasAttachment, &e.Revision, &e.ProjectID, &e.ProjectName, &e.AttachmentType); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

const entryColumns = `id, kind, pic_id, to_char(entry_date, 'YYYY-MM-DD'), sequence, item, description, amount::text, attachment IS NOT NULL, revision`

func scanFinanceProjectEntry(row interface{ Scan(...any) error }, extra ...any) (FinanceProjectEntry, error) {
	var e FinanceProjectEntry
	columns := []any{&e.ID, &e.Kind, &e.PICID, &e.Date, &e.Sequence, &e.Item, &e.Description, &e.Amount, &e.HasAttachment, &e.Revision}
	err := row.Scan(append(columns, extra...)...)
	return e, err
}

func (db *Database) ListFinanceProjectEntries(ctx context.Context, projectID int64) ([]FinanceProjectEntry, error) {
	// One snapshot distinguishes an empty existing project (the left-join row) from a missing project.
	rows, err := db.Conn.QueryContext(ctx, `SELECT COALESCE(e.id, 0), COALESCE(e.kind, ''), COALESCE(e.pic_id, ''),
		COALESCE(to_char(e.entry_date, 'YYYY-MM-DD'), ''), COALESCE(e.sequence, 0), COALESCE(e.item, ''),
		COALESCE(e.description, ''), COALESCE(e.amount::text, ''), e.attachment IS NOT NULL, COALESCE(e.revision, 0),
        r.id, COALESCE(r.pic_id,''), COALESCE(r.item,''), COALESCE(r.description,''),
        COALESCE(r.amount::text,''), COALESCE(to_char(r.requested_date,'YYYY-MM-DD'),''), COALESCE(r.decision_note,'')
		FROM finance_projects p LEFT JOIN finance_project_entries e ON e.project_id=p.id
		LEFT JOIN cash_requests r ON r.id=e.cash_request_id AND r.project_id=e.project_id
            AND e.kind='in' AND r.status='approved'
        WHERE p.id=$1 ORDER BY e.entry_date DESC, e.sequence DESC, e.id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []FinanceProjectEntry{}
	found := false
	for rows.Next() {
		found = true
		var req ApprovedCashRequest
		var requestID sql.NullInt64
		e, err := scanFinanceProjectEntry(rows, &requestID, &req.PICID, &req.Item, &req.Description, &req.Amount, &req.Date, &req.DecisionNote)
		if err != nil {
			return nil, err
		}
		if requestID.Valid {
			req.ID = requestID.Int64
			e.ApprovedRequest = &req
		}
		if e.ID != 0 {
			entries = append(entries, e)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, sql.ErrNoRows
	}
	return entries, nil
}

func (db *Database) CreateFinanceProjectEntry(ctx context.Context, projectID int64, e FinanceProjectEntry, data []byte, typ string) (FinanceProjectEntry, error) {
	entry, err := scanFinanceProjectEntry(db.Conn.QueryRowContext(ctx, `INSERT INTO finance_project_entries
		(project_id, kind, pic_id, entry_date, sequence, item, description, amount, attachment, attachment_type)
		VALUES ($1, $2, $3, $4::text::date, $5, $6, $7, $8::text::numeric, $9, NULLIF($10, '')) RETURNING `+entryColumns,
		projectID, e.Kind, e.PICID, e.Date, e.Sequence, e.Item, e.Description, e.Amount, data, typ))
	if financeProjectEntryFKViolation(err) {
		return entry, sql.ErrNoRows
	}
	return entry, err
}

func (db *Database) UpdateFinanceProjectEntry(ctx context.Context, projectID, entryID, expectedRevision int64, e FinanceProjectEntry, source string, data []byte, typ string) (FinanceProjectEntry, error) {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return FinanceProjectEntry{}, err
	}
	defer tx.Rollback()
	var kind, picID string
	var hasAttachment, posted bool
	var revision int64
	err = tx.QueryRowContext(ctx, `SELECT kind, pic_id, attachment IS NOT NULL, revision, cash_request_id IS NOT NULL FROM finance_project_entries
		WHERE project_id=$1 AND id=$2 FOR UPDATE`, projectID, entryID).Scan(&kind, &picID, &hasAttachment, &revision, &posted)
	if err != nil {
		return FinanceProjectEntry{}, err
	}
	if posted || revision != expectedRevision {
		return FinanceProjectEntry{}, ErrStaleFinanceEntry
	}
	if (kind == "request") != (e.Kind == "request") || (e.Kind != "request" && data == nil && !hasAttachment) {
		return FinanceProjectEntry{}, ErrInvalidFinanceEntryEdit
	}
	// The direct cash edit forms display PIC read-only; do not clear or change it.
	if source == "keluar" || source == "masuk" {
		if e.PICID != "" && e.PICID != picID {
			return FinanceProjectEntry{}, ErrInvalidFinanceEntryEdit
		}
		e.PICID = picID
	}
	entry, err := scanFinanceProjectEntry(tx.QueryRowContext(ctx, `UPDATE finance_project_entries SET kind=$3, pic_id=$4,
		entry_date=$5::text::date, sequence=$6, item=$7, description=$8, amount=$9::text::numeric,
		attachment=COALESCE($10, attachment), attachment_type=COALESCE(NULLIF($11, ''), attachment_type), revision=revision+1
		WHERE project_id=$1 AND id=$2 RETURNING `+entryColumns,
		projectID, entryID, e.Kind, e.PICID, e.Date, e.Sequence, e.Item, e.Description, e.Amount, data, typ))
	if err != nil {
		return entry, err
	}
	return entry, tx.Commit()
}

func (db *Database) DeleteFinanceProjectEntry(ctx context.Context, projectID, entryID, expectedRevision int64) error {
	var deleted, exists bool
	err := db.Conn.QueryRowContext(ctx, `WITH removed AS (
		DELETE FROM finance_project_entries WHERE project_id=$1 AND id=$2 AND revision=$3 AND cash_request_id IS NULL RETURNING id
	) SELECT EXISTS(SELECT 1 FROM removed), EXISTS(SELECT 1 FROM finance_project_entries WHERE project_id=$1 AND id=$2)`,
		projectID, entryID, expectedRevision).Scan(&deleted, &exists)
	if err != nil || deleted {
		return err
	}
	if exists {
		return ErrStaleFinanceEntry
	}
	return sql.ErrNoRows
}

func (db *Database) FinanceProjectProofs(ctx context.Context, projectID, first, last int64) (*sql.Rows, error) {
	return db.Conn.QueryContext(ctx, `SELECT sequence, to_char(entry_date, 'DDMMYYYY'), attachment_type, attachment
		FROM finance_project_entries
		WHERE project_id=$1 AND kind='out' AND sequence BETWEEN $2 AND $3 AND attachment IS NOT NULL
		ORDER BY sequence, entry_date, id`, projectID, first, last)
}

func (db *Database) FinanceProjectEntryAttachment(ctx context.Context, projectID, entryID int64) ([]byte, string, error) {
	var data []byte
	var typ string
	err := db.Conn.QueryRowContext(ctx, `SELECT attachment, attachment_type FROM finance_project_entries
		WHERE project_id=$1 AND id=$2 AND attachment IS NOT NULL`, projectID, entryID).Scan(&data, &typ)
	return data, typ, err
}
