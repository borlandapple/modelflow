# ModelFlow AI

> Unified AI model access, Prompt optimization, automatic routing, and cost management platform.

**当前版本：1.0.0**（以 [`VERSION`](./VERSION) 为准）· 最新发布包：2026-11-30 · 完整功能历史见 [CHANGELOG.md](./CHANGELOG.md)。

> 📦 **发布包 vs 源码 HEAD**：下方「本次发布包内容」描述的是 2026-11-30 生成的 zip（迁移至 0044）；源码 HEAD 已继续演进至迁移 0048，并包含本轮功能与工程收口，**这些改动尚未打入 zip**。zip 只在用户明确要求打包时重新生成，届时以新的 SHA-256 与迁移数为准。

## 本次发布包内容（v1.0.0，2026-11-30 构建）

一键包：`release/win-launcher/modelflow-win-1.0.0.zip`（SHA-256 `1a56fdd2383625a6c6260e96c080f8816e61028c268045ae5c49c86a7d7cfc8a`，8.7M，共 89 个 SQL 至 0044）。这是 1.0.0 内的累积更新，版本号未变；已包含 GLM（0041）、Kimi/MiniMax（0042）、百度千帆/腾讯混元（0043）、Anthropic 官方 Provider（0044）与复杂度分析修复，3 个 exe 均为有效 PE 且已校验 `anthropic_payg` / `baidu_payg` / `hunyuan_payg` 等关键标记。重建命令：`bash scripts/package-win.sh`。

### 源码 HEAD 新增（尚未打入上述 zip，下次打包生效）

- **迁移 0045–0048**：六个轻量按量 Provider（硅基流动 / Gemini / xAI / OpenRouter / 小米 MiMo 等）、响应缓存条目表、路由决策可观测字段、告警规则与事件表。
- **Prompt 模板管理前端 CRUD**：模板创建 / 详情 / 更新接口与页面（内置模板只读），补齐 `prompt:read` 只读 POST 例外与前端写按钮 RBAC 门控。
- **配置与工程缺口收口**：`MOMELFLOW_WORKER_METRICS_ADDR` 与 Worker `:9091/metrics`/`/health`、`MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER` 真实接线、CI Postgres service + seed、tag 发布门禁补 `npm test`、前端 Vitest 测试框架与 83 个用例。
- **帮助文档全量同步**：站点帮助页 / HELP.md / API 规范与上述功能逐项对齐，rollback 口径修正为「真实执行 down.sql 回滚 DDL」。

