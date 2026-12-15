package controller

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"my-ple-backend/db"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var journalAmountPattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)

func readJournalFields(w http.ResponseWriter, r *http.Request) (db.JournalFields, int, string) {
	var f db.JournalFields
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&f); err != nil {
		return f, cashReadStatus(err), "Formulir jurnal tidak valid."
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return f, cashReadStatus(err), "Formulir jurnal tidak valid."
	}
	f.UniqueID = strings.TrimSpace(f.UniqueID)
	if f.UniqueID == "" || strings.ContainsRune(f.UniqueID, 0) {
		return f, http.StatusBadRequest, "UniqueID wajib diisi dan harus valid."
	}
	date, err := time.Parse(time.DateOnly, f.Date)
	if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != f.Date {
		return f, http.StatusBadRequest, "Tanggal jurnal tidak valid."
	}
	if f.ProjectID < 1 || f.ProjectID > 1<<31-1 {
		return f, http.StatusBadRequest, "Pilih proyek yang valid."
	}
	switch f.Category {
	case "TEAM":
		if f.SubCategory != "A" {
			return f, http.StatusBadRequest, "Sub Kategori A wajib dipilih untuk TEAM."
		}
	case "OPS DKH + TIM BANDUNG", "IJAZAH & SKA":
		if f.SubCategory != "" {
			return f, http.StatusBadRequest, "Sub Kategori hanya tersedia untuk TEAM."
		}
	default:
		return f, http.StatusBadRequest, "Kategori jurnal tidak valid."
	}
	if !journalAmountPattern.MatchString(f.Amount) || strings.Trim(f.Amount, "0.") == "" {
		return f, http.StatusBadRequest, "Jumlah harus positif dengan maksimal 16 digit dan dua angka desimal."
	}
	if strings.ContainsRune(f.Description, 0) {
		return f, http.StatusBadRequest, "Deskripsi jurnal tidak valid."
	}
	return f, 0, ""
}

func FinanceJournal(database *db.Database, w http.ResponseWriter, r *http.Request, role string) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	w.Header().Set("Cache-Control", "no-store")
	if !canUseFinance(role) {
		fail(http.StatusForbidden, "Akses ditolak.")
		return
	}
	serveJournal(database, w, r, "/finance/journal", 0, "")
}

func serveJournal(database *db.Database, w http.ResponseWriter, r *http.Request, path string, scope int64, guestPIC string) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	var id, revision int64
	if r.URL.Path == path {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			fail(http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
			return
		}
	} else {
		segment := strings.TrimPrefix(r.URL.Path, path+"/")
		if segment == "" || strings.ContainsRune(segment, '/') {
			fail(http.StatusNotFound, "Entri jurnal tidak ditemukan.")
			return
		}
		if id, _ = strconv.ParseInt(segment, 10, 64); id < 1 || strconv.FormatInt(id, 10) != segment {
			fail(http.StatusBadRequest, "ID jurnal tidak valid.")
			return
		}
		if r.Method != http.MethodPatch && r.Method != http.MethodDelete {
			w.Header().Set("Allow", "PATCH, DELETE")
			fail(http.StatusMethodNotAllowed, "Metode tidak diizinkan.")
			return
		}
		tags := r.Header.Values("If-Match")
		if len(tags) == 0 {
			fail(http.StatusPreconditionRequired, "Versi jurnal diperlukan. Muat ulang data.")
			return
		}
		if tag := tags[0]; len(tags) == 1 && len(tag) >= 3 && tag[0] == '"' && tag[len(tag)-1] == '"' {
			revision, _ = strconv.ParseInt(tag[1:len(tag)-1], 10, 64)
		}
		if revision < 1 || tags[0] != strconv.Quote(strconv.FormatInt(revision, 10)) {
			fail(http.StatusBadRequest, "Versi jurnal tidak valid.")
			return
		}
	}
	ctx := r.Context()
	var err error
	switch r.Method {
	case http.MethodGet:
		var entries []db.JournalEntry
		projectID, valid := scopedProjectFilter(r, false, scope)
		if !valid {
			fail(http.StatusBadRequest, "Nama Project tidak valid.")
			return
		}
		entries, err = database.ListFinanceJournal(ctx, projectID)
		if err == nil {
			WriteJSON(w, http.StatusOK, map[string]any{"entries": entries})
			return
		}
	case http.MethodPost, http.MethodPatch:
		fields, invalid, message := readJournalFields(w, r)
		if invalid != 0 {
			fail(invalid, message)
			return
		}
		if scope != 0 && fields.ProjectID != scope {
			fail(400, "Proyek tidak sesuai.")
			return
		}
		if scope != 0 {
			fields.ProjectID = scope
		}
		var entry db.JournalEntry
		status := http.StatusCreated
		if r.Method == http.MethodPost {
			entry, err = database.CreateFinanceJournalEntry(ctx, fields, guestPIC)
		} else {
			status = http.StatusOK
			entry, err = database.UpdateFinanceJournalEntry(ctx, id, revision, scope, fields)
		}
		if err == nil {
			WriteJSON(w, status, map[string]any{"entry": entry})
			return
		}
	case http.MethodDelete:
		err = database.DeleteFinanceJournalEntry(ctx, id, revision, scope)
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	switch {
	case errors.Is(err, db.ErrJournalProjectNotFound):
		fail(http.StatusNotFound, "Proyek jurnal tidak ditemukan.")
	case errors.Is(err, db.ErrDuplicateJournalUniqueID):
		fail(http.StatusConflict, "UniqueID jurnal sudah digunakan.")
	case errors.Is(err, db.ErrStaleJournalEntry):
		fail(http.StatusPreconditionFailed, "Entri jurnal sudah berubah. Muat ulang data.")
	case errors.Is(err, sql.ErrNoRows):
		fail(http.StatusNotFound, "Entri jurnal tidak ditemukan.")
	default:
		fail(http.StatusInternalServerError, "Gagal memproses jurnal.")
	}
}
