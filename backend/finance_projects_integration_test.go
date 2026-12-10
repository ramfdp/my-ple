package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Run against a disposable PostgreSQL database after go run ./cmd/migrate.
func TestPostgresFinanceProjects(t *testing.T) {
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FINANCE_TEST_DATABASE_URL to a migrated disposable database")
	}
	conn, e := sql.Open("pgx", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if _, e := conn.Exec(`CREATE TEMP TABLE finance_projects (LIKE public.finance_projects INCLUDING ALL); CREATE TEMP SEQUENCE test_project_id; ALTER TABLE finance_projects ALTER COLUMN id SET DEFAULT nextval('test_project_id')`); e != nil {
		t.Fatal(e)
	}
	call := func(role, method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "test"})
		w := httptest.NewRecorder()
		middleware.RequireAuth(financeSession(role), protectedHandler(db.NewDatabase(conn), nil, nil)).ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	const path = "/finance/projects"
	if got := call("Finance", "GET", path, "", 200); got != `{"projects":[]}` {
		t.Fatal(got)
	}
	created := call("Finance", "POST", path, `{"name":"  Konstruksi  "}`, 201)
	var result struct {
		Project db.FinanceProject `json:"project"`
	}
	if err := json.Unmarshal([]byte(created), &result); err != nil || result.Project.ID <= 0 || result.Project.Name != "Konstruksi" || result.Project.Image != "" {
		t.Fatal(created)
	}
	if got := call("Keuangan", "GET", fmt.Sprintf("%s/%d", path, result.Project.ID), "", 200); got != created {
		t.Fatal(got)
	}
	expected, _ := json.Marshal(map[string]any{"projects": []db.FinanceProject{result.Project}})
	if got := call("Keuangan", "GET", path, "", 200); got != string(expected) {
		t.Fatal(got)
	}
	call("Finance", "GET", path+"/99999", "", 404)
}
