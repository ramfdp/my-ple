package controller

import (
	"archive/zip"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"my-ple-backend/db"
)

func exportFinanceProofs(database *db.Database, w http.ResponseWriter, r *http.Request, projectID int64) {
	fail := func(status int, message string) { WriteJSON(w, status, map[string]string{"error": message}) }
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		fail(405, "Metode tidak diizinkan.")
		return
	}
	query := r.URL.Query()
	start, end, batch := strings.Cut(strings.TrimSpace(query.Get("range")), "-")
	if !batch {
		end = start
	}
	first, err1 := strconv.ParseUint(start, 10, 31)
	last, err2 := strconv.ParseUint(end, 10, 31)
	if len(query["range"]) != 1 || err1 != nil || err2 != nil || first == 0 || last < first {
		fail(400, "Nomor atau rentang pengajuan tidak valid.")
		return
	}
	rows, err := database.FinanceProjectProofs(r.Context(), projectID, int64(first), int64(last))
	if err != nil {
		fail(500, "Gagal memuat bukti.")
		return
	}
	defer rows.Close()
	if !rows.Next() {
		if rows.Err() != nil {
			fail(500, "Gagal memuat bukti.")
		} else {
			fail(404, "Bukti tidak ditemukan.")
		}
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	attachment := func(name, typ string) {
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	}
	var archive *zip.Writer
	// Abort a broken stream so the browser cannot save a partial export as complete.
	check := func(err error) {
		if err != nil {
			panic(http.ErrAbortHandler)
		}
	}
	add := func(name string, data []byte) {
		file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		check(err)
		_, err = file.Write(data)
		check(err)
	}
	next := first
	var missing []string
	gap := func(until uint64) {
		if next == until {
			missing = append(missing, fmt.Sprint(next))
		} else if next < until {
			missing = append(missing, fmt.Sprintf("%d-%d", next, until))
		}
	}
	var previous string
	copies := map[string]int{}
	for {
		var sequence uint64
		var date, typ string
		var data []byte
		check(rows.Scan(&sequence, &date, &typ, &data))
		more := rows.Next()
		check(rows.Err())
		base := fmt.Sprintf("%03d-%s", sequence, date)
		ext := cashExtensions[typ]
		if archive == nil {
			if !batch && !more {
				attachment(base+"."+ext, typ)
				_, err = w.Write(data)
				check(err)
				return
			}
			name := fmt.Sprintf("Bukti-Kas-Keluar-%03d", first)
			if batch {
				name += fmt.Sprintf("-%03d", last)
			}
			attachment(name+".zip", "application/zip")
			archive = zip.NewWriter(w)
		}
		gap(sequence - 1)
		next = sequence + 1
		if previous != base {
			clear(copies)
			previous = base
		}
		copies[ext]++
		if copies[ext] > 1 {
			base += fmt.Sprintf("-%02d", copies[ext])
		}
		add(base+"."+ext, data)
		if !more {
			break
		}
	}
	gap(last)
	if len(missing) > 0 {
		add("nomor-kosong.txt", []byte(strings.Join(missing, ", ")+"\n"))
	}
	check(archive.Close())
}
