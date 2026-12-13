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

// A public resend can issue a link only for an existing member.
func (db *Database) IssueFinanceGuestLink(ctx context.Context, project int64, address, hash string, internal bool) (string, error) {
	grant := `UPDATE finance_project_guests SET last_sent=now()
        WHERE project_id=$1 AND email=$2 AND last_sent < now()-interval '1 minute'`
	if internal {
		grant = `INSERT INTO finance_project_guests(project_id,email,last_sent)
            SELECT id,$2,now() FROM finance_projects WHERE id=$1
            ON CONFLICT(project_id,email) DO UPDATE SET last_sent=excluded.last_sent`
	}
	var name string
	err := db.Conn.QueryRowContext(ctx, `WITH member AS (`+grant+` RETURNING project_id,email),
        issued AS (
          INSERT INTO finance_guest_credentials(token_hash,project_id,email,kind)
          SELECT $3,project_id,email,'link' FROM member RETURNING project_id
        ) SELECT p.name FROM issued JOIN finance_projects p ON p.id=issued.project_id`, project, address, hash).Scan(&name)
	return name, err
}

func (db *Database) AcceptFinanceGuestLink(ctx context.Context, project int64, linkHash, sessionHash string) (bool, error) {
	result, err := db.Conn.ExecContext(ctx, `WITH member AS (
        UPDATE finance_project_guests g SET accepted=true FROM finance_guest_credentials c
        WHERE c.token_hash=$2 AND c.kind='link' AND c.project_id=$1
          AND (g.project_id,g.email)=(c.project_id,c.email)
        RETURNING g.project_id,g.email
    ) INSERT INTO finance_guest_credentials(token_hash,project_id,email,kind)
      SELECT $3,project_id,email,'session' FROM member`, project, linkHash, sessionHash)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (db *Database) FinanceGuestProject(ctx context.Context, project int64, hash string) (FinanceProject, error) {
	var p FinanceProject
	err := db.Conn.QueryRowContext(ctx, `SELECT p.id,p.name,p.image FROM finance_projects p JOIN finance_guest_credentials c ON c.project_id=p.id WHERE p.id=$1 AND c.token_hash=$2 AND c.kind='session'`, project, hash).Scan(&p.ID, &p.Name, &p.Image)
	return p, err
}

func (db *Database) RevokeFinanceGuest(ctx context.Context, project int64, address string) error {
	_, err := db.Conn.ExecContext(ctx, `DELETE FROM finance_project_guests WHERE project_id=$1 AND email=$2`, project, address)
	return err
}

func (db *Database) EndFinanceGuestSession(ctx context.Context, project int64, hash string) error {
	_, err := db.Conn.ExecContext(ctx, `DELETE FROM finance_guest_credentials WHERE project_id=$1 AND token_hash=$2 AND kind='session'`, project, hash)
	return err
}
