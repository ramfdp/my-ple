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
	FinanceProjectImage(context.Context, int64) (string, error)
	CreateFinanceProject(context.Context, string, string, string) (db.FinanceProject, error)
	GetFinanceProject(context.Context, int64) (db.FinanceProject, error)
	UpdateFinanceProject(context.Context, int64, string, *string, *string) (db.FinanceProject, error)
	PreviewProjectDeletion(context.Context, int64) (db.ProjectDeletion, error)
	DeleteFinanceProject(context.Context, int64, string) error
}

func canUseFinance(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "finance", "keuangan", "admin":
		return true
	default:
		return false
	}
}

func readFinanceProject(w http.ResponseWriter, r *http.Request) (name string, image, code *string, message string) {
	var in struct {
		Name  string          `json:"name"`
		Code  json.RawMessage `json:"code"`
		Image json.RawMessage `json:"image"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 384<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
		return "", nil, nil, "JSON proyek tidak valid."
	}
	name = strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", nil, nil, "Nama proyek tidak valid."
	}
	if in.Code != nil {
		var value string
		if string(in.Code) == "null" || json.Unmarshal(in.Code, &value) != nil || len(value) > 120 || strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return "", nil, nil, "Kode proyek harus berupa angka (maksimal 120 digit)."
		}
		code = &value
	}
	if in.Image != nil {
		var value string
		if string(in.Image) == "null" || json.Unmarshal(in.Image, &value) != nil || !validProjectImage(value) {
			return "", nil, nil, "Gambar proyek tidak valid."
		}
		image = &value
	}
	return name, image, code, ""
}

func financeProjectFilter(r *http.Request) (int64, bool) {
	query := r.URL.Query()
	ids, present := query["projectId"]
	if !present {
		return 0, true
	}
	if len(ids) != 1 {
		return 0, false
	}
	id, err := strconv.ParseUint(ids[0], 10, 31)
	return int64(id), err == nil && id > 0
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
		name, image, code, message := readFinanceProject(w, r)
		if message != "" {
			fail(400, message)
			return
		}
		if image == nil {
			image = new(string)
		}
		if code == nil {
			code = new(string)
		}
		p, err = store.CreateFinanceProject(r.Context(), name, *image, *code)
		status = 201
	case r.URL.Path != path && (r.Method == http.MethodGet || r.Method == http.MethodPatch || r.Method == http.MethodDelete):
		rest := strings.TrimPrefix(r.URL.Path, path+"/")
		if idPart, isImage := strings.CutSuffix(rest, "/image"); isImage && r.Method == http.MethodGet {
			id, e := strconv.ParseUint(idPart, 10, 31)
			if e != nil || id == 0 {
				fail(400, "ID proyek tidak valid.")
				return
			}
			uri, e := store.FinanceProjectImage(r.Context(), int64(id))
			if errors.Is(e, sql.ErrNoRows) {
				fail(404, "Gambar proyek tidak ditemukan.")
				return
			}
			if e != nil {
				fail(500, "Gagal memuat gambar proyek.")
				return
			}
			prefix, encoded, ok := strings.Cut(uri, ",")
			mimeType := strings.TrimSuffix(strings.TrimPrefix(prefix, "data:"), ";base64")
			raw, decErr := base64.StdEncoding.DecodeString(encoded)
			if !ok || decErr != nil || (mimeType != "image/jpeg" && mimeType != "image/png" && mimeType != "image/webp") {
				fail(500, "Gagal memuat gambar proyek.")
				return
			}
			w.Header().Set("Content-Type", mimeType)
			w.Header().Set("Cache-Control", "private, max-age=3600")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Write(raw)
			return
		}
		id, e := strconv.ParseUint(rest, 10, 31)
		if e != nil || id == 0 {
			fail(400, "ID proyek tidak valid.")
			return
		}
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("preview") == "delete" {
				var d db.ProjectDeletion
				d, err = store.PreviewProjectDeletion(r.Context(), int64(id))
				if err == nil {
					WriteJSON(w, 200, map[string]any{"counts": d, "confirmation": d.Confirmation(int64(id))})
					return
				}
			} else {
				p, err = store.GetFinanceProject(r.Context(), int64(id))
			}
		case http.MethodPatch:
			name, image, code, message := readFinanceProject(w, r)
			if message != "" {
				fail(400, message)
				return
			}
			p, err = store.UpdateFinanceProject(r.Context(), int64(id), name, image, code)
		case http.MethodDelete:
			err = store.DeleteFinanceProject(r.Context(), int64(id), r.URL.Query().Get("confirmDelete"))
			status = http.StatusNoContent
		}
	default:
		fail(405, "Metode tidak diizinkan.")
		return
	}
	if errors.Is(err, db.ErrProjectDeletionChanged) {
		fail(409, "Jumlah data proyek berubah. Tutup dialog dan periksa kembali sebelum menghapus.")
		return
	}
	if db.IsFinanceProjectCodeConflict(err) {
		fail(409, "Kode proyek sudah digunakan.")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		fail(404, "Proyek tidak ditemukan.")
		return
	}
	if errors.Is(err, db.ErrFinanceProjectHasEntries) {
		fail(409, "Proyek masih memiliki transaksi atau rekap pengajuan.")
		return
	}
	if errors.Is(err, db.ErrFinanceProjectHasInventory) {
		fail(409, "Proyek masih memiliki inventaris. Hapus inventaris proyek terlebih dahulu.")
		return
	}
	if errors.Is(err, db.ErrFinanceProjectHasCashRequests) {
		fail(409, "Proyek masih memiliki pengajuan kas.")
		return
	}
	if errors.Is(err, db.ErrFinanceProjectHasJournal) {
		fail(409, "Proyek masih memiliki entri jurnal. Hapus atau pindahkan entri jurnal terlebih dahulu.")
		return
	}
	if err != nil {
		fail(500, "Gagal memproses proyek.")
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	WriteJSON(w, status, map[string]any{"project": p})
}
