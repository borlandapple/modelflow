#!/usr/bin/env bash
# ModelFlow AI — PostgreSQL 时间点恢复（PITR）脚本（P2-6）
#
# 基于基础备份（pg_basebackup）+ WAL 归档，把数据库恢复到指定时间点，
# 产物是一个独立的数据目录 / 独立端口的临时实例，绝不覆盖生产库。
# 验证无误后，运维再决定是否用该目录替换生产数据目录（本脚本不做替换）。
#
# 前置条件：
#   1. 已有基础备份目录（通过 make-basebackup.sh 或 pg_basebackup 生成）。
#   2. WAL 归档目录包含覆盖目标时间点的连续 WAL 段。
#   3. postgres 二进制版本与备份一致。
#
# 用法（宿主侧）：
#   bash scripts/pitr-restore.sh <basebackup目录> <wal归档目录> <恢复后数据目录> \
#     --target "2026-11-25 14:00:00+08" [--port 55432]
#
# 恢复目标也可用事务 ID：--target-xid 12345；或 WAL 位置：--target-lsn 0/1A2B3C4。
set -euo pipefail

BASEBACKUP=""
WAL_DIR=""
DATA_DIR=""
TARGET=""
TARGET_XID=""
TARGET_LSN=""
PORT="55432"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --target) TARGET="${2:-}"; shift 2 ;;
    --target-xid) TARGET_XID="${2:-}"; shift 2 ;;
    --target-lsn) TARGET_LSN="${2:-}"; shift 2 ;;
    --port) PORT="${2:-}"; shift 2 ;;
    -*) echo "未知参数: $1" >&2; exit 2 ;;
    *) if [[ -z "$BASEBACKUP" ]]; then BASEBACKUP="$1"
       elif [[ -z "$WAL_DIR" ]]; then WAL_DIR="$1"
       elif [[ -z "$DATA_DIR" ]]; then DATA_DIR="$1"
       else echo "多余参数: $1" >&2; exit 2; fi
       shift ;;
  esac
done

if [[ -z "$BASEBACKUP" || -z "$WAL_DIR" || -z "$DATA_DIR" ]]; then
  echo "用法: pitr-restore.sh <basebackup目录> <wal归档目录> <恢复后数据目录> --target \"<时间>\"|--target-xid <xid>|--target-lsn <lsn> [--port 55432]" >&2
  exit 2
fi
if [[ -z "$TARGET" && -z "$TARGET_XID" && -z "$TARGET_LSN" ]]; then
  echo "ERROR: 必须指定 --target / --target-xid / --target-lsn 之一" >&2
  exit 2
fi
[[ -d "$BASEBACKUP" ]] || { echo "ERROR: basebackup 目录不存在: $BASEBACKUP" >&2; exit 1; }
[[ -d "$WAL_DIR" ]] || { echo "ERROR: WAL 归档目录不存在: $WAL_DIR" >&2; exit 1; }
[[ ! -e "$DATA_DIR" ]] || { echo "ERROR: 恢复目标目录已存在，请先移走: $DATA_DIR" >&2; exit 1; }

PG_BIN="${MF_PG_BIN:-}"
if [[ -z "$PG_BIN" ]]; then
  for candidate in /usr/lib/postgresql/*/bin; do
    [[ -x "$candidate/postgres" ]] && PG_BIN="$candidate" && break
  done
fi
[[ -x "$PG_BIN/postgres" ]] || { echo "ERROR: 找不到 postgres 二进制，设置 MF_PG_BIN" >&2; exit 1; }

DB_USER="${MOMELFLOW_DATABASE_USER:-modelflow}"

echo "[pitr] 复制基础备份 -> $DATA_DIR"
mkdir -p "$DATA_DIR"
cp -a "$BASEBACKUP"/. "$DATA_DIR"/

echo "[pitr] 配置 restore_command / recovery target"
ABS_WAL="$(cd "$WAL_DIR" && pwd)"
cat >> "$DATA_DIR/postgresql.conf" <<EOF

# --- P2-6 PITR recovery settings (appended by pitr-restore.sh) ---
port = $PORT
listen_addresses = 'localhost'
restore_command = 'cp "$ABS_WAL/%f" "%p"'
recovery_target_timeline = 'latest'
recovery_target_action = 'promote'
EOF

if [[ -n "$TARGET" ]]; then
  echo "recovery_target_time = '$TARGET'" >> "$DATA_DIR/postgresql.conf"
elif [[ -n "$TARGET_XID" ]]; then
  echo "recovery_target_xid = '$TARGET_XID'" >> "$DATA_DIR/postgresql.conf"
else
  echo "recovery_target_lsn = '$TARGET_LSN'" >> "$DATA_DIR/postgresql.conf"
fi

touch "$DATA_DIR/recovery.signal"
chown -R "$DB_USER":"$DB_USER" "$DATA_DIR" 2>/dev/null || true
chmod 700 "$DATA_DIR"

echo "[pitr] 启动临时实例（端口 $PORT）进行恢复，日志: $DATA_DIR/pitr.log"
su -s /bin/bash "$DB_USER" -c "$PG_BIN/pg_ctl -D '$DATA_DIR' -l '$DATA_DIR/pitr.log' start" \
  || { echo "ERROR: 启动失败，查看 $DATA_DIR/pitr.log" >&2; exit 1; }

echo "[pitr] 等待恢复完成（recovery.signal 被移除即触发 promote）"
for _ in $(seq 1 60); do
  [[ ! -e "$DATA_DIR/recovery.signal" ]] && break
  sleep 1
done

echo "[pitr] 恢复实例运行中。抽查关键表行数："
"$PG_BIN/psql" -h localhost -p "$PORT" -U "$DB_USER" -d "${MOMELFLOW_DATABASE_NAME:-modelflow}" -c "
  SELECT 'request_records' t, count(*) FROM request_records
  UNION ALL SELECT 'usage_ledger', count(*) FROM usage_ledger
  UNION ALL SELECT 'router_decisions', count(*) FROM router_decisions;" || true

echo "[pitr] OK。验证后可执行："
echo "  su -s /bin/bash $DB_USER -c '$PG_BIN/pg_ctl -D $DATA_DIR stop'"
echo "  确认无误后再按运维流程替换生产数据目录（本脚本不会自动替换）。"
