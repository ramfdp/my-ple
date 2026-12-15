package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

//go:embed finance_project_guests.sql
var financeProjectGuestsSQL string

type FinanceGuest struct {
	GuestName string `json:"guest_name"`
	Email     string `json:"email"`
	Accepted  bool   `json:"accepted"`
}

func (db *Database) FinanceGuests(ctx context.Context, project int64) ([]FinanceGuest, error) {
	rows, err := db.Conn.QueryContext(ctx, `SELECT email,accepted,COALESCE(guest_name,email) FROM finance_project_guests WHERE project_id=$1 ORDER BY email`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	guests := []FinanceGuest{}
	for rows.Next() {
		var g FinanceGuest
		if err := rows.Scan(&g.Email, &g.Accepted, &g.GuestName); err != nil {
			return nil, err
		}
		guests = append(guests, g)
	}
	return guests, rows.Err()
}

var ErrGuestPICRequired = errors.New("PIC code required for new guest")

func (db *Database) IssueFinanceGuestLink(ctx context.Context, project int64, address, hash, pic string, internal bool) (string, string, error) {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	var name, guestName string
	if internal {
		// Serialize allocation on this project only; re-check membership after locking.
		var code string
		err = tx.QueryRowContext(ctx, `SELECT name,code FROM finance_projects WHERE id=$1 FOR UPDATE`, project).Scan(&name, &code)
		if err != nil {
			return "", "", err
		}
		err = tx.QueryRowContext(ctx, `UPDATE finance_project_guests SET last_sent=now() WHERE project_id=$1 AND email=$2 RETURNING COALESCE(guest_name,email)`, project, address).Scan(&guestName)
		if errors.Is(err, sql.ErrNoRows) {
			if pic == "" {
				return "", "", ErrGuestPICRequired
			}
			var n int64
			if err = tx.QueryRowContext(ctx, `UPDATE finance_projects SET guest_counter=guest_counter+1 WHERE id=$1 RETURNING guest_counter`, project).Scan(&n); err != nil {
				return "", "", err
			}
			label := name
			if code != "" {
				label = code + "/" + name
			}
			guestName = fmt.Sprintf("%s_%s_%d", pic, label, n)
			_, err = tx.ExecContext(ctx, `INSERT INTO finance_project_guests(project_id,email,last_sent,guest_name,pic_code) VALUES($1,$2,now(),$3,$4)`, project, address, guestName, pic)
		}
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE finance_project_guests g SET last_sent=now() FROM finance_projects p WHERE p.id=$1 AND g.project_id=p.id AND g.email=$2 AND g.last_sent < now()-interval '1 minute' RETURNING p.name`, project, address).Scan(&name)
	}
	if err != nil {
		return "", "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_guest_credentials(token_hash,project_id,email,kind) VALUES($1,$2,$3,'link')`, hash, project, address)
	if err != nil {
		return "", "", err
	}
	return name, guestName, tx.Commit()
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

func (db *Database) FinanceGuestProject(ctx context.Context, project int64, hash string, includeImage bool) (FinanceProject, string, string, error) {
	var guestName, pic string
	var p FinanceProject
	err := db.Conn.QueryRowContext(ctx, `SELECT p.id,p.name,CASE WHEN $3 THEN p.image ELSE '' END,p.code,COALESCE(g.guest_name,g.email),COALESCE(g.pic_code,'') FROM finance_projects p JOIN finance_guest_credentials c ON c.project_id=p.id JOIN finance_project_guests g ON (g.project_id,g.email)=(c.project_id,c.email) WHERE p.id=$1 AND c.token_hash=$2 AND c.kind='session'`, project, hash, includeImage).Scan(&p.ID, &p.Name, &p.Image, &p.Code, &guestName, &pic)
	return p, guestName, pic, err
}

func (db *Database) RevokeFinanceGuest(ctx context.Context, project int64, address string) error {
	_, err := db.Conn.ExecContext(ctx, `DELETE FROM finance_project_guests WHERE project_id=$1 AND email=$2`, project, address)
	return err
}

func (db *Database) EndFinanceGuestSession(ctx context.Context, project int64, hash string) error {
	_, err := db.Conn.ExecContext(ctx, `DELETE FROM finance_guest_credentials WHERE project_id=$1 AND token_hash=$2 AND kind='session'`, project, hash)
	return err
}
