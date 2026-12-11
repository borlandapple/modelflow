#!/usr/bin/env bash
# ModelFlow AI — 应用版本一键回滚（TASK-P10-004）
# 用法: bash scripts/rollback.sh <上一个版本号>   例如: bash scripts/rollback.sh 1.0.0
# 行为: 将 .env 的 MODELFLOW_VERSION 切到目标 tag，按 worker → api → nginx 顺序重建，
#       轮询 /health /ready 最多 30 秒。
# Schema 政策: 数据库结构回滚【不自动】执行（详设 12/05：禁止自动 down）。
#       若新版本含不兼容迁移，须先 bash scripts/restore.sh <升级前备份> --db modelflow --yes。
set -euo pipefail

PREV="${1:-}"
[[ -n "$PREV" ]] || { echo "用法: bash scripts/rollback.sh <上一个版本号>" >&2; exit 2; }

cd "$(dirname "$0")/../deployments"

[[ -f .env ]] || { echo "ERROR: deployments/.env 不存在" >&2; exit 1; }

echo "[rollback] MODELFLOW_VERSION -> $PREV"
if grep -q "^MODELFLOW_VERSION=" .env; then
  sed -i.bak "s/^MODELFLOW_VERSION=.*/MODELFLOW_VERSION=$PREV/" .env && rm -f .env.bak
else
  echo "MODELFLOW_VERSION=$PREV" >> .env
fi

echo "[rollback] worker 先行"
docker compose up -d --pull always worker 2>/dev/null || docker compose up -d worker
echo "[rollback] api"
docker compose up -d --pull always api 2>/dev/null || docker compose up -d api
echo "[rollback] nginx"
docker compose up -d nginx

echo "[rollback] 健康轮询（最多 30s）"
deadline=$((SECONDS + 30))
until curl -sf http://localhost/health >/dev/null 2>&1; do
  [[ $SECONDS -lt $deadline ]] || { echo "ERROR: 30 秒内 /health 未就绪" >&2; exit 1; }
  sleep 2
done
curl -sf http://localhost/ready >/dev/null && echo "[rollback] /health /ready OK"

echo "[rollback] 完成。若本次升级包含 schema 迁移，请评估是否需要 restore.sh 恢复预升级备份。"
