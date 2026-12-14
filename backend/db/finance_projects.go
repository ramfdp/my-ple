package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed finance_projects.sql
var financeProjectsSQL string

func IsFinanceProjectCodeConflict(err error) bool {
	var e *pgconn.PgError
	return errors.As(err, &e) && e.Code == "23505" && e.ConstraintName == "finance_projects_code_unique"
}

type FinanceProject struct {
	Code  string `json:"code"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

func (db *Database) ListFinanceProjects(ctx context.Context) ([]FinanceProject, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT id,name,image,code FROM finance_projects ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FinanceProject{}
	for rows.Next() {
		var p FinanceProject
		if err := rows.Scan(&p.ID, &p.Name, &p.Image, &p.Code); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (db *Database) CreateFinanceProject(ctx context.Context, name, image, code string) (FinanceProject, error) {
	p := FinanceProject{Name: name, Image: image, Code: code}
	err := db.Conn.QueryRowContext(ctx, `INSERT INTO finance_projects(name,image,code) VALUES($1,$2,$3) RETURNING id`, name, image, code).Scan(&p.ID)
	return p, err
}
func (db *Database) GetFinanceProject(ctx context.Context, id int64) (FinanceProject, error) {
	p := FinanceProject{ID: id}
	err := db.Conn.QueryRowContext(ctx, `SELECT name,image,code FROM finance_projects WHERE id=$1`, id).Scan(&p.Name, &p.Image, &p.Code)
	return p, err
}

func (db *Database) UpdateFinanceProject(ctx context.Context, id int64, name string, image, code *string) (FinanceProject, error) {
	p := FinanceProject{ID: id}
	err := db.Conn.QueryRowContext(ctx, `UPDATE finance_projects SET name=$2,image=COALESCE($3,image),code=COALESCE($4,code) WHERE id=$1 RETURNING name,image,code`, id, name, image, code).Scan(&p.Name, &p.Image, &p.Code)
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
