# Audit: idlanyor/material-dashboard-react-nodejs

Diaudit 13 Des 2026 dari repo publik, commit `22f7ef0` ("fixed password reset vulnerability"), 76 commit.
Isi repo: `node-api/` (Express + MongoDB, JSON:API) dan `material-react-app/` (Create React App, Material Dashboard 2 dari Creative Tim).

Nilai rahasia sengaja **tidak** ditulis di dokumen ini, hanya lokasinya.

## 1. Kritis

| # | Temuan | Lokasi | Dampak |
|---|---|---|---|
| 1 | **Rahasia ter-commit di riwayat git.** File `node-api/ecosystem.config.json` berisi user dan password MongoDB, user dan password Mailtrap, dan JWT secret. Ditambahkan di commit `0906444` (31 Mar 2023), dihapus di `5ffb17f` (7 Apr 2023), tapi masih bisa dibaca dari riwayat. | riwayat git | Siapa pun yang clone repo bisa memakai kredensial itu. **Ganti (rotate) semua kredensial tersebut**, lalu bersihkan riwayat (git filter-repo / BFG) kalau repo tetap publik. |
| 2 | **Token JWT bisa dipalsukan.** `jwt.sign` memakai string tetap `"token"`, sementara verifikasi memakai `JWT_SECRET`, dan `.env.example` mengisi `JWT_SECRET="token"`. | `node-api/src/services/auth/index.js`, `.env.example` | Dengan konfigurasi contoh, siapa pun bisa membuat token sendiri untuk user mana pun. Kalau secret diganti, login malah rusak karena sign dan verify beda kunci. |
| 3 | **Reset password rusak dan tidak aman.** Handler `/password-reset` memakai variabel `foundToken` yang tidak pernah didefinisikan, jadi setiap panggilan melempar `ReferenceError` (unhandled rejection bisa mematikan proses Node). Token reset tidak pernah dicek kecocokan maupun masa berlakunya. Commit terakhir yang berjudul "fixed password reset vulnerability" justru memasukkan bug ini. | `node-api/src/services/auth/index.js` | Fitur reset tidak berfungsi; kalau diperbaiki seadanya, siapa pun bisa reset password orang lain. |

## 2. Tinggi

- **Enumerasi user**: login membedakan "email tidak ada" vs "password salah", dan forgot-password memberi respons berbeda untuk email yang tidak terdaftar.
- **Tidak ada rate limit** di login, register, forgot, reset (brute force dan spam email).
- **Body rusak bikin crash**: `req.body.data.attributes` dibaca tanpa pengecekan, jadi JSON yang tidak sesuai melempar TypeError di handler async tanpa try/catch.
- **PATCH /me**: cek panjang password membandingkan string dengan angka (selalu lolos/gagal tak terduga), ganti email tanpa cek duplikat, tidak ada validasi format email, tidak ada index unik email di MongoDB.
- **CORS**: origin yang ditolak berakhir sebagai error 500, bukan penolakan biasa.

## 3. Sedang / rendah

- Link reset di email tidak di-encode (email dengan `+` atau `&` rusak) dan dirangkai langsung ke HTML.
- `/password-forgot` mengirim body pada status 204.
- String cron punya tanda kutip nyasar; reseed database berjalan di jadwal yang salah.
- ID profil diambil dengan hack `substring(4, 8)` dari ObjectId.
- Riwayat lama juga memuat password contoh database dan secret sesi bawaan template (konfigurasi lokal/contoh, bukan kredensial produksi, tapi sebaiknya tidak dipakai).
- Dependensi tak terpakai: `mysql`, `mysql2`, `pg`, `sequelize`, `sequelize-cli`, babel; `nodemon` ada di dependencies produksi; route `users` tidak dipakai.

## 4. Frontend

- Create React App (`react-scripts` 5) sudah deprecated dan tidak dirawat; React 18, MUI 5, `react-table` 7 (tidak mendukung React 19), `react-helmet` tidak dirawat.
- Interceptor axios ditambahkan ulang setiap render `App`, jadi menumpuk.
- Header request `Access-Control-Allow-Credentials` dikirim dari browser (tidak ada gunanya, itu header respons).
- `MDInput` mengabaikan prop `disabled`; beberapa input menerima objek `form` di `inputProps`.
- Halaman login/register/reset crash kalau server mengembalikan error tanpa `errors.password[0]`.
- Redirect auth berkedip (state awal tidak dibaca dari localStorage).

## 5. Fitur yang dipetakan

API: `POST /login`, `/register`, `/logout`, `/password-forgot`, `/password-reset`, `GET /me`, `PATCH /me`, halaman landing `/`, seed admin `admin@jsonapi.com` / `secret` dan reseed terjadwal.
Frontend: dashboard, tables, billing, notifications, profile, user profile (edit), RTL, sign in/up, lupa dan reset password, dark mode, configurator.

Semua fitur di atas ada di versi Go + React Vite.

## 6. Status perbaikan di repo ini

| Temuan | Status | Perbaikan dan tesnya |
|---|---|---|
| 1. Rahasia di riwayat git repo lama | Sebagian | Repo ini dimulai dari riwayat bersih dan tidak memuat rahasia apa pun; `.env` di-ignore. Kredensial lama tetap harus diganti oleh pemiliknya di MongoDB dan Mailtrap, dan riwayat repo lama tidak diubah. |
| 2. JWT bisa dipalsukan | Selesai | Sign dan verify memakai `JWT_SECRET` yang sama, server menolak start tanpa secret yang layak, hanya HS256, `exp` wajib (`internal/auth/token_test.go`, `internal/config`). |
| 3. Reset password rusak | Selesai | Token acak 32 byte, disimpan sebagai hash, sekali pakai, kedaluwarsa, token login lama ditolak setelah ganti password (`internal/httpapi/api_test.go`). |
| Enumerasi user | Selesai | Pesan login salah selalu sama, forgot selalu 204. |
| Tanpa rate limit | Selesai | 10 request/menit per IP di login, register, forgot, reset. |
| Body rusak bikin crash | Selesai | JSON rusak dijawab 400, batas body 1 MB, recoverer untuk panic. |
| PATCH /me | Selesai | Validasi panjang password dan format email, email unik (index MongoDB + cek di handler). |
| CORS jadi 500 | Selesai | Whitelist origin; origin lain tidak mendapat header CORS. |
| Link reset tidak di-encode | Selesai | Query di-encode, link di-escape di HTML, alamat penerima divalidasi (`internal/mail/mail_test.go`). |
| 204 dengan body, cron, hack ID, dependensi tak terpakai | Selesai | Ditulis ulang di Go tanpa dependensi SQL; reseed memakai `SCHEDULE_HOUR`. |
| Frontend (CRA, interceptor, MDInput, crash error, redirect) | Selesai | Vite 8.4.2, React 19.3.1, MUI 9.6.0, React Router 8.5.4 (versi terbaru di npm per 13 Des 2026), `npm audit` 0 kerentanan. |

Belum diuji di sini: koneksi ke MongoDB sungguhan, jalan di browser sungguhan, dan `govulncheck`.
