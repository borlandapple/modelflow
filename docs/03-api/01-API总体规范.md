

# MF-03-001 统一 API 接口总体设计说明书

**项目名称：** ModelFlow AI  
**文档编号：** MF-03-001  
**文档版本：** V1.0  
**文档状态：** 第一阶段开发基线  
**适用范围：** 后端 API、Gateway、Provider、Router、Prompt Engine、Cost、Budget、管理后台  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL  
**接口规范：** RESTful API + OpenAI Compatible API + SSE  
**基础协议：** HTTP/1.1、HTTP/2、HTTPS  

> **实现状态说明（2026-11-26 校准）**：本文部分端点为设计规划，当前未实现（如 `POST /api/v1/tasks`、`GET /api/v1/tasks/{task_id}` 异步任务管理）。实际端点以各 `internal/*/module.go` 的路由注册为准；任务队列能力已由内部 Worker/Outbox 实现，不对外暴露 `/tasks` 管理端点。

---

# 1. 文档目的

## 1.1 编写目的

本文档定义 ModelFlow AI 全系统 API 的总体设计规范，解决以下问题：

1. 统一客户端与 ModelFlow AI 之间的接口协议。
2. 统一 OpenAI Compatible API 的请求和响应格式。
3. 统一管理后台 API 的路径、参数、响应和错误格式。
4. 统一认证、授权、多租户和 API Key 管理方式。
5. 统一模型调用、Prompt 优化、模型路由、成本统计和预算管理的接口边界。
6. 统一分页、排序、过滤、时间、金额、Token Usage 等数据格式。
7. 统一接口异常、重试、限流、超时和幂等处理。
8. 为 Go 后端实现、Vue 前端开发和 AI 编程工具生成代码提供统一依据。

## 1.2 设计原则

| 原则 | 说明 |
|---|---|
| OpenAI 兼容优先 | 对外模型调用尽量兼容 OpenAI API |
| 统一入口 | 外部模型请求统一通过 Gateway |
| 接口职责清晰 | API Handler 不直接承担复杂业务编排 |
| 模块边界明确 | Router 负责决策，Provider 负责执行 |
| 安全优先 | 密钥、凭证和敏感数据默认不返回明文 |
| 可观测 | 每个请求具有 request_id 和 trace_id |
| 可扩展 | 支持后续增加模型、Provider 和 API 版本 |
| 可测试 | API 必须具备契约测试和自动化测试 |
| 可回滚 | Prompt 优化和路由策略变更必须可追踪 |
| 兼容性 | 非必要不破坏已有客户端调用方式 |

## 1.3 适用范围

本文档覆盖：

- OpenAI 兼容模型调用接口。
- 模型列表接口。
- 管理后台 API。
- 用户认证和 API Key 接口。
- Provider 和 Model Registry 管理接口。
- Router 策略管理接口。
- Prompt 优化管理接口。
- 成本、Usage 和 Budget 接口。
- 请求记录和审计接口。
- 健康检查、指标和运维接口。
- 内部模块之间的服务接口规范。

本文档不负责定义每个接口的全部业务字段，具体字段将在后续详细设计文档中展开。

---

# 2. API 总体架构

## 2.1 API 分层

ModelFlow AI 的 API 分为四个层级。

| 层级 | 名称 | 主要用途 | 调用对象 |
|---|---|---|---|
| L1 | Gateway API | 统一模型调用入口 | 外部 AI 客户端 |
| L2 | Management API | 管理和配置平台 | Vue 管理后台 |
| L3 | Internal API | 内部模块交互 | Go 内部模块 |
| L4 | Operations API | 健康检查和运维 | Docker、监控系统、管理员 |

## 2.2 总体架构图

```mermaid
flowchart TB
    Client[外部 AI 客户端]
    Frontend[Vue 管理后台]
    Monitor[监控系统]
    Gateway[API Gateway]
    Auth[认证与权限]
    App[Application]
    Router[Router]
    Prompt[Prompt Engine]
    Provider[Provider]
    Registry[Model Registry]
    Cost[Cost]
    Budget[Budget]
    Quality[Quality]
    DB[(PostgreSQL)]
    Worker[Worker]

    Client --> Gateway
    Frontend --> Gateway
    Monitor --> Gateway

    Gateway --> Auth
    Auth --> App

    App --> Prompt
    App --> Router
    App --> Budget
    App --> Quality
    App --> Cost

    Router --> Registry
    App --> Provider

    Provider --> DB
    Registry --> DB
    Prompt --> DB
    Cost --> DB
    Budget --> DB
    Worker --> DB
```

## 2.3 核心调用原则

外部请求必须经过 Gateway。

Gateway 负责：

- HTTP 请求接收。
- 请求格式校验。
- 认证与授权。
- 请求上下文创建。
- 请求大小限制。
- 限流。
- 请求 ID 生成。
- 将请求交给 Application。

Application 负责：

- 请求生命周期管理。
- Prompt Engine 调用。
- Router 调用。
- Provider 调用编排。
- Quality 质量验证。
- 故障升级决策。
- 成本结算。
- 预算提交或释放。
- 请求结果组装。

Router 负责：

- 模型候选筛选。
- 能力匹配。
- 成本预测。
- 延迟预测。
- 可靠性评估。
- 模型评分。
- 返回路由决策。

Provider 负责：

- 连接外部模型服务。
- 发送模型请求。
- 接收模型响应。
- 处理流式响应。
- 返回统一响应结构。

禁止以下设计：

1. Gateway Handler 直接调用 Ollama、DeepSeek 或 OpenAI。
2. Provider 自行选择其他 Provider。
3. Router 直接执行模型 HTTP 请求。
4. Cost 模块负责模型选择。
5. Quality 模块直接执行模型升级。
6. 前端直接访问 Provider 的真实接口。
7. 前端直接获取 Provider API Key 明文。

---

# 3. API 路径与命名规范

## 3.1 基础路径

系统统一采用以下路径规划。

| API 类型 | 基础路径 | 说明 |
|---|---|---|
| OpenAI 兼容接口 | `/v1` | 外部模型调用 |
| 管理后台接口 | `/api/v1` | 平台管理 |
| 运维接口 | `/health`、`/metrics` | 健康检查与指标 |
| 内部接口 | 不对公网暴露 | Go 内部调用 |

## 3.2 OpenAI 兼容接口

第一阶段至少实现：

| HTTP 方法 | 路径 | 说明 | 优先级 |
|---|---|---|---|
| POST | `/v1/chat/completions` | 聊天补全（OpenAI 兼容） | P0 |
| POST | `/v1/messages` | Anthropic Messages API 兼容（与 Chat Completions 共用 ChatService；详见 [`10-Anthropic兼容接口规范.md`](./10-Anthropic兼容接口规范.md)） | P1 |
| GET | `/v1/models` | 模型列表 | P0 |
| GET | `/v1/models/{model}` | 单模型信息 | P2 |

第一阶段以 Chat Completions 为核心；Anthropic Messages 兼容端点已实现并复用同一数据面链路。

后续可根据兼容需求扩展：

- `/v1/embeddings`
- `/v1/responses`
- `/v1/audio/transcriptions`
- `/v1/audio/speech`
- `/v1/images/generations`

未实现的接口必须返回明确的兼容性错误，不允许伪装成已支持。

## 3.3 管理 API

统一使用：

```text
/api/v1/{resource}
```

例如：

```text
/api/v1/auth/login
/api/v1/users
/api/v1/api-keys
/api/v1/providers
/api/v1/models
/api/v1/router/policies
/api/v1/prompts
/api/v1/budgets
/api/v1/usage
/api/v1/requests
/api/v1/audit-logs
/api/v1/system/settings
```

资源名称统一使用小写复数形式。

动作型接口使用明确的动作名称，例如：

