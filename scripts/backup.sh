#!/usr/bin/env bash
# ModelFlow AI — PostgreSQL 备份脚本（TASK-P10-005）
# 用法: bash scripts/backup.sh [输出目录，默认 ./backups]
# 产物: modelflow-YYYYMMDD-HHMM.dump（custom 格式）+ globals.sql + sha256
# 保留策略: 最近 14 份（详设 12/06 的 L1 层；WAL/PITR 属二期）
set -euo pipefail

OUT_DIR="${1:-./backups}"
CONTAINER="${MF_PG_CONTAINER:-modelflow-postgres}"
DB_USER="${MOMELFLOW_DATABASE_USER:-modelflow}"
DB_NAME="${MOMELFLOW_DATABASE_NAME:-modelflow}"
KEEP="${MF_BACKUP_KEEP:-14}"

STAMP="$(date +%Y%m%d-%H%M)"
DUMP="$OUT_DIR/modelflow-$STAMP.dump"
GLOBALS="$OUT_DIR/modelflow-globals-$STAMP.sql"

mkdir -p "$OUT_DIR"

if ! docker ps --format '{{.Names}}' | grep -q "^${CONTAINER}$"; then
  echo "ERROR: postgres container '$CONTAINER' not running (override with MF_PG_CONTAINER)" >&2
  exit 1
fi

echo "[backup] pg_dump -> $DUMP"
docker exec "$CONTAINER" pg_dump -U "$DB_USER" -Fc --no-owner --no-acl "$DB_NAME" > "$DUMP"

echo "[backup] globals -> $GLOBALS"
docker exec "$CONTAINER" pg_dumpall -U "$DB_USER" --globals-only > "$GLOBALS"

echo "[backup] sha256 + 归档清单校验"
(cd "$OUT_DIR" && sha256sum "$(basename "$DUMP")" > "$(basename "$DUMP").sha256")
docker exec -i "$CONTAINER" pg_restore --list < "$DUMP" | grep -q "TABLE" \
  || { echo "ERROR: archive listing empty" >&2; exit 1; }

SIZE=$(du -h "$DUMP" | cut -f1)
echo "[backup] OK size=$SIZE"

# 保留最近 KEEP 份
ls "$OUT_DIR"/modelflow-*.dump 2>/dev/null | sort | head -n -"$KEEP" | while read -r old; do
  echo "[backup] prune $(basename "$old")"
  rm -f "$old" "$old.sha256"
  # F2-12：配套的 globals.sql 与 sha256 也要清理，否则随时间无限增长。
  stamp="$(basename "$old" .dump)"
  globals="$OUT_DIR/modelflow-globals-${stamp#modelflow-}.sql"
  rm -f "$globals" "$globals.sha256"
done

# ── 定时执行（Linux crontab 示例，每日 03:15）──
# 15 3 * * * cd /opt/modelflow/app && MF_PG_CONTAINER=modelflow-postgres bash scripts/backup.sh /opt/modelflow/backups >> /var/log/modelflow-backup.log 2>&1
# P2-6：WAL 归档 / PITR 已启用，见 compose.wal-archive.yml、make-basebackup.sh、pitr-restore.sh；
# 基础备份建议每日一次：0 4 * * * cd /opt/modelflow/app && bash scripts/make-basebackup.sh /opt/modelflow/backups/base
