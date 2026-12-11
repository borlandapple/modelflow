# MF-03-004 Provider 管理与模型注册 API 详细设计说明书

**项目名称：** ModelFlow AI  
**文档编号：** MF-03-004  
**文档名称：** Provider 管理与模型注册 API 详细设计说明书  
**版本：** V1.0  
**状态：** 开发基线  
**适用阶段：** 第一阶段  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL + Docker Compose  
**接口风格：** RESTful API + JSON  
**基础路径：** `/api/v1`  

> **实现状态说明（2026-11-30 校准）**：本文为 V1.0 设计基线，文中部分示例路径写作 `/api/v1/admin/providers`、`/api/v1/admin/models`，**实际实现无 `/admin` 中间段**。以 `internal/provider/module.go`、`internal/cost/module.go` 的 `mux.Handle` 注册为唯一事实源，真实路径为：`GET/POST /api/v1/providers`、`GET/PUT/DELETE /api/v1/providers/{id}`、`.../toggle`、`.../test`、`.../health`，以及 `GET/POST /api/v1/models`、`GET/PUT/DELETE /api/v1/models/{id}`、`.../capabilities`、`.../sync`、`.../batch-delete`、`.../{id}/restore`、`.../{id}/prices`。鉴权走 HttpOnly Cookie 或 `Authorization: Bearer`。

---

# 1. 文档目的

## 1.1 设计目标

本文定义 ModelFlow AI 中 Provider 管理与模型注册相关的管理 API、内部服务接口和数据交互规范。

系统通过 Provider 统一接入不同的模型服务，包括：

- Ollama 本地模型服务。
- DeepSeek 云端模型服务。
- OpenAI 官方模型服务。
- OpenAI Compatible 第三方兼容服务。
- 后续可扩展的其他模型服务。

Provider 负责连接外部模型服务并执行模型调用，不负责模型选择、Prompt 优化策略和最终成本决策。

模型注册负责维护系统能够调用的模型信息、模型能力、上下文窗口、成本价格和运行状态。

## 1.2 核心设计原则

1. Provider 与 Model Registry 分离。
2. 一个 Provider 可以关联多个模型。
3. 一个模型只能归属于一个 Provider 实例，但允许通过不同 Provider 实例注册相同的外部模型名称。
4. Provider 密钥必须加密存储。
5. Provider 密钥创建或更新后不允许通过 API 再次读取明文。
6. 模型能力必须显式声明，不能仅根据模型名称推断。
7. 模型能力与实际运行情况应分别记录。
8. Provider 连接测试不等于模型调用成功。
9. 模型健康状态不等于模型质量评分。
10. Provider 管理 API 不直接参与模型路由。
11. Provider 和模型的启用状态必须能够独立控制。
12. 删除操作优先采用软删除，避免破坏历史调用记录。
13. Provider 配置修改必须支持版本控制和审计。
14. 模型价格必须具备生效时间和版本信息。
15. 不允许在日志、错误信息和 API 响应中泄露密钥。

## 1.3 与其他模块的关系

| 模块 | 主要职责 | 与本文的关系 |
|---|---|---|
| Gateway | 接收统一 API 请求 | 根据模型别名或路由策略调用 Application |
| Application | 业务流程编排 | 读取 Provider 和 Model Registry 信息 |
| Provider | 外部模型服务执行 | 实现实际连接和调用 |
| Model Registry | 模型信息管理 | 提供模型能力、上下文、价格等元数据 |
| Router | 模型选择 | 使用模型注册信息筛选和评分 |
| Prompt Engine | Prompt 优化 | 根据模型能力执行适配 |
| Quality | 输出质量评估 | 评估调用结果 |
| Cost | 费用核算 | 使用 Provider usage 和价格快照核算成本 |
| Health | 健康检查 | 汇总 Provider 和模型运行状态 |
| Logging | 日志审计 | 记录管理操作和调用情况 |

---

# 2. 术语与资源模型

## 2.1 Provider

Provider 是外部模型服务的连接实例。

例如：

- DeepSeek 官方 API。
- OpenAI 官方 API。
- 本地 Ollama 服务。
- 某个企业内部部署的 OpenAI Compatible 服务。

同一个 Provider 类型允许创建多个实例。

例如：

```text
Provider: deepseek-production
  ├── deepseek-chat
  └── deepseek-reasoner

Provider: ollama-local
  └── qwen3.5:9b

Provider: openai-production
  ├── gpt-4.1
  └── gpt-4.1-mini
```

## 2.2 Provider Type

Provider Type 表示接入协议或适配器类型。

当前支持：

| 类型 | 标识 | 说明 |
|---|---|---|
| Ollama | `ollama` | Ollama 原生 API |
| OpenAI | `openai` | OpenAI 官方接口 |
| DeepSeek | `deepseek` | DeepSeek 专用适配器 |
| OpenAI Compatible | `openai_compatible` | 兼容 OpenAI Chat Completions 的服务 |
| 火山 Agent Plan | `volc_agent_plan` | 火山方舟订阅 Agent 套餐，OpenAI 兼容 `/v3` 端点 |
| 火山 Coding Plan | `volc_coding_plan` | 火山方舟订阅 Coding 套餐，OpenAI 兼容 `/v3` 端点 |
| 阿里云百炼 Token Plan | `aliyun_token_plan` | 百炼 Token Plan 套餐，OpenAI 兼容端点 |
| 阿里云百炼 Coding Plan | `aliyun_coding_plan` | 百炼 Coding Plan 固定月费套餐，OpenAI 兼容端点 |
| 阿里云百炼按量付费 | `aliyun_payg` | 百炼后付费按量模式，OpenAI 兼容端点 |
| 智谱 GLM 按量付费 | `glm_payg` | 开放平台标准 API，OpenAI 兼容 `/api/paas/v4`，按 Token 计费 |
| 智谱 GLM Coding Plan | `glm_coding_plan` | 订阅套餐，OpenAI 兼容 `/api/coding/paas/v4`；Anthropic 调用走网关入站 `/v1/messages` |
| Kimi 按量付费 | `kimi_payg` | 开放平台按量，OpenAI 兼容 `/v1`，模型 ID 带 `kimi-` 前缀 |
| Kimi Code 会员 | `kimi_coding_plan` | 会员订阅额度，OpenAI 兼容 `/coding/v1`，模型 ID 无前缀 |
| MiniMax 按量付费 | `minimax_payg` | 开放平台按量，OpenAI 兼容 `/v1`，`sk-api-` Key |
| MiniMax M Plan | `minimax_m_plan` | 订阅额度，主机同按量但用 `sk-cp-` Key |
| 百度千帆按量付费 | `baidu_payg` | 千帆标准 `/v2`，通用 API Key，按 Token 计费 |
| 百度千帆 Token Plan | `baidu_token_plan` | 订阅专属 Key 与端点；仅支持开启思考的模型由适配器移除 `disabled` |
| 腾讯混元按量付费 | `hunyuan_payg` | TokenHub `/v1`，混元 Hy4/Hy3 等模型，按 Token 计费 |
| 腾讯混元 Token Plan | `hunyuan_token_plan` | 通用 / Hy 套餐共用 `sk-tp-` Key，`/plan/v3` 端点 |
| Anthropic 官方 API | `anthropic_payg` | 按量付费，**原生 Messages 协议** `/v1/messages`（`x-api-key` + `anthropic-version`），首个非 OpenAI 兼容出站 Provider |
| 火山方舟按量付费 | `volc_payg` | 标准 OpenAI 兼容 `/api/v3`，按量 Key，与订阅套餐 Key 不通用 |
| 硅基流动按量付费 | `siliconflow_payg` | OpenAI 兼容 `/v1`，国产开源模型聚合 |
| Google Gemini 按量付费 | `gemini_payg` | Gemini 官方 OpenAI 兼容端点 `/v1beta/openai`（非原生 generateContent） |
| xAI Grok 按量付费 | `xai_payg` | OpenAI 兼容 `/v1` |
| OpenRouter 按量付费 | `openrouter_payg` | 聚合网关 OpenAI 兼容 `/api/v1`，模型 ID 带厂商前缀 |
| 小米 MiMo 按量付费 | `xiaomi_mimo_payg` | OpenAI 兼容 `/v1`；Token Plan 手填端点 + `tp-`/`ttp-` Key |

> 其余长尾服务商（Groq、Mistral、Together、讯飞星火、美团 LongCat、阶跃星辰、商汤、百川、Cohere 等）均提供 OpenAI 兼容端点，直接用 `openai_compatible` 填官方 Base URL 与 API Key 即可，无需专用适配器类型。

订阅套餐与按量付费类型留空 `base_url` 时，后端会自动带出默认端点：

