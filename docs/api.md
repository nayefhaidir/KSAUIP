# REST API

Semua endpoint API memakai prefix `/api/v1`. Selain login, endpoint memerlukan `Authorization: Bearer <JWT>`. Error JSON memakai `{ "error": "..." }`. Role `viewer` hanya membaca; pengelola SDM mengelola data, RAW, impor, dan validasi; administrator juga mengelola pengguna, menghapus data, dan mengubah versi kriteria.

Respons pegawai menyediakan `assessmentAttended` dan `assessmentDate` untuk riwayat asesmen, `performanceRatings` untuk dua predikat semester, serta `certificationItems` untuk daftar sertifikasi. Nilai kinerja X dihitung dari predikat semester A/B/C/D (150/125/100/85), dan `certCount` dihitung dari jumlah item sertifikasi. Ikhtisar menghitung rata-rata serta cakupan tiap indikator dan menampilkan hasil asesmen yang belum tercatat sebagai kategori tersendiri.

| Endpoint | Method | Keterangan |
|---|---|---|
| `/auth/login` | POST | Login dan penerbitan JWT; login dicatat |
| `/auth/me` | GET | Identitas sesi aktif |
| `/auth/me` | PATCH | Perbarui nama pengguna dan opsional kata sandi (verifikasi kata sandi lama) |
| `/auth/password` | POST | Ganti kata sandi terautentikasi (endpoint kompatibilitas) |
| `/auth/logout` | POST | Catat logout; token JWT tetap berlaku hingga kedaluwarsa, klien menghapus sesi lokal |
| `/dashboard/overview` | GET | Ringkasan statistik, cakupan, denominator, periode, pembaruan terakhir, dan statistik deskriptif |
| `/dashboard/assessment-results` | GET | Distribusi hasil asesmen tercatat; nilai tidak tersedia dihitung terpisah |
| `/data-quality/summary` | GET | Kelengkapan, validitas indikator, konsistensi formula, duplikasi nama/NIP, dan kebaruan |
| `/dashboard/classification`, `/dashboard/indicators` | GET | Klasifikasi pegawai dan rerata komponen KSA |
| `/assessment-periods` | GET | Periode semesteran, rerata K/S/A, nilai akhir, cakupan, sebaran kategori, dan rerata indikator |
| `/assessment-periods/{id}` | GET | Snapshot seluruh pegawai dan indikator T–AA pada periode terpilih |
| `/talent/classification`, `/talent/employees` | GET | Ringkasan kelompok dan pegawai |
| `/employees` | GET, POST | Daftar dan tambah pegawai; filter `q`, `position`, `classification`, `page`, `limit`, `sort` |
| `/employees/positions` | GET | Daftar jabatan unik untuk filter eksplorasi; sumber tidak menyediakan unit organisasi |
| `/employees/bulk-delete` | POST | Hapus record terpilih atau hapus semua dengan konfirmasi frasa; administrator saja |
| `/employees/{id}` | GET, PUT, DELETE | Detail, edit dan hitung ulang, hapus lunak (administrator) |
| `/employees/{id}/scoring` | GET | Perhitungan, sumber, dan snapshot scoring |
| `/employees/{id}/history` | GET | Audit perubahan pegawai |
| `/employees/{id}/period-history` | GET | Snapshot semesteran individu: komponen, delapan indikator, asesmen, kinerja, dan versi kriteria |
| `/employees/export?format=csv\|xlsx` | GET | Ekspor seluruh field master sesuai filter dan urutan |
| `/scoring/criteria` | GET, POST | Versi kriteria aktif/historis; hanya administrator dapat membuat versi |
| `/scoring/summary`, `/scoring/recalculate` | GET, POST | Ringkasan dan kalkulasi ulang |
| `/raw-data` | GET, POST | Daftar RAW/draft dan buat draft |
| `/raw-data/{id}` | PUT, DELETE | Edit draft atau hapus baris (administrator) |
| `/raw-data/{id}/publish` | POST | Publikasi setelah validasi terbaru dan tanpa blocker |
| `/raw-data/publish-batch` | POST | Jalankan validasi sekali, lalu terbitkan sekumpulan draft yang lolos; hasil menyertakan jumlah terbit dan ID yang tertahan |
| `/import/upload` | POST multipart | Unggah XLSX/CSV maksimal 20 MB; pilih sheet dan dapatkan preview/mapping |
| `/import/{id}/validate`, `/commit`, `/preview`, `/report` | POST, GET, GET, GET | Validasi, tulis langsung ke database dengan hitung ulang KSA, ringkasan job, dan laporan CSV. `validate` dan `commit` dapat menerima `periodYear` serta `semester` (1 atau 2) untuk menyimpan snapshot periode; keduanya harus sama dengan nilai pada validasi |
| `/validation/findings`, `/validation/run` | GET, POST | Temuan aktif dan rekonsiliasi ulang (pengelola/admin) |
| `/validation/findings/{id}` | PATCH | Dispensasi temuan blocker oleh administrator dengan alasan audit |
| `/audit-logs` | GET | Maksimal 500 aktivitas terbaru |
| `/data/backup` | GET | Unduh snapshot JSON seluruh tabel aplikasi; administrator saja |
| `/data/restore` | POST | Validasi dan pulihkan snapshot JSON dalam transaksi; administrator saja |
| `/users` | GET, POST | Daftar dan buat akun (administrator) |
| `/users/{id}` | PATCH, DELETE | Ubah nama/peran/reset kata sandi atau hapus akun; administrator terakhir terlindungi |
| `/integrations/google/status` | GET, POST | Status terakhir (semua role) dan pencatatan hasil sinkronisasi Sheets (pengelola/admin) |
| `/integrations/google/employees` | GET | Snapshot seluruh pegawai untuk Push |
| `/integrations/google/pull` | POST | Upsert rows Sheets berdasarkan NIP dan hitung ulang indikator |

`GET /health` adalah probe health dasar dan tidak memerlukan JWT. Detail skema OpenAPI tersedia di [backend/docs/openapi.yaml](../backend/docs/openapi.yaml); kode API adalah acuan jika dokumen skema belum mencakup suatu route.

Kunci periode berbentuk `YYYY-S1` atau `YYYY-S2`. Snapshot menyimpan versi rumus yang dipakai. Impor ulang dengan kriteria yang berbeda ditolak agar satu semester tidak mencampur hasil dari rumus berbeda. Data awal yang tidak memiliki Tahun/Semester tetap hanya menjadi master terkini sampai pengguna mengimpornya sebagai periode yang diketahui.
