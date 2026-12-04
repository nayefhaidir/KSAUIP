# Laporan, Backup, dan Pemulihan Data

## Laporan

Halaman **Laporan & Backup** menyediakan:

- **Laporan Lengkap**, mencakup ringkasan KSA, skor pegawai, delapan indikator, data pendukung pegawai, riwayat periode, dan kualitas data.
- **Laporan Custom**, yang mencetak bagian-bagian pilihan.
- **Cetak / Simpan PDF**, yang membuka dialog cetak browser. Pilih printer atau **Save as PDF** untuk menyimpan berkas.

Data laporan dibaca dari API dan mengikuti data database aktif. Cetakan menggunakan orientasi lanskap agar tabel indikator lebih terbaca.

## Backup database

Hanya administrator yang dapat mengunduh cadangan atau memulihkan database. Cadangan JSON berisi seluruh record pada tabel aplikasi, termasuk akun beserta hash kata sandi, data pegawai, periode, riwayat, temuan, dan audit. File ini sensitif; simpan pada media yang memiliki kontrol akses dan jangan membagikannya melalui kanal publik.

Gunakan **Unduh Cadangan Database** sebelum migrasi, pemulihan, atau perubahan data besar. File menyertakan format, versi, waktu pembuatan, daftar tabel, dan jumlah record untuk validasi.

## Pemulihan

1. Pilih file JSON yang dibuat oleh fitur backup Dasbor KSA.
2. Pastikan database target memang harus diganti; data yang ada saat ini akan ditimpa.
3. Ketik `PULIHKAN DATABASE`, lalu pilih **Pulihkan Database**.

Server memvalidasi format, versi, struktur tabel, kolom, dan jumlah record sebelum menulis. Pemulihan berjalan dalam satu transaksi; jika validasi atau penulisan gagal, perubahan diputar balik. Untuk PostgreSQL, urutan ID diselaraskan setelah restore. Aksi pemulihan dicatat dalam audit.

Cadangan hanya dapat dipulihkan ke versi aplikasi dengan struktur database yang sama. Batas ukuran file adalah 256 MB dan batas total record adalah 1.000.000. Jangan edit isi JSON secara manual.

## Status Google Sheets

Topbar menampilkan status sinkronisasi Google Sheets berdasarkan operasi terakhir yang tersimpan di database: belum pernah, berhasil, atau gagal. Status diperbarui berkala. Waktu dan arah operasi terakhir tersedia sebagai tooltip; status ini tidak mengklaim bahwa perubahan terbaru pada sheet sudah otomatis tersinkron.
