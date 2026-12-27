#!/usr/bin/env bash
set -euo pipefail

BACKUP_DIR="${BACKUP_DIR:-./.backups/postgres}"
RETENTION_DAYS="${RETENTION_DAYS:-7}"
CONTAINER_NAME="${POSTGRES_CONTAINER:-postgres}"
DB_USER="${POSTGRES_USER:-admin}"
DB_NAME="${POSTGRES_DB:-toan24h}"
TIMESTAMP="$(date +%Y%m%d_%H%M%S)"
BACKUP_FILE="${BACKUP_DIR}/${DB_NAME}_${TIMESTAMP}.sql.gz"

mkdir -p "${BACKUP_DIR}"

echo "[backup] Dumping ${DB_NAME} from ${CONTAINER_NAME} -> ${BACKUP_FILE}"
docker compose -f docker-compose.prod.yml exec -T "${CONTAINER_NAME}" \
  pg_dump -U "${DB_USER}" "${DB_NAME}" | gzip > "${BACKUP_FILE}"

echo "[backup] Removing backups older than ${RETENTION_DAYS} days"
find "${BACKUP_DIR}" -name "${DB_NAME}_*.sql.gz" -type f -mtime +"${RETENTION_DAYS}" -delete

if [[ -n "${BACKUP_REMOTE_GDRIVE:-}" ]] && command -v rclone >/dev/null 2>&1; then
  echo "[backup] Uploading ${BACKUP_FILE} -> ${BACKUP_REMOTE_GDRIVE}"
  rclone copy "${BACKUP_FILE}" "${BACKUP_REMOTE_GDRIVE}"
fi

if [[ -n "${BACKUP_HEARTBEAT_URL:-}" ]] && command -v curl >/dev/null 2>&1; then
  echo "[backup] Sending heartbeat ping"
  curl -fsS --max-time 10 "${BACKUP_HEARTBEAT_URL}" >/dev/null || echo "[backup] Warning: heartbeat ping failed"
fi

echo "[backup] Done: ${BACKUP_FILE}"