```text
POST /api/v1/providers/{id}/test
POST /api/v1/providers/{id}/enable
POST /api/v1/providers/{id}/disable

POST /api/v1/models/{id}/health-check
POST /api/v1/api-keys/{id}/revoke

POST /api/v1/router/policies/{id}/activate
POST /api/v1/prompts/{id}/rollback
```

## 3.4 运维接口

| 方法 | 路径 | 用途 | 权限 |
|---|---|---|---|
| GET | `/health/live` | 进程存活检查 | 内网或受控开放 |
| GET | `/health/ready` | 服务就绪检查 | 内网或受控开放 |
| GET | `/metrics` | Prometheus 指标 | 仅监控网络或认证访问 |

健康检查不得返回：

- 数据库密码。
- Provider API Key。
- 环境变量完整内容。
- 内部服务器敏感路径。
- 未脱敏的异常堆栈。

---

# 4. 统一请求规范

## 4.1 HTTP Header

管理 API 和 Gateway API 统一支持以下 Header：

| Header | 类型 | 是否必需 | 说明 |
|---|---|---|---|
| Authorization | String | 是 | Bearer Token |
| Content-Type | String | POST 时必需 | 通常为 application/json |
| Accept | String | 否 | 客户端接受的响应类型 |
| X-Request-ID | String | 否 | 客户端请求标识 |
| X-Idempotency-Key | String | 部分接口 | 幂等请求标识 |
| traceparent | String | 否 | W3C Trace Context |
| User-Agent | String | 否 | 客户端标识 |

禁止信任客户端提交的 `tenant_id`、`user_id`、`role` 等身份字段。

这些字段必须从认证后的服务端上下文中取得。

## 4.2 Request ID

每次请求必须生成唯一的 Request ID。

规则：

1. 客户端提供合法 `X-Request-ID` 时，可在校验后接受。
2. 客户端未提供时，由 Gateway 生成。
3. Request ID 必须具有长度限制和字符集限制。
4. Request ID 必须贯穿日志、成本记录、模型调用和审计记录。
5. 不得使用 Request ID 作为认证凭证。

建议格式：

```text
req_01JZ8M7R4Y4D3J8F6N2K
```

## 4.3 Trace ID

用于跨模块调用追踪。

建议采用 W3C Trace Context：

```text
traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01
```

没有外部分布式追踪上下文时，由服务端生成新的 Trace ID。

## 4.4 请求体限制

第一阶段建议默认配置：

| 参数 | 默认值 | 可配置 |
|---|---:|---|
| 普通 JSON 请求最大大小 | 10 MB | 是 |
| 聊天请求最大大小 | 20 MB | 是 |
| 最大 Header 大小 | 16 KB | 是 |
| 最大消息数量 | 1000 | 是 |
| 单条消息内容最大长度 | 视请求体限制 | 是 |
| 普通 API 超时 | 30 秒 | 是 |
| 模型调用超时 | 120 秒 | 是 |
| 流式空闲超时 | 60 秒 | 是 |

上述参数是第一阶段建议初始值，不是不可变协议。实际限制应通过配置和部署环境调整。

**实现现状**：网关中间件链最外层 `WithBodyLimit` 以 `MOMELFLOW_SERVER_MAX_REQUEST_BODY`（默认 10485760 字节即 10MB）对所有 `/v1/**` 与 `/api/v1/**` 请求统一强制上限，`Content-Length` 超限预检返回 413，未知长度 body 由 `http.MaxBytesReader` 兜底；错误体兼容 OpenAI / Anthropic 协议，业务码 `REQUEST_TOO_LARGE`。合法的大 prompt / 模板场景请调高该配置，而非绕开限制。

对于模型长任务，应支持单独配置模型超时时间。

## 4.5 JSON 规范

统一使用：

- UTF-8 编码。
- JSON 字段采用 snake_case。
- 时间使用 RFC 3339。
- 金额使用 Decimal 字符串。
- Token 数量使用整数。
- 布尔字段使用 true/false。
- 可选字段未提供时按接口定义处理。
- 不得将金额使用浮点数进行持久化和结算。

时间示例：

```json
{
  "created_at": "2026-11-14T10:30:00Z",
  "updated_at": "2026-11-14T10:35:00+08:00"
}
```

金额示例：

```json
{
  "amount": "0.002350",
  "currency": "USD"
}
```

Token Usage 示例：

```json
{
  "prompt_tokens": 1200,
  "completion_tokens": 350,
  "total_tokens": 1550,
  "estimation_method": "provider_usage",
  "is_estimated": false
}
```

---

# 5. 统一认证与授权

## 5.1 认证方式

系统采用两种主要认证方式。

| 认证类型 | 使用场景 | 实现方式 |
|---|---|---|
| API Key | 外部模型调用 | Bearer Token |
| 用户会话 | 管理后台 | 安全 Cookie 会话或短期 JWT |

不建议第一阶段同时实现过多认证机制。

管理后台优先采用服务端可撤销会话；如采用 JWT，必须配套过期、刷新、撤销和权限更新机制。

## 5.2 API Key 格式

建议使用：

```text
mf_live_xxxxxxxxxxxxxxxxxxxxxxxxx
```

开发环境可使用：

```text
mf_test_xxxxxxxxxxxxxxxxxxxxxxxxx
```

API Key 必须满足：

1. 创建时只返回一次完整密钥。
2. 数据库存储 Hash，不存储明文。
3. 数据库保存可检索的 Key 前缀。
4. 每次请求根据前缀定位候选记录，再验证 Hash。
5. 支持禁用、撤销、过期。
6. 支持按 Key 限制模型范围。
7. 支持按 Key 限制预算。
8. 支持按 Key 限制 RPM、TPM 和并发数。
9. 支持最后使用时间统计。

建议使用适合高熵密钥的安全 Hash 方案，并采用常量时间比较。不能将 API Key 直接作为数据库查询条件保存。

## 5.3 API Key 创建响应

```json
{
  "id": "key_123456",
  "name": "production-key",
  "key": "mf_live_xxxxxxxxxxxxxxxxx",
  "key_prefix": "mf_live_xxxx",
  "created_at": "2026-11-14T10:30:00Z",
  "expires_at": null
}
```

注意：完整 `key` 仅在创建成功时返回一次。

后续查询只返回：

```json
{
  "id": "key_123456",
  "name": "production-key",
  "key_prefix": "mf_live_xxxx",
  "status": "active"
}
```

## 5.4 多租户上下文

每次成功认证后，Gateway 创建统一请求上下文：

```go
type RequestContext struct {
    RequestID string
    TraceID   string

    TenantID  string
    UserID    string
    APIKeyID  string

    AuthType  string
    Roles     []string
    Scopes    []string

    ClientIP  string
    UserAgent string
}
```

规则：

- TenantID 必须由认证结果确定。
- APIKeyID 必须由服务端查询得到。
- UserID 必须由会话或 API Key 关联关系确定。
- ClientIP 必须正确处理可信代理配置。
- 用户提交的身份字段只能作为普通业务数据，不能覆盖认证上下文。

## 5.5 权限控制

管理后台采用 RBAC。

**租户隔离实现现状（2026-12-01 加固后）**：应用数据库账号为 SUPERUSER + BYPASSRLS，RLS 不生效，租户隔离由 handler 层统一调用 `gwmw.ResolveTenant(r)` 实现——普通主体只能操作自身租户；请求显式传 `?tenant_id=` 指向他人租户时，须持 `tenant:switch`，否则 403（body 中的 `tenant_id` 一律不作为授权依据）。按 ID 查询类端点（沙箱作业、告警规则）另做归属校验，不匹配返回 404/403。系统级告警规则（`tenant_id = NULL`）仅由 seed/migration 管理，不提供 API 写入。管理端点覆盖：沙箱作业、质量画像、告警规则与事件。

建议角色：

