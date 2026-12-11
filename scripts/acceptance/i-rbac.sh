#!/usr/bin/env bash
# E2E-I：RBAC 与密钥生命周期端到端——
#   登录→建自定义角色→建用户并分配→viewer JWT 越权写被 403→改角色吊销旧 JWT→
#   API Key 治理（归属临时用户/独立启停/owner 换角色权限实时继承/吊销终态）→用户详情/删除。全部真实鉴权。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

FAILED=0
DEV_TENANT="00000000-0000-0000-0000-000000000001"
A="Authorization: Bearer $ACC_JWT"

# 0. 确保验收租户 provider/model/key 就绪（i 用例可能单独运行）
if [[ -z "$ACC_JWT" ]]; then acc_start_env || { echo "FAIL I-rbac (env)"; exit 1; }; fi

json_get() { python -c "import json,sys;d=json.load(sys.stdin);print(d$1)" 2>/dev/null; }

# 1. 建自定义 viewer-like 角色（只有 dashboard:read）
SUF="$RANDOM$RANDOM"
ROLE_ID=$(curl -s -m 20 -X POST "$ACC_BASE/api/v1/roles" -H "$A" -H 'Content-Type: application/json' \
  -d '{"name":"acc-readonly-'"$SUF"'","description":"acceptance readonly","permissions":["dashboard:read"]}' \
  | json_get "['data']['id']")
[[ -n "$ROLE_ID" ]] || { echo "  create role failed"; FAILED=1; }
echo "  custom role=$ROLE_ID"

# 2. 建用户并分配该角色
EMAIL="acc-rbac-$(date +%s)@test.local"
USER_ID=$(curl -s -m 20 -X POST "$ACC_BASE/api/v1/users" -H "$A" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"full_name\":\"Acc RBAC\",\"role_id\":\"$ROLE_ID\",\"password\":\"rbac-pass-123\",\"tenant_id\":\"$DEV_TENANT\"}" \
  | json_get "['data']['id']")
[[ -n "$USER_ID" ]] || { echo "  create user failed"; FAILED=1; }
echo "  user=$USER_ID"

# 3. 该用户登录拿 JWT
U_JWT=$(curl -s -m 20 -X POST "$ACC_BASE/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"rbac-pass-123\"}" | json_get "['data']['access_token']")
[[ -n "$U_JWT" ]] || { echo "  user login failed"; FAILED=1; }

# 4. viewer 越权写 provider → 期望 403
CODE=$(curl -s -o "$ACC_LOG_DIR/i-forbidden.json" -w "%{http_code}" -m 20 -X POST "$ACC_BASE/api/v1/providers" \
  -H "Authorization: Bearer $U_JWT" -H 'Content-Type: application/json' \
  -d '{"name":"nope","provider_type":"openai_compatible","base_url":"http://x/v1"}')
echo "  viewer POST /providers -> $CODE (want 403)"
[[ "$CODE" == "403" ]] || FAILED=1

# 5. viewer 读自己的 me → 200
CODE=$(curl -s -o /dev/null -w "%{http_code}" -m 20 "$ACC_BASE/api/v1/auth/me" -H "Authorization: Bearer $U_JWT")
[[ "$CODE" == "200" ]] || { echo "  me -> $CODE want 200"; FAILED=1; }

# 6. 管理员把该用户提到 admin 角色 → 旧 JWT 应吊销（401）
ADMIN_ROLE="00000000-0000-0000-0000-0000000000a1"
curl -s -o /dev/null -m 20 -X POST "$ACC_BASE/api/v1/users/$USER_ID/role" -H "$A" -H 'Content-Type: application/json' \
  -d "{\"role_id\":\"$ADMIN_ROLE\"}"
CODE=$(curl -s -o /dev/null -w "%{http_code}" -m 20 "$ACC_BASE/api/v1/auth/me" -H "Authorization: Bearer $U_JWT")
echo "  old JWT after role change -> $CODE (want 401)"
[[ "$CODE" == "401" ]] || FAILED=1

# 7. API Key 治理语义（key 归属临时用户，权限实时继承 owner 角色）
#    7a. 为 temp user（当前 admin 角色）签发 key → /v1 200
KRESP=$(curl -s -m 20 -X POST "$ACC_BASE/api/v1/api-keys" -H "$A" -H 'Content-Type: application/json' \
  -d "{\"name\":\"i-rbac-key\",\"owner_user_id\":\"$USER_ID\"}")
