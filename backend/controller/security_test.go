package controller

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"my-ple-backend/model"
)

type stubSessionStore struct{ claims model.Claims }

func (s stubSessionStore) FindSessionUser(context.Context, string) (model.Claims, time.Time, error) {
	return s.claims, time.Now().Add(time.Hour), nil
}

func TestWeeklyCreateRejectsCrossDivision(t *testing.T) {
	ctrl := NewWeeklyController(nil)
	body := `{"primaryDivision":"Keuangan","workDivision":"MK/Supervisi","role":"Project Engineer","work":"Job A","description":"Done"}`
	req := httptest.NewRequest(http.MethodPost, "/reports", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "session"})
	w := httptest.NewRecorder()

	handler := middleware.RequireAuth(stubSessionStore{claims: model.Claims{ID: "u1", RoleName: "HR"}}, http.HandlerFunc(ctrl.Create))
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("HR creating Finance report: got %d, want 403", w.Code)
	}
}

func TestCanViewWeekly(t *testing.T) {
	if !canViewWeekly(model.Claims{RoleName: "Admin"}, "Keuangan") {
		t.Fatal("Admin should access any division")
	}
	if !canViewWeekly(model.Claims{RoleName: "IT"}, "AI Dev") {
		t.Fatal("IT should access AI Dev")
	}
	if canViewWeekly(model.Claims{RoleName: "IT"}, "Keuangan") {
		t.Fatal("IT must not access Keuangan")
	}
}

func TestValidateAvatarImage(t *testing.T) {
	var okBuf, wideBuf bytes.Buffer
	if err := png.Encode(&okBuf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&wideBuf, image.NewRGBA(image.Rect(0, 0, 2049, 1))); err != nil {
		t.Fatal(err)
	}
	if ext, ok := validateAvatarImage(bytes.NewReader(okBuf.Bytes())); !ok || ext != "png" {
		t.Fatalf("valid PNG rejected: %q %v", ext, ok)
	}
	if _, ok := validateAvatarImage(bytes.NewReader(wideBuf.Bytes())); ok {
		t.Fatal("oversized 2049px avatar accepted")
	}
	if _, ok := validateAvatarImage(bytes.NewReader([]byte("not an image"))); ok {
		t.Fatal("non-image accepted")
	}
}

func TestParseIfMatch(t *testing.T) {
	cases := []struct {
		headers []string
		wantRev int64
		wantSt  int
	}{
		{nil, 0, http.StatusPreconditionRequired},
		{[]string{`"3"`}, 3, 0},
		{[]string{`3`}, 0, http.StatusBadRequest},
		{[]string{`"0"`}, 0, http.StatusBadRequest},
		{[]string{`"1"`, `"2"`}, 0, http.StatusBadRequest},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(http.MethodPatch, "/", nil)
		for _, h := range tc.headers {
			r.Header.Add("If-Match", h)
		}
		rev, st := parseIfMatch(r, 31)
		if rev != tc.wantRev || st != tc.wantSt {
			t.Errorf("headers=%v: got (%d,%d), want (%d,%d)", tc.headers, rev, st, tc.wantRev, tc.wantSt)
		}
	}
}

func TestInvalidUUIDReturns404(t *testing.T) {
	auth := NewAuthController(nil, time.Hour, false)
	zoom := &ZoomBookingController{}
	notif := &NotificationController{}
	cases := []struct {
		name string
		run  func(http.ResponseWriter, *http.Request)
	}{
		{"update user", func(w http.ResponseWriter, r *http.Request) { auth.UpdateUser(w, r, "not-a-uuid") }},
		{"delete user", func(w http.ResponseWriter, r *http.Request) { auth.DeleteUser(w, r, "not-a-uuid") }},
		{"update zoom", func(w http.ResponseWriter, r *http.Request) { zoom.Update(w, r, "not-a-uuid") }},
		{"delete zoom", func(w http.ResponseWriter, r *http.Request) { zoom.Delete(w, r, "not-a-uuid") }},
		{"update notif", func(w http.ResponseWriter, r *http.Request) { notif.Update(w, r) }},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPatch, "/notifications/not-a-uuid/read", nil)
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "session"})
		w := httptest.NewRecorder()
		middleware.RequireAuth(stubSessionStore{claims: model.Claims{ID: "u1", RoleName: "Admin"}}, http.HandlerFunc(tc.run)).ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", tc.name, w.Code)
		}
	}
}

func TestSubmitOvertimeInvalidPeriodReturns400(t *testing.T) {
	ctrl := &OvertimeController{DB: db.NewDatabase(nil)}
	req := httptest.NewRequest(http.MethodPost, "/overtime-sheets/invalid/submit", strings.NewReader(`{"version":1}`))
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: "session"})
	w := httptest.NewRecorder()
	middleware.RequireAuth(stubSessionStore{claims: model.Claims{ID: "u1", RoleName: "IT"}}, ctrl).ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", w.Code)
	}
}

func TestCanManageUserRBAC(t *testing.T) {
	hr := model.Claims{ID: "hr-1", RoleName: "HR"}
	mgmt := model.Claims{ID: "mg-1", RoleName: "Management"}
	admin := model.Claims{ID: "ad-1", RoleName: "Admin"}
	cases := []struct {
		name                             string
		actor                            model.Claims
		targetID, currentRole, newRole   string
		want                             bool
	}{
		{"hr create admin", hr, "", "", "Admin", false},
		{"mgmt create admin", mgmt, "", "", "Admin", false},
		{"hr edit admin", hr, "ad-1", "Admin", "HR", false},
		{"mgmt delete admin", mgmt, "ad-1", "Admin", "", false},
		{"hr self escalate to admin", hr, "hr-1", "HR", "Admin", false},
		{"hr self escalate to finance", hr, "hr-1", "HR", "Finance", false},
		{"hr edit own profile same role", hr, "hr-1", "HR", "HR", true},
		{"hr create non-admin", hr, "", "", "PMO", true},
		{"hr edit non-admin", hr, "u-2", "PMO", "IT", true},
		{"admin create admin", admin, "", "", "Admin", true},
		{"admin edit admin", admin, "ad-2", "Admin", "HR", true},
		{"missing role denied", model.Claims{ID: "x"}, "u-2", "PMO", "PMO", false},
	}
	for _, tc := range cases {
		if got := canManageUser(tc.actor, tc.targetID, tc.currentRole, tc.newRole); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