| 角色 | 权限 |
|---|---|
| Super Admin | 全局系统管理 |
| Tenant Admin | 当前租户管理 |
| Developer | API Key 和模型调用 |
| Operator | Provider、模型和运行状态管理 |
| Auditor | 查看审计和使用记录 |
| Viewer | 只读查看 |

权限判断至少包括：

```text
用户是否已认证
    ↓
用户是否属于当前租户
    ↓
用户是否具有对应角色
    ↓
用户是否拥有接口所需权限
    ↓
资源是否属于当前租户
    ↓
执行操作
```

必须在服务端进行权限检查，不能仅依靠 Vue 页面隐藏按钮。服务端按方法与路径集中判定（`internal/gateway/middleware` 的 `authzTable`）：读端点要求 `*:read`，写端点要求 `*:write`（删除 Provider/模型另需 `*:delete`）；前端页面据此对写按钮做 `can()` 门控，仅用于避免只读用户误点后收到 403，不改变服务端判定。

少量纯计算端点虽使用 POST，但不落库、无副作用，按读权限放行：`POST /api/v1/prompts/validate`、`POST /api/v1/prompts/templates/{id}/render`。`POST /prompts/optimize`、`POST /prompts/context/compress`、`POST /alerts/evaluate` 有落库或通知副作用，仍要求写权限。新增端点若需复用此规则，必须在 `authzTable` 中登记具体路径并置于通用规则之前。

---

# 6. OpenAI Compatible API 总体规范

## 6.1 设计目标

外部客户端能够将 ModelFlow AI 当作一个 OpenAI Compatible 服务使用。

客户端只需要修改：

```text
base_url
api_key
model
```

即可通过 ModelFlow AI 访问不同模型 Provider。

## 6.2 Chat Completions 请求

接口：

```http
POST /v1/chat/completions
```

示例：

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "system",
      "content": "You are a helpful assistant."
    },
    {
      "role": "user",
      "content": "请解释一下什么是 Go Context。"
    }
  ],
  "temperature": 0.7,
  "top_p": 1,
  "stream": false,
  "max_tokens": 2048
}
```

`model` 字段支持：

| 类型 | 示例 | 含义 |
|---|---|---|
| AUTO | `auto` | 由 Router 自动选择模型 |
| 指定模型 | `deepseek-chat` | 指定已配置的逻辑模型 |
| 逻辑别名 | `coding-best` | 映射到模型配置 |

模型别名必须经过 Model Registry 校验。

不能因为客户端提交了某个模型名称，就直接访问任意 Provider 地址。

## 6.3 消息结构

消息结构必须保留 OpenAI 常用兼容格式。

```json
{
  "role": "user",
  "content": "Hello"
}
```

支持的 role：

| Role | 第一阶段支持 | 说明 |
|---|---|---|
| system | 是 | 系统消息 |
| developer | 是 | 开发者消息 |
| user | 是 | 用户消息 |
| assistant | 是 | 助手消息 |
| tool | 是 | 工具执行结果 |

消息顺序不得被 Prompt Engine 任意修改。

不同 role 不得合并成一个普通字符串。

## 6.4 请求字段兼容策略

第一阶段至少处理以下字段：

| 字段 | 类型 | 优先级 | 处理规则 |
|---|---|---|---|
| model | string | P0 | 必须支持 |
| messages | array | P0 | 必须支持 |
| stream | boolean | P0 | 必须支持 |
| temperature | number | P0 | 按 Provider 能力处理 |
| top_p | number | P1 | 按能力处理 |
| max_tokens | integer | P0 | 支持并校验 |
| max_completion_tokens | integer | P1 | 与 max_tokens 冲突时按兼容规则处理 |
| stop | array/string | P1 | 依模型能力处理 |
| presence_penalty | number | P2 | 能力支持时转发 |
| frequency_penalty | number | P2 | 能力支持时转发 |
| seed | integer | P2 | 能力支持时转发 |
| tools | array | P0 | 必须支持基础工具调用 |
| tool_choice | string/object | P1 | 按模型能力处理 |
| response_format | object | P1 | 支持 JSON Object；JSON Schema 按能力处理 |
| logprobs | boolean | P2 | 不支持时明确报错 |
| user | string | P2 | 仅用于兼容标识，不得作为身份认证依据 |

兼容规则：

1. 不支持的字段不得静默地伪装成已生效。
2. 可安全忽略且不影响语义的扩展字段，可以通过兼容模式处理。
3. 严格模式下，不支持的字段必须返回明确错误。
4. 不允许将客户端请求中的敏感字段写入普通日志。
5. 模型能力必须以 Model Registry 和 Provider 能力信息为依据。

## 6.5 模型参数转换

不同 Provider 的参数名称可能不同。

应由 Provider Adapter 负责参数转换。

例如：

```text
OpenAI Compatible Request
        ↓
统一 ChatRequest
        ↓
Provider Adapter
        ↓
Provider Native Request
```

Router 不应负责修改模型参数。

Prompt Engine 不应擅自改变 temperature、top_p 等生成参数。

除非用户明确启用了对应优化策略，并且策略定义允许修改。

## 6.6 非流式响应

响应格式尽量兼容 OpenAI：

```json
{
  "id": "chatcmpl-mf-123456",
  "object": "chat.completion",
  "created": 1794652200,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "Go Context 用于在 Go 程序中传递截止时间、取消信号和请求范围的值。"
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 1200,
    "completion_tokens": 350,
    "total_tokens": 1550
  }
}
```

附加 ModelFlow 信息时，必须使用不会破坏标准客户端解析的扩展字段。

建议：

```json
{
  "model_flow": {
    "request_id": "req_123456",
    "requested_model": "auto",
    "selected_model": "deepseek-chat",
    "prompt_optimized": true,
    "route_strategy": "AUTO"
  }
}
```

如果客户端不需要内部信息，可以通过配置关闭扩展字段。

## 6.7 Finish Reason

统一支持：

| 值 | 含义 |
|---|---|
| stop | 正常结束 |
| length | 达到 Token 上限 |
| tool_calls | 工具调用 |
| content_filter | 内容安全限制 |
| error | 内部异常映射 |

Provider 原始结束原因应保留在内部调用记录中。

不得随意将工具调用结果映射成普通 stop。

---

# 7. SSE 流式 API 规范

## 7.1 基本要求

当请求：

```json
{
  "stream": true
}
```

响应必须使用：

```http
Content-Type: text/event-stream
Cache-Control: no-cache
Connection: keep-alive
```

示例：

```text
data: {"id":"chatcmpl-mf-123","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}

data: {"id":"chatcmpl-mf-123","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":null}]}

