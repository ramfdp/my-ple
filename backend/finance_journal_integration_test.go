package main

import (
	"encoding/json"
	"fmt"
	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const journalPath = "/finance/journal"

type journalTestEntry struct {
	ID, Revision, ProjectID                                                 int64
	UniqueID, Date, ProjectName, Category, SubCategory, Amount, Description string
}

func journalTestRequest(method, path, body, token, origin, revision string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if revision != "" {
		r.Header.Set("If-Match", revision)
	}
	if token != "" {
		r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: token})
	}
	return r
}

func journalTestCall(t *testing.T, h http.Handler, method, path, body, token, revision string, want int) string {
	t.Helper()
	return inventoryTestCall(t, h, journalTestRequest(method, path, body, token, inventoryOrigin, revision), want).Body.String()
}

func journalTestProject(t *testing.T, database *db.Database, name string) db.FinanceProject {
	t.Helper()
	p, err := database.CreateFinanceProject(t.Context(), name, "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Also clean up failed runs without leaving data in the disposable database.
		_, _ = database.Conn.Exec(`DELETE FROM finance_journal WHERE project_id=$1`, p.ID)
		_, _ = database.Conn.Exec(`DELETE FROM finance_projects WHERE id=$1`, p.ID)
	})
	return p
}

func journalTestDecode(t *testing.T, raw string) journalTestEntry {
	t.Helper()
	var response struct{ Entry journalTestEntry }
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		t.Fatal(err)
	}
	return response.Entry
}

func TestPostgresFinanceJournalCreateValidation(t *testing.T) {
	_, database, h, token, _ := inventoryTestSetup(t)
	project := journalTestProject(t, database, "Jurnal validation")
	valid := fmt.Sprintf(`{"uniqueId":"jurnal-valid-%d","date":"2024-02-29","projectId":%d,"category":"TEAM","subCategory":"A","amount":"0.01"}`, project.ID, project.ID)
	for _, tt := range []struct{ name, field, invalid string }{
		{"blank unique ID", `"jurnal-valid-%d"`, `" "`},
		{"invalid date", `"2024-02-29"`, `"2025-02-29"`},
		{"zero year", `"2024-02-29"`, `"0000-01-01"`},
		{"invalid category", `"TEAM"`, `"OTHER"`},
		{"TEAM requires A", `"subCategory":"A"`, `"subCategory":""`},
		{"only TEAM allows subcategory", `"TEAM"`, `"OPS DKH + TIM BANDUNG"`},
		{"zero amount", `"0.01"`, `"0.00"`},
		{"negative amount", `"0.01"`, `"-1.00"`},
		{"amount overflow", `"0.01"`, `"10000000000000000.00"`},
		{"overprecision", `"0.01"`, `"1.001"`},
		{"not a string", `"0.01"`, `0.01`},
		{"client month", `"amount":`, `"month":"Februari","amount":`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			field := tt.field
			if strings.Contains(field, "%d") {
				field = fmt.Sprintf(field, project.ID)
			}
			body := strings.Replace(valid, field, tt.invalid, 1)
			journalTestCall(t, h, "POST", journalPath, body, token, "", 400)
		})
	}
	missing := strings.Replace(valid, fmt.Sprintf(`"projectId":%d`, project.ID), `"projectId":2147483647`, 1)
	journalTestCall(t, h, "POST", journalPath, missing, token, "", 404)
	journalTestCall(t, h, "POST", journalPath, valid, token, "", 201)
	journalTestCall(t, h, "POST", journalPath, valid, token, "", 409)
}

func TestPostgresFinanceJournalCreateAndList(t *testing.T) {
	_, database, h, token, _ := inventoryTestSetup(t)
	project := journalTestProject(t, database, "Jurnal project")
	payload := fmt.Sprintf(`{"uniqueId":"jurnal-create-%d","date":"2024-02-29","projectId":%d,"category":"TEAM","subCategory":"A","amount":"9999999999999999.99","description":"Catatan"}`, project.ID, project.ID)
	raw := journalTestCall(t, h, "POST", journalPath, payload, token, "", 201)
	entry := journalTestDecode(t, raw)
	want := journalTestEntry{ID: entry.ID, Revision: 1, ProjectID: project.ID,
		UniqueID: fmt.Sprintf("jurnal-create-%d", project.ID), Date: "2024-02-29", ProjectName: project.Name,
		Category: "TEAM", SubCategory: "A", Amount: "9999999999999999.99", Description: "Catatan"}
	if entry.ID <= 0 || entry != want || strings.Contains(raw, `"month"`) {
		t.Fatalf("unexpected saved entry: %s", raw)
	}
	var list struct{ Entries []journalTestEntry }
	empty := journalTestCall(t, h, "GET", journalPath+"?projectId=2147483647", "", token, "", 200)
	if strings.TrimSpace(empty) != `{"entries":[]}` {
		t.Fatalf("unexpected entries for another project: %s", empty)
	}
	raw = journalTestCall(t, h, "GET", fmt.Sprintf("%s?projectId=%d", journalPath, project.ID), "", token, "", 200)
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	for _, stored := range list.Entries {
		if stored == want {
			return
		}
	}
	t.Fatalf("saved entry missing: %s", raw)
}

