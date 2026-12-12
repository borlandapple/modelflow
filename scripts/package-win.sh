#!/usr/bin/env bash
# Windows 一键启动包：release/win-launcher/modelflow-win-<VER>.zip
# 用法: bash scripts/package-win.sh
# 前置: web/dist 已构建（npm --prefix web run build）；本机或交叉 Go 工具链
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="/c/go/bin:/usr/local/go/bin:${PATH:-}"

VER="$(cat VERSION | tr -d '[:space:]')"
STAGE="dist-win/modelflow-win-$VER"
OUT="release/win-launcher"
GOOS_ENV=(GOOS=windows GOARCH=amd64)
# 构建期版本号：注入 pkg/version.Version，供 /health、/ready、/config/public 返回真实版本（F1-1）
LDFLAGS="-s -w -X github.com/modelflow/modelflow/pkg/version.Version=$VER"

if [[ ! -f web/dist/index.html ]]; then
  echo "ERROR: web/dist 不存在，先执行 npm --prefix web run build" >&2
  exit 1
fi

rm -rf "$STAGE"; mkdir -p "$STAGE/web" "$STAGE/migrations"

echo "[win-package] building windows binaries..."
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags="$LDFLAGS" -o "$STAGE/modelflow-start.exe"   ./cmd/launcher
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags="$LDFLAGS" -o "$STAGE/modelflow-api.exe"     ./cmd/api
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags="$LDFLAGS" -o "$STAGE/modelflow-migrate.exe" ./cmd/migrate
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags="$LDFLAGS" -o "$STAGE/modelflow-worker.exe"   ./cmd/worker

cp -r web/dist "$STAGE/web/dist"
cp migrations/*.sql "$STAGE/migrations/"
cp LICENSE "$STAGE/"
sed "s/{VERSION}/$VER/g" scripts/launcher-README.txt > "$STAGE/README.txt"

mkdir -p "$OUT"
ZIP="$OUT/modelflow-win-$VER.zip"
rm -f "$ZIP"

if command -v zip >/dev/null 2>&1; then
  (cd dist-win && zip -qr "../$ZIP" "modelflow-win-$VER")
else
  powershell -NoProfile -Command "Compress-Archive -Path '$(cygpath -w "$STAGE")' -DestinationPath '$(cygpath -w "$ZIP")'"
fi
rm -rf dist-win

echo "[win-package] OK -> $ZIP ($(du -h "$ZIP" | cut -f1))"
