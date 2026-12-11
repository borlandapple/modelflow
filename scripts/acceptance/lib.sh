#!/usr/bin/env bash
# V1.0 验收套件公共环境库。source 本文件后调用 acc_start_env / acc_stop_env。
# 依赖：本机 postgres 容器 modelflow-postgres（modelflow/modelflow/modelflow）
set -uo pipefail

ACC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ACC_BASE="http://localhost:18080"
ACC_MOCK_URL="http://localhost:9998/v1"
ACC_PG="modelflow-postgres"
ACC_TENANT="aaaaaaaa-0000-0000-0000-000000000001"   # 验收专用租户
ACC_LOG_DIR="/tmp/mf-acceptance"
mkdir -p "$ACC_LOG_DIR"

# 数据面 API Key（明文仅开发/验收用，库中存 sha256）。见 0016 seed 同款 dev key 机制。
# `:=` 守卫：若父 shell（run-all）已导出这些变量（尤其 acc_start_env 登录得到的 ACC_JWT），
# 子脚本 source 本文件时不覆盖继承值。
: "${ACC_KEY:=mf_acc_key_7d3f1a9c5b8e2d6a4c0f7b1e9d3a5c7f}"
ACC_KEY_HASH="f878478242a27fa4f8fe5bb4ca5c278f6bf140df0759b42c9a3bfe8a7f6775c7"
: "${ACC_JWT:=}"   # acc_login 填充，供 /api/v1 控制面调用

# provider / model 固定 UUID（每次运行重复使用；seed 用 upsert）
ACC_P1="aaaaaaaa-1111-0000-0000-000000000001"
ACC_P2="aaaaaaaa-2222-0000-0000-000000000002"
ACC_M_TEXT="aaaaaaaa-3333-0000-0000-000000000003"   # acc-text   最贵/普通文本
ACC_M_JSON="aaaaaaaa-4444-0000-0000-000000000004"   # acc-json   中等/合法 JSON
ACC_M_BAD="aaaaaaaa-5555-0000-0000-000000000005"    # acc-bad    最便宜/坏 JSON

acc_psql() { docker exec "$ACC_PG" psql -U modelflow -d modelflow -v ON_ERROR_STOP=1 -At -c "$1"; }


# acc_cleanup 清除历史验收残留（乱码/陈旧决策），保证 A 用例 BASE=0 且数据干净。
acc_cleanup() {
  acc_psql "
    DELETE FROM iam_api_keys WHERE tenant_id='$ACC_TENANT';
    DELETE FROM iam_refresh_tokens WHERE user_id='aaaaaaaa-0000-0000-0000-0000000000e1';
    DELETE FROM iam_users WHERE tenant_id='$ACC_TENANT';
    DELETE FROM quality_results WHERE call_record_id IN
      (SELECT c.id FROM call_records c JOIN model_registry m ON m.id=c.model_id
       WHERE m.tenant_id='$ACC_TENANT');
    DELETE FROM usage_ledger WHERE model_id IN
      (SELECT id FROM model_registry WHERE tenant_id='$ACC_TENANT');
    DELETE FROM call_records WHERE model_id IN
      (SELECT id FROM model_registry WHERE tenant_id='$ACC_TENANT');
    UPDATE call_records SET router_decision_id = NULL WHERE router_decision_id IN
      (SELECT id FROM router_decisions WHERE selected_model_id IN
         (SELECT id FROM model_registry WHERE tenant_id='$ACC_TENANT')
         OR position(chr(65533) in coalesce(prompt_summary,'')) > 0);
    DELETE FROM router_decisions WHERE selected_model_id IN
      (SELECT id FROM model_registry WHERE tenant_id='$ACC_TENANT');
    DELETE FROM router_decisions WHERE position(chr(65533) in coalesce(prompt_summary,'')) > 0;
    DELETE FROM request_records WHERE request_id LIKE 'acceptance-%'
       OR request_id LIKE 'playground-%' OR request_id LIKE 'ctx-%';
    DELETE FROM model_price_versions WHERE model_id IN
      (SELECT id FROM model_registry WHERE tenant_id='$ACC_TENANT');
    DELETE FROM model_registry WHERE tenant_id='$ACC_TENANT';
    DELETE FROM provider_credentials WHERE provider_id IN
      (SELECT id FROM provider_configs WHERE tenant_id='$ACC_TENANT');
    DELETE FROM provider_configs WHERE tenant_id='$ACC_TENANT';
    DELETE FROM iam_tenants WHERE id='$ACC_TENANT';
  " >/dev/null 2>&1 || true
}

