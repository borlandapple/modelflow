# MF-03-003 管理后台 API 详细设计说明书

**项目名称：** ModelFlow AI  
**文档编号：** MF-03-003  
**文档名称：** 管理后台 API 详细设计说明书  
**版本：** V1.0  
**文档状态：** 开发基线  
**适用阶段：** 第一阶段 MVP  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL  
**接口风格：** RESTful API + JSON  
**API 基础路径：** `/api/v1`

> **实现状态说明（2026-11-26 校准）**：本文为 V1.0 设计基线，含若干**未实现的规划端点**，请勿按本文直接对接。以 `cmd/api/main.go` 与各 `internal/*/module.go` 的 `mux.Handle` 注册为唯一事实源。
>
> **以下规划端点当前不存在**，调用会返回 404：`/api/v1/dashboard/overview`、`/api/v1/tasks`（及 `/tasks/{id}/retry|cancel`）、`/api/v1/system/info`、`/api/v1/admin/*` 前缀的全部路径。
>
> 当前真实存在的管理端点（节选）：`/api/v1/dashboard`（GET）、`/api/v1/config/public`（GET）、`/api/v1/providers`、`/api/v1/models`（含 `/{id}/capabilities`、`/batch-delete`、`/{id}/restore`、`/sync`、`/{id}/prices`）、`/api/v1/routing/*`（strategies/versions/decisions/privacy）、`/api/v1/prompts/*`、`/api/v1/quality/*`（results/profiles）、`/api/v1/sandbox/jobs`、`/api/v1/usage`、`/api/v1/costs`、`/api/v1/budget`、`/api/v1/audit/*`、`/api/v1/users|roles|api-keys|tenants`。
>
> 所有管理端点统一挂在 `/api/v1/` 下（**无 `/admin` 中间段**），鉴权走 HttpOnly Cookie 或 `Authorization: Bearer`。

---

# 1. 文档概述

## 1.1 编写目的

本文档定义 ModelFlow AI 管理后台 REST API 的接口规范、业务行为、权限要求、数据结构、异常处理和开发验收标准。

管理后台 API 是前端管理界面与后端业务服务之间的接口层，负责管理 ModelFlow AI 的运行配置和业务资源。

本规范是以下工作的直接依据：

1. Go 后端管理 API 开发。
2. Vue 3 + TypeScript 前端页面开发。
3. 前后端接口联调。
4. API 自动化测试。
5. AI 编程工具模块化开发。
6. 后续 API 版本迭代和兼容性维护。

## 1.2 产品架构定位

ModelFlow AI 对外提供两套 API：

| API 类型 | 基础路径 | 主要用途 | 调用对象 |
|---|---|---|---|
| OpenAI 兼容 API | `/v1` | AI 模型调用 | 外部应用 |
| 管理后台 API | `/api/v1` | 系统配置与管理 | 管理后台、管理工具 |

两套 API 必须使用不同的认证体系。

OpenAI 兼容 API 使用 ModelFlow API Key。

管理后台 API 使用管理员用户身份认证和 RBAC 权限控制。

管理后台 API 不直接承担模型调用编排工作。涉及模型调用、Prompt 优化、路由选择和预算结算的操作，应调用对应 Application Service，由 Application 负责业务编排。

## 1.3 设计原则

| 原则 | 具体要求 |
|---|---|
| 接口统一 | URL、请求、响应、错误格式统一 |
| 前后端解耦 | 前端不依赖数据库表结构 |
| 权限优先 | 所有管理操作必须执行后端权限校验 |
| 租户隔离 | 不信任客户端提交的 tenant_id |
| 数据安全 | 密钥、密码、原始 Prompt 等敏感信息必须保护 |
| 操作可追溯 | 重要操作必须产生审计记录 |
| 配置可恢复 | 关键配置支持版本控制和回滚 |
| 业务分层 | Handler 不直接操作数据库 |
| 并发安全 | 配置更新必须防止并发覆盖 |
| 可扩展 | 为多租户、分布式部署和企业权限体系预留空间 |

## 1.4 第一阶段开发范围

第一阶段必须实现：

- 登录、退出、Token 刷新。
- 当前用户和权限信息。
- Dashboard 概览。
- Provider 管理。
- Model Registry 管理。
- API Key 管理。
- Prompt 优化策略管理。
- Router 路由策略管理。
- 模型价格管理。
- 预算管理。
- Usage 使用记录查询。
- 请求详情和执行链路查询。
- 系统状态和基础配置。
- Worker 任务查询。
- 审计日志查询。

第一阶段可以简化：

- 多租户组织树。
- SSO、LDAP、OAuth 企业登录。
- 复杂审批流程。
- 自定义 RBAC 权限编辑器。
- 多管理员协同编辑。
- 集群级管理。
- 高级告警策略管理。

简化不代表可以破坏数据模型和接口扩展能力。

## 1.5 相关文档

| 文档编号 | 文档名称 | 关联内容 |
|---|---|---|
| MF-01-001 | 系统总体架构设计说明书 | 系统整体架构 |
| MF-01-002 | 模块边界与职责设计说明书 | 模块职责和依赖 |
| MF-01-003 | 核心业务流程与时序设计说明书 | 业务流程和时序 |
| MF-02-001 | 数据库总体设计说明书 | 数据库总体结构 |
| MF-02-002 | 核心业务表结构详细设计说明书 | 核心业务数据 |
| MF-02-003 | 数据库索引约束与数据完整性设计说明书 | 数据完整性 |
| MF-02-004 | 数据库迁移初始化与数据保留设计说明书 | 数据迁移和保留 |
| MF-03-001 | 统一 API 接口总体设计说明书 | API 通用规范 |
| MF-03-002 | OpenAI 兼容 API 详细设计说明书 | 外部模型调用接口 |

---

# 2. API 总体规范

## 2.1 基础路径

所有管理后台接口统一使用：

`/api/v1`

示例：

```text
GET    /api/v1/dashboard/overview
GET    /api/v1/providers
POST   /api/v1/providers
GET    /api/v1/models
POST   /api/v1/api-keys
GET    /api/v1/usage/summary
```

管理端 API 不得混入 OpenAI 兼容 API 路径。

## 2.2 HTTP 方法约定

| HTTP 方法 | 用途 | 说明 |
|---|---|---|
| GET | 查询资源 | 不允许产生业务修改 |
| POST | 创建资源、执行操作 | 用于创建和动作型操作 |
| PUT | 完整更新资源 | 提交完整配置 |
| PATCH | 局部更新资源 | 修改指定字段 |
| DELETE | 删除资源 | 必须检查关联关系 |

动作型接口允许使用明确的子路径：

```text
POST /providers/{id}/test
POST /providers/{id}/enable
POST /providers/{id}/disable

POST /models/{id}/enable
POST /models/{id}/disable

POST /api-keys/{id}/revoke
POST /api-keys/{id}/rotate

POST /tasks/{id}/retry
POST /tasks/{id}/cancel
```

禁止使用 GET 请求执行任何状态变更。

## 2.3 请求头规范

管理 API 请求默认需要：

```http
Authorization: Bearer <ADMIN_ACCESS_TOKEN>
Content-Type: application/json
Accept: application/json
X-Request-ID: optional-client-request-id
```

支持：

| Header | 说明 |
|---|---|
| Authorization | 管理员访问 Token |
| Content-Type | JSON 请求类型 |
| Accept | 响应格式 |
| X-Request-ID | 客户端请求追踪标识 |
| Idempotency-Key | 幂等操作标识 |
| If-Match | 资源版本控制 |

客户端提供的 Request ID 必须经过长度和字符集校验，内部仍应生成独立的唯一请求标识。

## 2.4 统一成功响应

所有管理接口统一使用：

