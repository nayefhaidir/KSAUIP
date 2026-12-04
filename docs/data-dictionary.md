# Data dictionary

Sumber: `DATABASE KSA.xlsx` (sheet names and source headers retained). NIP disimpan sebagai string.

## Jumlah data saat audit

| Sheet | Record pegawai | Dimensi workbook |
|---|---:|---:|
| `Databse KSA` | 61 | 66 × 46 |
| `Sheet Komparasi Scoring` | 61 | 64 × 28 |
| `Databse KSA RAW` | 61 | 62 × 11 |

## Field utama

| Kolom | Nama kolom asli | Field sistem | Tipe | Sumber / dipakai untuk | Editable |
|---|---|---|---|---|---|
| A | No | source_number | integer | Nomor baris sumber | Tidak |
| B | Nama Pegawai | name | string | Identitas | Ya, edit data induk di database |
| C | NIP | nip | string | Kunci pencocokan; dapat berisi huruf | Ya, edit data induk di database |
| D | Jabatan | position | string | Identitas jabatan | Ya, edit data induk di database |
| E | Jenjang Pendidikan Terkahir yang Tercatat (termasuk jurusan) | education | string | Profil | Ya, edit data induk di database |
| F | Riwayat Assesmen (pernah ikut/belum pernah, Tahun) | assessment_attended, assessment_date | boolean/date | Profil; status dan tanggal disimpan sebagai field terstruktur | Ya, edit data induk di database |
| G | Hasil Asesmen I/II/III (header sumber menyebut rekomendasi) | assessment | string/enum | Hasil asesmen tercatat | Ya, edit data induk di database |
| H | Jumlah Riwayat Pendidikan & Pembelajaran | learning_count | integer/string | Kompetensi | Ya, edit data induk di database |
| I | Jumlah Riwayat Pendidikan & Pembelajaran yang Eligible dengan Jabatan saat ini | learning_eligible_count | integer/string | Kompetensi | Ya, edit data induk di database |
| J | Ragam Jataban (Jumlah Ragam Jabatan) | role_range_count | integer/string | Kompetensi | Ya, edit data induk di database |
| K | Ragam Profesi (jumlah unit) | profession_unit_count | integer/string | Kompetensi | Ya, edit data induk di database |
| L | Nilai Kinerja 2 Semester Terakhir | performance_ratings | string[] | Predikat semester 1 dan 2; nilai X dihitung dari kedua predikat | Ya, edit data induk di database |
| M | Sertifikasi yang Pernah Diikuti | certification_items | string[] | Daftar sertifikasi; jumlah item menjadi jumlah sertifikasi | Ya, edit data induk di database |
| N | Status Masa Berlaku Sertifikasi | certification_validity | string | Profil | Tidak ada tanggal per sertifikat |
| O | Sertifikasi yang Pernah Diikuti (jumlah) | certification_count | integer | Jumlah item dalam daftar sertifikasi | Dihitung otomatis |
| P | Sertifikasi ... (Eligible dengan jabatan saat ini) | certification_eligible_count | integer/string | Profil | Ya, edit data induk di database |
| Q | Keterangan | note | string | Catatan | Ya, edit data induk di database |
| T:AA | Indikator K,S,A | indicators | number/null | Perhitungan nilai; nilai X diturunkan dari predikat dua semester | Ya; indikator selain X 0–100, X sampai 150 |
| AB:AE | Skor K,S,A dan Nilai Pembobotan Akhir | scoring | number/formula | Hasil kalkulasi backend dari indikator; dibandingkan dengan workbook | Tidak, dihitung backend |
| AF | Kode Klasifikasi | classification | string/formula | Kategori dari nilai akhir | Tidak, dihitung backend |
| AH:AN | Kriteria penilaian | scoring_criteria | string | Label kriteria workbook, tersimpan pada versi kriteria | Dikelola administrator lewat API; bobot dan ambang formula dikunci sesuai workbook |

RAW berisi kolom A:K: No; Nama Pegawai; NIP; Jabatan; Pendidikan terakhir; Riwayat assessment; Hasil assessment; Jumlah riwayat pembelajaran; Ragam jabatan; Ragam profesi/jumlah unit; Kinerja 2 semester. RAW tidak memiliki kolom sertifikasi, absensi, HukDis, atau nilai konversi indikator.

Sheet komparasi memiliki kolom sumber dan skor konversi secara berdampingan: H/J/L/N/P/S adalah nilai konversi untuk assessment, pembelajaran eligible, ragam jabatan, jumlah unit, kinerja, dan sertifikasi eligible. Kolom V:AB berisi kriteria, bukan skor pegawai.

Informasi unit organisasi terpisah, riwayat belajar per item, tanggal sertifikasi, absensi per kejadian, dan catatan Hukuman Disiplin tidak tersedia sebagai atribut terstruktur. Nilai indikator absensi dan Hukuman Disiplin tetap digunakan; keduanya bukan riwayat per kejadian.

## Pemetaan indikator scoring dari sheet `Databse KSA`

| Kolom Excel | Header sumber | Komponen | Peran dalam formula |
|---|---|---|---|
| T | Pembelajaran eligible | K | Rata-rata pembelajaran, ragam jabatan, dan jumlah unit |
| U | Ragam jabatan | K | Rata-rata pembelajaran, ragam jabatan, dan jumlah unit |
| V | Jumlah unit | K | Rata-rata pembelajaran, ragam jabatan, dan jumlah unit |
| W | Hasil assessmen | S | Rata-rata hasil asesmen, nilai kinerja, dan sertifikasi eligible |
| X | Nilai kinerja | S | Rata-rata hasil asesmen, nilai kinerja, dan sertifikasi eligible |
| Y | Sertifikasi (eligible jabatan saat ini) | S | Rata-rata hasil asesmen, nilai kinerja, dan sertifikasi eligible |
| Z | Absensi | A | Rata-rata absensi dan Hukuman Disiplin aktif |
| AA | HukDis Aktif | A | Rata-rata absensi dan Hukuman Disiplin aktif |

Bobot diterapkan pada nilai komponen setelah `AVERAGE`: K 40%, S 40%, A 20%. Rubrik predikat kinerja memungkinkan X=150; maksimum X pada data awal adalah 125. Nilai tidak dinormalisasi.
