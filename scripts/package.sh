#!/usr/bin/env bash
# ModelFlow AI — V1.0 交付包组装（TASK-P10-007）
# 用法: bash scripts/package.sh [版本号，默认读 VERSION 文件]
# 产物: release/v<VER>/modelflow-v<VER>.tar.gz
# 布局: 包根含 compose、.env.example、README/UPGRADE/CHANGELOG/LICENSE/VERSION、
#       nginx.conf、scripts/、migrations/、web/dist/、Dockerfiles。
set -euo pipefail

cd "$(dirname "$0")/.."
VERSION="${1:-$(cat VERSION)}"
STAGE="dist-package/modelflow-v$VERSION"
OUT_DIR="release/v$VERSION"
TARBALL="$OUT_DIR/modelflow-v$VERSION.tar.gz"

echo "[package] version=$VERSION stage=$STAGE"
rm -rf "$STAGE"
mkdir -p "$STAGE"/{scripts,migrations,web,deployments}

# 应用与部署描述
cp README.md CHANGELOG.md LICENSE VERSION UPGRADE.md "$STAGE/" 2>/dev/null || true
cp deployments/docker-compose.yml deployments/compose.prod.yml \
   deployments/.env.example deployments/nginx.conf \
   deployments/api.Dockerfile deployments/worker.Dockerfile "$STAGE/deployments/"
# 包根平铺常用文件（详设包根布局）
cp deployments/docker-compose.yml deployments/compose.prod.yml deployments/.env.example deployments/nginx.conf "$STAGE/"
cp scripts/backup.sh scripts/restore.sh scripts/rollback.sh "$STAGE/scripts/"

# 数据库迁移文件
cp migrations/*.sql "$STAGE/migrations/"

# 前端产物（必须预先 npm run build）
if [[ -f web/dist/index.html ]]; then
  cp -r web/dist "$STAGE/web/dist"
else
  echo "ERROR: web/dist 不存在，先执行: npm --prefix web run build" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"
rm -f "$TARBALL"
tar -czf "$TARBALL" -C dist-package "modelflow-v$VERSION"
rm -rf "$STAGE"

echo "[package] OK -> $TARBALL ($(du -h "$TARBALL" | cut -f1))"
tar -tzf "$TARBALL" | head -20
