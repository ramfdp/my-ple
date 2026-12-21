package controller

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"my-ple-backend/db"
	"my-ple-backend/email"
	"my-ple-backend/middleware"
)

const missingGuestPIC = "Kode PIC tamu belum tersedia. Hubungi admin proyek."

// FinanceGuestRoutes registers only the project operations available to external guests.
func FinanceGuestRoutes(database *db.Database, origin string, secure bool, send func(context.Context, string, string, string) error, guestsChanged func(context.Context, int64)) *http.ServeMux {
	mux := http.NewServeMux()
	fail := func(w http.ResponseWriter, code int, msg string) { WriteJSON(w, code, map[string]string{"error": msg}) }
	type action func(http.ResponseWriter, *http.Request, int64)
	handle := func(pattern string, internal bool, run action) {
		var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			if internal {
				claims, _ := middleware.GetClaims(r.Context())
				if !canUseFinance(claims.RoleName) {
					fail(w, 403, "Akses ditolak.")
					return
				}
			}
			raw := r.PathValue("project")
			project, err := strconv.ParseInt(raw, 10, 32)
			if err != nil || project <= 0 || strconv.FormatInt(project, 10) != raw {
				fail(w, 404, "Proyek tidak ditemukan.")
				return
			}
			run(w, r, project)
		})
		if internal {
			h = middleware.RequireAuth(database, h)
		}
		mux.Handle(pattern, h)
	}
	readEmail := func(w http.ResponseWriter, r *http.Request, invite bool) (string, string) {
		var address, pic string
		if invite {
			var in struct {
				Email string `json:"email"`
				PIC   string `json:"pic_code"`
			}
			if !DecodeStrictJSON(w, r, &in) {
				return "", ""
			}
			address, pic = in.Email, in.PIC
			for _, digit := range pic {
				if digit < '0' || digit > '9' {
					fail(w, 400, "Kode PIC harus berupa angka.")
					return "", ""
				}
			}
		} else {
			var in struct {
				Email string `json:"email"`
			}
			if !DecodeStrictJSON(w, r, &in) {
				return "", ""
			}
			address = in.Email
		}
		address = strings.ToLower(strings.TrimSpace(address))
		if len(address) > 254 || !email.ValidAddress(address) {
			fail(w, 400, "Alamat email tidak valid.")
			return "", ""
		}
		return address, pic
	}
	const admin = "/finance/projects/{project}/guests"
	const guest = "/guest/projects/{project}"
	handle("GET "+admin, true, func(w http.ResponseWriter, r *http.Request, p int64) {
		list, err := database.FinanceGuests(r.Context(), p)
		if err != nil {
			fail(w, 500, "Gagal memuat tamu.")
			return
		}
		WriteJSON(w, 200, map[string]any{"guests": list})
	})
	handle("DELETE "+admin, true, func(w http.ResponseWriter, r *http.Request, p int64) {
		address, _ := readEmail(w, r, false)
		if address == "" {
			return
		}
		if err := database.RevokeFinanceGuest(r.Context(), p, address); err != nil {
			fail(w, 500, "Gagal mencabut akses.")
			return
		}
		guestsChanged(r.Context(), p)
		w.WriteHeader(204)
	})
	issue := func(internal bool) action {
		return func(w http.ResponseWriter, r *http.Request, p int64) {
			address, pic := readEmail(w, r, internal)
			if address == "" {
				return
			}
			token, hash, err := middleware.NewSessionToken()
			if err != nil {
				fail(w, 500, "Gagal membuat tautan.")
				return
			}
			project, guestName, err := database.IssueFinanceGuestLink(r.Context(), p, address, hash, pic, internal)
			if errors.Is(err, db.ErrGuestPICRequired) {
				fail(w, 400, "Kode PIC wajib diisi.")
				return
			}
			if errors.Is(err, sql.ErrNoRows) {
				if internal {
					fail(w, 404, "Proyek tidak ditemukan.")
				} else {
					w.WriteHeader(204)
				}
				return
			}
			if err != nil {
				fail(w, 500, "Gagal membuat tautan.")
				return
			}
			link := fmt.Sprintf("%s/tamu/proyek/%d/masuk#%s", strings.TrimRight(origin, "/"), p, token)
			if !internal {
				// Complete the generic response before SMTP so delivery time does not disclose membership.
				w.WriteHeader(http.StatusNoContent)
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
				defer cancel()
				if send(ctx, address, project, link) != nil {
					log.Print("Finance guest login email delivery failed")
				}
				return
			}
			guestsChanged(r.Context(), p)
			if err = send(r.Context(), address, project, link); err != nil {
				fail(w, 502, "Email gagal dikirim. Silakan kirim ulang.")
				return
			}
			WriteJSON(w, 200, map[string]string{"guest_name": guestName})
		}
	}
	handle("POST "+admin, true, issue(true))
	cookieName := func(p int64) string { return fmt.Sprintf("myhis_guest_%d", p) }
	cookie := func(w http.ResponseWriter, p int64, value string, age int) {
		http.SetCookie(w, &http.Cookie{Name: cookieName(p), Value: value, MaxAge: age, Path: "/", HttpOnly: true, Secure: secure || strings.HasPrefix(origin, "https://"), SameSite: http.SameSiteLaxMode})
	}
	handle("POST "+guest+"/accept", false, func(w http.ResponseWriter, r *http.Request, p int64) {
		var in struct {
			Token string `json:"token"`
		}
		if !DecodeStrictJSON(w, r, &in) {
			return
		}
		if !validGuestToken(in.Token) {
			fail(w, 404, "Halaman tidak ditemukan.")
			return
		}
		session, hash, err := middleware.NewSessionToken()
		if err != nil {
			fail(w, 500, "Gagal membuat sesi.")
			return
		}
		ok, err := database.AcceptFinanceGuestLink(r.Context(), p, middleware.HashToken(in.Token), hash)
		if err != nil {
			fail(w, 500, "Gagal membuat sesi.")
			return
		}
		if !ok {
			fail(w, 404, "Halaman tidak ditemukan.")
			return
		}
		// Browsers may cap cookie retention.
		cookie(w, p, session, 0)
		guestsChanged(r.Context(), p)
		w.WriteHeader(204)
	})
	handle("POST "+guest+"/logout", false, func(w http.ResponseWriter, r *http.Request, p int64) {
		if c, err := r.Cookie(cookieName(p)); err == nil {
			if err := database.EndFinanceGuestSession(r.Context(), p, middleware.HashToken(c.Value)); err != nil {
				fail(w, 500, "Gagal keluar.")
				return
			}
		}
		cookie(w, p, "", -1)
		w.WriteHeader(204)
	})
	dashboard := func(w http.ResponseWriter, r *http.Request, p int64) {
		c, err := r.Cookie(cookieName(p))
		if err != nil {
			fail(w, 401, "Sesi tamu diperlukan.")
			return
		}
		isHome := r.Pattern == "GET "+guest
		project, guestName, pic, err := database.FinanceGuestProject(r.Context(), p, middleware.HashToken(c.Value), isHome)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 401, "Sesi tamu tidak berlaku.")
			return
		}
		if err != nil {
			fail(w, 503, "Layanan autentikasi tidak tersedia.")
			return
		}
		if isHome {
			WriteJSON(w, 200, map[string]any{"project": project, "guest_name": guestName, "pic_code": pic})
			return
		}
		base := "/guest/projects/" + r.PathValue("project")
		feature := r.PathValue("feature")
		if r.Method == http.MethodPost && (feature == "inventory" || feature == "journal") && pic == "" {
			fail(w, 400, missingGuestPIC)
			return
		}
		switch feature {
		case "inventory":
			serveInventory(database, w, r, base+"/inventory", p, pic)
			return
		case "journal":
			serveJournal(database, w, r, base+"/journal", p, pic)
			return
		case "cash-expenses":
			if r.URL.Path != base+"/cash-expenses" {
				http.NotFound(w, r)
				return
			}
			serveCashExpenses(database, w, r, p)
			return
		case "cash-requests":
			if r.Method == "POST" && r.URL.Path == base+"/cash-requests" {
				createCashRequest(database, w, r, p, pic)
				return
			}
			serveCashRequests(database, w, r, base+"/cash-requests", p)
			return
		case "entries":
		default:
			http.NotFound(w, r)
			return
		}
		path := "entries"
		if rest := r.PathValue("entryPath"); rest != "" {
			path += "/" + rest
		}
		serveFinanceProjectEntries(database, w, r, r.PathValue("project"), path, &pic)
	}
	handle("GET "+guest, false, dashboard)
	handle(guest+"/{feature}", false, dashboard)
	handle(guest+"/{feature}/{entryPath...}", false, dashboard)
	return mux
}

func validGuestToken(token string) bool {
	if len(token) < 8 || len(token) > 128 {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func scopedProjectFilter(r *http.Request, scope int64) (int64, bool) {
	id, ok := financeProjectFilter(r)
	if scope == 0 {
		return id, ok
	}
	return scope, ok && (!r.URL.Query().Has("projectId") || id == scope)
}
