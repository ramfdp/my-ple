package main

import (
	"context"
	"my-ple-backend/middleware"
	"my-ple-backend/model"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type financeSession string

func (s financeSession) FindSessionUser(context.Context, string) (model.Claims, time.Time, error) {
	return model.Claims{RoleName: string(s)}, time.Now().Add(time.Hour), nil
}
func TestFinanceProjectRouteAccess(t *testing.T) {
	for _, tc := range []struct {
		role, method, path string
		status             int
	}{
		{"", "GET", "/finance/projects", 401},
		{"Admin", "POST", "/finance/projects", 400},
		{"Management", "GET", "/finance/projects/1", 403},
		{"Finance", "POST", "/finance/projects", 400},
		{"keuangan", "GET", "/finance/projects/no", 400},
		{"", "DELETE", "/finance/projects/1", 401},
		{"HR", "PATCH", "/finance/projects/1", 403},
		{"Management", "DELETE", "/finance/projects/1", 403},
		{"Admin", "PATCH", "/finance/projects/1", 400},
		{"Admin", "DELETE", "/finance/projects/no", 400},
		{"Admin", "GET", "/finance/cash-requests/invalid/attachment", 404},
		{"HR", "GET", "/finance/cash-requests/invalid/attachment", 403},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"name":" "}`))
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