acc_start_env() {
  # 清理上次调试/异常退出残留的验收进程（可能占用端口并带着 OPEN 熔断状态）
  taskkill //F //IM acc-api.exe >/dev/null 2>&1 || true
  taskkill //F //IM acc-mock.exe >/dev/null 2>&1 || true
  sleep 1

  echo "[acc] building binaries (vendor mode)..." >&2
  ( cd "$ACC_ROOT" && export PATH="/c/go/bin:/usr/local/go/bin:$PATH" \
    && go build -o bin/acc-mock.exe ./scripts/acceptance/mock \
    && go build -o bin/acc-api.exe ./cmd/api ) >&2 || { echo "[acc] build failed" >&2; return 1; }

  acc_cleanup
  acc_seed
  echo "[acc] starting mock :9998 + api :18080 (生产鉴权：JWT + API Key)" >&2
  "$ACC_ROOT/bin/acc-mock.exe" >"$ACC_LOG_DIR/mock.log" 2>&1 &
  ACC_MOCK_PID=$!
  ( cd "$ACC_ROOT" && MOMELFLOW_SERVER_ADDR=:18080 MOMELFLOW_DATABASE_PASSWORD=modelflow \
      MOMELFLOW_DATABASE_AUTO_MIGRATE=false MOMELFLOW_LOG_LEVEL=warn \
      ./bin/acc-api.exe >"$ACC_LOG_DIR/api.log" 2>&1 ) &
  ACC_API_PID=$!

  for _ in $(seq 1 25); do
    curl -sf "$ACC_BASE/health" >/dev/null 2>&1 && { acc_login; export ACC_KEY ACC_JWT ACC_BASE ACC_TENANT ACC_LOG_DIR ACC_ROOT; return 0; }
    sleep 1
  done
  echo "[acc] api failed to start; log:" >&2; tail -20 "$ACC_LOG_DIR/api.log" >&2; return 1
}

# acc_login 以 dev 管理员登录，取 JWT 供控制面调用（admin 有 * 通配权限，可跨租户）。
# 含重试：api 刚过 /health 时 auth/DB 可能仍在预热，登录会瞬时失败。
ACC_ADMIN_EMAIL="admin@modelflow.local"
ACC_ADMIN_PW="admin123"
acc_login() {
  local i tok
  for i in $(seq 1 15); do
    tok=$(curl -s -m 10 -X POST "$ACC_BASE/api/v1/auth/login" \
      -H 'Content-Type: application/json' \
      -d "{\"email\":\"$ACC_ADMIN_EMAIL\",\"password\":\"$ACC_ADMIN_PW\"}" \
      | python -c "import json,sys;print(json.load(sys.stdin).get('data',{}).get('access_token',''))" 2>/dev/null)
    if [[ -n "$tok" ]]; then ACC_JWT="$tok"; return 0; fi
    sleep 1
  done
  echo "[acc] WARNING: admin login failed after retries; /api/v1 calls may 401" >&2
  return 1
}

# acc_admin_curl <method> <path> [data] —— 带 JWT 调控制面 API
acc_admin_curl() {
  local method="$1" path="$2" data="${3:-}"
  if [[ -n "$data" ]]; then
    curl -s -m 60 -X "$method" "$ACC_BASE$path" -H "Authorization: Bearer $ACC_JWT" -H 'Content-Type: application/json' -d "$data"
  else
    curl -s -m 60 -X "$method" "$ACC_BASE$path" -H "Authorization: Bearer $ACC_JWT"
  fi
}

acc_stop_env() {
  [[ -n "${ACC_API_PID:-}" ]] && kill "$ACC_API_PID" 2>/dev/null
  [[ -n "${ACC_MOCK_PID:-}" ]] && kill "$ACC_MOCK_PID" 2>/dev/null
  return 0
}

