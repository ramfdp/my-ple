 	

 

# My PLE — Docker

Jalankan dari root proyek dengan Docker Compose v2.24 atau lebih baru:

```sh
docker compose up -d --build
docker compose ps
```

Frontend: http://localhost:5173. Backend: http://localhost:3000
(health check: `/health`). Compose menjalankan PostgreSQL baru; skema dibuat
otomatis oleh backend. Data database lokal yang sudah ada tidak diimpor otomatis.

## Testing dengan domain ngrok

Environment testing dijalankan dari VPS pada direktori:

```sh
cd /opt/my-ple-testing
```

Testing menggunakan konfigurasi berikut:

- branch Git: `testing`
- environment file: `.env.testing`
- Compose utama: `compose.yaml`
- Compose tambahan testing: `compose.testing.yaml`
- frontend lokal: `127.0.0.1:5174`
- backend/Nginx lokal: `127.0.0.1:3001`
- gateway testing: `127.0.0.1:8081`
- domain testing: `https://unrecessive-fibular-alyce.ngrok-free.dev`

Project `my-ple-testing` mempunyai database PostgreSQL, upload, dan arsip laporan
sendiri. Email testing dinonaktifkan.

> **Penting:** seluruh operasi Docker Compose untuk environment testing harus
> menggunakan `.env.testing`, `compose.yaml`, dan `compose.testing.yaml`.
> Jangan menggunakan `docker compose up`, `docker compose down`, atau command
> Compose lain tanpa konfigurasi tersebut karena service `gateway` berada di
> `compose.testing.yaml`.

### Konfigurasi environment testing

Salin `.env.testing.example` menjadi `.env.testing` jika file belum tersedia:

```sh
cp .env.testing.example .env.testing
```

Isi `NGROK_DOMAIN` dengan hostname dari dashboard ngrok tanpa `https://` dan tanpa
trailing slash. Gunakan password PostgreSQL khusus testing.

Contoh:

```dotenv
COMPOSE_PROJECT_NAME=my-ple-testing
BACKEND_ENV_FILE=./.env.testing

BACKEND_HOST_PORT=3001
FRONTEND_HOST_PORT=5174

POSTGRES_PASSWORD=ganti-dengan-password-testing

NGROK_DOMAIN=unrecessive-fibular-alyce.ngrok-free.dev
FRONTEND_ORIGIN=https://${NGROK_DOMAIN:?Isi NGROK_DOMAIN di .env.testing}
VITE_API_URL=${FRONTEND_ORIGIN}/api

APP_ENV=testing
COOKIE_SECURE=true
SESSION_TTL=8h

EMAIL_ENABLED=false
ZOOM_EMAIL_ENABLED=false
```

File `.env.testing` tidak masuk Git.

## Undangan tamu Dashboard Proyek

