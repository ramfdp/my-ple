package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed finance_journal.sql
var financeJournalSQL string

var ErrDuplicateJournalUniqueID = errors.New("duplicate journal unique ID")
var ErrJournalProjectNotFound = errors.New("journal project not found")
var ErrFinanceProjectHasJournal = errors.New("finance project has journal entries")
var ErrStaleJournalEntry = errors.New("stale journal entry revision")

func financeJournalProjectFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23001") && pgErr.ConstraintName == "finance_journal_project_fk"
}

func journalWriteError(err error) error {
	if errors.Is(err, sql.ErrNoRows) || financeJournalProjectFKViolation(err) {
		return ErrJournalProjectNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "finance_journal_unique_id_key" {
		return ErrDuplicateJournalUniqueID
	}
	return err
}

type JournalFields struct {
	UniqueID    string `json:"uniqueId"`
	Date        string `json:"date"`
	ProjectID   int64  `json:"projectId"`
	Category    string `json:"category"`
	SubCategory string `json:"subCategory"`
	Amount      string `json:"amount"`
	Description string `json:"description"`
}

type JournalEntry struct {
	ID          int64  `json:"id"`
	Revision    int64  `json:"revision"`
	ProjectName string `json:"projectName"`
	PICID       string `json:"picId"`
	JournalFields
}

const journalColumns = `j.id, j.revision, p.name, j.unique_id, to_char(j.entry_date, 'YYYY-MM-DD'), j.project_id, j.category, j.sub_category, j.amount::text, j.description, j.pic_id`
const journalProjectJoin = ` j JOIN finance_projects p ON p.id=j.project_id`

func scanJournalEntry(row interface{ Scan(...any) error }) (JournalEntry, error) {
	var e JournalEntry
	err := row.Scan(&e.ID, &e.Revision, &e.ProjectName, &e.UniqueID, &e.Date, &e.ProjectID, &e.Category, &e.SubCategory, &e.Amount, &e.Description, &e.PICID)
	return e, err
}

func (db *Database) ListFinanceJournal(ctx context.Context, projectID int64, limit, offset int) ([]JournalEntry, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT `+journalColumns+` FROM finance_journal`+journalProjectJoin+` WHERE ($1::integer=0 OR j.project_id=$1) ORDER BY j.entry_date DESC, j.id DESC LIMIT NULLIF($2, 0) OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []JournalEntry{}
	for rows.Next() {
		entry, err := scanJournalEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (db *Database) CreateFinanceJournalEntry(ctx context.Context, f JournalFields, picID string) (JournalEntry, error) {
	entry, err := scanJournalEntry(db.Conn.QueryRowContext(ctx, `WITH saved AS (
        INSERT INTO finance_journal (unique_id, entry_date, project_id, category, sub_category, amount, description, pic_id)
        SELECT $1, $2::date, p.id, $4, $5, $6::numeric, $7, $8 FROM finance_projects p WHERE p.id=$3
        RETURNING *
    ) SELECT `+journalColumns+` FROM saved`+journalProjectJoin,
		f.UniqueID, f.Date, f.ProjectID, f.Category, f.SubCategory, f.Amount, f.Description, picID))
	return entry, journalWriteError(err)
}

func (db *Database) changeFinanceJournalEntry(ctx context.Context, id, expected, scope int64, change func(*sql.Tx) error) error {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var revision int64
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM finance_journal WHERE id=$1 AND ($2::integer=0 OR project_id=$2) FOR UPDATE`, id, scope).Scan(&revision); err != nil {
		return err
	}
	if revision != expected {
		return ErrStaleJournalEntry
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *Database) UpdateFinanceJournalEntry(ctx context.Context, id, expected, scope int64, f JournalFields) (JournalEntry, error) {
	var entry JournalEntry
	err := db.changeFinanceJournalEntry(ctx, id, expected, scope, func(tx *sql.Tx) error {
		var err error
		entry, err = scanJournalEntry(tx.QueryRowContext(ctx, `UPDATE finance_journal j SET
            unique_id=$2, entry_date=$3::date, project_id=p.id, category=$5, sub_category=$6,
            amount=$7::numeric, description=$8, revision=j.revision+1
            FROM finance_projects p WHERE j.id=$1 AND p.id=$4
            RETURNING `+journalColumns,
			id, f.UniqueID, f.Date, f.ProjectID, f.Category, f.SubCategory, f.Amount, f.Description))
		return journalWriteError(err)
	})
	return entry, err
}

func (db *Database) DeleteFinanceJournalEntry(ctx context.Context, id, expected, scope int64) error {
	return db.changeFinanceJournalEntry(ctx, id, expected, scope, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM finance_journal WHERE id=$1`, id)
		return err
	})
}
