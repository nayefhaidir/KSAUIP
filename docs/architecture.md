# Arsitektur

- `frontend/`: React, TypeScript, Vite, React Router, TanStack Query, Recharts, React Hook Form, Zod, dan CSS responsif. `frontend/server.mjs` menyajikan berkas statis hasil build dan meneruskan `/api` secara same-origin ke API.
- `backend/`: Go REST API, service scoring, GORM, Excelize, JWT/bcrypt, validasi, dan audit.
- Docker Compose memisahkan service frontend, Go API, dan PostgreSQL. SQLite adalah alternatif single-instance melalui `docker-compose.sqlite.yml`; hanya database yang dipilih menjadi sumber data aktif.
- Container API dan frontend berjalan non-root, memiliki healthcheck dan restart policy. API dan PostgreSQL hanya dipublikasikan pada loopback host; frontend menjadi satu-satunya port untuk pengguna.
- GORM AutoMigrate membuat tabel users/roles/permissions, employees, raw records, scoring criteria/snapshots, import jobs/baris, validation findings, dan audit logs.
- `source-data.json` menjadi snapshot seed serta baseline rekonsiliasi terhadap sheet RAW/komparasi. Setelah seed, perubahan operasional masuk database; NIP tetap disimpan sebagai string.
- Scoring service memakai indikator T:AA dan kriteria aktif. Hasil lama disimpan sebagai `ScoringSnapshot` dengan input dan versi kriteria.

Alur request: browser → frontend Node (aset dan proxy `/api`) → Go API → GORM → satu database aktif.
