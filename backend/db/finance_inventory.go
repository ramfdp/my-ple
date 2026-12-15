package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed finance_inventory.sql
var financeInventorySQL string

var ErrFinanceProjectHasInventory = errors.New("finance project has inventory")
var ErrStaleFinanceInventory = errors.New("stale finance inventory revision")

func financeInventoryFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23001") && pgErr.ConstraintName == "finance_inventory_project_fk"
}

type InventoryItem struct {
	Thumbnail    []byte `json:"-"`
	ID           int64  `json:"id"`
	Revision     int64  `json:"revision"`
	ProjectID    int64  `json:"projectId"`
	ProjectName  string `json:"projectName"`
	PICID        string `json:"picId"`
	Name         string `json:"name"`
	Category     string `json:"category"`
	Quantity     int    `json:"quantity"`
	SerialNumber string `json:"serialNumber"`
	Description  string `json:"description"`
}

const inventorySelect = `SELECT i.id, i.revision, i.project_id, p.name, i.pic_id, i.name, i.category, i.quantity, i.serial_number, i.description `
const inventoryJoin = ` i JOIN finance_projects p ON p.id=i.project_id`
const inventoryReturning = ` RETURNING id, revision, project_id, pic_id, name, category, quantity, serial_number, description`

func scanInventoryItem(row interface{ Scan(...any) error }) (InventoryItem, error) {
	var i InventoryItem
	err := row.Scan(&i.ID, &i.Revision, &i.ProjectID, &i.ProjectName, &i.PICID, &i.Name, &i.Category, &i.Quantity, &i.SerialNumber, &i.Description)
	return i, err
}

func (db *Database) ListFinanceInventory(ctx context.Context, projectID int64) ([]InventoryItem, error) {
	query := inventorySelect + `FROM finance_inventory` + inventoryJoin
	var args []any
	if projectID != 0 {
		query += ` WHERE i.project_id=$1`
		args = append(args, projectID)
	}
	rows, err := db.Conn.QueryContext(ctx, query+` ORDER BY i.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []InventoryItem{}
	for rows.Next() {
		i, err := scanInventoryItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

func (db *Database) CreateFinanceInventoryItem(ctx context.Context, i InventoryItem, photo []byte, typ string) (InventoryItem, error) {
	item, err := scanInventoryItem(db.Conn.QueryRowContext(ctx, `WITH saved AS (
  INSERT INTO finance_inventory (project_id, pic_id, name, category, quantity, serial_number, description, photo, photo_type, thumbnail)
  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`+inventoryReturning+`) `+inventorySelect+`FROM saved`+inventoryJoin,
		i.ProjectID, i.PICID, i.Name, i.Category, i.Quantity, i.SerialNumber, i.Description, photo, typ, i.Thumbnail))
	if financeInventoryFKViolation(err) {
		return item, sql.ErrNoRows
	}
	return item, err
}

func lockFinanceInventoryItem(ctx context.Context, tx *sql.Tx, id, expected, scope int64) error {
	var revision int64
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM finance_inventory WHERE id=$1 AND ($2::integer=0 OR project_id=$2) FOR UPDATE`, id, scope).Scan(&revision); err != nil {
		return err
	}
	if revision != expected {
		return ErrStaleFinanceInventory
	}
	return nil
}

func (db *Database) UpdateFinanceInventoryItem(ctx context.Context, id, expected, scope int64, i InventoryItem, photo []byte, typ string) (InventoryItem, error) {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return InventoryItem{}, err
	}
	defer tx.Rollback()
	if err := lockFinanceInventoryItem(ctx, tx, id, expected, scope); err != nil {
		return InventoryItem{}, err
	}
	item, err := scanInventoryItem(tx.QueryRowContext(ctx, `WITH saved AS (
  UPDATE finance_inventory SET revision=revision+1, pic_id=CASE WHEN $10::integer=0 THEN $2 ELSE pic_id END, name=$3, category=$4, quantity=$5, serial_number=$6, description=$7,
    thumbnail=COALESCE($11,thumbnail), photo=COALESCE($8,photo), photo_type=COALESCE(NULLIF($9,''),photo_type)
  WHERE id=$1`+inventoryReturning+`) `+inventorySelect+`FROM saved`+inventoryJoin,
		id, i.PICID, i.Name, i.Category, i.Quantity, i.SerialNumber, i.Description, photo, typ, scope, i.Thumbnail))
	if err != nil {
		return item, err
	}
	return item, tx.Commit()
}

func (db *Database) DeleteFinanceInventoryItem(ctx context.Context, id, expected, scope int64) error {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockFinanceInventoryItem(ctx, tx, id, expected, scope); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM finance_inventory WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *Database) FinanceInventoryThumbnail(ctx context.Context, id, scope int64) ([]byte, int64, error) {
	var thumbnail []byte
	var revision int64
	err := db.Conn.QueryRowContext(ctx, `SELECT thumbnail, revision FROM finance_inventory WHERE id=$1 AND ($2::integer=0 OR project_id=$2)`, id, scope).Scan(&thumbnail, &revision)
	return thumbnail, revision, err
}

func (db *Database) SaveInventoryThumbnail(ctx context.Context, id, revision int64, thumbnail []byte) error {
	_, err := db.Conn.ExecContext(ctx, `UPDATE finance_inventory SET thumbnail=$3 WHERE id=$1 AND revision=$2 AND thumbnail IS NULL`, id, revision, thumbnail)
	return err
}

func (db *Database) FinanceInventoryPhoto(ctx context.Context, id, scope int64) ([]byte, string, error) {
	var photo []byte
	var typ string
	err := db.Conn.QueryRowContext(ctx, `SELECT photo, photo_type FROM finance_inventory WHERE id=$1 AND ($2::integer=0 OR project_id=$2)`, id, scope).Scan(&photo, &typ)
	return photo, typ, err
}
