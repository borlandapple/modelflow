# Phase 00 - 项目基础设施

**阶段编号：** P00  
**优先级：** P0（最高，阻塞所有后续阶段）  
**前置依赖：** 无  
**目标产出：** 可运行的空项目骨架 + 数据库 + CI 基础  

---

## 1. 阶段目标

建立 ModelFlow AI 的项目骨架，让任意一个 AI 编程工具或开发者克隆后，能够：

1. `docker compose up -d` 一键启动。
2. 后端 `go run ./cmd/api` 编译通过。
3. 前端 `pnpm dev` 启动成功。
4. PostgreSQL 连接正常，迁移可执行。
5. 种子数据可写入，管理员可登录。
6. `golangci-lint run ./...` 零错误。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| 系统总体架构设计 | `docs/01-architecture/01-系统总体架构设计.md` |
| 技术选型与开发规范 | `docs/01-architecture/04-技术选型与开发规范.md` |
| Go 代码目录结构规范 | `docs/01-architecture/07-Go项目代码目录结构规范.md` |
| 编码风格指南 | `docs/01-architecture/08-编码风格指南.md` |
| 数据库总体设计 | `docs/02-database/01-数据库总体设计.md` |
| Docker 部署架构设计 | `docs/12-deployment/01-Docker部署架构设计.md` |
| 本地开发快速启动指南 | `docs/14-ai-development/04-本地开发快速启动指南.md` |

---

## 3. 任务清单

### TASK-P00-001 项目根目录初始化

**负责：** 主开发者  
**产出：** 项目骨架目录

```
modelflow/
├── cmd/api/main.go          # 空入口
├── cmd/worker/main.go       # 空入口
├── cmd/migrate/main.go      # 迁移工具入口
├── internal/                # 15 个模块空目录
├── pkg/                     # 公共包空目录
├── migrations/              # SQL 迁移目录
├── web/                     # Vue 3 项目（用 pnpm create vue@latest）
├── deployments/             # Docker 配置目录
├── scripts/                 # 辅助脚本
├── docs/                    # 文档（已完成）
├── go.mod                   # go mod init github.com/modelflow/modelflow
├── Makefile
├── .gitignore
├── .golangci.yml            # 见编码风格指南
├── .editorconfig
├── .dockerignore
├── README.md
└── LICENSE
```

**验收：** `go build ./...` 编译通过（即使只是空入口）。

---

### TASK-P00-002 公共包（pkg/）实现

**负责：** 单 AI 工具  
**目录：** `pkg/errors/`、`pkg/middleware/`、`pkg/response/`、`pkg/idgen/`、`pkg/crypto/`

| 包 | 内容 | 关联文档 |
|---|---|---|
| `pkg/errors` | `AppError` 结构体 + 所有 `ErrorCode` 常量 | MF-01-006 异常处理 |
| `pkg/response` | Go 后端统一 HTTP 响应封装 `response.OK()` / `response.Fail()` | MF-03-001 API 总体规范 |
| `pkg/middleware` | RequestID、TraceID、CORS、Recovery、RateLimit 中间件 | MF-03-001 |
| `pkg/idgen` | UUID 生成器，封装 `google/uuid` | — |
| `pkg/crypto` | AES-256-GCM 加密解密，用于 Provider Secret | MF-10-003 密钥管理 |

**验收：** 每个包有 `_test.go` 单元测试覆盖核心逻辑。

---

### TASK-P00-003 Database 模块 + 迁移基础设施

**负责：** 单 AI 工具  
**目录：** `internal/database/` + `migrations/`

| 项 | 内容 |
|---|---|
| `internal/database/database.go` | `pgx` 连接池初始化、连接配置、健康检查 |
| `internal/database/migrate.go` | 自动迁移入口，调用 `golang-migrate` 或自写迁移器 |
| `migrations/0001_init.up.sql` | 所有业务表的初始建表语句（参考 MF-02-002） |
| `migrations/0001_init.down.sql` | 回滚脚本 |

**验收：** `go run ./cmd/migrate --migrate` 成功创建所有表。

---

### TASK-P00-004 Config 模块

**负责：** 单 AI 工具  
**目录：** `internal/config/`