**新增 Provider**
- `volc_agent_plan` / `volc_coding_plan`：火山方舟订阅套餐，默认端点 `/api/plan/v3`、`/api/coding/v3`，必须使用套餐专属 API Key。
- `aliyun_token_plan`：阿里云百炼 Token Plan，默认端点 `compatible-mode/v1`，推理模型自动发送 `enable_thinking:false`。
- `aliyun_coding_plan` / `aliyun_payg`：百炼 Coding Plan（套餐 Key，端点 `coding.dashscope.aliyuncs.com/v1`）与按量付费（`sk-` Key，默认北京 `compatible-mode/v1`）；Coding Plan 无 `/models`，连接测试改用极小 chat 探测，模型需手工注册。百炼三种计费模式 Key 与端点互不通用。
- `glm_payg` / `glm_coding_plan`：智谱 GLM 按量付费（`/api/paas/v4`）与 Coding Plan 订阅（`/api/coding/paas/v4`），Key 与端点互不通用。出站走 OpenAI 兼容协议，Anthropic 客户端通过网关 `POST /v1/messages` 接入；内置 GLM 模型目录同步，套餐边际成本建议设为 0。详见 `docs/04-provider/11-智谱GLM按量与Coding Plan接入规范.md`。
- `kimi_payg` / `kimi_coding_plan`：Kimi 开放平台按量（`api.moonshot.cn/v1`，模型带 `kimi-` 前缀）与 Code 会员订阅（`api.kimi.com/coding/v1`，模型无前缀），两套 Key/计费独立；K3 系列固定参数与 thinking 由适配器自动移除。详见 `docs/04-provider/12-Kimi按量与Code会员接入规范.md`。
- `minimax_payg` / `minimax_m_plan`：MiniMax 按量（`sk-api-`）与 M Plan 订阅（`sk-cp-`），端点主机相同但计费身份不同；M3.1-Flash 强制思考，适配器改 `thinking:adaptive` 与 `max_completion_tokens`。详见 `docs/04-provider/13-MiniMax按量与M Plan接入规范.md`。
- `baidu_payg` / `baidu_token_plan`：百度千帆按量（`/v2`）与 Token Plan 订阅（企业版 `/v2/tokenplan/team`，个人版/福利包手填 `/v2`）；仅支持开启思考的模型自动移除 `thinking:disabled`，ERNIE 模型补 `reasoning_effort:low`。详见 `docs/04-provider/14-百度千帆按量与Token Plan接入规范.md`。
- `hunyuan_payg` / `hunyuan_token_plan`：腾讯混元按量（TokenHub `/v1`）与 Token Plan 订阅（`sk-tp-` Key，`/plan/v3`）；Hy4/Hy3 支持 `thinking:disabled`，内置目录含 Hy4 Flash/Hy4/Hy3 与 Auto 路由。订阅 Key 使用范围受厂商条款限制。详见 `docs/04-provider/15-腾讯混元按量与Token Plan接入规范.md`。
- `anthropic_payg`：Anthropic 官方 API 按量付费（`sk-ant-` Key，`api.anthropic.com/v1`），**首个原生 Messages 协议出站 Provider**（`POST /v1/messages` + `x-api-key` + `anthropic-version`）。系统消息提升为顶层 `system`、工具转 `input_schema`、缓存命中 Token 单独计费；模型同步优先 `GET /v1/models` 并回退内置 Claude 目录。详见 `docs/04-provider/16-Anthropic官方API接入规范.md`。
- `volc_payg`：火山方舟按量付费（`/api/v3`），与两个订阅套餐类型构成「订阅+按量」三件套，三类 Key 不可混用。详见 `docs/04-provider/17-火山方舟按量付费接入规范.md`。
- `siliconflow_payg` / `gemini_payg` / `xai_payg` / `openrouter_payg` / `xiaomi_mimo_payg`：分别为硅基流动（`api.siliconflow.cn/v1`）、Google Gemini（必须走 `/v1beta/openai` 兼容端点）、xAI Grok（`api.x.ai/v1`）、OpenRouter（`openrouter.ai/api/v1`）、小米 MiMo（`api.xiaomimimo.com/v1`）。六者共用轻量 OpenAI 兼容适配器 `paygcommon`（chat 探测 + 静态模型目录回退，无请求体改写）。详见 `docs/04-provider/18`–`22`。
- **Anthropic 兼容端点** `POST /v1/messages`：Claude Code 等 Anthropic SDK 可直接接入，支持流式 SSE、工具定义转换与 `x-api-key` 认证；复用同一路由/审计/failover 链路，OpenAI 端点不受影响。这是**入站**兼容层，与上面的 `anthropic_payg` **出站** Provider 是两个方向。
- **流式用量**：`POST /v1/chat/completions` 加 `"stream_options":{"include_usage":true}` 可在 `[DONE]` 前收到 `choices:[]` 的 usage 帧（数值与账本一致）；Anthropic 端点的 `message_delta.usage` 始终携带真实计数。（源码新增，尚未打入上述 zip）
- 管理页自动带出端点与名称，帮助中心和接入规范同步。
- 连接测试修复：火山套餐端点不支持 `GET /models`，已改用 `POST /chat/completions` 极小请求探测鉴权；用 `openai_compatible` 类型配套餐 URL 也会自动识别，升级重启后重测即可（原 Provider 无需删除重建）。
- 模型同步修复：火山套餐同样不支持 `GET /models` 拉取列表，改为返回内置官方模型目录（15 款），同步不再依赖上游；新模型默认停用，按需启用并把价格设为 0。
- 健康状态修复：后台探测超时 10s→30s，避免慢端点冷启动被误判为不健康；手动连接测试成功后即时写回列表状态，不再出现"弹窗健康、列表红标"。

**路由 / Prompt**
- 复杂度统一为四级 `trivial/simple/medium/complex`（预期输出 Token 80/200/500/1500）；策略保存只生成 draft，须「发布」才生效。
- 简单代码留本地、复杂代码升云；进入复杂等级或 8 维评分与置信度达标时云候选排到 Top1。
- 云推理模型关闭思考阶段，避免 token 预算被思考吃满导致空输出；`model_not_found` 候选级容错自动切换下一候选。
- AUTO 请求默认做五段式结构化 Prompt 改写（失败/超时降级原文，显式模型不受影响）。

**质量 / 界面**
- 质量引擎六维加权评分，Judge 已实现、默认关可开启；模型画像样本 ≥5 回灌路由。
- 质量页用模型名替代 UUID 展示；侧边栏六个功能分组 + 折叠动画；决策详情新增「返回决策列表」。
- 帮助页重写美化：渐变头图、标签导航、可搜索目录、症状速查卡片、代码块一键复制。

**运维 / 安全**
- 已吊销 API Key 可永久删除（`DELETE /api/v1/api-keys/{id}/permanent`），历史请求保留，审计事件 `APIKEY_DELETED`。
- 文档按实现全量校对：补齐三种订阅套餐、永久删除、复杂度四级、六维评分、Worker 真实职责、权限码与迁移/RLS 口径。

价格支持每 1M Token 报价直接录入（API `price_unit:"1m"` 或 `*_per_1m` 字段，自动换算为内部每 1K 口径），并新增独立的缓存命中价：上游回报 `cached_tokens` 时按缓存价计费，未配置时回退输入价，显式 0 表示缓存免费（迁移 0040，已包含在 zip 中）。

## 最简单上手（Windows 非技术用户）