func TestPostgresFinanceJournalEditAndDelete(t *testing.T) {
	conn, database, h, token, uid := inventoryTestSetup(t)
	first := journalTestProject(t, database, "Jurnal first project")
	second := journalTestProject(t, database, "Jurnal second project")
	payload := func(unique string, project int64, category, subCategory, amount string) string {
		return fmt.Sprintf(`{"uniqueId":%q,"date":"2026-03-01","projectId":%d,"category":%q,"subCategory":%q,"amount":%q}`, unique, project, category, subCategory, amount)
	}
	oldID := fmt.Sprintf("jurnal-move-%d", first.ID)
	newID := oldID + "-renamed"
	occupied := oldID + "-occupied"
	created := journalTestDecode(t, journalTestCall(t, h, "POST", journalPath, payload(oldID, first.ID, "TEAM", "A", "1"), token, "", 201))
	journalTestCall(t, h, "POST", journalPath, payload(occupied, first.ID, "OPS DKH + TIM BANDUNG", "", "2"), token, "", 201)
	journalTestCall(t, h, "GET", journalPath, "", "", "", 401)
	path := fmt.Sprintf("%s/%d", journalPath, created.ID)
	edit := payload(newID, second.ID, "IJAZAH & SKA", "", "3.4")
	inventoryTestCall(t, h, journalTestRequest("PATCH", path, edit, token, "https://other.example.invalid", `"1"`), 403)
	if _, err := conn.Exec(`UPDATE users SET role_id=(SELECT id FROM roles WHERE name='HR') WHERE id=$1`, uid); err != nil {
		t.Fatal(err)
	}
	journalTestCall(t, h, "GET", journalPath, "", token, "", 403)
	journalTestCall(t, h, "PATCH", path, edit, token, `"1"`, 403)
	if _, err := conn.Exec(`UPDATE users SET role_id=(SELECT id FROM roles WHERE name='Admin') WHERE id=$1`, uid); err != nil {
		t.Fatal(err)
	}
	journalTestCall(t, h, "PATCH", path, edit, token, "", 428)
	journalTestCall(t, h, "DELETE", path, "", token, `W/"1"`, 400)
	journalTestCall(t, h, "PATCH", path, payload(occupied, second.ID, "IJAZAH & SKA", "", "3.4"), token, `"1"`, 409)
	journalTestCall(t, h, "PATCH", path, payload(newID, 2147483647, "IJAZAH & SKA", "", "3.4"), token, `"1"`, 404)
	saved := journalTestDecode(t, journalTestCall(t, h, "PATCH", path, edit, token, `"1"`, 200))
	if saved.ID != created.ID || saved.Revision != 2 || saved.UniqueID != newID || saved.ProjectID != second.ID || saved.ProjectName != second.Name || saved.Category != "IJAZAH & SKA" || saved.SubCategory != "" || saved.Amount != "3.40" {
		t.Fatalf("unexpected update: %+v", saved)
	}
	journalTestCall(t, h, "PATCH", path, payload(oldID, first.ID, "TEAM", "A", "9"), token, `"1"`, 412)
	journalTestCall(t, h, "DELETE", path, "", token, `"1"`, 412)
	var list struct{ Entries []journalTestEntry }
	raw := journalTestCall(t, h, "GET", journalPath, "", token, "", 200)
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range list.Entries {
		if e.ID == saved.ID && e == saved {
			found = true
		}
	}
	if !found {
		t.Fatalf("last committed version missing: %s", raw)
	}
	if raw := journalTestCall(t, h, "DELETE", path, "", token, `"2"`, 204); raw != "" {
		t.Fatalf("DELETE returned body: %s", raw)
	}
	journalTestCall(t, h, "DELETE", path, "", token, `"2"`, 404)
	journalTestCall(t, h, "PATCH", path, edit, token, `"2"`, 404)
}

func TestPostgresFinanceJournalRestrictsProjectDeletion(t *testing.T) {
	_, database, h, token, _ := inventoryTestSetup(t)
	project := journalTestProject(t, database, "Jurnal restricted project")
	payload := fmt.Sprintf(`{"uniqueId":"jurnal-restrict-%d","date":"2026-03-01","projectId":%d,"category":"OPS DKH + TIM BANDUNG","amount":"12.5"}`, project.ID, project.ID)
	entry := journalTestDecode(t, journalTestCall(t, h, "POST", journalPath, payload, token, "", 201))
	projectPath := fmt.Sprintf("/finance/projects/%d", project.ID)
	raw := journalTestCall(t, h, "DELETE", projectPath, "", token, "", 409)
	if !strings.Contains(strings.ToLower(raw), "jurnal") {
		t.Fatal(raw)
	}
	journalTestCall(t, h, "DELETE", fmt.Sprintf("%s/%d", journalPath, entry.ID), "", token, `"1"`, 204)
	journalTestCall(t, h, "DELETE", projectPath, "", token, "", 204)
	journalTestCall(t, h, "GET", projectPath, "", token, "", 404)
}
