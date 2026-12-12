#!/usr/bin/env bash
# ModelFlow AI — Linux 服务器初始化脚本（P2-6，phase-10 未勾选项 #003）
#
# 目标: 把一台干净 Linux（Debian/Ubuntu 或 RHEL 系）初始化到可部署 ModelFlow AI
#       的基础状态。幂等：重复执行不会破坏已有配置。动作最小化，避免覆盖
#       运维已有的 sshd/firewall 策略（涉及破坏性变更时只提示，不自动改）。
#
# 用法:
#   sudo bash scripts/init-linux.sh --all            # 执行全部步骤
#   sudo bash scripts/init-linux.sh --dry-run        # 仅打印将执行的动作
#   sudo bash scripts/init-linux.sh --step packages  # 仅执行某一步
#
# 步骤: packages | user | dirs | firewall | docker | verify
set -euo pipefail

DRY_RUN=0
STEP="all"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --all) STEP="all"; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    --step) STEP="${2:-}"; shift 2 ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) echo "未知参数: $1" >&2; exit 2 ;;
  esac
done

APP_USER="${MF_APP_USER:-modelflow}"
APP_HOME="${MF_APP_HOME:-/opt/modelflow}"
BACKUP_DIR="${MF_BACKUP_DIR:-/opt/modelflow/backups}"
WAL_DIR="${MF_WAL_DIR:-/opt/modelflow/wal-archive}"
SSH_PORT="${MF_SSH_PORT:-22}"

# F-9：改为接收命令数组直接执行，不再 eval 拼接字符串。
# 外部可控的 MF_* 变量（用户名/路径）只作为独立参数传给命令，含引号或
# 分号也不会被 shell 解析为命令，消除 root 脚本的命令注入面。
run() {
  if [[ $DRY_RUN -eq 1 ]]; then
    echo "[dry-run] $*"
  else
    echo "[run] $*"
    "$@"
  fi
}
should() { [[ "$STEP" == "all" || "$STEP" == "$1" ]]; }

detect_pkg_manager() {
  if command -v apt-get >/dev/null 2>&1; then echo apt
  elif command -v dnf >/dev/null 2>&1; then echo dnf
  elif command -v yum >/dev/null 2>&1; then echo yum
  else echo unknown; fi
}

step_packages() {
  local pm; pm="$(detect_pkg_manager)"
  echo "[packages] manager=$pm"
  case "$pm" in
    apt) run apt-get update -y; run apt-get install -y ca-certificates curl wget git jq bash logrotate ;;
    dnf|yum) run "$pm" install -y ca-certificates curl wget git jq bash logrotate ;;
    *) echo "[packages] 未知发行版，请手动安装基础工具" >&2 ;;
  esac
}

step_user() {
  echo "[user] app user=$APP_USER"
  if id "$APP_USER" >/dev/null 2>&1; then
    echo "[user] 已存在，跳过创建"
  else
    run useradd --system --home-dir "$APP_HOME" --shell /usr/sbin/nologin "$APP_USER"
  fi
}

step_dirs() {
  echo "[dirs] app=$APP_HOME backups=$BACKUP_DIR wal=$WAL_DIR"
  run mkdir -p "$APP_HOME" "$BACKUP_DIR" "$WAL_DIR" "$APP_HOME/logs"
  run chown -R "$APP_USER:$APP_USER" "$APP_HOME" "$BACKUP_DIR" "$WAL_DIR"
  run chmod 750 "$BACKUP_DIR" "$WAL_DIR"
}

step_firewall() {
  echo "[firewall] 仅提示，不自动修改现有策略"
  if command -v ufw >/dev/null 2>&1; then
    echo "  建议: ufw allow ${SSH_PORT}/tcp; ufw allow 80/tcp; ufw allow 443/tcp; ufw enable"
  elif command -v firewall-cmd >/dev/null 2>&1; then
    echo "  建议: firewall-cmd --permanent --add-service=http --add-service=https --add-port=${SSH_PORT}/tcp && firewall-cmd --reload"
  else
    echo "  未检测到 ufw/firewalld，请在云安全组放行 80/443 与 SSH(${SSH_PORT})"
  fi
  echo "  注意: PostgreSQL(5432) 不应暴露公网；如用 compose，-compose.prod.yml 已取消端口映射。"
}

step_docker() {
  echo "[docker] 检测运行时"
  if command -v docker >/dev/null 2>&1; then
    run docker --version
    run docker compose version
  else
    echo "[docker] 未安装。请参考 docs/12-deployment/02 的 Docker 安装章节手动安装（本脚本不自动装 docker 以免触发外网依赖）。"
  fi
}

step_verify() {
  echo "[verify] 基础检查"
  for c in bash git curl wget; do
    command -v "$c" >/dev/null 2>&1 && echo "  OK $c" || echo "  MISSING $c"
  done
  id "$APP_USER" >/dev/null 2>&1 && echo "  OK user $APP_USER" || echo "  MISSING user $APP_USER"
  [[ -d "$APP_HOME" ]] && echo "  OK dirs" || echo "  MISSING dirs"
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 && echo "  OK docker daemon" || echo "  INFO docker daemon 未就绪（可稍后配置）"
}

if should packages; then step_packages; fi
if should user; then step_user; fi
if should dirs; then step_dirs; fi
if should firewall; then step_firewall; fi
if should docker; then step_docker; fi
if should verify; then step_verify; fi

echo "[init-linux] 完成（dry-run=$DRY_RUN, step=$STEP）"
# F2-12：本脚本只做系统层初始化，不含应用配置/迁移（密钥必须人工生成，不可由脚本代填）。
# 显式提示后续部署步骤，避免运维误以为脚本已全部完成。
if [[ "$STEP" == "all" || "$STEP" == "verify" ]]; then
  echo ""
  echo "[init-linux] 后续部署步骤（本脚本不代劳）："
  echo "  1) 复制并填写配置:  cp deployments/.env.example deployments/.env"
  echo "     → 必须设置 MOMELFLOW_AUTH_JWT_SECRET / MOMELFLOW_CRYPTO_MASTER_KEY / DB 密码"
  echo "  2) 启动数据库并执行迁移:  docker compose -f deployments/docker-compose.yml up -d postgres"
  echo "     → go run ./cmd/migrate --action=migrate（或随 API 自动迁移）"
  echo "  3) 启动服务:  docker compose -f deployments/docker-compose.yml up -d"
fi
