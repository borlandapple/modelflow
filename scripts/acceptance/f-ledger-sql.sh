#!/usr/bin/env bash
# E2E-F：账本一致性——usage_ledger 与计费调用一一对应、无重复记账、金额聚合合理。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

FAILED=0

DUP=$(acc_psql "SELECT count(*) FROM (SELECT call_record_id FROM usage_ledger GROUP BY call_record_id HAVING count(*) > 1) t")
ORPHAN=$(acc_psql "SELECT count(*) FROM usage_ledger ul LEFT JOIN call_records c ON c.id = ul.call_record_id WHERE c.id IS NULL")
NOTSUCC=$(acc_psql "SELECT count(*) FROM usage_ledger ul JOIN call_records c ON c.id = ul.call_record_id WHERE c.status <> 'succeeded'")
NOCOST=$(acc_psql "SELECT count(*) FROM usage_ledger WHERE total_tokens <= 0")
NEG=$(acc_psql "SELECT count(*) FROM usage_ledger WHERE total_cost < 0")
# 已结算预留的 settled 不应超过 reserved（容差 1e-9）
OVERSETTLE=$(acc_psql "SELECT count(*) FROM budget_reservations WHERE settled_amount - reserved_amount > 1e-9")

echo "  dup=$DUP orphan=$ORPHAN not_succeeded=$NOTSUCC nonpositive_tokens=$NOCOST negative_cost=$NEG oversettle=$OVERSETTLE"
for v in "$DUP" "$ORPHAN" "$NOTSUCC" "$NOCOST" "$NEG" "$OVERSETTLE"; do
  [[ "$v" == "0" ]] || FAILED=1
done

acc_verdict "F-ledger-sql" $FAILED
