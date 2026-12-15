package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"my-ple-backend/db"
	"my-ple-backend/middleware"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const inventoryPath = "/finance/inventory"
const inventoryOrigin = "https://app.example.invalid"

type inventoryTestItem struct {
	ID, Revision, ProjectID                                       int64
	ProjectName, PICID, Name, Category, SerialNumber, Description string
	Quantity                                                      int
}

func inventoryTestSetup(t *testing.T) (*sql.DB, *db.Database, http.Handler, string, string) {
	t.Helper()
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FINANCE_TEST_DATABASE_URL to a disposable database")
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	database := db.NewDatabase(conn)
	ctx := context.Background()
	for range 2 {
		if err := database.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var uid string
	err = conn.QueryRow(`INSERT INTO users (id,name,email,username,role_id,password_hash)
 SELECT u.id,'Inventory test',u.id::text || '@example.invalid',u.id::text,roles.id,'unused'
 FROM (SELECT gen_random_uuid()) AS u(id), roles WHERE roles.name='Finance' RETURNING id`).Scan(&uid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Exec(`DELETE FROM users WHERE id=$1`, uid) })
	token, hash, err := middleware.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := database.CreateSession(ctx, uid, hash, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return conn, database, newHandler(database, inventoryOrigin), token, uid
}

func inventoryTestRequest(t *testing.T, method, path string, fields map[string]string, photo []byte, token, origin, revision string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	var contentType string
	if fields != nil || photo != nil {
		multipartBody := multipart.NewWriter(&body)
		for k, v := range fields {
			if err := multipartBody.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
		if photo != nil {
			part, err := multipartBody.CreateFormFile("photo", "untrusted.bin")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(photo); err != nil {
				t.Fatal(err)
			}
		}
		if err := multipartBody.Close(); err != nil {
			t.Fatal(err)
		}
		contentType = multipartBody.FormDataContentType()
	}
	r := httptest.NewRequest(method, path, &body)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		r.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: token})
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if revision != "" {
		r.Header.Set("If-Match", revision)
	}
	return r
}

func inventoryTestCall(t *testing.T, h http.Handler, r *http.Request, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: got %d want %d: %.300s", r.Method, r.URL.Path, w.Code, want, w.Body.String())
	}
	return w
}

func inventoryTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func inventoryTestFields() map[string]string {
	return map[string]string{"picId": "PIC-1", "name": "Multimeter", "category": "Alat Ukur", "quantity": "2", "serialNumber": "000123", "description": "Laci A"}
}