| 项 | 内容 | 关联文档 |
|---|---|---|
| `internal/config/types.go` | 完整的 `Config` 结构体，所有字段带 mapstructure tag | MF-01-005 |
| `internal/config/loader.go` | 分层加载逻辑（Default → File → Env） | MF-01-005 |
| `internal/config/validate.go` | 配置校验函数 | MF-01-005 |
| `internal/config/logger.go` | 脱敏日志输出 | MF-01-005 |

**验收：** 配置结构体覆盖 MF-01-005 定义的全部环境变量；敏感字段在日志中自动脱敏。

---

### TASK-P00-005 Platform 基础设施

**负责：** 单 AI 工具  
**目录：** `internal/platform/`

| 项 | 内容 |
|---|---|
| HTTP Client Factory | 带超时、重试、熔断的 `http.Client` 创建 |
| Context Helpers | request_id / trace_id 在 context 中的存取 |
| Time / Clock | 可 mock 的时钟接口，便于测试 |

---

### TASK-P00-006 种子数据

**负责：** 单 AI 工具  
**文件：** `migrations/seed_admin.sql` + `scripts/seed-db.sh`

| 种子数据 | 说明 |
|---|---|
| 默认管理员 | `admin@modelflow.local` / `admin123`（仅开发环境） |
| 默认 API Key | `mf_dev_key_...` 关联管理员账户 |
| 内置 Provider | Ollama（enabled=true） + OpenAI Compatible（enabled=false）示例 |
| 内置模型 | qwen3.5:9b（实测可用本地）、deepseek-v4-1-flash-261017、gpt-4o-mini 等示例 |
| 内置价格 | 各模型的示例价格记录 |

---

### TASK-P00-007 Docker Compose 基础

**负责：** 单 AI 工具  
**目录：** `deployments/`

| 文件 | 内容 |
|---|---|
| `deployments/docker-compose.yml` | postgres + api（空） + worker（空） + nginx + ollama（可选） |
| `deployments/.env.example` | 完整的环境变量模板，所有项带注释 |
| `deployments/api.Dockerfile` | Go 多阶段构建（build + alpine runtime） |
| `deployments/worker.Dockerfile` | 同 api.Dockerfile，不同 CMD |
| `deployments/nginx.conf` | 反向代理：`/api` → api:8080，`/` → 前端静态资源 |

**验收：** `cd deployments && docker compose up -d --build` 成功；`curl http://localhost:8080/health` 返回 OK。

---

### TASK-P00-008 GitHub Actions CI

**负责：** 单 AI 工具  
**目录：** `.github/workflows/`

| 工作流 | 触发 | 步骤 |
|---|---|---|
| `ci.yml` | push / PR to develop | 1. go mod download 2. golangci-lint 3. go test ./... 4. go build |
| `frontend-ci.yml` | push / PR develop + web/ 变更 | 1. pnpm install 2. eslint 3. build |

---

### TASK-P00-009 Vue 3 前端骨架

**负责：** 单 AI 工具  
**目录：** `web/`

使用 `pnpm create vue@latest web` 创建，选项：
- TypeScript: Yes
- Vite: Yes  
- Router: Yes
- Pinia: Yes
- ESLint: Yes
- Prettier: Yes

初始页面：空的 Dashboard 页面骨架 + 侧边栏菜单骨架。

---

## 4. 验收标准（整体）

| # | 标准 | 验证命令 |
|---|---|---|
| 1 | 项目可编译 | `go build ./...` |
| 2 | Lint 零错误 | `golangci-lint run ./...` |
| 3 | 测试通过 | `go test ./...` |
| 4 | Docker 可启动 | `docker compose up -d --build` → 健康检查 OK |
| 5 | 前端可访问 | 浏览器打开 http://localhost |
| 6 | 管理员可登录 | 管理后台或 API 登录成功 |
| 7 | 数据库已初始化 | 所有业务表存在 |

---

## 5. 与后续阶段边界

完成 P00 后，以下阶段可以**并行启动**：

```
P01 Gateway ─────┐
P02 Provider ────┤  都依赖 P00 完成
P03 Cost ────────┤
P04 Prompt 分析 ─┤
P07 AUTO Router ─┘
```

这些阶段开发不同模块，接口边界已在设计文档中定义，互不阻塞。
