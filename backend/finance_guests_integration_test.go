package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"my-ple-backend/controller"
	"my-ple-backend/middleware"
)

func TestPostgresFinanceGuestAccess(t *testing.T) {
	conn, database, app, staffToken, uid := inventoryTestSetup(t)
	var lastToken string
	deliveries := 0
	smtpDown := false
	routes := controller.FinanceGuestRoutes(database, inventoryOrigin, true, func(ctx context.Context, to, name, link string) error {
		deliveries++
		if smtpDown {
			return errors.New("SMTP unavailable")
		}
		u, err := url.Parse(link)
		if err != nil || u.Fragment == "" || !strings.HasSuffix(u.Path, "/masuk") || to != "external@example.org" || name == "" {
			t.Fatalf("invalid invitation")
		}
		lastToken = u.Fragment
		return nil
	}, func(context.Context, int64) {})
	call := func(h http.Handler, method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Content-Type", "application/json")
		return inventoryTestCall(t, h, r, want)
	}
	newProject := func() (int64, string, string) {
		p, err := database.CreateFinanceProject(context.Background(), "Finance guest test", "", "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			conn.Exec("DELETE FROM finance_project_entries WHERE project_id=$1", p.ID)
			conn.Exec("DELETE FROM finance_projects WHERE id=$1", p.ID)
		})
		return p.ID, fmt.Sprintf("/finance/projects/%d/guests", p.ID), fmt.Sprintf("/guest/projects/%d", p.ID)
	}
	id, admin, guest := newProject()
	idB, adminB, guestB := newProject()
	staff := &http.Cookie{Name: middleware.SessionCookie, Value: staffToken}
	server := httptest.NewServer(app)
	defer server.Close()
	socket, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws/notifications", http.Header{"Origin": {inventoryOrigin}, "Cookie": {staff.String()}})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	const invite = `{"email":" External@Example.org ","pic_code":"007"}`
	const body = `{"email":" External@Example.org "}`
	accept := func(path, token string, want int) *httptest.ResponseRecorder {
		return call(app, "POST", path+"/accept", fmt.Sprintf(`{"token":%q}`, token), nil, want)
	}
	call(app, "POST", admin, body, nil, 401)
	call(routes, "POST", guest+"/request-link", body, nil, 204)
	if deliveries != 0 {
		t.Fatal("uninvited email received link")
	}
	t.Run("existing guest credentials survive migration", func(t *testing.T) {
		_, legacyAdmin, legacy := newProject()
		legacyID := strings.TrimPrefix(legacy, "/guest/projects/")
		_, err := conn.Exec(`INSERT INTO finance_project_guests
			(project_id,email,link_hash,link_expires,session_hash,session_expires)
			VALUES ($1,'legacy@example.org',$2,now()+interval '1 minute',$3,now()+interval '1 minute')`,
			legacyID, middleware.HashToken("legacy-link"), middleware.HashToken("legacy-session"))
		if err != nil {
			t.Fatal(err)
		}
		if err := database.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
		oldCookie := &http.Cookie{Name: "myhis_guest_" + legacyID, Value: "legacy-session"}
		if got := call(app, "GET", legacy, "", oldCookie, 200).Body.String(); !strings.Contains(got, `"guest_name":"legacy@example.org"`) {
			t.Fatal(got)
		}
		for _, path := range []string{"/entries", "/cash-requests"} {
			fields := [][2]string{{"picId", "123"}, {"date", "2026-10-01"}, {"sequence", "1"}, {"amount", "10"}, {"item", "ATK"}}
			if path == "/entries" {
				fields = append(fields, [2]string{"source", "pengeluaran"}, [2]string{"kind", "out"}, [2]string{"description", "legacy"})
			}
			req := financeEntryRequest(t, "POST", legacy+path, fields, []byte("%PDF-1.7\n%%EOF"))
			req.AddCookie(oldCookie)
			if got := inventoryTestCall(t, app, req, 400).Body.String(); !strings.Contains(got, "Kode PIC tamu") {
				t.Fatal(got)
			}
		}
		accept(legacy, "legacy-link", 204)
		accept(legacy, "legacy-link", 204)
		call(app, "DELETE", legacyAdmin, `{"email":"legacy@example.org"}`, staff, 204)
		call(app, "GET", legacy, "", oldCookie, 401)
		accept(legacy, "legacy-link", 401)
	})
	call(routes, "POST", admin, body, staff, 400)
	for _, bad := range []string{`"12a"`, `12`, `" 12"`, `null`, `""`, `"１２"`} {
		call(routes, "POST", admin, `{"email":"external@example.org","pic_code":`+bad+`}`, staff, 400)
	}
	smtpDown = true
	call(routes, "POST", admin, invite, staff, 502)
	smtpDown = false
	call(routes, "POST", admin, invite, staff, 200)
	firstLink := lastToken
	call(routes, "POST", admin, invite, staff, 200)
	if _, err := conn.Exec("UPDATE finance_project_guests SET last_sent=now()-interval '2 minutes' WHERE project_id=$1", id); err != nil {
		t.Fatal(err)
	}
	before := deliveries
	call(routes, "POST", guest+"/request-link", body, nil, 204)
	call(routes, "POST", guest+"/request-link", body, nil, 204)
	if deliveries != before+1 {
		t.Fatal("renewal or cooldown failed")
	}
	accept(guestB, lastToken, 401)
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			r := httptest.NewRequest("POST", guest+"/accept", strings.NewReader(fmt.Sprintf(`{"token":%q}`, lastToken)))
			w := httptest.NewRecorder()
			app.ServeHTTP(w, r)
			results <- w
		}()
	}
	var sessions []*http.Cookie
	for range 2 {
		w := <-results
		if w.Code != 204 {
			t.Fatalf("reuse link: %d", w.Code)
		}
		cookie := w.Result().Cookies()[0]
		if !cookie.HttpOnly || cookie.MaxAge != 0 || !cookie.Expires.IsZero() {
			t.Fatal("expected an HttpOnly session cookie")
		}
		sessions = append(sessions, cookie)
	}
	c := sessions[0]
	if got := call(app, "GET", guest, "", c, 200).Body.String(); !strings.Contains(got, `"pic_code":"007"`) {
		t.Errorf("guest session missing invitation PIC: %s", got)
	}
	call(app, "GET", guest, "", sessions[1], 200)
	call(app, "POST", guest+"/logout", "", sessions[1], 204)
	call(app, "GET", guest, "", sessions[1], 401)
	call(app, "GET", guest, "", c, 200)
	otherDevice := accept(guest, firstLink, 204).Result().Cookies()[0]
	var event struct{ Event, EntityID string }
	socket.SetReadDeadline(time.Now().Add(3 * time.Second))
	for event.EntityID != fmt.Sprint(id) {
		if err := socket.ReadJSON(&event); err != nil {
			t.Fatal(err)
		}
	}
	if event.Event != "finance-guests.changed" {
		t.Fatalf("guest acceptance WebSocket event: %+v", event)
	}
	list := call(app, "GET", admin, "", staff, 200).Body.String()
	if !strings.Contains(list, `"guest_name":"007_Finance guest test_1"`) || strings.Count(list, "external@example.org") != 1 || !strings.Contains(list, `"accepted":true`) {
		t.Fatal(list)
	}
	call(app, "GET", guest, "", c, 200)
	call(app, "GET", guestB, "", c, 401)
	for _, path := range []string{
		"/auth/me", "/finance/projects", "/finance/journal", "/finance/inventory",
		"/finance/cash-expenses", "/finance/cash-requests", "/reports", "/ws/notifications",
	} {
		call(app, "GET", path, "", c, 401)
	}
	// Changing the cookie name to match another project must not transfer the grant.
	forged := *c
	forged.Name = "myhis_guest_" + strings.TrimPrefix(guestB, "/guest/projects/")
	call(app, "GET", guestB+"/entries", "", &forged, 401)
	call(app, "POST", guestB+"/entries", "{}", &forged, 401)
	call(app, "DELETE", strings.TrimSuffix(admin, "/guests"), "", c, 401)
	call(app, "POST", admin, body, c, 401)
	call(routes, "POST", adminB, invite, staff, 200)
	cookieB := accept(guestB, lastToken, 204).Result().Cookies()[0]
	t.Run("posted request details stay with the project ledger", func(t *testing.T) {
		var rid int64
		if err := conn.QueryRow(`INSERT INTO cash_requests(project_id,pic_id,requested_date,sequence,item,description,amount,attachment_type,status,decision_note)
			VALUES($1,'001','2020-02-29',1,'ATK','request details',12.30,'','approved','verified') RETURNING id`, id).Scan(&rid); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			conn.Exec(`DELETE FROM finance_project_entries WHERE cash_request_id=$1`, rid)
			conn.Exec(`DELETE FROM cash_requests WHERE id=$1`, rid)
		})
		if _, err := conn.Exec(`INSERT INTO finance_project_entries(project_id,kind,pic_id,entry_date,sequence,item,description,amount,cash_request_id)
			VALUES($1,'in','ledger PIC','2020-03-01',1,'','ledger memo',12.30,$2)`, id, rid); err != nil {
			t.Fatal(err)
		}
		check := func(path string, cookie *http.Cookie, linked bool) {
			t.Helper()
			w := call(app, "GET", path+"/entries", "", cookie, 200)
			var body struct{ Entries []map[string]json.RawMessage }
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body.Entries) != 1 {
				t.Fatal(w.Body.String())
			}
			row := body.Entries[0]
			if string(row["amount"]) != `"12.30"` {
				t.Fatal(w.Body.String())
			}
			raw, ok := row["approved_request"]
			if ok != linked {
				t.Fatalf("approved_request present=%v, want %v: %s", ok, linked, w.Body.String())
			}
			if !linked {
				return
			}
			var details map[string]any
			want := map[string]any{"id": float64(rid), "pic_id": "001", "date": "2020-02-29", "item": "ATK", "amount": "12.30", "description": "request details", "decision_note": "verified"}
			if err := json.Unmarshal(raw, &details); err != nil || !reflect.DeepEqual(details, want) {
				t.Fatal(string(raw))
			}
		}
		check(guest, c, true)
		check(strings.TrimSuffix(admin, "/guests"), staff, true)
		// The legacy foreign key permits a mismatched project: do not expose its request.
		if _, err := conn.Exec(`UPDATE cash_requests SET project_id=$1 WHERE id=$2`, idB, rid); err != nil {
			t.Fatal(err)
		}
		check(guest, c, false)
		check(strings.TrimSuffix(admin, "/guests"), staff, false)
		if got := strings.TrimSpace(call(app, "GET", guestB+"/entries", "", cookieB, 200).Body.String()); got != `{"entries":[]}` {
			t.Fatal(got)
		}
	})
	features := []string{"/inventory", "/journal", "/cash-expenses", "/cash-requests"}
	for _, feature := range features {
		call(app, "GET", guest+feature, "", c, 200)
		call(app, "GET", guest+feature+"?projectId="+fmt.Sprint(idB), "", c, 400)
		call(app, "GET", guestB+feature, "", c, 401)
	}
	mutate := func(r *http.Request, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r.AddCookie(cookie)
		return inventoryTestCall(t, app, r, want)
	}
	readID := func(w *httptest.ResponseRecorder, field string) int64 {
		t.Helper()
		var data map[string]struct{ ID int64 }
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || data[field].ID <= 0 {
			t.Fatal(w.Body.String())
		}
		return data[field].ID
	}
	journalBody := func(project int64) string {
		return fmt.Sprintf(`{"uniqueId":"guest-%d","projectId":%d,"date":"2026-10-01","category":"TEAM","subCategory":"A","amount":"12.50","description":"guest journal"}`, id, project)
	}
	call(app, "POST", guest+"/journal", journalBody(idB), c, 400)
	checkPIC := func(path string) {
		t.Helper()
		if got := call(app, "GET", guest+path, "", c, 200).Body.String(); !strings.Contains(got, `"picId":"007"`) {
			t.Errorf("%s missing guest PIC: %s", path, got)
		}
	}
	jid := readID(call(app, "POST", guest+"/journal", journalBody(id), c, 201), "entry")
	checkPIC("/journal")
	setPIC := func(pic any) {
		t.Helper()
		if _, err := conn.Exec("UPDATE finance_project_guests SET pic_code=$1 WHERE project_id=$2", pic, id); err != nil {
			t.Fatal(err)
		}
	}
	setPIC("008")
	jpath := fmt.Sprintf("/journal/%d", jid)
	mutate(journalTestRequest("PATCH", guestB+jpath, journalBody(idB), "", inventoryOrigin, `"1"`), cookieB, 404)
	mutate(journalTestRequest("DELETE", guestB+jpath, "", "", inventoryOrigin, `"1"`), cookieB, 404)
	mutate(journalTestRequest("PATCH", guest+jpath, journalBody(idB), "", inventoryOrigin, `"1"`), c, 400)
	mutate(journalTestRequest("PATCH", guest+jpath, journalBody(id), "", inventoryOrigin, `"1"`), c, 200)
	checkPIC("/journal")
	mutate(journalTestRequest("DELETE", guest+jpath, "", "", inventoryOrigin, `"2"`), c, 204)

	setPIC("007")
	inventory := inventoryTestFields()
	photo := inventoryTestPNG(t, 640, 480)
	inventory["projectId"] = fmt.Sprint(idB)
	mutate(inventoryTestRequest(t, "POST", guest+"/inventory", inventory, photo, "", inventoryOrigin, ""), c, 400)
	inventory["projectId"] = fmt.Sprint(id)
	inventory["picId"] = "999"
	iid := readID(mutate(inventoryTestRequest(t, "POST", guest+"/inventory", inventory, photo, "", inventoryOrigin, ""), c, 201), "item")
	checkPIC("/inventory")
	setPIC("008")
	ipath := fmt.Sprintf("/inventory/%d", iid)
	delete(inventory, "projectId")
	call(app, "GET", guestB+ipath+"/photo", "", cookieB, 404)
	call(app, "GET", guest+ipath+"/photo", "", c, 200)
	call(app, "GET", guestB+ipath+"/photo?thumbnail=1", "", cookieB, 404)
	thumb := call(app, "GET", guest+ipath+"/photo?thumbnail=1", "", c, 200)
	if cfg, err := png.DecodeConfig(thumb.Body); err != nil || cfg.Width != 104 || cfg.Height != 78 {
		t.Fatalf("unexpected thumbnail: %+v, %v", cfg, err)
	}
	if _, err := conn.Exec("UPDATE finance_inventory SET thumbnail=NULL WHERE id=$1", iid); err != nil {
		t.Fatal(err)
	}
	call(app, "GET", guest+ipath+"/photo?thumbnail=1", "", c, 200)
	var size int
	if err := conn.QueryRow("SELECT octet_length(thumbnail) FROM finance_inventory WHERE id=$1", iid).Scan(&size); err != nil || size == 0 {
		t.Fatalf("missing cached thumbnail: %v", err)
	}
	mutate(inventoryTestRequest(t, "PATCH", guestB+ipath, inventory, nil, "", inventoryOrigin, `"1"`), cookieB, 404)
	mutate(inventoryTestRequest(t, "DELETE", guestB+ipath, nil, nil, "", inventoryOrigin, `"1"`), cookieB, 404)
	mutate(inventoryTestRequest(t, "PATCH", guest+ipath, inventory, nil, "", inventoryOrigin, `"1"`), c, 200)
	checkPIC("/inventory")
	mutate(inventoryTestRequest(t, "DELETE", guest+ipath, nil, nil, "", inventoryOrigin, `"2"`), c, 204)
	setPIC(nil)
	for _, path := range []string{"/journal", "/inventory"} {
		if got := call(app, "POST", guest+path, "", c, 400).Body.String(); !strings.Contains(got, "Kode PIC tamu") {
			t.Errorf("%s expected missing PIC error: %s", path, got)
		}
	}
	setPIC("007")

	request := [][2]string{{"picId", "Guest"}, {"sequence", "1"}, {"date", "2026-10-01"}, {"item", "ATK"}, {"amount", "12"}}
	attachment := []byte("%PDF-1.7\n%%EOF")
	mutate(financeEntryRequest(t, "POST", guest+"/cash-requests", append(request, [2]string{"projectId", fmt.Sprint(idB)}), attachment), c, 400)
	mutate(financeEntryRequest(t, "POST", guest+"/cash-requests", request, attachment), c, 201)
	t.Cleanup(func() { conn.Exec("DELETE FROM cash_requests WHERE project_id=$1", id) })
	var rid int64
	if err := conn.QueryRow("SELECT id FROM cash_requests WHERE project_id=$1", id).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if got := call(app, "GET", guest+"/cash-requests", "", c, 200).Body.String(); !strings.Contains(got, `"picId":"007"`) {
		t.Errorf("wrong cash request PIC: %s", got)
	}
	mutate(financeEntryRequest(t, "POST", guest+"/cash-requests", request[1:], attachment), c, 201)
	apath := fmt.Sprintf("/cash-requests/%d/attachment", rid)
	call(app, "GET", guest+apath, "", c, 200)
	call(app, "GET", guestB+apath, "", cookieB, 404)
	if strings.Contains(call(app, "GET", guestB+"/cash-requests", "", cookieB, 200).Body.String(), `"picId":"007"`) {
		t.Fatal("foreign cash request")
	}
	proof := []byte("%PDF-1.7\n%%EOF\n")
	fields := [][2]string{{"kind", "out"}, {"source", "keluar"}, {"amount", "100"}, {"description", "Biaya"}, {"date", "2026-10-01"}, {"sequence", "1"}}
	entryCall := func(method, path string, proof []byte, revision string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := financeEntryRequest(t, method, path, fields, proof)
		r.AddCookie(c)
		if revision != "" {
			r.Header.Set("If-Match", revision)
		}
		return inventoryTestCall(t, app, r, want)
	}
	for _, kind := range []string{"in", "out"} {
		expense := append([][2]string(nil), fields...)
		expense[0][1], expense[1][1] = kind, "pengeluaran"
		if kind == "out" {
			expense = append(expense, [2]string{"item", "ATK"}, [2]string{"picId", "other"})
		}
		got := mutate(financeEntryRequest(t, "POST", guest+"/entries", expense, proof), c, 201).Body.String()
		if !strings.Contains(got, `"picId":"007"`) {
			t.Errorf("wrong expense PIC: %s", got)
		}
	}
	const export = "/entries/export-proofs?range="
	for _, value := range []string{"", "0", "14-1", "1-", "abc", "2147483648", "1&range=2"} {
		call(app, "GET", guest+export+value, "", c, 400)
	}
	call(app, "GET", guest+export+"2-14", "", c, 404)
	call(app, "GET", guestB+export+"1", "", c, 401)
	call(app, "GET", guestB+export+"1", "", cookieB, 404)
	access := map[string]*http.Cookie{guest: c, strings.TrimSuffix(admin, "/guests"): staff}
	for base, cookie := range access {
		single := call(app, "GET", base+export+"001", "", cookie, 200)
		if single.Header().Get("Content-Disposition") != `attachment; filename="001-01102026.pdf"` || !bytes.Equal(single.Body.Bytes(), proof) {
			t.Fatal("incorrect single proof", single.Header())
		}
	}
	second := []byte("%PDF-1.7\nsecond\n%%EOF\n")
	w := entryCall("POST", guest+"/entries", second, "", 201)
	for base, cookie := range access {
		for _, value := range []string{"1", "1-14"} {
			result := call(app, "GET", base+export+value, "", cookie, 200)
			names := []string{"001-01102026.pdf", "001-01102026-02.pdf"}
			content := [][]byte{proof, second}
			if value == "1-14" {
				names = append(names, "nomor-kosong.txt")
				content = append(content, []byte("2-14\n"))
				if result.Header().Get("Content-Disposition") != `attachment; filename="Bukti-Kas-Keluar-001-014.zip"` {
					t.Fatal(result.Header())
				}
			}
			z, err := zip.NewReader(bytes.NewReader(result.Body.Bytes()), int64(result.Body.Len()))
			if err != nil || len(z.File) != len(names) {
				t.Fatalf("unexpected ZIP for %s: %v", value, err)
			}
			for i, file := range z.File {
				body, err := file.Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(body)
				body.Close()
				if err != nil || file.Name != names[i] || !bytes.Equal(data, content[i]) {
					t.Fatalf("unexpected proof %s: %v", file.Name, err)
				}
			}
		}
	}
	var data struct{ Entry struct{ ID int64 } }
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || data.Entry.ID == 0 {
		t.Fatal(w.Body.String())
	}
	entry := fmt.Sprintf("/entries/%d", data.Entry.ID)
	call(app, "GET", guest+"/entries", "", c, 200)
	if got := call(app, "GET", guest+entry+"/attachment", "", c, 200).Body.String(); got != string(second) {
		t.Fatal("wrong attachment")
	}
	call(app, "GET", guestB+entry+"/attachment", "", cookieB, 404)
	fields = append(fields, [2]string{"item", "ATK"})
	entryCall("PATCH", guest+entry, nil, `"1"`, 200)
	entryCall("DELETE", guest+entry, nil, `"1"`, 412)
	entryCall("DELETE", guest+entry, nil, `"2"`, 204)
	call(routes, "POST", admin, invite, staff, 200)
	call(app, "DELETE", admin, body, staff, 204)
	call(app, "GET", guest+"/entries", "", c, 401)
	call(app, "GET", guest+export+"1", "", c, 401)
	for _, feature := range features {
		call(app, "GET", guest+feature, "", c, 401)
		call(app, "GET", guestB+feature, "", cookieB, 200)
	}
	accept(guest, lastToken, 401)
	call(app, "GET", guestB, "", cookieB, 200)
	call(app, "GET", guest, "", otherDevice, 401)
	accept(guest, firstLink, 401)
	if got := call(routes, "POST", admin, invite, staff, 200).Body.String(); !strings.Contains(got, `"guest_name":"007_Finance guest test_2"`) {
		t.Fatal(got)
	}
	accept(guest, firstLink, 401)
	call(app, "GET", guest, "", c, 401)
	accept(guest, lastToken, 204)
	call(routes, "POST", adminB, invite, staff, 200)
	cookieB = accept(guestB, lastToken, 204).Result().Cookies()[0]
	call(app, "POST", guestB+"/logout", "", cookieB, 204)
	call(app, "GET", guestB, "", cookieB, 401)
	if _, err := conn.Exec("UPDATE users SET role_id=(SELECT id FROM roles WHERE name='HR') WHERE id=$1", uid); err != nil {
		t.Fatal(err)
	}
	call(app, "GET", adminB, "", staff, 403)
}
func TestPostgresConcurrentGuestNames(t *testing.T) {
	conn, database, _, _, _ := inventoryTestSetup(t)
	ctx := context.Background()
	p, err := database.CreateFinanceProject(ctx, "Guest concurrency", "", "003")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Exec("DELETE FROM finance_projects WHERE id=$1", p.ID) })
	type result struct {
		email, name string
		err         error
	}
	results := make(chan result, 12)
	start := make(chan struct{})
	for i := range 12 {
		go func() {
			<-start
			email := fmt.Sprintf("guest%d@example.org", i%6)
			_, name, err := database.IssueFinanceGuestLink(ctx, p.ID, email, fmt.Sprintf("guest-%d-%d", p.ID, i), "002", true)
			results <- result{email, name, err}
		}()
	}
	close(start)
	byEmail := map[string]string{}
	names := map[string]bool{}
	for range 12 {
		res := <-results
		if res.err != nil {
			t.Error(res.err)
			continue
		}
		if n, ok := byEmail[res.email]; ok && n != res.name {
			t.Errorf("reinvite changed %q to %q", n, res.name)
		}
		byEmail[res.email] = res.name
		names[res.name] = true
	}
	for i := 1; i <= 6; i++ {
		name := fmt.Sprintf("002_003/Guest concurrency_%d", i)
		if !names[name] {
			t.Errorf("missing %q in %v", name, names)
		}
	}
	if _, err := database.UpdateFinanceProject(ctx, p.ID, "Renamed", nil, nil); err != nil {
		t.Fatal(err)
	}
	_, name, err := database.IssueFinanceGuestLink(ctx, p.ID, "guest0@example.org", fmt.Sprintf("retry-%d", p.ID), "99", true)
	if err != nil || name != byEmail["guest0@example.org"] {
		t.Fatalf("renamed on retry: %q, %v", name, err)
	}
}
