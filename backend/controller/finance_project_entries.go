package controller

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"io"
	"mime"
	"my-ple-backend/db"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func readFinanceProjectEntry(w http.ResponseWriter, r *http.Request, guestPIC *string) (entry db.FinanceProjectEntry, source string, data []byte, typ string, status int, message string) {
	if r.ContentLength > bodyLimit {
		return entry, "", nil, "", 413, "Lampiran terlalu besar."
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	m, err := r.MultipartReader()
	invalid := "Formulir transaksi tidak valid."
	if err != nil || media != "multipart/form-data" {
		return entry, "", nil, "", 400, invalid
	}
	limits := map[string]int{"kind": 7, "source": len("pengeluaran"), "picId": 120, "date": 10, "sequence": 10,
		"item": 100, "description": 2000, "amount": 19, "attachment": fileLimit}
	fields := map[string]string{}
	for {
		part, err := m.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return entry, "", nil, "", cashReadStatus(err), invalid
		}
		k := part.FormName()
		limit, ok := limits[k]
		if !ok || len(part.Header.Values("Content-Disposition")) != 1 || part.Header.Get("Content-Transfer-Encoding") != "" {
			return entry, "", nil, "", 400, invalid
		}
		delete(limits, k)
		raw, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
		if err != nil {
			return entry, "", nil, "", cashReadStatus(err), invalid
		}
		if k == "attachment" {
			if len(raw) > limit {
				return entry, "", nil, "", 413, "Lampiran terlalu besar."
			}
			typ = http.DetectContentType(raw)
			if part.FileName() == "" || !validFinanceProof(raw, typ) {
				return entry, "", nil, "", 400, "Lampiran harus berupa PDF, JPEG, atau PNG."
			}
			data = raw
			continue
		}
		_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		_, isFile := params["filename"]
		if isFile || len(raw) > limit || !utf8.Valid(raw) || strings.IndexFunc(string(raw), func(r rune) bool {
			return unicode.IsControl(r) && !(k == "description" && (r == '\n' || r == '\r' || r == '\t'))
		}) >= 0 {
			return entry, "", nil, "", 400, invalid
		}
		value := string(raw)
		if k == "picId" || k == "item" || k == "description" {
			value = strings.TrimSpace(value)
		}
		fields[k] = value
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return entry, "", nil, "", cashReadStatus(err), invalid
	}
	entry.Kind = fields["kind"]
	entry.PICID = fields["picId"]
	entry.Date = fields["date"]
	entry.Item = fields["item"]
	entry.Description = fields["description"]
	entry.Amount = fields["amount"]
	source = fields["source"]
	date, dateErr := time.Parse(time.DateOnly, entry.Date)
	sequence, seqErr := strconv.ParseUint(fields["sequence"], 10, 31)
	if dateErr != nil || date.Year() == 0 || seqErr != nil || sequence == 0 || !amountPattern.MatchString(entry.Amount) || strings.Trim(entry.Amount, "0.") == "" {
		return entry, "", nil, "", 400, "Tanggal, urutan, atau nominal tidak valid."
	}
	entry.Sequence = int(sequence)
	kind := entry.Kind
	if !((source == "rekap" && kind == "request") || (source == "keluar" && kind == "out") ||
		((source == "akumulasi" || source == "masuk" || source == "pengeluaran") && (kind == "in" || kind == "out"))) {
		return entry, "", nil, "", 400, "Jenis atau sumber transaksi tidak valid."
	}
	creating := r.Method == http.MethodPost
	if creating && guestPIC != nil {
		if *guestPIC == "" {
			return entry, "", nil, "", 400, missingGuestPIC
		}
		entry.PICID = *guestPIC
	}
	if (source == "rekap" || source == "akumulasi" || source == "pengeluaran") && entry.PICID == "" {
		return entry, "", nil, "", 400, "PIC ID wajib diisi."
	}
	if creating && guestPIC == nil && (source == "keluar" || source == "masuk") && entry.PICID != "" {
		return entry, "", nil, "", 400, "PIC ID hanya dapat diisi dari Akumulasi atau Rekap."
	}
	if (kind == "request" || kind == "out" && (source != "keluar" || !creating)) && entry.Item == "" {
		return entry, "", nil, "", 400, "Item wajib diisi."
	}
	if entry.Item != "" && (!cashItems[entry.Item] || kind == "in") {
		return entry, "", nil, "", 400, "Item tidak valid untuk jenis transaksi ini."
	}
	if kind != "request" && (entry.Description == "" || creating && data == nil) {
		return entry, "", nil, "", 400, "Keterangan dan bukti transaksi wajib diisi."
	}
	return entry, source, data, typ, 0, ""
}

func validFinanceProof(data []byte, typ string) bool {
	switch typ {
	case "application/pdf":
		return bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
	case "image/jpeg", "image/png":
		_, _, err := image.DecodeConfig(bytes.NewReader(data))
		return err == nil
	default:
		return false
	}
}

func financeAttachmentName(typ string) string {
	if ext, ok := cashExtensions[typ]; ok {
		return "lampiran." + ext
	}
	return ""
}

func FinanceCashExpenses(database *db.Database, w http.ResponseWriter, r *http.Request, role string) {
	w.Header().Set("Cache-Control", "no-store")
	if !canUseFinance(role) {
		WriteJSON(w, http.StatusForbidden, map[string]string{"error": "Akses ditolak."})
		return
	}
	serveCashExpenses(database, w, r, 0)
}

