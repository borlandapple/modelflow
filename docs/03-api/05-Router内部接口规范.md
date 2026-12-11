# MF-03-005 Router 路由策略管理 API 详细设计说明书

**项目名称：** ModelFlow AI  
**文档编号：** MF-03-005  
**文档名称：** Router 路由策略管理 API 详细设计说明书  
**版本：** V1.0  
**状态：** 开发基线  
**适用阶段：** 第一阶段  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL  
**接口风格：** RESTful API + JSON  
**基础路径：** `/api/v1`

> **实现状态说明（2026-11-30 校准）**：本文为 V1.0 设计基线，文中示例路径写作 `/api/v1/admin/routing/*`，**实际实现无 `/admin` 中间段**。以 `internal/router/module.go` 的 `mux.Handle` 注册为唯一事实源，真实路径为：`GET /api/v1/routing/decisions`、`.../decisions/count`、`.../decisions/{id}`、`GET /api/v1/routing/strategies`、`PUT .../strategies/{id}`、`GET .../strategies/{id}/versions`、`POST .../strategies/{id}/publish`、`GET/PUT /api/v1/routing/privacy`。鉴权走 HttpOnly Cookie 或 `Authorization: Bearer`。

---

# 1. 文档目的

## 1.1 设计目标

本文定义 ModelFlow AI 中 Router 路由策略管理 API 的接口规范、数据结构、业务逻辑和实现要求。

Router 是 ModelFlow AI 的核心模块之一，负责根据请求任务特征、模型能力、质量表现、调用成本、响应延迟、可靠性、隐私要求和预算约束，选择合适的模型执行请求。

Router 不直接执行模型调用，而是向 Application 返回路由决策结果，由 Application 调用对应的 Provider。

本 API 主要服务于：

- Vue 3 管理后台。
- 管理员策略配置。
- 运维自动化客户端。
- 路由策略测试与模拟。
- 路由决策分析。
- 策略版本发布和回滚。

## 1.2 核心目标

Router 路由策略需要解决以下问题：

1. 如何判断当前任务适合什么模型？
2. 如何排除不具备任务能力的模型？
3. 如何在多个可用模型中进行评分？
4. 如何在质量、成本、速度和可靠性之间进行权衡？
5. 如何满足预算和隐私要求？
6. 如何避免将复杂任务错误分配给低能力模型？
7. 如何在模型异常时选择替代模型？
8. 如何记录模型选择的原因？
9. 如何通过策略模拟降低配置错误风险？
10. 如何验证路由优化是否真正降低单位有效任务成本？

## 1.3 重要设计原则

### 原则一：先硬过滤，再评分

模型必须先满足基本条件，才有资格参与评分。

例如：

- Provider 已启用。
- Model 已启用。
- Provider 健康状态满足要求。
- 模型能力满足任务要求。
- 上下文窗口足够。
- 租户权限允许。
- 隐私策略允许。
- 预算允许。
- 并发资源可用。

不满足硬性条件的模型，不得通过高评分重新进入候选集。

### 原则二：质量优先于单纯 Token 节省

ModelFlow AI 的目标不是单纯选择最便宜的模型，而是在保证任务有效完成的前提下降低成本。

低价模型如果无法完成任务，导致重复调用、质量失败或人工返工，其总成本可能更高。

### 原则三：策略可配置，但必须受约束

允许管理员配置评分权重、模型范围、预算阈值和故障转移策略。

但不允许通过配置绕过：

- Tenant 隔离。
- Provider 禁用状态。
- 模型能力约束。
- 隐私策略。
- 预算硬限制。
- 安全策略。

### 原则四：路由决策必须可解释

每次决策应记录：

- 请求任务类型。
- 任务复杂度。
- 候选模型。
- 被过滤模型及原因。
- 各候选模型评分。
- 最终选择模型。
- 策略版本。
- 决策耗时。
- 决策依据。

### 原则五：策略变更必须版本化

策略修改不能直接覆盖生产环境正在使用的配置。

必须支持：

- 草稿。
- 校验。
- 模拟。
- 发布。
- 回滚。
- 历史版本查询。

### 原则六：Router 不执行模型调用

Router 只输出决策，不直接访问 Provider Adapter 执行模型请求。

实际调用由 Application 负责。

---

# 2. Router 模块边界

## 2.1 Router 的职责

Router 负责：

1. 识别请求的路由模式。
2. 获取请求任务特征。
3. 识别任务复杂度。
4. 获取可用模型列表。
5. 执行硬过滤。
6. 计算候选模型评分。
7. 选择目标模型。
8. 生成备选模型顺序。
9. 返回路由决策结果。
10. 记录决策日志。
11. 根据配置执行路由策略。

Router 不负责：

- 执行模型调用。
- 修改 Provider 密钥。
- 管理 Provider 连接。
- 执行 Prompt 优化。
- 执行最终质量评估。
- 结算模型费用。
- 预留和提交预算。
- 直接重试有副作用的工具调用。
- 决定最终是否向用户返回结果。

上述工作由对应模块负责。

## 2.2 模块关系

```text
                 Gateway
                    |
               Application
                    |
          Request Feature Analysis
                    |
               Prompt Engine
                    |
              Budget Service
                    |
                  Router
                    |
          +---------+---------+
          |         |         |
       Registry   Quality   Cost Data
          |         |         |
          +---------+---------+
                    |
              Hard Filtering
                    |
                Scoring
                    |
              Model Selection
                    |
             Routing Decision
                    |
               Application
                    |
              Provider Service
                    |
                Upstream
```

Router 通过接口读取其他模块的数据，不允许直接操作其他模块的数据库表。

## 2.3 相关文档

| 文档 | 关联内容 |
|---|---|
| MF-01-001 | 系统总体架构 |
| MF-01-002 | 模块边界与职责 |
| MF-01-003 | 核心业务流程与时序 |
| MF-02-001 | 数据库总体设计 |
| MF-02-002 | 核心业务表结构 |
| MF-03-001 | 统一 API 接口规范 |
| MF-03-003 | 管理后台 API |
| MF-03-004 | Provider 管理与模型注册 API |

---

# 3. 路由模式定义

## 3.1 支持的路由模式

第一阶段支持以下模式：

| 模式 | 标识 | 说明 |
|---|---|---|
| 自动路由 | `auto` | 根据任务和策略自动选择模型 |
| 固定模型 | `fixed` | 使用指定模型 |
| 指定别名 | `alias` | 根据模型别名解析模型 |
| 指定 Provider | `provider` | 限定 Provider 范围后选择模型 |

第一阶段默认使用 `auto`。

## 3.2 AUTO 模式

AUTO 是 ModelFlow AI 的核心路由方式。

示例：

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "user",
      "content": "分析过去五年铝价与库存的关系，并建立预测模型。"
    }
  ]
}
```

Router 需要综合判断：

- 任务复杂度。
- 是否需要数学推理。
- 是否需要代码能力。
- 是否需要长上下文。
- 是否需要工具调用。
- 模型质量表现。
- 模型实际成本。
- 模型响应延迟。
- Provider 健康情况。
- 隐私约束。
- 用户预算。

不能简单地将所有请求都路由到本地模型，也不能将所有复杂请求都路由到最贵模型。

## 3.3 Fixed 模式

示例：

```json
{
  "routing_mode": "fixed",
  "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
}
```

规则：

- 指定模型不存在时返回明确错误。
- 指定模型禁用时拒绝执行。
- 指定模型不满足硬性能力要求时拒绝执行。
- 不允许 Router 自动换成其他模型，除非调用方明确允许降级或升级。
- 固定模型模式仍然执行预算、隐私和权限检查。

## 3.4 Alias 模式

示例：

```json
{
  "routing_mode": "alias",
  "model": "local-qwen"
}
```

先通过 Model Registry 解析 Alias，再执行可用性和能力检查。

## 3.5 Provider 模式

示例：

```json
{
  "routing_mode": "provider",
  "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
}
```

在指定 Provider 的模型集合中进行筛选和评分。

如果没有满足要求的模型，应返回无可用候选模型错误，不允许静默扩大到其他 Provider。

---

# 4. 路由策略数据模型

## 4.1 Routing Policy

Routing Policy 是一套完整的路由配置。

示例：

```json
{
  "name": "default-auto-policy",
  "description": "Default automatic routing policy",
  "mode": "auto",
  "enabled": true,
  "weights": {
    "capability": 0.35,
    "quality": 0.25,
    "cost": 0.20,
    "latency": 0.10,
    "reliability": 0.10
  }
}
```

第一阶段默认权重：

| 指标 | 权重 |
|---|---:|
| Capability | 0.35 |
| Quality | 0.25 |
| Cost | 0.20 |
| Latency | 0.10 |
| Reliability | 0.10 |
| 总计 | 1.00 |

以上为初始默认值，不是不可修改的固定算法。

权重允许根据实际业务调整，但必须满足：

- 每个权重大于或等于 0。
- 所有参与计算的权重之和等于 1。
- 至少一个权重大于 0。
- 权重调整必须经过策略校验。
- 权重调整必须有版本记录。

## 4.2 策略状态

```text
draft
validated
published
archived
```

状态转换：

```text
draft
  |
  v