Admin dan tim keuangan dapat mengirim undangan dari **Dashboard Proyek → Akses tamu**.
Backend memakai SMTP dari `backend/.env` secara default. Jika konfigurasi SMTP berada di
`.env` pada root proyek, set `BACKEND_ENV_FILE=./.env` di file tersebut. Aktifkan
`EMAIL_ENABLED=true` dan gunakan `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, `SMTP_USERNAME`,
serta `SMTP_PASSWORD` milik pengirim. Atur `FRONTEND_ORIGIN` pada konfigurasi Compose
ke URL HTTPS yang dapat dibuka penerima. Setelah mengubah environment, buat ulang
container backend dengan `docker compose up -d backend`.

Tautan email membawa tamu langsung ke proyek yang mengundangnya. Admin dan tim
keuangan dapat mencabut akses melalui daftar tamu pada proyek tersebut.

## Notifikasi desktop

Gunakan HTTPS atau localhost. Untuk setiap lingkungan, buat satu pasangan kunci VAPID P-256 dan simpan di berkas environment privat backend (`backend/.env` atau `BACKEND_ENV_FILE`). Perintah berikut menghasilkan dua baris konfigurasi. Jalankan di terminal privat dan gunakan kembali kunci yang sama setelah restart.

```sh
node -e "const k=require('node:crypto').createECDH('prime256v1'); k.generateKeys(); console.log('VAPID_PUBLIC_KEY='+k.getPublicKey().toString('base64url')); console.log('VAPID_PRIVATE_KEY='+Buffer.from(k.getPrivateKey('hex').padStart(64,'0'),'hex').toString('base64url'))"
```

Isi `VAPID_SUBJECT` dengan alamat email pengelola tanpa awalan `mailto:` atau URL kontak HTTPS. Terapkan konfigurasi saat menjalankan ulang backend. Pada setiap profil browser, masuk ke My PLE, buka lonceng, pilih **Aktifkan notifikasi desktop**, lalu izinkan notifikasi. Pengiriman mengikuti sesi login yang masih berlaku. Pengaturan notifikasi sistem operasi juga berlaku.

## Snapshot AI internal (branch `testing`)

`GET /internal/ai/v1/workspaces/{id}/snapshot` hanya tersedia pada backend yang diberi `AI_SNAPSHOT_ENABLED=true`. Metode lain mendapat 405. Bearer token mesin 32 byte acak (64 karakter heksadesimal) dibaca dari `AI_SERVICE_TOKEN_FILE`; `AI_ALLOWED_WORKSPACE_IDS` berisi ID divisi yang diizinkan, dipisah koma. Tanpa token atau grant, endpoint gagal tertutup. Token manusia `my_ple_session` tidak berlaku. Token mesin tidak memberi akses ke `/users`, `/workspaces`, atau API admin biasa.

Respons `schemaVersion: "1.0"` berisi `workspaceId`, `snapshotAt` UTC, `tasks`, dan `allowedAssigneeIds: []`. Tugas hanya dari workspace yang diminta, belum diarsipkan, belum `DONE`, diurutkan menurut ID. Proyeksi tugas: ID, workspace, job ID/nama, judul, deskripsi maksimum 1000 karakter, tanggal, status, prioritas, revisi, QA, versi, dan `assigneeIds: []`. Tidak ada nama, email, foto, atau detail akun pegawai. Jika lebih dari 200 tugas aktif atau JSON melebihi 64 KiB, API mengembalikan 413; tidak mengirim halaman parsial. Query memakai transaksi read-only repeatable-read dan parameter SQL. Respons tidak disimpan oleh proxy (`Cache-Control: no-store`).

Gunakan jaringan terpisah `myple_read_testing`: hanya backend testing dan Worker. Backend tetap di jaringan Compose lamanya bersama PostgreSQL; Hermes hanya di `myple_ai`. `compose.ai-testing.yaml` mengaktifkan endpoint untuk **testing saja**. Nginx utama dan gateway testing mengembalikan 404 untuk `/internal/ai/` dan `/api/internal/ai/`. Jangan pasang override ini pada project produksi.

Sesudah membuat dua salinan token privat dengan isi identik dan izin baca masing-masing UID backend `10001` dan Worker `65532`, atur `AI_BACKEND_TOKEN_FILE` serta `AI_ALLOWED_WORKSPACE_IDS` pada lingkungan Compose testing. Jangan mencetak token atau menaruhnya di Git/.env yang dilacak. Untuk validasi lokal yang sudah dijalankan:

```sh
docker compose -p myple-ai-it-web -f compose.yaml -f compose.testing.yaml -f compose.ai-testing.yaml config --quiet
go -C backend test ./...
```

Di VPS, gunakan `--env-file .env.testing` bersama ketiga berkas Compose, periksa hasil `config --quiet`, lalu hanya perbarui backend testing pada jadwal yang disetujui. File token dimuat sekali saat proses mulai; rotasi memerlukan penghentian run-once Worker, penggantian kedua salinan secara atomik, lalu restart seluruh replika backend testing dan Worker. Token lama ditarik setelah seluruh replika memakai token baru. Jangan ubah branch `production` atau project `/opt/my-ple`.

Promosi produksi memakai override terpisah `compose.ai-production.yaml` setelah provider model korporat disetujui, uji beban dan RBAC pemakai hasil AI, audit jaringan serta rotasi token. Jalankan hanya dengan prosedur pada `my-ple-hermes/docs/deployment.md`; endpoint publik tetap 404. Rollback testing: jalankan ulang Compose testing tanpa `compose.ai-testing.yaml`, lalu pastikan `AI_SNAPSHOT_ENABLED=false` dan endpoint publik tetap 404. Simpan backup volume dan berkas token; jangan menjalankan `down -v`.

`POSTGRES_PASSWORD` hanya digunakan untuk menginisialisasi password saat volume
PostgreSQL pertama kali dibuat. Mengubah nilainya pada `.env.testing` tidak otomatis
mengubah password role PostgreSQL yang sudah tersimpan pada volume lama.

### Update source code testing dari Git

Sebelum deployment, pastikan VPS berada pada branch `testing` dan working tree bersih:

```sh
cd /opt/my-ple-testing

