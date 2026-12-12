package db

import (
	"context"
	_ "embed"
)

//go:embed finance_project_guests.sql
var financeProjectGuestsSQL string

type FinanceGuest struct {
	Email    string `json:"email"`
	Accepted bool   `json:"accepted"`
}

func (db *Database) FinanceGuests(ctx context.Context, project int64) ([]FinanceGuest, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT email,accepted FROM finance_project_guests WHERE project_id=$1 ORDER BY email`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	guests := []FinanceGuest{}
	for rows.Next() {
		var g FinanceGuest
		if err := rows.Scan(&g.Email, &g.Accepted); err != nil {
			return nil, err
		}
		guests = append(guests, g)
	}
	return guests, rows.Err()
}

// A public request may only refresh an existing grant, at most once per minute.
func (db *Database) IssueFinanceGuestLink(ctx context.Context, project int64, address, hash string, internal bool) (string, error) {
	query := `UPDATE finance_project_guests SET link_hash=$3,link_expires=now()+interval '30 minutes',last_sent=now()
 WHERE project_id=$1 AND email=$2 AND last_sent < now()-interval '1 minute'`
	if internal {
		query = `INSERT INTO finance_project_guests(project_id,email,link_hash,link_expires,last_sent)
 SELECT id,$2,$3,now()+interval '30 minutes',now() FROM finance_projects WHERE id=$1
 ON CONFLICT(project_id,email) DO UPDATE SET link_hash=excluded.link_hash,link_expires=excluded.link_expires,last_sent=excluded.last_sent`
	}
	var name string
	err := db.Conn.QueryRowContext(ctx, query+` RETURNING (SELECT name FROM finance_projects WHERE id=$1)`, project, address, hash).Scan(&name)
	return name, err
}

func (db *Database) AcceptFinanceGuestLink(ctx context.Context, project int64, linkHash, sessionHash string) (bool, error) {
	r, err := db.Conn.ExecContext(ctx, `UPDATE finance_project_guests SET link_hash=NULL,link_expires=NULL,accepted=true,session_hash=$3,session_expires=now()+interval '24 hours'
 WHERE project_id=$1 AND link_hash=$2 AND link_expires>now()`, project, linkHash, sessionHash)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

func (db *Database) FinanceGuestProject(ctx context.Context, project int64, hash string) (FinanceProject, error) {
	var p FinanceProject
	err := db.Conn.QueryRowContext(ctx, `SELECT p.id,p.name,p.image FROM finance_projects p JOIN finance_project_guests g ON g.project_id=p.id WHERE p.id=$1 AND g.session_hash=$2 AND g.session_expires>now()`, project, hash).Scan(&p.ID, &p.Name, &p.Image)
	return p, err
}

func (db *Database) RevokeFinanceGuest(ctx context.Context, project int64, address string) error {
	_, err := db.Conn.ExecContext(ctx, `DELETE FROM finance_project_guests WHERE project_id=$1 AND email=$2`, project, address)
	return err
}

func (db *Database) EndFinanceGuestSession(ctx context.Context, project int64, hash string) error {
	_, err := db.Conn.ExecContext(ctx, `UPDATE finance_project_guests SET session_hash=NULL,session_expires=NULL WHERE project_id=$1 AND session_hash=$2`, project, hash)
	return err
}