```json
{
  "code": "OK",
  "message": "success",
  "data": {},
  "request_id": "req_01JABCDEF123",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

字段定义：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| code | string | 是 | 业务状态码 |
| message | string | 是 | 结果描述 |
| data | object/array/null | 是 | 业务数据 |
| request_id | string | 是 | 内部请求 ID |
| timestamp | string | 是 | UTC 时间 |

创建资源时使用 HTTP 201。

异步操作已接受但尚未完成时使用 HTTP 202，并在 `data` 中返回任务 ID。

## 2.5 统一列表响应

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 0,
      "total_pages": 0
    }
  },
  "request_id": "req_001",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

分页字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| page | integer | 当前页 |
| page_size | integer | 每页数量 |
| total | integer | 总记录数 |
| total_pages | integer | 总页数 |

## 2.6 统一错误响应

```json
{
  "code": "PROVIDER_NOT_FOUND",
  "message": "Provider 不存在",
  "data": {
    "resource_id": "prv_001"
  },
  "request_id": "req_002",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

字段校验错误：

```json
{
  "code": "VALIDATION_ERROR",
  "message": "请求参数校验失败",
  "data": {
    "fields": [
      {
        "field": "base_url",
        "reason": "invalid_url"
      }
    ]
  },
  "request_id": "req_003",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

错误响应不得包含：

- SQL 语句。
- Go 堆栈。
- 数据库连接字符串。
- API Key 明文。
- Provider Secret。
- 内部密钥。
- 未授权的原始模型请求和响应。

## 2.7 HTTP 状态码规范

| HTTP 状态码 | 业务含义 |
|---|---|
| 200 | 查询或修改成功 |
| 201 | 创建成功 |
| 202 | 异步操作已接受 |
| 204 | 删除成功，无响应正文 |
| 400 | 请求格式错误 |
| 401 | 未认证或 Token 无效 |
| 403 | 权限不足 |
| 404 | 资源不存在 |
| 409 | 资源冲突或版本冲突 |
| 413 | 请求体过大 |
| 422 | 参数语义错误 |
| 429 | 请求频率超限 |
| 500 | 内部错误 |
| 502 | 上游服务错误 |
| 503 | 服务不可用 |
| 504 | 上游调用超时 |

## 2.8 数据类型约定

- ID：使用字符串。
- 时间：使用 ISO 8601。
- 数据库时间：统一 UTC。
- 金额：使用十进制字符串。
- Token 数量：使用整数。
- 比例：使用 0 到 1 的数值。
- 状态：使用固定枚举。
- 扩展字段：使用受限 JSON Object。

金额不得使用 JavaScript 或 Go 浮点数直接进行财务结算。

---

# 3. API 模块与接口总表

## 3.1 认证模块

| 方法 | 路径 | 说明 | 权限 |
|---|---|---|---|
| POST | `/auth/login` | 登录 | 公开 |
| POST | `/auth/logout` | 退出 | 登录 |
| POST | `/auth/refresh` | 刷新 Token | Refresh Token |
| GET | `/auth/me` | 当前用户 | 登录 |
| PUT | `/auth/password` | 修改密码 | 登录 |
| GET | `/auth/sessions` | 会话列表 | 登录 |
| DELETE | `/auth/sessions/{id}` | 撤销会话 | 登录 |

## 3.2 Dashboard 模块

| 方法 | 路径 | 说明 | 权限 |
|---|---|---|---|
| GET | `/dashboard/overview` | 概览 | dashboard.read |
| GET | `/dashboard/usage-trend` | 使用量趋势 | dashboard.read |
| GET | `/dashboard/cost-trend` | 成本趋势 | dashboard.read |
| GET | `/dashboard/model-distribution` | 模型分布 | dashboard.read |
| GET | `/dashboard/provider-status` | Provider 状态 | dashboard.read |
| GET | `/dashboard/recent-requests` | 最近请求 | dashboard.read |
| GET | `/dashboard/system-status` | 系统状态 | system.read |

## 3.3 Provider 模块

| 方法 | 路径 | 说明 | 权限 |
|---|---|---|---|
| GET | `/providers` | Provider 列表 | provider.read |
| POST | `/providers` | 创建 Provider | provider.write |
| GET | `/providers/{id}` | Provider 详情 | provider.read |
| PUT | `/providers/{id}` | 更新 Provider | provider.write |
| DELETE | `/providers/{id}` | 删除 Provider | provider.delete |
| POST | `/providers/{id}/test` | 连接测试 | provider.test |
| POST | `/providers/{id}/enable` | 启用 | provider.write |
| POST | `/providers/{id}/disable` | 禁用 | provider.write |
| GET | `/providers/{id}/health` | 健康状态 | provider.read |
| GET | `/providers/{id}/models` | 关联模型 | provider.read |

## 3.4 Model Registry 模块

| 方法 | 路径 | 说明 | 权限 |
|---|---|---|---|
| GET | `/models` | 模型列表 | model.read |
| POST | `/models` | 注册模型 | model.write |
| GET | `/models/{id}` | 模型详情 | model.read |
| PUT | `/models/{id}` | 更新模型 | model.write |
| DELETE | `/models/{id}` | 删除模型 | model.delete |
| POST | `/models/{id}/enable` | 启用 | model.write |
| POST | `/models/{id}/disable` | 禁用 | model.write |
| POST | `/models/{id}/test` | 模型测试 | model.test |
| GET | `/models/{id}/capabilities` | 查询能力 | model.read |
| PUT | `/models/{id}/capabilities` | 更新能力 | model.write |

## 3.5 其他模块

| 模块 | 基础路径 | 主要操作 |
|---|---|---|
| Tenant | `/tenants` | 租户管理 |
| User | `/users` | 用户管理 |
| Role | `/roles` | 角色管理 |
| Permission | `/permissions` | 权限查询 |
| API Key | `/api-keys` | 调用密钥管理 |
| Prompt | `/prompt` | 优化策略管理 |
| Router | `/router` | 路由策略管理 |
| Pricing | `/pricing` | 模型价格管理 |
| Budget | `/budgets` | 预算管理 |
| Usage | `/usage` | 使用统计 |
| Request | `/requests` | 请求记录 |
| Analytics | `/analytics` | 成本收益分析 |
| System | `/system` | 系统管理 |
| Task | `/tasks` | 异步任务管理 |
| Worker | `/workers` | Worker 状态 |
| Audit | `/audit` | 审计日志 |
| Alert | `/alerts` | 告警规则与事件（实际路径，见下方实现现状） |

> **实现现状（2026-12-01）**：上表多为第一阶段设计基线，实际路由以各 `internal/*/module.go` 为准。以下两组端点已落地但在设计稿中缺登记：
>
> **告警中心**（`internal/alert/module.go`）：
>
> | Method | Path | 说明 | 权限 |
> |---|---|---|---|
> | GET | `/api/v1/alerts/rules` | 规则列表 | alert:read |
> | POST | `/api/v1/alerts/rules` | 新建或更新规则 | alert:write |
> | DELETE | `/api/v1/alerts/rules/{id}` | 删除规则 | alert:write |
> | GET | `/api/v1/alerts/events` | 事件列表 | alert:read |
> | POST | `/api/v1/alerts/evaluate` | 立即评估并写入事件 | alert:write |
>
> **Worker 独立指标端点**（`cmd/worker/metrics.go`，非 `/api/v1`）：监听 `MOMELFLOW_WORKER_METRICS_ADDR`（默认 `:9091`），提供 `GET /metrics` 与 `GET /health`；与 API 共用 `MOMELFLOW_METRICS_ENABLED` / `MOMELFLOW_METRICS_TOKEN` 开关与 Bearer 鉴权，地址留空则禁用。Prometheus target 为 `worker:9091`。

---

# 4. 认证与用户会话 API

## 4.1 登录

`POST /api/v1/auth/login`

请求：

```json
{
  "username": "admin",
  "password": "your-password"
}
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "access_token": "access-token",
    "refresh_token": "refresh-token",
    "token_type": "Bearer",
    "expires_in": 900,
    "refresh_expires_in": 604800,
    "user": {
      "id": "usr_001",
      "username": "admin",
      "display_name": "Administrator",
      "roles": ["admin"]
    }
  },
  "request_id": "req_001",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

业务要求：

1. 用户密码使用 Argon2id 或经过安全评估的密码哈希方案。
2. 登录失败统一返回认证失败，避免暴露用户是否存在。
3. 登录失败必须限流。
4. 登录成功和失败均记录审计事件。
5. Token 不得写入普通日志。
6. Refresh Token 必须支持轮换和撤销。
7. 禁止签发永久有效的管理 Token。
8. 管理员账号初始化不得使用固定默认密码。

建议默认：

| Token | 有效期 |
|---|---|
| Access Token | 15 分钟 |
| Refresh Token | 7 天 |

有效期必须可配置，但不允许普通业务配置无限延长。

## 4.2 退出登录

`POST /api/v1/auth/logout`

请求：

```json
{
  "all_sessions": false
}
```

规则：

- `false`：撤销当前会话。
- `true`：撤销当前用户所有会话。
- 已撤销 Refresh Token 不得再次刷新。
- 如果系统要求 Access Token 立即失效，应使用会话版本或撤销机制，而不是仅依赖 Token 自然过期。

## 4.3 刷新 Token

`POST /api/v1/auth/refresh`

请求：

```json
{
  "refresh_token": "refresh-token"
}
```

成功响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "access_token": "new-access-token",
    "refresh_token": "new-refresh-token",
    "token_type": "Bearer",
    "expires_in": 900
  },
  "request_id": "req_002",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

要求：

- Refresh Token 使用后必须轮换。
- 旧 Token 不得重复使用。
- 检测到 Token 重放时按安全策略撤销对应会话。
- Token 更新必须具备事务一致性。

## 4.4 获取当前用户

`GET /api/v1/auth/me`

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "id": "usr_001",
    "username": "admin",
    "display_name": "管理员",
    "status": "active",
    "roles": [
      {
        "id": "role_admin",
        "name": "admin",
        "display_name": "管理员"
      }
    ],
    "permissions": [
      "dashboard.read",
      "provider.read",
      "provider.write",
      "model.read",
      "model.write",
      "apikey.read",
      "apikey.write"
    ]
  },
  "request_id": "req_003",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

前端可根据权限隐藏菜单和操作按钮，但后端必须再次执行权限校验。

## 4.5 修改密码

`PUT /api/v1/auth/password`

请求：

```json
{
  "old_password": "old-password",
  "new_password": "new-password"
}
```

规则：

- 必须验证旧密码。
- 新密码必须满足密码安全策略。
- 密码修改成功后撤销其他会话。
- 记录审计事件。
- 不得在日志中记录密码内容。

## 4.6 会话管理

`GET /api/v1/auth/sessions`

返回当前用户会话列表：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [
      {
        "id": "ses_001",
        "ip": "192.0.2.10",
        "user_agent": "Chrome",
        "created_at": "2026-11-14T08:00:00Z",
        "last_seen_at": "2026-11-14T09:00:00Z",
        "current": true
      }
    ]
  },
  "request_id": "req_004",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

用户只能撤销自己拥有的会话，管理员可以根据权限管理其他用户会话。

---

# 5. Dashboard API

## 5.1 接口列表

```text
GET /dashboard/overview
GET /dashboard/usage-trend
GET /dashboard/cost-trend
GET /dashboard/model-distribution
GET /dashboard/provider-status
GET /dashboard/recent-requests
GET /dashboard/system-status
```

## 5.2 总体概览

`GET /api/v1/dashboard/overview`

参数：

| 参数 | 类型 | 说明 |
|---|---|---|
| start_time | datetime | 统计开始时间 |
| end_time | datetime | 统计结束时间 |
| timezone | string | 展示时区 |
| tenant_id | string | 具备权限时按租户筛选 |

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "period": {
      "start_time": "2026-11-14T00:00:00Z",
      "end_time": "2026-11-14T09:00:00Z"
    },
    "requests": {
      "total": 1200,
      "success": 1160,
      "failed": 40,
      "success_rate": 0.9667
    },
    "tokens": {
      "input_tokens": 1200000,
      "output_tokens": 450000,
      "total_tokens": 1650000
    },
    "cost": {
      "total": "12.450000",
      "currency": "USD",
      "cloud_cost": "11.800000",
      "local_resource_cost": "0.650000"
    },
    "optimization": {
      "optimized_requests": 850,
      "optimization_success_rate": 0.98,
      "estimated_token_reduction": 0.32
    },
    "models": {
      "active": 8,
      "total": 12
    },
    "providers": {
      "healthy": 4,
      "unhealthy": 1,
      "disabled": 0
    }
  },
  "request_id": "req_100",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

统计口径：

- 请求总量应基于统一 Request 记录。
- 成功率必须定义终态范围。
- 优化成功率只统计实际进入优化流程的请求。
- Token 节省率必须使用可比较的原始与优化后数据。
- 优化器自身 Token 和费用必须计入总成本。
- 本地模型资源成本不能默认按零计算。
- 估算成本与 Provider 实际报告成本必须区分。

## 5.3 使用量趋势

`GET /api/v1/dashboard/usage-trend`

参数：

```text
start_time
end_time
interval=hour|day
model_id
provider_id
tenant_id
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "interval": "hour",
    "items": [
      {
        "time": "2026-11-14T08:00:00Z",
        "requests": 100,
        "input_tokens": 50000,
        "output_tokens": 18000
      }
    ]
  },
  "request_id": "req_101",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 5.4 成本趋势

`GET /api/v1/dashboard/cost-trend`

参数与使用量趋势相同。

响应字段：

```text
time
total_cost
provider_cost
optimizer_cost
local_resource_cost
currency
```

不同币种必须分开统计，未经汇率换算不得直接相加。

## 5.5 模型分布

`GET /api/v1/dashboard/model-distribution`

统计字段：

- 模型调用次数。
- 输入 Token。
- 输出 Token。
- 总 Token。
- 实际费用。
- 平均延迟。
- 成功率。
- AUTO 路由选中次数。
- 故障转移次数。

## 5.6 Provider 状态

`GET /api/v1/dashboard/provider-status`

返回：

- Provider ID。
- Provider 名称。
- 类型。
- 启用状态。
- 健康状态。
- 最近检查时间。
- 最近错误时间。
- 已注册模型数量。

不得返回完整凭证和内部敏感配置。

---

# 6. Tenant 管理 API

## 6.1 接口列表

```text
GET    /tenants
POST   /tenants
GET    /tenants/{id}
PUT    /tenants/{id}
PATCH  /tenants/{id}/status
GET    /tenants/{id}/usage
```

第一阶段允许默认只有一个 Tenant，但接口设计应支持多个 Tenant。

## 6.2 创建 Tenant

`POST /api/v1/tenants`

请求：

```json
{
  "name": "default",
  "display_name": "默认租户",
  "description": "Default tenant",
  "timezone": "UTC",
  "currency": "USD"
}
```

校验规则：

- name 必填。
- name 唯一。
- name 仅允许规定的字符集。
- currency 必须是系统支持的币种。
- Tenant ID 由服务端生成。
- Tenant 创建必须写入审计日志。

## 6.3 修改 Tenant

`PUT /api/v1/tenants/{id}`

允许修改：

- display_name。
- description。
- timezone。
- currency。

不允许通过普通更新接口修改 Tenant ID。

## 6.4 Tenant 状态

`PATCH /api/v1/tenants/{id}/status`

请求：

```json
{
  "status": "disabled",
  "reason": "administrative_action"
}
```

状态：

```text
active
disabled
suspended
```

禁用 Tenant 后：

- 禁止创建新的业务调用。
- 该 Tenant 下 API Key 按策略停止新请求。
- 历史 Usage 保留。
- 历史预算交易保留。
- 已开始的请求根据请求取消策略处理。

---

# 7. 用户、角色和权限 API

## 7.1 接口列表

```text
GET    /users
POST   /users
GET    /users/{id}
PUT    /users/{id}
PATCH  /users/{id}/status
POST   /users/{id}/reset-password

GET    /roles
POST   /roles
GET    /roles/{id}
PUT    /roles/{id}
PUT    /roles/{id}/permissions

GET    /permissions
```

## 7.2 创建用户

`POST /api/v1/users`

请求：

```json
{
  "username": "operator",
  "display_name": "运维人员",
  "password": "initial-password",
  "role_ids": [
    "role_operator"
  ]
}
```

要求：

- 用户名唯一。
- 密码满足安全策略。
- 角色 ID 必须存在。
- 创建人必须具有用户创建权限。
- 不允许通过客户端直接设置超级管理员标记。
- 密码不得返回。
- 创建操作必须记录审计。

## 7.3 用户状态

```text
active
disabled
locked
```

说明：

- active：正常。
- disabled：管理员禁用。
- locked：安全策略锁定。

被禁用或锁定的用户不能创建有效会话。

## 7.4 角色模型

第一阶段建议内置角色：

| 角色 | 说明 |
|---|---|
| admin | 系统管理员 |
| operator | 运维人员 |
| analyst | 数据分析人员 |
| viewer | 只读用户 |

第一阶段可采用固定角色集合加权限配置，不强制开发完整的可视化权限编辑器。

## 7.5 权限命名

统一使用：

`resource.action`

例如：

```text
dashboard.read

provider.read
provider.write
provider.delete
provider.test

model.read
model.write
model.delete
model.test

apikey.read
apikey.write
apikey.revoke

prompt.read
prompt.write

router.read
router.write

pricing.read
pricing.write

budget.read
budget.write

usage.read
request.read
request.trace

system.read
system.write

task.read
task.retry
task.cancel

audit.read

user.read
user.write

role.read
role.write
```

## 7.6 权限矩阵

| 功能 | admin | operator | analyst | viewer |
|---|---|---|---|---|
| Dashboard | 读 | 读 | 读 | 读 |
| Provider | 读写 | 读写 | 只读 | 只读 |
| Model | 读写 | 读写 | 只读 | 只读 |
| API Key | 读写 | 按授权 | 只读 | 只读 |
| Prompt | 读写 | 读写 | 只读 | 只读 |
| Router | 读写 | 读写 | 只读 | 只读 |
| Pricing | 读写 | 按授权 | 只读 | 只读 |
| Budget | 读写 | 按授权 | 只读 | 只读 |
| Usage | 读 | 读 | 读 | 读 |
| System | 读写 | 只读 | 无 | 无 |
| Task | 读写 | 读写 | 只读 | 无 |
| Audit | 读 | 按授权 | 按授权 | 无 |
| User | 读写 | 无 | 无 | 无 |
| Role | 读写 | 无 | 无 | 无 |

最终权限以实际 RBAC 权限集合为准。

## 7.7 防止权限提升

必须满足：

1. 普通用户不能给自己增加权限。
2. 非管理员不能修改管理员角色。
3. 用户不能通过修改请求中的 role_id 获得未授权角色。
4. 角色权限修改需要管理员授权。
5. 禁止删除系统内置角色。
6. 最后一个有效管理员不能被普通操作禁用。
7. 角色变更必须撤销或刷新相关权限缓存。

---

# 8. Provider 管理 API

## 8.1 接口列表

```text
GET    /providers
POST   /providers
GET    /providers/{id}
PUT    /providers/{id}
DELETE /providers/{id}

POST   /providers/{id}/test
POST   /providers/{id}/enable
POST   /providers/{id}/disable

GET    /providers/{id}/health
GET    /providers/{id}/models
```

## 8.2 Provider 类型

当前支持：

```text
ollama
openai_compatible
deepseek
openai
volc_agent_plan
volc_coding_plan
aliyun_token_plan
aliyun_coding_plan
aliyun_payg
glm_payg
glm_coding_plan
kimi_payg
kimi_coding_plan
minimax_payg
minimax_m_plan
baidu_payg
baidu_token_plan
hunyuan_payg
hunyuan_token_plan
anthropic_payg
volc_payg
siliconflow_payg
gemini_payg
xai_payg
openrouter_payg
xiaomi_mimo_payg
```

订阅套餐与按量付费类型（`volc_agent_plan` / `volc_coding_plan` / `aliyun_token_plan` / `aliyun_coding_plan` / `aliyun_payg` / `glm_payg` / `glm_coding_plan` / `kimi_payg` / `kimi_coding_plan` / `minimax_payg` / `minimax_m_plan` / `baidu_payg` / `baidu_token_plan` / `hunyuan_payg` / `hunyuan_token_plan` / `anthropic_payg` / `volc_payg` / `siliconflow_payg` / `gemini_payg` / `xai_payg` / `openrouter_payg` / `xiaomi_mimo_payg`）在 `base_url` 留空时自动带出默认端点：

```text
volc_agent_plan     https://ark.cn-beijing.volces.com/api/plan/v3
volc_coding_plan    https://ark.cn-beijing.volces.com/api/coding/v3
aliyun_token_plan   https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1
aliyun_coding_plan  https://coding.dashscope.aliyuncs.com/v1
aliyun_payg         https://dashscope.aliyuncs.com/compatible-mode/v1  (华北2/北京)
glm_payg            https://open.bigmodel.cn/api/paas/v4
glm_coding_plan     https://open.bigmodel.cn/api/coding/paas/v4
kimi_payg           https://api.moonshot.cn/v1
kimi_coding_plan    https://api.kimi.com/coding/v1
minimax_payg        https://api.minimax.cn/v1
minimax_m_plan      https://api.minimax.cn/v1   (主机同按量，Key 计费身份不同)
baidu_payg          https://qianfan.baidubce.com/v2
baidu_token_plan    https://qianfan.baidubce.com/v2/tokenplan/team  (企业版；个人版/福利包手填 /v2)
hunyuan_payg        https://tokenhub.tencentmaas.com/v1  (广州；新加坡手填 tokenhub-intl.tencentmaas.com/v1)
hunyuan_token_plan  https://tokenhub.tencentmaas.com/plan/v3
anthropic_payg      https://api.anthropic.com/v1  (Anthropic 原生 Messages 协议，非 OpenAI 兼容)
volc_payg           https://ark.cn-beijing.volces.com/api/v3  (按量 Key，与套餐 Key 不通用)
siliconflow_payg    https://api.siliconflow.cn/v1
gemini_payg         https://generativelanguage.googleapis.com/v1beta/openai  (OpenAI 兼容端点)
xai_payg            https://api.x.ai/v1
openrouter_payg     https://openrouter.ai/api/v1
xiaomi_mimo_payg    https://api.xiaomimimo.com/v1  (Token Plan 手填 token-plan-cn.xiaomimimo.com/v1 + tp-/ttp- Key)
```

套餐类型必须使用套餐专属 API Key，不能与按量 Key 混用；百炼 Token Plan / Coding Plan / 按量付费三者、GLM Coding Plan 与标准 API、Kimi Code 会员与开放平台、MiniMax M Plan 与按量、千帆 Token Plan 与按量、腾讯混元 Token Plan 与按量的 Key 与端点均互不通用（MiniMax 两者主机相同但 Key 计费身份不同；腾讯通用 / Hy Token Plan 共用 `sk-tp-` Key）。模型 ID 由控制台给出（多数套餐网关无 `/models` 接口，ModelFlow 用内置目录同步 + 极小 chat 探测鉴权），需同步到 `model_registry` 后才能参与路由。详见 `docs/04-provider/10` / `11` / `12` / `13` / `14` / `15` / `16` / `17` / `18` / `19` / `20` / `21` / `22` 十三份接入规范。新增的 6 类按量付费（`volc_payg` / `siliconflow_payg` / `gemini_payg` / `xai_payg` / `openrouter_payg` / `xiaomi_mimo_payg`）共用轻量适配器 `paygcommon`，OpenAI 兼容协议 + chat 探测 + 内置目录回退；长尾服务商直接用 `openai_compatible`。`anthropic_payg` 出站使用 Anthropic 原生 Messages 协议（`x-api-key` + `anthropic-version`），模型同步优先 `GET /v1/models` 并回退内置目录；`$0.10–$10/1M` 美元计价需折算人民币录入。订阅 Key 的使用范围受各厂商条款限制，作为应用后端调用前请确认合规性。

Provider 类型由后端插件注册表决定。

不得允许用户通过接口传入任意 Go 包名、动态代码路径或未授权插件执行代码。

## 8.3 创建 Provider

`POST /api/v1/providers`

请求：

```json
{
  "name": "deepseek-main",
  "display_name": "DeepSeek 主账号",
  "type": "deepseek",
  "base_url": "https://api.deepseek.com",
  "auth": {
    "type": "bearer",
    "secret": "provider-api-key"
  },
  "timeout_seconds": 60,
  "max_retries": 2,
  "enabled": true,
  "metadata": {
    "environment": "production"
  }
}
```

字段定义：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| name | string | 是 | 唯一名称 |
| display_name | string | 是 | 展示名称 |
| type | string | 是 | Provider 类型 |
| base_url | string | 视类型 | API 地址 |
| auth.type | string | 是 | 认证方式 |
| auth.secret | string | 视类型 | 认证凭证 |
| timeout_seconds | integer | 否 | 请求超时 |
| max_retries | integer | 否 | 最大重试次数 |
| enabled | boolean | 否 | 是否启用 |
| metadata | object | 否 | 非敏感元数据 |

校验：

- Provider 类型必须已注册。
- base_url 必须符合 Provider 类型要求。
- timeout_seconds 必须在系统允许范围内。
- max_retries 不得超过系统上限。
- name 必须唯一。
- auth.type 必须是该 Provider 支持的认证方式。

安全要求：

- Secret 必须加密保存。
- Secret 不能在详情和列表接口中返回。
- 修改凭证必须走专用字段或凭证更新接口。
- Provider URL 必须进行 SSRF 防护。
- 默认禁止访问云元数据地址。
- 本地 Ollama 必须通过部署策略显式允许访问。
- 不允许因为用户提交内网地址就关闭所有 SSRF 防护。

## 8.4 Provider 列表

`GET /api/v1/providers`

参数：

```text
page
page_size
keyword
type
enabled
health_status
sort_by
sort_order
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [
      {
        "id": "prv_001",
        "name": "deepseek-main",
        "display_name": "DeepSeek 主账号",
        "type": "deepseek",
        "base_url": "https://api.deepseek.com",
        "auth_configured": true,
        "enabled": true,
        "health_status": "healthy",
        "model_count": 2,
        "created_at": "2026-11-01T10:00:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1
    }
  },
  "request_id": "req_200",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 8.5 Provider 详情

`GET /api/v1/providers/{id}`

响应必须包含：

- 基础信息。
- 认证方式。
- 是否已配置凭证。
- 启用状态。
- 超时和重试配置。
- 健康状态。
- 关联模型。
- 创建和更新时间。
- 资源版本号。

禁止返回原始 Secret。

## 8.6 更新 Provider

`PUT /api/v1/providers/{id}`

请求示例：

```json
{
  "display_name": "DeepSeek 主账号",
  "base_url": "https://api.deepseek.com",
  "timeout_seconds": 60,
  "max_retries": 2,
  "enabled": true,
  "expected_version": 3
}
```

凭证更新建议单独使用：

`PUT /api/v1/providers/{id}/credentials`

请求：

```json
{
  "auth_type": "bearer",
  "secret": "new-provider-api-key",
  "expected_version": 3
}
```

响应不得回显 Secret。

## 8.7 测试 Provider

`POST /api/v1/providers/{id}/test`

请求：

```json
{
  "test_type": "connectivity"
}
```

支持类型：

```text
connectivity
list_models
minimal_completion
```

第一阶段必须支持 connectivity。

其他类型必须根据 Provider Adapter 能力开放。

响应：

```json
{
  "code": "OK",
  "message": "test completed",
  "data": {
    "status": "success",
    "latency_ms": 235,
    "tested_at": "2026-11-14T09:00:00Z",
    "details": {
      "endpoint_reachable": true,
      "authentication_valid": true
    }
  },
  "request_id": "req_201",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

测试操作必须具有独立超时和并发限制。

不得因为 Provider 测试耗尽正常请求的连接池或 Worker 资源。

## 8.8 启用和禁用

```text
POST /api/v1/providers/{id}/enable
POST /api/v1/providers/{id}/disable
```

禁用 Provider 后：

- Router 不得将其作为新请求候选。
- 已经开始的请求按既定策略执行或取消。
- 历史调用数据不删除。
- 关联模型可以保留，但必须反映 Provider 不可用状态。

## 8.9 删除 Provider

删除前检查：

- 是否存在关联模型。
- 是否被路由策略引用。
- 是否有未完成任务引用。
- 是否存在历史 Usage 记录。

有历史数据引用时，应采用禁用或逻辑删除方式，不得破坏历史账本和调用记录。

---

# 9. Model Registry 管理 API

## 9.1 接口列表

```text
GET    /models
POST   /models
GET    /models/{id}
PUT    /models/{id}
DELETE /models/{id}

POST   /models/{id}/enable
POST   /models/{id}/disable
POST   /models/{id}/test

GET    /models/{id}/capabilities
PUT    /models/{id}/capabilities
```

## 9.2 注册模型

`POST /api/v1/models`

请求：

```json
{
  "name": "deepseek-chat",
  "display_name": "DeepSeek Chat",
  "provider_id": "prv_001",
  "provider_model_id": "deepseek-chat",
  "model_type": "chat",
  "context_window": 64000,
  "max_output_tokens": 8192,
  "capabilities": {
    "chat": true,
    "stream": true,
    "tool_calling": true,
    "json_mode": true,
    "json_schema": false,
    "vision": false,
    "audio": false,
    "reasoning": false
  },
  "enabled": true,
  "routing_weight": 100
}
```

字段要求：

- name 是 ModelFlow 公开模型名称。
- provider_model_id 是 Provider 实际模型 ID。
- provider_id 必须存在。
- context_window 必须大于零。
- max_output_tokens 不得超过已验证能力。
- capabilities 必须来自可验证的模型能力。
- 不得将未知能力默认标记为 true。

## 9.3 模型列表

`GET /api/v1/models`

支持：

```text
page
page_size
keyword
provider_id
model_type
enabled
capability
health_status
sort_by
sort_order
```

响应至少包含：

```text
id
name
display_name
provider_id
provider_name
provider_model_id
model_type
context_window
max_output_tokens
capabilities
enabled
health_status
version
created_at
updated_at
```

## 9.4 更新模型能力

`PUT /api/v1/models/{id}/capabilities`

请求：

```json
{
  "chat": true,
  "stream": true,
  "tool_calling": true,
  "json_mode": true,
  "json_schema": false,
  "vision": false,
  "audio": false,
  "reasoning": false,
  "expected_version": 3
}
```

更新后：

1. 保存能力版本。
2. 使 Model Registry 缓存失效。
3. 使 Router 候选缓存失效。
4. 记录审计日志。
5. 不强制改变正在执行请求的已选模型。

## 9.5 模型测试

`POST /api/v1/models/{id}/test`

请求：

```json
{
  "test_type": "basic_chat"
}
```

测试类型：

```text
basic_chat
stream
tool_calling
json_mode
```

测试必须记录实际验证结果。

不能仅根据模型名称推断模型能力。

---

# 10. API Key 管理 API

## 10.1 接口列表

```text
GET    /api-keys
POST   /api-keys
GET    /api-keys/{id}
PATCH  /api-keys/{id}
POST   /api-keys/{id}/revoke
POST   /api-keys/{id}/rotate
GET    /api-keys/{id}/usage
```

## 10.2 创建 API Key

`POST /api/v1/api-keys`

请求：

```json
{
  "name": "production-app",
  "tenant_id": "ten_default",
  "description": "生产应用调用密钥",
  "permissions": [
    "chat.completions"
  ],
  "allowed_models": [
    "auto",
    "deepseek-chat"
  ],
  "rate_limit": {
    "requests_per_minute": 60,
    "tokens_per_minute": 100000
  },
  "budget": {
    "period": "monthly",
    "limit": "100.000000",
    "currency": "USD"
  },
  "expires_at": null
}
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "id": "key_001",
    "name": "production-app",
    "key": "mf_live_xxxxxxxxxxxxxxxxx",
    "key_prefix": "mf_live_",
    "key_last_four": "abcd",
    "created_at": "2026-11-14T09:00:00Z",
    "expires_at": null
  },
  "request_id": "req_300",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

安全要求：

1. 完整 Key 只在创建和轮换时展示一次。
2. 数据库保存安全哈希，不保存明文。
3. 使用公开前缀进行索引查找。
4. 验证时进行安全哈希比对。
5. 日志不得出现完整 Key。
6. 列表接口不返回完整 Key。
7. Tenant 必须经过当前管理员授权校验。
8. Key 权限不得超过 Tenant 和系统允许范围。
9. 禁用或撤销后，新请求必须立即拒绝。

## 10.3 API Key 列表

`GET /api/v1/api-keys`

参数：

```text
page
page_size
keyword
tenant_id
status
created_after
created_before
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [
      {
        "id": "key_001",
        "name": "production-app",
        "key_prefix": "mf_live_",
        "key_last_four": "abcd",
        "tenant_id": "ten_default",
        "status": "active",
        "last_used_at": "2026-11-14T08:50:00Z",
        "expires_at": null,
        "created_at": "2026-11-01T10:00:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1
    }
  },
  "request_id": "req_301",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 10.4 撤销 API Key

`POST /api/v1/api-keys/{id}/revoke`

请求：

```json
{
  "reason": "credential_compromised"
}
```

撤销后：

- 新请求立即拒绝。
- 历史请求记录保留。
- 预算历史保留。
- 记录操作者、时间和原因。
- 已开始请求根据安全策略处理。

## 10.5 轮换 API Key

`POST /api/v1/api-keys/{id}/rotate`

请求：

```json
{
  "overlap_seconds": 300
}
```

轮换规则：

- 生成新的随机 Key。
- 新 Key 只返回一次。
- 旧 Key 可按策略立即撤销或短暂重叠。
- 重叠期结束后自动撤销旧 Key。
- 必须记录审计事件。
- 重叠时间必须受系统安全策略约束。

---

# 11. Prompt 优化策略 API

## 11.1 接口列表

```text
GET    /prompt/policies
POST   /prompt/policies
GET    /prompt/policies/{id}
PUT    /prompt/policies/{id}

POST   /prompt/policies/{id}/enable
POST   /prompt/policies/{id}/disable
POST   /prompt/policies/{id}/test

GET    /prompt/metrics
GET    /prompt/versions
GET    /prompt/versions/{id}
POST   /prompt/versions/{id}/rollback
```

## 11.2 创建策略

`POST /api/v1/prompt/policies`

请求：

```json
{
  "name": "default-prompt-policy",
  "display_name": "默认 Prompt 优化策略",
  "description": "适用于一般对话请求",
  "mode": "auto",
  "enabled": true,
  "stages": {
    "rule_compression": true,
    "intelligent_optimization": true,
    "context_compression": true,
    "model_adaptation": true
  },
  "limits": {
    "max_optimization_tokens": 2000,
    "max_optimization_cost": "0.010000",
    "max_processing_ms": 3000
  },
  "quality": {
    "min_quality_score": 0.9,
    "rollback_on_validation_failure": true
  },
  "privacy": {
    "allow_cloud_optimizer": false,
    "allow_local_optimizer": true
  }
}
```

## 11.3 优化模式

```text
off
rules
auto
full
```

| 模式 | 说明 |
|---|---|
| off | 不进行 Prompt 优化 |
| rules | 只执行规则压缩 |
| auto | 根据请求情况选择优化阶段 |
| full | 执行完整优化流程 |

`full` 不代表绕过隐私、预算和安全约束。

默认模式来自 Tenant/API Key 策略，调用方不得通过普通请求字段绕过组织级限制。

## 11.4 核心保护规则

以下内容默认不可修改：

- System Prompt。
- Developer Prompt。
- Tool Definition。
- Function Schema。
- JSON Schema。
- 用户明确要求保留的内容。
- 系统安全约束。
- 业务标识符和关键参数。

`preserve` 只能增加保护范围，不得减少系统级保护范围。

优化失败时必须恢复原始请求。

## 11.5 策略测试

`POST /api/v1/prompt/policies/{id}/test`

请求：

```json
{
  "sample": {
    "messages": [
      {
        "role": "user",
        "content": "请帮我总结以下内容……"
      }
    ]
  },
  "dry_run": true
}
```

响应：

```json
{
  "code": "OK",
  "message": "test completed",
  "data": {
    "original_tokens": 1200,
    "optimized_tokens": 850,
    "estimated_reduction": 0.2917,
    "optimization_cost": "0.001200",
    "processing_ms": 120,
    "validation": {
      "passed": true,
      "protected_content_preserved": true
    }
  },
  "request_id": "req_400",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

测试默认不进入正式请求账本。

如果实际调用了模型，测试费用仍需记录在测试成本统计中。

---

# 12. Router 路由策略 API

## 12.1 接口列表

```text
GET    /router/policies
POST   /router/policies
GET    /router/policies/{id}
PUT    /router/policies/{id}

POST   /router/policies/{id}/enable
POST   /router/policies/{id}/disable

POST   /router/policies/test

GET    /router/decisions
GET    /router/decisions/{id}
```

## 12.2 路由策略配置

`PUT /api/v1/router/policies/{id}`

请求：

```json
{
  "name": "default-auto",
  "strategy": "auto",
  "enabled": true,
  "weights": {
    "capability": 0.35,
    "quality": 0.25,
    "cost": 0.20,
    "latency": 0.10,
    "reliability": 0.10
  },
  "constraints": {
    "max_cost_per_request": "0.050000",
    "max_latency_ms": 30000,
    "min_reliability": 0.95,
    "allow_local_models": true,
    "allow_cloud_models": true
  },
  "privacy": {
    "require_local_only": false
  },
  "fallback": {
    "enabled": true,
    "max_attempts": 2
  }
}
```

默认评分权重：

| 评分维度 | 权重 |
|---|---:|
| Capability | 0.35 |
| Quality | 0.25 |
| Cost | 0.20 |
| Latency | 0.10 |
| Reliability | 0.10 |

校验要求：

- 权重不得小于零。
- 权重总和必须为 1。
- 不得静默修改用户提交的权重。
- 配置更新必须进行版本校验。
- 不满足硬性条件的模型不得进入评分。

Router 必须先进行硬过滤：

1. 模型是否启用。
2. Provider 是否健康。
3. 能力是否满足。
4. 上下文窗口是否足够。
5. 权限是否允许。
6. 隐私策略是否允许。
7. 预算是否足够。
8. 并发和资源是否可用。

之后才进行评分。

AUTO 不是简单的本地优先策略，而是综合能力、质量、成本、延迟、可靠性、隐私和预算选择。

## 12.3 路由模拟

`POST /api/v1/router/policies/test`

请求：

```json
{
  "policy_id": "router_default",
  "request": {
    "model": "auto",
    "estimated_input_tokens": 3000,
    "estimated_output_tokens": 1000,
    "required_capabilities": [
      "chat",
      "tool_calling"
    ],
    "task_type": "coding"
  },
  "dry_run": true
}
```

响应：

```json
{
  "code": "OK",
  "message": "simulation completed",
  "data": {
    "selected_model": "deepseek-chat",
    "candidate_count": 3,
    "candidates": [
      {
        "model": "deepseek-chat",
        "eligible": true,
        "score": 0.92,
        "estimated_cost": "0.003000",
        "estimated_latency_ms": 1200
      },
      {
        "model": "local-model",
        "eligible": false,
        "score": null,
        "rejection_reason": "capability_not_supported"
      }
    ],
    "decision_reason": "highest_weighted_score"
  },
  "request_id": "req_500",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

模拟不得：

- 真正执行用户模型请求。
- 预留正式预算。
- 写入正式 Usage Ledger。
- 将模拟结果计入实际路由成功率。

## 12.4 路由决策记录

决策记录应包含：

- Request ID。
- 请求模型。
- 最终模型。
- 策略版本。
- 候选模型。
- 硬过滤结果。
- 评分。
- 拒绝原因。
- 决策耗时。

敏感策略细节只向具有相应权限的管理员展示。

---

# 13. Pricing 模型价格 API

## 13.1 接口列表（现行实现）

```text
GET    /api/v1/models/{id}/prices   # 价格版本历史（按 version 倒序）
POST   /api/v1/models/{id}/prices   # 新增价格版本（自动关闭上一版本）
```

价格只做版本化新增，不支持原地修改；历史账本通过 `price_version_id` 关联当时的版本。模型 `id` 必须是模型注册表的 UUID。

## 13.2 创建价格

`POST /api/v1/models/{id}/prices`

内部存储口径为「每 1K Token」，但录入支持厂商常见的「每 1M Token」报价，系统自动换算（÷1000），**不做币种换算**（按供应商结算币种填写，默认 USD）。

每 1K 口径：

```json
{
  "input_price_per_1k": 0.002,
  "output_price_per_1k": 0.006,
  "cached_price_per_1k": 0.0005
}
```

每 1M 口径（等价于上面；`price_unit` 也接受 `unit`）：

```json
{
  "price_unit": "1m",
  "input_price_per_1k": 2,
  "output_price_per_1k": 6,
  "cached_price_per_1k": 0.5
}
```

也可直接提交专用字段，无需指定单位：

```json
{
  "input_price_per_1m": 2,
  "output_price_per_1m": 6,
  "cached_price_per_1m": 0.5
}
```

字段：

| 字段 | 说明 |
|---|---|
| `price_unit` / `unit` | 录入单位，`1k`（默认）或 `1m`；作用于 `*_per_1k` 字段 |
| `input_price_per_1k` / `input_price_per_1m` | 输入单价，必填（可为 0） |
| `output_price_per_1k` / `output_price_per_1m` | 输出单价，必填（可为 0） |
| `cached_price_per_1k` / `cached_price_per_1m` | 缓存命中输入单价；**省略**表示未配置（计费时回退到输入价），显式 `0` 表示缓存命中免费 |
| `effective_from` | 由服务端取 `NOW()`，不接受客户端指定 |
| `effective_to` | 新增版本时自动关闭上一版本，不接受客户端指定 |

响应始终返回内部口径：

```json
{
  "id": "<uuid>",
  "model_id": "<uuid>",
  "version": 2,
  "input_price_per_1k": 0.002,
  "output_price_per_1k": 0.006,
  "cached_price_per_1k": 0.0005,
  "effective_from": "2026-11-30T10:00:00Z",
  "created_at": "2026-11-30T10:00:00Z"
}
```

校验：价格必须是有限非负数；单位只接受 `1k` / `1m`（及 `per_1k` / `per_1m` 等别名）；本地 Ollama 模型创建时自动写入 version=1 的 0 价。

## 13.3 计费口径

```text
普通输入费用 = (input_tokens - cached_tokens) / 1000 × input_price_per_1k
缓存输入费用 = cached_tokens / 1000 × cached_price_per_1k（未配置时取 input_price_per_1k）
输出费用     = output_tokens / 1000 × output_price_per_1k
input_cost   = 普通输入费用 + 缓存输入费用
```

`cached_tokens` 来自上游 usage（`prompt_tokens_details.cached_tokens`、顶层 `cached_tokens` 或 `cache_read_input_tokens`），是 `input_tokens` 的子集，写入 `usage_ledger.cached_tokens`，不会重复计入 `total_tokens`。预算预估阶段不考虑缓存命中，按普通输入价保守估算。

## 13.4 本地模型成本

本地 Ollama 推理按 0 成本口径（创建模型时即写入 version=1 零价），不折算电费/折旧；订阅套餐（火山 Agent/Coding Plan、百炼 Token/Coding Plan）不是按 Token 计费，也应把价格设为 0，避免扭曲路由成本分。

---

# 14. Budget 预算管理 API

## 14.1 接口列表

```text
GET    /budgets
POST   /budgets
GET    /budgets/{id}
PUT    /budgets/{id}

GET    /budgets/{id}/transactions
GET    /budgets/{id}/usage

POST   /budgets/{id}/disable
```

## 14.2 创建预算

`POST /api/v1/budgets`

请求：

```json
{
  "name": "production-monthly",
  "scope_type": "tenant",
  "scope_id": "ten_default",
  "period": "monthly",
  "limit": "100.000000",
  "currency": "USD",
  "alert_thresholds": [
    0.5,
    0.8,
    0.95
  ],
  "enabled": true
}
```

预算范围：

```text
system
tenant
api_key
```

预算周期：

```text
daily
weekly
monthly
custom
```

## 14.3 预算详情

`GET /api/v1/budgets/{id}`

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "id": "bud_001",
    "name": "production-monthly",
    "limit": "100.000000",
    "used": "35.500000",
    "reserved": "2.000000",
    "available": "62.500000",
    "currency": "USD",
    "usage_rate": 0.355,
    "period": "monthly",
    "enabled": true
  },
  "request_id": "req_600",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 14.4 预算更新规则

预算更新必须由 Budget Application Service 处理。

管理 API 不允许直接修改预算交易明细。

已有预留金额时，修改预算额度必须检查：

```text
new_limit >= used + reserved
```

如果业务允许降低预算至当前使用量以下，必须明确定义后续请求的拒绝策略，不得通过简单覆盖字段制造负余额。

预算请求执行流程：

```text
请求进入
   |
   v
Budget Reserve
   |
   v
模型调用
   |
   v
Cost 核算
   |
   v
Budget Commit
   |
   v
预算余额更新
```

失败时执行 Release。

历史预算交易必须保留。

---

# 15. Usage、Request 和成本分析 API

## 15.1 Usage 接口

```text
GET /usage/summary
GET /usage/records
GET /usage/records/{id}
GET /usage/costs
GET /usage/models
GET /usage/providers
```

## 15.2 Usage 汇总

`GET /api/v1/usage/summary`

参数：

```text
start_time
end_time
tenant_id
api_key_id
provider_id
model_id
group_by=day|model|provider|tenant
currency
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "requests": {
      "total": 1000,
      "success": 980,
      "failed": 20
    },
    "tokens": {
      "input": 1000000,
      "output": 400000,
      "total": 1400000
    },
    "cost": {
      "total": "15.200000",
      "currency": "USD",
      "precision": "mixed"
    },
    "items": []
  },
  "request_id": "req_700",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 15.3 Usage 记录

`GET /api/v1/usage/records`

过滤参数：

```text
start_time
end_time
tenant_id
api_key_id
request_id
provider_id
model_id
status
cost_min
cost_max
page
page_size
```

列表至少包含：

- 请求 ID。
- 时间。
- Tenant。
- API Key。
- 请求模型。
- 实际执行模型。
- Provider。
- 输入 Token。
- 输出 Token。
- 总 Token。
- 总成本。
- 币种。
- 请求状态。
- Token 统计精度。

## 15.4 请求记录

```text
GET /api/v1/requests
GET /api/v1/requests/{id}
GET /api/v1/requests/{id}/trace
```

请求列表返回：

```text
request_id
request_model
actual_model
provider_id
status
started_at
completed_at
duration_ms
input_tokens
output_tokens
total_cost
currency
```

## 15.5 请求详情

`GET /api/v1/requests/{id}`

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "id": "req_abc",
    "status": "completed",
    "request_model": "auto",
    "actual_model": "deepseek-chat",
    "provider": "deepseek-main",
    "started_at": "2026-11-14T08:00:00Z",
    "completed_at": "2026-11-14T08:00:02Z",
    "duration_ms": 2000,
    "usage": {
      "input_tokens": 1000,
      "output_tokens": 500,
      "total_tokens": 1500,
      "precision": "provider_reported"
    },
    "cost": {
      "total": "0.001000",
      "currency": "USD"
    },
    "optimization": {
      "enabled": true,
      "status": "success",
      "original_tokens": 1200,
      "optimized_tokens": 1000
    },
    "routing": {
      "strategy": "auto",
      "attempts": 1
    }
  },
  "request_id": "req_800",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 15.6 请求 Trace

`GET /api/v1/requests/{id}/trace`

返回：

```text
gateway
auth
application
snapshot
budget_reserve
prompt_analysis
prompt_optimization
router
provider
quality
cost
budget_commit
response
```

每个阶段可以包含：

- 开始时间。
- 结束时间。
- 耗时。
- 状态。
- 错误码。
- 关联模型。
- 重试次数。

原始 Prompt 和模型输出默认不在 Trace 中展示。

如果提供原始内容查看功能，必须单独授权，并遵循数据保留和隐私策略。

## 15.7 Token 精度标记

统一使用：

```text
provider_reported
tokenizer_exact
estimated
unknown
```

统计时必须保留精度标记。

不得将估算 Token 伪装为 Provider 实际报告 Token。

## 15.8 成本收益分析

接口：

```text
GET /analytics/cost-savings
GET /analytics/optimization
GET /analytics/model-efficiency
GET /analytics/unit-economics
```

成本节省率：

\[
SavingsRate =
\frac{BaselineCost-ActualTotalCost}{BaselineCost}
\]

其中：

```text
ActualTotalCost =
ProviderCost
+ OptimizerCost
+ LocalResourceCost
+ OtherDirectCost
```

单位有效任务成本：

\[
UnitTaskCost =
\frac{TotalExecutionCost}{SuccessfulEffectiveTasks}
\]

有效任务必须有明确的业务质量标准。

不能仅凭模型返回 HTTP 200 就判断任务成功。

---

# 16. System 系统管理 API

## 16.1 接口列表

```text
GET   /system/info
GET   /system/health
GET   /system/components

GET   /system/settings
PATCH /system/settings

POST  /system/cache/clear

GET   /system/config/versions
POST  /system/config/rollback
```

## 16.2 系统信息

`GET /api/v1/system/info`

返回：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "product": "ModelFlow AI",
    "version": "1.0.0",
    "build_version": "2026.11.14",
    "git_commit": "abcdef123",
    "go_version": "go1.x",
    "deployment_mode": "docker",
    "database_version": "1",
    "started_at": "2026-11-14T08:00:00Z",
    "uptime_seconds": 3600
  },
  "request_id": "req_900",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

不得返回环境变量、数据库密码和内部密钥。

## 16.3 健康状态

`GET /api/v1/system/health`

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "status": "healthy",
    "components": {
      "database": {
        "status": "healthy",
        "latency_ms": 2
      },
      "worker": {
        "status": "healthy"
      },
      "provider_registry": {
        "status": "healthy"
      },
      "budget": {
        "status": "healthy"
      }
    }
  },
  "request_id": "req_901",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

健康状态：

```text
healthy
degraded
unhealthy
unknown
```

未授权用户不能访问包含内部组件详细信息的管理健康接口。

## 16.4 系统配置

配置分类：

```text
gateway
security
provider
router
prompt
budget
logging
worker
retention
```

响应应将配置分为：

- 可公开配置。
- 管理员可读配置。
- 管理员可修改配置。
- 敏感配置。
- 启动时配置。

敏感配置只返回是否已配置，不返回原值。

修改配置时返回：

```json
{
  "code": "OK",
  "message": "settings updated",
  "data": {
    "updated": [
      "router.default_strategy",
      "prompt.default_mode"
    ],
    "restart_required": false,
    "version": 12
  },
  "request_id": "req_902",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

配置修改规则：

1. 检查权限。
2. 验证配置类型和范围。
3. 检查配置依赖。
4. 写入配置版本。
5. 记录审计日志。
6. 使相关缓存失效。
7. 对需要重启的配置明确标记。
8. 不允许普通 API 覆盖环境变量中的强制安全限制。

## 16.5 配置回滚

`POST /api/v1/system/config/rollback`

请求：

```json
{
  "target_version": 10,
  "reason": "rollback_invalid_configuration"
}
```

回滚必须：

- 验证目标版本存在。
- 验证回滚权限。
- 检查配置兼容性。
- 生成新的配置版本。
- 记录回滚前后的快照。
- 不直接删除当前配置版本。

---

# 17. Worker 与异步任务 API

## 17.1 接口列表

```text
GET  /tasks
GET  /tasks/{id}

POST /tasks/{id}/retry
POST /tasks/{id}/cancel

GET  /workers
GET  /workers/{id}
GET  /workers/metrics
```

## 17.2 任务状态

```text
pending
running
retry_wait
succeeded
failed
cancelled
dead_letter
```

## 17.3 任务列表

`GET /api/v1/tasks`

参数：

```text
status
type
created_after
created_before
page
page_size
```

响应至少包含：

```text
id
type
status
attempts
max_attempts
created_at
started_at
completed_at
last_error_code
```

## 17.4 手动重试

`POST /api/v1/tasks/{id}/retry`

请求：

```json
{
  "reason": "manual_retry"
}
```

规则：

- 仅允许重试符合状态条件的任务。
- 不得绕过最大重试次数。
- 有外部副作用的任务必须验证幂等性。
- 已成功任务默认不允许重试。
- 记录操作者和重试原因。
- 不得重复执行已完成的不可逆操作。

## 17.5 取消任务

`POST /api/v1/tasks/{id}/cancel`

取消必须检查任务状态。

对于已经执行不可逆外部操作的任务，只能取消后续步骤，不能声称外部副作用已经撤销。

---

# 18. 审计日志 API

## 18.1 接口列表

```text
GET /audit/logs
GET /audit/logs/{id}
GET /audit/security-events
```

## 18.2 审计查询

`GET /api/v1/audit/logs`

参数：

```text
actor_id
action
resource_type
resource_id
start_time
end_time
status
ip
page
page_size
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [
      {
        "id": "audit_001",
        "actor_id": "usr_001",
        "actor_name": "admin",
        "action": "provider.update",
        "resource_type": "provider",
        "resource_id": "prv_001",
        "status": "success",
        "ip": "192.0.2.10",
        "created_at": "2026-11-14T08:00:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1
    }
  },
  "request_id": "req_1000",
  "timestamp": "2026-11-14T09:00:00Z"
}
```

## 18.3 审计字段

至少包含：

```text
actor_id
tenant_id
action
resource_type
resource_id
before_snapshot
after_snapshot
result
ip
user_agent
request_id
created_at
```

## 18.4 必须审计的操作

- 登录和退出。
- 登录失败。
- 用户创建、修改、禁用。
- 密码重置。
- 角色权限修改。
- Provider 创建、修改、删除。
- Provider 凭证修改。
- Model 注册和修改。
- API Key 创建、轮换、撤销。
- Prompt 策略修改。
- Router 策略修改。
- 模型价格修改。
- 预算修改。
- 系统安全配置修改。
- 数据清理操作。
- 配置回滚。
- 手动重试任务。

审计日志应采用只追加的方式保存。

普通管理 API 不允许修改或删除历史审计记录。

---

# 19. 通用查询和分页规范

## 19.1 分页

统一参数：

```text
page=1
page_size=20
```

约束：

| 参数 | 最小值 | 默认值 | 最大值 |
|---|---:|---:|---:|
| page | 1 | 1 | 按系统限制 |
| page_size | 1 | 20 | 100 |

超出范围统一返回 422，或者由统一分页中间件执行明确的截断策略。整个 API 系统必须保持一致。

## 19.2 排序

参数：

```text
sort_by=created_at
sort_order=desc
```

`sort_by` 必须使用字段白名单。

禁止直接将用户输入拼接到 SQL。

## 19.3 时间范围

时间参数使用 ISO 8601：

```text
2026-11-14T09:00:00Z
2026-11-14T17:00:00+08:00
```

后端统一转换为 UTC。

时间范围查询必须设置最大跨度，防止无边界数据库扫描。

## 19.4 搜索

通用参数：

```text
keyword
status
start_time
end_time
```

所有搜索必须经过长度限制和输入校验。

---

# 20. 权限与租户隔离设计

## 20.1 请求执行流程

```text
HTTP Request
     |
     v
Request ID Middleware
     |
     v
Request Size Middleware
     |
     v
Authentication Middleware
     |
     v
Session Validation
     |
     v
Tenant Context
     |
     v
RBAC Permission Check
     |
     v
Resource Scope Check
     |
     v
Request Validation
     |
     v
Application Service
     |
     v
Repository
     |
     v
Response
```

## 20.2 Tenant 隔离

Tenant 上下文必须来自认证身份、会话或管理员授权范围。

禁止直接信任客户端提交的：

```json
{
  "tenant_id": "some-other-tenant"
}
```

对于全局管理员：

- 可以根据权限选择 Tenant。
- 必须检查目标 Tenant 是否存在。
- 必须记录跨 Tenant 操作审计。

对于普通 Tenant 管理员：

- Tenant 范围由身份上下文确定。
- 不能通过 URL、Query 或 Body 修改自身权限范围。

## 20.3 资源级权限

除接口级权限外，还必须检查资源归属。

例如：

- API Key 是否属于当前 Tenant。
- Provider 是否属于当前管理范围。
- Budget 是否属于当前 Tenant。
- Request 是否允许当前用户查看。

只检查 `usage.read` 不代表可以读取所有 Tenant 的数据。

---

# 21. 幂等与并发控制

## 21.1 Idempotency-Key

对适合防止重复提交的操作支持：

```http
Idempotency-Key: 01JABCDEF123456
```

建议支持：

- 创建 Provider。
- 创建 Model。
- 创建 API Key。
- API Key 轮换。
- 创建预算。
- 配置回滚。
- 手动任务重试。

服务端保存：

```text
idempotency_key
actor_id
tenant_id
request_hash
status
response_snapshot
resource_id
created_at
expires_at
```

行为：

| 情况 | 处理 |
|---|---|
| 相同 Key、相同请求体、已完成 | 返回原结果 |
| 相同 Key、相同请求体、执行中 | 返回处理中状态 |
| 相同 Key、不同请求体 | 返回 409 |
| Key 过期 | 按策略重新执行 |

建议默认保留 24 小时，具体可按操作风险配置。

不能把所有 POST 请求默认当成幂等操作。

## 21.2 配置版本控制

Provider、Model、Prompt Policy、Router Policy 等资源必须支持版本号。

更新请求：

```json
{
  "display_name": "Updated Name",
  "expected_version": 12
}
```

如果当前版本与提交版本不一致：

```http
409 Conflict
```

业务码：

```text
RESOURCE_VERSION_CONFLICT
```

不得静默覆盖其他管理员已经提交的配置。

## 21.3 缓存失效

| 修改资源 | 需要失效的缓存 |
|---|---|
| Provider | Provider Registry、健康状态缓存 |
| Model | Model Registry、Router 候选缓存 |
| API Key | Key 验证缓存 |
| Prompt Policy | Prompt 策略缓存 |
| Router Policy | Router 策略缓存 |
| Pricing | 价格缓存 |
| Budget | 预算配置缓存 |
| Role | 权限缓存 |
| User | 会话和用户权限缓存 |

撤销 API Key、禁用用户等安全操作不能依赖长时间缓存自然过期。

---

# 22. Go 后端实现规范

## 22.1 目录结构

```text
internal/
├── api/
│   └── admin/
│       └── v1/
│           ├── router.go
│           ├── response.go
│           ├── error.go
│           ├── auth_handler.go
│           ├── dashboard_handler.go
│           ├── tenant_handler.go
│           ├── user_handler.go
│           ├── provider_handler.go
│           ├── model_handler.go
│           ├── apikey_handler.go
│           ├── prompt_handler.go
│           ├── router_handler.go
│           ├── pricing_handler.go
│           ├── budget_handler.go
│           ├── usage_handler.go
│           ├── task_handler.go
│           ├── system_handler.go
│           └── audit_handler.go
│
├── middleware/
│   ├── request_id.go
│   ├── authentication.go
│   ├── authorization.go
│   ├── tenant_context.go
│   ├── rate_limit.go
│   ├── request_size.go
│   ├── recovery.go
│   └── audit.go
│
├── application/
│   ├── auth/
│   ├── tenant/
│   ├── user/
│   ├── provider/
│   ├── model/
│   ├── apikey/
│   ├── prompt/
│   ├── router/
│   ├── pricing/
│   ├── budget/
│   ├── usage/
│   ├── task/
│   ├── system/
│   └── audit/
│
├── dto/
│   └── admin/
│       ├── common.go
│       ├── auth.go
│       ├── provider.go
│       ├── model.go
│       ├── apikey.go
│       ├── prompt.go
│       ├── router.go
│       ├── pricing.go
│       ├── budget.go
│       └── usage.go
│
└── repository/
    ├── provider_repository.go
    ├── model_repository.go
    ├── apikey_repository.go
    └── ...
```

如果项目已经确定统一目录结构，应遵循项目实际结构，不得重复创建业务模块。

## 22.2 模块职责

| 层 | 职责 | 禁止事项 |
|---|---|---|
| Router | 注册路由和中间件 | 编写业务逻辑 |
| Handler | HTTP 解析、校验、响应 | 直接操作数据库 |
| DTO | API 输入输出结构 | 直接作为数据库实体 |
| Application | 业务编排和事务控制 | 依赖 HTTP Context |
| Repository | 数据读写 | 承担业务策略 |
| Middleware | 认证、权限、限流等 | 执行复杂业务操作 |

## 22.3 统一响应 DTO

```go
package adminapi

import "time"

type APIResponse struct {
    Code      string      `json:"code"`
    Message   string      `json:"message"`
    Data      interface{} `json:"data"`
    RequestID string      `json:"request_id"`
    Timestamp time.Time   `json:"timestamp"`
}

func NewSuccessResponse(
    requestID string,
    data interface{},
) APIResponse {
    return APIResponse{
        Code:      "OK",
        Message:   "success",
        Data:      data,
        RequestID: requestID,
        Timestamp: time.Now().UTC(),
    }
}
```

## 22.4 统一错误类型

```go
package adminapi

type FieldError struct {
    Field  string `json:"field"`
    Reason string `json:"reason"`
}

type APIErrorResponse struct {
    Code    string       `json:"code"`
    Message string       `json:"message"`
    Data    interface{}  `json:"data"`
    RequestID string    `json:"request_id"`
    Timestamp string    `json:"timestamp"`
}
```

错误转换应集中处理。

Application 层返回领域错误，Handler 或统一错误中间件负责映射 HTTP 状态码。

不得在每个 Handler 中重复编写错误映射逻辑。

## 22.5 DTO 示例

```go
package dto

type CreateProviderRequest struct {
    Name           string            `json:"name"`
    DisplayName    string            `json:"display_name"`
    Type           string            `json:"type"`
    BaseURL        string            `json:"base_url"`
    TimeoutSeconds int               `json:"timeout_seconds"`
    MaxRetries     int               `json:"max_retries"`
    Enabled        bool              `json:"enabled"`
    Metadata       map[string]string `json:"metadata"`
}

type ProviderResponse struct {
    ID              string `json:"id"`
    Name            string `json:"name"`
    DisplayName     string `json:"display_name"`
    Type            string `json:"type"`
    BaseURL         string `json:"base_url"`
    AuthConfigured  bool   `json:"auth_configured"`
    Enabled         bool   `json:"enabled"`
    HealthStatus    string `json:"health_status"`
    Version         int64  `json:"version"`
}
```

凭证应使用单独的输入 DTO。

不得让数据库 Entity 直接序列化为 API 响应。

## 22.6 Handler 示例

```go
package v1

import (
    "net/http"

    "github.com/gin-gonic/gin"
)

type ProviderHandler struct {
    service ProviderApplicationService
}

func NewProviderHandler(
    service ProviderApplicationService,
) *ProviderHandler {
    return &ProviderHandler{
        service: service,
    }
}

func (h *ProviderHandler) Create(c *gin.Context) {
    var req CreateProviderRequest

    if err := c.ShouldBindJSON(&req); err != nil {
        writeValidationError(c, err)
        return
    }

    if err := validateCreateProviderRequest(req); err != nil {
        writeDomainError(c, err)
        return
    }

    actor, ok := getActorFromContext(c)
    if !ok {
        writeUnauthorized(c)
        return
    }

    result, err := h.service.Create(
        c.Request.Context(),
        actor,
        req,
    )
    if err != nil {
        writeApplicationError(c, err)
        return
    }

    writeSuccess(
        c,
        http.StatusCreated,
        result,
    )
}
```

说明：

- Handler 不直接查询数据库。
- Handler 不直接加密或保存 Provider Secret。
- Application Service 负责业务规则。
- Repository 负责数据持久化。
- 所有操作必须传递请求上下文。
- 错误统一映射。

## 22.7 Application Service 示例

```go
type ProviderApplicationService interface {
    Create(
        ctx context.Context,
        actor ActorContext,
        req CreateProviderRequest,
    ) (*ProviderResponse, error)

    Update(
        ctx context.Context,
        actor ActorContext,
        id string,
        req UpdateProviderRequest,
    ) (*ProviderResponse, error)

    Test(
        ctx context.Context,
        actor ActorContext,
        id string,
        req TestProviderRequest,
    ) (*ProviderTestResult, error)
}
```

Provider Application Service 负责：

1. 权限检查。
2. Tenant 范围检查。
3. Provider 类型检查。
4. URL 安全检查。
5. Secret 加密。
6. 事务控制。
7. 缓存失效。
8. 审计记录。
9. 返回 DTO。

## 22.8 路由注册示例

```go
func RegisterAdminRoutes(
    router *gin.RouterGroup,
    handlers *AdminHandlers,
    middleware AdminMiddleware,
) {
    api := router.Group("/api/v1")

    auth := api.Group("/auth")
    {
        auth.POST("/login", handlers.Auth.Login)
        auth.POST("/refresh", handlers.Auth.Refresh)

        protected := auth.Group("")
        protected.Use(middleware.Authentication())
        {
            protected.POST("/logout", handlers.Auth.Logout)
            protected.GET("/me", handlers.Auth.Me)
            protected.PUT("/password", handlers.Auth.ChangePassword)
            protected.GET("/sessions", handlers.Auth.Sessions)
        }
    }

    protected := api.Group("")
    protected.Use(middleware.Authentication())

    providers := protected.Group("/providers")
    providers.Use(middleware.RequirePermission("provider.read"))
    {
        providers.GET("", handlers.Provider.List)
        providers.GET("/:id", handlers.Provider.Get)

        providers.POST(
            "",
            middleware.RequirePermission("provider.write"),
            handlers.Provider.Create,
        )

        providers.PUT(
            "/:id",
            middleware.RequirePermission("provider.write"),
            handlers.Provider.Update,
        )

        providers.POST(
            "/:id/test",
            middleware.RequirePermission("provider.test"),
            handlers.Provider.Test,
        )
    }
}
```

上述代码为结构示例。实际实现必须确保创建、更新、删除和动作型接口均使用正确的权限中间件，不能因为父路由拥有 read 权限而让写操作绕过权限检查。

---

# 23. 错误码定义

## 23.1 通用错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| OK | 200 | 成功 |
| INVALID_REQUEST | 400 | 请求格式错误 |
| VALIDATION_ERROR | 422 | 参数校验失败 |
| UNAUTHORIZED | 401 | 未认证 |
| FORBIDDEN | 403 | 权限不足 |
| NOT_FOUND | 404 | 资源不存在 |
| RESOURCE_CONFLICT | 409 | 资源冲突 |
| RESOURCE_VERSION_CONFLICT | 409 | 版本冲突 |
| IDEMPOTENCY_CONFLICT | 409 | 幂等 Key 请求体冲突 |
| RATE_LIMITED | 429 | 请求过于频繁 |
| INTERNAL_ERROR | 500 | 内部错误 |
| SERVICE_UNAVAILABLE | 503 | 服务不可用 |

## 23.2 Provider 错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| PROVIDER_NOT_FOUND | 404 | Provider 不存在 |
| PROVIDER_ALREADY_EXISTS | 409 | Provider 已存在 |
| PROVIDER_TYPE_UNSUPPORTED | 422 | 类型不支持 |
| PROVIDER_CONFIG_INVALID | 422 | 配置错误 |
| PROVIDER_TEST_FAILED | 502 | 测试失败 |
| PROVIDER_DISABLED | 409 | Provider 已禁用 |
| PROVIDER_IN_USE | 409 | Provider 正在被引用 |

## 23.3 Model 错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| MODEL_NOT_FOUND | 404 | 模型不存在 |
| MODEL_ALREADY_EXISTS | 409 | 模型已存在 |
| MODEL_PROVIDER_INVALID | 422 | Provider 不存在或不可用 |
| MODEL_CAPABILITY_INVALID | 422 | 能力配置错误 |
| MODEL_IN_USE | 409 | 模型正在被引用 |
| MODEL_TEST_FAILED | 502 | 模型测试失败 |

## 23.4 API Key 错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| API_KEY_NOT_FOUND | 404 | Key 不存在 |
| API_KEY_REVOKED | 409 | Key 已撤销 |
| API_KEY_EXPIRED | 409 | Key 已过期 |
| API_KEY_ROTATION_FAILED | 500 | 轮换失败 |
| API_KEY_PERMISSION_INVALID | 422 | 权限配置错误 |

## 23.5 预算与配置错误码

| 错误码 | HTTP | 说明 |
|---|---:|---|
| BUDGET_NOT_FOUND | 404 | 预算不存在 |
| BUDGET_LIMIT_INVALID | 422 | 预算额度无效 |
| BUDGET_IN_USE | 409 | 预算存在活动预留 |
| CONFIG_VERSION_CONFLICT | 409 | 配置版本冲突 |
| CONFIG_VALIDATION_FAILED | 422 | 配置验证失败 |
| CONFIG_RESTART_REQUIRED | 409 | 需要重启才能生效 |

错误码应集中维护，禁止各模块随意发明重复或语义冲突的错误码。

---

# 24. OpenAPI 规范

## 24.1 规范版本

管理 API 使用 OpenAPI 3.1。

建议文件：

```text
api/
└── openapi/
    ├── admin-v1.yaml
    ├── admin-schemas.yaml
    ├── admin-security.yaml
    └── README.md
```

## 24.2 OpenAPI 必须包含

- API 基础路径。
- 接口 Method。
- Path 参数。
- Query 参数。
- Header。
- Request Body。
- Response Schema。
- 错误响应。
- Bearer 认证定义。
- 权限说明。
- 分页定义。
- 枚举定义。
- 示例请求和响应。

## 24.3 安全定义示例

```yaml
openapi: 3.1.0

info:
  title: ModelFlow AI Admin API
  version: 1.0.0

servers:
  - url: /api/v1

components:
  securitySchemes:
    AdminBearerAuth:
      type: http
      scheme: bearer
      bearerFormat: JWT

  schemas:
    APIResponse:
      type: object
      required:
        - code
        - message
        - data
        - request_id
        - timestamp
      properties:
        code:
          type: string
        message:
          type: string
        data: {}
        request_id:
          type: string
        timestamp:
          type: string
          format: date-time

security:
  - AdminBearerAuth: []
```

登录和 Refresh 接口需要单独声明为无需 Access Token 的接口。

## 24.4 接口契约要求

- OpenAPI 文件必须与实际 Handler 一致。
- DTO 修改后同步更新 OpenAPI。
- 通过 CI 检查 OpenAPI 格式。
- 禁止存在未定义的响应结构。
- 重要接口必须包含示例。
- 前端 TypeScript 类型应尽量从 OpenAPI 生成，避免手工维护多份不一致定义。

---

# 25. API 安全要求

## 25.1 管理认证隔离

管理端认证和 OpenAI API Key 认证完全隔离。

管理 API 不允许使用模型调用 Key 进行登录。

## 25.2 请求防护

必须实现：

- 请求体大小限制。
- JSON 最大嵌套深度限制。
- 字符串长度限制。
- 参数类型校验。
- SQL 参数化查询。
- XSS 防护。
- CSRF 防护（Cookie 认证模式）。
- SSRF 防护。
- 路径遍历防护。
- 限流。
- 请求超时。
- 并发控制。

## 25.3 Provider SSRF 防护

Provider URL 必须特别处理。

要求：

1. 只允许 HTTP/HTTPS。
2. 生产环境默认要求 HTTPS。
3. 本地 Ollama 通过显式部署配置放行。
4. 禁止云元数据地址。
5. 禁止未经授权访问内网敏感地址。
6. 校验 DNS 解析结果。
7. 防止 DNS Rebinding。
8. 跳转时重新验证目标地址。
9. 限制重定向次数。
10. 设置连接、读取和整体超时。

不能为了支持内网模型而整体关闭 SSRF 防护。

**当前实现（2026-12）**：统一由 `pkg/netguard` 提供两层防护。
- 静态校验 `ValidateOutboundURL`：scheme 仅允许 http/https、拒绝 URL 中的 userinfo、校验端口、IP 字面量按策略拦截私网/回环/链路本地/组播/未指定地址；云元数据地址（169.254.169.254、fd00:ec2::254、100.100.100.200、169.254.170.2）**无条件拒绝**。
- 连接时校验 `GuardedDialContext`/`GuardedTransport`：在 `DialContext` 中解析域名并对**全部**解析 IP 校验，满足第 6/7/8 条（DNS 结果校验、防 DNS Rebinding、跳转重新校验——跳转会触发对新 host 的再次解析与校验）。`http.Client` 的 Timeout 提供整体超时（第 10 条）。
- 策略：`Strict`（默认禁私网）与 `Local`（放行 loopback/RFC1918 以兼容 Ollama 与内网 Alertmanager，但元数据仍封禁）。Provider base_url 与告警 Webhook 使用 `Local`；创建/更新/投递均经过校验，出站客户端统一使用守卫 transport。
- 已知边界：第 2 条「生产默认 HTTPS」与第 9 条「限制重定向次数」沿用 `net/http` 默认行为（最多 10 跳），未额外强制 HTTPS；内网目标通过 `AllowedHosts` 显式白名单可进一步收窄。

## 25.4 敏感字段处理

以下内容不能出现在普通 API 响应和日志中：

- 用户密码。
- Access Token。
- Refresh Token。
- 完整 API Key。
- Provider Secret。
- 数据库密码。
- 加密密钥。
- 未授权的原始 Prompt。
- 未授权的模型输出。

## 25.5 限流建议

第一阶段建议配置：

| 接口类型 | 默认限制 |
|---|---|
| 登录 | 5 次/分钟/IP |
| Token 刷新 | 10 次/分钟/会话 |
| 普通查询 | 120 次/分钟/用户 |
| 配置修改 | 30 次/分钟/用户 |
| Provider 测试 | 5 次/分钟/Provider |
| 导出操作 | 5 次/分钟/用户 |

以上为初始配置建议，必须可配置。

限流应考虑反向代理、真实客户端 IP 可信链和多实例部署场景。

---

# 26. 管理后台 API 配置项

建议配置：

```yaml
admin_api:
  enabled: true
  base_path: "/api/v1"

  auth:
    access_token_ttl: 900
    refresh_token_ttl: 604800
    refresh_rotation: true
    max_login_failures: 5
    lock_duration_seconds: 900

  pagination:
    default_page_size: 20
    max_page_size: 100

  request:
    max_body_size: 1048576
    max_timeout_seconds: 30
    max_json_depth: 20

  rate_limit:
    login_per_minute: 5
    query_per_minute: 120
    mutation_per_minute: 30
    provider_test_per_minute: 5

  security:
    require_https: true
    csrf_protection: true
    audit_enabled: true

  idempotency:
    enabled: true
    ttl_seconds: 86400
```

配置要求：

- 环境变量可以覆盖普通配置文件。
- 高优先级安全限制不能被普通管理 API 覆盖。
- 敏感配置不得输出到普通日志。
- Docker 和 Windows 部署应使用统一配置语义。

---

# 27. 管理 API 与 Application 模块边界

管理 API 不得直接执行其他模块的内部逻辑。

| 管理 API | 应调用的 Application 模块 | 不允许的做法 |
|---|---|---|
| Provider API | Provider Application | 直接请求模型接口 |
| Model API | Model Registry Application | 直接修改 Router 内部缓存 |
| API Key API | Auth/API Key Application | 直接写入 Key 表 |
| Prompt API | Prompt Application | Handler 内调用优化器 |
| Router API | Router Application | Handler 内计算模型评分 |
| Pricing API | Cost Application | 直接修改 Usage 账本 |
| Budget API | Budget Application | 直接修改预算余额 |
| Usage API | Usage/Cost Query Service | 直接拼接复杂业务 SQL |
| Task API | Worker/Task Application | 直接修改 Worker 运行状态 |
| Audit API | Audit Application | 直接修改历史审计记录 |
| System API | Config/Platform Application | 直接修改环境变量 |

特别约束：

- Application 是业务编排中心。
- Router 只负责路由决策。
- Provider 只负责执行模型调用。
- Cost 负责成本核算。
- Budget 负责预算预留、提交和释放。
- Quality 负责质量评估。
- 管理 API 不得绕过这些模块直接修改其内部状态。

---

# 28. 测试策略

## 28.1 单元测试

必须覆盖：

- DTO 参数验证。
- 权限判断。
- Tenant 范围判断。
- 状态转换。
- 业务错误映射。
- 分页边界。
- 金额格式校验。
- 版本冲突。
- 幂等 Key 行为。
- 密钥脱敏。
- 配置回滚校验。

## 28.2 Handler 集成测试

每个接口至少测试：

1. 正常请求。
2. 未认证。
3. 无权限。
4. 参数缺失。
5. 参数格式错误。
6. 资源不存在。
7. 重复创建。
8. 版本冲突。
9. 数据库异常。
10. 审计记录是否产生。

## 28.3 权限测试

重点验证：

- 普通用户无法创建管理员。
- 普通用户无法修改自身权限。
- Tenant A 无法访问 Tenant B 数据。
- Viewer 无法修改 Provider。
- Analyst 无法修改 Router 策略。
- 无权限用户不能查看原始 Prompt。
- API Key 管理操作必须有相应权限。
- 禁用用户无法继续使用旧 Refresh Token。

## 28.4 Provider 安全测试

必须测试：

- 非法 URL。
- 非法协议。
- 云元数据地址。
- 未授权内网地址。
- DNS 解析到禁止地址。
- DNS Rebinding 防护。
- 非法重定向。
- 超时。
- 认证失败。
- Secret 不出现在日志和响应中。

## 28.5 幂等测试

场景：

| 场景 | 预期 |
|---|---|
| 相同 Key、相同 Body | 返回原结果 |
| 相同 Key、不同 Body | 409 |
| 相同 Key、执行中 | 返回处理中 |
| 不同 Key、相同 Body | 根据业务创建独立资源 |
| Key 过期 | 按策略重新执行 |

## 28.6 并发测试

至少测试：

- 两个管理员同时更新 Provider。
- 两个管理员同时修改 Router 策略。
- 多个请求同时轮换 API Key。
- 多个请求同时修改预算。
- 用户撤销会话与刷新 Token 并发。
- 预算修改与请求预算预留并发。

必须保证不会发生配置丢失、预算负数或凭证状态不一致。

## 28.7 前后端契约测试

要求：

- 前端 API 类型与 OpenAPI 一致。
- 响应结构一致。
- 枚举值一致。
- 错误码一致。
- 分页字段一致。
- 时间和金额格式一致。

---

# 29. 开发实施任务拆分

## Phase 1：API 基础设施

任务：

1. 创建管理 API 路由组。
2. 实现统一响应 DTO。
3. 实现统一错误处理。
4. 实现 Request ID。
5. 实现请求大小限制。
6. 实现认证中间件。
7. 实现权限中间件。
8. 实现 Tenant 上下文。
9. 实现分页工具。
10. 实现参数校验。
11. 实现审计中间件基础能力。

验收：

- 管理 API 路径统一。
- 所有响应格式统一。
- 所有错误格式统一。
- 未认证请求被拒绝。
- 权限校验生效。
- 请求 ID 可以关联日志。

## Phase 2：认证与用户管理

任务：

1. 登录。
2. 退出。
3. Refresh Token 轮换。
4. 当前用户。
5. 修改密码。
6. 会话管理。
7. 用户查询。
8. 用户创建。
9. 用户状态管理。
10. 内置角色和权限。

验收：

- 登录和退出正常。
- Token 过期和刷新正常。
- 用户禁用后不能继续登录。
- 权限校验有效。
- 会话撤销有效。
- 密码不明文存储。

## Phase 3：Provider 与 Model 管理

任务：

1. Provider 列表。
2. Provider 创建。
3. Provider 修改。
4. Provider 删除或禁用。
5. Provider 测试。
6. Model 注册。
7. Model 修改。
8. Model 能力配置。
9. Model 启停。
10. Model 测试。

验收：

- 能管理 Ollama。
- 能管理 OpenAI Compatible Provider。
- 能管理 DeepSeek。
- 能注册多个模型。
- 能测试 Provider。
- Secret 不会泄露。
- 模型能力可正确提供给 Router。

## Phase 4：API Key 管理

任务：

1. Key 创建。
2. Key 列表。
3. Key 详情。
4. Key 修改。
5. Key 撤销。
6. Key 轮换。
7. Key 使用统计。

验收：

- 完整 Key 只展示一次。
- 数据库不保存明文 Key。
- 撤销后新请求立即失效。
- Tenant 和模型权限有效。

## Phase 5：Prompt 与 Router 策略

任务：

1. Prompt 策略 CRUD。
2. Prompt 策略测试。
3. Prompt 策略版本。
4. Router 策略 CRUD。
5. Router 路由模拟。
6. Router 决策记录查询。

验收：

- 策略修改能生效。
- 策略版本正确。
- Router 硬过滤有效。
- Prompt 优化失败能够回滚。
- 管理操作不绕过 Application。

## Phase 6：成本、预算与 Usage

任务：

1. Pricing 管理。
2. Pricing 版本管理。
3. Budget 管理。
4. Budget 使用情况。
5. Usage 汇总。
6. Usage 明细。
7. Request 详情。
8. Trace 查询。
9. 成本趋势。
10. 成本收益分析。

验收：

- 金额计算精确。
- 历史价格快照不变。
- 预算预留和提交一致。
- Usage 统计口径统一。
- Token 精度标记正确。
- 本地资源成本可以统计。

## Phase 7：系统、任务和审计

任务：

1. 系统信息。
2. 系统健康状态。
3. 系统配置。
4. 配置版本和回滚。
5. Worker 状态。
6. 任务列表。
7. 手动重试。
8. 任务取消。
9. 审计日志。
10. 安全事件。

验收：

- 配置变更可追踪。
- 配置回滚可用。
- Worker 状态正确。
- 任务重试受幂等约束。
- 审计记录不可被普通 API 修改。

## Phase 8：OpenAPI 和质量验收

任务：

1. 完成 OpenAPI 3.1 文件。
2. 对照实际 Handler 检查契约。
3. 完成权限测试。
4. 完成安全测试。
5. 完成并发测试。
6. 完成接口自动化测试。
7. 完成前后端联调。
8. 完成 API 文档发布。

验收：

- 所有已实现接口均有 OpenAPI 定义。
- 所有接口都有正常和异常测试。
- 不存在未授权访问。
- 不存在敏感字段泄露。
- 前端不需要依赖数据库字段。
- API 错误码稳定。

---

# 30. 最终验收标准

## 30.1 功能验收

- [ ] 登录、退出和 Token 刷新正常。
- [ ] 当前用户信息正常。
- [ ] RBAC 权限校验正常。
- [ ] Tenant 数据隔离正常。
- [ ] Dashboard 数据正常。
- [ ] Provider CRUD 正常。
- [ ] Provider 测试正常。
- [ ] Model Registry CRUD 正常。
- [ ] 模型能力配置正常。
- [ ] API Key 创建和撤销正常。
- [ ] API Key 轮换正常。
- [ ] Prompt 策略管理正常。
- [ ] Router 策略管理正常。
- [ ] Router 模拟正常。
- [ ] Pricing 管理正常。
- [ ] Budget 管理正常。
- [ ] Usage 查询正常。
- [ ] Request Trace 查询正常。
- [ ] 系统状态查询正常。
- [ ] Worker 和任务管理正常。
- [ ] 审计日志查询正常。

## 30.2 安全验收

- [ ] 密码安全哈希存储。
- [ ] Access Token 和 Refresh Token 有效期正确。
- [ ] Refresh Token 轮换正常。
- [ ] API Key 不明文存储。
- [ ] Provider Secret 加密存储。
- [ ] Secret 不出现在响应和日志中。
- [ ] 未认证请求无法访问受保护接口。
- [ ] 无权限请求返回 403。
- [ ] Tenant 越权访问被阻止。
- [ ] Provider SSRF 防护有效。
- [ ] 请求大小限制有效。
- [ ] 限流有效。
- [ ] 高风险操作有审计记录。

## 30.3 数据一致性验收

- [ ] 配置更新具备版本控制。
- [ ] 并发更新不会静默覆盖。
- [ ] API Key 轮换具备事务一致性。
- [ ] 预算更新不破坏预留金额。
- [ ] 历史账本不可被管理 API 修改。
- [ ] 历史价格快照保持不变。
- [ ] 审计日志只追加。
- [ ] 删除资源不会破坏历史 Usage。

## 30.4 工程验收

- [ ] Handler 不直接操作数据库。
- [ ] Application Service 负责业务逻辑。
- [ ] Repository 负责数据访问。
- [ ] DTO 与数据库 Entity 分离。
- [ ] 错误码集中维护。
- [ ] OpenAPI 文件完整。
- [ ] 单元测试通过。
- [ ] 集成测试通过。
- [ ] 安全测试通过。
- [ ] 前后端接口联调通过。

---

# 31. AI 编程工具执行约束

AI 编程工具实施本文档时，必须遵循以下要求。

## 31.1 开发前检查

开始开发前必须先检查：

1. 当前项目实际目录结构。
2. 已有数据库模型。
3. 已有 Repository。
4. 已有 Application Service。
5. 已有认证体系。
6. 已有错误处理机制。
7. 已有日志和审计机制。
8. 已有配置加载方式。
9. 已有 OpenAPI 文件。

不得在不了解现有实现的情况下重新创建重复模块。

## 31.2 开发约束

- 不得把业务逻辑写在 Handler 中。
- 不得让 Handler 直接访问数据库。
- 不得返回数据库 Entity。
- 不得在前端实现真正的权限控制。
- 不得返回完整密钥。
- 不得使用浮点数进行成本结算。
- 不得通过普通接口修改历史账本。
- 不得让管理 API 绕过 Budget、Cost、Router、Prompt 等模块。
- 不得在 Provider 测试中绕过 SSRF 防护。
- 不得将未实现的接口返回伪造成功数据。

## 31.3 每个模块交付要求

每个模块完成后必须提供：

1. 实际修改文件清单。
2. API 路由清单。
3. DTO 定义。
4. Application Service 接口。
5. Repository 变更。
6. 数据库迁移文件（如需要）。
7. OpenAPI 更新。
8. 单元测试。
9. 集成测试。
10. 验收结果。
11. 未实现内容和已知问题。

## 31.4 禁止行为

AI 编程工具不得：

- 擅自删除已有业务逻辑。
- 擅自修改数据库历史迁移文件。
- 擅自修改 OpenAI 兼容 API 的行为。
- 擅自改变模块职责。
- 擅自引入另一套认证体系。
- 擅自创建重复的 Provider 或 Model Registry。
- 通过 Mock 数据冒充正式功能。
- 将 TODO 标记当作完成。
- 为通过测试而删除安全检查。

---

# 32. 第一阶段接口完成定义

管理后台 API 第一阶段完成必须同时满足：

1. 认证和权限体系可以实际使用。
2. Provider 可以通过管理接口配置和测试。
3. Model Registry 可以维护模型及其能力。
4. API Key 可以创建、撤销和轮换。
5. Prompt Engine 策略可以管理。
6. Router 策略可以管理和模拟。
7. Pricing 可以维护历史版本。
8. Budget 可以正确查询和配置。
9. Usage 可以查看真实调用记录。
10. Dashboard 可以展示真实统计数据。
11. System API 可以查看运行状态。
12. 审计日志能够追踪关键操作。
13. OpenAPI 契约与实际代码一致。
14. 所有核心接口具备自动化测试。
15. 不存在已知的严重权限绕过和敏感信息泄露问题。

**本文件定义的是管理后台 API 的开发契约。实际实现必须与 ModelFlow AI 的模块边界、数据库设计和核心业务流程保持一致。接口尚未实现时不得返回伪造成功结果；超出第一阶段范围的能力必须明确标注未实现或暂不支持。**

---

**文档结束**