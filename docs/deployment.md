# Deployment

## PostgreSQL melalui Compose

1. `cp .env.example .env`.
2. Ganti `POSTGRES_PASSWORD`, samakan nilainya dengan bagian password pada `DATABASE_URL_DOCKER`, lalu ganti `ADMIN_PASSWORD` (minimal 12 karakter) dan `JWT_SECRET` (minimal 32 karakter acak). Gunakan password PostgreSQL berupa karakter hex acak agar aman di URL.
3. Jalankan `sh scripts/deploy.sh postgres`.
4. Buka `APP_ORIGIN` (default `http://localhost:8088`). Skrip menunggu healthcheck API/frontend dan memeriksa keduanya sebelum menampilkan status.

Service terdiri dari `db` (PostgreSQL), `api` (Go), dan `frontend` (Node.js menyajikan build Vite). API dipublikasikan hanya pada loopback host `127.0.0.1:${API_PORT:-8081}`, PostgreSQL pada `127.0.0.1:${POSTGRES_PORT:-5432}`, dan frontend pada `${APP_PORT:-8088}`. Frontend meneruskan `/api` pada jaringan privat Compose ke API, sehingga browser tetap memakai satu origin. Tidak ada Nginx.

Database persisten pada named volume `postgres_data`; `api_data` disiapkan untuk berkas runtime API. Container frontend/API berjalan non-root. Restart policy dan healthcheck terpasang. Jangan commit `.env` atau memakai nilai contoh pada server deployment.

## SQLite melalui Compose

Gunakan `sh scripts/deploy.sh sqlite`. Mode ini menggunakan `docker-compose.sqlite.yml`, tidak menjalankan PostgreSQL, dan menyimpan SQLite pada volume `api_data`. Pilih satu mode saja per deployment. SQLite sesuai untuk single-instance; jangan menjalankan beberapa replica API pada satu file database.

## Seed dan volume

Pada startup pertama, API membuat skema lewat GORM AutoMigrate, membuat akun awal dari environment, lalu seed data dari `source-data.json` jika database belum berisi pegawai. Perubahan berikutnya tersimpan di database aktif. `docker compose down` mempertahankan named volume. Jangan memakai `docker compose down -v` kecuali data memang akan dihapus. Buat backup database sebelum perubahan infrastruktur atau pembaruan besar.