拿到 `release/win-launcher/modelflow-win-1.0.0.zip` → 安装 [Docker Desktop](https://www.docker.com/products/docker-desktop/) → 解压双击 `modelflow-start.exe` → 浏览器自动打开管理后台。全程零命令行，详见 [`docs/15-user-guide/01-快速开始.md`](./docs/15-user-guide/01-快速开始.md)。构建一键包：`bash scripts/package-win.sh`。

> ✅ 一键包随启动器同时拉起 **api + worker**：结算补偿、质量画像重算、告警 Webhook 通知、代码沙箱作业均由后台 Worker 处理。退出启动器（回车或 Ctrl+C）会一并停止两个子进程；需要多实例或 TLS 等生产部署请用 Docker Compose。

以下为开发者方式。

## Quick Start (开发)

```bash
# 1. 准备环境配置
cp deployments/.env.example deployments/.env
# 编辑 .env：至少填写 MOMELFLOW_DATABASE_PASSWORD / MOMELFLOW_CRYPTO_MASTER_KEY

# 2. 起数据库 + 迁移 + 种子数据
cd deployments && docker compose up -d postgres
docker compose --profile tools run --rm migrate     # 建表
docker cp migrations/seed_admin.sql modelflow-postgres:/tmp/s.sql
docker exec -i modelflow-postgres psql -U modelflow -d modelflow -f /tmp/s.sql
cd ..

# 3. 后端（vendor 模式构建，无需网络下载 Go 依赖）
go build ./... && go test ./...
go run ./cmd/api                                     # 默认 :8080

# 4. 前端
npm --prefix web install
npm --prefix web run dev                             # :5173，代理到本机 :18080 或改 vite.config 到 :8080
# 登录：admin@modelflow.local / admin123（仅开发种子口令）
```

Dockerfile 含镜像源提示：本机若无法直连 Docker Hub，可先从镜像站拉取基础镜像并 retag：

```bash
docker pull docker.m.daocloud.io/library/golang:1.22-alpine && \
docker tag docker.m.daocloud.io/library/golang:1.22-alpine golang:1.22-alpine
# alpine:3.19 / nginx:1.27-alpine 同理
```

## Production Deployment

```bash
# 1. 构建或拉取镜像（VERSION 见 VERSION 文件）
docker compose -f deployments/docker-compose.yml -f deployments/compose.prod.yml \
  MODELFLOW_VERSION=1.0.0 build api worker            # 或从 registry pull

# 2. 启动（迁移独立执行；AUTO_MIGRATE 生产默认 false）
cd deployments
docker compose -f docker-compose.yml -f compose.prod.yml up -d postgres
MODELFLOW_VERSION=1.0.0 docker compose --profile tools run --rm migrate
MODELFLOW_VERSION=1.0.0 docker compose -f docker-compose.yml -f compose.prod.yml up -d

# 3. 验收
curl http://localhost/health http://localhost/ready
```

- 升级 / 回滚 / 备份 / 恢复：见 [UPGRADE.md](./UPGRADE.md) 与 `scripts/{backup,restore,rollback}.sh`
- V1.0 交付包：`bash scripts/package.sh` → `release/v1.0.0/modelflow-v1.0.0.tar.gz`
- Linux/Windows 生产手册：`docs/12-deployment/02|03`
- V1.0 验收记录：`release/v1.0.0/test-summary.md`、`docs/11-testing/07-V1.0验收测试用例.md`

## Architecture

- **Backend:** Go (stdlib net/http, Go 1.22 routing patterns) - Modular Monolith, 10 modules (Gateway/Provider/Router/Cost/Budget/Prompt/Quality/Auth/...)
- **Frontend:** Vue 3 + TypeScript + Vite + Pinia + Element Plus
- **Database:** PostgreSQL 16（vendor 锁定的 Go 依赖 + 编号迁移）
- **Deployment:** Docker Compose（dev 单机 + prod 镜像引用覆盖）

## Documentation

- **📘 完整帮助文档（推荐首读）**：[`docs/HELP.md`](./docs/HELP.md) —— 覆盖整个站点的操作指南 + API 调用示例 + 常见问题排错，含关键步骤提示语（如 BASE_URL 去哪找、API Key 如何生成）
- **使用文档**：[`docs/15-user-guide/`](./docs/15-user-guide/README.md) —— 按角色组织的专题指南（快速开始 / OpenAI API / AUTO 路由 / Provider 接入 / Prompt 优化 / 质量引擎 / 成本预算 / 后台操作 / 运维日常 / 认证与权限 / 错误码 FAQ）
- **外部验证脚本**：[`docs/external-verification-guide.md`](./docs/external-verification-guide.md) —— 可直接复制运行的 PowerShell 命令集，覆盖所有核心模块的端到端验证
- 设计文档：`docs/00–14` 分层（架构、数据库、API 契约、各模块详设、测试、部署、运维）
- 阶段任务与实现说明：`docs/14-ai-development/tasks/phase-*/`
- 发布工件：`VERSION` / `CHANGELOG.md` / `UPGRADE.md` / `release/v1.0.0/`

## License

Proprietary — 见 [LICENSE](./LICENSE)。Copyright (c) 2026 ModelFlow AI. All rights reserved.
