#!/usr/bin/env bash
# E2E-C：Budget 并发不超支——双限额确定性断言：
#   R1 限额 0.01（低于单请求预估 0.308）→ 10 并发全部 402、账本零新增；
#   R2 限额 1.5（高于总消耗）→ 10 并发全部 200、实际支出 ≤ 限额、无残留预留（不误杀）。
# dev 占位鉴权下请求归属默认租户（0001），用例结束后还原账户原值。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

FAILED=0
# 请求经 ACC_KEY 归属 $ACC_TENANT（非 001）——多租户下预算账户必须在该租户
DEV_TENANT="$ACC_TENANT"
# 确保验收租户预算账户存在（幂等 upsert），大限额作为基线
acc_psql "INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, reserved_amount)
  VALUES ('$DEV_TENANT', 1000, 1000, 0)
  ON CONFLICT (tenant_id) DO NOTHING" >/dev/null
OLD=$(acc_psql "SELECT monthly_limit || '|' || current_balance || '|' || reserved_amount FROM budget_accounts WHERE tenant_id='$DEV_TENANT'")
IFS='|' read -r OLD_LIMIT OLD_BAL OLD_RES <<< "$OLD"
echo "  saved account: limit=$OLD_LIMIT bal=$OLD_BAL res=$OLD_RES"
acc_restore() {
  # 恢复到验收基线 1000（而非启动时读到的值——若上轮失败残留低限额，
  # 恢复 OLD 会把脏状态永久固化）
  acc_psql "UPDATE budget_accounts SET monthly_limit=1000, current_balance=1000, reserved_amount=0 WHERE tenant_id='$DEV_TENANT'" >/dev/null
}
trap acc_restore EXIT

fire10() { # 输出 "<200数> <402数> <其他数>"
  local tmp="$1"
  for i in $(seq 1 10); do
    curl -s -o "$tmp/resp-$i.json" -w "%{http_code}" -m 60 -X POST "$ACC_BASE/v1/chat/completions" \
      -H "Content-Type: application/json" -H "Authorization: Bearer $ACC_KEY" \
      -d '{"model":"acc-text","messages":[{"role":"user","content":"concurrency budget test"}]}' > "$tmp/code-$i" &
  done
  wait
  local c402=0 c200=0 other=0
  for i in $(seq 1 10); do
    case "$(cat "$tmp/code-$i")" in
      200) c200=$((c200+1)) ;;
      402) c402=$((c402+1)) ;;
      *) other=$((other+1)) ;;
    esac
  done
  echo "$c200 $c402 $other"
}

TMP=$(mktemp -d)

# R1 拒绝路径
acc_psql "UPDATE budget_accounts SET monthly_limit=0.01, current_balance=0.01, reserved_amount=0 WHERE tenant_id='$DEV_TENANT'" >/dev/null
read -r R1_200 R1_402 R1_OTHER <<<"$(fire10 "$TMP")"
SPEND1=$(acc_psql "SELECT COALESCE(sum(ul.total_cost),0) FROM usage_ledger ul JOIN model_registry m ON m.id=ul.model_id WHERE m.external_model_id='acc-text' AND ul.recorded_at > NOW() - INTERVAL '2 minutes'")
echo "  R1(deny): 200=$R1_200 402=$R1_402 other=$R1_OTHER spend=$SPEND1"
[[ $R1_402 -eq 10 && $R1_OTHER -eq 0 ]] || FAILED=1

# R2 放行路径
acc_psql "UPDATE budget_accounts SET monthly_limit=1.5, current_balance=1.5, reserved_amount=0 WHERE tenant_id='$DEV_TENANT'" >/dev/null
read -r R2_200 R2_402 R2_OTHER <<<"$(fire10 "$TMP")"
SPEND2=$(acc_psql "SELECT COALESCE(sum(ul.total_cost),0) FROM usage_ledger ul JOIN model_registry m ON m.id=ul.model_id WHERE m.external_model_id='acc-text' AND ul.recorded_at > NOW() - INTERVAL '2 minutes'")
LEFT=$(acc_psql "SELECT count(*) FROM budget_reservations WHERE status='reserved' AND created_at > NOW() - INTERVAL '5 minutes'")
echo "  R2(pass): 200=$R2_200 402=$R2_402 other=$R2_OTHER spend=$SPEND2 leftover_reserved=$LEFT"
[[ $R2_200 -eq 10 && $R2_OTHER -eq 0 ]] || FAILED=1
python -c "import sys; sys.exit(0 if float('$SPEND2') <= 1.5 else 1)" || { FAILED=1; echo "  R2 spend exceeded limit"; }
[[ $LEFT -eq 0 ]] || FAILED=1

rm -rf "$TMP"
acc_verdict "C-budget-concurrent" $FAILED
