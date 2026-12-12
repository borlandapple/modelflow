# ModelFlow AI

**统一的 AI 模型接入 · Prompt 优化 · 智能路由 · 成本管理网关**

**版本** `1.0.0` · **Go** `1.22` · **Vue** `3` · **许可证** [MIT](./LICENSE) · [CI](https://github.com/borlandapple/modelflow/actions/workflows/ci.yml) · [CI Frontend](https://github.com/borlandapple/modelflow/actions/workflows/ci-frontend.yml)

[完整帮助文档](./docs/HELP.md) · [快速开始](./docs/15-user-guide/01-快速开始.md) · [API 规范](./docs/03-api/) · [更新日志](./CHANGELOG.md)

---

ModelFlow 是一个自托管的 AI 网关：把多家大模型厂商的计费模式与协议差异收敛到统一的 OpenAI 兼容接口，在此之上提供自动路由、Prompt 优化、质量评测、成本预算与可观测能力。后端为 Go 模块化单体，前端为 Vue 3 管理后台；Windows 一键包与 macOS `.app`（通用二进制，支持 Apple Silicon / Intel）均可零命令行启动。

> **版本说明**：当前版本 `1.0.0`（以 [`VERSION`](./VERSION) 为准），完整功能演进见 [`CHANGELOG.md`](./CHANGELOG.md)。

## 目录

- [核心特性](#核心特性)
- [界面预览](#界面预览)
- [快速开始](#快速开始)
  - [一键启动（Windows 非技术用户）](#一键启动windows-非技术用户)
  - [macOS 一键启动（.app 拖进 Applications）](#macos-一键启动app-拖进-applications)
  - [Linux 与 macOS（Docker Compose）](#linux-与-macosdocker-compose)
  - [源码开发模式（可选）](#源码开发模式可选)
- [如何使用](#如何使用)
  - [1. 接入 Provider 并同步模型](#1-接入-provider-并同步模型)
  - [2. 创建数据面 API Key](#2-创建数据面-api-key)
  - [3. 发起第一个请求](#3-发起第一个请求)
  - [4. 用 OpenAI SDK 接入](#4-用-openai-sdk-接入)
  - [5. Claude Code / Anthropic 客户端接入](#5-claude-code--anthropic-客户端接入)
- [生产部署](#生产部署)
- [系统架构](#系统架构)
- [文档](#文档)
- [许可证](#许可证)

## 核心特性

**模型接入** — 统一 OpenAI 兼容接口，覆盖按量与订阅两类计费：

| 类别 | 已接入 Provider |
| --- | --- |
| 按量付费 | `volc_payg` · `aliyun_payg` · `glm_payg` · `kimi_payg` · `minimax_payg` · `baidu_payg` · `hunyuan_payg` · `anthropic_payg` · `siliconflow_payg` · `gemini_payg` · `xai_payg` · `openrouter_payg` · `xiaomi_mimo_payg` |
| 订阅 / 套餐 | 火山方舟（Coding / Agent Plan）· 阿里云百炼（Token Plan / Coding Plan）· 智谱 GLM Coding Plan · Kimi Code · MiniMax M Plan · 百度千帆 Token Plan · 腾讯混元 Token Plan |
| 入站兼容 | `POST /v1/messages` Anthropic 兼容端点，Claude Code 等 SDK 可直接接入；流式 SSE 与 `include_usage` 用量帧 |

各 Provider 的密钥形态、默认端点与适配细节见 [`docs/04-provider/`](./docs/04-provider/)（规范 08–22）。注意：同一厂商的按量与订阅 Key / 端点通常互不通用。

**智能路由与 Prompt** — 四级复杂度（`trivial/simple/medium/complex`）驱动的策略路由，简单请求留本地、复杂请求上云；AUTO 请求默认做五段式结构化 Prompt 改写（失败降级原文）；云推理模型自动关闭思考阶段以避免 token 预算耗尽导致空输出；候选级 `model_not_found` 容错自动切换。策略保存为 draft，须「发布」才生效。

**质量与成本** — 六维加权评分的质量引擎（Judge 默认关闭、可开启），模型画像样本 ≥5 回灌路由；每 1M Token 报价录入与缓存命中独立计价；预算与配额管控、会话与请求账本、成本归因。

**安全与运维** — JWT + RBAC + API Key 鉴权，多租户隔离与跨租户越权防护；密钥加密存储；API Key 永久删除保留历史审计；后台 Worker 处理结算补偿、画像重算、告警 Webhook 与代码沙箱作业；迁移 / RLS / 备份恢复 / 回滚体系完备。

## 界面预览

| 帮助中心 | Provider 接入 |
| :---: | :---: |
| ![帮助中心](./docs/screenshots/help-index.png) | ![Provider 接入](./docs/screenshots/providers.png) |

| 模型管理 | 路由决策 |
| :---: | :---: |
| ![模型管理](./docs/screenshots/models.png) | ![路由决策](./docs/screenshots/decision-list.png) |

| 用量与成本 | 告警规则 |
| :---: | :---: |
| ![用量与成本](./docs/screenshots/usage.png) | ![告警规则](./docs/screenshots/alerts.png) |

## 快速开始

### 一键启动（Windows 非技术用户）

下载 `release/win-launcher/modelflow-win-1.0.0.zip` → 安装 [Docker Desktop](https://www.docker.com/products/docker-desktop/) → 解压后双击 `modelflow-start.exe` → 浏览器自动打开管理后台。全程零命令行，详见 [快速开始指南](./docs/15-user-guide/01-快速开始.md)。

> ✅ 启动器会同时拉起 **api + worker**：结算补偿、质量画像重算、告警 Webhook、代码沙箱作业均由后台 Worker 处理。退出启动器（回车或 Ctrl+C）会一并停止子进程；多实例或 TLS 等生产部署请用 Docker Compose。
>
> 📦 一键包随附 `.env` 含启动器自动生成的加密主密钥与 JWT 密钥，请勿删除或外传；如需重新打包运行 `bash scripts/package-win.sh`。

### macOS 一键启动（.app 拖进 Applications）

在 **macOS** 上构建 `.dmg`（通用二进制，同时支持 Apple Silicon 与 Intel），拖进 Applications 后双击即用：

```bash
npm --prefix web run build        # 前置：生成 web/dist
bash scripts/package-mac.sh       # 需在 macOS 上运行，依赖 lipo / hdiutil
# 产物：release/mac-launcher/ModelFlow-<版本>.dmg
```

打开 DMG → 把 `ModelFlow.app` 拖进 Applications → 首次右键「打开」放行（应用未做 Apple 签名）→ 自动拉起 Docker 数据库并打开管理后台。停止服务用 DMG 内的「停止 ModelFlow.command」。`.env` 与 `launcher.log` 放在 `~/Library/Application Support/ModelFlow/`（不写进 app bundle，升级覆盖不丢密钥），详见包内 `README.txt`。

> ⚠️ 必须在 macOS 上构建：`lipo`（合成 universal 二进制）与 `hdiutil`（生成 `.dmg`）为 macOS 工具，其它平台只能交叉编译单个架构。与下面的 Compose 方式**二选一**，避免同名 `modelflow-postgres` 容器冲突。

### Linux 与 macOS（Docker Compose）

适用于 Linux 与 macOS：需 Docker Engine 或 Docker Desktop（含 Compose v2）。以下命令在**仓库根目录**执行，用全栈镜像方式启动。

```bash
# 1. 准备环境配置
cp deployments/.env.example deployments/.env
# 编辑 deployments/.env，至少填写三项：
#   MOMELFLOW_DATABASE_PASSWORD=<强密码>
#   MOMELFLOW_CRYPTO_MASTER_KEY=<openssl rand -base64 32 的输出>
#   MOMELFLOW_AUTH_JWT_SECRET=<openssl rand -hex 32 的输出>

# 2. 构建前端产物（由 api 进程托管 web/dist）
npm --prefix web run build

# 3. 起数据库 → 迁移 → 种子数据 → 全栈服务（均在 deployments 目录）
cd deployments
docker compose build api worker
docker compose up -d postgres
docker compose --profile tools run --rm migrate      # 建表
cd ..
make seed                                            # 注入管理员/演示数据（根目录执行）
cd deployments && docker compose up -d api worker nginx && cd ..

# 4. 验收并登录
curl http://localhost/health                         # {"status":"ok",...}
# 浏览器打开 http://localhost/ ，登录 admin@modelflow.local / admin123（仅开发种子口令）
```

> 💡 macOS 上 Docker Desktop 默认已带 Compose v2；Linux 若用 apt 安装的旧版 `docker-compose`，请改用 `docker compose`（v2）以匹配本项目的配置语法。
>
> ⚠️ 一键包与 Compose 方式**二选一**：两者创建同名容器 `modelflow-postgres` 但数据卷不同，混用会报容器名冲突或"数据像是没了"。切换方法见 [快速开始指南](./docs/15-user-guide/01-快速开始.md)。

### 源码开发模式（可选）

日常开发可只起 PostgreSQL，Go 与前端分别运行（Go 依赖由 `vendor/` 锁定，无需联网下载）：

```bash
# 前置：Go 1.22+、Node 20+、Docker（仅用于 PostgreSQL）
cd deployments && docker compose up -d postgres && cd ..
make migrate && make seed
go run ./cmd/api                                     # :8080
npm --prefix web install && npm --prefix web run dev # :5173，代理到 :18080 或改 vite.config 到 :8080
```

若本机无法直连 Docker Hub，可先从镜像站拉取基础镜像并 retag：

```bash
docker pull docker.m.daocloud.io/library/golang:1.22-alpine && \
docker tag docker.m.daocloud.io/library/golang:1.22-alpine golang:1.22-alpine
# alpine:3.19 / nginx:1.27-alpine 同理
```

## 如何使用

启动后用管理员账号（`admin@modelflow.local` / `admin123`，仅开发种子口令）登录管理后台，按下面四步即可接入并使用模型网关。

### 1. 接入 Provider 并同步模型

进入「Provider 管理」→ 新增，选择厂商类型，填写服务商 API Key 与 Base URL，保存后「同步模型」把可用模型加入注册表；再到「模型管理」确认模型处于启用状态。

- 按量付费填标准 API Key；**订阅 / 套餐必须用套餐专属 Key 与专属端点**（如 GLM Coding Plan 为 `/api/coding/paas/v4`），与按量 Key 不通用。各厂商的 Key 形态与默认端点见 [`docs/04-provider/`](./docs/04-provider/)。
- 本地推理（Ollama）Base URL 为 `http://localhost:11434`，无需 API Key。
- 不发请求也要开通：订阅套餐若需从「模型管理」拉取模型列表，Provider 的「模型查询端点」会用到套餐 Key。

### 2. 创建数据面 API Key

进入「API Key」→ 新建，勾选所需能力（如 `chat`），创建后**立即复制保存**——密钥以 `mf_` 开头，库中仅存哈希，关闭弹窗后无法再次查看明文。

- 数据面 `/v1/*` 用 API Key 鉴权：`Authorization: Bearer mf_xxx`
- 控制面 `/api/v1/*`（管理 API）用登录签发的 JWT，二者不可混用
- API Key 的权限 = Owner 用户的角色权限；禁用 Owner 用户会使其所有 Key 立即失效

### 3. 发起第一个请求

把 `your-host` 换成部署地址（Nginx 反代时直接用域名，本地开发为 `localhost:8080`）：

```bash
curl http://your-host/v1/chat/completions \
  -H "Authorization: Bearer mf_xxx" -H "Content-Type: application/json" \
  -d '{"model":"auto","messages":[{"role":"user","content":"解释一下幂等"}],"max_tokens":300}'
```

`model` 三种写法：`"auto"`（AUTO 智能路由，自动选模型并在 `modelflow_warnings` 回显路由说明）、外部模型 ID（如 `gpt-4o-mini`）、注册表 UUID。先查当前租户可用模型：

```bash
curl -H "Authorization: Bearer mf_xxx" http://your-host/v1/models
```

需要流式输出时加 `"stream":true`；想在流中拿到 token 用量，再加 `"stream_options":{"include_usage":true}`，网关会在 `[DONE]` 前追加一个 usage 帧。

### 4. 用 OpenAI SDK 接入

只需改两个参数：`base_url` 指向网关 `/v1`（注意必须以 `/v1` 结尾），`api_key` 填上面的 `mf_` Key。

```python
from openai import OpenAI
client = OpenAI(base_url="http://your-host/v1", api_key="mf_xxx")
resp = client.chat.completions.create(
    model="auto", messages=[{"role": "user", "content": "你好"}])
print(resp.choices[0].message.content)
```

```javascript
import OpenAI from "openai";
const client = new OpenAI({ baseURL: "http://your-host/v1", apiKey: "mf_xxx" });
const resp = await client.chat.completions.create({
  model: "auto", messages: [{ role: "user", content: "你好" }] });
console.log(resp.choices[0].message.content);
```

### 5. Claude Code / Anthropic 客户端接入

Anthropic 兼容端点 `POST /v1/messages` 让 Claude Code、Anthropic SDK 直接接入，用 `x-api-key`（或 `Authorization: Bearer`）携带 API Key，并共用同一套路由 / AUTO / 预算 / 审计链路。

```bash
curl http://your-host/v1/messages -H "x-api-key: mf_xxx" -H "content-type: application/json" \
  -d '{"model":"auto","max_tokens":200,"messages":[{"role":"user","content":"你是谁"}]}'
```

客户端侧把 Anthropic API 的 Base URL 指向网关（如 Claude Code 设置 `ANTHROPIC_BASE_URL=http://your-host`、`ANTHROPIC_API_KEY=mf_xxx`），即可把 Claude Code 的流量接入 ModelFlow。注意当前入站工具调用以文本降级表达，详见 [Anthropic 兼容接口规范](./docs/03-api/10-Anthropic兼容接口规范.md)。

> 📖 更完整的使用说明见 [用户指南](./docs/15-user-guide/README.md)：[OpenAI 兼容 API](./docs/15-user-guide/02-OpenAI兼容API使用.md) · [AUTO 路由](./docs/15-user-guide/03-AUTO智能路由使用.md) · [Provider 与模型接入](./docs/15-user-guide/04-Provider与模型接入.md) · [ Prompt 优化](./docs/15-user-guide/05-Prompt优化使用.md) · [质量引擎](./docs/15-user-guide/06-质量引擎使用.md) · [成本与预算](./docs/15-user-guide/07-成本与预算使用.md)。

## 生产部署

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

- 升级 / 回滚 / 备份 / 恢复：[UPGRADE.md](./UPGRADE.md) 与 `scripts/{backup,restore,rollback}.sh`
- 部署手册：[Linux](./docs/12-deployment/02-Linux部署实施手册.md) · [Windows](./docs/12-deployment/03-Windows部署实施手册.md) · [配置与环境变量](./docs/12-deployment/04-配置文件与环境变量说明.md)
- V1.0 验收记录：[`docs/11-testing/07-V1.0验收测试用例.md`](./docs/11-testing/07-V1.0验收测试用例.md)

## 系统架构

| 层 | 技术 |
| --- | --- |
| Backend | Go 1.22、`net/http`、模块化单体（Gateway / Provider / Router / Cost / Budget / Prompt / Quality / Auth 等模块） |
| Frontend | Vue 3 + TypeScript + Vite + Pinia + Element Plus |
| Database | PostgreSQL 16，编号迁移 + RLS，依赖由 `vendor/` 锁定，离线可构建 |
| Observability | Prometheus 指标、OTLP/HTTP JSON tracing、结构化日志、告警 Webhook |
| Deployment | Docker Compose（dev 单机 + prod 镜像引用覆盖） |

## 文档

| 文档 | 说明 |
| --- | --- |
| [📘 完整帮助文档](./docs/HELP.md) | 首读推荐：全站操作指南 + API 调用示例 + 常见问题排错（含 BASE_URL / API Key 获取等关键提示） |
| [用户指南](./docs/15-user-guide/README.md) | 按角色组织的专题：快速开始 / OpenAI API / AUTO 路由 / Provider 接入 / Prompt 优化 / 质量引擎 / 成本预算 / 后台操作 / 运维 / 认证权限 / 错误码 FAQ |
| [API 规范](./docs/03-api/) | 接口契约、鉴权方式与请求响应格式 |
| [设计文档](./docs/) | `docs/00–15` 分层：架构、数据库、各模块详设、测试、部署、运维 |
| [外部验证脚本](./docs/external-verification-guide.md) | 可直接复制运行的 PowerShell 命令集，端到端验证核心模块 |

## 许可证

ModelFlow 采用 [MIT License](./LICENSE) 开源，可自由使用、修改、分发与商用。Copyright © 2026 ModelFlow AI.
