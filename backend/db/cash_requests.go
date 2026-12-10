package db

import (
	"context"
	_ "embed"
	"time"
)

//go:embed cash_requests.sql
var cashRequestsSQL string

type CashRequest struct {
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
	_, err := db.Conn.ExecContext(ctx, `INSERT INTO cash_requests(pic_id,requested_date,sequence,item,description,amount,attachment,attachment_type) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, c.PICID, c.Date, c.Sequence, c.Item, c.Description, c.Amount, data, typ)
	return err
}
func (db *Database) ListCashRequests(ctx context.Context) ([]CashRequest, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT id,pic_id,requested_date,sequence,item,description,amount::text,attachment IS NOT NULL FROM cash_requests ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CashRequest{}
	for rows.Next() {
		var c CashRequest
		var date time.Time
		if err := rows.Scan(&c.ID, &c.PICID, &date, &c.Sequence, &c.Item, &c.Description, &c.Amount, &c.HasAttachment); err != nil {
			return nil, err
		}
		c.Date = date.Format(time.DateOnly)
		c.Month = date.Month().String()
		out = append(out, c)
	}
	return out, rows.Err()
}
func (db *Database) CashAttachment(ctx context.Context, id int64) ([]byte, string, error) {
	var data []byte
	var typ string
	err := db.Conn.QueryRowContext(ctx, `SELECT attachment,attachment_type FROM cash_requests WHERE id=$1 AND attachment IS NOT NULL`, id).Scan(&data, &typ)
	return data, typ, err
}
