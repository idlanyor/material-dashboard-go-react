# Material Dashboard: Go API + React (Vite)

Tulis ulang dari `idlanyor/material-dashboard-react-nodejs` (commit `22f7ef0`).
Hasil audit repo asli: lihat [AUDIT.md](AUDIT.md).

- `backend/`: Go 1.27, `net/http` standar, MongoDB driver v2, JWT (HS256), bcrypt. Endpoint dan format JSON:API sama dengan `node-api`.
- `frontend/`: React 19.3, Vite 8.4, MUI 9.6, React Router 8.5. Tampilan dan halaman sama dengan `material-react-app`.

## Menjalankan

```bash
# Backend (tanpa database, data hilang saat restart)
cd backend
cp .env.example .env          # isi JWT_SECRET: openssl rand -hex 32
STORE=memory go run ./cmd/api # http://localhost:8080

# Dengan MongoDB: set MONGODB_URI, lalu
go run ./cmd/api seed         # isi admin@jsonapi.com / secret
go run ./cmd/api              # serve

# Frontend
cd frontend
cp .env.example .env
npm install
npm run dev                   # http://localhost:5173, /api diteruskan ke :8080
npm run build                 # hasil di dist/
```

Docker: `docker build -t md-api backend/` (image distroless, user non-root).

## Yang berubah dari versi Node

Perilaku API sengaja dibuat lebih aman; frontend sudah disesuaikan.

- `JWT_SECRET` wajib dan tidak boleh `token`/`secret`; server menolak start tanpa itu. Sign dan verify memakai kunci yang sama.
- Login salah selalu menjawab "These credentials do not match our records." (tidak membocorkan email terdaftar).
- `/password-forgot` selalu 204 tanpa body. Token reset 32 byte acak, disimpan sebagai hash SHA-256, sekali pakai, kedaluwarsa (`RESET_TOKEN_TTL`, default 60 menit). Token JWT lama ditolak setelah password diganti.
- Rate limit 10 request/menit per IP untuk login, register, forgot, reset.
- Validasi email, password 8 sampai 72 karakter, email unik (index MongoDB), email disimpan lowercase.
- Body JSON rusak menjawab 400, tidak crash. CORS memakai whitelist (`CORS_ALLOWED_ORIGINS`).
- Tanpa SMTP, mode `APP_ENV=development` mencatat link reset di log.

## Yang tidak dipindahkan

- `react-table` 7 (tidak mendukung React 19): DataTable ditulis ulang dengan sort, cari dan paginasi sendiri.
- `react-helmet`: diganti tag `<title>`/`<meta>` bawaan React 19.
- `react-github-btn` (tombol bintang GitHub di Configurator): dihapus.
- Dependensi SQL yang tidak pernah dipakai (mysql, pg, sequelize).

## Pengujian yang sudah jalan

- Backend: `go vet`, `go test ./...` dan `go test -race ./...` lulus untuk auth, config, httpapi, mail, seed dan store. Uji store ke MongoDB asli jalan kalau `MONGODB_TEST_URI` di-set; belum diuji ke MongoDB sungguhan.
- Frontend: `vite build` lulus, `npm audit` 0 kerentanan, 14 halaman dirender lewat SSR smoke test tanpa error atau warning React. Belum dicoba di browser sungguhan.
