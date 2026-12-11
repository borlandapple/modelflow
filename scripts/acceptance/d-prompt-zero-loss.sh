#!/usr/bin/env bash
# E2E-D：Prompt 优化零丢失——保护片段（代码块/数字）无损、验证通过、冗余文本产生正节省率。
# 请求体由 gen_d_body.py（UTF-8 源文件 + ensure_ascii）生成，curl @file 直发，避开 Windows 码页。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

python "$(dirname "$0")/gen_d_body.py" "$ACC_LOG_DIR/d-req.json" || {
  echo "FAIL D-prompt-zero-loss (body gen)"; exit 1; }

RESP="$ACC_LOG_DIR/d-resp.json"
HTTP=$(curl -s -o "$RESP" -w "%{http_code}" -m 60 -X POST "$ACC_BASE/api/v1/prompts/optimize" \
  -H "Authorization: Bearer $ACC_JWT" -H "Content-Type: application/json" --data @"$ACC_LOG_DIR/d-req.json")
[[ "$HTTP" == "200" ]] || { echo "FAIL D-prompt-zero-loss (http=$HTTP)"; exit 1; }

RESP="$RESP" python "$(dirname "$0")/check_d_resp.py"
RC=$?
[[ $RC -eq 0 ]] || head -c 400 "$RESP"
acc_verdict "D-prompt-zero-loss" $RC
