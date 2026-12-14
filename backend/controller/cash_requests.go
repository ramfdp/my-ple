package controller

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"io"
	"mime/multipart"
	"my-ple-backend/db"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const fileLimit = 2 << 20
const bodyLimit = fileLimit + (32 << 10)

var cashItems = map[string]bool{"ATK": true, "APD": true, "BBM": true, "DAPUR": true, "AIR, LISTRIK, INTERNET, TELEPON": true, "U. PIKET": true, "KONSUMSI RAPAT": true, "KEB. RT": true, "PERBAIKAN & PEMELIHARAAN KENDARAAN": true, "KEBERSIHAN": true, "LEMBUR": true, "LAIN-LAIN": true}
var amountPattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,2})?$`)
var cashExtensions = map[string]string{"application/pdf": "pdf", "image/png": "png", "image/jpeg": "jpg"}

// Fixed one-minute window per direct TCP peer. Forwarding headers aren't trusted;
// clients behind a reverse proxy deliberately share its quota. Fail closed at capacity.
type cashLimiter struct {
	mu     sync.Mutex
	until  time.Time
	counts map[string]int
}

func (l *cashLimiter) allow(addr string, now time.Time) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = "unknown"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.until) {
		l.until = now.Add(time.Minute)
		l.counts = make(map[string]int)
	}
	n := l.counts[host]
	if n >= 10 || n == 0 && len(l.counts) >= 4096 {
		return false
	}
	l.counts[host] = n + 1
	return true
}
func cashError(w http.ResponseWriter, status int) {
	WriteJSON(w, status, map[string]string{"error": http.StatusText(status)})
}
func PublicCashRequests(database *db.Database) http.Handler {
	limiter := new(cashLimiter)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			cashError(w, 405)
			return
		}
		if !limiter.allow(r.RemoteAddr, time.Now()) {
			w.Header().Set("Retry-After", "60")
			cashError(w, 429)
			return
		}
		createCashRequest(database, w, r, 0, "")
	})
}

func createCashRequest(database *db.Database, w http.ResponseWriter, r *http.Request, scope int64, guestPIC string) {
	if scope != 0 && guestPIC == "" {
		WriteJSON(w, 400, map[string]string{"error": missingGuestPIC})
		return
	}
	if r.ContentLength > bodyLimit {
		cashError(w, 413)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	m, err := r.MultipartReader()
	if err != nil || !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data;") {
		cashError(w, 400)
		return
	}
	c, data, typ, status := parseCash(m, false, guestPIC)
	if status != 0 {
		cashError(w, status)
		return
	}
	if _, err = io.Copy(io.Discard, r.Body); err != nil {
		cashError(w, cashReadStatus(err))
		return
	}
	if scope != 0 {
		if c.ProjectID != nil && *c.ProjectID != scope {
			cashError(w, 400)
			return
		}
		c.ProjectID = &scope
	}
	if err := database.CreateCashRequest(r.Context(), c, data, typ); err != nil {
		if db.IsCashRequestProjectConstraint(err) {
			cashError(w, http.StatusBadRequest)
			return
		}
		cashError(w, 500)
		return
	}
	WriteJSON(w, 201, map[string]string{"status": "received"})
}
func cashReadStatus(err error) int {
	var max *http.MaxBytesError
	if errors.As(err, &max) {
		return 413
	}
	return 400
}
func parseCash(m *multipart.Reader, editing bool, guestPIC string) (c db.CashRequest, data []byte, typ string, status int) {
	fields := map[string]string{}
	limits := map[string]int{"picId": 120, "projectId": 10, "description": 2000, "sequence": 10, "date": 10, "item": 100, "amount": 19, "attachment": fileLimit}
	if editing {
		limits["status"] = 8
		limits["decision_note"] = 2000
	}
	for {
		part, err := m.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return c, nil, "", cashReadStatus(err)
		}
		k := part.FormName()
		limit, ok := limits[k]
		if !ok {
			return c, nil, "", 400
		}
		delete(limits, k)
		raw, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
		if err != nil {
			return c, nil, "", cashReadStatus(err)
		}
		if len(raw) > limit {
			if k == "attachment" {
				return c, nil, "", 413
			}
			return c, nil, "", 400
		}
		if k == "attachment" {
			if part.FileName() == "" {
				return c, nil, "", 400
			}
			typ = http.DetectContentType(raw)
			switch typ {
			case "application/pdf":
				if !bytes.HasSuffix(bytes.TrimSpace(raw), []byte("%%EOF")) {
					return c, nil, "", 400
				}
			case "image/jpeg", "image/png":
				if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
					return c, nil, "", 400
				}
			default:
				return c, nil, "", 400
			}
			data = raw
			continue
		}
		if part.FileName() != "" || !utf8.Valid(raw) {
			return c, nil, "", 400
		}
		v := strings.TrimSpace(string(raw))
		if strings.IndexFunc(v, func(r rune) bool {
			return unicode.IsControl(r) && !((k == "description" || k == "decision_note") && (r == '\n' || r == '\r' || r == '\t'))
		}) >= 0 {
			return c, nil, "", 400
		}
		fields[k] = v
	}
	if value, present := fields["projectId"]; present {
		id, err := strconv.ParseUint(value, 10, 31)
		if err != nil || id == 0 {
			return c, nil, "", 400
		}
		projectID := int64(id)
		c.ProjectID = &projectID
	}
	if editing {
		c.Status = fields["status"]
		c.DecisionNote = fields["decision_note"]
		if c.Status != "pending" && c.Status != "approved" && c.Status != "rejected" {
			return c, nil, "", 400
		}
	}
	c.PICID = fields["picId"]
	if guestPIC != "" {
		c.PICID = guestPIC
	}
	c.Description = fields["description"]
	c.Item = fields["item"]
	c.Date = fields["date"]
	c.Amount = fields["amount"]
	date, err := time.Parse(time.DateOnly, c.Date)
	seq, se := strconv.ParseUint(fields["sequence"], 10, 31)
	if c.PICID == "" || err != nil || date.Year() == 0 || se != nil || seq == 0 || !cashItems[c.Item] || !amountPattern.MatchString(c.Amount) || strings.Trim(c.Amount, "0.") == "" {
		return c, nil, "", 400
	}
	c.Sequence = int(seq)
	return c, data, typ, 0
}
func FinanceCashRequests(database *db.Database, w http.ResponseWriter, r *http.Request, role string) {
	w.Header().Set("Cache-Control", "no-store")
	if !canUseFinance(role) {
		cashError(w, 403)
		return
	}
	if r.Method == http.MethodPut {
		updateCashRequest(database, w, r)
		return
	}
	serveCashRequests(database, w, r, "/finance/cash-requests", 0)
}

func serveCashRequests(database *db.Database, w http.ResponseWriter, r *http.Request, base string, scope int64) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		cashError(w, 405)
		return
	}
	path := base
	if r.URL.Path == path {
		projectID, valid := scopedProjectFilter(r, true, scope)
		if !valid {
			cashError(w, http.StatusBadRequest)
			return
		}
		var filter *int64
		if scope != 0 || r.URL.Query().Has("projectId") {
			filter = &projectID
		}
		rows, err := database.ListCashRequests(r.Context(), filter)
		if err != nil {
			cashError(w, 500)
			return
		}
		WriteJSON(w, 200, map[string]any{"requests": rows})
		return
	}
	idText, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, path+"/"), "/attachment")
	id, err := strconv.ParseUint(idText, 10, 63)
	if !ok || err != nil || id == 0 {
		cashError(w, 404)
		return
	}
	data, typ, err := database.CashAttachment(r.Context(), int64(id), scope)
	if errors.Is(err, sql.ErrNoRows) {
		cashError(w, 404)
		return
	}
	ext, ok := cashExtensions[typ]
	if err != nil || !ok {
		cashError(w, 500)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="lampiran.`+ext+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}
