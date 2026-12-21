package middleware

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"my-ple-backend/model"
)

type fakeSessionStore struct {
	claims  model.Claims
	expires time.Time
	err     error
}

func (f fakeSessionStore) FindSessionUser(context.Context, string) (model.Claims, time.Time, error) {
	return f.claims, f.expires, f.err
}

func TestRequireAuth(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := GetClaims(r.Context())
		if !ok || c.ID != "user-1" {
			t.Fatalf("missing claims: %+v %v", c, ok)
		}
		w.WriteHeader(http.StatusOK)
	})

	cases := []struct {
		name   string
		cookie string
		store  fakeSessionStore
		want   int
	}{
		{"missing cookie", "", fakeSessionStore{}, http.StatusUnauthorized},
		{"unknown session", "tok", fakeSessionStore{err: sql.ErrNoRows}, http.StatusUnauthorized},
		{"expired session", "tok", fakeSessionStore{claims: model.Claims{ID: "user-1"}, expires: time.Now().Add(-time.Minute)}, http.StatusUnauthorized},
		{"db error", "tok", fakeSessionStore{err: errors.New("db down")}, http.StatusServiceUnavailable},
		{"valid session", "tok", fakeSessionStore{claims: model.Claims{ID: "user-1", RoleName: "HR"}, expires: time.Now().Add(time.Hour)}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/me", nil)
			if tc.cookie != "" {
				r.AddCookie(&http.Cookie{Name: SessionCookie, Value: tc.cookie})
			}
			w := httptest.NewRecorder()
			RequireAuth(tc.store, okHandler).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}
