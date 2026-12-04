# Audit Analytics Dasbor KSA

## Ruang lingkup audit

Audit mengikuti jalur sumber Excel → `source-data.json` dan database aktif → kalkulasi Go → endpoint API → halaman React. Workbook menyediakan 61 pegawai pada sheet utama, sheet komparasi, dan sheet RAW. NIP disimpan sebagai teks dan menjadi kunci unik database. Sheet komparasi dipakai untuk memeriksa nilai indikator yang dikonversi; RAW tidak memiliki semua indikator yang dibutuhkan untuk scoring.

## Validasi formula

Formula diverifikasi langsung di `Databse KSA`: AB menggunakan `AVERAGE(T:V)`, AC `AVERAGE(W:Y)`, AD `AVERAGE(Z:AA)`, dan AE `SUMPRODUCT(AB:AD, bobot AB2:AD2)`. AF menerapkan ambang ≥85 dan ≥65 secara berurutan. Karena cabang ≥65 diperiksa lebih dulu, skor tepat 65 masuk Kategori II; semua skor di bawah 65 masuk Kategori III. Implementasi menghitung T–V sebagai K, W–Y sebagai S, Z–AA sebagai A. Masing-masing komponen adalah rerata aritmetika nilai numerik yang tersedia; nilai kosong diabaikan. Jika seluruh nilai pada salah satu komponen kosong, nilai akhir dan kategori tidak tersedia. Jika komponen masih dapat dihitung dari sebagian indikator, skor tetap dapat dihitung, tetapi kelengkapan indikator dilaporkan secara terpisah.

Nilai akhir = `0,4K + 0,4S + 0,2A`. Kategori dihitung dari nilai presisi penuh: I ≥ 85; II ≥ 65 dan < 85; III < 65. Pembulatan hanya untuk tampilan. Rentang nilai adalah 0–100, kecuali indikator kinerja X yang dapat mencapai 150. Metodologi ini dipertahankan; aplikasi tidak menetapkan normalisasi atau bobot baru.

## Temuan data sumber dan database lokal saat audit

- 61 dari 61 record memiliki nilai K, S, dan A yang dapat dihitung. Ini tidak berarti semua delapan indikator terisi.
- 60 dari 61 record memiliki delapan indikator T–AA terisi. Satu nilai indikator Y (sertifikasi eligible) kosong dan tetap diperlakukan sebagai missing, bukan nol.
- Tidak ditemukan NIP duplikat atau nama kosong pada database yang diaudit. Database memakai indeks unik NIP. Kesamaan nama tetap ditampilkan sebagai kemungkinan duplikasi untuk pemeriksaan, bukan otomatis digabung.
- Nilai akhir pada database: rerata 77,035519; minimum 56,666667; maksimum 98,333333.
- Kategori tersimpan: I 14, II 42, III 5.
- Tidak ada kolom unit organisasi yang berdiri sendiri. Kolom V adalah jumlah unit/profesi sebagai indikator K. Karena itu eksplorasi kelompok tersedia berdasarkan jabatan, bukan unit organisasi.
- Akurasi terhadap sumber tidak dapat disimpulkan hanya dari master terkini; perbandingan sumber harus dijalankan melalui Validasi & Riwayat. Anomali dilaporkan, tidak diperbaiki otomatis. Nilai kosong ditampilkan sebagai kosong; data sumber tidak menyediakan kode terpisah untuk membedakan “belum diinput”, “tidak tersedia”, dan “tidak berlaku”, sehingga aplikasi tidak menebak status tersebut. Nilai nol tetap merupakan nilai valid.

## Perubahan analitik

- Ringkasan membedakan skor yang dapat dihitung dari kelengkapan 8/8 indikator dan menunjukkan denominator.
- Statistik deskriptif backend menyediakan mean, median, minimum, maksimum, SD populasi, jumlah nilai valid, missing, dan denominator untuk nilai akhir serta indikator.
- Distribusi hasil asesmen diberi nama faktual dan dipisahkan dari klasifikasi skor KSA.
- Daftar ringkasan diurutkan berdasarkan waktu pembaruan, bukan skor rendah atau kategori.
- Filter daftar pegawai dapat membatasi hasil menurut jabatan dan klasifikasi; ekspor menerapkan filter yang sama.
- Laman **Data Quality & Completeness** menampilkan cakupan indikator, nilai di luar rentang, kelengkapan identitas, ketidaksesuaian rumus, temuan terbuka, indikasi nama berulang, dan pembaruan terakhir. Nilai nol dihitung sebagai terisi.
- Heatmap Spearman antarindikator memakai peringkat rata-rata untuk ties, complete pairs per sel, n per sel, dan tidak mengimputasi missing. Scatter komponen K–S diperlakukan sebagai gambaran hubungan, bukan sebab-akibat. Distribusi kategori 100% bertumpuk ditampilkan menurut jabatan teratas dengan n kelompok. Belum ada perbandingan antarunit organisasi karena variabel tersebut tidak tersedia.

## Referensi standar konseptual

Implementasi metrik mengacu secara konseptual pada karakteristik kualitas data [ISO/IEC 25012:2008](https://www.iso.org/standard/35736.html) dan pengukuran kuantitatif [ISO/IEC 25024:2015](https://www.iso.org/standard/35749.html), serta proses kualitas data dalam [ISO 8000-1:2022](https://www.iso.org/standard/81745.html). Struktur aplikasi dan UX juga mempertimbangkan model kualitas produk [ISO/IEC 25010:2023](https://www.iso.org/standard/78176.html). ISO/IEC 11179 tidak diterapkan karena aplikasi ini belum mengelola registry metadata formal. Referensi ini bukan klaim sertifikasi atau kesesuaian formal.

## Keterbatasan yang diketahui

- Data sumber tidak mempunyai identitas unit organisasi, sehingga perbandingan unit tidak mungkin tanpa sumber tambahan.
- Hasil asesmen dan indikator adalah nilai ringkasan; riwayat kejadian asesmen, absensi, sertifikasi, dan Hukuman Disiplin tidak tersedia lengkap sebagai event terstruktur.
- Kesesuaian data master terhadap sumber bergantung pada rekonsiliasi impor/validasi yang tercatat.
- Tren tersedia hanya setelah snapshot Tahun/Semester yang sebanding tersedia. Data awal tanpa periode tidak ditempatkan secara spekulatif.