| 类型 | 默认 Base URL |
|---|---|
| `volc_agent_plan` | `https://ark.cn-beijing.volces.com/api/plan/v3` |
| `volc_coding_plan` | `https://ark.cn-beijing.volces.com/api/coding/v3` |
| `aliyun_token_plan` | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` |
| `aliyun_coding_plan` | `https://coding.dashscope.aliyuncs.com/v1` |
| `aliyun_payg` | `https://dashscope.aliyuncs.com/compatible-mode/v1`（北京；其他地域手填） |
| `glm_payg` | `https://open.bigmodel.cn/api/paas/v4` |
| `glm_coding_plan` | `https://open.bigmodel.cn/api/coding/paas/v4` |
| `kimi_payg` | `https://api.moonshot.cn/v1`（国际站 `api.moonshot.ai/v1`） |
| `kimi_coding_plan` | `https://api.kimi.com/coding/v1` |
| `minimax_payg` | `https://api.minimax.cn/v1`（国际站 `api.minimax.io/v1`） |
| `minimax_m_plan` | `https://api.minimax.cn/v1`（主机同按量，Key 不同） |
| `baidu_payg` | `https://qianfan.baidubce.com/v2` |
| `baidu_token_plan` | `https://qianfan.baidubce.com/v2/tokenplan/team`（个人版/福利包手填 `/v2`） |
| `hunyuan_payg` | `https://tokenhub.tencentmaas.com/v1`（新加坡站 `tokenhub-intl.tencentmaas.com/v1`） |
| `hunyuan_token_plan` | `https://tokenhub.tencentmaas.com/plan/v3` |
| `anthropic_payg` | `https://api.anthropic.com/v1`（Anthropic 原生 Messages 协议，非 OpenAI 兼容） |
| `volc_payg` | `https://ark.cn-beijing.volces.com/api/v3` |
| `siliconflow_payg` | `https://api.siliconflow.cn/v1` |
| `gemini_payg` | `https://generativelanguage.googleapis.com/v1beta/openai` |
| `xai_payg` | `https://api.x.ai/v1` |
| `openrouter_payg` | `https://openrouter.ai/api/v1` |
| `xiaomi_mimo_payg` | `https://api.xiaomimimo.com/v1`（Token Plan `token-plan-cn.xiaomimimo.com/v1` 手填） |

注意：

- `deepseek` 和 `openai_compatible` 可以使用相似的 HTTP 协议，但应保留独立 Provider 类型，以便处理模型能力、参数差异和供应商特定行为。
- 订阅套餐类型虽然同样走 OpenAI 兼容协议，但必须使用**套餐专属 API Key**，不能与同平台的按量付费 Key 混用，也不能在火山与百炼之间混用；百炼 Token Plan / Coding Plan / 按量付费三者的 Key 与端点也互不通用。因此保留独立类型，便于管理页区分、自动带出端点并处理推理参数差异（火山 `thinking`，百炼 `enable_thinking`）。
- `aliyun_coding_plan` 网关通常不暴露 `GET /models`：连接测试改用极小 chat 请求验证鉴权，模型需在管理页手工注册；`aliyun_payg` 走标准 `GET /models` 同步。
- `glm_payg` / `glm_coding_plan` 用 chat 探测验证鉴权，模型同步走内置目录（`glm-5.4` 等仅 Coding Plan 目录有；GLM-5.4 标准 API 尚未开放）。GLM 的 `thinking.type` 与通用适配器一致，无需请求体改写。Anthropic Messages 客户端通过网关 `POST /v1/messages` 调用，出站仍走 OpenAI 兼容端点。
- `kimi_payg` / `kimi_coding_plan` 用 chat 探测 + 内置目录。K3 系列 temperature/top_p/n 固定且不支持 `thinking` 字段，适配器自动移除这些参数；会员端点模型 ID 无 `kimi-` 前缀（`k3.1-pro`）。
- `minimax_payg` / `minimax_m_plan` 用 chat 探测 + 内置目录，健康探测请求同样经过请求体改写。思考行为按模型区分：`M3.1-Flash` 强制思考（传 `disabled` 或 `reasoning_effort:none` 会 400），适配器改写为 `adaptive` / `low`；`M3` 及 M2.x 保留 `disabled` 以支持跳过思考、避免小预算空输出。`max_tokens` 统一改名为 `max_completion_tokens`。
- `baidu_payg` / `baidu_token_plan` 用 chat 探测 + 内置目录。`baiduplan` 对仅支持开启思考的模型（`ernie-5.5-flash-preview` / `glm-5.3` / `glm-5.3-flash`）删除不兼容的 `thinking:disabled`；对 ERNIE 旗舰与 Light DT 未显式指定时补 `reasoning_effort:low`，缩短思考阶段以保留正文输出。千帆 Token Plan 企业版与个人版/福利包端点不同，需按控制台填写 Base URL。
- `hunyuan_payg` / `hunyuan_token_plan` 用 chat 探测 + 内置目录，混元 Hy4/Hy3 直接接受 `thinking:disabled`，复用通用推理控制。TokenHub 同 Key 可调用第三方模型，但各厂商参数限制不同，第三方模型建议用 `openai_compatible` 类型单独接入。
- `anthropic_payg` 是唯一不走 OpenAI 兼容协议的出站 Provider：实现 `iface.Provider` 的原生适配器直接 POST `{base_url}/messages`，带 `x-api-key` 与 `anthropic-version: 2023-06-01`。系统消息提升为顶层 `system`，`tools` 转 `input_schema`，`tool_choice:required` 转 `any`；不发送 `thinking`。响应 `content.text` 拼接为正文，`tool_use` 降级为文本标记；`stop_reason` 映射为 OpenAI 风格 finish reason。缓存写入/读取 Token 计入 `input_tokens`，读取 Token 另记 `cached_tokens`。模型同步优先 `GET /v1/models`（分页），失败回退内置 Claude 目录；健康检查用极小 `/messages`，4xx 视为鉴权有效。详见 `docs/04-provider/16-Anthropic官方API接入规范.md`。
- `volc_payg` 用 chat 探测 + 内置豆包目录，与 `volc_agent_plan`/`volc_coding_plan` 的套餐 Key 与端点互不通用（按量走 `/api/v3`，套餐走 `/api/plan/v3` 与 `/api/coding/v3`）。
- `siliconflow_payg` / `gemini_payg` / `xai_payg` / `openrouter_payg` / `xiaomi_mimo_payg`（连同 `volc_payg`）共用轻量适配器 `internal/provider/adapter/paygcommon`：OpenAI 兼容协议、chat 探测验证鉴权、模型同步优先线上 `GET /v1/models`，失败回退各自内置目录。均无请求体改写，复用通用 `thinking:disabled` 推理控制。Google Gemini 必须走 `/v1beta/openai` OpenAI 兼容端点，小米 MiMo 的 Token Plan 需手填专属端点与 `tp-`/`ttp-` Key（额度与按量账户不通用）。详见 `docs/04-provider/17`–`22`。
- 套餐模型 ID 以套餐控制台提供的模型列表为准，需同步到 `model_registry` 后才能被 AUTO 路由选中。订阅 Key 的使用范围受厂商条款限制，作为应用后端调用前请确认合规性。

## 2.3 Model

Model 是 Provider 提供的一个具体模型。

例如：

```json
{
  "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "model_name": "deepseek-chat",
  "display_name": "DeepSeek Chat"
}
```

`model_name` 是发送给上游服务的真实模型名称。

`display_name` 是管理后台显示名称。

两者不能混淆。

## 2.4 Model Alias

Model Alias 是对外暴露的模型标识。

例如：

```text
deepseek-chat
local-qwen
auto
```

其中：

- `deepseek-chat` 可以映射到某个注册模型。
- `local-qwen` 可以映射到 Ollama 模型。
- `auto` 表示交由 Router 自动选择模型。

Model Alias 不等于上游模型名称。

## 2.5 Provider 与 Model 的关系

```text
Tenant
  |
  +-- Provider
        |
        +-- Model
              |
              +-- Model Capability
              |
              +-- Model Pricing
              |
              +-- Model Health
              |
              +-- Model Alias
```

Provider 负责连接信息。

Model Registry 负责模型元数据。

Router 负责根据任务选择模型。

Cost 负责计算实际费用。

---

# 3. API 总体规范

## 3.1 API 基础路径

管理 API：

```text
/api/v1/admin/providers
/api/v1/admin/models
/api/v1/admin/model-aliases
```

当前用户可访问资源：

```text
/api/v1/me/providers
/api/v1/me/models
```

普通用户是否允许访问 Provider 配置，由 RBAC 决定。第一阶段默认只有管理员和具备相应权限的运维角色能够管理 Provider。

OpenAI 兼容 API 独立使用：

```text
/v1/chat/completions
/v1/models
```

不得将管理后台 API 与 OpenAI 兼容 API 混合实现。

## 3.2 数据格式

请求：

```http
Content-Type: application/json
Accept: application/json
```

响应采用统一格式：

```json
{
  "data": {},
  "meta": {},
  "request_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
}
```

错误格式：

```json
{
  "error": {
    "code": "PROVIDER_CONNECTION_FAILED",
    "message": "Provider connection test failed",
    "details": {},
    "request_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
  }
}
```

## 3.3 ID 规范

建议统一使用 UUIDv7。

所有 Provider、Model、Alias、Pricing 等资源均使用统一 ID 类型。

禁止在不同模块混用 UUID、数据库自增 ID 和随机字符串作为资源主键。

## 3.4 时间规范

所有 API 时间字段采用 UTC RFC3339 格式。

示例：

```text
2026-11-14T05:30:00Z
```

## 3.5 分页规范

普通列表使用：

```text
?page=1&page_size=20
```

参数：

