package db

import (
	"context"
	"database/sql"
	_ "embed"
)

//go:embed finance_projects.sql
var financeProjectsSQL string

type FinanceProject struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

func (db *Database) ListFinanceProjects(ctx context.Context) ([]FinanceProject, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT id,name,image FROM finance_projects ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FinanceProject{}
	for rows.Next() {
		var p FinanceProject
		if err := rows.Scan(&p.ID, &p.Name, &p.Image); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (db *Database) CreateFinanceProject(ctx context.Context, name, image string) (FinanceProject, error) {
	p := FinanceProject{Name: name, Image: image}
	err := db.Conn.QueryRowContext(ctx, `INSERT INTO finance_projects(name,image) VALUES($1,$2) RETURNING id`, name, image).Scan(&p.ID)
	return p, err
}
func (db *Database) GetFinanceProject(ctx context.Context, id int64) (FinanceProject, error) {
	p := FinanceProject{ID: id}
	err := db.Conn.QueryRowContext(ctx, `SELECT name,image FROM finance_projects WHERE id=$1`, id).Scan(&p.Name, &p.Image)
	return p, err
}

func (db *Database) UpdateFinanceProject(ctx context.Context, id int64, name string, image *string) (FinanceProject, error) {
	p := FinanceProject{ID: id}
	err := db.Conn.QueryRowContext(ctx, `UPDATE finance_projects SET name=$2,image=COALESCE($3,image) WHERE id=$1 RETURNING name,image`, id, name, image).Scan(&p.Name, &p.Image)
	return p, err
}

func (db *Database) DeleteFinanceProject(ctx context.Context, id int64) error {
	result, err := db.Conn.ExecContext(ctx, `DELETE FROM finance_projects WHERE id=$1`, id)
	if financeInventoryFKViolation(err) {
		return ErrFinanceProjectHasInventory
	}
	if financeProjectEntryFKViolation(err) {
		return ErrFinanceProjectHasEntries
	}
	if IsCashRequestProjectConstraint(err) {
		return ErrFinanceProjectHasCashRequests
	}
	if financeJournalProjectFKViolation(err) {
		return ErrFinanceProjectHasJournal
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