git checkout testing
git status
git pull --ff-only origin testing
```

`git pull --ff-only` digunakan agar VPS tidak membuat merge commit deployment secara
tidak sengaja. Perubahan kode sebaiknya dibuat dan di-commit dari development machine,
kemudian di-push ke branch `testing`.

### Validasi konfigurasi Docker Compose

Sebelum menjalankan stack:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  config --quiet
```

Jika command selesai tanpa error, konfigurasi Compose valid.

Untuk melihat konfigurasi hasil gabungan:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  config
```

### Build dan menjalankan testing

Untuk build image terbaru dan menjalankan seluruh stack:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d --build --wait
```

Service yang harus berjalan:

```text
db
backend
nginx
frontend
gateway
```

Periksa status:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  ps
```

Kondisi normal:

```text
db         healthy
backend    healthy
nginx      healthy
frontend   running
gateway    running
```

Gateway harus memiliki mapping:

```text
127.0.0.1:8081->80/tcp
```

### Build ulang tanpa menjalankan container

Untuk build seluruh image:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  build
```

Kemudian jalankan:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d --wait
```

Jika perlu memastikan Docker tidak memakai build cache:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  build --no-cache
```

### Build backend saja

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  build backend
```

Kemudian:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d backend
```

### Build frontend saja

Untuk memperbarui frontend pada stack testing yang sudah berjalan, build ulang
dan ganti container frontend dalam satu perintah:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d --build --no-deps --force-recreate --wait frontend
```

Karena `VITE_API_URL` dimasukkan ke bundle frontend saat proses build, frontend harus
dibuild ulang setelah `NGROK_DOMAIN`, `FRONTEND_ORIGIN`, atau `VITE_API_URL` berubah.

Untuk memaksa build frontend dari nol:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  build --no-cache frontend

docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d --no-deps --force-recreate frontend
```

### Verifikasi frontend dan API testing

Sebelum menjalankan ngrok, pastikan gateway dapat diakses langsung dari VPS:

```sh
curl -I --max-time 10 http://127.0.0.1:8081/
```

Respons normal:

```text
HTTP/1.1 200 OK
```

Periksa backend melalui gateway:

```sh
curl --fail --show-error --max-time 10 \
  http://127.0.0.1:8081/api/health
```

Respons normal:

```json
{"database":"configured","status":"ok"}
```

Gateway meneruskan:

```text
/api/*  -> nginx -> backend
/*      -> frontend
```

Dengan demikian browser hanya perlu mengakses domain HTTPS ngrok.

### Log Docker testing

Semua log:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  logs -f
```

100 log backend terakhir:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  logs --tail=100 backend
```

Log backend secara realtime:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  logs -f backend
```

Log frontend:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  logs -f frontend
```

Log gateway:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  logs -f gateway
```

Log database:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  logs -f db
```

Gunakan `Ctrl+C` untuk keluar dari tampilan log. Container tetap berjalan.

### Restart service

Restart backend:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  restart backend
```

Restart frontend:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  restart frontend
```

Restart gateway:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  restart gateway
```

### Stop testing

Untuk menghentikan container tanpa menghapusnya:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  stop
```

Untuk menjalankannya kembali:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  start
```

### Mematikan dan menghapus container testing

Gunakan:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  down
```

Command `down` mempertahankan named volume database, upload, dan storage.

Jangan gunakan untuk deployment normal:

```sh
docker compose down -v
```

Opsi `-v` menghapus named volume beserta data testing di dalamnya.

Jangan pula menjalankan hanya:

```sh
docker compose down
```

karena command tersebut tidak membaca `compose.testing.yaml` sehingga container
`gateway` dapat tertinggal dan membuat network Docker tetap digunakan.

### Masuk ke PostgreSQL testing

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  exec db \
  psql -U my_ple -d my_ple
```

Keluar dari PostgreSQL:

```text
\q
```

### Instalasi ngrok

Docker Compose hanya menjalankan aplikasi. Tunnel ngrok dijalankan sebagai proses
terpisah pada VPS.

Jika `ngrok: command not found`, instal sekali pada Ubuntu/Debian:

```sh
curl -fsSL https://ngrok-agent.s3.amazonaws.com/ngrok.asc \
  | sudo tee /etc/apt/trusted.gpg.d/ngrok.asc >/dev/null