| 参数 | 类型 | 默认值 | 最大值 |
|---|---|---:|---:|
| page | integer | 1 | 不限 |
| page_size | integer | 20 | 100 |

响应：

```json
{
  "data": [],
  "meta": {
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 100,
      "total_pages": 5
    }
  },
  "request_id": "request-id"
}
```

高频健康检查记录和调用历史后续可采用游标分页。

## 3.6 幂等性

以下接口必须支持 `Idempotency-Key`：

- 创建 Provider。
- 创建 Model。
- 创建 Model Alias。
- 创建价格版本。
- 执行可能产生外部副作用的维护任务。

同一个 Key、相同请求内容：返回原执行结果。

同一个 Key、不同请求内容：返回 HTTP 409。

连接测试属于可重复执行的只读操作，可以不强制要求幂等键，但必须限制并发和调用频率。

## 3.7 并发修改

Provider、Model、Alias 和 Pricing 配置均需要支持乐观锁。

响应包含：

```json
{
  "version": 3
}
```

修改时提交：

```http
If-Match: "3"
```

版本不匹配返回：

```http
409 Conflict
```

错误码：

```text
RESOURCE_VERSION_CONFLICT
```

---

# 4. 认证与权限

## 4.1 认证方式

管理 API 使用后台用户认证机制。

支持：

- HttpOnly Secure Cookie Session。
- Bearer Access Token。

优先采用安全 Cookie 模式，或使用短期 Access Token 和 Refresh Token 轮换机制。

模型调用 API Key 不能作为管理后台登录凭证。

## 4.2 Provider 权限

建议权限：

| 权限标识 | 说明 |
|---|---|
| `provider:read` | 查看 Provider |
| `provider:create` | 创建 Provider |
| `provider:update` | 修改 Provider |
| `provider:delete` | 删除 Provider |
| `provider:secret:update` | 修改 Provider 密钥 |
| `provider:test` | 执行连接测试 |
| `provider:enable` | 启用 Provider |
| `provider:disable` | 禁用 Provider |

## 4.3 Model 权限

| 权限标识 | 说明 |
|---|---|
| `model:read` | 查看模型 |
| `model:create` | 注册模型 |
| `model:update` | 修改模型 |
| `model:delete` | 删除模型 |
| `model:enable` | 启用模型 |
| `model:disable` | 禁用模型 |
| `model:pricing:read` | 查看价格 |
| `model:pricing:update` | 修改价格 |
| `model:alias:manage` | 管理模型别名 |

## 4.4 多租户隔离

所有资源查询必须携带认证上下文中的 tenant_id。

禁止从请求体、URL 参数或 Header 中直接信任 tenant_id。

单租户部署同样使用 Tenant 抽象，但可以通过默认 Tenant 简化配置。

数据库查询必须包含租户范围：

```sql
SELECT *
FROM providers
WHERE id = $1
  AND tenant_id = $2
  AND deleted_at IS NULL;
```

---

# 5. Provider API 接口清单

## 5.1 Provider 接口总表

| Method | Path | 说明 | 权限 |
|---|---|---|---|
| GET | `/admin/providers` | Provider 列表 | provider:read |
| POST | `/admin/providers` | 创建 Provider | provider:create |
| GET | `/admin/providers/{id}` | Provider 详情 | provider:read |
| PATCH | `/admin/providers/{id}` | 修改 Provider | provider:update |
| DELETE | `/admin/providers/{id}` | 删除 Provider | provider:delete |
| POST | `/admin/providers/{id}/test` | 测试连接 | provider:test |
| POST | `/admin/providers/{id}/enable` | 启用 Provider | provider:enable |
| POST | `/admin/providers/{id}/disable` | 禁用 Provider | provider:disable |
| PUT | `/admin/providers/{id}/secret` | 更新密钥 | provider:secret:update |
| GET | `/admin/providers/{id}/health` | 查询健康状态 | provider:read |
| GET | `/admin/providers/{id}/models` | 查询所属模型 | model:read |

## 5.2 创建 Provider

### 接口

```http
POST /api/v1/admin/providers
```

权限：

```text
provider:create
```

请求示例：

```json
{
  "name": "deepseek-production",
  "display_name": "DeepSeek Production",
  "provider_type": "deepseek",
  "base_url": "https://api.deepseek.com",
  "auth_type": "bearer",
  "secret": "sk-example",
  "timeout_ms": 60000,
  "max_retries": 2,
  "enabled": true,
  "metadata": {
    "region": "default",
    "environment": "production"
  }
}
```

字段定义：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| name | string | 是 | Provider 唯一标识 |
| display_name | string | 是 | 显示名称 |
| provider_type | string | 是 | Provider 类型 |
| base_url | string | 是 | 上游服务地址 |
| auth_type | string | 是 | 认证类型 |
| secret | string | 视情况 | 密钥 |
| timeout_ms | integer | 否 | 超时时间 |
| max_retries | integer | 否 | 最大重试次数 |
| enabled | boolean | 否 | 是否启用 |
| metadata | object | 否 | 扩展信息 |

认证类型：

```text
none
bearer
api_key_header
custom
```

其中 `custom` 仅允许使用经过审核的 Header 名称及认证模板，不允许用户传入任意可执行表达式。

默认值：

```text
timeout_ms = 60000
max_retries = 2
enabled = false
```

创建成功：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "name": "deepseek-production",
    "display_name": "DeepSeek Production",
    "provider_type": "deepseek",
    "base_url": "https://api.deepseek.com",
    "auth_type": "bearer",
    "secret_configured": true,
    "enabled": false,
    "status": "unknown",
    "version": 1,
    "created_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

注意：

1. 不返回 secret。
2. 默认创建后不立即启用，避免未经验证的配置参与路由。
3. 创建操作必须写入审计日志。
4. base_url 必须通过 SSRF 安全校验。
5. 同一 Tenant 下 Provider name 唯一。

## 5.3 Provider 列表

### 接口

```http
GET /api/v1/admin/providers
```

查询参数：

```text
?page=1
&page_size=20
&provider_type=deepseek
&enabled=true
&status=healthy
&keyword=production
```

响应：

```json
{
  "data": [
    {
      "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "name": "deepseek-production",
      "display_name": "DeepSeek Production",
      "provider_type": "deepseek",
      "base_url": "https://api.deepseek.com",
      "secret_configured": true,
      "enabled": true,
      "status": "healthy",
      "model_count": 2,
      "last_health_check_at": "2026-11-14T05:30:00Z",
      "version": 2
    }
  ],
  "meta": {
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1
    }
  },
  "request_id": "request-id"
}
```

禁止在列表中返回：

- 明文密钥。
- 加密密钥。
- 内部数据库凭证。
- 内部网络敏感信息。
- 未脱敏的连接异常详情。

## 5.4 Provider 详情

### 接口

```http
GET /api/v1/admin/providers/{id}
```

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "name": "deepseek-production",
    "display_name": "DeepSeek Production",
    "provider_type": "deepseek",
    "base_url": "https://api.deepseek.com",
    "auth_type": "bearer",
    "secret_configured": true,
    "timeout_ms": 60000,
    "max_retries": 2,
    "enabled": true,
    "status": "healthy",
    "version": 2,
    "metadata": {
      "region": "default"
    },
    "created_at": "2026-11-14T05:30:00Z",
    "updated_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

## 5.5 修改 Provider

### 接口

```http
PATCH /api/v1/admin/providers/{id}
```

请求：

```json
{
  "display_name": "DeepSeek Main",
  "base_url": "https://api.deepseek.com",
  "timeout_ms": 90000,
  "max_retries": 3,
  "metadata": {
    "region": "default",
    "environment": "production"
  }
}
```

规则：

1. 不允许通过普通 PATCH 修改 secret。
2. 修改 base_url 后应重新执行健康检查。
3. 修改认证方式后必须重新配置密钥。
4. 修改 Provider 类型属于高风险操作，第一阶段禁止直接修改；应创建新 Provider 并迁移模型。
5. 修改时必须进行版本检查。
6. 配置修改后旧版本调用记录保持不变。

## 5.6 更新 Provider Secret

### 接口

```http
PUT /api/v1/admin/providers/{id}/secret
```

请求：

```json
{
  "secret": "sk-new-example"
}
```

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "secret_configured": true,
    "secret_updated_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

规则：

- 使用专门权限。
- 新密钥写入加密存储。
- 不返回密钥明文。
- 不记录请求体原文。
- 更新后触发一次连接验证。
- 验证失败时保留新密钥，但 Provider 不应自动恢复启用状态；应提示管理员检查配置。
- 审计记录只保存密钥更新事件，不保存密钥值。

## 5.7 测试 Provider 连接

### 接口

```http
POST /api/v1/admin/providers/{id}/test
```

请求：

```json
{
  "timeout_ms": 15000,
  "test_mode": "light"
}
```

测试模式：

```text
light
model_list
chat
```

含义：

| 模式 | 说明 |
|---|---|
| light | DNS、TCP、TLS、基础 HTTP 连通性 |
| model_list | 尝试读取上游模型列表 |
| chat | 使用指定测试模型执行最小调用 |

注意：