func updateCashRequest(database *db.Database, w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(strings.TrimPrefix(r.URL.Path, "/finance/cash-requests/"), 10, 63)
	if err != nil || id == 0 {
		cashError(w, 404)
		return
	}
	tags := r.Header.Values("If-Match")
	if len(tags) == 0 {
		cashError(w, 428)
		return
	}
	tag := tags[0]
	rev, err := strconv.ParseInt(strings.Trim(tag, `"`), 10, 31)
	if len(tags) != 1 || err != nil || rev <= 0 || tag != strconv.Quote(strconv.FormatInt(rev, 10)) {
		cashError(w, 400)
		return
	}
	if r.ContentLength > bodyLimit {
		cashError(w, 413)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	m, err := r.MultipartReader()
	if err != nil || !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data;") {
		cashError(w, 400)
		return
	}
	c, data, typ, status := parseCash(m, true, "")
	if status != 0 {
		cashError(w, status)
		return
	}
	if _, err = io.Copy(io.Discard, r.Body); err != nil {
		cashError(w, cashReadStatus(err))
		return
	}
	err = database.DecideCashRequest(r.Context(), int64(id), rev, c, data, typ)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		cashError(w, 404)
	case errors.Is(err, db.ErrCashConflict):
		cashError(w, 409)
	case err != nil:
		cashError(w, 500)
	default:
		WriteJSON(w, 200, map[string]any{"status": c.Status, "revision": rev + 1})
	}
}
