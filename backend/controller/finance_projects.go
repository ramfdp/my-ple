package controller

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"my-ple-backend/db"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxProjectImage = 256 << 10

func validProjectImage(s string) bool {
	if s == "" {
		return true
	}
	prefix, data, ok := strings.Cut(s, ",")
	if !ok || len(data) > base64.StdEncoding.EncodedLen(maxProjectImage) {
		return false
	}
	var format string
	switch prefix {
	case "data:image/jpeg;base64":
		format = "jpeg"
	case "data:image/png;base64":
		format = "png"
	case "data:image/webp;base64":
		format = "webp"
	default:
		return false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil || len(raw) > maxProjectImage {
		return false
	}
	cfg, actual, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || actual != format || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(raw))
	return err == nil
}

type financeProjectStore interface {
	ListFinanceProjects(context.Context) ([]db.FinanceProject, error)
	CreateFinanceProject(context.Context, string, string) (db.FinanceProject, error)
	GetFinanceProject(context.Context, int64) (db.FinanceProject, error)
}

func canUseFinance(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "finance", "keuangan", "admin":
		return true
	default:
		return false
	}
}

func FinanceProjects(store financeProjectStore, w http.ResponseWriter, r *http.Request, role string) {
	fail := func(code int, msg string) { WriteJSON(w, code, map[string]string{"error": msg}) }
	w.Header().Set("Cache-Control", "no-store")
	if !canUseFinance(role) {
		fail(403, "Akses ditolak.")
		return
	}
	const path = "/finance/projects"
	var p db.FinanceProject
	var err error
	status := http.StatusOK
	switch {
	case r.URL.Path == path && r.Method == http.MethodGet:
		projects, e := store.ListFinanceProjects(r.Context())
		if e != nil {
			fail(500, "Gagal memuat proyek.")
			return
		}
		WriteJSON(w, 200, map[string]any{"projects": projects})
		return
	case r.URL.Path == path && r.Method == http.MethodPost:
		var in struct {
			Name  string          `json:"name"`
			Image json.RawMessage `json:"image"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 384<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			fail(400, "JSON proyek tidak valid.")
			return
		}
		name := strings.TrimSpace(in.Name)
		var img string
		if name == "" || utf8.RuneCountInString(name) > 120 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			fail(400, "Nama proyek tidak valid.")
			return
		}
		if in.Image != nil && (string(in.Image) == "null" || json.Unmarshal(in.Image, &img) != nil) || !validProjectImage(img) {
			fail(400, "Gambar proyek tidak valid.")
			return
		}
		p, err = store.CreateFinanceProject(r.Context(), name, img)
		status = 201
	case r.Method == http.MethodGet:
		id, e := strconv.ParseUint(strings.TrimPrefix(r.URL.Path, path+"/"), 10, 31)
		if e != nil || id == 0 {
			fail(400, "ID proyek tidak valid.")
			return
		}
		p, err = store.GetFinanceProject(r.Context(), int64(id))
		if errors.Is(err, sql.ErrNoRows) {
			fail(404, "Proyek tidak ditemukan.")
			return
		}
	default:
		fail(405, "Metode tidak diizinkan.")
		return
	}
	if err != nil {
		fail(500, "Gagal memproses proyek.")
		return
	}
	WriteJSON(w, status, map[string]any{"project": p})
}
