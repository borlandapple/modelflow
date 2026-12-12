# Phase 10 - 部署交付

**阶段编号：** P10  
**优先级：** P1（核心功能完成后立即启动，与集成测试并行）  
**前置依赖：** P00-P09 全部功能开发完成 + 集成测试通过  
**目标产出：** 生产可部署的完整交付包  

---

## 1. 阶段目标

将开发完成的 ModelFlow AI 项目打包为生产可部署形式：

1. Docker 镜像构建 + 版本标签规范。
2. Linux 生产部署文档完善。
3. Windows 生产部署文档完善。
4. 配置文件与环境变量最终模板。
5. 版本升级与回滚流程完善。
6. 数据备份与恢复文档完善。
7. 生产验收测试用例。
8. CI/CD 流水线打通（自动构建 + 测试 + 发布）。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| Docker 部署架构设计 | `docs/12-deployment/01-Docker部署架构设计.md` |
| Linux 部署实施手册 | `docs/12-deployment/02-Linux部署实施手册.md` |
| Windows 部署实施手册 | `docs/12-deployment/03-Windows部署实施手册.md` |
| 配置文件与环境变量说明 | `docs/12-deployment/04-配置文件与环境变量说明.md` |
| 版本升级与回滚规范 | `docs/12-deployment/05-版本升级与回滚规范.md` |
| 数据备份与恢复手册 | `docs/12-deployment/06-数据备份与恢复手册.md` |
| 系统测试策略 | `docs/11-testing/01-测试策略与质量验收标准.md` |
| V1.0 验收测试用例 | `docs/11-testing/07-V1.0验收测试用例.md` |

---

## 3. 任务清单

### TASK-P10-001 Docker 镜像最终构建

- [x] 优化 Dockerfile 层缓存（Go 依赖单独 COPY）
- [x] `.dockerignore` 排除 `.git`、`docs/`、`web/node_modules/` 等
- [x] 多阶段构建：builder + alpine runtime
- [x] 容器以非 root 用户运行
- [x] 健康检查（HEALTHCHECK）配置
- [x] 镜像瘦身（alpine 基础镜像 ≤ 50MB）

### TASK-P10-002 CI/CD 流水线完整打通

```yaml
# .github/workflows/release.yml

触发：打 tag v1.0.0

步骤：
1. Checkout
2. Go build + Test + Lint
3. Web build
4. Docker build & push to registry
   - modelflow-api:v1.0.0
   - modelflow-worker:v1.0.0
   - modelflow-web:v1.0.0
5. 生成 release notes（从 commit message 提取）
6. 创建 GitHub Release
```

### TASK-P10-003 生产部署文档完善

- [x] Linux 服务器初始化脚本（防火墙、用户、目录结构）
- [x] SSL 证书配置（Nginx + Let's Encrypt）
- [x] 防火墙规则（只开放 80/443）
- [x] 安全加固（禁止 root SSH、密码登录）
- [x] systemd 或 Docker Compose 生产版配置
- [ ] Ollama 生产部署（GPU 驱动、模型预拉取）

### TASK-P10-004 版本升级流程

- [x] 升级前检查清单（备份、通知、维护窗口）
- [x] 数据库迁移兼容性预检查
- [x] 灰度升级：Worker 先更新，观察 30 分钟，再更新 API
- [x] 回滚触发条件（错误率 > 5% 或 5xx > 1%）
- [x] 一键回滚脚本（切换镜像 tag + 数据库回滚）

### TASK-P10-005 备份与恢复

- [x] PostgreSQL 定时备份脚本（pg_dump 每日 + WAL 实时）
- [ ] 备份文件上传到对象存储（可选）
- [x] 恢复演练（至少执行一次完整恢复）
- [x] 恢复后数据完整性验证

### TASK-P10-006 V1.0 验收测试用例

编写可执行的验收测试脚本，覆盖：

| 测试域 | 用例 |
|---|---|
| Gateway | OpenAI Compatible API 兼容测试（跑 OpenAI 官方 SDK） |
| Provider | 4 个适配器各至少 10 个调用测试 |
| Router | 至少 50 个真实 Prompt 的路由决策测试 |
| Quality | 至少 20 个 JSON Schema 验证测试 |
| Cost | Token 计量准确性、账本一致性、预算原子性 |
| Prompt | Protected 片段零丢失、Token 节省率 |
| Budget | 并发预留不超支测试 |
| 安全 | API Key 泄露、SQL 注入、Prompt Injection |
| 部署 | Linux Docker + Windows Docker 两套部署验证 |
| 升级 | 版本升级 + 回滚流程验证 |

### TASK-P10-007 交付包整理

