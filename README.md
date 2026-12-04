# Dasbor KSA

Aplikasi analitik deskriptif internal untuk mengelola dan mengeksplorasi data pegawai serta penilaian KSA. Sistem memakai frontend React/Vite, API Go, dan satu database aktif: PostgreSQL atau SQLite. Setelah seed awal, data operasional dibaca dan ditulis pada database terpilih.

## Docker dan deployment

1. Salin `.env.example` ke `.env` dan ganti semua secret contoh.
2. Untuk PostgreSQL, samakan password pada `POSTGRES_PASSWORD` dan `DATABASE_URL_DOCKER`. Gunakan password acak berbentuk hex agar aman dipakai dalam URL.
3. Jalankan `sh scripts/deploy.sh postgres`.
4. Buka `http://localhost:8088` (sesuaikan dengan `APP_PORT`).

Untuk SQLite dalam container, jalankan `sh scripts/deploy.sh sqlite`. PostgreSQL tidak dijalankan dalam mode ini. API tersedia pada loopback `127.0.0.1:8081`, database PostgreSQL pada loopback `127.0.0.1:5432`, sedangkan frontend pada port `APP_PORT` (default 8088). Atur port melalui `.env` bila bentrok.

Frontend berjalan sebagai service Node.js yang menyajikan hasil build Vite dan meneruskan request `/api` ke service Go pada jaringan Compose. Nginx tidak digunakan. Container API dan frontend berjalan non-root; Compose menyediakan healthcheck, restart policy, dan volume data persisten. `scripts/deploy.sh` membangun lalu menunggu healthcheck kedua service.

Seed awal berjalan otomatis saat database masih kosong, memakai `source-data.json`. Jangan commit `.env` atau memakai secret contoh di deployment. `docker compose down` tidak menghapus volume. Hindari `docker compose down -v` kecuali memang ingin menghapus database.

## Pengembangan lokal

Terminal pertama:

```sh
cd backend
DATABASE_DRIVER=sqlite SQLITE_PATH=./data/ksa.db SEED_FILE=../source-data.json API_ADDR=127.0.0.1:8081 JWT_SECRET='secret-lokal-minimal-32-karakter' ADMIN_USERNAME=admin ADMIN_PASSWORD='ganti-password-lokal' go run .
```

Terminal kedua:

```sh
cd frontend
npm ci
API_PROXY_TARGET=http://localhost:8081 npm run dev -- --host 127.0.0.1
```

Buka `http://127.0.0.1:5173`. Secret pada contoh ini hanya untuk pengembangan lokal.

## Modul

- Ikhtisar KSA dengan distribusi, ukuran statistik, delapan indikator, cakupan data, perbandingan komponen, dan hasil asesmen faktual dari database aktif.
- Data Quality & Completeness untuk denominator indikator, kelengkapan identitas, rentang valid, konsistensi rumus, duplikasi nama, dan kebaruan data.
- Pemetaan kategori, daftar pegawai dengan pencarian/filter/pengurutan, pagination, ekspor CSV/XLSX seluruh hasil filter, dan profil individual.
- Profil pegawai dengan delapan indikator, grafik jaring, pembanding populasi, perhitungan K/S/A, persentil, dan histori snapshot scoring.
- Riwayat KSA semesteran: impor dapat mencatat snapshot per Tahun/Semester, menjaga versi kriteria, membandingkan tren rerata K/S/A dan delapan indikator, serta menelusuri nilai tiap pegawai tanpa menimpa semester sebelumnya.
- Edit manual seluruh field yang tersedia; perubahan langsung tersimpan pada master database dan skor dihitung ulang.
- Impor CSV/XLSX dengan pilih sheet, mapping otomatis/manual per kelompok field, preview pemetaan, validasi baris, mode tambah/perbarui, laporan, lalu simpan langsung ke database dengan perhitungan KSA terbaru.
- Data Induk menampilkan record database, mendukung edit manual lengkap, tambah pegawai, hapus pilihan, dan hapus semua dengan konfirmasi administrator.
- Sinkronisasi Google Sheets manual dua arah (Pull/Push), OAuth browser, status dan riwayat sinkronisasi. Kredensial client ID dan API key dibaca dari environment frontend.
- Laporan lengkap/custom yang siap dicetak atau disimpan sebagai PDF, backup dan pemulihan seluruh tabel database khusus administrator, serta status sinkronisasi Sheets di topbar.
- Profil akun dan perubahan kata sandi, serta pengelolaan akun administrator dengan pengaturan peran dan reset kata sandi.
- Rekonsiliasi terhadap snapshot sheet RAW/komparasi, cek formula, temuan, audit, autentikasi JWT, bcrypt, dan role administrator/pengelola/pembaca.