func serveCashExpenses(database *db.Database, w http.ResponseWriter, r *http.Request, scope int64) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		WriteJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Metode tidak diizinkan."})
		return
	}
	projectID, valid := scopedProjectFilter(r, false, scope)
	if !valid {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Nama Project tidak valid."})
		return
	}
	rows, err := database.ListFinanceCashExpenses(r.Context(), projectID)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memproses transaksi."})
		return
	}
	type cashExpense struct {
		db.FinanceCashExpense
		AttachmentName string `json:"attachmentName,omitempty"`
	}
	entries := make([]cashExpense, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, cashExpense{row, financeAttachmentName(row.AttachmentType)})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func FinanceProjectEntries(database *db.Database, w http.ResponseWriter, r *http.Request, role, project, path string) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	w.Header().Set("Cache-Control", "no-store")
	if !canUseFinance(role) {
		fail(403, "Akses ditolak.")
		return
	}
	serveFinanceProjectEntries(database, w, r, project, path, nil)
}

func serveFinanceProjectEntries(database *db.Database, w http.ResponseWriter, r *http.Request, project, path string, guestPIC *string) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	projectID, err := strconv.ParseUint(project, 10, 31)
	if err != nil || projectID == 0 {
		fail(400, "ID proyek tidak valid.")
		return
	}
	if path == "entries/export-proofs" {
		exportFinanceProofs(database, w, r, int64(projectID))
		return
	}
	var entryID uint64
	var allow []string
	if path == "entries" {
		allow = []string{http.MethodGet, http.MethodPost}
	} else {
		id, subpath, hasSubpath := strings.Cut(strings.TrimPrefix(path, "entries/"), "/")
		if id == "" || hasSubpath && subpath != "attachment" {
			fail(404, "Transaksi tidak ditemukan.")
			return
		}
		entryID, err = strconv.ParseUint(id, 10, 31)
		if err != nil || entryID == 0 {
			fail(400, "ID transaksi tidak valid.")
			return
		}
		allow = []string{http.MethodPatch, http.MethodDelete}
		if hasSubpath {
			allow = []string{http.MethodGet}
		}
	}
	if !slices.Contains(allow, r.Method) {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		fail(405, "Metode tidak diizinkan.")
		return
	}
	var expectedRevision int64
	if r.Method == http.MethodPatch || r.Method == http.MethodDelete {
		tags := r.Header.Values("If-Match")
		if len(tags) == 0 {
			fail(http.StatusPreconditionRequired, "Versi transaksi diperlukan. Muat ulang data.")
			return
		}
		var parseErr error
		if tag := tags[0]; len(tags) == 1 && len(tag) >= 3 && tag[0] == '"' && tag[len(tag)-1] == '"' {
			expectedRevision, parseErr = strconv.ParseInt(tag[1:len(tag)-1], 10, 31)
		}
		if parseErr != nil || expectedRevision <= 0 || tags[0] != strconv.Quote(strconv.FormatInt(expectedRevision, 10)) {
			fail(400, "Versi transaksi tidak valid.")
			return
		}
	}

	ctx := r.Context()
	status := http.StatusOK
	var response map[string]any
	switch r.Method {
	case http.MethodGet:
		if entryID == 0 {
			var entries []db.FinanceProjectEntry
			entries, err = database.ListFinanceProjectEntries(ctx, int64(projectID))
			response = map[string]any{"entries": entries}
		} else {
			var data []byte
			var typ string
			data, typ, err = database.FinanceProjectEntryAttachment(ctx, int64(projectID), int64(entryID))
			if err == nil {
				filename := financeAttachmentName(typ)
				if filename == "" {
					fail(500, "Gagal memuat lampiran.")
					return
				}
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Write(data)
				return
			}
		}
	case http.MethodPost, http.MethodPatch:
		entry, source, data, typ, invalidStatus, message := readFinanceProjectEntry(w, r, guestPIC)
		if invalidStatus != 0 {
			fail(invalidStatus, message)
			return
		}
		if entryID == 0 {
			entry, err = database.CreateFinanceProjectEntry(ctx, int64(projectID), entry, data, typ)
			status = http.StatusCreated
		} else {
			entry, err = database.UpdateFinanceProjectEntry(ctx, int64(projectID), int64(entryID), expectedRevision, entry, source, data, typ)
		}
		response = map[string]any{"entry": entry}
	case http.MethodDelete:
		err = database.DeleteFinanceProjectEntry(ctx, int64(projectID), int64(entryID), expectedRevision)
		status = http.StatusNoContent
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if entryID == 0 {
			fail(404, "Proyek tidak ditemukan.")
		} else {
			fail(404, "Transaksi atau lampiran tidak ditemukan.")
		}
	case errors.Is(err, db.ErrInvalidFinanceEntryEdit):
		fail(400, "Perubahan transaksi tidak valid.")
	case errors.Is(err, db.ErrStaleFinanceEntry):
		fail(http.StatusPreconditionFailed, "Transaksi berubah. Muat ulang data.")
	case err != nil:
		fail(500, "Gagal memproses transaksi.")
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		WriteJSON(w, status, response)
	}
}
