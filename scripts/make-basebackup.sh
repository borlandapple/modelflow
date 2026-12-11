#!/usr/bin/env bash
# ModelFlow AI — PostgreSQL 在线基础备份（P2-6，PITR 基线）
# 用法: bash scripts/make-basebackup.sh [输出目录，默认 ./backups/base]
# 产物: base-YYYYMMDD-HHMM/ 目录（pg_basebackup 物理备份，含 WAL）+ .sha256 清单
# 保留策略: 最近 MF_BASEBACKUP_KEEP 份（默认 3）
#
# 前置: postgres 需已开启 WAL 归档（archive_mode=on，见 docs/12-deployment/02 附录）。
set -euo pipefail

OUT_DIR="${1:-./backups/base}"
CONTAINER="${MF_PG_CONTAINER:-modelflow-postgres}"
DB_USER="${MOMELFLOW_DATABASE_USER:-modelflow}"
KEEP="${MF_BASEBACKUP_KEEP:-3}"

STAMP="$(date +%Y%m%d-%H%M)"
DEST="$OUT_DIR/base-$STAMP"
mkdir -p "$DEST"

if ! docker ps --format '{{.Names}}' | grep -q "^${CONTAINER}$"; then
  echo "ERROR: postgres container '$CONTAINER' not running" >&2
  exit 1
fi

echo "[basebackup] pg_basebackup -X stream -> $DEST"
# -Fp 普通格式（直接可作 PITR 数据目录）；-X stream 流式 WAL 保证一致性；
# -R 写入 connection info（PITR 不依赖副本，可省略，保留兼容）。
docker exec "$CONTAINER" pg_basebackup -U "$DB_USER" -D /tmp/_mf_base -Fp -X stream -v 2>&1 | tail -5
docker cp "$CONTAINER:/tmp/_mf_base/." "$DEST"/
docker exec "$CONTAINER" rm -rf /tmp/_mf_base

echo "[basebackup] 生成文件清单 sha256"
(cd "$DEST" && find . -type f -print0 | sort -z | xargs -0 sha256sum > ../base-$STAMP.sha256)

echo "[basebackup] OK: $DEST"
echo "[basebackup] 该目录可直接作为 pitr-restore.sh 的 <basebackup目录> 参数。"

# 保留最近 KEEP 份
ls -d "$OUT_DIR"/base-* 2>/dev/null | sort | head -n -"$KEEP" | while read -r old; do
  echo "[basebackup] prune $(basename "$old")"
  rm -rf "$old" "$old.sha256"
done
