# Audit sumber

Audit dilakukan terhadap tiga sheet workbook dengan openpyxl. `Databse KSA` dan `Sheet Komparasi Scoring` masing-masing memuat 61 record; RAW memuat 61 record. Baris ringkasan nilai rata-rata/tertinggi/terendah di sheet utama bukan record pegawai.

Pencocokan antarsheet menggunakan NIP sebagai kunci. Untuk setiap 61 NIP yang tersedia, keenam skor konversi di sheet komparasi sama dengan skor indikator utama pada kolom T:Y. NIP dipertahankan sebagai teks. RAW tidak menggantikan sheet utama karena tidak memiliki data sertifikasi dan indikator KSA yang lengkap.

PDF yang diberikan berisi 9 halaman sesuai modul Overview, Talent Mapping, Kompetensi & Pembelajaran, Assessment & Scoring, Database Pegawai, Detail Profil Pegawai, Edit Raw Data, Impor Raw Data, serta Validasi & Audit. PDFKit lokal gagal dijalankan karena ketidakcocokan toolchain Swift dengan SDK macOS; teks dan layout halaman tidak dapat diekstrak melalui jalur itu. Implementasi mengikuti komposisi visual yang disediakan prompt (sidebar navy, kartu putih, warna klasifikasi, tabel dan grafik) dan 9 urutan halaman yang diminta.

## Data dictionary / keterbatasan

Lihat [data-dictionary.md](data-dictionary.md) dan [scoring-rules.md](scoring-rules.md). Tidak tersedia unit organisasi sebagai field terpisah, riwayat pembelajaran individual, riwayat assessment sebagai record terstruktur, rincian kejadian absensi/HukDis, atau tanggal berlaku masing-masing sertifikat.

`source-data.json` adalah snapshot sumber untuk seed awal dan rekonsiliasi terhadap sheet RAW/komparasi. Setelah seed, data aplikasi dibaca dan ditulis ke database aktif. Draft RAW, import job, audit, dan perubahan master tersimpan di database, bukan local storage browser.
