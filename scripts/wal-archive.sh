#!/usr/bin/env bash
# ModelFlow AI — PostgreSQL WAL 归档脚本（P2-6，WAL-PITR）
#
# 作为 PostgreSQL archive_command 的宿主侧包装器：把容器内完成的 WAL 段
# 复制到宿主归档目录并校验。archive_command 在数据库服务器上执行，因此
# 本脚本通常放入 postgres 容器（见下方 compose 片段）或由容器内调用宿主
# 挂载的卷路径。
#
# 用法（容器内 archive_command）：
#   archive_command = '/archive/wal-archive.sh %p %f'
# 其中 %p 是 WAL 源路径，%f 是文件名。脚本把 %p 复制到 MF_WAL_ARCHIVE_DIR/%f。
#
# 环境变量：
#   MF_WAL_ARCHIVE_DIR  归档目录（默认 /archive/wal）
#   MF_WAL_KEEP_DAYS    归档保留天数（默认 7；0 表示不清理）
#
# 退出码：0 成功；非 0 会让 PostgreSQL 重试该 WAL 段（符合 archive_command 语义）。
set -euo pipefail

SRC="${1:-}"
NAME="${2:-}"
ARCHIVE_DIR="${MF_WAL_ARCHIVE_DIR:-/archive/wal}"
KEEP_DAYS="${MF_WAL_KEEP_DAYS:-7}"

if [[ -z "$SRC" || -z "$NAME" ]]; then
  echo "usage: wal-archive.sh <wal_source_path> <wal_filename>" >&2
  exit 2
fi
[[ -f "$SRC" ]] || { echo "WAL source not found: $SRC" >&2; exit 1; }

mkdir -p "$ARCHIVE_DIR"
DEST="$ARCHIVE_DIR/$NAME"

# 幂等：已存在且大小一致则视为成功（PostgreSQL 可能重试同一段）。
if [[ -f "$DEST" ]] && [[ "$(stat -c %s "$SRC" 2>/dev/null || stat -f %z "$SRC")" == "$(stat -c %s "$DEST" 2>/dev/null || stat -f %z "$DEST")" ]]; then
  echo "[wal-archive] already archived: $NAME"
  exit 0
fi

# 先写临时文件再原子重命名，避免归档目录出现半成品。
TMP="$DEST.partial.$$"
cp -- "$SRC" "$TMP"
mv -f -- "$TMP" "$DEST"

echo "[wal-archive] archived $NAME -> $DEST"

# 可选清理过期 WAL（按 mtime）。PITR 恢复窗口必须 >= KEEP_DAYS。
if [[ "$KEEP_DAYS" != "0" ]]; then
  find "$ARCHIVE_DIR" -maxdepth 1 -type f -name '*-partial.*' -delete 2>/dev/null || true
  find "$ARCHIVE_DIR" -maxdepth 1 -type f -mtime "+${KEEP_DAYS}" -delete 2>/dev/null || true
  # 维护 .backup（基线备份）与历史文件同样按天数保留。
fi
