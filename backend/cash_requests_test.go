package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const publicCash = "/public/cash-requests"
const financeCash = "/finance/cash-requests"

func cashForm(change map[string]string, file []byte) *http.Request {
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	fields := map[string]string{"picId": "unverified-PIC", "date": "2026-01-15", "sequence": "2", "item": "ATK", "amount": "100.5", "description": "Notes"}
	for k, v := range change {
		fields[k] = v
	}
	for k, v := range fields {
		m.WriteField(k, v)
	}
	if file != nil {
		f, _ := m.CreateFormFile("attachment", "untrusted.html")
		f.Write(file)
	}
	m.Close()
	r := httptest.NewRequest("POST", publicCash, &buf)
	r.Header.Set("Content-Type", m.FormDataContentType())
	return r
}
func serveCash(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestInvalidCash(t *testing.T) {
	for _, ch := range []map[string]string{{"amount": "0.00"}, {"amount": "1.009"}, {"amount": "1e4"}, {"sequence": "0"}, {"date": "2025-02-29"}, {"picId": " "}, {"item": "unknown"}, {"extra": "x"}} {
		if w := serveCash(newHandler(db.NewDatabase(nil), ""), cashForm(ch, nil)); w.Code != 400 {
			t.Errorf("%v: %d", ch, w.Code)
		}
	}
	for _, tc := range []struct {
		file []byte
		code int
	}{{[]byte("<html>"), 400}, {make([]byte, (2<<20)+1), 413}} {
		if w := serveCash(newHandler(db.NewDatabase(nil), ""), cashForm(nil, tc.file)); w.Code != tc.code {
			t.Errorf("file: %d", w.Code)
		}
	}
}
func TestCashLimiter(t *testing.T) {
	h := newHandler(db.NewDatabase(nil), "")
	for i := 0; i < 11; i++ {
		r := cashForm(map[string]string{"amount": "0"}, nil)
		r.Header.Set("X-Forwarded-For", fmt.Sprint(i))
		w := serveCash(h, r)
		if i == 10 && w.Code != 429 {
			t.Fatalf("got %d", w.Code)
		}
	}
}
func TestPostgresCash(t *testing.T) {
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	conn, e := sql.Open("pgx", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	database := db.NewDatabase(conn)
	for i := 0; i < 2; i++ {
		if e := database.Migrate(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := conn.Exec(`CREATE TEMP TABLE cash_requests (LIKE public.cash_requests INCLUDING ALL)`); e != nil {
		t.Fatal(e)
	}
	h := newHandler(database, "")
	pdf := []byte("%PDF-1.4\n%%EOF\n")
	for _, file := range [][]byte{nil, pdf} {
		w := serveCash(h, cashForm(nil, file))
		if w.Code != 201 || strings.TrimSpace(w.Body.String()) != `{"status":"received"}` {
			t.Fatalf("create: %d %s", w.Code, w.Body.String())
		}
	}
	get := func(role, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if role != "" {
			r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "test"})
		}
		return serveCash(middleware.RequireAuth(financeSession(role), protectedHandler(database, nil, nil)), r)
	}
	w := get("Finance", financeCash)
	var out struct {
		Requests []struct {
			ID                                            int64
			PicId, Date, Item, Description, Amount, Month string
			Sequence                                      int
			HasAttachment                                 bool
		}
	}
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Requests) != 2 {
		t.Fatal(w.Body.String())
	}
	row := out.Requests[0]
	if !row.HasAttachment || out.Requests[1].HasAttachment || row.Month != "January" || row.Amount != "100.50" || row.PicId != "unverified-PIC" || row.Sequence != 2 || row.Date != "2026-01-15" || row.Item != "ATK" || row.Description != "Notes" {
		t.Fatal(row)
	}
	path := fmt.Sprintf("%s/%d/attachment", financeCash, row.ID)
	for _, path := range []string{financeCash, path} {
		if get("", path).Code != 401 || get("HR", path).Code != 403 || get("Admin", path).Code != 200 {
			t.Fatal(path)
		}
	}
	w = get("Keuangan", path)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), pdf) || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(w.Result())
	}
	if get("Finance", fmt.Sprintf("%s/%d/attachment", financeCash, out.Requests[1].ID)).Code != 404 {
		t.Fatal("missing attachment")
	}
	for _, p := range []string{publicCash, publicCash + "/1", publicCash + "/1/attachment"} {
		if serveCash(h, httptest.NewRequest("GET", p, nil)).Code < 400 {
			t.Fatal(p)
		}
	}
}
