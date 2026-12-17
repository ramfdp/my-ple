package db

import (
	"context"
	"database/sql"
	"os"
	"testing"
)

func TestArchiveDoneWorkItems(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	_, err = conn.Exec(`
 CREATE TEMP TABLE work_items(id int PRIMARY KEY, division_id int DEFAULT 7, title text DEFAULT 'Task',
 status text, created_at timestamptz DEFAULT now()-interval '5 days', updated_at timestamptz DEFAULT now(),
 version int DEFAULT 1, archived_at timestamptz);
 CREATE TEMP TABLE work_item_activity(id uuid, work_item_id int, action text, field_name text,
 old_value jsonb, created_at timestamptz DEFAULT now());
 INSERT INTO work_items(id,status) VALUES (1,'DONE'),(2,'DONE'),(3,'DONE'),(4,'DONE'),(5,'TODO'),(6,'DONE'),(7,'DONE');
 UPDATE work_items SET archived_at=now() WHERE id=6;
 UPDATE work_items SET created_at=now() WHERE id=7;
 INSERT INTO work_item_activity(work_item_id,action,created_at) VALUES
 (1,'STATUS_CHANGE',now()-interval '73 hours'),(1,'UPDATE',now()),
 (2,'STATUS_CHANGE',now()-interval '4 days'),(2,'STATUS_CHANGE',now()-interval '71 hours'),
 (3,'RESTORE',now());`)
	if err != nil {
		t.Fatal(err)
	}
	database := NewDatabase(conn)
	divisions, err := database.ArchiveDoneWorkItems(context.Background())
	if err != nil || len(divisions) != 1 || divisions[0] != 7 {
		t.Fatalf("divisions %v: %v", divisions, err)
	}
	divisions, err = database.ArchiveDoneWorkItems(context.Background())
	if err != nil || len(divisions) != 0 {
		t.Fatalf("second run %v: %v", divisions, err)
	}
	var ok bool
	err = conn.QueryRow(`SELECT bool_and((archived_at IS NOT NULL)=(id IN (1,4,6))
 AND version=CASE WHEN id IN (1,4) THEN 2 ELSE 1 END
 AND (SELECT count(*) FROM work_item_activity a WHERE a.work_item_id=t.id AND action='ARCHIVE' AND field_name='autoArchive')=version-1)
 FROM work_items t`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("unexpected archive state or history: %v", err)
	}
}
