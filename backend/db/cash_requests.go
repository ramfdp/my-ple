package db

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed cash_requests.sql
var cashRequestsSQL string

var ErrFinanceProjectHasCashRequests = errors.New("finance project has cash requests")

func IsCashRequestProjectConstraint(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23001") &&
		pgErr.ConstraintName == "cash_requests_project_fk"
}

type CashRequest struct {
	Status        string `json:"status"`
	DecisionNote  string `json:"decision_note"`
	Revision      int64  `json:"revision"`
	ProjectID     *int64 `json:"projectId,omitempty"`
	ID            int64  `json:"id"`
	PICID         string `json:"picId"`
	Date          string `json:"date"`
	Sequence      int    `json:"sequence"`
	Item          string `json:"item"`
	Description   string `json:"description"`
	Amount        string `json:"amount"`
	Month         string `json:"month"`
	HasAttachment bool   `json:"hasAttachment"`
}

func (db *Database) CreateCashRequest(ctx context.Context, c CashRequest, data []byte, typ string) error {
	_, err := db.Conn.ExecContext(ctx, `INSERT INTO cash_requests(pic_id,requested_date,sequence,item,description,amount,attachment,attachment_type,project_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, c.PICID, c.Date, c.Sequence, c.Item, c.Description, c.Amount, data, typ, c.ProjectID)
	return err
}
func (db *Database) ListCashRequests(ctx context.Context, projectID *int64, limit, offset int) ([]CashRequest, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT id,pic_id,requested_date,sequence,item,description,amount::text,attachment IS NOT NULL,project_id,status,decision_note,revision
		FROM cash_requests WHERE ($1::integer IS NULL OR project_id = $1)
		ORDER BY id DESC LIMIT NULLIF($2, 0) OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CashRequest{}
	for rows.Next() {
		var c CashRequest
		var date time.Time
		if err := rows.Scan(&c.ID, &c.PICID, &date, &c.Sequence, &c.Item, &c.Description, &c.Amount, &c.HasAttachment, &c.ProjectID, &c.Status, &c.DecisionNote, &c.Revision); err != nil {
			return nil, err
		}
		c.Date = date.Format(time.DateOnly)
		c.Month = date.Month().String()
		out = append(out, c)
	}
	return out, rows.Err()
}
func (db *Database) CashAttachment(ctx context.Context, id, scope int64) ([]byte, string, error) {
	var data []byte
	var typ string
	err := db.Conn.QueryRowContext(ctx, `SELECT attachment,attachment_type FROM cash_requests WHERE id=$1 AND attachment IS NOT NULL AND ($2::integer=0 OR project_id=$2)`, id, scope).Scan(&data, &typ)
	return data, typ, err
}

var ErrCashConflict = errors.New("cash request already finalized, changed, or has no project")

func (db *Database) DecideCashRequest(ctx context.Context, id, revision int64, c CashRequest, data []byte, typ string) error {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	var rev int64
	var project *int64
	if err = tx.QueryRowContext(ctx, `SELECT status,revision,project_id FROM cash_requests WHERE id=$1 FOR UPDATE`, id).Scan(&old, &rev, &project); err != nil {
		return err
	}
	if old != "pending" || rev != revision || c.Status == "approved" && project == nil {
		return ErrCashConflict
	}
	if c.ProjectID != nil && (project == nil || *project != *c.ProjectID) {
		return ErrCashConflict
	}
	_, err = tx.ExecContext(ctx, `UPDATE cash_requests SET pic_id=$2,requested_date=$3,sequence=$4,item=$5,description=$6,amount=$7,status=$8,decision_note=$9,revision=revision+1,attachment=COALESCE($10,attachment),attachment_type=COALESCE(NULLIF($11,''),attachment_type) WHERE id=$1`, id, c.PICID, c.Date, c.Sequence, c.Item, c.Description, c.Amount, c.Status, c.DecisionNote, data, typ)
	if err != nil {
		return err
	}
	if c.Status == "approved" {
		_, err = tx.ExecContext(ctx, `INSERT INTO finance_project_entries(cash_request_id,project_id,kind,pic_id,entry_date,sequence,item,description,amount,attachment,attachment_type) SELECT id,project_id,'in',pic_id,requested_date,sequence,item,description,amount,attachment,NULLIF(attachment_type,'') FROM cash_requests WHERE id=$1`, id)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