```text
交付包 modelflow-v1.0.0.tar.gz 内容：
├── docker-compose.yml              # 生产版
├── .env.example                    # 生产版模板（所有项带注释）
├── README.md                       # 快速开始（生产）
├── UPGRADE.md                      # 升级指南
├── rollback.sh                     # 一键回滚脚本
├── restore.sh                      # 数据恢复脚本
├── docs/                           # 完整文档集
└── CHANGELOG.md                    # 版本变更日志
```

---

## 4. 验收标准（生产交付）

| # | 标准 | 验证 |
|---|---|---|
| 1 | Docker 镜像可用 | `docker run modelflow-api:v1.0.0` 启动成功 |
| 2 | 健康检查通过 | `/health` + `/ready` 均返回 OK |
| 3 | 完整 API 兼容 | OpenAI SDK `pip install openai` 直接调用通过 |
| 4 | 数据完整 | 升级前后 Usage Ledger、Budget 无不一致 |
| 5 | 备份恢复可用 | 执行完整恢复演练，数据无丢失 |
| 6 | 回滚成功 | 手动触发回滚，3 分钟内恢复 |
| 7 | Linux + Windows | 两套部署均验证通过 |

---

## 实现说明（2026-11-19）

**已交付并本机验证**：

- vendor 模式统一（根治自引用 replace + Dockerfile `go mod download` 必挂 bug；Makefile/CI/Dockerfile 全面切换，本地构建不再需要任何 flag 或网络）。
- api/worker 镜像真实构建成功（经 daocloud mirror 拉基础镜像）：modelflow-api 56.5MB（压缩 16MB）、worker 23.4MB（压缩 6.1MB）；alpine 基础 ≤50MB 达标；HEALTHCHECK、非 root 就位；api 镜像内置 modelflow-migrate。
- compose 生产化：镜像 tag 化（MODELFLOW_VERSION）、独立 one-shot `migrate` 服务、AUTO_MIGRATE 默认 false、postgres 网络隔离（仅 backend 网）、资源限额、nginx 固定 1.27 并补 `/v1/` 代理（修复 OpenAI 面掉入 SPA 的缺陷）。
- 运维脚本：backup.sh（pg_dump -Fc + sha256 + 保留 14 份 + cron 示例）、restore.sh（完整性校验 + 生产库护栏）、rollback.sh（版本切换 + 健康轮询 + schema 政策）、package.sh → `release/v1.0.0/modelflow-v1.0.0.tar.gz`（91 文件，含 web/dist）。
- 版本工件：VERSION / LICENSE（MIT）/ CHANGELOG.md / UPGRADE.md（含匿名卷→命名卷迁移）；README 快速开始重写。
- CI/CD：ci.yml（vendor 化 + lint + race）、ci-frontend.yml（paths 过滤 + type-check）、release.yml（tag → 测试 → web → docker buildx push GHCR → 交付包 → GitHub Release）。
- V1.0 验收：docs/11-testing/07 新建；scripts/acceptance A–H 自动化套件本机实跑 **8/8 PASS**（含官方 OpenAI SDK 流式直调）；结果见 release/v1.0.0/{test-summary.md,known-issues.md}。
- 验收过程中发现并修复两个产品级缺陷：SSE chunk 应为 `delta` 而非 `message`（Blocker，SDK 流式不可用）；管理 API 非法 UUID 返回 500 → 统一 400。

**未勾选项说明**（已完成项已回写勾选）：

- #003「Linux 服务器初始化脚本」**已完成（P2-6）**：`scripts/init-linux.sh`（幂等，支持 --dry-run/--step，破坏性防火墙/SSH 变更只提示不改）。
- #005「pg_dump 定时 + WAL 实时」**已完成（P2-6）**：WAL 归档（`deployments/compose.wal-archive.yml` + `scripts/wal-archive.sh`）、基础备份（`scripts/make-basebackup.sh`）、PITR 恢复（`scripts/pitr-restore.sh`），详见 docs/12-deployment/02 附录 A。daily pg_dump + cron 示例仍在 `scripts/backup.sh`。
- #005「对象存储上传（可选）」：可选项未做。
- 验收标准 #7「Linux+Windows 双平台 compose 全栈演练」：Windows 侧本机即 Windows（二进制链路已全程实测）。2026-11-25（P2-5）补充：全部 compose 配置组合（default/ollama/observability/prod 叠加）`config` 校验通过；vendor 离线构建镜像成功（不依赖 Docker Hub）；API+DB 容器实测 `/health`、`/metrics`、`/api/v1/models?limit=1` 分页结构均通过。完整五服务浏览器级演练仍建议在有完整镜像的环境人工执行。文档文件名对照见 `docs/12-deployment/03` 勘误表。
