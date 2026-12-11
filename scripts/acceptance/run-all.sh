#!/usr/bin/env bash
# V1.0 验收总入口：启动隔离验收环境 → 依次执行 A–H → 汇总写入 release/v<VER>/test-summary.md
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
source "$HERE/lib.sh"

VERSION="$(cat "$ACC_ROOT/VERSION" | tr -d '[:space:]')"
OUT_DIR="$ACC_ROOT/release/v$VERSION"
mkdir -p "$OUT_DIR"
SUMMARY="$OUT_DIR/test-summary.md"
RUN_LOG="$ACC_LOG_DIR/run.log"
: > "$RUN_LOG"

echo "[run-all] starting acceptance environment..."
acc_start_env || { echo "[run-all] environment start failed"; exit 1; }
trap acc_stop_env EXIT

RESULTS=()
run_case() { # run_case <file> [py]
  local f="$1"
  echo "" | tee -a "$RUN_LOG"
  echo "=== $(basename "$f") ===" | tee -a "$RUN_LOG"
  local rc
  if [[ "${2:-}" == py ]]; then
    ACC_BASE="$ACC_BASE/v1" ACC_KEY="$ACC_KEY" python "$f" 2>&1 | tee -a "$RUN_LOG"
    rc=${PIPESTATUS[0]}
  else
    bash "$f" 2>&1 | tee -a "$RUN_LOG"
    rc=${PIPESTATUS[0]}
  fi
  case $rc in
    0) RESULTS+=("PASS|$(basename "$f")") ;;
    3) RESULTS+=("SKIP|$(basename "$f")") ;;
    *) RESULTS+=("FAIL|$(basename "$f")") ;;
  esac
}

run_case "$HERE/a-router-50.sh"
run_case "$HERE/b-quality-20.sh"
run_case "$HERE/c-budget-concurrent.sh"
run_case "$HERE/d-prompt-zero-loss.sh"
run_case "$HERE/e-openai-sdk.py" py
run_case "$HERE/f-ledger-sql.sh"
run_case "$HERE/g-security.sh"
run_case "$HERE/h-deploy-flow.sh"
run_case "$HERE/i-rbac.sh"

PASSES=$(printf '%s\n' "${RESULTS[@]}" | grep -c '^PASS')
SKIPS=$(printf '%s\n' "${RESULTS[@]}" | grep -c '^SKIP')
FAILS=$(printf '%s\n' "${RESULTS[@]}" | grep -c '^FAIL')

{
  echo "# V1.0 验收测试执行记录"
  echo ""
  echo "- 执行时间: $(date '+%Y-%m-%d %H:%M:%S')"
  echo "- 环境: Windows + 本地 PostgreSQL(modelflow-postgres) + 二进制 api(:18080) + acceptance-mock(:9998)"
  echo "- 口径: vendor 模式构建产物；生产鉴权（控制面 JWT+RBAC，数据面 API Key）"
  echo ""
  echo "| 用例 | 结果 |"
  echo "|---|---|"
  printf '%s\n' "${RESULTS[@]}" | while IFS='|' read -r st name; do
    echo "| $name | $st |"
  done
  echo ""
  echo "合计: PASS=$PASSES SKIP=$SKIPS FAIL=$FAILS（PASS+FAIL+SKIP=${#RESULTS[@]}）"
  echo ""
  echo "> SKIP 与 FAIL 的说明与整改计划见同目录 known-issues.md 与 docs/11-testing/07-V1.0验收测试用例.md。"
} > "$SUMMARY"

echo ""
echo "[run-all] PASS=$PASSES SKIP=$SKIPS FAIL=$FAILS -> $SUMMARY"
[[ $FAILS -eq 0 ]]
