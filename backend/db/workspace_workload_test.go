package db

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
)

func TestWorkspaceWorkloadNewestFirst(t *testing.T) {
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
	schema := "workload_" + strings.ReplaceAll(NewID(), "-", "")
	if _, err = conn.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema + ", public"); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec("DROP SCHEMA " + schema + " CASCADE")
	ctx := context.Background()
	db := NewDatabase(conn)
	if err = db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var user string
	var division int
	err = conn.QueryRow(`INSERT INTO users(id,name,email,role_id,username,password_hash)
 SELECT gen_random_uuid(),'Test','workload@example.test',id,'workload','test' FROM roles WHERE name='IT'
 RETURNING id,(SELECT id FROM divisions WHERE name='AI Dev')`).Scan(&user, &division)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`WITH tasks AS (
 INSERT INTO work_items(id,division_id,created_by,title,created_at,updated_at,due_date,status,archived_at)
 SELECT lpad(i::text,32,'0')::uuid,$1,$2,i::text,current_date-7+least(i,2),current_date+1-i,current_date+i,
 CASE WHEN i=4 THEN 'DONE' ELSE 'TODO' END,CASE WHEN i=5 THEN now() END
 FROM generate_series(1,5) i RETURNING id)
 INSERT INTO work_item_assignees(work_item_id,user_id,assigned_by) SELECT id,$2,$2 FROM tasks`, division, user)
	if err != nil {
		t.Fatal(err)
	}
	cards, err := db.WorkspaceWorkload(ctx, user, division)
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range cards {
		if card.Member.ID == user {
			tasks := card.Tasks
			if len(tasks) != 3 || tasks[0].Title != "3" || tasks[1].Title != "2" || tasks[2].Title != "1" {
				t.Fatalf("unexpected active task order: %v", tasks)
			}
			return
		}
	}
	t.Fatal("missing workload card")
}