- `light` 不保证 API Key 有效。
- `model_list` 依赖 Provider 是否提供模型列表能力。
- `chat` 必须指定已注册且允许测试的模型，并可能产生费用。
- Ollama 等本地服务的连接测试不得将可访问误判为模型已下载。

请求示例：

```json
{
  "timeout_ms": 15000,
  "test_mode": "chat",
  "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
}
```

响应：

```json
{
  "data": {
    "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "success": true,
    "status": "healthy",
    "test_mode": "chat",
    "latency_ms": 823,
    "tested_at": "2026-11-14T05:30:00Z",
    "details": {
      "http_status": 200,
      "authentication_valid": true,
      "model_accessible": true
    }
  },
  "request_id": "request-id"
}
```

失败响应应使用标准错误结构，但允许 `data` 中返回经过脱敏的失败诊断结果。

错误码：

```text
PROVIDER_DNS_FAILED
PROVIDER_TLS_FAILED
PROVIDER_TIMEOUT
PROVIDER_AUTH_FAILED
PROVIDER_RATE_LIMITED
PROVIDER_UPSTREAM_ERROR
PROVIDER_MODEL_NOT_FOUND
PROVIDER_CONNECTION_FAILED
```

连接测试必须具备：

- 超时控制。
- 并发限制。
- 请求频率限制。
- SSRF 防护。
- 敏感信息脱敏。
- 统一审计。

## 5.8 启用和禁用 Provider

### 启用

```http
POST /api/v1/admin/providers/{id}/enable
```

请求：

```json
{
  "expected_version": 2
}
```

启用前检查：

1. Provider 未删除。
2. 必要认证配置存在。
3. base_url 合法。
4. 至少有一个可用模型，或明确允许暂时无模型。
5. 不存在管理员强制停用状态。
6. 租户状态允许使用。

启用 Provider 不代表所有模型自动启用。

### 禁用

```http
POST /api/v1/admin/providers/{id}/disable
```

请求：

```json
{
  "reason": "maintenance"
}
```

禁用后：

- Router 不得选择该 Provider 下的模型。
- 新请求不应再分配到该 Provider。
- 已经开始的请求允许按执行策略完成或超时。
- 已有调用记录保留。
- 不删除关联模型。
- 不自动释放其他模块已经预留的预算。

---

# 6. Model Registry API

## 6.1 模型管理接口总表

| Method | Path | 说明 | 权限 |
|---|---|---|---|
| GET | `/admin/models` | 模型列表 | model:read |
| POST | `/admin/models` | 注册模型 | model:create |
| GET | `/admin/models/{id}` | 模型详情 | model:read |
| PATCH | `/admin/models/{id}` | 修改模型 | model:update |
| DELETE | `/admin/models/{id}` | 删除模型 | model:delete |
| POST | `/admin/models/{id}/enable` | 启用模型 | model:enable |
| POST | `/admin/models/{id}/disable` | 禁用模型 | model:disable |
| POST | `/admin/models/{id}/sync` | 同步上游模型信息 | model:update |
| GET | `/admin/models/{id}/health` | 模型健康状态 | model:read |
| GET | `/admin/models/{id}/capabilities` | 查询模型能力 | model:read |
| PATCH | `/admin/models/{id}/capabilities` | 修改模型能力 | model:update |
| GET | `/admin/models/{id}/pricing` | 查询模型价格 | model:pricing:read |
| POST | `/admin/models/{id}/pricing` | 创建价格版本 | model:pricing:update |

## 6.2 注册模型

### 接口

```http
POST /api/v1/admin/models
```

请求：

```json
{
  "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "model_name": "deepseek-chat",
  "display_name": "DeepSeek Chat",
  "description": "General-purpose chat model",
  "context_window": 65536,
  "max_output_tokens": 8192,
  "capabilities": {
    "chat": true,
    "streaming": true,
    "function_calling": true,
    "json_mode": true,
    "vision": false,
    "reasoning": false,
    "embedding": false
  },
  "enabled": false,
  "metadata": {
    "model_family": "deepseek"
  }
}
```

字段说明：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| provider_id | UUID | 是 | Provider ID |
| model_name | string | 是 | 上游模型名称 |
| display_name | string | 是 | 显示名称 |
| description | string | 否 | 描述 |
| context_window | integer | 是 | 上下文窗口 |
| max_output_tokens | integer | 是 | 最大输出 Token |
| capabilities | object | 是 | 模型能力 |
| enabled | boolean | 否 | 是否启用 |
| metadata | object | 否 | 扩展信息 |

业务规则：

1. Provider 必须存在且属于当前 Tenant。
2. Provider 必须支持该模型类型。
3. model_name 必须符合长度和字符限制。
4. context_window 必须大于 0。
5. max_output_tokens 必须大于 0。
6. max_output_tokens 不得超过 context_window。
7. 注册模型默认不启用。
8. capabilities 必须明确声明，未知能力默认 false。
9. 不允许根据模型名称自动推断 function calling、vision 等能力。
10. 同一 Provider 下 model_name 唯一。
11. 模型注册不代表上游模型真实可用，必要时通过连接测试验证。

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "model_name": "deepseek-chat",
    "display_name": "DeepSeek Chat",
    "context_window": 65536,
    "max_output_tokens": 8192,
    "capabilities": {
      "chat": true,
      "streaming": true,
      "function_calling": true,
      "json_mode": true,
      "vision": false,
      "reasoning": false,
      "embedding": false
    },
    "enabled": false,
    "health_status": "unknown",
    "version": 1,
    "created_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

## 6.3 模型列表

### 接口

```http
GET /api/v1/admin/models
```

查询参数：

```text
?page=1
&page_size=20
&provider_id=uuid
&provider_type=deepseek
&enabled=true
&capability=vision
&health_status=healthy
&keyword=qwen
```

响应：

```json
{
  "data": [
    {
      "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "provider_name": "deepseek-production",
      "provider_type": "deepseek",
      "model_name": "deepseek-chat",
      "display_name": "DeepSeek Chat",
      "context_window": 65536,
      "max_output_tokens": 8192,
      "enabled": true,
      "health_status": "healthy",
      "capabilities": {
        "chat": true,
        "streaming": true,
        "function_calling": true,
        "json_mode": true,
        "vision": false,
        "reasoning": false,
        "embedding": false
      },
      "version": 1
    }
  ],
  "meta": {
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1
    }
  },
  "request_id": "request-id"
}
```

## 6.4 修改模型

### 接口

```http
PATCH /api/v1/admin/models/{id}
```

请求：

```json
{
  "display_name": "DeepSeek Chat Main",
  "description": "General purpose model",
  "context_window": 65536,
  "max_output_tokens": 8192,
  "enabled": true
}
```

业务规则：

- 修改模型名称时需要重新验证上游可用性。
- 修改上下文窗口时应检查是否存在已配置的路由策略冲突。
- 修改最大输出 Token 时不能超过上下文窗口。
- 修改能力时必须记录变更前后值。
- 已经发生的调用使用调用时的模型配置快照。
- 不允许通过 PATCH 修改 Provider ID。
- 模型配置更新不得修改历史调用的 Token 统计或成本记录。

## 6.5 模型能力管理

### 获取能力

```http
GET /api/v1/admin/models/{id}/capabilities
```

### 修改能力

```http
PATCH /api/v1/admin/models/{id}/capabilities
```

请求：

```json
{
  "capabilities": {
    "chat": true,
    "streaming": true,
    "function_calling": false,
    "json_mode": true,
    "vision": true,
    "reasoning": false,
    "embedding": false
  },
  "capability_source": "manual"
}
```

能力字段定义：

| 字段 | 类型 | 说明 |
|---|---|---|
| chat | boolean | 是否支持对话 |
| streaming | boolean | 是否支持流式输出 |
| function_calling | boolean | 是否支持工具调用 |
| json_mode | boolean | 是否支持 JSON 模式 |
| vision | boolean | 是否支持图像输入 |
| reasoning | boolean | 是否具有推理能力标记 |
| embedding | boolean | 是否支持 Embedding |

扩展能力可以通过 JSONB 保存：

```json
{
  "audio_input": false,
  "audio_output": false,
  "video_input": false,
  "structured_output": true
}
```

注意：

`reasoning` 只是模型能力元数据，不应被直接当成模型质量评分。

能力来源：

```text
manual
provider_metadata
verified
```

能力来源含义：

- manual：管理员手动声明。
- provider_metadata：由上游元数据同步。
- verified：经过实际能力测试验证。

能力字段还应记录：

- 最后验证时间。
- 验证方式。
- 验证结果。
- 验证失败原因。

对于没有可靠依据的能力，必须使用未知状态，而不是自动认定支持。

## 6.6 同步上游模型列表

### 接口

```http
POST /api/v1/admin/models/{id}/sync
```

该接口主要用于同步当前 Provider 的模型元数据。

请求：

```json
{
  "sync_mode": "metadata"
}
```

建议实际提供 Provider 级同步接口：

```http
POST /api/v1/admin/providers/{id}/models/sync
```

请求：

```json
{
  "sync_mode": "discover",
  "dry_run": true
}
```

响应：

```json
{
  "data": {
    "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "discovered_count": 5,
    "new_count": 2,
    "updated_count": 1,
    "unchanged_count": 2,
    "dry_run": true,
    "items": [
      {
        "model_name": "qwen3.5:9b",
        "action": "unchanged",
        "registered": true
      },
      {
        "model_name": "deepseek-r1:14b",
        "action": "create",
        "registered": false
      }
    ]
  },
  "request_id": "request-id"
}
```