NEWKEY=$(echo "$KRESP" | json_get "['data']['api_key']")
KEYID=$(echo "$KRESP" | json_get "['data']['record']['id']")
[[ -n "$NEWKEY" && "${NEWKEY:0:3}" == "mf_" ]] || { echo "  api key create failed: $(echo "$KRESP" | head -c 120)"; FAILED=1; }

chat_v1() { curl -s -o /dev/null -w "%{http_code}" -m 30 -X POST "$ACC_BASE/v1/chat/completions" \
  -H "Authorization: Bearer $1" -H 'Content-Type: application/json' \
  -d '{"model":"acc-json","messages":[{"role":"user","content":"hi"}],"max_tokens":8}'; }

V1CODE=$(chat_v1 "$NEWKEY")
echo "  key(owner=admin) /v1 -> $V1CODE want 200"
[[ "$V1CODE" == "200" ]] || FAILED=1

#    7b. 独立禁用 → 401；启用 → 恢复 200
curl -s -o /dev/null -m 20 -X POST "$ACC_BASE/api/v1/api-keys/$KEYID/status" -H "$A" -H 'Content-Type: application/json' -d '{"status":"disabled"}'
V1CODE=$(chat_v1 "$NEWKEY")
[[ "$V1CODE" == "401" ]] || { echo "  disabled key /v1 -> $V1CODE want 401"; FAILED=1; }
curl -s -o /dev/null -m 20 -X POST "$ACC_BASE/api/v1/api-keys/$KEYID/status" -H "$A" -H 'Content-Type: application/json' -d '{"status":"active"}'
V1CODE=$(chat_v1 "$NEWKEY")
[[ "$V1CODE" == "200" ]] || { echo "  re-enabled key /v1 -> $V1CODE want 200"; FAILED=1; }

#    7c. 治理核心：owner 角色降为 viewer（无 chat:execute）→ 同一 key 即刻 403（权限实时继承）
VIEWER_ROLE="00000000-0000-0000-0000-0000000000a3"
curl -s -o /dev/null -m 20 -X POST "$ACC_BASE/api/v1/users/$USER_ID/role" -H "$A" -H 'Content-Type: application/json' -d "{\"role_id\":\"$VIEWER_ROLE\"}"
V1CODE=$(chat_v1 "$NEWKEY")
echo "  owner demoted to viewer, key /v1 -> $V1CODE want 403"
[[ "$V1CODE" == "403" ]] || FAILED=1

# 8. 吊销 key（终态）→ 401
curl -s -o /dev/null -m 20 -X DELETE "$ACC_BASE/api/v1/api-keys/$KEYID" -H "$A"
V1CODE=$(chat_v1 "$NEWKEY")
echo "  revoked key /v1 -> $V1CODE (want 401)"
[[ "$V1CODE" == "401" ]] || FAILED=1

# 9. GET 用户详情 → 200
DCODE=$(curl -s -o /dev/null -w "%{http_code}" -m 20 "$ACC_BASE/api/v1/users/$USER_ID" -H "$A")
[[ "$DCODE" == "200" ]] || { echo "  GET user detail -> $DCODE want 200"; FAILED=1; }

# 10. DELETE 用户 → 200，再查 → 404
CODE=$(curl -s -o /dev/null -w "%{http_code}" -m 20 -X DELETE "$ACC_BASE/api/v1/users/$USER_ID" -H "$A")
[[ "$CODE" == "200" ]] || { echo "  DELETE user -> $CODE want 200"; FAILED=1; }
CODE=$(curl -s -o /dev/null -w "%{http_code}" -m 20 "$ACC_BASE/api/v1/users/$USER_ID" -H "$A")
[[ "$CODE" == "404" ]] || { echo "  GET deleted user -> $CODE want 404"; FAILED=1; }

# 11. 清理：自定义角色（用户已被 DELETE 端点删除）+ 测试 API Key
docker exec "$ACC_PG" psql -U modelflow -d modelflow -c "
  DELETE FROM iam_roles WHERE id='$ROLE_ID'::uuid;
  DELETE FROM iam_api_keys WHERE id='$KEYID'::uuid;" >/dev/null 2>&1

acc_verdict "I-rbac-lifecycle" $FAILED
