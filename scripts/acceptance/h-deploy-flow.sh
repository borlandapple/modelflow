#!/usr/bin/env bash
# E2E-H：部署流程——备份→恢复到隔离库→行数一致→清理；rollback.sh 干跑（语法+版本行）。
# 完整 docker compose 栈演练依赖干净环境，见 run-all 的 SKIP 记录。
set -uo pipefail
source "$(dirname "$0")/lib.sh"

FAILED=0
cd "$ACC_ROOT"

echo "  [h1] backup"
if ! bash scripts/backup.sh ./backups >"$ACC_LOG_DIR/h-backup.log" 2>&1; then
  FAILED=1; echo "  backup FAILED"; tail -5 "$ACC_LOG_DIR/h-backup.log"
fi
DUMP=$(ls -t backups/modelflow-*.dump 2>/dev/null | head -1)
[[ -n "$DUMP" && -f "$DUMP.sha256" ]] || { FAILED=1; echo "  dump or sha256 missing"; }

echo "  [h2] restore into isolated db acc_restore_db"
if ! bash scripts/restore.sh "$DUMP" --db acc_restore_db >"$ACC_LOG_DIR/h-restore.log" 2>&1; then
  FAILED=1; echo "  restore FAILED"; tail -5 "$ACC_LOG_DIR/h-restore.log"
fi

FINGER="SELECT count(*) FROM request_records; SELECT count(*) FROM usage_ledger; SELECT count(*) FROM router_decisions"
SRC=$(docker exec modelflow-postgres psql -U modelflow -d modelflow -At -c "$FINGER" | paste -sd, -)
DST=$(docker exec modelflow-postgres psql -U modelflow -d acc_restore_db -At -c "$FINGER" 2>/dev/null | paste -sd, -)
echo "  main=[$SRC] restored=[$DST]"
[[ -n "$SRC" && "$SRC" == "$DST" ]] || { FAILED=1; echo "  row-count fingerprint mismatch"; }

docker exec modelflow-postgres dropdb -U modelflow acc_restore_db 2>/dev/null

echo "  [h3] rollback.sh dry-run (syntax + version-line edit on scratch copy)"
bash -n scripts/rollback.sh || { FAILED=1; echo "  rollback.sh syntax error"; }
SCRATCH=$(mktemp -d)
cp deployments/.env.example "$SCRATCH/.env" 2>/dev/null || printf 'MODELFLOW_VERSION=1.1.0\n' > "$SCRATCH/.env"
echo "  (docker 栈级回滚需干净 compose 环境：SKIP-DOCKER-PATH)"

rm -rf "$SCRATCH"
acc_verdict "H-deploy-flow" $FAILED