data: {"id":"chatcmpl-mf-123","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: [DONE]
```

## 7.2 流式事件规则

1. 必须按顺序输出事件。
2. 每个事件使用独立的 `data:` 行。
3. 事件之间使用空行分隔。
4. 正常结束时输出 `data: [DONE]`。
5. 客户端断开时，应及时取消上游请求。
6. 禁止在客户端断开后继续无意义消耗模型资源。
7. 必须处理代理缓冲问题。
8. 应设置合理的心跳机制。
9. 必须记录流式请求的实际 Token Usage。
10. 无法获取准确 Usage 时，必须使用估算值并标记。

## 7.3 流式请求故障规则

这是 ModelFlow AI 的重要设计约束。

**一旦向客户端输出了可见内容，就不能直接切换另一个模型并拼接其输出。**

原因：

- 两个模型的输出上下文不同。
- 新模型可能重复回答。
- 新模型可能改变原始结论。
- 工具调用状态可能不一致。
- 客户端无法识别内容来自不同模型。

允许的处理：

| 情况 | 是否允许重试 |
|---|---|
| 尚未输出任何可见内容 | 满足幂等条件时允许 |
| 已输出可见内容 | 不允许无条件切换模型 |
| 上游连接失败且尚未输出 | 可以按策略重试 |
| 工具已经产生副作用 | 必须检查幂等性 |
| 客户端主动断开 | 取消上游调用 |

流式请求默认不进行已输出内容后的自动模型升级。

## 7.4 流式结束后的 Usage

建议支持 OpenAI 风格的：

```json
{
  "stream_options": {
    "include_usage": true
  }
}
```

当 Provider 无法提供流式 Usage 时，ModelFlow AI 可以在结束事件之前生成最终 Usage 数据，但必须标记数据来源。

可选开启的精确响应缓存会让相同请求直接回放完整响应（含 Usage 帧），此时 Usage 数值来自首次调用；缓存命中不写账本、不扣预算。Provider 出站 429 / 超时 / 5xx 按退避 + 抖动重试，流式只在握手阶段重试。数据面并发闸门超限时返回 503 + `Retry-After`。实现细节见 `docs/03-api/02` 第 8.8.1 节。

---

# 8. 模型列表 API

## 8.1 接口

```http
GET /v1/models
```

示例响应：

```json
{
  "object": "list",
  "data": [
    {
      "id": "auto",
      "object": "model",
      "created": 1794652200,
      "owned_by": "modelflow"
    },
    {
      "id": "deepseek-chat",
      "object": "model",
      "created": 1794652200,
      "owned_by": "modelflow"
    },
    {
      "id": "coding-best",
      "object": "model",
      "created": 1794652200,
      "owned_by": "modelflow"
    }
  ]
}
```

模型列表必须遵循 API Key 的模型访问权限。

不能将其他租户的模型暴露给当前租户。

## 8.2 模型信息

内部 Model Registry 至少保存：

- 模型 ID。
- 模型名称。
- Provider ID。
- 模型类型。
- 上下文窗口。
- 最大输出 Token。
- 是否支持流式。
- 是否支持工具调用。
- 是否支持 JSON Mode。
- 是否支持 JSON Schema。
- 是否支持图像输入。
- 是否支持多模态。
- 质量等级。
- 成本信息。
- 延迟统计。
- 健康状态。
- 启用状态。

模型能力信息必须来自可靠配置、Provider 文档或实际探测。

不得根据模型名称推断模型一定支持某项能力。

---

# 9. 管理 API 总体设计

## 9.1 API 模块分组

管理 API 按业务模块划分。

| 模块 | 基础路径 | 主要职责 | 优先级 |
|---|---|---|---|
| Auth | `/api/v1/auth` | 登录、退出、会话 | P0 |
| Users | `/api/v1/users` | 用户管理 | P1 |
| API Keys | `/api/v1/api-keys` | Key 管理 | P0 |
| Providers | `/api/v1/providers` | Provider 管理 | P0 |
| Models | `/api/v1/models` | 模型注册与管理 | P0 |
| Router | `/api/v1/router` | 路由策略管理 | P0 |
| Prompt | `/api/v1/prompts` | Prompt 配置与优化 | P0 |
| Budget | `/api/v1/budgets` | 预算管理 | P0 |
| Usage | `/api/v1/usage` | 使用量和成本统计 | P0 |
| Requests | `/api/v1/requests` | 请求记录查询 | P1 |
| Audit | `/api/v1/audit-logs` | 审计日志 | P1 |
| System | `/api/v1/system` | 系统状态和设置 | P1 |

## 9.2 Auth API

建议接口：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/auth/login` | 用户登录 |
| POST | `/api/v1/auth/logout` | 用户退出 |
| POST | `/api/v1/auth/refresh` | 会话刷新（按认证方案启用） |
| GET | `/api/v1/auth/me` | 当前用户信息 |
| POST | `/api/v1/auth/change-password` | 修改密码 |

## 9.3 API Key API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/api-keys` | Key 列表 |
| POST | `/api/v1/api-keys` | 创建 Key |
| GET | `/api/v1/api-keys/{id}` | Key 详情 |
| PATCH | `/api/v1/api-keys/{id}` | 修改 Key 配置 |
| POST | `/api/v1/api-keys/{id}/revoke` | 撤销 Key |
| POST | `/api/v1/api-keys/{id}/rotate` | 轮换 Key |
| DELETE | `/api/v1/api-keys/{id}/permanent` | 永久删除 Key（仅 `status=revoked`）；关联请求记录置空保留，审计事件 `APIKEY_DELETED` |

## 9.4 Provider API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/providers` | Provider 列表 |
| POST | `/api/v1/providers` | 创建 Provider |
| GET | `/api/v1/providers/{id}` | Provider 详情 |
| PATCH | `/api/v1/providers/{id}` | 修改 Provider |
| DELETE | `/api/v1/providers/{id}` | 删除或停用 Provider |
| POST | `/api/v1/providers/{id}/test` | 测试连接 |
| POST | `/api/v1/providers/{id}/health-check` | 健康检查 |
| POST | `/api/v1/providers/{id}/enable` | 启用 |
| POST | `/api/v1/providers/{id}/disable` | 停用 |

Provider API 必须支持：

- Provider 类型。
- Base URL。
- 认证方式。
- 凭证引用。
- 超时时间。
- 并发限制。
- 重试配置。
- 健康状态。
- 启用状态。

**严禁通过 Provider 查询接口返回 API Key 明文。**

## 9.5 Model API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/models` | 模型列表 |
| POST | `/api/v1/models` | 注册模型 |
| GET | `/api/v1/models/{id}` | 模型详情 |
| PATCH | `/api/v1/models/{id}` | 修改模型 |
| DELETE | `/api/v1/models/{id}` | 删除或停用模型 |
| POST | `/api/v1/models/{id}/health-check` | 模型检查 |
| GET | `/api/v1/models/{id}/capabilities` | 模型能力 |

模型删除必须检查关联关系。

已存在调用记录的模型不允许直接物理删除，应采用停用或软删除。

## 9.6 Router API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/router/policies` | 路由策略列表 |
| POST | `/api/v1/router/policies` | 创建策略 |
| GET | `/api/v1/router/policies/{id}` | 策略详情 |
| PATCH | `/api/v1/router/policies/{id}` | 修改策略 |
| POST | `/api/v1/router/policies/{id}/activate` | 激活策略 |
| POST | `/api/v1/router/policies/{id}/rollback` | 回滚策略 |
| POST | `/api/v1/router/simulate` | 路由模拟 |
| GET | `/api/v1/router/decisions` | 路由决策记录 |

路由策略管理 API 只修改配置。

实际路由选择必须由 Router 模块完成。

## 9.7 Prompt API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/prompts` | Prompt 策略列表 |
| POST | `/api/v1/prompts` | 创建策略 |
| GET | `/api/v1/prompts/{id}` | 策略详情 |
| PATCH | `/api/v1/prompts/{id}` | 修改策略 |
| POST | `/api/v1/prompts/analyze` | 分析 Prompt |
| POST | `/api/v1/prompts/optimize` | 执行优化 |
| POST | `/api/v1/prompts/validate` | 验证优化结果 |
| POST | `/api/v1/prompts/{id}/rollback` | 回滚策略 |
| GET | `/api/v1/prompts/history` | 优化历史 |

Prompt API 必须明确区分：

- 原始 Prompt。
- 优化后 Prompt。
- 优化策略。
- 优化版本。
- Token 差异。
- 优化耗时。
- 优化成本。
- 优化验证结果。

优化失败时必须保留原始请求。

## 9.8 Budget API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/budgets` | 预算列表 |
| POST | `/api/v1/budgets` | 创建预算 |
| GET | `/api/v1/budgets/{id}` | 预算详情 |
| PATCH | `/api/v1/budgets/{id}` | 修改预算 |
| GET | `/api/v1/budgets/{id}/transactions` | 预算交易记录 |
| GET | `/api/v1/budgets/{id}/usage` | 预算使用情况 |

预算接口不得绕过 Budget 模块直接修改余额。

## 9.9 Usage API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/usage/summary` | 使用汇总 |
| GET | `/api/v1/usage/details` | 使用明细 |
| GET | `/api/v1/usage/models` | 按模型统计 |
| GET | `/api/v1/usage/providers` | 按 Provider 统计 |
| GET | `/api/v1/usage/costs` | 成本统计 |
| GET | `/api/v1/usage/savings` | 优化收益统计 |

Usage 查询必须区分：

- Provider 实际计费金额。
- ModelFlow 估算金额。
- 本地模型资源成本。
- Prompt 优化器自身成本。
- 最终有效任务成本。

不得将估算值伪装为真实账单。

---

# 10. 统一响应格式

## 10.1 管理 API 成功响应

统一结构：

```json
{
  "success": true,
  "code": "OK",
  "message": "success",
  "data": {},
  "request_id": "req_123456",
  "timestamp": "2026-11-14T10:30:00Z"
}
```

## 10.2 列表响应

```json
{
  "success": true,
  "code": "OK",
  "message": "success",
  "data": {
    "items": [],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 100,
      "total_pages": 5
    }
  },
  "request_id": "req_123456",
  "timestamp": "2026-11-14T10:30:00Z"
}
```

## 10.3 OpenAI 兼容接口响应

OpenAI 兼容接口不强制套用管理 API 的统一包装。

原因是避免破坏 OpenAI SDK 的响应解析。

因此：

- 管理 API 使用 ModelFlow 统一包装。
- OpenAI Compatible API 使用对应 OpenAI 结构。
- 运维 API 使用简洁健康状态结构。
- 内部接口使用 Go 类型和内部错误结构。

---

# 11. 统一错误处理规范

## 11.1 错误响应格式

管理 API：

```json
{
  "success": false,
  "code": "PROVIDER_UNAVAILABLE",
  "message": "Provider is temporarily unavailable",
  "details": {
    "provider_id": "provider_123"
  },
  "request_id": "req_123456",
  "timestamp": "2026-11-14T10:30:00Z"
}
```

OpenAI 兼容接口：

```json
{
  "error": {
    "message": "The selected model is temporarily unavailable",
    "type": "server_error",
    "param": null,
    "code": "model_unavailable"
  }
}
```

## 11.2 HTTP 状态码

| HTTP 状态码 | 使用场景 |
|---|---|
| 200 | 请求成功 |
| 201 | 创建成功 |
| 202 | 异步任务已接受 |
| 204 | 删除或操作成功且无响应体 |
| 400 | 请求参数错误 |
| 401 | 未认证或认证失败 |
| 403 | 无权限 |
| 404 | 资源不存在 |
| 409 | 资源冲突或幂等冲突 |
| 413 | 请求体过大 |
| 415 | 不支持的媒体类型 |
| 422 | 参数格式正确但业务校验失败 |
| 429 | 限流或预算限制 |
| 500 | 内部错误 |
| 502 | 上游 Provider 错误 |
| 503 | 服务不可用 |
| 504 | 上游请求超时 |

## 11.3 统一错误码

建议第一阶段至少定义以下错误码。

| 错误码 | HTTP | 说明 | 可重试 |
|---|---:|---|---|
| INVALID_REQUEST | 400 | 请求格式错误 | 否 |
| INVALID_PARAMETER | 400 | 参数无效 | 否 |
| AUTHENTICATION_FAILED | 401 | 认证失败 | 否 |
| API_KEY_EXPIRED | 401 | Key 已过期 | 否 |
| API_KEY_REVOKED | 401 | Key 已撤销 | 否 |
| PERMISSION_DENIED | 403 | 权限不足 | 否 |
| RESOURCE_NOT_FOUND | 404 | 资源不存在 | 否 |
| RESOURCE_CONFLICT | 409 | 资源冲突 | 视情况 |
| REQUEST_TOO_LARGE | 413 | 请求体过大 | 否 |
| MODEL_NOT_FOUND | 404 | 模型不存在 | 否 |
| MODEL_UNAVAILABLE | 503 | 模型不可用 | 视情况 |
| PROVIDER_UNAVAILABLE | 502 | Provider 不可用 | 视情况 |
| PROVIDER_TIMEOUT | 504 | Provider 超时 | 视情况 |
| CONTEXT_LENGTH_EXCEEDED | 400 | 上下文超限 | 否 |
| BUDGET_EXCEEDED | 429 | 预算不足 | 否 |
| RATE_LIMIT_EXCEEDED | 429 | 请求频率超限 | 是，需退避 |
| CONCURRENCY_LIMIT_EXCEEDED | 429 | 并发超限 | 是，需退避 |
| PROMPT_OPTIMIZATION_FAILED | 500 | Prompt 优化失败 | 原请求可回滚 |
| QUALITY_VALIDATION_FAILED | 500 | 质量验证失败 | 由 Application 决策 |
| INTERNAL_ERROR | 500 | 内部异常 | 视情况 |

## 11.4 错误分类

内部错误必须具有结构化字段：

```go
type AppError struct {
    Code       string
    Message    string
    HTTPStatus int

    Retryable  bool
    Temporary  bool

    Module     string
    RequestID  string

    Cause      error
}
```

错误响应不得直接暴露：

- SQL 错误。
- 内部堆栈。
- Provider API Key。
- 内部服务器地址。
- 文件系统路径。
- 认证令牌。

完整错误信息进入受控日志。

---

# 12. 分页、排序与过滤规范

## 12.1 分页

第一阶段使用页码分页：

```text
?page=1&page_size=20
```

默认：

```text
page = 1
page_size = 20
```

最大：

```text
page_size <= 200
```

数据量较大、持续写入的记录表应在后续支持基于游标的分页。

## 12.2 排序

统一使用：

```text
?sort_by=created_at&sort_order=desc
```

支持：

- asc
- desc

排序字段必须通过服务端白名单验证。

禁止直接将客户端传入的排序字段拼接到 SQL 中。

## 12.3 过滤

示例：

```text
?status=active
&provider_id=provider_123
&created_from=2026-11-01T00:00:00Z
&created_to=2026-11-14T23:59:59Z
```

过滤规则：

1. 使用明确字段。
2. 不允许任意 SQL 条件。
3. 时间统一使用 RFC 3339。
4. 时间区间必须校验开始时间小于结束时间。
5. 过滤字段必须建立必要索引。
6. 多租户数据必须自动追加 Tenant 过滤条件。

---

# 13. 幂等、超时与重试

## 13.1 幂等机制

对于可能产生重复资源或重复结算的接口，支持：

```http
X-Idempotency-Key: unique-operation-id
```

建议应用场景：

- API Key 创建。
- 预算调整。
- 预算充值。
- 异步任务创建。
- 成本结算。
- 可能产生副作用的管理操作。

幂等记录至少包含：

| 字段 | 说明 |
|---|---|
| tenant_id | 租户 ID |
| idempotency_key | 幂等键 |
| request_hash | 请求内容 Hash |
| response_status | 原响应状态 |
| response_body | 原响应结果或结果引用 |
| expires_at | 过期时间 |

相同幂等键但请求内容不同，必须返回冲突。

## 13.2 模型调用重试

模型调用重试必须由 Application 统一控制。

Provider 只返回错误类型和执行结果。

建议重试规则：

| 错误 | 重试策略 |
|---|---|
| 网络连接失败 | 有限重试 |
| DNS 失败 | 有限重试 |
| 上游 429 | 遵守 Retry-After |
| 上游 500/502/503 | 有限重试 |
| 上游超时 | 根据幂等性判断 |
| 参数错误 | 不重试 |
| 认证失败 | 不重试 |
| 预算不足 | 不重试 |
| 工具调用已产生副作用 | 不允许无条件重试 |

重试必须使用：

- 最大次数限制。
- 指数退避。
- 随机抖动。
- 总请求超时限制。
- Provider 并发限制。

不能让多个模块分别重试导致请求次数失控。

## 13.3 超时层级

```text
HTTP Request Timeout
    └── Application Timeout
          ├── Prompt Optimization Timeout
          ├── Router Timeout
          ├── Provider Timeout
          └── Quality Timeout
```

子任务超时时间必须小于父任务剩余时间。

---

# 14. 限流与并发控制

## 14.1 限流维度

系统至少支持：

| 限流维度 | 示例 |
|---|---|
| Tenant | 每租户 RPM |
| API Key | 每 Key RPM |
| User | 每用户 RPM |
| Provider | 每 Provider 并发数 |
| Model | 每模型并发数 |
| IP | 每 IP 请求频率 |
| Token | 每分钟 Token 上限 |
| Budget | 预算上限 |

## 14.2 限流算法

第一阶段可采用：

- Token Bucket。
- Sliding Window。
- Semaphore 并发控制。

简单 RPM 限制可以使用固定窗口，但需要考虑窗口边界突发问题。

多实例部署时，限流状态必须共享或具备一致性保证，不能只保存在单个进程内。

## 14.3 限流响应

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 5
```

可附带：

```text
X-RateLimit-Limit
X-RateLimit-Remaining
X-RateLimit-Reset
```

实际支持情况应与配置和限流算法保持一致。

---

# 15. 异步任务 API 规范

部分任务可能耗时较长，例如：

- 批量模型健康检查。
- 批量 Provider 测试。
- 大规模 Prompt 优化。
- 历史成本重新核算。
- 数据清理。
- 报表生成。

这些任务不得长期占用同步 HTTP 请求。

## 15.1 异步任务创建

```http
POST /api/v1/tasks
```

请求：

```json
{
  "task_type": "prompt_batch_optimization",
  "payload": {
    "batch_id": "batch_123"
  }
}
```

响应：

```json
{
  "success": true,
  "code": "TASK_ACCEPTED",
  "message": "task accepted",
  "data": {
    "task_id": "task_123",
    "status": "queued"
  },
  "request_id": "req_123456",
  "timestamp": "2026-11-14T10:30:00Z"
}
```

## 15.2 任务查询

```http
GET /api/v1/tasks/{task_id}
```

任务状态：

| 状态 | 说明 |
|---|---|
| queued | 等待执行 |
| running | 正在执行 |
| succeeded | 执行成功 |
| failed | 执行失败 |
| retrying | 等待重试 |
| cancelled | 已取消 |
| dead_letter | 进入死信队列 |

任务执行必须具备：

- 幂等标识。
- 租约。
- 重试次数。
- 执行超时。
- 错误记录。
- 死信处理。
- 可追踪的 Request ID。

具体 Worker 规范以独立任务调度设计文档为准。

---

# 16. 内部服务接口规范

## 16.1 内部调用原则

第一阶段采用 Go 模块接口进行内部调用。

不需要为每个内部模块额外创建 HTTP 服务。

建议结构：

```text
internal/
├── gateway/
├── application/
├── auth/
├── provider/
├── registry/
├── prompt/
├── router/
├── quality/
├── cost/
├── budget/
├── logging/
├── worker/
└── platform/
```

## 16.2 内部接口定义

建议统一使用 Context：

```go
type ChatService interface {
    Complete(
        ctx context.Context,
        req ChatRequest,
    ) (*ChatResponse, error)

    Stream(
        ctx context.Context,
        req ChatRequest,
        writer StreamWriter,
    ) error
}
```

Router：

```go
type Router interface {
    SelectModel(
        ctx context.Context,
        req RouteRequest,
    ) (*RouteDecision, error)
}
```

Provider：

```go
type Provider interface {
    Complete(
        ctx context.Context,
        req ProviderRequest,
    ) (*ProviderResponse, error)

    Stream(
        ctx context.Context,
        req ProviderRequest,
        writer ProviderStreamWriter,
    ) error

    HealthCheck(
        ctx context.Context,
    ) (*HealthResult, error)
}
```

Prompt Engine：

```go
type PromptEngine interface {
    Optimize(
        ctx context.Context,
        req PromptOptimizeRequest,
    ) (*PromptOptimizeResult, error)
}
```

Cost：

```go
type CostService interface {
    Calculate(
        ctx context.Context,
        req CostCalculationRequest,
    ) (*CostCalculationResult, error)
}
```

Budget：

```go
type BudgetService interface {
    Reserve(
        ctx context.Context,
        req BudgetReserveRequest,
    ) (*BudgetReservation, error)

    Commit(
        ctx context.Context,
        reservationID string,
        actualCost Money,
    ) error

    Release(
        ctx context.Context,
        reservationID string,
    ) error
}
```

## 16.3 接口职责约束

| 模块 | 允许 | 禁止 |
|---|---|---|
| Gateway | 接收请求、认证、限流 | 直接调用模型 |
| Application | 业务编排 | 自己实现模型选择算法 |
| Router | 选择模型 | 直接访问 Provider 网络 |
| Provider | 执行模型调用 | 自己决定路由策略 |
| Prompt | 分析和优化 Prompt | 修改系统安全策略 |
| Quality | 输出质量评估 | 直接执行模型升级 |
| Cost | 核算成本 | 修改预算余额 |
| Budget | 预算预留与结算 | 计算 Provider 实际价格 |
| Worker | 执行异步任务 | 绕过业务模块直接修改数据 |

---

# 17. OpenAPI 文档规范

## 17.1 规范要求

所有对外 API 必须维护 OpenAPI 3.1 文档。

建议文件：

```text
api/
├── openapi/
│   ├── openapi.yaml
│   ├── gateway.yaml
│   ├── auth.yaml
│   ├── providers.yaml
│   ├── models.yaml
│   ├── router.yaml
│   ├── prompts.yaml
│   ├── budgets.yaml
│   ├── usage.yaml
│   └── system.yaml
└── schemas/
    ├── common.yaml
    ├── errors.yaml
    ├── pagination.yaml
    └── security.yaml
```

## 17.2 OpenAPI 必须包含

- API 路径。
- HTTP 方法。
- 参数定义。
- 请求体 Schema。
- 响应 Schema。
- 错误响应。
- 认证要求。
- 权限要求。
- 字段说明。
- 示例请求。
- 示例响应。
- 接口版本。
- 是否支持幂等。
- 是否支持分页。

## 17.3 代码生成

可以使用 OpenAPI Generator 或 oapi-codegen 生成基础类型和接口定义。

但必须遵循：

1. 生成代码与业务逻辑分离。
2. 不允许直接修改生成代码。
3. 重新生成后不能覆盖业务实现。
4. 生成结果必须经过编译和测试。
5. OpenAPI 文件是接口契约的重要依据。

建议：

```text
api/generated/
```

存放生成代码。

```text
internal/
```

存放实际业务实现。

---

# 18. API 安全设计

## 18.1 HTTPS

生产环境必须使用 HTTPS。

HTTP 仅允许：

- 本地开发。
- Docker 内部网络。
- 明确隔离的测试环境。

## 18.2 CORS

管理后台 CORS 必须使用明确的来源白名单。

禁止生产环境使用：

```text
Access-Control-Allow-Origin: *
```

并同时允许携带凭证。

## 18.3 CSRF

如果管理后台使用 Cookie 会话：

- 必须实施 CSRF 防护。
- 使用 SameSite Cookie。
- 对状态变更请求校验 CSRF Token 或等效机制。
- 不得仅依赖 CORS 作为 CSRF 防护。

如果使用 Bearer Token，应避免将高权限 Token 存放在容易被脚本读取的位置，并实施合理的 XSS 防护。

## 18.4 SSRF

Provider 配置允许管理员填写 Base URL，必须防止 SSRF。

至少限制：

- localhost。
- 127.0.0.0/8。
- 私有地址段。
- 链路本地地址。
- 云元数据地址。
- 未授权的内部服务地址。
- 非法 URL Scheme。
- DNS 解析后落入禁止访问网段的地址。

对于本地 Ollama 等合法内部 Provider，应通过管理员明确授权的内部网络策略放行，而不是简单禁止全部私有地址。

还必须考虑 DNS Rebinding、重定向跳转和 IPv6 地址。

## 18.5 Prompt Injection

Prompt 优化 API 的输入是不可信数据。

必须满足：

1. 用户 Prompt 不能修改系统优化策略。
2. 工具定义不能被普通文本优化器改写。
3. JSON Schema 默认保护。
4. 系统和开发者消息默认保护。
5. 用户指定保护片段不能被删除。
6. 优化结果必须经过验证。
7. 优化失败回滚原始内容。
8. 原始请求必须可追溯。

## 18.6 敏感信息脱敏

以下内容不得进入普通业务日志：

- API Key 明文。
- Provider Secret。
- 用户密码。
- Cookie。
- Authorization Header。
- 完整认证 Token。
- 数据库连接密码。

Prompt 正文是否记录，必须遵循租户隐私配置和数据保留策略。

---

# 19. API 可观测性规范

每个 API 请求至少记录：

| 字段 | 说明 |
|---|---|
| request_id | 请求 ID |
| trace_id | 追踪 ID |
| tenant_id | 租户 ID |
| user_id | 用户 ID |
| api_key_id | API Key ID |
| endpoint | 接口路径 |
| method | HTTP 方法 |
| status_code | HTTP 状态码 |
| latency_ms | 总耗时 |
| error_code | 错误码 |
| created_at | 请求时间 |

模型调用记录还必须记录：

- requested_model。
- selected_model。
- provider_id。
- prompt_tokens。
- completion_tokens。
- total_tokens。
- usage_source。
- estimated 标识。
- prompt 优化状态。
- Prompt 优化耗时。
- 优化器自身 Token。
- 模型调用成本。
- 本地资源成本。
- 质量评估结果。
- 是否发生模型升级。
- 最终任务状态。

## 19.1 核心监控指标

建议暴露：

```text
modelflow_http_requests_total
modelflow_http_request_duration_seconds
modelflow_gateway_requests_total
modelflow_model_requests_total
modelflow_model_request_duration_seconds
modelflow_provider_errors_total
modelflow_router_decisions_total
modelflow_prompt_optimization_total
modelflow_prompt_optimization_duration_seconds
modelflow_tokens_total
modelflow_cost_total
modelflow_budget_reserved_total
modelflow_budget_committed_total
modelflow_worker_tasks_total
```

指标标签不得包含：

- API Key 明文。
- Prompt 全文。
- 用户隐私内容。
- 高基数 request_id。
- 不受控的用户输入文本。

---

# 20. API 版本管理与兼容策略

## 20.1 版本规范

对外 API 使用路径版本：

```text
/v1
/api/v1
```

出现破坏性变更时，才考虑升级主版本。

非破坏性增加字段原则上不需要升级版本。

## 20.2 兼容规则

允许：

- 增加可选字段。
- 增加新的 API 路径。
- 增加新的错误码。
- 增加不影响既有解析的扩展信息。

谨慎处理：

- 修改字段含义。
- 修改字段类型。
- 修改默认行为。
- 修改认证机制。
- 修改错误状态码。

禁止：

- 删除已有必需字段。
- 将可选字段改为必需字段而不升级版本。
- 静默改变模型路由语义。
- 在不通知的情况下改变 Prompt 优化行为。

## 20.3 弃用策略

计划弃用接口时，建议返回：

```http
Deprecation: true
Sunset: Sat, 30 Jan 2027 00:00:00 GMT
```

同时在文档中提供替代接口和迁移说明。

---

# 21. Go 后端实现规范

## 21.1 推荐目录

```text
modelflow/
├── cmd/
│   ├── server/
│   │   └── main.go
│   └── worker/
│       └── main.go
│
├── api/
│   ├── openapi/
│   └── generated/
│
├── internal/
│   ├── gateway/
│   │   ├── handler/
│   │   ├── middleware/
│   │   ├── router/
│   │   └── response/
│   │
│   ├── management/
│   │   ├── auth/
│   │   ├── user/
│   │   ├── apikey/
│   │   ├── provider/
│   │   ├── model/
│   │   ├── routing/
│   │   ├── prompt/
│   │   ├── budget/
│   │   ├── usage/
│   │   └── audit/
│   │
│   ├── application/
│   ├── provider/
│   ├── registry/
│   ├── router/
│   ├── prompt/
│   ├── quality/
│   ├── cost/
│   ├── budget/
│   ├── logging/
│   ├── worker/
│   └── platform/
│
├── pkg/
│   ├── errors/
│   ├── response/
│   ├── pagination/
│   ├── money/
│   ├── tracing/
│   └── validation/
│
├── migrations/
├── configs/
├── scripts/
├── tests/
└── docs/
```

## 21.2 Handler 示例

```go
type ChatCompletionHandler struct {
    app ChatService
}

func (h *ChatCompletionHandler) Handle(
    c *gin.Context,
) {
    var req ChatCompletionRequest

    if err := c.ShouldBindJSON(&req); err != nil {
        writeOpenAIError(
            c,
            http.StatusBadRequest,
            "invalid_request_error",
            "INVALID_REQUEST",
            "Invalid request body",
        )
        return
    }

    ctx := c.Request.Context()

    result, err := h.app.Complete(ctx, req.ToDomain())
    if err != nil {
        writeOpenAIAppError(c, err)
        return
    }

    c.JSON(http.StatusOK, result.ToOpenAIResponse())
}
```

注意：

- Handler 只负责 HTTP 层。
- 业务编排进入 Application。
- 错误通过统一错误映射处理。
- 不允许在 Handler 中直接访问数据库执行复杂业务。
- 流式请求使用独立处理流程，不得简单套用 JSON 响应。

## 21.3 Middleware 顺序

建议顺序：

```text
Recovery
    ↓
Request ID
    ↓
Trace
    ↓
CORS
    ↓
Body Size Limit
    ↓
Access Log
    ↓
Authentication
    ↓
Tenant Context
    ↓
Authorization
    ↓
Rate Limit
    ↓
Handler
```

实际顺序应根据认证和跨域策略进行调整。

Recovery 必须能够处理流式连接场景，但不能尝试在已经提交响应头后再次写入 JSON 错误。

---

# 22. API 测试规范

## 22.1 单元测试

至少测试：

- 请求参数校验。
- Header 校验。
- JSON Schema。
- 错误映射。
- 分页。
- 排序。
- 过滤。
- 权限检查。
- API Key Hash 验证。
- 幂等处理。
- 超时处理。
- 重试策略。

## 22.2 集成测试

至少测试：

1. API Key 正常调用。
2. 无效 Key 拒绝访问。
3. 已撤销 Key 拒绝访问。
4. 过期 Key 拒绝访问。
5. 不同 Tenant 数据隔离。
6. OpenAI SDK 兼容调用。
7. Ollama Provider 调用。
8. DeepSeek Provider 调用。
9. OpenAI Compatible Provider 调用。
10. AUTO 模型路由。
11. Prompt 优化。
12. 预算不足。
13. 成本结算。
14. SSE 流式输出。
15. 客户端断开取消。
16. Provider 超时。
17. 模型故障切换。
18. 工具调用幂等处理。

## 22.3 契约测试

OpenAPI 文件必须作为契约测试依据。

要求：

- 请求字段与 Schema 一致。
- 响应字段与 Schema 一致。
- HTTP 状态码正确。
- 错误格式一致。
- 认证规则一致。
- 分页格式一致。

## 22.4 OpenAI 兼容性测试

使用常见 OpenAI SDK 验证：

```python
from openai import OpenAI

client = OpenAI(
    api_key="mf_live_xxxxxxxxx",
    base_url="http://localhost:8080/v1"
)

response = client.chat.completions.create(
    model="auto",
    messages=[
        {"role": "user", "content": "Hello"}
    ]
)

print(response.choices[0].message.content)
```

还必须测试：

- stream=True。
- tools。
- tool_choice。
- response_format。
- max_tokens。
- max_completion_tokens。
- 超时。
- 错误响应。
- Usage。
- 客户端取消。

不能只验证 curl 请求成功，就认定 OpenAI SDK 兼容。

---

# 23. 第一阶段 API 开发优先级

## 23.1 P0：必须实现

| 模块 | 接口 |
|---|---|
| Gateway | `/v1/chat/completions` |
| Gateway | `/v1/models` |
| Auth | 登录、退出、当前用户 |
| API Key | 创建、查询、撤销 |
| Provider | 列表、创建、修改、测试 |
| Model | 列表、创建、修改、能力查询 |
| Router | 策略查询、修改、模拟 |
| Prompt | 分析、优化、验证 |
| Budget | 查询、预留、结算 |
| Usage | 汇总、明细 |
| Operations | live、ready |

## 23.2 P1：第一阶段应尽量完成

- Provider 健康检查。
- 模型启用和停用。
- API Key 限额。
- 路由决策记录。
- Prompt 优化历史。
- 请求记录查询。
- 审计日志。
- 成本统计。
- 异步任务查询。
- Prometheus 指标。

## 23.3 P2：后续扩展

- Embeddings。
- Responses API。
- 多模态 API。
- 音频 API。
- 图像生成 API。
- 高级报表。
- 外部 SDK。
- Webhook。
- 批量任务 API。

---

# 24. API 验收标准

## 24.1 功能验收

- [ ] 所有 P0 接口可以正常调用。
- [ ] Gateway 可以接收标准 OpenAI Chat Completions 请求。
- [ ] 支持 `model=auto`。
- [ ] 支持指定模型。
- [ ] 支持非流式调用。
- [ ] 支持 SSE 流式调用。
- [ ] 支持模型列表。
- [ ] 支持 API Key 认证。
- [ ] 支持多租户隔离。
- [ ] 支持 Provider 管理。
- [ ] 支持 Model Registry 管理。
- [ ] 支持 Router 策略管理。
- [ ] 支持 Prompt 优化管理。
- [ ] 支持 Usage 和 Cost 查询。
- [ ] 支持 Budget 管理。
- [ ] 支持健康检查。

## 24.2 安全验收

- [ ] API Key 只存储 Hash。
- [ ] Provider Secret 不返回明文。
- [ ] 不同 Tenant 数据隔离。
- [ ] 所有管理接口执行权限校验。
- [ ] CORS 正确配置。
- [ ] 管理 Cookie 会话具备 CSRF 防护。
- [ ] Provider URL 具备 SSRF 防护。
- [ ] 请求体具有大小限制。
- [ ] 敏感信息不写入普通日志。
- [ ] Prompt Injection 不得改变系统优化规则。

## 24.3 兼容性验收

- [ ] OpenAI Python SDK 可以调用。
- [ ] OpenAI 标准请求字段得到正确处理。
- [ ] 不支持字段返回明确错误。
- [ ] SSE 格式符合协议。
- [ ] SSE 正常结束包含 `[DONE]`。
- [ ] Usage 数据来源明确。
- [ ] 模型名称映射正常。
- [ ] 工具调用格式正确。
- [ ] JSON Mode 按模型能力工作。

## 24.4 稳定性验收

- [ ] Provider 超时能够正确返回。
- [ ] 上游错误能够分类。
- [ ] 重试次数受控。
- [ ] 流式输出后不发生无条件跨模型拼接。
- [ ] 客户端断开能够取消模型请求。
- [ ] 预算预留和结算幂等。
- [ ] 成本记录与请求记录能够关联。
- [ ] 每个请求具备 Request ID。
- [ ] 所有核心 API 具备自动化测试。

---

# 25. AI 编程工具执行要求

AI 编程工具必须严格遵循以下规则：

1. 先阅读项目总体架构、模块边界和数据库设计文档。
2. 不得自行修改 API 路径命名规范。
3. 不得自行创建与现有模块职责冲突的业务逻辑。
4. 不得将 Provider 调用逻辑写入 Gateway Handler。
5. 不得将路由决策写入 Provider Adapter。
6. 不得在 API 响应中返回密钥明文。
7. 不得将金额使用 float32 或 float64 进行账务计算。
8. 不得将客户端 tenant_id 作为真实租户身份。
9. 不得将内部错误堆栈返回客户端。
10. 不得将不支持的 OpenAI 字段伪装成已支持。
11. 不得在 SSE 已输出内容后无条件切换模型。
12. 不得无条件重试存在副作用的工具调用。
13. 所有接口必须提供请求和响应结构。
14. 所有接口必须提供错误码。
15. 所有接口必须提供单元测试。
16. 对外 API 必须维护 OpenAPI 文档。
17. 每完成一个模块，必须执行编译、测试和契约校验。
18. 发现现有架构与本文档冲突时，先报告冲突，不得擅自重构其他模块。

## 25.1 开发完成定义

一个 API 模块只有同时满足以下条件才算完成：

- API 路径和方法符合设计。
- 请求结构完整。
- 响应结构完整。
- 错误处理完整。
- 认证授权完整。
- 数据库操作符合模块边界。
- 日志和 Request ID 完整。
- OpenAPI 文档完整。
- 单元测试通过。
- 集成测试通过。
- 安全检查通过。
- 前端能够正常接入。

---

# 26. 后续详细设计文档

本文件是 API 总体规范，后续需要拆分为独立文档。

| 编号 | 文档名称 | 主要内容 | 优先级 |
|---|---|---|---|
| MF-03-002 | OpenAI兼容API详细设计说明书 | Chat Completions、Models、SSE、Tools、Usage | P0 |
| MF-03-003 | 管理后台API详细设计说明书 | Auth、Users、API Keys、Providers、Models | P0 |
| MF-03-004 | Provider管理API与配置接口设计说明书 | Provider CRUD、凭证、测试和健康检查 | P0 |
| MF-03-005 | Router管理API与路由决策接口设计说明书 | 路由策略、模拟、决策记录 | P0 |
| MF-03-006 | Prompt Engine管理API详细设计说明书 | 分析、优化、验证、历史和回滚 | P0 |
| MF-03-007 | Cost、Usage与Budget API详细设计说明书 | Token、价格、账单、预算 | P0 |
| MF-03-008 | 统一错误码与异常响应规范 | 错误码、状态映射、重试标识 | P0 |
| MF-03-009 | API认证、权限与安全接口设计说明书 | API Key、会话、RBAC、多租户 | P0 |
| MF-03-010 | API限流、幂等、分页与请求上下文规范 | 限流、幂等、分页、Trace | P1 |
| MF-03-011 | OpenAPI规范与SDK生成实施说明书 | OpenAPI、代码生成、契约测试 | P1 |

---

# 27. 最终设计结论

ModelFlow AI 的 API 设计采用：

1. `/v1` 作为 OpenAI Compatible API 入口。
2. `/api/v1` 作为管理后台 API 入口。
3. `/health` 和 `/metrics` 作为运维入口。
4. Go 内部模块接口作为第一阶段内部通信方式。
5. OpenAPI 3.1 作为外部 API 契约标准。
6. API Key 作为外部模型调用认证方式。
7. 安全会话或短期 JWT 作为管理后台认证方式。
8. Request ID、Trace ID 贯穿请求全生命周期。
9. Application 统一编排模型调用业务流程。
10. Router 负责模型选择，Provider 负责模型执行。
11. Prompt Engine 负责优化，Cost 负责核算，Budget 负责预算控制。
12. OpenAI 兼容性必须通过真实 SDK 测试验证。

**本设计文档作为 ModelFlow AI 第一阶段 API 开发的总体基线。后续详细接口设计、Go 后端实现、Vue 前端调用和 AI 编程任务必须以本文件为依据。**