validated
  |
  v
published
  |
  +----> archived
```

发布新版本时，旧版本自动转为历史版本。

回滚时不是删除当前版本，而是创建一个新的发布版本，其配置内容引用目标历史版本。

## 4.3 策略作用域

支持：

```text
system
tenant
user
api_key
```

第一阶段优先实现：

- system：系统默认策略。
- tenant：租户级策略。

user 和 api_key 作用域可预留，不要求第一阶段完整实现。

优先级：

```text
api_key > user > tenant > system
```

仅允许在明确授权的情况下配置更细粒度策略。

---

# 5. 路由策略管理 API

## 5.1 接口总表

| Method | Path | 说明 | 权限 |
|---|---|---|---|
| GET | `/admin/routing/policies` | 策略列表 | routing:read |
| POST | `/admin/routing/policies` | 创建策略 | routing:create |
| GET | `/admin/routing/policies/{id}` | 策略详情 | routing:read |
| PATCH | `/admin/routing/policies/{id}` | 修改策略草稿 | routing:update |
| DELETE | `/admin/routing/policies/{id}` | 删除策略 | routing:delete |
| POST | `/admin/routing/policies/{id}/validate` | 校验策略 | routing:validate |
| POST | `/admin/routing/policies/{id}/simulate` | 模拟路由 | routing:simulate |
| POST | `/admin/routing/policies/{id}/publish` | 发布策略 | routing:publish |
| POST | `/admin/routing/policies/{id}/rollback` | 回滚策略 | routing:rollback |
| GET | `/admin/routing/policies/{id}/versions` | 版本列表 | routing:read |
| GET | `/admin/routing/policies/{id}/versions/{version}` | 查看版本 | routing:read |
| GET | `/admin/routing/active` | 当前生效策略 | routing:read |

## 5.2 创建策略

接口：

```http
POST /api/v1/admin/routing/policies
```

请求：

```json
{
  "name": "default-auto-policy",
  "description": "Default automatic routing policy",
  "scope": "tenant",
  "mode": "auto",
  "weights": {
    "capability": 0.35,
    "quality": 0.25,
    "cost": 0.20,
    "latency": 0.10,
    "reliability": 0.10
  },
  "constraints": {
    "max_estimated_cost": "0.10",
    "currency": "USD",
    "max_latency_ms": 30000,
    "min_quality_score": 0.70,
    "require_healthy_provider": true,
    "allow_degraded_provider": false,
    "allow_local_models": true,
    "allow_cloud_models": true
  },
  "fallback": {
    "enabled": true,
    "max_attempts": 2,
    "allow_upgrade": true,
    "allow_downgrade": false
  }
}
```

字段定义：

| 字段 | 类型 | 说明 |
|---|---|---|
| name | string | 策略名称 |
| description | string | 描述 |
| scope | string | 作用域 |
| mode | string | 路由模式 |
| weights | object | 评分权重 |
| constraints | object | 路由约束 |
| fallback | object | 故障转移配置 |

创建规则：

1. 策略名称在同一作用域内唯一。
2. 创建后状态为 draft。
3. 创建策略不自动生效。
4. 权重必须通过基础格式校验。
5. 货币必须是受支持的币种。
6. 金额使用十进制字符串。
7. 所有配置必须进行服务端校验。
8. Tenant ID 从认证上下文获取。
9. 创建操作写入审计日志。

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "name": "default-auto-policy",
    "scope": "tenant",
    "mode": "auto",
    "status": "draft",
    "version": 1,
    "created_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

## 5.3 查询策略列表

接口：

```http
GET /api/v1/admin/routing/policies
```

查询参数：

```text
?page=1
&page_size=20
&scope=tenant
&status=published
&mode=auto
&keyword=default
```

响应：

```json
{
  "data": [
    {
      "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "name": "default-auto-policy",
      "scope": "tenant",
      "mode": "auto",
      "status": "published",
      "version": 3,
      "is_active": true,
      "updated_at": "2026-11-14T05:30:00Z"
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

## 5.4 查询策略详情

接口：

```http
GET /api/v1/admin/routing/policies/{id}
```

响应必须包含：

- 基本信息。
- 当前版本。
- 策略状态。
- 权重。
- 约束。
- 候选模型范围。
- 故障转移配置。
- 发布信息。
- 创建和修改时间。

不能只返回策略名称和 ID。

## 5.5 修改策略

接口：

```http
PATCH /api/v1/admin/routing/policies/{id}
```

请求：

```json
{
  "description": "Updated automatic routing policy",
  "weights": {
    "capability": 0.40,
    "quality": 0.25,
    "cost": 0.20,
    "latency": 0.05,
    "reliability": 0.10
  },
  "constraints": {
    "max_latency_ms": 25000,
    "min_quality_score": 0.75
  }
}
```

规则：

1. 只允许修改 draft。
2. published 版本不可直接覆盖。
3. 修改已发布策略时，应创建新的草稿版本。
4. 修改时必须执行版本检查。
5. 未传入字段保持原值。
6. 显式传入 null 的字段按对应字段定义处理。
7. 修改操作记录审计。
8. 不能通过策略修改绕过系统级安全限制。

---

# 6. 路由策略配置结构

## 6.1 权重配置

```json
{
  "weights": {
    "capability": 0.35,
    "quality": 0.25,
    "cost": 0.20,
    "latency": 0.10,
    "reliability": 0.10
  }
}
```

评分采用归一化后的 0～1 数值。

总评分：

\[
S(m)=\sum_{i=1}^{n} w_i \cdot s_i(m)
\]

其中：

- \(m\)：候选模型。
- \(w_i\)：指标权重。
- \(s_i(m)\)：模型在该指标上的归一化得分。
- \(S(m)\)：模型最终评分。

如果某个指标数据缺失：

- 不能自动将其当作满分。
- 必须按照策略指定的缺失数据规则处理。
- 必须记录该指标是否使用估算值。
- 对关键指标缺失的模型，可直接排除。

第一阶段建议：能力、预算、隐私和硬性约束不得通过缺失值处理绕过。

## 6.2 Capability 评分

Capability 表示模型对当前任务的适配程度。

示例任务：

```json
{
  "task_type": "code_generation",
  "requirements": {
    "chat": true,
    "function_calling": false,
    "vision": false,
    "long_context": false
  }
}
```

能力评分应综合：

- 必需能力满足情况。
- 模型任务类型匹配情况。
- 上下文窗口余量。
- 最大输出 Token 限制。
- 结构化输出支持情况。

必需能力未满足时直接过滤，而不是降低评分。

## 6.3 Quality 评分

Quality 表示模型在相似任务上的历史质量表现。

可使用：

- 结构验证通过率。
- 语义评估得分。
- 任务完成率。
- 用户反馈。
- 重试率。
- 人工修正率。

第一阶段可以使用简化质量评分：

\[
Q=0.4Q_{success}+0.3Q_{semantic}+0.2Q_{structure}+0.1Q_{feedback}
\]

以上是初始建议权重，实际启用前应根据测试数据校准。

注意：

- 不同任务类型应分别统计质量。
- 新模型没有历史数据时不能默认满分。
- 小样本数据需要降低置信度。
- 质量数据过期时应降低可信度。
- Quality 模块负责评估，Router 只读取结果。

## 6.4 Cost 评分

Cost 表示完成当前任务的预计成本竞争力。

不能只比较输入 Token 单价。

应估算：

\[
C_{total}=C_{input}+C_{output}+C_{cache}+C_{retry}+C_{optimization}
\]

其中：

- 输入费用。
- 输出费用。
- 缓存费用。
- 预期重试费用。
- Prompt 优化器费用。

对于本地模型：

\[
C_{local}=C_{electricity}+C_{hardware}+C_{maintenance}
\]

本地模型成本不能直接设为零。

Cost 评分建议采用相对成本归一化：

\[
S_{cost}(m)=\frac{C_{min}}{\max(C_m,C_{min})}
\]

其中 \(C_{min}\) 为当前候选集中的最低可比较成本。

当所有模型成本都缺失时，不得假定所有模型成本相同并赋予满分，应使用配置明确的未知成本策略。

## 6.5 Latency 评分

Latency 表示预计响应时间竞争力。

参考指标：

- 最近请求平均延迟。
- P50。
- P95。
- Provider 当前负载。
- 模型排队时间。
- 历史相同任务类型延迟。

建议优先使用 P95 作为延迟风险指标。

\[
S_{latency}(m)=\frac{L_{min}}{\max(L_m,L_{min})}
\]

没有历史数据时，使用模型或 Provider 的初始估算值，并标记为 estimated。

## 6.6 Reliability 评分

Reliability 表示模型和 Provider 的运行可靠性。

参考：

- 请求成功率。
- 超时率。
- 429 限流率。
- 5xx 错误率。
- 连续失败次数。
- 最近健康检查结果。

可采用：

\[
R=1-\left(
w_t E_{timeout}+
w_r E_{rateLimit}+
w_s E_{server}
\right)
\]

所有输入必须归一化，且结果限制在 0～1。

Provider 被硬性判定为 unhealthy 时，不能通过 Reliability 评分重新进入候选集。

---

# 7. 路由硬过滤 API

## 7.1 设计说明

硬过滤属于 Router 核心算法，不是管理员可以随意关闭的普通评分条件。

策略管理 API 允许查看和配置部分过滤参数，但不能关闭系统级安全过滤。

## 7.2 过滤条件

| 条件 | 是否允许配置关闭 | 说明 |
|---|---|---|
| Provider 启用 | 否 | 禁用 Provider 不可调用 |
| Model 启用 | 否 | 禁用模型不可调用 |
| Tenant 权限 | 否 | 必须隔离 |
| 必需能力 | 否 | 不满足必须过滤 |
| 隐私约束 | 否 | 不满足必须过滤 |
| 预算硬限制 | 否 | 超预算必须阻止 |
| 上下文窗口 | 否 | 超过限制必须过滤 |
| Provider 健康 | 部分 | 可配置是否允许 degraded |
| 模型延迟阈值 | 是 | 可配置软阈值或硬阈值 |
| 模型成本阈值 | 是 | 可配置预算约束 |

## 7.3 过滤原因枚举

```text
provider_disabled
model_disabled
provider_unhealthy
provider_auth_failed
capability_not_supported
context_window_exceeded
output_limit_exceeded
privacy_policy_denied
budget_exceeded
permission_denied
concurrency_limit_exceeded
latency_limit_exceeded
cost_limit_exceeded
model_not_found
provider_not_found
```

过滤结果必须记录具体原因。

---

# 8. 候选模型管理 API

## 8.1 查询候选模型

接口：

```http
GET /api/v1/admin/routing/candidates
```

查询参数：

```text
task_type=code_generation
&require_chat=true
&require_function_calling=false
&max_context_tokens=16000
&max_estimated_cost=0.10
```

该接口用于管理后台查看符合指定条件的候选模型，不直接产生生产路由决策。

响应：

```json
{
  "data": [
    {
      "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "model_name": "deepseek-chat",
      "eligible": true,
      "capability_score": 0.95,
      "quality_score": 0.88,
      "estimated_cost": "0.012",
      "estimated_latency_ms": 1200,
      "reliability_score": 0.99
    }
  ],
  "request_id": "request-id"
}
```

注意：

候选模型列表只是某个查询条件下的评估结果，不能替代实际请求执行时的实时过滤。

## 8.2 查询模型评分详情

接口：

```http
GET /api/v1/admin/routing/candidates/{model_id}/score
```

查询参数：

```text
task_type=code_generation
&policy_id=uuid
```

响应：

```json
{
  "data": {
    "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "total_score": 0.91,
    "scores": {
      "capability": 0.95,
      "quality": 0.88,
      "cost": 0.90,
      "latency": 0.85,
      "reliability": 0.99
    },
    "weights": {
      "capability": 0.35,
      "quality": 0.25,
      "cost": 0.20,
      "latency": 0.10,
      "reliability": 0.10
    },
    "data_quality": {
      "quality": "historical",
      "latency": "historical",
      "cost": "estimated",
      "reliability": "historical"
    }
  },
  "request_id": "request-id"
}
```

所有分值必须来自实际计算或真实数据，不允许为填充界面而生成虚构分数。

---

# 9. 路由策略校验 API

## 9.1 接口

```http
POST /api/v1/admin/routing/policies/{id}/validate
```

用途：

在策略发布前检查配置是否合法、模型范围是否合理、是否存在明显冲突。

## 9.2 请求

```json
{
  "check_models": true,
  "check_weights": true,
  "check_constraints": true,
  "check_fallback": true
}
```

## 9.3 响应

```json
{
  "data": {
    "valid": true,
    "policy_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "version": 2,
    "checks": [
      {
        "name": "weights",
        "status": "passed",
        "message": "Weight sum equals 1.0"
      },
      {
        "name": "model_candidates",
        "status": "passed",
        "message": "Eligible model candidates exist"
      },
      {
        "name": "fallback",
        "status": "warning",
        "message": "Only one fallback model is configured"
      }
    ],
    "errors": [],
    "warnings": [
      "Only one fallback model is configured"
    ]
  },
  "request_id": "request-id"
}
```

## 9.4 校验规则

必须检查：

1. 权重总和。
2. 权重范围。
3. 预算配置。
4. 最大延迟配置。
5. 模型范围。
6. 候选模型数量。
7. Provider 状态。
8. 模型能力。
9. 故障转移配置。
10. 隐私约束。
11. 租户权限。
12. 模型价格是否缺失。
13. 质量数据是否可用。
14. 评分指标是否存在全部缺失的情况。

校验失败时不能发布。

Warning 不一定阻止发布，但必须明确提示管理员。

---

# 10. 路由模拟 API

## 10.1 设计目标

路由模拟用于在不实际调用模型的情况下，验证策略会如何选择模型。

管理人员可以通过模拟回答以下问题：

- 某类任务会选择哪个模型？
- 哪些模型会被过滤？
- 为什么选择某个模型？
- 修改权重后结果是否变化？
- 当前预算是否足够？
- 某个 Provider 不可用时会选择谁？

模拟接口不得默认产生真实模型调用费用。

## 10.2 接口

```http
POST /api/v1/admin/routing/policies/{id}/simulate
```

权限：

```text
routing:simulate
```

## 10.3 请求结构

```json
{
  "task": {
    "task_type": "code_generation",
    "complexity": "medium",
    "estimated_input_tokens": 8000,
    "estimated_output_tokens": 2000,
    "requirements": {
      "chat": true,
      "streaming": false,
      "function_calling": false,
      "vision": false,
      "json_mode": false
    }
  },
  "constraints": {
    "max_cost": "0.05",
    "currency": "USD",
    "max_latency_ms": 30000,
    "privacy_level": "standard"
  },
  "simulation_options": {
    "include_filtered_models": true,
    "include_score_breakdown": true,
    "use_current_health": true,
    "use_current_pricing": true
  }
}
```

字段说明：

| 字段 | 说明 |
|---|---|
| task_type | 任务类型 |
| complexity | 任务复杂度 |
| estimated_input_tokens | 预计输入 Token |
| estimated_output_tokens | 预计输出 Token |
| requirements | 能力要求 |
| max_cost | 单次预计成本限制 |
| max_latency_ms | 延迟上限 |
| privacy_level | 隐私等级 |
| include_filtered_models | 是否返回被过滤模型 |
| include_score_breakdown | 是否返回评分详情 |

复杂度：

```text
trivial
simple
medium
complex
```

预期输出 Token 默认分别为 80 / 200 / 500 / 1500，路由策略可覆盖；复杂度的 0–100 加权分与置信度随决策一并返回，用于解释权重调整。

隐私等级：

```text
standard
sensitive
restricted
```

具体隐私等级定义由安全策略文档统一维护。

## 10.4 模拟响应

```json
{
  "data": {
    "simulation_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "policy_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "policy_version": 2,
    "selected_model": {
      "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "model_name": "deepseek-chat",
      "total_score": 0.91,
      "estimated_cost": "0.012",
      "estimated_latency_ms": 1200
    },
    "alternatives": [
      {
        "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
        "model_name": "qwen3.5:9b",
        "total_score": 0.87,
        "estimated_cost": "0.004",
        "estimated_latency_ms": 2500
      }
    ],
    "filtered_models": [
      {
        "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
        "model_name": "vision-model",
        "reasons": [
          "capability_not_supported"
        ]
      }
    ],
    "score_breakdown": {
      "capability": 0.95,
      "quality": 0.88,
      "cost": 0.90,
      "latency": 0.85,
      "reliability": 0.99
    },
    "explanation": [
      "Selected model satisfies all required capabilities",
      "Estimated cost is within configured limit",
      "Provider health status is acceptable"
    ],
    "execution_performed": false
  },
  "request_id": "request-id"
}
```

## 10.5 模拟约束

1. 默认不调用上游模型。
2. 不产生真实模型费用。
3. 使用当前模型注册信息。
4. 使用当前价格版本。
5. 可以使用当前健康状态。
6. 模拟结果必须标记数据来源和估算状态。
7. 模拟结果不能保证实际执行时一定选择相同模型。
8. 如果模型状态在模拟后发生变化，实际请求必须重新执行硬过滤。
9. 模拟不得绕过租户权限。
10. 模拟请求中的 Prompt 文本应最小化保存，默认不持久化原文。

## 10.6 模拟与真实路由的区别

| 项目 | 模拟 | 实际路由 |
|---|---|---|
| 是否调用模型 | 否 | 是，由 Application 调用 |
| 是否预留预算 | 否 | 是 |
| 是否产生实际成本 | 否 | 可能产生 |
| 是否读取健康状态 | 是 | 是 |
| 是否读取价格 | 是 | 是 |
| 是否保证最终模型一致 | 否 | 以执行时决策为准 |
| 是否写路由决策记录 | 模拟记录 | 正式决策记录 |

---

# 11. 策略发布与回滚 API

## 11.1 发布策略

接口：

```http
POST /api/v1/admin/routing/policies/{id}/publish
```

请求：

```json
{
  "expected_version": 2,
  "publish_note": "Adjust quality and cost weights"
}
```

发布流程：

```text
Draft
  |
  v
Validate
  |
  v
Check Candidate Models
  |
  v
Check Policy Constraints
  |
  v
Create Immutable Version
  |
  v
Atomic Activate
  |
  v
Notify Router Cache
```

发布前检查：

1. 策略校验通过。
2. 至少存在一个可用候选模型，或明确允许策略暂时没有候选模型。
3. 权重合法。
4. 预算配置合法。
5. 隐私约束合法。
6. 故障转移配置合法。
7. 发布者具备权限。
8. 当前版本与预期版本一致。

响应：

```json
{
  "data": {
    "policy_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "version": 3,
    "status": "published",
    "published_at": "2026-11-14T05:30:00Z",
    "published_by": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "active": true
  },
  "request_id": "request-id"
}
```

## 11.2 发布事务

发布策略必须保证原子性。

建议事务：

1. 锁定策略记录。
2. 检查版本。
3. 再次执行必要校验。
4. 创建不可变版本快照。
5. 更新 Active Policy 指针。
6. 记录审计。
7. 写入配置变更事件 Outbox。
8. 提交事务。

Router 缓存更新失败时，应通过 Outbox 或后台任务重试。

不能出现数据库已经发布新版本，但不同实例长期使用不一致版本的情况。

## 11.3 查询当前策略

接口：

```http
GET /api/v1/admin/routing/active
```

响应：

```json
{
  "data": {
    "policy_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "policy_name": "default-auto-policy",
    "version": 3,
    "scope": "tenant",
    "mode": "auto",
    "published_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

## 11.4 查询策略版本

接口：

```http
GET /api/v1/admin/routing/policies/{id}/versions
```

响应：

```json
{
  "data": [
    {
      "version": 3,
      "status": "published",
      "published_by": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "published_at": "2026-11-14T05:30:00Z",
      "publish_note": "Adjust weights"
    },
    {
      "version": 2,
      "status": "archived",
      "published_at": "2026-11-13T05:30:00Z"
    }
  ]
}
```

## 11.5 回滚策略

接口：

```http
POST /api/v1/admin/routing/policies/{id}/rollback
```

请求：

```json
{
  "target_version": 2,
  "reason": "New policy reduced quality"
}
```

回滚规则：

- 不删除当前版本。
- 不覆盖历史版本。
- 根据目标历史版本生成新的发布版本。
- 保留完整审计记录。
- 回滚后更新 Router 缓存。
- 记录回滚操作者和原因。

例如：

```text
当前版本：V3
目标回滚：V2

回滚后：
V4 = V2 配置内容的新版本
```

---

# 12. 故障转移与升级策略 API

## 12.1 设计目标

当选定模型无法完成请求时，Application 可以根据路由决策结果和业务状态，重新请求 Router 选择其他候选模型。

但不能将故障转移等同于无条件重试。

必须考虑：

- 是否已经向用户输出内容。
- 是否已经执行工具调用。
- 是否具有幂等性。
- 是否已经产生费用。
- 当前预算是否允许继续调用。
- 是否满足升级或降级策略。

## 12.2 故障转移配置

示例：

```json
{
  "fallback": {
    "enabled": true,
    "max_attempts": 2,
    "allow_upgrade": true,
    "allow_downgrade": false,
    "retry_on": [
      "timeout",
      "rate_limit",
      "provider_unavailable"
    ],
    "exclude_failed_model": true,
    "exclude_failed_provider": false
  }
}
```

字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| enabled | boolean | 是否启用 |
| max_attempts | integer | 最大尝试次数 |
| allow_upgrade | boolean | 是否允许升级到更高能力模型 |
| allow_downgrade | boolean | 是否允许降级 |
| retry_on | array | 可触发重新路由的错误 |
| exclude_failed_model | boolean | 是否排除失败模型 |
| exclude_failed_provider | boolean | 是否排除失败 Provider |

## 12.3 故障转移错误分类

建议：

```text
timeout
rate_limit
provider_unavailable
authentication_error
model_not_found
invalid_request
context_length_exceeded
content_policy_error
tool_execution_error
unknown
```

处理规则：

| 错误类型 | 默认是否允许重新路由 |
|---|---|
| timeout | 满足安全条件时允许 |
| rate_limit | 满足安全条件时允许 |
| provider_unavailable | 允许 |
| authentication_error | 默认不重复尝试相同 Provider |
| model_not_found | 不重复尝试相同模型 |
| invalid_request | 不允许盲目切换模型 |
| context_length_exceeded | 可重新选择更大上下文模型或重新压缩 |
| content_policy_error | 不允许通过切换模型绕过安全策略 |
| tool_execution_error | 由 Application 根据工具幂等性处理 |
| unknown | 默认不自动重试 |

## 12.4 获取备选模型

内部接口：

```go
type FallbackRequest struct {
    TenantID          uuid.UUID
    OriginalDecision  uuid.UUID
    FailedModelID     uuid.UUID
    FailedProviderID  uuid.UUID
    ErrorCategory     string
    Attempt           int
    AlreadyStreamed   bool
    ToolSideEffect    bool
    Idempotent        bool
}

type FallbackDecision struct {
    Allowed           bool
    SelectedModelID   *uuid.UUID
    Reason            string
    RequiresBudget    bool
}
```

关键限制：

1. 已经输出可见流式内容后，禁止直接拼接其他模型的输出。
2. 已执行非幂等工具调用后，不能无条件重新执行。
3. 切换模型前必须重新执行预算预留或增量预算检查。
4. 原调用已经产生的费用不能被忽略。
5. 质量失败后的升级由 Application 根据 Quality 结果决定，Router 负责提供候选模型排序。
6. 不允许 Router 自己调用模型验证结果。

## 12.5 管理接口

获取策略：

```http
GET /api/v1/admin/routing/policies/{id}/fallback
```

修改策略：

```http
PATCH /api/v1/admin/routing/policies/{id}/fallback
```

修改后的策略必须重新校验并在发布后生效。

---

# 13. 路由决策日志 API

## 13.1 设计目标

路由决策日志用于分析：

- 为什么选择这个模型？
- 为什么没有选择更便宜的模型？
- 哪些模型被过滤？
- 选择是否符合预期？
- 策略是否导致成本增加？
- 是否存在模型质量退化？
- 是否发生故障转移？

## 13.2 查询接口

```http
GET /api/v1/admin/routing/decisions
```

查询参数：

```text
?page=1
&page_size=20
&start_time=2026-11-01T00:00:00Z
&end_time=2026-11-14T00:00:00Z
&model_id=uuid
&provider_id=uuid
&task_type=code_generation
&status=success
```

建议最大查询时间范围：

- 普通查询：31 天。
- 大范围查询：通过异步导出任务执行。

## 13.3 决策详情

```http
GET /api/v1/admin/routing/decisions/{id}
```

响应：

```json
{
  "data": {
    "id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "request_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "policy_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "policy_version": 3,
    "task_type": "code_generation",
    "complexity": "medium",
    "selected_model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "selected_provider_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "selected_score": 0.91,
    "decision_latency_ms": 12,
    "candidate_count": 3,
    "filtered_count": 2,
    "fallback": false,
    "status": "success",
    "created_at": "2026-11-14T05:30:00Z"
  },
  "request_id": "request-id"
}
```

## 13.4 决策评分详情

接口：

```http
GET /api/v1/admin/routing/decisions/{id}/breakdown
```

响应：

```json
{
  "data": {
    "decision_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
    "candidates": [
      {
        "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
        "eligible": true,
        "scores": {
          "capability": 0.95,
          "quality": 0.88,
          "cost": 0.90,
          "latency": 0.85,
          "reliability": 0.99
        },
        "weights": {
          "capability": 0.35,
          "quality": 0.25,
          "cost": 0.20,
          "latency": 0.10,
          "reliability": 0.10
        },
        "total_score": 0.91,
        "estimated_cost": "0.012",
        "estimated_latency_ms": 1200,
        "data_sources": {
          "quality": "historical",
          "cost": "pricing_snapshot",
          "latency": "historical"
        }
      },
      {
        "model_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
        "eligible": false,
        "filtered_reasons": [
          "context_window_exceeded"
        ]
      }
    ]
  },
  "request_id": "request-id"
}
```

## 13.5 决策日志数据保护

决策日志默认不保存完整 Prompt 内容。

需要关联请求日志时，使用 request_id 或其他内部关联 ID。

涉及 Prompt 原文、工具参数、敏感业务数据的查看必须使用独立权限，并受 MF-03-003 和安全设计文档约束。

---

# 14. 路由统计 API

## 14.1 路由概览

接口：

```http
GET /api/v1/admin/routing/statistics/overview
```

查询参数：

```text
start_time=2026-11-01T00:00:00Z
end_time=2026-11-14T00:00:00Z
```

响应：

```json
{
  "data": {
    "total_requests": 10000,
    "successful_requests": 9850,
    "failed_requests": 150,
    "routing_success_rate": 0.985,
    "average_decision_latency_ms": 15,
    "fallback_count": 120,
    "unique_models_used": 8,
    "period": {
      "start": "2026-11-01T00:00:00Z",
      "end": "2026-11-14T00:00:00Z"
    }
  },
  "request_id": "request-id"
}
```

## 14.2 按模型统计

接口：

```http
GET /api/v1/admin/routing/statistics/by-model
```

建议返回：

- 模型调用次数。
- 路由选择次数。
- 请求成功率。
- 平均延迟。
- P95 延迟。
- 平均成本。
- 质量评分。
- 故障转移次数。
- 预算拒绝次数。

## 14.3 按任务类型统计

接口：

```http
GET /api/v1/admin/routing/statistics/by-task
```

任务类型：

```text
general_chat
code_generation
code_analysis
reasoning
summarization
translation
structured_output
data_analysis
vision
embedding
unknown
```

任务类型是系统内部分类，不代表每个 Provider 都支持所有任务类型。

## 14.4 路由成本效果分析

接口：

```http
GET /api/v1/admin/routing/statistics/cost-effectiveness
```

核心指标：

\[
CostPerEffectiveTask=
\frac{TotalModelCost+OptimizationCost+RetryCost}
{EffectiveCompletedTasks}
\]

需要与固定模型基准组比较。

建议返回：

```json
{
  "data": {
    "period": {
      "start": "2026-11-01T00:00:00Z",
      "end": "2026-11-14T00:00:00Z"
    },
    "auto_routing": {
      "effective_tasks": 1000,
      "total_cost": "25.50",
      "cost_per_effective_task": "0.0255"
    },
    "baseline": {
      "effective_tasks": 1000,
      "total_cost": "34.00",
      "cost_per_effective_task": "0.0340"
    },
    "cost_reduction_rate": 0.25,
    "quality_difference": -0.01,
    "sample_size": 1000,
    "confidence": "provisional"
  },
  "request_id": "request-id"
}
```

说明：

- 这是统计结构示例，不是实际收益承诺。
- 真实数据必须来自 Usage Ledger、Quality 评估和任务完成记录。
- 对照组应尽量使用相同任务分布。
- 不能仅比较 Token 单价或平均调用费用。
- 有效任务必须有统一定义。
- 样本不足时应标记为 provisional。

---

# 15. 路由决策内部接口

## 15.1 RouteRequest

```go
type RouteRequest struct {
    RequestID       uuid.UUID
    TenantID        uuid.UUID
    UserID          *uuid.UUID

    RoutingMode     RoutingMode
    RequestedModel  string
    FixedModelID    *uuid.UUID
    ProviderID      *uuid.UUID

    Task            TaskProfile
    Requirements    ModelRequirements
    PrivacyLevel    PrivacyLevel

    InputTokens     int64
    OutputTokens    int64

    BudgetContext   BudgetContext
    Stream          bool

    ExcludedModels  []uuid.UUID
}
```

## 15.2 TaskProfile

```go
type TaskProfile struct {
    TaskType        string
    Complexity      TaskComplexity
    EstimatedTokens int64

    NeedsReasoning  bool
    NeedsCode       bool
    NeedsVision     bool
    NeedsTools      bool
    NeedsJSON       bool

    Confidence      float64
}
```

## 15.3 ModelRequirements

```go
type ModelRequirements struct {
    Chat             bool
    Streaming        bool
    FunctionCalling  bool
    JSONMode         bool
    Vision           bool
    Embedding        bool
    LongContext      bool
}
```

## 15.4 RouteDecision

```go
type RouteDecision struct {
    DecisionID      uuid.UUID
    RequestID       uuid.UUID

    PolicyID        uuid.UUID
    PolicyVersion   int64

    SelectedModel   ModelReference
    Alternatives    []ModelReference

    ScoreBreakdown  []ModelScore
    FilteredModels  []FilteredModel

    EstimatedCost   Money
    EstimatedLatency time.Duration

    DecisionReason  []string
    CreatedAt       time.Time
}
```

## 15.5 ModelScore

```go
type ModelScore struct {
    ModelID         uuid.UUID

    CapabilityScore float64
    QualityScore    float64
    CostScore       float64
    LatencyScore    float64
    ReliabilityScore float64

    TotalScore      float64

    DataConfidence  map[string]string
}
```

## 15.6 FilteredModel

```go
type FilteredModel struct {
    ModelID uuid.UUID
    Reasons []string
}
```

## 15.7 Router 接口

```go
type Router interface {
    Route(
        ctx context.Context,
        req RouteRequest,
    ) (*RouteDecision, error)

    Simulate(
        ctx context.Context,
        req RouteRequest,
        policy RoutingPolicy,
    ) (*RouteSimulation, error)

    ValidatePolicy(
        ctx context.Context,
        policy RoutingPolicy,
    ) (*PolicyValidationResult, error)
}
```

---

# 16. Go 目录结构

建议目录：

```text
internal/
└── router/
    ├── domain/
    │   ├── policy.go
    │   ├── policy_version.go
    │   ├── weights.go
    │   ├── constraints.go
    │   ├── task_profile.go
    │   ├── route_request.go
    │   ├── route_decision.go
    │   ├── model_score.go
    │   └── errors.go
    │
    ├── service/
    │   ├── router_service.go
    │   ├── policy_service.go
    │   ├── policy_validator.go
    │   ├── candidate_filter.go
    │   ├── scoring_service.go
    │   ├── fallback_service.go
    │   ├── simulation_service.go
    │   └── statistics_service.go
    │
    ├── repository/
    │   ├── policy_repository.go
    │   ├── decision_repository.go
    │   └── version_repository.go
    │
    ├── handler/
    │   ├── policy_handler.go
    │   ├── simulation_handler.go
    │   ├── decision_handler.go
    │   └── statistics_handler.go
    │
    └── ports/
        ├── model_registry.go
        ├── quality_provider.go
        ├── cost_estimator.go
        ├── health_provider.go
        ├── budget_provider.go
        └── event_publisher.go
```

---

# 17. 依赖接口定义

Router 不能直接依赖其他模块的 Repository。

建议通过接口获取数据。

## 17.1 Model Registry

```go
type ModelRegistryPort interface {
    ListAvailableModels(
        ctx context.Context,
        tenantID uuid.UUID,
    ) ([]ModelCandidate, error)

    GetModel(
        ctx context.Context,
        tenantID uuid.UUID,
        modelID uuid.UUID,
    ) (*ModelCandidate, error)
}
```

## 17.2 Quality

```go
type QualityProvider interface {
    GetQualityProfile(
        ctx context.Context,
        tenantID uuid.UUID,
        modelID uuid.UUID,
        taskType string,
    ) (*QualityProfile, error)
}
```

## 17.3 Cost

```go
type CostEstimator interface {
    EstimateCost(
        ctx context.Context,
        modelID uuid.UUID,
        inputTokens int64,
        outputTokens int64,
    ) (*CostEstimate, error)
}
```

## 17.4 Health

```go
type HealthProvider interface {
    GetProviderHealth(
        ctx context.Context,
        providerID uuid.UUID,
    ) (*ProviderHealth, error)

    GetModelHealth(
        ctx context.Context,
        modelID uuid.UUID,
    ) (*ModelHealth, error)
}
```

## 17.5 Budget

```go
type BudgetProvider interface {
    CheckAvailable(
        ctx context.Context,
        tenantID uuid.UUID,
        estimatedCost Money,
    ) (*BudgetCheckResult, error)
}
```

注意：

Budget 模块负责原子预留、提交和释放。

Router 的预算检查只是路由候选过滤和估算，不得代替 Budget 的原子预留。

---

# 18. 路由缓存设计

## 18.1 缓存目标

降低每次路由决策对数据库的访问压力。

可以缓存：

- 当前生效策略。
- 模型基本信息。
- Provider 基本信息。
- 模型能力。
- 模型价格快照。
- 部分健康状态。

不应长期缓存：

- 用户剩余预算。
- 实时并发配额。
- 高时效性健康异常。
- 当前请求的实际 Token 使用量。

## 18.2 缓存更新

策略发布、模型启用禁用、Provider 启用禁用、模型能力修改、价格变更时，应发布配置变更事件。

建议事件：

```text
routing.policy.published
provider.updated
provider.disabled
provider.enabled
model.updated
model.disabled
model.enabled
model.pricing.updated
```

事件内容至少包含：

```json
{
  "event_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "event_type": "routing.policy.published",
  "tenant_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "resource_id": "0193f8c2-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "version": 3,
  "occurred_at": "2026-11-14T05:30:00Z"
}
```

## 18.3 缓存一致性

建议：

- 策略配置缓存 TTL：60 秒。
- 模型配置缓存 TTL：60 秒。
- 健康状态缓存 TTL：10～30 秒。
- 价格缓存 TTL：5 分钟。

上述值为初始建议，需要通过性能测试调整。

收到配置事件时主动失效对应缓存。

缓存更新失败时，Router 必须能够回源读取数据库或使用受控的最新有效配置，不能无限使用旧策略。

---

# 19. 路由算法执行流程

## 19.1 完整流程

```text
Receive RouteRequest
        |
        v
Resolve Routing Mode
        |
        v
Load Active Policy
        |
        v
Analyze Task Profile
        |
        v
Load Candidate Models
        |
        v
Hard Filtering
        |
        +---- No Candidate ----> ROUTE_NO_CANDIDATE
        |
        v
Collect Quality / Cost / Latency / Reliability
        |
        v
Normalize Scores
        |
        v
Calculate Weighted Score
        |
        v
Sort Candidates
        |
        v
Generate Alternatives
        |
        v
Persist Decision
        |
        v
Return RouteDecision
```

## 19.2 候选模型过滤顺序

建议按照以下顺序：

1. Tenant 范围。
2. Provider 启用状态。
3. Model 启用状态。
4. Provider 健康状态。
5. Model 健康状态。
6. 模型权限。
7. 必需能力。
8. 上下文窗口。
9. 最大输出 Token。
10. 隐私约束。
11. 预算硬约束。
12. 最大延迟硬约束。
13. 最大成本硬约束。
14. 并发资源约束。

每一步过滤均记录原因。

## 19.3 评分流程

对通过硬过滤的模型：

1. 获取能力评分。
2. 获取质量评分。
3. 获取成本估算。
4. 获取延迟估算。
5. 获取可靠性评分。
6. 归一化。
7. 按策略权重计算总分。
8. 按总分排序。
9. 生成主选模型和备选模型。

评分时使用固定精度，避免不同实例因浮点计算细节产生不可解释的排序差异。

如果总分相同，采用确定性次级排序规则，例如：

1. 质量得分高者优先。
2. 预计有效任务成本低者优先。
3. 可靠性高者优先。
4. Model ID 字典序作为最终稳定排序条件。

## 19.4 空候选集处理

当所有模型均被过滤：

返回：

```text
ROUTE_NO_CANDIDATE
```

响应中应包含安全的过滤原因摘要。

不允许在没有明确授权的情况下自动：

- 绕过隐私约束。
- 使用已禁用模型。
- 超出预算。
- 使用未经授权的 Provider。
- 使用不支持必需能力的模型。

---

# 20. 数据库设计建议

实际表结构以 MF-02 系列数据库文档为准。本文只明确 Router 模块需要的数据实体。

## 20.1 routing_policies

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| name | VARCHAR | 策略名称 |
| description | TEXT | 描述 |
| scope | VARCHAR | 作用域 |
| status | VARCHAR | 状态 |
| current_version | BIGINT | 当前版本 |
| active_version | BIGINT | 生效版本 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 修改时间 |
| deleted_at | TIMESTAMPTZ | 删除时间 |

## 20.2 routing_policy_versions

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| policy_id | UUID | 策略 ID |
| version | BIGINT | 版本号 |
| config | JSONB | 完整策略配置 |
| status | VARCHAR | 状态 |
| publish_note | TEXT | 发布说明 |
| published_by | UUID | 发布人 |
| published_at | TIMESTAMPTZ | 发布时间 |
| created_at | TIMESTAMPTZ | 创建时间 |

策略版本一旦发布，不得直接修改 config。

## 20.3 routing_decisions

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 决策 ID |
| tenant_id | UUID | 租户 |
| request_id | UUID | 请求 ID |
| policy_id | UUID | 策略 ID |
| policy_version | BIGINT | 策略版本 |
| task_type | VARCHAR | 任务类型 |
| complexity | VARCHAR | 复杂度 |
| selected_model_id | UUID | 选择模型 |
| selected_provider_id | UUID | 选择 Provider |
| selected_score | NUMERIC | 得分 |
| candidate_count | INTEGER | 候选数 |
| filtered_count | INTEGER | 过滤数 |
| decision_latency_ms | INTEGER | 决策耗时 |
| status | VARCHAR | 决策状态 |
| created_at | TIMESTAMPTZ | 创建时间 |

> **实际实现补充（迁移 0001 / 0008 / 0031 / 0047）**：线上表名为 `router_decisions`（非 `routing_decisions`），
> 且 M1 追加了以下结构化字段，供误判聚合与在线学习使用（此前 score/置信度只存在于 `decision_reason` 文本与日志）：
>
> | 字段 | 类型 | 说明 |
> |---|---|---|
> | `task_score` | NUMERIC(10,4) | 8 维复杂度评分原始分（0-100） |
> | `task_confidence` | NUMERIC(10,4) | 置信度（0-1） |
> | `confidence_level` | TEXT | very_low / low / medium / high |
> | `signal_count` | INTEGER | 复杂度信号数 |
> | `signals` | JSONB | long_prompt / needs_code / multi_step / needs_json / needs_tools / needs_vision / input_tokens |
> | `bandit_mode` | TEXT | M2 在线学习标记：explore / exploit / locked |
> | `bandit_score` | NUMERIC(10,4) | M2 探索加分（有界，便于解释与回滚） |
>
> 纠正信号存于 `route_decision_feedback`（迁移 0047），按 `decision_id` 关联、带租户 RLS。

## 20.4 routing_decision_candidates

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| decision_id | UUID | 决策 ID |
| model_id | UUID | 模型 ID |
| eligible | BOOLEAN | 是否符合条件 |
| score_breakdown | JSONB | 评分详情 |
| filtered_reasons | JSONB | 过滤原因 |
| estimated_cost | NUMERIC | 预计成本 |
| estimated_latency_ms | INTEGER | 预计延迟 |
| created_at | TIMESTAMPTZ | 创建时间 |

## 20.5 routing_simulations

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 模拟 ID |
| tenant_id | UUID | 租户 |
| policy_id | UUID | 策略 ID |
| policy_version | BIGINT | 策略版本 |
| input_summary | JSONB | 脱敏输入摘要 |
| result | JSONB | 模拟结果 |
| created_by | UUID | 操作者 |
| created_at | TIMESTAMPTZ | 创建时间 |

模拟数据应设置保留周期，避免无限增长。

---

# 21. 权限设计

建议权限：

| 权限标识 | 说明 |
|---|---|
| `routing:read` | 查看路由策略 |
| `routing:create` | 创建策略 |
| `routing:update` | 修改策略 |
| `routing:delete` | 删除策略 |
| `routing:validate` | 校验策略 |
| `routing:simulate` | 模拟路由 |
| `routing:publish` | 发布策略 |
| `routing:rollback` | 回滚策略 |
| `routing:decision:read` | 查看路由决策 |
| `routing:statistics:read` | 查看路由统计 |

建议角色：

| 角色 | 权限 |
|---|---|
| 超级管理员 | 全部 |
| 租户管理员 | 本租户策略管理 |
| 运维人员 | 查看、模拟、有限修改 |
| 只读审计 | 查看策略和决策记录 |
| 普通用户 | 默认无管理权限 |

策略发布和回滚属于高风险操作，建议要求独立权限。

---

# 22. 错误码规范

| 错误码 | HTTP | 说明 |
|---|---:|---|
| ROUTING_POLICY_NOT_FOUND | 404 | 策略不存在 |
| ROUTING_POLICY_NAME_EXISTS | 409 | 策略名称重复 |
| ROUTING_POLICY_INVALID | 400 | 策略配置错误 |
| ROUTING_POLICY_VERSION_CONFLICT | 409 | 版本冲突 |
| ROUTING_POLICY_NOT_DRAFT | 409 | 当前状态不允许修改 |
| ROUTING_POLICY_NOT_VALIDATED | 409 | 未通过校验 |
| ROUTING_POLICY_PUBLISH_FAILED | 500 | 发布失败 |
| ROUTING_POLICY_ROLLBACK_FAILED | 500 | 回滚失败 |
| ROUTE_NO_CANDIDATE | 503 | 没有符合条件的模型 |
| ROUTE_MODEL_UNAVAILABLE | 503 | 模型不可用 |
| ROUTE_BUDGET_EXCEEDED | 402 | 预算不足 |
| ROUTE_CAPABILITY_UNSUPPORTED | 422 | 必需能力不支持 |
| ROUTE_PRIVACY_DENIED | 403 | 隐私策略不允许 |
| ROUTE_SIMULATION_FAILED | 500 | 模拟失败 |
| ROUTE_DECISION_NOT_FOUND | 404 | 决策不存在 |
| ROUTING_RATE_LIMIT_EXCEEDED | 429 | 路由管理接口限流 |

错误响应不得泄露内部 Provider 密钥、完整 Prompt、内部网络地址或数据库信息。

---

# 23. 监控指标

Router 至少需要暴露以下指标：

## 23.1 决策性能

```text
modelflow_router_decisions_total
modelflow_router_decision_duration_seconds
modelflow_router_candidate_count
modelflow_router_filtered_candidate_count
```

## 23.2 模型选择

```text
modelflow_router_selected_model_total
modelflow_router_selected_provider_total
modelflow_router_no_candidate_total
```

## 23.3 路由质量

```text
modelflow_router_fallback_total
modelflow_router_quality_upgrade_total
modelflow_router_quality_downgrade_total
modelflow_router_route_failure_total
```

## 23.4 成本效果

```text
modelflow_router_estimated_cost_total
modelflow_router_actual_cost_total
modelflow_router_effective_task_cost
```

指标标签不能直接使用高基数 request_id、user_id 等字段。

模型和 Provider 标签也应评估数量规模，避免指标基数无限增长。

---

# 24. 测试与验收标准

## 24.1 单元测试

必须覆盖：

- 权重计算。
- 权重归一化。
- 权重非法校验。
- 能力硬过滤。
- 上下文过滤。
- Provider 状态过滤。
- Model 状态过滤。
- 隐私过滤。
- 预算过滤。
- 成本评分。
- 质量评分。
- 延迟评分。
- 可靠性评分。
- 相同评分排序。
- 无候选模型。
- 备选模型生成。
- 故障转移限制。

## 24.2 策略管理 API 测试

必须覆盖：

1. 创建策略。
2. 查询策略。
3. 修改草稿。
4. 校验策略。
5. 模拟策略。
6. 发布策略。
7. 查询版本。
8. 回滚策略。
9. 发布版本并发冲突。
10. 非法权重拒绝。
11. 没有候选模型时发布策略的预期行为。
12. 跨租户访问拒绝。
13. 无权限发布拒绝。
14. 策略发布审计。
15. 缓存更新事件。

## 24.3 路由模拟测试

必须覆盖：

- 普通文本任务。
- 代码生成任务。
- 复杂推理任务。
- 长上下文任务。
- 视觉任务。
- 工具调用任务。
- 预算不足。
- Provider 全部不可用。
- 模型能力不足。
- 质量数据缺失。
- 价格缺失。
- 延迟数据缺失。
- 不同权重下选择结果变化。

## 24.4 集成测试

使用 Mock Provider、Mock Quality、Mock Cost 和 Mock Health，验证 Router 是否正确完成决策。

必须验证 Router 不会：

- 直接调用 Provider Adapter。
- 修改预算账本。
- 修改模型注册信息。
- 修改 Provider 密钥。
- 绕过安全过滤。
- 对同一个失败模型无限重试。

## 24.5 验收指标

第一阶段建议目标：

| 指标 | 验收目标 |
|---|---|
| 路由决策正确性 | 全部规则测试通过 |
| 硬过滤准确性 | 不允许安全约束被评分绕过 |
| 策略版本一致性 | 发布后所有实例最终收敛 |
| 决策日志完整性 | 关键字段完整 |
| 路由接口额外延迟 | P95 不超过 100ms（目标，需压测验证） |
| 缓存更新 | 事件驱动，具备失败重试 |
| 多租户隔离 | 自动化测试全部通过 |
| 策略回滚 | 能生成新版本并恢复目标配置 |

性能目标不能替代真实压测结果。

---

# 25. AI 编程工具开发任务拆分

建议按以下顺序执行。

## Phase 1：Router Domain

开发：

- RoutingPolicy。
- RoutingPolicyVersion。
- RouteRequest。
- RouteDecision。
- TaskProfile。
- ModelScore。
- FilteredModel。
- 错误码。

验收：

- 不依赖数据库。
- 不依赖 HTTP。
- 单元测试通过。

## Phase 2：策略 Repository

开发：

- 策略 CRUD。
- 版本查询。
- 版本保存。
- Active Policy。
- 乐观锁。
- 事务发布。

验收：

- 发布版本不可变。
- 并发修改检测正确。
- Tenant 隔离完整。

## Phase 3：Policy Validator

开发：

- 权重验证。
- 预算验证。
- 模型范围验证。
- 能力验证。
- 故障转移配置验证。
- 发布前检查。

验收：

- 非法配置无法发布。
- Warning 和 Error 区分明确。

## Phase 4：Candidate Filter

开发：

- Provider 状态过滤。
- Model 状态过滤。
- Capability 过滤。
- Context Window 过滤。
- Privacy 过滤。
- Budget 过滤。
- Concurrency 过滤。

验收：

- 每个过滤结果均包含原因。
- 不允许硬性约束被评分绕过。

## Phase 5：Scoring Engine

开发：

- Capability Score。
- Quality Score。
- Cost Score。
- Latency Score。
- Reliability Score。
- 归一化。
- 加权评分。
- 稳定排序。

验收：

- 计算结果可重复。
- 缺失数据处理明确。
- 不允许未知数据默认满分。

## Phase 6：Routing Service

开发：

- AUTO 路由。
- Fixed 路由。
- Alias 路由。
- Provider 路由。
- 主选模型。
- 备选模型。
- 决策日志。

验收：

- 返回完整 RouteDecision。
- 不执行 Provider 调用。
- 不执行预算结算。

## Phase 7：Simulation Service

开发：

- 模拟请求。
- 模拟过滤。
- 模拟评分。
- 模拟结果解释。
- 模拟历史记录。

验收：

- 默认不调用真实模型。
- 不产生真实模型费用。
- 模拟结果标记数据来源。

## Phase 8：Policy Publish and Rollback

开发：

- 策略发布。
- 版本快照。
- Active Policy 更新。
- 回滚。
- Outbox 事件。
- 缓存失效。

验收：

- 发布具备原子性。
- 回滚不修改历史版本。
- 多实例最终一致。

## Phase 9：Fallback Service

开发：

- 错误分类。
- 备选模型选择。
- 重试限制。
- 流式安全限制。
- 工具调用幂等限制。
- 增量预算检查。

验收：

- 已输出流式内容后不跨模型拼接。
- 非幂等工具调用不自动重复执行。
- 失败模型能够按策略排除。

## Phase 10：Management API

开发：

- 策略 CRUD。
- 校验接口。
- 模拟接口。
- 发布接口。
- 回滚接口。
- 决策日志接口。
- 统计接口。
- RBAC。
- OpenAPI 文档。

验收：

- API 与本文一致。
- 所有敏感操作均有权限和审计。
- API 集成测试通过。

## Phase 11：Frontend

开发页面：

```text
/routing
/routing/policies
/routing/policies/create
/routing/policies/:id
/routing/policies/:id/versions
/routing/simulation
/routing/decisions
/routing/decisions/corrections          GET，按复杂度分桶的误判率（?from=&to=）
/routing/decisions/{id}/correction      POST，上报人工纠正信号
/routing/statistics
```

核心功能：

- 查看当前生效策略。
- 编辑评分权重。
- 编辑预算和延迟约束。
- 配置故障转移。
- 策略校验。
- 路由模拟。
- 发布和回滚。
- 查看决策详情。
- 查看模型评分分解。

前端不得自行计算最终路由评分作为真实结果，所有权威结果以服务端返回为准。

---

# 26. 第一阶段交付范围

## P0：必须实现

- Routing Policy CRUD。
- AUTO 路由模式。
- 默认评分权重。
- 硬过滤。
- Capability 评分。
- Quality 数据接口。
- Cost 数据接口。
- Latency 数据接口。
- Reliability 数据接口。
- 候选模型评分。
- 路由决策。
- 决策日志。
- 策略版本化。
- 策略校验。
- 策略发布。
- 多租户隔离。
- 路由失败错误码。

## P1：第一阶段后半部分

- 路由模拟。
- 策略回滚。
- 完整评分解释。
- 故障转移配置。
- 路由统计。
- 缓存和事件更新。
- 成本效果统计。
- 管理后台策略编辑页面。

## P2：后续版本

- 用户级策略。
- API Key 级策略。
- A/B 路由实验。
- 基于历史数据的权重自动优化。
- 模型质量预测。
- 模型成本预测。
- 动态任务分类模型。
- 多 Provider 负载均衡。
- 更复杂的模型组合策略。

---

# 27. 最终架构约束

AI 编程工具在实现 Router 时必须严格遵守：

1. Router 只负责路由决策。
2. Application 负责业务流程编排。
3. Provider 负责模型调用。
4. Model Registry 负责模型元数据。
5. Quality 负责质量评估。
6. Cost 负责成本核算。
7. Budget 负责预算预留、提交和释放。
8. Health 负责健康状态。
9. Router 不直接操作其他模块的数据库表。
10. 所有候选模型必须经过硬过滤。
11. 硬过滤条件不得被评分权重绕过。
12. 未知能力不得默认支持。
13. 未知成本不得默认零成本。
14. 未知质量不得默认满分。
15. 价格、质量、延迟和可靠性数据必须标记来源与可信度。
16. 所有策略发布必须生成不可变版本。
17. 所有回滚必须生成新版本。
18. 每次真实路由必须保存决策记录。
19. 路由模拟默认不得调用真实模型。
20. 流式输出后不得直接跨模型拼接响应。
21. 有副作用的工具调用必须考虑幂等性。
22. 所有预算检查最终以 Budget 原子预留结果为准。
23. 所有管理 API 必须执行 RBAC 和 Tenant 隔离。
24. 所有策略变更必须记录审计。
25. Router 不得为了降低 Token 成本而忽略有效任务完成率。

**本文是 ModelFlow AI Router 路由策略管理 API 的开发基线。** 实际开发时必须与 MF-01 架构设计、MF-02 数据库设计、MF-03 API 规范和 Provider 管理设计保持一致。若接口或数据结构需要调整，应同步更新相关设计文档，不允许仅在代码中形成未记录的实现差异。