同步规则：

1. 不支持模型发现的 Provider 返回明确错误。
2. 同步发现的模型默认不启用。
3. 不自动覆盖管理员维护的能力字段。
4. 不自动覆盖人工维护的价格。
5. 不自动删除本地已经注册但暂时未出现在上游列表中的模型。
6. 同步结果必须支持 Dry Run。
7. 实际写入时必须记录操作日志。
8. 同步任务较大时通过 Worker 异步执行。

## 6.7 启用和禁用模型

启用：

```http
POST /api/v1/admin/models/{id}/enable
```

禁用：

```http
POST /api/v1/admin/models/{id}/disable
```

启用前检查：

- Provider 已启用。
- Provider 配置有效。
- 模型未删除。
- 模型能力声明有效。
- 上下文和输出限制合理。
- 模型没有被管理员强制停用。

禁用后：

- Router 不再将新请求分配到该模型。
- 已执行请求按原有生命周期完成。
- 不删除历史调用记录。
- 不影响其他模型。

---

# 7. Model Alias API

## 7.1 设计目标

Model Alias 用于对外提供稳定模型名称，隔离上游模型名称和内部注册 ID。

例如：

```text
外部请求：

model = "local-qwen"

内部解析：

alias -> model_id -> provider_id -> adapter
```

别名可以用于固定模型，也可以用于后续支持的路由策略。

第一阶段建议支持：

- 固定模型别名。
- 系统预留别名 `auto`。

复杂的动态路由规则交由 Router 管理，不应在 Alias 模块内实现第二套路由逻辑。

## 7.2 接口清单

| Method | Path | 说明 |
|---|---|---|
| GET | `/admin/model-aliases` | 别名列表 |
| POST | `/admin/model-aliases` | 创建别名 |
| GET | `/admin/model-aliases/{id}` | 别名详情 |
| PATCH | `/admin/model-aliases/{id}` | 修改别名 |
| DELETE | `/admin/model-aliases/{id}` | 删除别名 |

## 7.3 创建别名

```http
POST /api/v1/admin/model-aliases
```

请求：

```json
{
  "alias": "local-qwen",
  "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "description": "Local Qwen model",
  "enabled": true
}
```

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "alias": "local-qwen",
    "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "enabled": true,
    "version": 1
  },
  "request_id": "request-id"
}
```

业务规则：

1. Alias 在 Tenant 范围内唯一。
2. 关联模型必须存在。
3. 关联模型所属 Provider 必须启用。
4. 关联模型必须启用。
5. 禁止覆盖系统保留别名。
6. 删除 Alias 不删除模型。
7. Alias 解析时必须执行租户隔离。

## 7.4 Alias 解析

内部接口：

```go
type ModelAliasResolver interface {
    Resolve(
        ctx context.Context,
        tenantID uuid.UUID,
        alias string,
    ) (*ResolvedModel, error)
}
```

返回：

```go
type ResolvedModel struct {
    AliasID     uuid.UUID
    Alias       string
    ModelID     uuid.UUID
    ProviderID  uuid.UUID
    ModelName   string
    Version     int64
}
```

解析结果必须包含必要的配置版本信息，以便调用链记录实际使用的配置快照。

---

# 8. 模型价格管理 API

## 8.1 设计原则

模型价格由 Cost 模块核算，但价格配置由 Model Registry 管理。

价格必须版本化，不能简单覆盖旧价格。

每次调用应保存调用时的价格快照。

价格修改不能影响历史账单。

## 8.2 价格字段

建议统一采用以下字段：

```json
{
  "input_price_per_million_tokens": "2.00",
  "output_price_per_million_tokens": "8.00",
  "currency": "USD",
  "effective_from": "2026-11-14T00:00:00Z"
}
```

价格单位为每百万 Token。

价格使用十进制字符串，禁止使用浮点数处理账务精度。

不同模型可能还存在：

- Cached Input Price。
- Reasoning Token Price。
- Image Input Price。
- Audio Input Price。
- Batch Price。
- 不同区域价格。

第一阶段先支持输入、输出、缓存输入价格，其他字段通过扩展结构预留。

## 8.3 创建价格版本

```http
POST /api/v1/admin/models/{id}/pricing
```

请求：

```json
{
  "input_price_per_million_tokens": "2.00",
  "output_price_per_million_tokens": "8.00",
  "cached_input_price_per_million_tokens": "0.50",
  "currency": "USD",
  "effective_from": "2026-11-14T00:00:00Z",
  "source": "manual"
}
```

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "input_price_per_million_tokens": "2.00",
    "output_price_per_million_tokens": "8.00",
    "cached_input_price_per_million_tokens": "0.50",
    "currency": "USD",
    "effective_from": "2026-11-14T00:00:00Z",
    "version": 2
  },
  "request_id": "request-id"
}
```

业务规则：

1. 不允许修改已经生效且被历史调用引用的价格版本。
2. 新价格通过新增版本生效。
3. 同一模型、同一币种的有效时间区间不得冲突。
4. 价格必须大于或等于零。
5. 价格来源必须记录。
6. Provider 未提供价格时允许人工维护。
7. 未配置价格时不得将云端成本视为零。
8. 本地模型必须允许配置资源成本估算。

---

# 9. Provider 健康状态 API

## 9.1 健康状态定义

Provider 和 Model 分别维护健康状态。

Provider 状态：

```text
unknown
healthy
degraded
unhealthy
disabled
```

Model 状态：

```text
unknown
healthy
degraded
unhealthy
unavailable
disabled
```

含义：

| 状态 | 说明 |
|---|---|
| unknown | 尚未完成有效检查 |
| healthy | 最近检查正常 |
| degraded | 延迟升高、限流或部分功能异常 |
| unhealthy | 连接或调用持续失败 |
| unavailable | 模型在上游不存在或无法使用 |
| disabled | 管理员主动停用 |

## 9.2 健康检查接口

```http
GET /api/v1/admin/providers/{id}/health
```

响应：

```json
{
  "data": {
    "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "status": "healthy",
    "last_check_at": "2026-11-14T05:30:00Z",
    "last_success_at": "2026-11-14T05:30:00Z",
    "last_failure_at": null,
    "consecutive_failures": 0,
    "latency_ms": 320,
    "failure_rate": "0.00"
  },
  "request_id": "request-id"
}
```

## 9.3 主动健康检查

建议接口：

```http
POST /api/v1/admin/providers/{id}/health-check
```

请求：

```json
{
  "check_type": "light"
}
```

健康检查类型：

```text
light
model
full
```

第一阶段默认只支持 light 和 model。

full 检查可能涉及多个模型调用，需要通过 Worker 控制执行数量。

## 9.4 健康状态更新原则

健康状态不能仅凭单次失败直接判定长期不可用。

建议：

- 单次超时：记录失败事件。
- 连续失败达到阈值：降级或判定 unhealthy。
- 连续成功达到恢复阈值：恢复 healthy。
- HTTP 429：记录限流状态，不能简单当作服务宕机。
- 认证失败：标记配置异常。
- 管理员禁用：状态为 disabled，不应被健康检查自动恢复。

第一阶段默认参数：

```yaml
health:
  check_interval_seconds: 60
  failure_threshold: 3
  recovery_threshold: 2
  timeout_seconds: 10
  max_concurrent_checks: 5
```

这些参数应支持配置。

## 9.5 健康检查与 Router 的关系

Health 模块负责采集和维护健康信息。

Router 负责读取健康状态并执行模型过滤。

Provider API 不直接控制 Router 的评分。

当 Provider 被管理员禁用时，应通过事件通知 Router 刷新可用模型缓存。

---

# 10. Provider Adapter 内部接口

管理 API 只负责管理 Provider 配置。

实际模型调用通过 Adapter 执行。

## 10.1 Adapter 接口

建议定义：

```go
type ProviderAdapter interface {
    Type() ProviderType

    ValidateConfig(
        ctx context.Context,
        config ProviderConfig,
    ) error

    TestConnection(
        ctx context.Context,
        config ProviderConfig,
        req TestConnectionRequest,
    ) (*TestConnectionResult, error)

    ListModels(
        ctx context.Context,
        config ProviderConfig,
    ) ([]ProviderModelInfo, error)

    ChatCompletion(
        ctx context.Context,
        config ProviderConfig,
        req ChatCompletionRequest,
    ) (*ChatCompletionResponse, error)

    ChatCompletionStream(
        ctx context.Context,
        config ProviderConfig,
        req ChatCompletionRequest,
    ) (ChatCompletionStream, error)
}
```

第一阶段可以根据 Adapter 类型实现不同能力。

不支持的方法返回：

```text
PROVIDER_OPERATION_NOT_SUPPORTED
```

## 10.2 Adapter Registry

```go
type AdapterRegistry interface {
    Register(
        providerType ProviderType,
        adapter ProviderAdapter,
    ) error

    Get(
        providerType ProviderType,
    ) (ProviderAdapter, error)

    ListTypes() []ProviderType
}
```

启动时注册：