acc_seed() {
  echo "[acc] seeding tenant/providers/models/prices..." >&2
  acc_psql "
  INSERT INTO iam_tenants (id, name, slug, status)
  VALUES ('$ACC_TENANT', 'Acceptance', 'acceptance', 'active')
  ON CONFLICT (slug) DO NOTHING;

  -- 专用验收服务用户（operator 角色，权限含 chat:execute）作为 acc key 的 owner
  INSERT INTO iam_users (id, tenant_id, email, password_hash, full_name, role, role_id, status)
  VALUES ('aaaaaaaa-0000-0000-0000-0000000000e1', '$ACC_TENANT', 'acceptance-svc@test.local',
          '\$2a\$10\$3KP7H2AhHYnK6Ni/eiSPWeHTdpjBLq2Rt3Z8u1vrfrj51SwDLHezG',
          'Acceptance Service', 'operator', '00000000-0000-0000-0000-0000000000a2', 'active')
  ON CONFLICT (tenant_id, email) DO UPDATE SET status='active', role_id=EXCLUDED.role_id;

  -- 数据面 API Key：owner=验收服务用户，权限实时继承其角色（治理模型）
  INSERT INTO iam_api_keys (id, tenant_id, user_id, name, key_hash, key_prefix, permissions, status)
  VALUES ('aaaaaaaa-0000-0000-0000-0000000000f1', '$ACC_TENANT',
          'aaaaaaaa-0000-0000-0000-0000000000e1', 'acceptance-key',
          '$ACC_KEY_HASH', 'mf_acc_key', '[]'::jsonb, 'active')
  ON CONFLICT (id) DO UPDATE SET key_hash=EXCLUDED.key_hash, status='active',
          user_id=EXCLUDED.user_id, tenant_id=EXCLUDED.tenant_id;

  -- 预算基线复位（防上轮失败残留的 0.01 毒化后续 auto 请求）
  INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, reserved_amount)
  VALUES ('$ACC_TENANT', 1000, 1000, 0)
  ON CONFLICT (tenant_id) DO UPDATE SET monthly_limit=1000, current_balance=1000, reserved_amount=0;

  INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled, health_status)
  VALUES
    ('$ACC_P1', '$ACC_TENANT', 'acc-easy',   'openai_compatible', '$ACC_MOCK_URL', true, 'healthy'),
    ('$ACC_P2', '$ACC_TENANT', 'acc-native', 'openai_compatible', '$ACC_MOCK_URL', true, 'healthy')
  ON CONFLICT (id) DO UPDATE SET base_url=EXCLUDED.base_url, health_status='healthy', enabled=true;

  INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities, enabled)
  VALUES
    ('$ACC_M_TEXT', '$ACC_TENANT', '$ACC_P1', 'acc-text', 'Acc Text', 32000, to_jsonb(ARRAY['supports_code','supports_tools']), true),
    ('$ACC_M_JSON', '$ACC_TENANT', '$ACC_P2', 'acc-json', 'Acc Json', 32000, to_jsonb(ARRAY['supports_json_output']), true),
    ('$ACC_M_BAD',  '$ACC_TENANT', '$ACC_P1', 'acc-bad',  'Acc Bad',  32000, '[]'::jsonb, true)
  ON CONFLICT (provider_id, external_model_id) DO UPDATE SET enabled=true, capabilities=EXCLUDED.capabilities;

  INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
  SELECT m.id, 1, v.inp, v.outp
  FROM unnest(ARRAY['$ACC_M_TEXT','$ACC_M_JSON','$ACC_M_BAD']::text[]) WITH ORDINALITY AS t(id, ord)
  JOIN model_registry m ON m.id = t.id::uuid
  CROSS JOIN LATERAL (SELECT CASE t.ord WHEN 1 THEN 0.30 WHEN 2 THEN 0.20 ELSE 0.10 END AS inp,
                           CASE t.ord WHEN 1 THEN 0.60 WHEN 2 THEN 0.40 ELSE 0.20 END AS outp) v
  WHERE NOT EXISTS (SELECT 1 FROM model_price_versions p WHERE p.model_id = m.id)
  ON CONFLICT (model_id, version) DO NOTHING;
  " >/dev/null
}

# 每请求计费口径（mock usage 固定）：0.0010–0.0042 USD，见价格
acc_chat() { # acc_chat <model> [extra-json-fragment]
  local model="$1"; local extra="${2:-}"
  curl -s -m 30 -X POST "$ACC_BASE/v1/chat/completions" \
    -H "Content-Type: application/json" -H "Authorization: Bearer sk-acc" \
    -d "{\"model\":\"$model\",\"messages\":[{\"role\":\"user\",\"content\":\"acceptance chat request\"}]$extra}"
}

acc_verdict() { # acc_verdict <name> <exit> [note]
  local name="$1" rc="$2" note="${3:-}"
  if [[ $rc -eq 0 ]]; then
    echo "PASS $name $note"
  else
    echo "FAIL $name $note"
  fi
  return $rc
}