## Indikator penilaian

| Kolom | Indikator | Komponen |
|---|---|---|
| T | Pembelajaran eligible | K · Pembelajaran |
| U | Ragam jabatan | K · Pembelajaran |
| V | Jumlah unit | K · Pembelajaran |
| W | Hasil asesmen | S · Asesmen dan kinerja |
| X | Nilai kinerja | S · Asesmen dan kinerja |
| Y | Sertifikasi eligible jabatan saat ini | S · Asesmen dan kinerja |
| Z | Absensi | A · Absensi dan Hukuman Disiplin |
| AA | Hukuman Disiplin aktif | A · Absensi dan Hukuman Disiplin |

Rumus penilaian: K=AVERAGE(T:V), S=AVERAGE(W:Y), A=AVERAGE(Z:AA), lalu nilai akhir `K×0,4 + S×0,4 + A×0,2`. Nilai kosong diabaikan. Nilai kinerja X dapat mencapai 150; nilai tertinggi pada data awal 125. Predikat kinerja A/B/C/D dikonversi menjadi 150/125/100/85 dan dirata-ratakan antarsemester. Kategori I ≥85, II ≥65 dan <85, III <65. Rincian ada di [aturan penilaian](docs/scoring-rules.md).

Data awal tidak menyediakan unit organisasi terpisah, detail riwayat per kegiatan, tanggal berlaku sertifikat per pegawai, atau rincian kejadian absensi/Hukuman Disiplin. Aplikasi tidak mengarang data tersebut; lihat [audit sumber](docs/source-audit.md), [audit analitik](docs/analytics-audit.md), dan [data dictionary](docs/data-dictionary.md).

### Periode penilaian semesteran

Data awal Excel tidak menetapkan satu Tahun/Semester penilaian, sehingga tidak diberi tanggal periode secara otomatis. Untuk hasil semester berikutnya, aktifkan **Simpan Sebagai Periode KSA** saat impor dan pilih Tahun serta Semester. Data master diperbarui menjadi kondisi terbaru, sementara snapshot periode menyimpan seluruh indikator, nilai K/S/A, nilai akhir, hasil asesmen, predikat kinerja, dan versi kriteria. Impor ulang ke periode yang sama memperbarui snapshot pegawai terkait di periode itu; periode lain tetap tersimpan. Satu periode tidak dapat mencampur versi rumus yang berbeda.

## Audit analitik

Lihat [temuan audit, formula, cakupan, dan batasan analitik](docs/analytics-audit.md). Aplikasi menyajikan hasil deskriptif; tidak memberikan rekomendasi tindakan kepegawaian.

## Dokumen teknis dan verifikasi

- [REST API](docs/api.md) · [OpenAPI](backend/docs/openapi.yaml) · [arsitektur](docs/architecture.md)
- [Deployment](docs/deployment.md) · [pengelolaan laporan dan cadangan data](docs/data-management.md) · [audit sumber](docs/source-audit.md) · [data dictionary](docs/data-dictionary.md)

```sh
cd backend && go test ./...
cd frontend && npm test -- --run && npm run build
# Setelah .env disiapkan:
docker compose config -q
```