```go
registry.Register(ProviderTypeOllama, ollamaAdapter)
registry.Register(ProviderTypeOpenAI, openAIAdapter)
registry.Register(ProviderTypeDeepSeek, deepSeekAdapter)
registry.Register(ProviderTypeOpenAICompatible, compatibleAdapter)
```

不允许通过数据库中任意字符串动态加载任意 Go 包或执行任意代码。

## 10.3 Provider 配置结构

```go
type ProviderConfig struct {
    ID          uuid.UUID
    TenantID    uuid.UUID
    Type        ProviderType
    BaseURL     string
    AuthType    AuthType
    Secret      string
    Timeout     time.Duration
    MaxRetries  int
    Version     int64
}
```

注意：

- Secret 只能在 Provider Service 内部解密。
- Handler 不允许获取明文 Secret。
- Secret 不允许写入日志。
- Secret 不允许进入错误堆栈。
- 不允许将完整 ProviderConfig 直接序列化返回 API。

## 10.4 模型调用接口与管理 API 的边界

管理 API 不负责实际模型业务调用。

调用路径：

```text
OpenAI Compatible API
        |
      Gateway
        |
    Application
        |
      Router
        |
   Provider Service
        |
   Adapter Registry
        |
   Provider Adapter
        |
    Upstream API
```

管理路径：

```text
Vue Admin
    |
Admin API
    |
Provider Service / Model Registry
    |
PostgreSQL
```

两条路径共享配置和服务，但不能共享不必要的 HTTP Handler。

---

# 11. 数据结构与数据库映射

本文定义 API 字段，数据库实际表结构以 MF-02 系列数据库文档为准。

建议核心实体：

## 11.1 providers

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 ID |
| name | VARCHAR | 唯一标识 |
| display_name | VARCHAR | 显示名称 |
| provider_type | VARCHAR | Provider 类型 |
| base_url | TEXT | 上游地址 |
| auth_type | VARCHAR | 认证类型 |
| secret_ciphertext | TEXT | 加密后的密钥 |
| secret_key_version | VARCHAR | 加密密钥版本 |
| timeout_ms | INTEGER | 超时 |
| max_retries | INTEGER | 重试次数 |
| enabled | BOOLEAN | 是否启用 |
| status | VARCHAR | 健康状态 |
| metadata | JSONB | 扩展信息 |
| version | BIGINT | 配置版本 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 修改时间 |
| deleted_at | TIMESTAMPTZ | 删除时间 |

唯一约束：

```sql
UNIQUE (tenant_id, name)
```

## 11.2 models

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| provider_id | UUID | Provider |
| model_name | VARCHAR | 上游模型名 |
| display_name | VARCHAR | 显示名称 |
| description | TEXT | 描述 |
| context_window | INTEGER | 上下文窗口 |
| max_output_tokens | INTEGER | 最大输出 |
| capabilities | JSONB | 能力 |
| capability_source | VARCHAR | 能力来源 |
| enabled | BOOLEAN | 是否启用 |
| health_status | VARCHAR | 健康状态 |
| metadata | JSONB | 扩展信息 |
| version | BIGINT | 配置版本 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 修改时间 |
| deleted_at | TIMESTAMPTZ | 删除时间 |

唯一约束：

```sql
UNIQUE (tenant_id, provider_id, model_name)
```

## 11.3 model_aliases

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| alias | VARCHAR | 别名 |
| model_id | UUID | 关联模型 |
| enabled | BOOLEAN | 是否启用 |
| version | BIGINT | 版本 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 更新时间 |

唯一约束：

```sql
UNIQUE (tenant_id, alias)
```

## 11.4 model_pricing

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| model_id | UUID | 模型 ID |
| input_price | NUMERIC(24, 12) | 输入单价 |
| output_price | NUMERIC(24, 12) | 输出单价 |
| cached_input_price | NUMERIC(24, 12) | 缓存输入单价 |
| currency | VARCHAR(3) | 币种 |
| effective_from | TIMESTAMPTZ | 生效时间 |
| effective_to | TIMESTAMPTZ | 失效时间 |
| source | VARCHAR | 来源 |
| version | BIGINT | 价格版本 |
| created_at | TIMESTAMPTZ | 创建时间 |

价格历史应采用追加式管理。

已被 Usage Ledger 引用的价格记录禁止物理删除。

## 11.5 provider_health_checks

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| provider_id | UUID | Provider |
| model_id | UUID | 可空 |
| check_type | VARCHAR | 检查类型 |
| status | VARCHAR | 检查状态 |
| latency_ms | INTEGER | 延迟 |
| error_code | VARCHAR | 错误码 |
| checked_at | TIMESTAMPTZ | 检查时间 |
| details | JSONB | 脱敏结果 |

健康检查历史应设置保留周期，不能无限增长。

---

# 12. 错误码规范

## 12.1 Provider 错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| PROVIDER_NOT_FOUND | 404 | Provider 不存在 |
| PROVIDER_NAME_EXISTS | 409 | 名称重复 |
| PROVIDER_TYPE_UNSUPPORTED | 400 | 不支持的 Provider 类型 |
| PROVIDER_CONFIG_INVALID | 400 | 配置错误 |
| PROVIDER_AUTH_INVALID | 400 | 认证配置无效 |
| PROVIDER_SECRET_NOT_CONFIGURED | 400 | 未配置密钥 |
| PROVIDER_CONNECTION_FAILED | 502 | 连接失败 |
| PROVIDER_TIMEOUT | 504 | 请求超时 |
| PROVIDER_RATE_LIMITED | 429 | 上游限流 |
| PROVIDER_DISABLED | 409 | Provider 已禁用 |
| PROVIDER_IN_USE | 409 | Provider 仍被引用 |
| PROVIDER_OPERATION_NOT_SUPPORTED | 422 | 不支持该操作 |

## 12.2 Model 错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| MODEL_NOT_FOUND | 404 | 模型不存在 |
| MODEL_NAME_EXISTS | 409 | 模型名称重复 |
| MODEL_CONFIG_INVALID | 400 | 模型配置错误 |
| MODEL_CAPABILITY_INVALID | 400 | 能力声明错误 |
| MODEL_CONTEXT_INVALID | 400 | 上下文参数错误 |
| MODEL_DISABLED | 409 | 模型已禁用 |
| MODEL_UNAVAILABLE | 409 | 模型不可用 |
| MODEL_IN_USE | 409 | 模型仍被引用 |
| MODEL_ALIAS_EXISTS | 409 | 别名重复 |
| MODEL_ALIAS_RESERVED | 409 | 系统保留别名 |
| MODEL_PRICING_INVALID | 400 | 价格错误 |
| MODEL_PRICING_CONFLICT | 409 | 价格生效区间冲突 |

## 12.3 通用错误码

```text
AUTHENTICATION_REQUIRED
PERMISSION_DENIED
TENANT_ACCESS_DENIED
RESOURCE_VERSION_CONFLICT
IDEMPOTENCY_KEY_CONFLICT
RATE_LIMIT_EXCEEDED
VALIDATION_FAILED
INTERNAL_ERROR
```

---

# 13. 安全设计

## 13.1 Provider URL 安全

Provider 的 base_url 属于高风险输入。

必须防范 SSRF。

禁止访问：

- 云平台元数据地址。
- 未授权的内网地址。
- 本机管理服务。
- 数据库服务端口。
- Docker 管理接口。
- 未授权的任意协议。

第一阶段建议：

1. 只允许 HTTP 和 HTTPS。
2. 云端 Provider 默认只允许 HTTPS。
3. Ollama 等本地 Provider 可配置允许 HTTP。
4. 本地地址仅在管理员明确授权的情况下开放。
5. 对 DNS 解析后的 IP 再次执行地址校验。
6. 禁止通过重定向跳转到未授权地址。
7. 每次请求限制连接和响应体大小。
8. 配置 DNS 解析超时。
9. 防范 DNS Rebinding。
10. 不允许用户通过 URL 参数注入 Header 或认证配置。

对于自建企业内部 Provider，应通过明确的网络访问策略允许目标网段，而不是简单关闭 SSRF 防护。

## 13.2 Secret 加密

密钥不得明文保存到 PostgreSQL。

建议采用：

```text
Application
    |
Secret Service
    |
Envelope Encryption
    |
KMS / Master Key
```

首发可采用：

- AES-256-GCM。
- 主密钥从环境变量或受控密钥文件加载。
- 密钥版本化。
- 支持后续迁移到 KMS。

数据库只保存密文、Nonce、密钥版本等必要信息。

禁止：

```go
log.Printf("provider secret: %s", secret)
```

## 13.3 日志脱敏

以下字段必须脱敏：

```text
Authorization
api_key
secret
password
access_token
refresh_token
cookie
```

请求日志不得默认记录完整 Prompt 和 Provider 认证 Header。

## 13.4 Provider 出站访问

Provider 请求应设置：

- Connect Timeout。
- TLS Handshake Timeout。
- Response Header Timeout。
- Overall Timeout。
- 最大响应体大小。
- 最大并发数。
- 每 Provider 独立限流。
- 每 Tenant 独立限流。

不允许由于一个 Provider 故障拖垮整个服务。

---

# 14. Go 实现结构

建议目录：

