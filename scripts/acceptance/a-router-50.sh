#!/usr/bin/env bash
# E2E-A：Router ≥50 真实变化 Prompt，AUTO 路由全部成功且决策可追溯、复杂度分布合理。
# 中文请求体由 gen_a_bodies.py 生成（\u 转义纯 ASCII + curl --data @file），
# 避免 Windows 码页在 shell 传参环节污染 UTF-8。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

MODELSET="'$ACC_M_TEXT','$ACC_M_JSON','$ACC_M_BAD'"
BASE_DEC=$(acc_psql "SELECT count(*) FROM router_decisions WHERE selected_model_id::text IN ($MODELSET)")

BODY_DIR="$ACC_LOG_DIR/a-bodies"
rm -rf "$BODY_DIR"
N=$(python "$(dirname "$0")/gen_a_bodies.py" "$BODY_DIR")
if [[ "$N" != "50" ]]; then
  echo "FAIL A-router-50 (generator produced $N bodies)"
  exit 1
fi

FAILED=0; OK200=0
for i in $(seq -w 1 50); do
  code=$(curl -s -o "$ACC_LOG_DIR/a-resp.json" -w "%{http_code}" -m 60 \
    -X POST "$ACC_BASE/v1/chat/completions" \
    -H "Content-Type: application/json" -H "Authorization: Bearer $ACC_KEY" \
    --data @"$BODY_DIR/req-$i.json")
  if [[ "$code" == "200" ]] && grep -q '"choices"' "$ACC_LOG_DIR/a-resp.json"; then
    OK200=$((OK200+1))
  else
    FAILED=1; echo "  request #$i failed http=$code"
  fi
done

NEW_DEC=$(acc_psql "SELECT count(*) FROM router_decisions WHERE selected_model_id::text IN ($MODELSET)")
DELTA=$((NEW_DEC - BASE_DEC))
DISTINCT_LEVELS=$(acc_psql "SELECT count(DISTINCT complexity_level) FROM router_decisions WHERE selected_model_id::text IN ($MODELSET)")
TRACEABLE=$(acc_psql "SELECT count(*) FROM router_decisions WHERE selected_model_id::text IN ($MODELSET) AND candidates::text LIKE '%scores%'")
# 编码健康检查：prompt_summary 不允许出现 U+FFFD（替换符 = 上游码页污染的标志）
BADENC=$(acc_psql "SELECT count(*) FROM router_decisions WHERE selected_model_id::text IN ($MODELSET) AND position(chr(65533) in prompt_summary) > 0")

echo "  200/50=$OK200 new_decisions=$DELTA distinct_complexity=$DISTINCT_LEVELS scored_traces=$TRACEABLE mojibake_rows=$BADENC"
[[ $OK200 -eq 50 && $DELTA -ge 50 && $DISTINCT_LEVELS -ge 2 && $TRACEABLE -ge 50 && "$BADENC" == "0" ]] || FAILED=1

acc_verdict "A-router-50" $FAILED
