package controller

import (
	"bytes"
	"database/sql"
	"errors"
	"golang.org/x/image/draw"
	"image"
	"image/png"
	"io"
	"mime"
	"my-ple-backend/db"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const inventoryPath = "/finance/inventory"
const maxInventoryPhoto = 1 << 20
const maxInventoryBody = maxInventoryPhoto + (64 << 10)

func readInventoryItem(w http.ResponseWriter, r *http.Request, creating bool, guestPIC string) (item db.InventoryItem, photo []byte, typ string, status int, message string) {
	const invalid = "Formulir inventaris tidak valid."
	const tooLarge = "Foto inventaris maksimal 1 MiB."
	if r.ContentLength > maxInventoryBody {
		return item, nil, "", 413, tooLarge
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxInventoryBody)
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	parts, err := r.MultipartReader()
	if err != nil || media != "multipart/form-data" {
		return item, nil, "", 400, invalid
	}
	limits := map[string]int{"picId": 120, "name": 200, "category": len("Peralatan Kantor"), "quantity": 10, "serialNumber": 120, "description": 2000, "photo": maxInventoryPhoto}
	if creating {
		limits["projectId"] = 10
	}
	fields := map[string]string{}
	for {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return item, nil, "", cashReadStatus(err), invalid
		}
		k := part.FormName()
		limit, ok := limits[k]
		if !ok || len(part.Header.Values("Content-Disposition")) != 1 || len(part.Header.Values("Content-Transfer-Encoding")) != 0 {
			return item, nil, "", 400, invalid
		}
		delete(limits, k)
		raw, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
		if err != nil {
			return item, nil, "", cashReadStatus(err), invalid
		}
		if k == "photo" {
			if len(raw) > limit {
				return item, nil, "", 413, tooLarge
			}
			typ, item.Thumbnail = inventoryThumbnail(raw)
			if part.FileName() == "" || typ == "" {
				return item, nil, "", 400, "Foto harus berupa JPEG, PNG, atau WEBP yang valid, maksimal 2048 × 2048 piksel."
			}
			photo = raw
			continue
		}
		_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		_, isFile := params["filename"]
		if isFile || len(raw) > limit || !utf8.Valid(raw) || strings.IndexFunc(string(raw), func(c rune) bool {
			return unicode.IsControl(c) && !(k == "description" && (c == '\n' || c == '\r' || c == '\t'))
		}) >= 0 {
			return item, nil, "", 400, invalid
		}
		fields[k] = strings.TrimSpace(string(raw))
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return item, nil, "", cashReadStatus(err), invalid
	}
	if creating {
		project, err := strconv.ParseUint(fields["projectId"], 10, 31)
		if err != nil || project == 0 {
			return item, nil, "", 400, "Pilih proyek yang valid."
		}
		item.ProjectID = int64(project)
		if guestPIC != "" {
			fields["picId"] = guestPIC
		}
		if photo == nil {
			return item, nil, "", 400, "Foto wajib diisi."
		}
	}
	item.PICID, item.Name = fields["picId"], fields["name"]
	if item.PICID == "" || item.Name == "" {
		return item, nil, "", 400, "PIC ID dan nama barang wajib diisi."
	}
	item.Category = fields["category"]
	switch item.Category {
	case "Elektronik", "Alat Ukur", "ATK", "APD", "Alat Dapur", "Lainnya", "Peralatan Kantor", "Kendaraan":
	default:
		return item, nil, "", 400, "Kategori inventaris tidak valid."
	}
	quantity, err := strconv.ParseUint(fields["quantity"], 10, 31)
	if err != nil || quantity == 0 {
		return item, nil, "", 400, "Jumlah harus berupa bilangan bulat positif."
	}
	item.Quantity = int(quantity)
	item.SerialNumber = fields["serialNumber"]
	if strings.IndexFunc(item.SerialNumber, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
		return item, nil, "", 400, "Serial Number hanya boleh berisi angka."
	}
	item.Description = fields["description"]
	return item, photo, typ, 0, ""
}

func inventoryPhotoExtension(typ string) string {
	switch typ {
	case "image/jpeg":
		return "jpeg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	default:
		return ""
	}
}

func inventoryThumbnail(raw []byte) (string, []byte) {
	typ := http.DetectContentType(raw)
	format := inventoryPhotoExtension(typ)
	if format == "" {
		return "", nil
	}
	cfg, actual, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || actual != format || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return "", nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", nil
	}
	longest := max(cfg.Width, cfg.Height)
	size := min(104, longest)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*size/longest), max(1, cfg.Height*size/longest)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return "", nil
	}
	return typ, buf.Bytes()
}

