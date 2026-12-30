#!/usr/bin/env bash
set -euo pipefail

DEST="${BACKUP_DIR:-/var/backups/travel-db}"
STAMP="$(date -u +"%Y%m%dT%H%M%SZ")"
mkdir -p "$DEST"

if command -v docker >/dev/null 2>&1 && docker compose ps -q db >/dev/null 2>&1; then
    docker compose exec -T db pg_dump -U "${POSTGRES_USER:-travel}" "${POSTGRES_DB:-travel_db}" \
        | gzip > "$DEST/travel_${STAMP}.sql.gz"
else
    pg_dump "$DATABASE_URL" | gzip > "$DEST/travel_${STAMP}.sql.gz"
fi

# Keep last 14 days
find "$DEST" -name "travel_*.sql.gz" -mtime +14 -delete
echo "Backup saved: $DEST/travel_${STAMP}.sql.gz"

