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
	if _, e := conn.Exec(`CREATE TEMP TABLE finance_projects (LIKE public.finance_projects INCLUDING DEFAULTS INCLUDING CONSTRAINTS); ALTER TABLE finance_projects ADD PRIMARY KEY(id); CREATE UNIQUE INDEX finance_projects_code_unique ON finance_projects(code) WHERE code <> ''; CREATE TEMP SEQUENCE test_project_id; ALTER TABLE finance_projects ALTER COLUMN id SET DEFAULT nextval('test_project_id')`); e != nil {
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
	created := call("Finance", "POST", path, `{"name":"  Konstruksi  ","code":"00504"}`, 201)
	if !strings.Contains(created, `"code":"00504"`) {
		t.Fatal(created)
	}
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

	projectPath := fmt.Sprintf("%s/%d", path, result.Project.ID)
	const image = "data:image/webp;base64,UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"
	replaced := call("Admin", "PATCH", projectPath, fmt.Sprintf(`{"name":"Konstruksi","image":%q}`, image), 200)
	if err := json.Unmarshal([]byte(replaced), &result); err != nil || result.Project.Image != image {
		t.Fatal(replaced)
	}
	call("Finance", "PATCH", projectPath, `{"name":"Rusak","image":null}`, 400)
	renamed := call("Finance", "PATCH", projectPath, `{"name":"  Renovasi  "}`, 200)
	if err := json.Unmarshal([]byte(renamed), &result); err != nil || result.Project.Name != "Renovasi" || result.Project.Image != image {
		t.Fatal(renamed)
	}
	if got := call("Keuangan", "GET", projectPath, "", 200); got != renamed {
		t.Fatal(got)
	}
	if !strings.Contains(renamed, `"code":"00504"`) {
		t.Fatal(renamed)
	}
	for _, body := range []string{`{"name":"Bad","code":"PRJ-504"}`, `{"name":"Bad","code":"５０４"}`, `{"name":"Bad","code":504}`, `{"name":"Bad","code":null}`} {
		call("Finance", "POST", path, body, 400)
	}
	call("Finance", "POST", path, `{"name":"Duplicate","code":"00504"}`, 409)
	var second struct{ Project db.FinanceProject }
	body := call("Finance", "POST", path, `{"name":"Second","code":"504"}`, 201)
	if err := json.Unmarshal([]byte(body), &second); err != nil || second.Project.Code != "504" {
		t.Fatal(body)
	}
	call("Finance", "PATCH", projectPath, `{"name":"Conflict","code":"504"}`, 409)
	if got := call("Finance", "GET", projectPath, "", 200); got != renamed {
		t.Fatal(got)
	}
	cleared := call("Finance", "PATCH", projectPath, `{"name":"Renovasi","code":""}`, 200)
	if !strings.Contains(cleared, `"code":""`) {
		t.Fatal(cleared)
	}
	secondPath := fmt.Sprintf("%s/%d", path, second.Project.ID)
	call("Finance", "PATCH", secondPath, `{"name":"Second","code":"00504"}`, 200)
	call("Finance", "PATCH", secondPath, `{"name":"Second","code":""}`, 200)
	for _, table := range []string{"finance_project_entries", "finance_inventory", "finance_journal", "cash_requests", "finance_project_guests"} {
		if _, err := conn.Exec(fmt.Sprintf("CREATE TEMP TABLE %s (project_id integer REFERENCES finance_projects(id)); INSERT INTO %s VALUES (%d)", table, table, second.Project.ID)); err != nil {
			t.Fatal(err)
		}
	}
	preview := func() string {
		var result struct {
			Counts       db.ProjectDeletion
			Confirmation string
		}
		body := call("Finance", "GET", secondPath+"?preview=delete", "", 200)
		if err := json.Unmarshal([]byte(body), &result); err != nil || result.Confirmation == "" || result.Counts != (db.ProjectDeletion{Entries: 1, Inventory: 1, Journal: 1, Cash: 1, Guests: 1}) {
			t.Fatal(body)
		}
		return result.Confirmation
	}
	confirmation := preview()
	call("Finance", "DELETE", secondPath+"?confirmDelete="+confirmation+"0", "", 409)
	preview()
	call("Finance", "DELETE", secondPath+"?confirmDelete="+confirmation, "", 204)
	call("Finance", "GET", secondPath, "", 404)
	if got := call("Keuangan", "DELETE", projectPath, "", 204); got != "" {
		t.Fatal(got)
	}
	call("Admin", "GET", projectPath, "", 404)
	call("Admin", "PATCH", projectPath, `{"name":"Renovasi"}`, 404)
	call("Admin", "DELETE", projectPath, "", 404)
	if got := call("Finance", "GET", path, "", 200); got != `{"projects":[]}` {
		t.Fatal(got)
	}
}