```text
internal/
├── provider/
│   ├── domain/
│   │   ├── provider.go
│   │   ├── config.go
│   │   ├── status.go
│   │   └── errors.go
│   ├── adapter/
│   │   ├── adapter.go
│   │   ├── registry.go
│   │   ├── ollama/
│   │   ├── openai/
│   │   ├── deepseek/
│   │   └── compatible/
│   ├── service/
│   │   ├── provider_service.go
│   │   ├── connection_test.go
│   │   ├── secret_service.go
│   │   └── health_service.go
│   ├── repository/
│   │   └── provider_repository.go
│   └── handler/
│       ├── provider_handler.go
│       └── dto.go
│
├── modelregistry/
│   ├── domain/
│   │   ├── model.go
│   │   ├── capability.go
│   │   ├── alias.go
│   │   └── pricing.go
│   ├── service/
│   │   ├── model_service.go
│   │   ├── alias_service.go
│   │   ├── pricing_service.go
│   │   └── discovery_service.go
│   ├── repository/
│   │   └── model_repository.go
│   └── handler/
│       ├── model_handler.go
│       ├── alias_handler.go
│       └── pricing_handler.go
│
└── shared/
    ├── auth/
    ├── tenant/
    ├── audit/
    ├── crypto/
    ├── errors/
    └── httpx/
```

## 14.1 Handler 接口

```go
type ProviderHandler struct {
    service ProviderService
}

func NewProviderHandler(
    service ProviderService,
) *ProviderHandler {
    return &ProviderHandler{
        service: service,
    }
}
```

Handler 只负责：

- 解析请求。
- 校验 DTO。
- 获取认证上下文。
- 调用 Service。
- 转换统一响应。

禁止 Handler 直接操作 SQL。

## 14.2 Service 接口

```go
type ProviderService interface {
    Create(
        ctx context.Context,
        tenantID uuid.UUID,
        req CreateProviderRequest,
    ) (*Provider, error)

    Get(
        ctx context.Context,
        tenantID uuid.UUID,
        providerID uuid.UUID,
    ) (*Provider, error)

    List(
        ctx context.Context,
        tenantID uuid.UUID,
        filter ProviderFilter,
    ) (*ProviderPage, error)

    Update(
        ctx context.Context,
        tenantID uuid.UUID,
        providerID uuid.UUID,
        expectedVersion int64,
        req UpdateProviderRequest,
    ) (*Provider, error)

    UpdateSecret(
        ctx context.Context,
        tenantID uuid.UUID,
        providerID uuid.UUID,
        secret string,
    ) error

    TestConnection(
        ctx context.Context,
        tenantID uuid.UUID,
        providerID uuid.UUID,
        req TestConnectionRequest,
    ) (*TestConnectionResult, error)

    Enable(
        ctx context.Context,
        tenantID uuid.UUID,
        providerID uuid.UUID,
        expectedVersion int64,
    ) error

    Disable(
        ctx context.Context,
        tenantID uuid.UUID,
        providerID uuid.UUID,
        reason string,
    ) error
}
```

## 14.3 Model Registry Service

```go
type ModelRegistryService interface {
    CreateModel(
        ctx context.Context,
        tenantID uuid.UUID,
        req CreateModelRequest,
    ) (*Model, error)

    GetModel(
        ctx context.Context,
        tenantID uuid.UUID,
        modelID uuid.UUID,
    ) (*Model, error)

    ListModels(
        ctx context.Context,
        tenantID uuid.UUID,
        filter ModelFilter,
    ) (*ModelPage, error)

    UpdateModel(
        ctx context.Context,
        tenantID uuid.UUID,
        modelID uuid.UUID,
        expectedVersion int64,
        req UpdateModelRequest,
    ) (*Model, error)

    EnableModel(
        ctx context.Context,
        tenantID uuid.UUID,
        modelID uuid.UUID,
    ) error

    DisableModel(
        ctx context.Context,
        tenantID uuid.UUID,
        modelID uuid.UUID,
    ) error
}
```

## 14.4 Adapter 配置隔离

数据库模型和 Adapter 运行时配置不能直接共用同一个结构体。

建议：

```go
type ProviderRecord struct {
    ID         uuid.UUID
    TenantID   uuid.UUID
    Type       ProviderType
    BaseURL    string
    AuthType   AuthType
    SecretRef  string
    TimeoutMS  int
    Version    int64
}

type RuntimeProviderConfig struct {
    ID        uuid.UUID
    Type      ProviderType
    BaseURL   string
    AuthType  AuthType
    Secret    string
    Timeout   time.Duration
}
```

只有 Provider Service 可以将持久化配置转换为运行时配置。

---

# 15. 配置与部署

建议配置：

```yaml
provider:
  default_timeout_ms: 60000
  max_timeout_ms: 300000
  default_max_retries: 2
  max_retries: 5

  connection_test:
    timeout_ms: 15000
    max_concurrent: 5
    rate_limit_per_minute: 10

  health:
    enabled: true
    interval_seconds: 60
    failure_threshold: 3
    recovery_threshold: 2

  security:
    allow_http_for_local: true
    allow_private_network: false
    max_response_bytes: 10485760

model_registry:
  default_enabled: false
  max_context_window: 2000000
  max_output_tokens: 200000

  discovery:
    enabled: true
    auto_register: false
    default_enabled: false

secret:
  encryption:
    algorithm: AES-256-GCM
    key_version: v1
```

配置说明：

- `allow_private_network` 不能简单理解为所有本地 Provider 均可访问。必须结合目标地址 allowlist。
- `auto_register` 第一阶段默认关闭。
- `max_context_window` 和 `max_output_tokens` 是系统上限保护，不是对模型实际能力的证明。
- 加密密钥不得写入示例配置文件或提交到 Git。

Linux Docker 和 Windows 部署必须使用相同配置语义。

---

# 16. 测试设计

## 16.1 Provider 单元测试

必须覆盖：

- Provider 类型注册。
- 配置合法性验证。
- 密钥加密与解密。
- 密钥脱敏。
- base_url 校验。
- Provider 状态转换。
- 连接超时。
- 认证失败。
- 限流处理。
- Adapter 不支持的操作。
- 并发连接测试限制。

## 16.2 Model Registry 单元测试

必须覆盖：

- 模型注册。
- 重复模型检测。
- Provider 不存在。
- 跨租户模型访问。
- 上下文窗口校验。
- 最大输出 Token 校验。
- 能力字段验证。
- 启用和禁用。
- Alias 唯一性。
- 系统保留别名。
- 价格版本。
- 价格生效时间冲突。

## 16.3 API 集成测试

必须覆盖：

1. 创建 Provider。
2. 查询 Provider。
3. 修改 Provider。
4. 更新 Secret。
5. 确认 Secret 不会被返回。
6. 测试 Provider 连接。
7. 创建模型。
8. 修改模型能力。
9. 启用模型。
10. 创建 Alias。
11. 查询模型列表。
12. 禁用 Provider 后模型不可被 Router 选择。
13. 禁用模型后模型不可被 Router 选择。
14. 跨租户访问返回预期错误。
15. 无权限用户不能修改 Provider。
16. 并发修改触发版本冲突。
17. SSRF 地址被拒绝。
18. 价格变更不影响历史调用快照。

## 16.4 Adapter 测试

每个 Adapter 必须有独立测试。

建议使用 Mock HTTP Server 模拟上游：

```text
tests/
├── provider/
│   ├── ollama_test.go
│   ├── openai_test.go
│   ├── deepseek_test.go
│   └── compatible_test.go
```

至少覆盖：

- 正常响应。
- 非 2xx 响应。
- 超时。
- 429。
- 401/403。
- JSON 格式错误。
- 流式响应中断。
- Usage 字段缺失。
- 不支持的参数。
- 上游模型不存在。

不能只依赖真实云服务进行测试，否则 CI/CD 会受到网络、费用和账号状态影响。

## 16.5 安全测试

必须覆盖：

- Secret 不进入普通日志。
- Secret 不进入 API 响应。
- SSRF 防护。
- DNS Rebinding 防护。
- 重定向目标检查。
- Header 注入。
- URL 用户信息字段检查。
- 超大响应体拒绝。
- 请求体大小限制。
- Tenant 隔离。
- 权限隔离。
- 密钥轮换（V1 口径：单 Key 更新/替换复用 Provider PUT；无独立轮换端点，多 Key 并发池不在 V1 范围）。

---

# 17. AI 编程工具实施任务拆分

建议按以下顺序开发，避免一次性生成所有模块。

## Task 1：Provider Domain

开发：

- Provider 实体。
- Provider 类型。
- Provider 状态。
- Provider 配置校验。
- Provider 错误码。

验收：

- 单元测试通过。
- 不依赖 HTTP Handler。
- 不直接访问数据库。

## Task 2：Provider Repository

开发：

- Provider CRUD。
- Tenant 条件查询。
- 乐观锁。
- 软删除。
- 事务支持。

验收：

- 所有查询具备 tenant_id 约束。
- 并发更新测试通过。
- 不允许越权读取。

## Task 3：Secret Service

开发：

- Secret 加密。
- Secret 解密。
- 密钥版本（V1：`provider_credentials.key_version` 默认 1，无 DEK/KEK 分层）。
- 密钥轮换接口（V1：复用 `PUT /api/v1/providers/{id}`，无独立端点；多 Key 池不实现）。
- 日志脱敏。

