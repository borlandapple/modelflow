# ModelFlow AI — 升级与回滚手册（V1.0）

适用：`docker compose` 部署形态（Linux/Windows Docker Desktop 均适用）。
二进制裸机部署请参照 `docs/12-deployment/02|03` 手册对应章节。

## 1. 升级前检查清单

- [ ] 已通知使用方并确认维护窗口
- [ ] `bash scripts/backup.sh ./backups` 备份成功，且 `sha256` 文件存在
- [ ] 目标版本镜像可拉取（registry 或 `docker load` 离线包）
- [ ] 阅读目标版本 CHANGELOG，确认是否含 schema 迁移
- [ ] 磁盘余量 > 备份大小 × 2；postgres 容器健康（`pg_isready`）

## 2. 标准升级流程

```bash
cd deployments
# 1) 记录当前版本（回滚要用）
grep MODELFLOW_VERSION .env            # 记为 PREV_VERSION

# 2) 拉新镜像
MODELFLOW_VERSION=1.1.0 docker compose pull api worker

# 3) worker 先行，观察 30 分钟（TASK-P10-004）
MODELFLOW_VERSION=1.1.0 docker compose up -d worker
# 观察: docker compose logs -f worker --since=30m

# 4) 数据库迁移（独立步骤，禁止依赖应用自迁移）
MODELFLOW_VERSION=1.1.0 docker compose --profile tools run --rm migrate

# 5) api + nginx
MODELFLOW_VERSION=1.1.0 docker compose up -d api nginx
curl -sf http://localhost/health && curl -sf http://localhost/ready
```

> 生产使用 `compose.prod.yml` 时，命令追加 `-f docker-compose.yml -f compose.prod.yml`。

## 3. 回滚触发条件

满足任一即回滚：
- 错误率 > 5%（5 分钟窗口）
- 5xx 比率 > 1%
- /ready 持续不健康、账本写入异常、OpenAI 兼容面不可用

## 4. 一键回滚

```bash
bash scripts/rollback.sh <PREV_VERSION>
```

- 脚本按 worker → api → nginx 顺序切 tag 并轮询健康（30s 上限，实测 < 3 分钟）。
- **Schema 政策**：数据库结构不回滚（迁移工具禁止自动 down）。若新版本迁移含
  不兼容变更且旧版本必须回退 schema，走：
  ```bash
  bash scripts/restore.sh ./backups/modelflow-<升级前时间戳>.dump --db modelflow --yes
  bash scripts/rollback.sh <PREV_VERSION>
  ```
  Expand-Migrate-Contract 原则：优先采用向前兼容迁移（新列可空/默认值），避免需要
  schema 回滚的情形。

## 5. 匿名卷 → 命名卷迁移（历史遗留环境）

早期以 `docker run` 启动的 postgres 使用匿名卷，与本 compose 的 `postgres_data`
命名卷不互通。迁移一次即可：

```bash
# 1. 备份现有数据（指向旧容器名）
MF_PG_CONTAINER=<旧容器名> bash scripts/backup.sh ./backups

# 2. 停旧容器，起 compose 栈（会创建命名卷 + 空库）
docker stop <旧容器名> && docker rm <旧容器名>
cd deployments && docker compose up -d postgres
docker compose --profile tools run --rm migrate   # 建 schema

# 3. 恢复数据到命名卷库（生产库需显式确认）
bash scripts/restore.sh ./backups/modelflow-<stamp>.dump --db modelflow --yes
```

## 6. 版本兼容矩阵

| 组件 | 版本载体 | 回滚方式 |
|---|---|---|
| 应用 | 镜像 tag（MODELFLOW_VERSION） | rollback.sh |
| Schema | migrations/ 编号 + schema_migrations | 仅 restore 预升级备份 |
| 配置 | .env（键向后兼容是硬性要求） | git/手工 |
