package main

import (
	"context"
	"errors"
	"fmt"
	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"net/http"
	"testing"
)

func TestCashDecisions(t *testing.T) {
	conn, d, h, token, uid := inventoryTestSetup(t)
	project, err := d.CreateFinanceProject(context.Background(), "Decision QA", "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM finance_project_entries WHERE project_id=$1`, project.ID)
		conn.Exec(`DELETE FROM cash_requests WHERE project_id=$1`, project.ID)
		conn.Exec(`DELETE FROM finance_projects WHERE id=$1`, project.ID)
	})
	create := func() int64 {
		res := serveCash(h, cashForm(map[string]string{"projectId": fmt.Sprint(project.ID)}, nil))
		if res.Code != 201 {
			t.Fatal(res.Body.String())
		}
		var id int64
		if err := conn.QueryRow(`select max(id) from cash_requests where project_id=$1`, project.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	put := func(id int64, status, rev, session string) int {
		req := cashForm(map[string]string{"amount": "222.25", "status": status, "decision_note": "checked"}, nil)
		req.Method = "PUT"
		req.URL.Path = fmt.Sprintf("%s/%d", financeCash, id)
		req.Header.Set("Origin", inventoryOrigin)
		req.Header.Set("If-Match", rev)
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: session})
		return serveCash(h, req).Code
	}
	id := create()
	if got := put(id, "pending", `"1"`, token); got != 200 {
		t.Fatalf("pending edit: %d", got)
	}
	if got := put(id, "approved", `"1"`, token); got != 409 {
		t.Fatalf("stale %d", got)
	}
	done := make(chan int, 2)
	for range 2 {
		go func() { done <- put(id, "approved", `"2"`, token) }()
	}
	a, z := <-done, <-done
	if !(a == 200 && z == 409 || z == 200 && a == 409) {
		t.Fatalf("concurrent decisions %d,%d", a, z)
	}
	var entryID int64
	if err := conn.QueryRow(`SELECT id FROM finance_project_entries WHERE cash_request_id=$1 AND project_id=$2`, id, project.ID).Scan(&entryID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteFinanceProjectEntry(context.Background(), project.ID, entryID, 1); !errors.Is(err, db.ErrStaleFinanceEntry) {
		t.Fatalf("posted delete: %v", err)
	}
	if _, err := d.UpdateFinanceProjectEntry(context.Background(), project.ID, entryID, 1, db.FinanceProjectEntry{}, "masuk", nil, ""); !errors.Is(err, db.ErrStaleFinanceEntry) {
		t.Fatalf("posted edit: %v", err)
	}
	id = create()
	if got := put(id, "rejected", `"1"`, token); got != 200 {
		t.Fatal(got)
	}
	if got := put(id, "approved", `"2"`, token); got != 409 {
		t.Fatal(got)
	}
	var count int
	var sum string
	if err := conn.QueryRow(`select count(*),sum(amount)::text from finance_project_entries where project_id=$1 and kind='in'`, project.ID).Scan(&count, &sum); err != nil || count != 1 || sum != "222.25" {
		t.Fatal(count, sum, err)
	}
	legacy := create()
	if _, err := conn.Exec(`UPDATE cash_requests SET project_id=NULL WHERE id=$1`, legacy); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Exec(`DELETE FROM cash_requests WHERE id=$1`, legacy) })
	if got := put(legacy, "approved", `"1"`, token); got != 409 {
		t.Fatalf("legacy approval %d", got)
	}
	id = create()
	if _, err := conn.Exec(`ALTER TABLE finance_project_entries ADD CONSTRAINT decision_qa_failure CHECK (amount<>222.25) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Exec(`ALTER TABLE finance_project_entries DROP CONSTRAINT IF EXISTS decision_qa_failure`) })
	if got := put(id, "approved", `"1"`, token); got != 500 {
		t.Fatal(got)
	}
	var state string
	if err := conn.QueryRow(`select status||':'||amount::text from cash_requests where id=$1`, id).Scan(&state); err != nil || state != "pending:100.50" {
		t.Fatal(state, err)
	}
	if got := put(id, "pending", `"1"`, ""); got != 401 {
		t.Fatal(got)
	}
	for _, role := range []string{"Admin", "HR"} {
		if _, err := conn.Exec(`update users set role_id=(select id from roles where name=$2) where id=$1`, uid, role); err != nil {
			t.Fatal(err)
		}
		got := put(id, "pending", `"1"`, token)
		if role == "Admin" && got != 200 || role == "HR" && got != 403 {
			t.Fatal(role, got)
		}
	}

}
