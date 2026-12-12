#!/usr/bin/env bash
# macOS 一键启动包：release/mac-launcher/ModelFlow-<VER>.dmg
# 产物为 universal binary（arm64 + amd64），拖进 Applications 即用。
# 用法: bash scripts/package-mac.sh
# 前置: web/dist 已构建（npm --prefix web run build）；需在 macOS 上运行（依赖 lipo / hdiutil）。
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="/c/go/bin:/usr/local/go/bin:${PATH:-}"

VER="$(cat VERSION | tr -d '[:space:]')"
STAGE="dist-mac"
APP="$STAGE/ModelFlow.app"
OUT="release/mac-launcher"
DMG="$OUT/ModelFlow-$VER.dmg"
LDFLAGS="-s -w -X github.com/modelflow/modelflow/pkg/version.Version=$VER"

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "ERROR: 本脚本需在 macOS 上运行（lipo / hdiutil 为 macOS 工具）。" >&2
  echo "       在其它平台可先用 go build 交叉编译验证，但无法合成 universal 与 .dmg。" >&2
  exit 1
fi
if [[ ! -f web/dist/index.html ]]; then
  echo "ERROR: web/dist 不存在，先执行 npm --prefix web run build" >&2
  exit 1
fi
for tool in lipo hdiutil; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "ERROR: 找不到 $tool，请在 macOS 上运行并确保 Xcode 命令行工具可用。" >&2
    exit 1
  fi
done

rm -rf "$STAGE"
mkdir -p "$APP/Contents/MacOS/web" "$APP/Contents/MacOS/migrations" "$OUT"

# ---- 1. 交叉编译 arm64 + amd64，再 lipo 合成 universal ----
# 四个二进制都放进 Contents/MacOS：launcher 以自身目录为根查找同目录二进制、
# web/dist 与 migrations；API 进程的 api.Dir 也是该目录，ResolveWebDist 读 ./web/dist。
BINS=(
  "modelflow-start:launcher"
  "modelflow-api:api"
  "modelflow-migrate:migrate"
  "modelflow-worker:worker"
)
for entry in "${BINS[@]}"; do
  name="${entry%%:*}"; pkg="${entry##*:}"
  echo "[mac-package] building universal $name ..."
  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -mod=vendor -ldflags="$LDFLAGS" -o "$STAGE/$name.arm64" "./cmd/$pkg"
  CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -mod=vendor -ldflags="$LDFLAGS" -o "$STAGE/$name.x86_64" "./cmd/$pkg"
  lipo -create "$STAGE/$name.arm64" "$STAGE/$name.x86_64" -output "$APP/Contents/MacOS/$name"
  chmod +x "$APP/Contents/MacOS/$name"
  rm -f "$STAGE/$name.arm64" "$STAGE/$name.x86_64"
done

# ---- 2. 静态资源与迁移 ----
cp -r web/dist "$APP/Contents/MacOS/web/dist"
cp migrations/*.sql "$APP/Contents/MacOS/migrations/"

# ---- 3. Info.plist ----
cat > "$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>              <string>ModelFlow</string>
  <key>CFBundleDisplayName</key>       <string>ModelFlow AI</string>
  <key>CFBundleIdentifier</key>        <string>local.modelflow.launcher</string>
  <key>CFBundlePackageType</key>       <string>APPL</string>
  <key>CFBundleVersion</key>           <string>$VER</string>
  <key>CFBundleShortVersionString</key><string>$VER</string>
  <key>CFBundleExecutable</key>        <string>modelflow-start</string>
  <key>LSMinimumSystemVersion</key>    <string>11.0</string>
  <key>NSHighResolutionCapable</key>   <true/>
  <key>LSUIElement</key>               <false/>
</dict>
</plist>
EOF
# launcher 通过路径自动识别 .app 形态（inAppBundle），无需包装脚本传 -app。

# ---- 4. 包内说明 + 停止脚本（放在 DMG 根目录，与 .app 并列）----
sed "s/{VERSION}/$VER/g" scripts/launcher-README-mac.txt > "$STAGE/README.txt"
cat > "$STAGE/停止 ModelFlow.command" <<'EOF'
#!/bin/bash
# 双击停止 ModelFlow（launcher 收到 SIGTERM 后会一并停掉 api / worker）。
pkill -TERM -f "ModelFlow.app/Contents/MacOS/modelflow-start" 2>/dev/null || true
sleep 1
pkill -TERM -f "ModelFlow.app/Contents/MacOS/modelflow-api" 2>/dev/null || true
pkill -TERM -f "ModelFlow.app/Contents/MacOS/modelflow-worker" 2>/dev/null || true
echo "ModelFlow 已停止。"
EOF
chmod +x "$STAGE/停止 ModelFlow.command"
ln -s /Applications "$STAGE/Applications"   # 引导用户把 app 拖进 Applications

# ---- 5. 生成 DMG（UDZO 压缩，可拖拽安装）----
rm -f "$DMG"
hdiutil create -volname "ModelFlow $VER" -srcfolder "$STAGE" -ov -format UDZO "$DMG"
rm -rf "$STAGE"

echo "[mac-package] OK -> $DMG ($(du -h "$DMG" | cut -f1))"
echo "[mac-package] universal: arm64 + x86_64；拖 ModelFlow.app 到 Applications 后双击启动。"
