package main

import (
	"bytes"
	"mime/multipart"
	"my-ple-backend/middleware"
	"net/http"
	"net/http/httptest"
	"testing"
)

func financeEntryRequest(t *testing.T, method, path string, fields [][2]string, attachment []byte) *http.Request {
	t.Helper()
	if fields == nil {
		return httptest.NewRequest(method, path, nil)
	}
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for _, field := range fields {
		if err := m.WriteField(field[0], field[1]); err != nil {
			t.Fatal(err)
		}
	}
	if attachment != nil {
		part, err := m.CreateFormFile("attachment", "proof.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(attachment); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	return r
}

func TestCashExpensesRouteAccess(t *testing.T) {
	const path = "/finance/cash-expenses"
	for _, tc := range []struct {
		role, method string
		status       int
	}{
		{"", "GET", 401},
		{"HR", "GET", 403},
		{"Management", "GET", 403},
		{"Admin", "POST", 405},
		{"Finance", "PATCH", 405},
		{"Keuangan", "DELETE", 405},
	} {
		t.Run(tc.role+"/"+tc.method, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, path, nil)
			if tc.role != "" {
				r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "test"})
			}
			w := httptest.NewRecorder()
			middleware.RequireAuth(financeSession(tc.role), protectedHandler(nil, nil, nil)).ServeHTTP(w, r)
			if w.Code != tc.status || tc.status == 405 && w.Header().Get("Allow") != "GET" {
				t.Fatalf("got %d, Allow: %q; want %d", w.Code, w.Header().Get("Allow"), tc.status)
			}
		})
	}
}

func TestFinanceEntryRouteAccess(t *testing.T) {
	const base = "/finance/projects/1/entries"
	for _, tc := range []struct {
		role, method, path string
		status             int
	}{
		{"", "GET", base, 401},
		{"", "GET", base + "/2/attachment", 401},
		{"HR", "GET", base + "/2/attachment", 403},
		{"Management", "POST", base, 403},
		{"HR", "PATCH", base + "/2", 403},
		{"HR", "DELETE", base + "/2", 403},
		{"Admin", "GET", base + "/2", 405},
		{"Finance", "POST", base + "/2", 405},
		{"Keuangan", "GET", base + "/2/attachment/other", 404},
		{"Admin", "GET", base + "/invalid/attachment", 400},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.role != "" {
			r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "test"})
		}
		w := httptest.NewRecorder()
		middleware.RequireAuth(financeSession(tc.role), protectedHandler(nil, nil, nil)).ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s %s %s: got %d want %d", tc.role, tc.method, tc.path, w.Code, tc.status)
		}
	}
}
