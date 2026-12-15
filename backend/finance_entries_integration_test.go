package main

import (
	"context"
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
	"time"
)

// Run only against a disposable database; exercises the startup migration.
func TestPostgresFinanceEntries(t *testing.T) {
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FINANCE_TEST_DATABASE_URL to a disposable database")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	database := db.NewDatabase(conn)
	ctx := context.Background()
	if err = database.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = database.Migrate(ctx); err != nil {
		t.Fatalf("startup migration is not repeatable: %v", err)
	}
	var userid string
	err = conn.QueryRow(`INSERT INTO users (id, name, email, username, role_id, password_hash)
		SELECT u.id, 'Integration Finance', u.id::text || '@example.invalid', u.id::text, roles.id, 'unused'
		FROM (SELECT gen_random_uuid()) AS u(id), roles WHERE roles.name = 'Admin' RETURNING id`).Scan(&userid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Exec(`DELETE FROM users WHERE id=$1`, userid) })
	token, hash, err := middleware.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if err = database.CreateSession(ctx, userid, hash, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	const origin = "https://app.example.invalid"
	handler := newHandler(database, origin)
	revisions := map[string]int{}
	call := func(method, path string, fields [][2]string, proof []byte, want int, override ...string) *httptest.ResponseRecorder {
		t.Helper()
		r := financeEntryRequest(t, method, path, fields, proof)
		r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: token})
		r.Header.Set("Origin", origin)
		if len(override) > 0 {
			if override[0] != "" {
				r.Header.Set("If-Match", override[0])
			}
		} else if (method == "PATCH" || method == "DELETE") && strings.Contains(path, "/entries/") {
			r.Header.Set("If-Match", fmt.Sprintf(`"%d"`, revisions[path]+1))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		if method == "PATCH" && w.Code == 200 {
			revisions[path]++
		}
		return w
	}
	project := func(name string) (string, string) {
		t.Helper()
		p, err := database.CreateFinanceProject(ctx, name, "", "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			conn.Exec(`DELETE FROM finance_project_entries WHERE project_id=$1`, p.ID)
			conn.Exec(`DELETE FROM finance_projects WHERE id=$1`, p.ID)
		})
		pPath := fmt.Sprintf("/finance/projects/%d", p.ID)
		return pPath, pPath + "/entries"
	}
	pPath, base := project("Entry integration test")
	_, other := project("Entry scope integration test")
	if got := strings.TrimSpace(call("GET", base, nil, nil, 200).Body.String()); got != `{"entries":[]}` {
		t.Fatal(got)
	}
	call("GET", "/finance/projects/2147483647/entries", nil, nil, 404)

	fields := func(kind, source, amount, pic, item, description string) [][2]string {
		return [][2]string{{"kind", kind}, {"source", source}, {"amount", amount}, {"picId", pic},
			{"item", item}, {"description", description}, {"date", "2024-02-29"}, {"sequence", "1"}}
	}
	proof := []byte("%PDF-1.7\n%%EOF\n")
	cash := fields("out", "keluar", "9999999999999999.99", "", "", "Cash out")
	for _, tc := range []struct {
		name   string
		fields [][2]string
		proof  []byte
	}{
		{"no proof", cash, nil},
		{"bad proof", cash, []byte("not pdf")},
		{"duplicate field", append(append([][2]string(nil), cash...), [2]string{"kind", "in"}), proof},
		{"unknown field", append(append([][2]string(nil), cash...), [2]string{"projectId", "1"}), proof},
		{"zero", fields("out", "keluar", "0.00", "", "", "test"), proof},
		{"precision", fields("out", "keluar", "0.009", "", "", "test"), proof},
		{"exponent", fields("out", "keluar", "1e5", "", "", "test"), proof},
		{"overflow", fields("out", "keluar", "10000000000000000", "", "", "test"), proof},
		{"whitespace amount", fields("out", "keluar", " 1", "", "", "test"), proof},
		{"wrong source", fields("in", "keluar", "1", "", "", "test"), proof},
		{"direct add cannot assign PIC", fields("out", "keluar", "1", "PIC", "", "test"), proof},
		{"cash needs description", fields("in", "masuk", "1", "", "", ""), proof},
		{"akumulasi needs PIC", fields("out", "akumulasi", "1", "", "ATK", "test"), proof},
		{"akumulasi out needs item", fields("out", "akumulasi", "1", "PIC", "", "test"), proof},
		{"akumulasi rejects unknown item", fields("out", "akumulasi", "1", "PIC", "Supplies", "test"), proof},
		{"masuk form with outgoing type needs item", fields("out", "masuk", "1", "", "", "test"), proof},
		{"rekap needs PIC", fields("request", "rekap", "1", "", "ATK", ""), nil},
		{"rekap needs item", fields("request", "rekap", "1", "PIC", "", ""), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := financeEntryRequest(t, "POST", base, tc.fields, tc.proof)
			r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: token})
			r.Header.Set("Origin", origin)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 400 {
				t.Fatalf("got %d want 400: %s", w.Code, w.Body.String())
			}
		})
	}
	call("POST", base, cash, make([]byte, (2<<20)+1), 413)
	call("POST", "/finance/projects/2147483647/entries", cash, proof, 404)
	invalidOrigin := financeEntryRequest(t, "POST", base, cash, proof)
	invalidOrigin.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: token})
	invalidOrigin.Header.Set("Origin", "https://other.example.invalid")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, invalidOrigin)
	if w.Code != 403 {
		t.Fatalf("cross-origin create: %d", w.Code)
	}

	type entry struct {
		ID                                           int64
		Kind, PICID, Date, Item, Description, Amount string
		Sequence                                     int
		Revision                                     int
		HasAttachment                                bool
	}
	decode := func(w *httptest.ResponseRecorder) entry {
		t.Helper()
		var result struct{ Entry entry }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Entry.ID <= 0 {
			t.Fatalf("invalid entry response: %s (%v)", w.Body.String(), err)
		}
		return result.Entry
	}
	out := decode(call("POST", base, cash, proof, 201))
	if out.Kind != "out" || out.PICID != "" || out.Item != "" || out.Amount != "9999999999999999.99" || !out.HasAttachment || out.Date != "2024-02-29" || out.Sequence != 1 || out.Description != "Cash out" {
		t.Fatalf("unexpected cash output: %+v", out)
	}
	in := decode(call("POST", base, fields("in", "masuk", "10", "", "", "Cash in"), proof, 201))
	req := decode(call("POST", base, fields("request", "rekap", "0.01", "PIC", "ATK", ""), nil, 201))
	if req.Kind != "request" || req.PICID != "PIC" || req.Item != "ATK" || req.HasAttachment || req.Amount != "0.01" || in.Amount != "10.00" {
		t.Fatalf("unexpected entry output: cash in %+v, request %+v", in, req)
	}
	var list struct{ Entries []entry }
	w = call("GET", base, nil, nil, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Entries) != 3 {
		t.Fatalf("invalid list: %s", w.Body.String())
	}
	if got := strings.TrimSpace(call("GET", other, nil, nil, 200).Body.String()); got != `{"entries":[]}` {
		t.Fatal(got)
	}
	otherEntry := decode(call("POST", other, fields("in", "masuk", "12", "", "", "Other project"), proof, 201))
	otherPath := fmt.Sprintf("%s/%d", other, otherEntry.ID)
	const cashExpenses = "/finance/cash-expenses"
	global := call("GET", cashExpenses, nil, nil, 200)
	if global.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cash expenses must be private: %v", global.Header())
	}
	var expenses struct {
		Entries []struct {
			entry
			ProjectID      int64
			ProjectName    string
			AttachmentName string
		}
	}
	if err := json.Unmarshal(global.Body.Bytes(), &expenses); err != nil {
		t.Fatalf("invalid global list: %s (%v)", global.Body.String(), err)
	}
	expected := map[int64]struct{ projectPath, name, amount string }{
		out.ID:        {base, "Entry integration test", "9999999999999999.99"},
		in.ID:         {base, "Entry integration test", "10.00"},
		otherEntry.ID: {other, "Entry scope integration test", "12.00"},
	}
	for _, row := range expenses.Entries {
		if row.Kind != "in" && row.Kind != "out" {
			t.Fatalf("non-cash row included: %+v", row)
		}
		if want, ok := expected[row.ID]; ok {
			if row.ProjectName != want.name || fmt.Sprintf("/finance/projects/%d/entries", row.ProjectID) != want.projectPath || row.Amount != want.amount || row.Revision != 1 || !row.HasAttachment || row.AttachmentName != "lampiran.pdf" {
				t.Fatalf("unexpected global row: %+v", row)
			}
			delete(expected, row.ID)
		}
	}
	if len(expected) > 0 {
		t.Fatalf("cash entries missing from global list: %v", expected)
	}
	scoped := call("GET", cashExpenses+"?projectId="+strings.Split(other, "/")[3], nil, nil, 200)
	if err := json.Unmarshal(scoped.Body.Bytes(), &expenses); err != nil || len(expenses.Entries) != 1 || expenses.Entries[0].ID != otherEntry.ID {
		t.Fatalf("unexpected scoped list: %s (%v)", scoped.Body.String(), err)
	}
	call("GET", cashExpenses+"?projectId=bad", nil, nil, 400)
	call("DELETE", otherPath, nil, nil, 204)

	pengeluaran := func(kind, pic, item, description, amount string) [][2]string {
		return fields(kind, "pengeluaran", amount, pic, item, description)
	}
	cashExpense := pengeluaran("out", " PIC-42 ", "ATK", "Pengeluaran KAS", "2.50")
	added := decode(call("POST", other, cashExpense, proof, 201))
	addedPath := fmt.Sprintf("%s/%d", other, added.ID)
	if added.Kind != "out" || added.PICID != "PIC-42" || added.Amount != "2.50" || !added.HasAttachment || added.Revision != 1 {
		t.Fatalf("unexpected Pengeluaran KAS create: %+v", added)
	}
	badDate := pengeluaran("in", "PIC-42", "", "description", "1")
	badDate[6][1] = "2023-02-29"
	badSequence := pengeluaran("in", "PIC-42", "", "description", "1")
	badSequence[7][1] = "0"
	for _, bad := range []struct {
		fields [][2]string
		proof  []byte
	}{
		{pengeluaran("out", " ", "ATK", "description", "1"), proof},
		{pengeluaran("out", "PIC-42", "", "description", "1"), proof},
		{pengeluaran("out", "PIC-42", "Unknown", "description", "1"), proof},
		{pengeluaran("in", "PIC-42", "ATK", "description", "1"), proof},
		{pengeluaran("in", "PIC-42", "", " ", "1"), proof},
		{pengeluaran("in", "PIC-42", "", "description", "0.00"), proof},
		{pengeluaran("in", "PIC-42", "", "description", "1.000"), proof},
		{pengeluaran("in", "PIC-42", "", "description", "1"), nil},
		{pengeluaran("request", "PIC-42", "ATK", "description", "1"), proof},
		{badDate, proof},
		{badSequence, proof},
	} {
		call("POST", other, bad.fields, bad.proof, 400)
	}
	cashIn := pengeluaran("in", "PIC-43", "", "Pemasukan KAS", "10.09")
	call("PATCH", fmt.Sprintf("%s/%d", base, added.ID), cashIn, nil, 404)
	call("PATCH", addedPath, append(cashIn, [2]string{"projectId", "1"}), nil, 400)
	call("PATCH", addedPath, append(cashIn, [2]string{"checking", "true"}), nil, 400)
	call("PATCH", addedPath, append(cashIn, [2]string{"picName", "not a field"}), nil, 400)
	call("PATCH", addedPath, pengeluaran("request", "PIC-42", "ATK", "description", "1"), nil, 400)
	call("PATCH", fmt.Sprintf("%s/%d", base, req.ID), pengeluaran("request", "PIC-42", "ATK", "description", "1"), nil, 400)
	call("PATCH", fmt.Sprintf("%s/%d", base, req.ID), cashIn, proof, 400)
	call("PATCH", addedPath, cashIn, nil, 428, "")
	crossOrigin := financeEntryRequest(t, "PATCH", addedPath, cashIn, nil)
	crossOrigin.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: token})
	crossOrigin.Header.Set("Origin", "https://other.example.invalid")
	crossOrigin.Header.Set("If-Match", `"1"`)
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, crossOrigin)
	if denied.Code != 403 {
		t.Fatalf("cross-origin Pengeluaran KAS edit: %d", denied.Code)
	}
	edited := decode(call("PATCH", addedPath, cashIn, nil, 200))
	if edited.ID != added.ID || edited.Kind != "in" || edited.Item != "" || edited.PICID != "PIC-43" || edited.Revision != 2 || !edited.HasAttachment {
		t.Fatalf("unexpected Pengeluaran KAS edit: %+v", edited)
	}
	call("PATCH", addedPath, cashExpense, proof, 412, `"1"`)
	global = call("GET", cashExpenses, nil, nil, 200)
	expenses.Entries = nil
	if err := json.Unmarshal(global.Body.Bytes(), &expenses); err != nil {
		t.Fatal(err)
	}
	foundEdit := false
	for _, row := range expenses.Entries {
		if row.ID == added.ID {
			foundEdit = row.entry == edited && fmt.Sprintf("/finance/projects/%d/entries", row.ProjectID) == other
			break
		}
	}
	if !foundEdit {
		t.Fatalf("edited entry was not retained in the global list: %s", global.Body.String())
	}
	if got := call("GET", addedPath+"/attachment", nil, nil, 200).Body.String(); got != string(proof) {
		t.Fatalf("proof was not retained: %q", got)
	}
	call("DELETE", addedPath, nil, nil, 204)

	outPath, crossPath := fmt.Sprintf("%s/%d", base, out.ID), fmt.Sprintf("%s/%d", other, out.ID)
	inPath, reqPath := fmt.Sprintf("%s/%d", base, in.ID), fmt.Sprintf("%s/%d", base, req.ID)
	call("GET", crossPath+"/attachment", nil, nil, 404)
	call("DELETE", crossPath, nil, nil, 404)
	call("GET", reqPath+"/attachment", nil, nil, 404)
	call("PATCH", outPath, cash, nil, 400)
	edit := fields("out", "keluar", "0.09", "", "ATK", "Changed")
	call("PATCH", crossPath, edit, nil, 404)
	call("PATCH", outPath, fields("request", "rekap", "1", "PIC", "ATK", ""), nil, 400)
	call("PATCH", reqPath, edit, proof, 400)
	changed := decode(call("PATCH", outPath, edit, nil, 200))
	if changed.ID != out.ID || changed.Amount != "0.09" || changed.Description != "Changed" || changed.Item != "ATK" || !changed.HasAttachment {
		t.Fatalf("unexpected update: %+v", changed)
	}
	if out.Revision != 1 || changed.Revision != 2 {
		t.Fatalf("expected revisions 1 -> 2, got %d -> %d", out.Revision, changed.Revision)
	}
	call("PATCH", outPath, edit, nil, 428, "")
	call("DELETE", outPath, nil, nil, 428, "")
	call("PATCH", outPath, edit, nil, 412, `"1"`)
	call("DELETE", outPath, nil, nil, 412, `"1"`)
	getProof := func(want []byte) {
		t.Helper()
		w := call("GET", outPath+"/attachment", nil, nil, 200)
		if w.Body.String() != string(want) || w.Header().Get("Content-Disposition") != `attachment; filename="lampiran.pdf"` || w.Header().Get("Content-Type") != "application/octet-stream" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("invalid proof download: %v %q", w.Header(), w.Body.String())
		}
	}
	getProof(proof)
	replacement := make([]byte, 2<<20)
	copy(replacement, "%PDF-1.6\n")
	copy(replacement[len(replacement)-6:], "%%EOF\n")
	call("PATCH", outPath, edit, replacement, 200)
	getProof(replacement)
	reqUpdated := decode(call("PATCH", reqPath, fields("request", "rekap", "2.5", "PIC", "ATK", ""), proof, 200))
	if !reqUpdated.HasAttachment || reqUpdated.Amount != "2.50" {
		t.Fatalf("unexpected rekap update: %+v", reqUpdated)
	}
	assigned := decode(call("PATCH", outPath, fields("out", "akumulasi", "1", "PIC", "ATK", "Changed"), nil, 200))
	if assigned.PICID != "PIC" {
		t.Fatalf("unexpected PIC assignment: %+v", assigned)
	}
	call("PATCH", outPath, fields("out", "keluar", "1", "other PIC", "ATK", "Changed"), nil, 400)
	retained := decode(call("PATCH", outPath, edit, nil, 200))
	if retained.PICID != assigned.PICID {
		t.Fatalf("direct edit cleared PIC: %+v", retained)
	}
	moved := decode(call("PATCH", inPath, fields("out", "masuk", "1", "", "ATK", "Changed type"), nil, 200))
	if moved.Kind != "out" || !moved.HasAttachment {
		t.Fatalf("incoming form did not apply the selected cash type: %+v", moved)
	}
	call("DELETE", pPath, nil, nil, 409)

	if _, err := conn.Exec(`UPDATE users SET role_id=(SELECT id FROM roles WHERE name='HR') WHERE id=$1`, userid); err != nil {
		t.Fatal(err)
	}
	call("GET", outPath+"/attachment", nil, nil, 403)
	call("GET", cashExpenses, nil, nil, 403)
	if _, err := conn.Exec(`UPDATE users SET role_id=(SELECT id FROM roles WHERE name='Finance') WHERE id=$1`, userid); err != nil {
		t.Fatal(err)
	}
	call("GET", cashExpenses, nil, nil, 200)
	for _, path := range []string{outPath, inPath, reqPath} {
		call("DELETE", path, nil, nil, 204)
		call("DELETE", path, nil, nil, 404)
	}
	call("DELETE", pPath, nil, nil, 204)
	call("GET", base, nil, nil, 404)
	if err := database.RevokeSession(ctx, hash); err != nil {
		t.Fatal(err)
	}
	call("GET", other, nil, nil, 401)
}