func FinanceInventory(database *db.Database, w http.ResponseWriter, r *http.Request, role string) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	w.Header().Set("Cache-Control", "no-store")
	if !canUseFinance(role) {
		fail(403, "Akses ditolak.")
		return
	}
	serveInventory(database, w, r, inventoryPath, 0, "")
}

func serveInventory(database *db.Database, w http.ResponseWriter, r *http.Request, base string, scope int64, guestPIC string) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	allow := []string{http.MethodGet, http.MethodPost}
	var id uint64
	if r.URL.Path != base {
		idPart, subpath, hasSubpath := strings.Cut(strings.TrimPrefix(r.URL.Path, base+"/"), "/")
		if idPart == "" || (hasSubpath && subpath != "photo") {
			fail(404, "Inventaris tidak ditemukan.")
			return
		}
		var err error
		id, err = strconv.ParseUint(idPart, 10, 31)
		if err != nil || id == 0 {
			fail(400, "ID inventaris tidak valid.")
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
	var rev int64
	if r.Method == http.MethodPatch || r.Method == http.MethodDelete {
		tags := r.Header.Values("If-Match")
		if len(tags) == 0 {
			fail(428, "Versi inventaris diperlukan. Muat ulang data.")
			return
		}
		if tag := tags[0]; len(tags) == 1 && len(tag) >= 3 && tag[0] == '"' && tag[len(tag)-1] == '"' {
			rev, _ = strconv.ParseInt(tag[1:len(tag)-1], 10, 31)
		}
		if rev <= 0 || tags[0] != strconv.Quote(strconv.FormatInt(rev, 10)) {
			fail(400, "Versi inventaris tidak valid.")
			return
		}
	}
	ctx := r.Context()
	status := http.StatusOK
	var result map[string]any
	var err error
	switch r.Method {
	case http.MethodGet:
		if id == 0 {
			var items []db.InventoryItem
			projectID, valid := scopedProjectFilter(r, false, scope)
			if !valid {
				fail(http.StatusBadRequest, "Nama Project tidak valid.")
				return
			}
			items, err = database.ListFinanceInventory(ctx, projectID)
			result = map[string]any{"items": items}
		} else {
			var raw []byte
			var typ string
			if r.URL.Query().Get("thumbnail") == "1" {
				typ = "image/png"
				var revision int64
				raw, revision, err = database.FinanceInventoryThumbnail(ctx, int64(id), scope)
				if err == nil && raw == nil {
					// Older rows have no thumbnail until their first preview.
					raw, _, err = database.FinanceInventoryPhoto(ctx, int64(id), scope)
					if err == nil {
						_, raw = inventoryThumbnail(raw)
						if raw != nil {
							err = database.SaveInventoryThumbnail(ctx, int64(id), revision, raw)
						}
					}
				}
			} else {
				raw, typ, err = database.FinanceInventoryPhoto(ctx, int64(id), scope)
			}
			if err == nil {
				ext := inventoryPhotoExtension(typ)
				if ext == "" || http.DetectContentType(raw) != typ {
					fail(500, "Gagal memuat foto inventaris.")
					return
				}
				w.Header().Set("Content-Type", typ)
				w.Header().Set("Content-Disposition", `inline; filename="foto.`+ext+`"`)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Write(raw)
				return
			}
		}
	case http.MethodPost, http.MethodPatch:
		creating := r.Method == http.MethodPost
		item, photo, typ, invalid, message := readInventoryItem(w, r, creating, guestPIC)
		if invalid != 0 {
			fail(invalid, message)
			return
		}
		if creating && scope != 0 && item.ProjectID != scope {
			fail(400, "Proyek tidak sesuai.")
			return
		}
		if creating {
			if scope != 0 {
				item.ProjectID = scope
			}
			item, err = database.CreateFinanceInventoryItem(ctx, item, photo, typ)
			status = http.StatusCreated
		} else {
			item, err = database.UpdateFinanceInventoryItem(ctx, int64(id), rev, scope, item, photo, typ)
		}
		result = map[string]any{"item": item}
	case http.MethodDelete:
		err = database.DeleteFinanceInventoryItem(ctx, int64(id), rev, scope)
		status = http.StatusNoContent
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if r.Method == http.MethodPost {
			fail(404, "Proyek tidak ditemukan.")
		} else {
			fail(404, "Inventaris tidak ditemukan.")
		}
	case errors.Is(err, db.ErrStaleFinanceInventory):
		fail(http.StatusPreconditionFailed, "Inventaris sudah berubah. Muat ulang data sebelum mencoba lagi.")
	case err != nil:
		fail(500, "Gagal memproses inventaris.")
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		WriteJSON(w, status, result)
	}
}