验收：

- 数据库中不出现明文密钥。
- 普通查询不能取得密钥。
- 加密密钥未配置时服务安全失败。

## Task 4：Adapter Registry

开发：

- ProviderAdapter 接口。
- AdapterRegistry。
- Provider 类型注册。
- Mock Adapter。

验收：

- 能够按 Provider Type 获取 Adapter。
- 未注册类型返回明确错误。
- 不支持的操作返回统一错误。

## Task 5：Provider Adapter

依次实现：

1. Ollama Adapter。
2. OpenAI Adapter。
3. DeepSeek Adapter。
4. OpenAI Compatible Adapter。

每个 Adapter 必须支持其声明的功能，并提供独立测试。

验收：

- 连接测试通过。
- 模型调用通过。
- 流式响应通过。
- 错误映射正确。
- Usage 解析正确。
- 不支持能力明确返回错误。

## Task 6：Provider Service

开发：

- Provider 创建。
- Provider 查询。
- Provider 修改。
- Secret 更新。
- 连接测试。
- 启用和禁用。
- Provider 健康状态。

验收：

- 业务逻辑不写在 Handler。
- 敏感操作有审计记录。
- 连接测试具备超时和并发限制。

## Task 7：Model Registry

开发：

- Model Domain。
- Model Repository。
- Model Service。
- Capability 管理。
- 模型启用与禁用。
- 模型列表与筛选。

验收：

- 模型与 Provider 关系正确。
- 能力字段可独立维护。
- 禁用模型不能进入 Router 候选集。

## Task 8：Model Alias

开发：

- Alias CRUD。
- Alias Resolver。
- 系统保留别名保护。
- Tenant 隔离。

验收：

- Alias 能正确解析到 Model。
- 禁用模型不能通过 Alias 绕过禁用状态。
- 删除 Alias 不删除 Model。

## Task 9：Model Pricing

开发：

- 价格版本。
- 价格生效时间。
- 价格查询。
- 价格快照接口。

验收：

- 历史价格不可被覆盖。
- 金额计算不使用 float64。
- 历史账单不受价格变更影响。

## Task 10：Provider 与 Model API

开发：

- REST Handler。
- DTO。
- 请求校验。
- 统一错误映射。
- RBAC。
- OpenAPI 文档。
- API 集成测试。

验收：

- 接口符合本文规范。
- 权限验证完整。
- 密钥不泄露。
- API 文档与实际接口一致。

## Task 11：管理后台前端对接

前端页面：

```text
/providers
/providers/create
/providers/:id
/providers/:id/models

/models
/models/create
/models/:id
/models/:id/capabilities
/models/:id/pricing

/model-aliases
```

验收：

- Provider CRUD 正常。
- Secret 只允许录入和更新，不显示明文。
- 模型能力可以编辑。
- 模型状态显示正确。
- 连接测试可以查看脱敏结果。
- 价格历史可以查看。
- 操作失败有明确错误提示。

---

# 18. curl 调用示例

以下示例假设后台 API 使用 Bearer Token。实际部署时也可以采用安全 Cookie。

## 18.1 创建 Provider

```bash
curl -X POST "http://localhost:8080/api/v1/admin/providers" \
  -H "Authorization: Bearer ${ACCESS_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: provider-create-001" \
  -d '{
    "name": "deepseek-production",
    "display_name": "DeepSeek Production",
    "provider_type": "deepseek",
    "base_url": "https://api.deepseek.com",
    "auth_type": "bearer",
    "secret": "sk-example",
    "timeout_ms": 60000,
    "max_retries": 2,
    "enabled": false
  }'
```

生产环境不要将真实密钥写入 Shell 历史、命令行参数或 CI 日志。应通过安全的密钥注入机制传递。

## 18.2 测试 Provider

```bash
curl -X POST \
  "http://localhost:8080/api/v1/admin/providers/${PROVIDER_ID}/test" \
  -H "Authorization: Bearer ${ACCESS_TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{
    "test_mode": "light",
    "timeout_ms": 15000
  }'
```

## 18.3 注册模型

```bash
curl -X POST "http://localhost:8080/api/v1/admin/models" \
  -H "Authorization: Bearer ${ACCESS_TOKEN}" \
  -H "Content-Type: application/json" \
  -d '{
    "provider_id": "'"${PROVIDER_ID}"'",
    "model_name": "deepseek-chat",
    "display_name": "DeepSeek Chat",
    "context_window": 65536,
    "max_output_tokens": 8192,
    "capabilities": {
      "chat": true,
      "streaming": true,
      "function_calling": true,
      "json_mode": true,
      "vision": false,
      "reasoning": false,
      "embedding": false
    },
    "enabled": false
  }'
```

## 18.4 查询模型

```bash
curl -X GET \
  "http://localhost:8080/api/v1/admin/models?page=1&page_size=20" \
  -H "Authorization: Bearer ${ACCESS_TOKEN}"
```

## 18.5 启用模型

```bash
curl -X POST \
  "http://localhost:8080/api/v1/admin/models/${MODEL_ID}/enable" \
  -H "Authorization: Bearer ${ACCESS_TOKEN}" \
  -H "Content-Type: application/json"
```

---

# 19. 第一阶段交付范围与优先级

## P0：必须实现

- Provider CRUD。
- Provider Type 管理。
- Secret 加密存储。
- Secret 脱敏。
- Provider 连接测试。
- Ollama Adapter。
- OpenAI Adapter。
- DeepSeek Adapter。
- OpenAI Compatible Adapter。
- Model Registry CRUD。
- Model Capability。
- Provider 和 Model 启用、禁用。
- Provider 和 Model Tenant 隔离。
- API 权限控制。
- 配置修改审计。
- 基础健康状态。

## P1：第一阶段后半部分

- Model Alias。
- Model Pricing 版本化。
- 上游模型发现。
- Dry Run 同步。
- 自动健康检查。
- Provider 级限流。
- 模型能力验证。
- 连接测试详细诊断。
- Provider 配置版本回滚。

## P2：后续版本

- 更多 Provider Adapter。
- 企业内部 Provider 插件。
- 多区域 Provider。
- Provider 负载分配。
- 模型自动发现与审批。
- KMS 集成。
- 更丰富的模型能力测试。
- 模型价格自动同步。
- Provider SLA 分析。

---

# 20. 验收标准

第一阶段完成时必须满足以下条件：

1. 管理员可以创建、查看、修改、禁用和删除 Provider。
2. 支持 Ollama、OpenAI、DeepSeek 和 OpenAI Compatible 四种 Provider 类型。
3. Provider 密钥经过加密保存。
4. Provider 密钥不会出现在 API 查询结果、日志和错误响应中。
5. 管理员可以测试 Provider 连接。
6. 管理员可以注册和管理多个模型。
7. 每个模型具有独立能力声明。
8. 模型启用和禁用能够影响 Router 候选集。
9. Provider 禁用能够影响所属模型的可用性。
10. 模型 Alias 能够解析到真实注册模型。
11. 模型价格可以版本化维护。
12. 历史调用能够关联调用时的 Provider、Model 和价格快照。
13. 所有资源查询具备 Tenant 隔离。
14. 敏感操作具备 RBAC 和审计。
15. Provider 出站连接具备 SSRF 防护。
16. Adapter 错误可以映射为统一错误结构。
17. API 文档能够通过 OpenAPI 生成。
18. 所有核心接口具有单元测试和集成测试。
19. Linux Docker 和 Windows 环境使用一致的 Provider 配置语义。
20. 管理 API 与 OpenAI 兼容 API 完全分离。

---

# 21. 最终架构约束

AI 编程工具在实现本文时必须遵守以下约束：

1. Provider 负责连接和执行，不负责选择模型。
2. Model Registry 负责维护模型信息，不负责执行模型调用。
3. Router 负责模型选择，不直接管理 Provider Secret。
4. Cost 负责费用核算，不直接维护 Provider 价格配置。
5. Health 负责健康状态，不负责修改模型启用状态。
6. Prompt Engine 读取模型能力，不直接修改模型注册信息。
7. Handler 不直接访问数据库。
8. Adapter 不直接查询管理后台数据库。
9. Provider Secret 只能通过受控 Secret Service 读取。
10. 所有数据库访问必须遵守 Tenant 隔离。
11. 所有配置修改必须考虑并发版本。
12. 已发生的调用必须保留调用时配置快照。
13. 禁用操作不得删除历史数据。
14. 上游模型发现不得默认自动启用。
15. 连接测试不得绕过网络安全策略。
16. 未知模型能力不得默认声明为支持。
17. 价格缺失不得被解释为零成本。
18. 不允许通过 Provider 配置执行任意代码。
19. 不允许因为单个 Provider 故障导致整个 Gateway 阻塞。
20. 不允许在流式响应已经输出后，直接将另一个模型的响应拼接到原响应中。

**本文是 Provider 管理和 Model Registry API 的开发基线。** 实际实现必须与 MF-01 架构文档、MF-02 数据库文档、MF-03 API 总体规范保持一致。若发现冲突，应先修订对应设计文档，再修改代码，不允许 AI 编程工具自行改变模块边界。