#!/bin/sh
set -eu

root_dir=$(CDPATH= cd "$(dirname "$0")/.." && pwd)
mode=${1:-postgres}
case "$mode" in
  postgres) compose_file="$root_dir/docker-compose.yml" ;;
  sqlite) compose_file="$root_dir/docker-compose.sqlite.yml" ;;
  *) printf 'Usage: sh scripts/deploy.sh [postgres|sqlite]\n' >&2; exit 2 ;;
esac

if [ ! -f "$root_dir/.env" ] || [ -L "$root_dir/.env" ]; then
  printf 'Buat file .env dari .env.example dan isi secret deployment.\n' >&2
  exit 1
fi
for cmd in docker curl; do
  command -v "$cmd" >/dev/null 2>&1 || { printf 'Perintah tidak ditemukan: %s\n' "$cmd" >&2; exit 1; }
done

cd "$root_dir"
docker compose -f "$compose_file" up -d --build --wait --wait-timeout 180
docker compose -f "$compose_file" exec -T api wget -q -O /dev/null http://127.0.0.1:8080/health
docker compose -f "$compose_file" exec -T frontend node -e "fetch('http://127.0.0.1:3000/healthz').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
docker compose -f "$compose_file" ps
printf 'Dasbor KSA aktif; pemeriksaan health frontend dan API berhasil.\n'