func TestPostgresFinanceInventoryLifecycle(t *testing.T) {
	conn, database, h, token, uid := inventoryTestSetup(t)
	call := func(method, path string, fields map[string]string, photo []byte, revision string, want int) *httptest.ResponseRecorder {
		t.Helper()
		return inventoryTestCall(t, h, inventoryTestRequest(t, method, path, fields, photo, token, inventoryOrigin, revision), want)
	}
	call("GET", inventoryPath, nil, nil, "", 200)
	p, err := database.CreateFinanceProject(context.Background(), "Inventory Project", "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM finance_inventory WHERE project_id=$1`, p.ID)
		conn.Exec(`DELETE FROM finance_projects WHERE id=$1`, p.ID)
	})
	projectPath := fmt.Sprintf("/finance/projects/%d", p.ID)
	fields := inventoryTestFields()
	photo := inventoryTestPNG(t, 1, 1)
	fields["projectId"] = "2147483647"
	call("POST", inventoryPath, fields, photo, "", 404)
	fields["projectId"] = fmt.Sprint(p.ID)
	created := call("POST", inventoryPath, fields, photo, "", 201)
	var result struct{ Item inventoryTestItem }
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	item := result.Item
	if item.ID <= 0 || item != (inventoryTestItem{ID: item.ID, Revision: 1, ProjectID: p.ID, ProjectName: p.Name, PICID: "PIC-1", Name: "Multimeter", Category: "Alat Ukur", Quantity: 2, SerialNumber: "000123", Description: "Laci A"}) {
		t.Fatalf("unexpected item: %#v", item)
	}
	for _, invalid := range []string{"", "0", "-1", "wrong", "2147483648"} {
		call("GET", inventoryPath+"?projectId="+invalid, nil, nil, "", 400)
	}
	var projectItems struct{ Items []inventoryTestItem }
	filtered := call("GET", fmt.Sprintf("%s?projectId=%d", inventoryPath, p.ID), nil, nil, "", 200)
	if err := json.Unmarshal(filtered.Body.Bytes(), &projectItems); err != nil || len(projectItems.Items) != 1 || projectItems.Items[0] != item {
		t.Fatalf("unexpected filtered inventory: %s (%v)", filtered.Body.String(), err)
	}
	empty := call("GET", inventoryPath+"?projectId=2147483647", nil, nil, "", 200)
	if err := json.Unmarshal(empty.Body.Bytes(), &projectItems); err != nil || projectItems.Items == nil || len(projectItems.Items) != 0 {
		t.Fatalf("unexpected inventory from another project: %s (%v)", empty.Body.String(), err)
	}
	path := fmt.Sprintf("%s/%d", inventoryPath, item.ID)
	imagePath := path + "/photo"
	inventoryTestCall(t, h, inventoryTestRequest(t, "GET", imagePath, nil, nil, "", "", ""), 401)
	assertPhoto := func(w *httptest.ResponseRecorder, want []byte) {
		t.Helper()
		if w.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline") || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || w.Header().Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(w.Body.Bytes(), want) {
			t.Fatalf("bad photo response: %v", w.Header())
		}
	}
	assertPhoto(call("GET", imagePath, nil, nil, "", 200), photo)
	if w := call("DELETE", projectPath, nil, nil, "", 409); !strings.Contains(strings.ToLower(w.Body.String()), "inventaris") {
		t.Fatal(w.Body.String())
	}
	delete(fields, "projectId")
	fields["name"] = "Multimeter Digital"
	fields["serialNumber"] = ""
	inventoryTestCall(t, h, inventoryTestRequest(t, "PATCH", path, fields, nil, token, "https://other.example.invalid", `"1"`), 403)
	call("PATCH", path, fields, nil, "", 428)
	call("PATCH", path, fields, nil, "1", 400)
	fields["projectId"] = "2147483647"
	call("PATCH", path, fields, nil, `"1"`, 400)
	delete(fields, "projectId")
	updated := call("PATCH", path, fields, nil, `"1"`, 200)
	if err := json.Unmarshal(updated.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	item.Name, item.SerialNumber, item.Revision = "Multimeter Digital", "", 2
	if result.Item != item {
		t.Fatalf("unexpected edit: %#v, want %#v", result.Item, item)
	}
	assertPhoto(call("GET", imagePath, nil, nil, "", 200), photo)
	replacement := inventoryTestPNG(t, 2, 1)
	call("PATCH", path, fields, replacement, `"1"`, 412)
	call("DELETE", path, nil, nil, `"1"`, 412)
	call("PATCH", path, fields, replacement, `"2"`, 200)
	assertPhoto(call("GET", imagePath, nil, nil, "", 200), replacement)
	if _, err := database.UpdateFinanceProject(context.Background(), p.ID, "Renamed project", nil, nil); err != nil {
		t.Fatal(err)
	}
	item.ProjectName, item.Revision = "Renamed project", 3
	listing := call("GET", inventoryPath, nil, nil, "", 200)
	var list struct{ Items []json.RawMessage }
	if err := json.Unmarshal(listing.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, raw := range list.Items {
		var fields map[string]json.RawMessage
		var got inventoryTestItem
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if got.ID != item.ID {
			continue
		}
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if got != item || len(fields) != 10 {
			t.Fatalf("unexpected list item: %s", raw)
		}
		found = true
	}
	if !found {
		t.Fatal("committed inventory item absent from list")
	}
	if _, err := conn.Exec(`UPDATE users SET role_id=(SELECT id FROM roles WHERE name='HR') WHERE id=$1`, uid); err != nil {
		t.Fatal(err)
	}
	call("GET", inventoryPath, nil, nil, "", 403)
	call("GET", imagePath, nil, nil, "", 403)
	call("DELETE", path, nil, nil, `"3"`, 403)
	if _, err := conn.Exec(`UPDATE users SET role_id=(SELECT id FROM roles WHERE name='Admin') WHERE id=$1`, uid); err != nil {
		t.Fatal(err)
	}
	call("DELETE", path, nil, nil, `"3"`, 204)
	call("GET", imagePath, nil, nil, "", 404)
	call("DELETE", projectPath, nil, nil, "", 204)
}

func TestPostgresFinanceInventoryUpload(t *testing.T) {
	conn, database, h, token, _ := inventoryTestSetup(t)
	p, err := database.CreateFinanceProject(context.Background(), "Inventory upload test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM finance_inventory WHERE project_id=$1`, p.ID)
		conn.Exec(`DELETE FROM finance_projects WHERE id=$1`, p.ID)
	})
	pngBytes := inventoryTestPNG(t, 1, 1)
	fields := func() map[string]string {
		return map[string]string{"projectId": fmt.Sprint(p.ID), "picId": "PIC-2", "name": "Monitor", "category": "Elektronik", "quantity": "1"}
	}
	for _, tc := range []struct {
		name, field, value string
	}{
		{"missing project", "projectId", ""},
		{"missing PIC", "picId", " "},
		{"missing item name", "name", " "},
		{"unknown category", "category", "Makanan"},
		{"missing category", "category", ""},
		{"missing quantity", "quantity", ""},
		{"zero quantity", "quantity", "0"},
		{"fractional quantity", "quantity", "1.5"},
		{"non-digit serial", "serialNumber", "001A"},
		{"read-only PIC name", "picName", "Invented"},
		{"text photo field", "photo", "https://example.invalid/foto"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := fields()
			in[tc.field] = tc.value
			inventoryTestCall(t, h, inventoryTestRequest(t, "POST", inventoryPath, in, pngBytes, token, inventoryOrigin, ""), 400)
		})
	}
	for _, tc := range []struct {
		name   string
		photo  []byte
		status int
	}{
		{"missing photo", nil, 400},
		{"false image", []byte("not an image"), 400},
		{"truncated PNG", pngBytes[:len(pngBytes)-12], 400}, // no IEND; DecodeConfig still works
		{"oversize dimensions", inventoryTestPNG(t, 2049, 1), 400},
		{"one byte over file limit", append(inventoryPNGSized(pngBytes, 2<<20), 0), 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inventoryTestCall(t, h, inventoryTestRequest(t, "POST", inventoryPath, fields(), tc.photo, token, inventoryOrigin, ""), tc.status)
		})
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
		t.Fatal(err)
	}
	webp, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		typ   string
		photo []byte
	}{
		{"image/jpeg", jpg.Bytes()},
		{"image/webp", webp},
		{"image/png", inventoryPNGSized(pngBytes, 2<<20)},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			created := inventoryTestCall(t, h, inventoryTestRequest(t, "POST", inventoryPath, fields(), tc.photo, token, inventoryOrigin, ""), 201)
			var result struct{ Item inventoryTestItem }
			if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			path := fmt.Sprintf("%s/%d", inventoryPath, result.Item.ID)
			edit := fields()
			delete(edit, "projectId")
			inventoryTestCall(t, h, inventoryTestRequest(t, "PATCH", path, edit, tc.photo, token, inventoryOrigin, `"1"`), 200)
			w := inventoryTestCall(t, h, inventoryTestRequest(t, "GET", path+"/photo", nil, nil, token, inventoryOrigin, ""), 200)
			if w.Header().Get("Content-Type") != tc.typ || !bytes.Equal(w.Body.Bytes(), tc.photo) {
				t.Fatalf("photo round-trip failed: %v", w.Header())
			}
		})
	}
}

// Insert a private ancillary chunk before IEND to exercise a valid PNG at the byte limit.
func inventoryPNGSized(raw []byte, size int) []byte {
	payloadSize := size - len(raw) - 12
	var out bytes.Buffer
	out.Write(raw[:len(raw)-12])
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(payloadSize)))
	chunk := append([]byte("prIV"), make([]byte, payloadSize)...)
	out.Write(chunk)
	out.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(chunk)))
	out.Write(raw[len(raw)-12:])
	return out.Bytes()
}
