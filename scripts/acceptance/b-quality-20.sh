#!/usr/bin/env bash
# E2E-B：Quality ≥20 次 Schema/JSON 输出校验——非法输出零容忍（STRUCTURE_ERROR），
# 合法输出放行（CONTINUE），全部入库可查。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

BASE_Q=$(acc_psql "SELECT count(*) FROM quality_results q JOIN call_records c ON c.id=q.call_record_id JOIN model_registry m ON m.id=c.model_id WHERE m.tenant_id='$ACC_TENANT'")
FAILED=0

# 10 次对 acc-bad（非法 JSON 行为）声明 json_object → 应全部 STRUCTURE_ERROR
for i in $(seq 1 10); do
  code=$(curl -s -o /dev/null -w "%{http_code}" -m 60 -X POST "$ACC_BASE/v1/chat/completions" \
    -H "Content-Type: application/json" -H "Authorization: Bearer $ACC_KEY" \
    -d '{"model":"acc-bad","messages":[{"role":"user","content":"give me json"}],"response_format":{"type":"json_object"}}')
  [[ "$code" == "200" ]] || { FAILED=1; echo "  bad request #$i http=$code"; }
done

# 10 次对 acc-json（合法 JSON）声明 json_object → 应全部 CONTINUE/通过
for i in $(seq 1 10); do
  code=$(curl -s -o /dev/null -w "%{http_code}" -m 60 -X POST "$ACC_BASE/v1/chat/completions" \
    -H "Content-Type: application/json" -H "Authorization: Bearer $ACC_KEY" \
    -d '{"model":"acc-json","messages":[{"role":"user","content":"give me json"}],"response_format":{"type":"json_object"}}')
  [[ "$code" == "200" ]] || { FAILED=1; echo "  good request #$i http=$code"; }
done

NEW_Q=$(acc_psql "SELECT count(*) FROM quality_results q JOIN call_records c ON c.id=q.call_record_id JOIN model_registry m ON m.id=c.model_id WHERE m.tenant_id='$ACC_TENANT'")
DELTA=$((NEW_Q - BASE_Q))
BAD_ERR=$(acc_psql "
  SELECT count(*) FROM quality_results q
  JOIN call_records c ON c.id=q.call_record_id
  JOIN model_registry m ON m.id=c.model_id
  WHERE m.tenant_id='$ACC_TENANT' AND m.external_model_id='acc-bad'
    AND q.failure_category='STRUCTURE_ERROR' AND q.upgrade_decision='triggered'")
GOOD_OK=$(acc_psql "
  SELECT count(*) FROM quality_results q
  JOIN call_records c ON c.id=q.call_record_id
  JOIN model_registry m ON m.id=c.model_id
  WHERE m.tenant_id='$ACC_TENANT' AND m.external_model_id='acc-json' AND q.passed=true")
SCHEMA_DETAIL=$(acc_psql "SELECT count(*) FROM quality_results q JOIN call_records c ON c.id=q.call_record_id JOIN model_registry m ON m.id=c.model_id WHERE m.external_model_id='acc-bad' AND q.details::text LIKE '%json_parse%'")

echo "  new_quality=$DELTA bad_structure_err=$BAD_ERR good_passed=$GOOD_OK detail_has_json_parse=$SCHEMA_DETAIL"
[[ $DELTA -ge 20 && $BAD_ERR -ge 10 && $GOOD_OK -ge 10 && $SCHEMA_DETAIL -ge 10 ]] || FAILED=1

acc_verdict "B-quality-20" $FAILED
