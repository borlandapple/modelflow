#!/usr/bin/env bash
# ModelFlow AI — PostgreSQL 恢复脚本（TASK-P10-005）
# 用法: bash scripts/restore.sh <dump文件> --db <目标库名> [--yes]
# 安全: 目标为生产库(modelflow)时必须 --yes 且交互确认；演练推荐恢复到新库。
set -euo pipefail

DUMP=""
TARGET_DB=""
ASSUME_YES=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --db) TARGET_DB="${2:-}"; shift 2 ;;
    --yes) ASSUME_YES=1; shift ;;
    -*) echo "未知参数: $1" >&2; exit 2 ;;
    *) [[ -z "$DUMP" ]] && DUMP="$1"; shift ;;
  esac
done

if [[ -z "$DUMP" || -z "$TARGET_DB" ]]; then
  echo "用法: bash scripts/restore.sh <dump文件> --db <目标库名> [--yes]" >&2
  exit 2
fi
[[ -f "$DUMP" ]] || { echo "ERROR: dump 文件不存在: $DUMP" >&2; exit 1; }

CONTAINER="${MF_PG_CONTAINER:-modelflow-postgres}"
DB_USER="${MOMELFLOW_DATABASE_USER:-modelflow}"
PROD_DB="${MOMELFLOW_DATABASE_NAME:-modelflow}"

# sha256 校验（若存在 .sha256）
if [[ -f "$DUMP.sha256" ]]; then
  (cd "$(dirname "$DUMP")" && sha256sum -c "$(basename "$DUMP").sha256") || {
    echo "ERROR: sha256 校验失败，中止恢复" >&2; exit 1; }
  echo "[restore] sha256 OK"
fi

# 生产库护栏
if [[ "$TARGET_DB" == "$PROD_DB" && $ASSUME_YES -ne 1 ]]; then
  echo "!! 目标是生产库 '$PROD_DB'。将 DROP AND RECREATE 该库。"
  read -r -p "确认请输入 yes: " ans
  [[ "$ans" == "yes" ]] || { echo "已取消"; exit 1; }
fi

echo "[restore] 创建目标库 $TARGET_DB（如不存在）"
docker exec "$CONTAINER" psql -U "$DB_USER" -d postgres -tc \
  "SELECT 1 FROM pg_database WHERE datname='$TARGET_DB'" | grep -q 1 || \
  docker exec "$CONTAINER" createdb -U "$DB_USER" "$TARGET_DB"

if [[ "$TARGET_DB" == "$PROD_DB" ]]; then
  echo "[restore] 目标为生产库：drop & recreate"
  docker exec "$CONTAINER" psql -U "$DB_USER" -d postgres -c "DROP DATABASE IF EXISTS \"$TARGET_DB\" WITH (FORCE)"
  docker exec "$CONTAINER" createdb -U "$DB_USER" -O "$DB_USER" "$TARGET_DB"
fi

echo "[restore] pg_restore -> $TARGET_DB"
# F2-12：--exit-on-error 让恢复过程中的任何 SQL 错误立即中止（set -e 才能捕获），
# 否则 pg_restore 默认继续并仅以退出码 3 提示，容易被误判为成功。
docker exec -i "$CONTAINER" pg_restore -U "$DB_USER" -d "$TARGET_DB" --no-owner --no-acl --exit-on-error < "$DUMP"

echo "[restore] 数据完整性抽查（关键表行数，含 0020+ 新表）"
docker exec "$CONTAINER" psql -U "$DB_USER" -d "$TARGET_DB" -c "
  SELECT 'request_records' t, count(*) FROM request_records
  UNION ALL SELECT 'call_records', count(*) FROM call_records
  UNION ALL SELECT 'usage_ledger', count(*) FROM usage_ledger
  UNION ALL SELECT 'router_decisions', count(*) FROM router_decisions
  UNION ALL SELECT 'quality_results', count(*) FROM quality_results
  UNION ALL SELECT 'budget_accounts', count(*) FROM budget_accounts
  UNION ALL SELECT 'audit_logs', count(*) FROM audit_logs
  UNION ALL SELECT 'model_quality_profiles', count(*) FROM model_quality_profiles
  UNION ALL SELECT 'sandbox_jobs', count(*) FROM sandbox_jobs
  UNION ALL SELECT 'routing_privacy_settings', count(*) FROM routing_privacy_settings
  UNION ALL SELECT 'routing_strategy_versions', count(*) FROM routing_strategy_versions
  UNION ALL SELECT 'schema_migrations', count(*) FROM schema_migrations;"

echo "[restore] OK: $DUMP -> $TARGET_DB"
