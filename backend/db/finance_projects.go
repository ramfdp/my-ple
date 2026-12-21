package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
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
	rows, err := db.Conn.QueryContext(ctx, `SELECT id,name,CASE WHEN image='' THEN '' ELSE '/finance/projects/'||id||'/image?v='||md5(image) END,code FROM finance_projects ORDER BY id DESC`)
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
func (db *Database) FinanceProjectImage(ctx context.Context, id int64) (string, error) {
	var image string
	err := db.Conn.QueryRowContext(ctx, `SELECT image FROM finance_projects WHERE id=$1 AND image<>''`, id).Scan(&image)
	return image, err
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

type ProjectDeletion struct {
	Entries   int64 `json:"entries"`
	Inventory int64 `json:"inventory"`
	Journal   int64 `json:"journal"`
	Cash      int64 `json:"cash"`
	Guests    int64 `json:"guests"`
}

func (d ProjectDeletion) Confirmation(id int64) string {
	return fmt.Sprintf("%d-%d-%d-%d-%d-%d", id, d.Entries, d.Inventory, d.Journal, d.Cash, d.Guests)
}

func (db *Database) PreviewProjectDeletion(ctx context.Context, id int64) (ProjectDeletion, error) {
	var d ProjectDeletion
	err := db.Conn.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM finance_project_entries WHERE project_id=$1),
 (SELECT count(*) FROM finance_inventory WHERE project_id=$1),
 (SELECT count(*) FROM finance_journal WHERE project_id=$1),
 (SELECT count(*) FROM cash_requests WHERE project_id=$1),
 (SELECT count(*) FROM finance_project_guests WHERE project_id=$1)
 FROM finance_projects WHERE id=$1`, id).Scan(&d.Entries, &d.Inventory, &d.Journal, &d.Cash, &d.Guests)
	return d, err
}

var ErrProjectDeletionChanged = errors.New("project deletion counts changed")

func (db *Database) DeleteFinanceProject(ctx context.Context, id int64, confirmation string) error {
	if confirmation != "" {
		tx, err := db.Conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = tx.QueryRowContext(ctx, `SELECT id FROM finance_projects WHERE id=$1 FOR UPDATE`, id).Scan(&id); err != nil {
			return err
		}
		// Delete approved entries before their cash requests. Roll back if the preview is stale.
		var d ProjectDeletion
		for _, step := range []struct {
			query string
			count *int64
		}{
			{`DELETE FROM finance_project_entries WHERE project_id=$1`, &d.Entries},
			{`DELETE FROM finance_inventory WHERE project_id=$1`, &d.Inventory},
			{`DELETE FROM finance_journal WHERE project_id=$1`, &d.Journal},
			{`DELETE FROM cash_requests WHERE project_id=$1`, &d.Cash},
			{`DELETE FROM finance_project_guests WHERE project_id=$1`, &d.Guests},
		} {
			result, err := tx.ExecContext(ctx, step.query, id)
			if err != nil {
				return err
			}
			if *step.count, err = result.RowsAffected(); err != nil {
				return err
			}
		}
		if confirmation != d.Confirmation(id) {
			return ErrProjectDeletionChanged
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM finance_projects WHERE id=$1`, id); err != nil {
			return err
		}
		return tx.Commit()
	}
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