echo "deb https://ngrok-agent.s3.amazonaws.com bookworm main" \
  | sudo tee /etc/apt/sources.list.d/ngrok.list

sudo apt update
sudo apt install -y ngrok
```

Tambahkan authtoken dari dashboard ngrok:

```sh
ngrok config add-authtoken TOKEN_ANDA
```

### Menjalankan tunnel testing

Pastikan terlebih dahulu:

```sh
curl -I http://127.0.0.1:8081/
curl http://127.0.0.1:8081/api/health
```

Kemudian jalankan:

```sh
ngrok http 127.0.0.1:8081 \
  --url https://unrecessive-fibular-alyce.ngrok-free.dev
```

Gunakan `127.0.0.1:8081`, **bukan** `localhost:8081`.

Pada server tertentu `localhost` dapat diterjemahkan menjadi IPv6 `::1`, sedangkan
gateway testing dipublikasikan hanya pada IPv4 `127.0.0.1:8081`. Kondisi tersebut
menghasilkan error seperti:

```text
ERR_NGROK_8012
dial tcp [::1]:8081: connect: connection refused
```

Jalankan hanya satu proses ngrok untuk domain testing yang sama.

Periksa proses yang sedang berjalan:

```sh
pgrep -a ngrok
```

Untuk menghentikan tunnel lama:

```sh
pkill -f ngrok
```

Kemudian jalankan kembali command ngrok dengan `127.0.0.1:8081`.

Tunnel manual akan berhenti jika terminal ngrok ditutup, `Ctrl+C` ditekan, sesi SSH
terputus dan proses ikut berakhir, atau VPS direboot. Konfigurasi ini belum memasang
ngrok sebagai system service.

### Troubleshooting ERR_NGROK_8012

Jika muncul:

```text
ERR_NGROK_8012
```

periksa service testing:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  ps
```

Pastikan `gateway` berjalan dan memiliki port:

```text
127.0.0.1:8081->80/tcp
```

Tes gateway:

```sh
curl -v http://127.0.0.1:8081/
```

Tes API:

```sh
curl -v http://127.0.0.1:8081/api/health
```

Jika keduanya menghasilkan `200 OK`, jalankan ngrok dengan:

```sh
ngrok http 127.0.0.1:8081 \
  --url https://unrecessive-fibular-alyce.ngrok-free.dev
```

Jika `gateway` tidak muncul pada `docker compose ps`, kemungkinan stack dijalankan
tanpa `compose.testing.yaml`. Jalankan kembali:

```sh
docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d --wait
```

### Troubleshooting ERR_NGROK_3200

Jika domain menampilkan:

```text
ERR_NGROK_3200
```

periksa apakah aplikasi dan proses ngrok masih aktif:

```sh
curl -I --max-time 10 http://127.0.0.1:8081
pgrep -a ngrok
```

Jika aplikasi merespons tetapi `pgrep` tidak menampilkan proses ngrok, jalankan kembali:

```sh
ngrok http 127.0.0.1:8081 \
  --url https://unrecessive-fibular-alyce.ngrok-free.dev
```

Jika proses ngrok sudah ada, lihat terminal tempat ngrok dijalankan untuk mengetahui
error dan pastikan tidak ada dua agent yang menggunakan domain yang sama.

### Workflow deployment testing

Workflow normal setelah perubahan pada branch `testing`:

```sh
cd /opt/my-ple-testing

git checkout testing
git status
git pull --ff-only origin testing

docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  config --quiet

docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  up -d --build --wait

docker compose \
  --env-file .env.testing \
  -f compose.yaml \
  -f compose.testing.yaml \
  ps

curl --fail --show-error http://127.0.0.1:8081/api/health
```

Setelah aplikasi sehat, jalankan atau restart tunnel:

```sh
ngrok http 127.0.0.1:8081 \
  --url https://unrecessive-fibular-alyce.ngrok-free.dev
```

Buka domain berikut untuk pengujian:

```text
https://unrecessive-fibular-alyce.ngrok-free.dev
```

Karena login testing memakai secure cookie, pengujian dari browser dilakukan melalui
domain HTTPS ngrok.

### Ringkasan command penting testing

Menjalankan:

```sh
docker compose --env-file .env.testing -f compose.yaml -f compose.testing.yaml up -d --build --wait
```

Status:

```sh
docker compose --env-file .env.testing -f compose.yaml -f compose.testing.yaml ps
```

Log:

```sh
docker compose --env-file .env.testing -f compose.yaml -f compose.testing.yaml logs -f
```

Mematikan:

```sh
docker compose --env-file .env.testing -f compose.yaml -f compose.testing.yaml down
```

Health check:

```sh
curl http://127.0.0.1:8081/api/health
```

Ngrok:

```sh
ngrok http 127.0.0.1:8081 \
  --url https://unrecessive-fibular-alyce.ngrok-free.dev
```

Rujukan:

- [Docker Compose project](https://docs.docker.com/compose/how-tos/project-name/)
- [Docker Compose multiple files](https://docs.docker.com/compose/how-tos/multiple-compose-files/)
- [Docker Compose environment variables](https://docs.docker.com/compose/how-tos/environment-variables/)
- [Instalasi ngrok Linux](https://ngrok.com/download/linux)
- [ngrok CLI](https://ngrok.com/docs/agent/cli)
- [ERR_NGROK_8012](https://ngrok.com/docs/errors/err_ngrok_8012/)
- [ERR_NGROK_3200](https://ngrok.com/docs/errors/err_ngrok_3200/)

## Deployment production (VPS)

### Pemulihan Hermes 503 setelah website takedown

Jalankan pada VPS untuk membuat ulang tiga container backend dengan konfigurasi
Hermes production:

```sh
cd /opt/my-ple

docker compose \
  -p my-ple \
  --env-file .env.production \
  -f compose.yaml \
  -f compose.ai-production.yaml \
  up -d \
  --no-deps \
  --force-recreate \
  --scale backend=3 \
  backend
```

Simpan konfigurasi production di `.env.production` pada root proyek, lalu selalu
sertakan file tersebut pada setiap perintah Compose. Jalankan dari checkout
production dengan working tree bersih:

```sh
git switch production
git status --short
git pull --ff-only origin production
git log -1 --oneline
docker compose --env-file .env.production config --quiet
docker compose --env-file .env.production up -d --build --scale backend=3 --wait
docker compose --env-file .env.production ps
```

`git pull` hanya memperbarui source code. Container frontend menjalankan bundle
yang dibuat saat build image; `restart` saja tidak memperbarui bundle tersebut.
Pastikan commit dari `git log` sesuai dengan perubahan yang ingin dideploy.

Jangan menjalankan build production tanpa `--env-file .env.production`.
`VITE_API_URL` dimasukkan ke bundle frontend saat proses build; jika argumen
tersebut tidak terbaca, browser akan mencoba mengakses `localhost:3000`.

Untuk perubahan frontend saja (termasuk CSS/layout), setelah `git pull` jalankan
perintah berikut pada stack production yang sudah berjalan. Backend dan database
tetap berjalan:

```sh
docker compose --env-file .env.production up -d --build --no-deps --force-recreate --wait frontend
docker compose --env-file .env.production ps frontend
docker compose --env-file .env.production logs --tail=50 frontend
```

Perubahan `VITE_API_URL` juga memerlukan build ulang. Jika perlu membangun dari
nol untuk diagnosis, gunakan `--no-cache`; ini tidak diperlukan untuk update normal:

```sh
docker compose --env-file .env.production build --no-cache frontend
docker compose --env-file .env.production up -d --no-deps --force-recreate --wait frontend
```

Verifikasi bundle dan endpoint production:

```sh
docker compose --env-file .env.production exec -T frontend \
  grep -Roh 'https://myhis.dpdns.org/api' /app/build/client
curl -I https://myhis.dpdns.org/
curl -I https://myhis.dpdns.org/api/health
```

Setelah deployment, muat ulang halaman di browser. Jika tampilan masih lama,
periksa file CSS pada tab Network dan pastikan bundle yang dilayani berisi
perubahan terbaru. Peringatan preload CSS yang belum dipakai tidak dengan
sendirinya menandakan build gagal.

Nginx menerima trafik backend pada port `3000` dan membaginya secara round-robin.
Frontend tetap satu container pada port `5173`. Untuk menjalankan tiga backend:

```sh
docker compose --env-file .env.production up -d --build --scale backend=3 --wait
```

Ubah jumlahnya kapan saja, misalnya menjadi lima atau kembali satu:

```sh
docker compose --env-file .env.production up -d --scale backend=5 --wait
docker compose --env-file .env.production up -d --scale backend=1 --wait
docker compose --env-file .env.production ps backend
docker compose --env-file .env.production exec nginx nginx -t
```

Ganti angka sesuai kebutuhan. Tidak perlu mengedit konfigurasi atau reload Nginx:
[upstream resolve](https://nginx.org/en/docs/http/ngx_http_upstream_module.html#server)
memperbarui alamat backend melalui DNS Docker dengan cache 5 detik.
Semua replika berbagi database, upload, dan arsip laporan yang sama.
Upload diteruskan ke backend; [WebSocket](https://nginx.org/en/docs/http/websocket.html)
juga diteruskan melalui Nginx. Koneksi WebSocket pada replika yang dihentikan
akan tersambung ulang melalui mekanisme reconnect frontend.

Setiap sesi browser memakai satu koneksi `/ws/notifications`. Event perubahan
diteruskan antar-replika melalui PostgreSQL `LISTEN/NOTIFY` pada database bersama;
tidak memerlukan layanan pub/sub tambahan. Workspace, laporan, Zoom, pekerjaan,
karyawan/profil, cuti, absensi, checklist dokumen, dan status baca notifikasi
memuat ulang data terkait melalui API tanpa reload halaman. Penerima event
dibatasi sesuai akses fitur; lokasi dan data pribadi tetap diambil melalui API
yang memeriksa hak akses. Reconnect, tab yang kembali aktif, dan pemeriksaan
setiap 30 detik memulihkan event yang terlewat. Draf formulir tetap dipertahankan.

## Konfigurasi lokal dan penyimpanan

`backend/.env` opsional untuk pengaturan aplikasi/SMTP. Compose mengganti
`DATABASE_URL`, port, origin, dan direktori penyimpanan agar sesuai container.
Konfigurasi default menggunakan HTTP lokal; pastikan `APP_ENV` bukan `production`
dan `COOKIE_SECURE` bukan `true` untuk login melalui HTTP.

Untuk akses dari komputer lain, buat `.env` di root (jangan commit):

```dotenv
FRONTEND_ORIGIN=http://192.168.1.10:5173
VITE_API_URL=http://192.168.1.10:3000
POSTGRES_PASSWORD=ganti-password-lokal
```

Ganti IP sesuai host Docker, lalu jalankan ulang `docker compose up -d --build`.
`VITE_API_URL` digunakan saat build dan harus bisa dijangkau browser.
Password bawaan hanya untuk penggunaan lokal. Untuk password kustom, gunakan
karakter tanpa spasi, kutip tunggal, atau backslash karena dipakai dalam DSN PostgreSQL.
Mengubah password di `.env` tidak mengganti password database yang sudah terbentuk.
Untuk HTTPS, sesuaikan kedua URL dan aktifkan `COOKIE_SECURE=true` di `backend/.env`.

Database, upload, dan arsip laporan disimpan dalam named volume. File lama di
`backend/upload` dan `backend/storage` tidak disalin otomatis ke volume baru.

```sh
docker compose logs -f
docker compose down
```

`down` mempertahankan data; `down -v` menghapus seluruh volume beserta datanya.

Frontend memakai [adapter Node SvelteKit](https://svelte.dev/docs/kit/adapter-node).
Urutan startup mengikuti [health check Compose](https://docs.docker.com/compose/how-tos/startup-order/).

### Friday weekly-period cutover (2026-10-30)

This release changes weekly report labels to Friday–Friday. The closing Friday remains editable until Saturday 00:00 WIB. The first transition label is 30 October–6 November 2026; the next label is 6–13 November. Report assignment changes only at Saturday 00:00 WIB, so overlapping labels do not duplicate submissions.

Do not use a rolling deployment for this cutover. Old backend replicas use a different assignment rule and can overwrite the database trigger during startup.

1. Back up the production database and archive/PDF storage. Record the currently deployed commit. Verify the backup can be restored before proceeding.
2. Stop **all** old backend replicas and lifecycle workers, and block report writes. Keep them stopped throughout migration and verification. Do not start an old replica against the migrated database.
3. Start one new backend instance. Startup runs the migration in the schema transaction under advisory locks before lifecycle workers start. On any error, the transaction rolls back and startup fails; do not bypass the error or delete the migration marker.
4. Verify `weekly_period_migrations` contains `2026-10-30-friday-report-period-v1`. Review `weekly_period_migration_reports` for original and migrated week/number assignments. Unarchived rows previously keyed 26 October or 2 November move to 30 October. IDs, authors, job references, content and timestamps remain unchanged. Rows represented by any archive, including pending/failed archives or snapshot IDs with another period key, stay untouched.
5. Confirm migrated report counts and numbering against the backup, inspect historical archives, and confirm the current label and Saturday cutoff. Start the remaining replicas using the same release, then reopen report writes.

If eligible rows remain on or after **7 November 2026 00:00 WIB**, or an affected division already has a 30 October archive, startup aborts for manual reconciliation. Empty/fresh databases can record the migration without moving rows. Repeated startup after a successful migration does nothing.

Number collisions are resolved in completion-time/ID order within the existing job scope (or division/category for legacy rows). Available numbers stay unchanged; collisions append above the highest existing/candidate number. Target counters are rebuilt without lowering existing counters. Empty affected source counters are removed; archived periods and unrelated counters remain unchanged.

Rollback requires downtime: stop every new backend and worker, keep writes blocked, and restore the verified pre-cutover database plus matching archive storage before starting the old release. The migration ledger is an audit/reconciliation aid, not an automatic down migration. Do not blindly restore its original keys/numbers after new writes or archives: that could collide with new reports or invalidate immutable snapshots. If writes have resumed, reconcile against the backup and ledger before any rollback.

### One-time weekly recovery: archive the selected current batch

This recovery is an explicit exception for the current batch across **all divisions**. It moves the selected, unarchived `2026-10-30` working rows to the `2026-10-23` key, then uses the normal snapshot, PDF verification, finalization, and reset path at the real current time. History labels this batch **23–30 October 2026**, including selected reports completed after 30 October. Original completion timestamps, authors, content, and job references remain intact. Review this intentionally exceptional label before applying.

The default command only previews the selected row count and fingerprint. Applying requires both exact values. A recovery ledger retains the selected IDs, original assignments, and the batch fingerprint. Retry the same batch after a failure; it must never collect newly entered work. Existing source or target archives cause a safe refusal rather than editing history. A changed preview requires investigation and a fresh operator review, not automatic acceptance.

Run these commands on the VPS from the deployed repository directory. Keep all backend replicas, other lifecycle workers, and report writes stopped until verification finishes. Do not use a rolling deployment or change the server clock.

1. Record the deployed commit and replica count. Pull the recovery release, then stop every backend replica. Stop any separately managed backend/worker process as well.

   ```sh
   set -eu
   git rev-parse HEAD
   docker compose --env-file .env.production ps backend
   git pull --ff-only origin production
   docker compose --env-file .env.production stop backend
   docker compose --env-file .env.production ps backend
   ```
2. Back up the database and matching PDF storage while writes remain blocked. Use a new directory and protect the backups. Verify the dump listing and archive listing, and confirm a restore to a separate disposable database works before applying recovery.

   ```sh
   umask 077
   recovery_backup="weekly-recovery-backup-$(date +%Y%m%d-%H%M%S)"
   mkdir "$recovery_backup"
   docker compose --env-file .env.production exec -T db pg_dump -U my_ple -d my_ple -Fc > "$recovery_backup/database.dump"
   docker compose --env-file .env.production run --rm --no-deps -T --entrypoint tar backend -C /app/storage -czf - weekly-reports > "$recovery_backup/weekly-reports.tar.gz"
   docker compose --env-file .env.production exec -T db pg_restore --list < "$recovery_backup/database.dump"
   tar -tzf "$recovery_backup/weekly-reports.tar.gz"
   ```
3. Create a temporary recovery service. It inherits the production database/environment and named storage volumes, but builds a separate image. The normal backend image remains unchanged. The recovery process runs as the same UID 10001 and needs write access to the existing reports directory; fix an ownership problem on that directory deliberately rather than running the recovery as root.

   ```sh
   cat > .weekly-recovery.override.yaml <<'YAML'
   services:
     weekly-recovery:
       extends:
         file: compose.yaml
         service: backend
       image: my-ple-weekly-recovery:local
       build:
         context: ./backend
         args:
           GO_PACKAGE: ./cmd/weekly-recovery
       profiles: [recovery]
       restart: "no"
       healthcheck:
         disable: true
   YAML
   docker compose --env-file .env.production -f compose.yaml -f .weekly-recovery.override.yaml --profile recovery config --quiet
   docker compose --env-file .env.production -f compose.yaml -f .weekly-recovery.override.yaml --profile recovery build weekly-recovery
   ```
4. Preview, inspect the count/divisions and fingerprint, then apply with those exact values. Replace `COUNT_FROM_PREVIEW` and `FINGERPRINT_FROM_PREVIEW`; never fabricate them or reuse values from a different batch.

   ```sh
   docker compose --env-file .env.production -f compose.yaml -f .weekly-recovery.override.yaml --profile recovery run --rm --no-deps -T weekly-recovery
   docker compose --env-file .env.production -f compose.yaml -f .weekly-recovery.override.yaml --profile recovery run --rm --no-deps -T weekly-recovery backend -apply -expected-count COUNT_FROM_PREVIEW -fingerprint FINGERPRINT_FROM_PREVIEW
   ```

   Preview does not run schema migration or start lifecycle workers. Apply is bounded to the recovery ledger, with a 10-minute timeout. A nonzero exit or partial failure means **keep writes stopped**. Resolve the reported PDF/storage/database problem, then retry with the same count and fingerprint. Do not delete the ledger, manually delete reports, or trigger the broad weekly worker to complete this recovery.
5. Require a successful apply result for every selected division. Verify that every selected archive is finalized, its stored PDF checksum is valid, and no selected source report remains; then open the generated PDFs and confirm the selected totals and exceptional 23–30 October label. Re-running preview/apply for the same completed batch must remain idempotent and must not sweep new work. Management delivery records are queued through the normal path; this recovery command does not send email. Ordinary workers may send those queued notifications after restart.

   ```sh
   docker compose --env-file .env.production exec -T db psql -U my_ple -d my_ple -v ON_ERROR_STOP=1 <<'SQL'
   SELECT count(*) AS selected, count(r.id) AS remaining,
          count(*) FILTER (WHERE EXISTS (
            SELECT 1 FROM weekly_report_archives a
            WHERE a.primary_division=m.primary_division
              AND (a.week_start AT TIME ZONE 'Asia/Jakarta')::date=m.recovered_week
              AND a.status='finalized' AND a.pdf_sha256<>'' AND a.reset_at IS NOT NULL
              AND EXISTS (SELECT 1 FROM jsonb_array_elements(a.snapshot) item WHERE item->>'id'=m.report_id::text)
          )) AS finalized_and_reset
   FROM weekly_report_recovery_rows m LEFT JOIN reports r ON r.id=m.report_id
   WHERE m.recovery_name='2026-10-31-missed-week-recovery-v1';
   SELECT a.id,a.primary_division,a.pdf_storage_key,a.pdf_sha256,a.status,a.reset_at
   FROM weekly_report_archives a
   WHERE EXISTS (SELECT 1 FROM weekly_report_recovery_rows m
     WHERE m.recovery_name='2026-10-31-missed-week-recovery-v1'
       AND m.primary_division=a.primary_division
       AND m.recovered_week=(a.week_start AT TIME ZONE 'Asia/Jakarta')::date);
   SQL
   docker compose --env-file .env.production run --rm --no-deps -T --entrypoint sha256sum backend /app/storage/weekly-reports/2026/ARCHIVE_ID_FROM_RESULT.pdf
   ```

   Require `selected` to equal the reviewed count, `remaining=0`, and `finalized_and_reset=selected`. For each returned archive, replace `ARCHIVE_ID_FROM_RESULT` in the checksum command and compare with `pdf_sha256`. Do not restart on a missing PDF, mismatched checksum, or count discrepancy.
6. Restart the normal production backend image with the **previously recorded replica count** (the example uses three), verify health, then reopen report writes and inspect History. Do not start the recovery image as the regular backend.

   ```sh
   docker compose --env-file .env.production up -d --no-deps --scale backend=3 --wait backend
   docker compose --env-file .env.production ps backend
   docker compose --env-file .env.production logs --tail=100 backend
   rm -- .weekly-recovery.override.yaml
   ```

Keep the protected backups and recovery ledger for reconciliation. If rollback is required, keep every backend stopped and restore the matching pre-recovery database and PDF storage together. Once new writes or email delivery have occurred, reconcile them first; a blind restore can discard new work or cause duplicate notifications.
