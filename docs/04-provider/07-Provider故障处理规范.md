# MF-04-007 Provider 故障处理、限流与熔断机制设计说明书

**文档编号**：MF-04-007  
**文档名称**：Provider 故障处理、限流与熔断机制设计说明书  
**版本**：V1.0  
**所属项目**：ModelFlow AI  
**所属模块**：Provider / Application / Router / RetryExecutor  
**文档状态**：开发基线  
**适用平台**：Linux Docker、Windows  
**技术栈**：Go、PostgreSQL、Vue 3、TypeScript  

---

# 1. 文档目的

## 1.1 建设目标

ModelFlow AI 通过统一 Gateway 接入多个 AI Provider，包括：

- OpenAI
- DeepSeek
- OpenAI Compatible
- Ollama
- 后续扩展的其他 Provider

不同 Provider 的可用性、限流策略、并发限制、响应时间和错误格式存在差异。

当某个 Provider 出现异常时，如果没有统一的故障管理机制，可能产生以下问题：

1. 上游服务故障导致大量请求持续失败。
2. 请求超时后重复提交，增加不必要的模型调用费用。
3. 某个 Provider 响应缓慢，拖垮整个 Gateway。
4. 上游触发 429 限流，后续请求继续冲击上游。
5. 某个 Provider 故障后，Router 仍然持续选择该 Provider。
6. 多个 Worker 同时重试，形成重试风暴。
7. 熔断状态在多个实例之间不一致。
8. 流式响应已经输出部分内容，又切换其他模型，导致输出拼接错误。
9. 工具调用重复执行，造成外部副作用。
10. 预算预留、费用结算和请求重试之间出现数据不一致。

本设计建立统一的故障处理体系，实现：

- 错误分类。
- 超时控制。
- 重试策略。
- 限流管理。
- 并发控制。
- 熔断机制。
- 半开探测。
- 故障隔离。
- 自动恢复。
- 故障转移。
- 运行状态管理。
- 监控告警。
- 故障审计。

## 1.2 核心设计原则

### 原则一：故障处理统一管理

Provider Adapter 不得自行实现无限重试、自动切换模型或复杂熔断逻辑。

统一由以下组件协作：

| 组件 | 职责 |
|---|---|
| Provider Adapter | 执行上游 HTTP 请求、解析错误 |
| Provider Manager | 管理 Provider 生命周期和配置 |
| Provider Health Manager | 管理健康状态和探测 |
| Rate Limiter | 管理请求速率限制 |
| Concurrency Limiter | 管理并发请求 |
| Circuit Breaker | 管理熔断状态 |
| Retry Executor | 执行统一重试策略 |
| Application | 编排调用和故障转移 |
| Router | 根据可用性筛选和选择模型 |
| Budget | 预算预留、提交和释放 |
| Cost | 统一费用核算 |
| Logging | 记录故障和恢复事件 |

### 原则二：区分不同类型的故障

不能将所有失败都视为 Provider 不可用。

例如：

- API Key 错误通常是配置问题。
- 429 可能是短时限流，也可能是账户额度耗尽。
- 500 可能是短时上游故障。
- 400 通常是请求参数问题。
- 网络超时可能是上游故障，也可能是网络环境问题。
- Ollama 连接失败可能是服务未启动，也可能是本地资源过载。

不同故障应采用不同处理策略。

### 原则三：重试必须受到严格约束

必须同时考虑：

- 请求是否已经发送。
- 上游是否可能已经执行。
- 是否存在幂等保障。
- 是否已经产生费用。
- 是否已经输出流式内容。
- 是否包含有副作用的工具调用。
- 是否还有预算。
- 是否超过请求截止时间。

不能因为请求返回错误就直接再次执行。

### 原则四：熔断不能代替健康检查

熔断用于保护系统免受持续故障影响。

健康检查用于判断 Provider 是否能够正常提供服务。

两者状态需要关联，但不能简单等同。

### 原则五：故障状态必须可观测

用户需要在管理后台看到：

- Provider 当前状态。
- 最近一次成功时间。
- 最近一次失败时间。
- 错误类型。
- 失败率。
- 平均响应时间。
- 限流情况。
- 熔断状态。
- 半开探测结果。
- 最近恢复时间。

---

# 2. 系统架构

## 2.1 整体架构

```text
                  Client
                    |
                    v
              API Gateway
                    |
                    v
               Application
                    |
          +---------+----------+
          |         |          |
          v         v          v
       Budget     Router    RetryExecutor
                    |          |
                    v          |
              Provider Manager |
                    |          |
          +---------+----------+
          |
          v
     Provider Runtime
          |
    +-----+------+-------+
    |     |      |       |
    v     v      v       v
  Rate  Concurrency Circuit Health
Limiter Limiter Breaker Manager
    |     |      |       |
    +-----+------+-------+
          |
          v
     Provider Adapter
          |
          v
     External Provider
```

## 2.2 请求执行流程

正常请求：

1. Gateway 接收请求。
2. Auth 完成身份验证。
3. Application 创建 RequestContext。
4. Budget 预留预计费用。
5. Router 筛选可用模型。
6. Provider Manager 获取 Provider Runtime。
7. Rate Limiter 检查请求速率。
8. Concurrency Limiter 检查并发额度。
9. Circuit Breaker 检查是否允许调用。
10. Provider Adapter 发起上游请求。
11. 记录请求结果。
12. 更新健康状态。
13. Cost 核算实际费用。
14. Budget 提交或释放。
15. Application 返回结果。

如果执行失败：

1. Adapter 返回标准化错误。
2. RetryExecutor 判断是否可以重试。
3. Circuit Breaker 根据错误类型统计失败。
4. Health Manager 更新 Provider 状态。
5. Application 判断是否允许故障转移。
6. Router 重新选择候选模型。
7. 重新执行请求或返回标准化错误。

## 2.3 模块职责边界

### Provider Adapter

负责：

- HTTP 请求。
- 请求超时执行。
- 响应读取。
- 错误解析。
- Usage 解析。
- 上游连接错误识别。

禁止：

- 自行无限重试。
- 自行切换模型。
- 修改全局熔断状态。
- 决定是否升级模型。
- 决定预算是否允许继续调用。

### Retry Executor

负责：

- 统一重试次数。
- 重试间隔。
- 指数退避。
- 随机抖动。
- Retry-After 处理。
- 请求幂等判断。
- 重试截止时间判断。

### Circuit Breaker

负责：

- 熔断状态机。
- 失败率统计。
- 熔断开启。
- 半开探测。
- 恢复判断。

### Health Manager

负责：

- 主动健康检查。
- 被动健康统计。
- Provider 健康状态。
- 恢复状态判断。
- 健康状态事件。

### Router

负责：

- 根据 Provider 可用状态过滤候选模型。
- 根据能力、质量、成本、延迟、可靠性评分。
- 在故障转移时选择备用模型。

Router 不直接执行上游调用。

### Application

负责：

- 请求生命周期。
- 调用编排。
- 重试和故障转移决策。
- 流式请求保护。
- 费用结算协调。

---

# 3. 故障分类体系

## 3.1 统一错误类型

定义统一错误分类：

| 错误类型 | 错误编码 | 是否重试 | 是否计入熔断 |
|---|---|---|---|
| 网络连接失败 | PROVIDER_CONNECTION_ERROR | 有条件 | 是 |
| DNS 解析失败 | PROVIDER_DNS_ERROR | 有条件 | 是 |
| TLS 握手失败 | PROVIDER_TLS_ERROR | 通常不重试 | 视情况 |
| 连接超时 | PROVIDER_CONNECT_TIMEOUT | 有条件 | 是 |
| 请求超时 | PROVIDER_REQUEST_TIMEOUT | 有条件 | 是 |
| 读取超时 | PROVIDER_READ_TIMEOUT | 有条件 | 是 |
| 上游 400 | PROVIDER_BAD_REQUEST | 否 | 否 |
| 上游 401 | PROVIDER_AUTH_ERROR | 否 | 否 |
| 上游 403 | PROVIDER_PERMISSION_ERROR | 否 | 否 |
| 上游 404 | PROVIDER_MODEL_NOT_FOUND | 否 | 否 |
| 上游 408 | PROVIDER_TIMEOUT | 有条件 | 是 |
| 上游 409 | PROVIDER_CONFLICT | 视语义 | 否 |
| 上游 413 | PROVIDER_PAYLOAD_TOO_LARGE | 否 | 否 |
| 上游 422 | PROVIDER_INVALID_REQUEST | 否 | 否 |
| 上游 429 | PROVIDER_RATE_LIMITED | 有条件 | 独立统计 |
| 上游 500 | PROVIDER_INTERNAL_ERROR | 有条件 | 是 |
| 上游 502 | PROVIDER_BAD_GATEWAY | 有条件 | 是 |
| 上游 503 | PROVIDER_UNAVAILABLE | 有条件 | 是 |
| 上游 504 | PROVIDER_GATEWAY_TIMEOUT | 有条件 | 是 |
| 响应解析失败 | PROVIDER_RESPONSE_INVALID | 通常不重试 | 视情况 |
| Usage 缺失 | PROVIDER_USAGE_MISSING | 否 | 否 |
| 上游取消 | PROVIDER_REQUEST_CANCELED | 否 | 否 |
| 本地限流 | PROVIDER_LOCAL_RATE_LIMITED | 否 | 否 |
| 本地并发不足 | PROVIDER_CONCURRENCY_LIMITED | 否 | 否 |
| 熔断开启 | PROVIDER_CIRCUIT_OPEN | 否 | 否 |
| Provider 禁用 | PROVIDER_DISABLED | 否 | 否 |
| 账户额度耗尽 | PROVIDER_QUOTA_EXHAUSTED | 否 | 通常否 |

注意：

- HTTP 状态码不足以确定错误类型。
- 429 必须结合响应体和厂商错误码判断。
- 401、403、404 应优先识别为配置或模型问题。
- 账户余额不足不能通过重复请求解决。
- 429 不应与普通 5xx 故障完全混合统计。
- TLS 证书验证失败不得通过关闭证书验证来规避。

## 3.2 统一错误结构

```go
type ProviderError struct {
    Code           string
    Category       ErrorCategory
    Message        string

    HTTPStatus     int
    ProviderCode   string
    ProviderType   string
    ProviderID     string
    ModelID        string

    Retryable      bool
    RetryAfter     *time.Duration

    RequestSent    bool
    ExecutionKnown bool
    ExecutionState ExecutionState

    Temporary      bool
    OccurredAt     time.Time

    Cause          error
}
```

错误分类：

```go
type ErrorCategory string

const (
    ErrorNetwork       ErrorCategory = "network"
    ErrorTimeout       ErrorCategory = "timeout"
    ErrorRateLimit     ErrorCategory = "rate_limit"
    ErrorServer        ErrorCategory = "server"
    ErrorClient        ErrorCategory = "client"
    ErrorAuthentication ErrorCategory = "authentication"
    ErrorQuota         ErrorCategory = "quota"
    ErrorConfiguration ErrorCategory = "configuration"
    ErrorCanceled      ErrorCategory = "canceled"
    ErrorLocalLimit    ErrorCategory = "local_limit"
    ErrorCircuitOpen   ErrorCategory = "circuit_open"
    ErrorUnknown       ErrorCategory = "unknown"
)
```

执行状态：

```go
type ExecutionState string

const (
    ExecutionNotSent  ExecutionState = "not_sent"
    ExecutionUnknown  ExecutionState = "unknown"
    ExecutionAccepted ExecutionState = "accepted"
    ExecutionCompleted ExecutionState = "completed"
    ExecutionFailed   ExecutionState = "failed"
)
```

`ExecutionUnknown` 表示客户端无法确认上游是否已经执行。

例如：

- 请求发送成功。
- 上游开始执行。
- 客户端等待响应时网络断开。

此时不能简单认定上游没有执行，也不能默认重试安全。

## 3.3 错误映射要求

每个 Adapter 必须实现厂商错误映射。

例如：

DeepSeek：

- API Key 无效。
- 账户余额不足。
- 请求频率限制。
- 模型不存在。
- 服务内部错误。

OpenAI：

- Authentication Error。
- Rate Limit Error。
- Insufficient Quota。
- Server Error。
- Timeout。

Ollama：

- 服务连接失败。
- 模型未安装。
- 模型加载失败。
- 显存或内存不足。
- 上下文长度超限。
- 模型执行超时。

错误映射必须尽可能保留：

- 原始 HTTP 状态码。
- 厂商错误码。
- 标准化错误分类。
- 安全处理后的错误描述。

不能将 API Key、Authorization Header 或敏感请求体写入错误日志。

---

# 4. 超时管理设计

## 4.1 超时类型

系统至少需要支持以下超时：

| 超时类型 | 含义 | 配置建议 |
|---|---|---|
| DNS Timeout | DNS 解析超时 | 2 秒 |
| Connect Timeout | TCP 连接超时 | 5 秒 |
| TLS Handshake Timeout | TLS 握手超时 | 5 秒 |
| Response Header Timeout | 等待响应头超时 | 30 秒 |
| Request Timeout | 整体请求超时 | 按模型和任务配置 |
| Read Idle Timeout | 流式响应两次数据间隔超时 | 60 秒 |
| Health Check Timeout | 健康检查超时 | 5 秒 |
| Probe Timeout | 半开探测超时 | 10 秒 |

以上是初始参考值，不是所有 Provider 的固定默认值。

不同任务需要不同超时：

| 任务类型 | 建议默认超时 |
|---|---:|
| 简单文本问答 | 60 秒 |
| 普通代码生成 | 120 秒 |
| 复杂推理 | 300 秒 |
| 长文本处理 | 300 秒 |
| 本地 Ollama | 180 秒 |
| Embedding | 60 秒 |

具体数值应结合 Provider 能力、模型特征和用户配置调整。

## 4.2 超时配置结构

```go
type TimeoutConfig struct {
    DNS             time.Duration
    Connect         time.Duration
    TLSHandshake    time.Duration
    ResponseHeader  time.Duration
    Request         time.Duration
    ReadIdle        time.Duration
    HealthCheck     time.Duration
    Probe           time.Duration
}
```

## 4.3 超时控制规则

1. 每个请求必须设置整体 Deadline。
2. 内部子操作不能突破整体 Deadline。
3. 重试必须使用剩余时间。
4. 剩余时间不足以完成一次请求时禁止重试。
5. 客户端取消请求时必须取消上游请求。
6. 流式请求需要区分整体超时和 Read Idle Timeout。
7. 本地 Ollama 需要考虑模型首次加载时间。
8. 不能简单使用全局固定超时覆盖所有模型。

Go 示例：

```go
ctx, cancel := context.WithTimeout(
    parentCtx,
    timeoutConfig.Request,
)
defer cancel()

req = req.WithContext(ctx)

resp, err := httpClient.Do(req)
```

HTTP Transport 必须单独配置连接池、连接超时和 TLS 握手超时。

禁止为每次请求创建全新的 HTTP Client，避免连接池无法复用。

---

# 5. 限流设计

## 5.1 限流目标

限流用于控制：

- Provider 请求速率。
- Provider Token 速率。
- Model 请求速率。
- Tenant 请求速率。
- 用户请求速率。
- 全局请求速率。
- 并发请求数量。

限流应防止：

1. 超出上游账户 RPM 限制。
2. 超出上游账户 TPM 限制。
3. 本地 Ollama 并发过高。
4. 单个 Tenant 占用全部资源。
5. 突发请求导致服务崩溃。
6. Worker 同时发送大量重试请求。

## 5.2 限流维度

| 限流维度 | Key | 用途 |
|---|---|---|
| 全局 | global | 整个平台保护 |
| Tenant | tenant_id | 租户隔离 |
| User | tenant_id:user_id | 用户级保护 |
| Provider | provider_id | 上游账户保护 |
| Model | provider_id:model_id | 模型级保护 |
| API Key | credential_id | 凭据级保护 |
| Worker | worker_pool | 后台任务保护 |

不同维度可以同时生效。

最终允许请求必须满足所有相关限流器条件。

## 5.3 限流算法

第一阶段建议实现：

- Token Bucket：处理突发流量。
- Sliding Window：统计请求速率。
- Semaphore：控制并发数量。

推荐架构：

| 算法 | 使用场景 | 优先级 |
|---|---|---|
| Token Bucket | RPM、TPM 限流 | P0 |
| Semaphore | Provider 并发限制 | P0 |
| Sliding Window | 统计和审计 | P1 |
| Leaky Bucket | 特定平滑流量场景 | P2 |

## 5.4 Token Bucket

Token Bucket 参数：

```go
type RateLimitConfig struct {
    Enabled bool

    RequestsPerMinute int
    TokensPerMinute   int64

    BurstRequests int
    BurstTokens   int64
}
```

令牌桶规则：

1. 按配置速率持续补充令牌。
2. 每个请求消耗请求令牌。
3. 根据预计 Token 数预留 Token 令牌。
4. 请求完成后根据实际 Usage 进行差额调整。
5. 请求失败且确定未执行时释放预留量。
6. 执行状态未知时，不能直接认定没有消耗。

Token 令牌的预计消耗可由：

```text
预计 Token = 输入 Token + 预计输出 Token
```

计算。

如果无法准确估算，必须使用保守估算。

## 5.5 Provider 级限流

每个 Provider 独立配置：

```go
type ProviderRateLimit struct {
    ProviderID string

    RPM int
    TPM int64

    MaxConcurrent int

    BurstRPM int
    BurstTPM int64

    Enabled bool
}
```

不同模型可能共享同一个上游账户，因此：

- Provider 级限流保护账户。
- Model 级限流保护模型。
- 两者必须同时执行。
- 不能只按模型分别限流而忽略共享账户总额度。

## 5.6 并发限制

并发控制使用 Semaphore。

```go
type ConcurrencyConfig struct {
    MaxConcurrent int
    MaxQueue       int
    AcquireTimeout time.Duration
}
```

规则：

1. 获取并发许可后才能执行上游调用。
2. 请求结束后必须释放许可。
3. 取消、异常和超时均必须释放许可。
4. 不允许请求无限等待。
5. 超过最大排队数量时直接拒绝。
6. 流式请求在连接关闭或上游结束前持续占用并发额度。
7. Ollama 应支持按模型设置并发限制。

对于本地 Ollama：

- 默认并发可以设置为 1。
- 根据显存、内存和模型运行能力调整。
- 多模型同时加载时需要额外考虑资源占用。
- 不允许因为增加并发而导致本地机器 OOM。

## 5.7 多实例限流

ModelFlow AI 部署多个实例时，需要保证限流策略一致。

支持两种模式：

### 模式 A：单实例本地限流

适用于：

- 单机 Docker Compose。
- Windows 单机部署。
- 开发环境。

使用 Go 进程内令牌桶和 Semaphore。

优点：

- 实现简单。
- 无外部依赖。
- 延迟低。

缺点：

- 多实例无法共享限额。
- 重启后状态丢失。

### 模式 B：共享限流

适用于：

- 多 Gateway 实例。
- 多 Worker 实例。
- 共享 Provider 账户。

可使用 Redis 或 PostgreSQL 原子计数实现。

第一阶段如果不引入 Redis：

- 使用 PostgreSQL 实现共享配额窗口。
- 使用事务和原子更新。
- 不允许先查询后更新造成并发超卖。
- 高频 RPM 限流可先采用本地限流，数据库负责全局配额和统计。

后续如需要高吞吐量共享限流，再引入 Redis。

必须明确：

本地限流不等于全局限流。管理后台需要显示当前限流模式。

---

# 6. 熔断机制设计

## 6.1 熔断目标

当 Provider 持续故障时，暂时停止向其发送请求，避免：

- 持续请求失败。
- 增加无效等待。
- 消耗连接池资源。
- 造成重试风暴。
- 影响其他 Provider。
- 降低整体服务可用性。

## 6.2 熔断状态机

定义三种状态：

```text
        失败达到阈值
  +-----------------------+
  |                       v
CLOSED ---------------> OPEN
  ^                       |
  |                       |
  | 探测成功              | 熔断时间结束
  |                       v
  +------------------- HALF_OPEN
                          |
                          |
                    探测失败
                          |
                          v
                         OPEN
```

状态说明：

| 状态 | 含义 | 请求处理 |
|---|---|---|
| CLOSED | 正常 | 允许请求 |
| OPEN | 熔断 | 拒绝普通请求 |
| HALF_OPEN | 半开 | 只允许有限探测请求 |

## 6.3 CLOSED 状态

正常情况下：

- 请求正常执行。
- 统计成功次数。
- 统计失败次数。
- 统计请求延迟。
- 根据滑动窗口判断是否达到熔断条件。

默认参数：

| 参数 | 初始值 |
|---|---:|
| 统计窗口 | 60 秒 |
| 最小请求样本 | 20 |
| 失败率阈值 | 50% |
| 连续失败阈值 | 5 |
| 触发失败数量 | 10 |
| 最短观察时间 | 10 秒 |

说明：

这些是可配置的初始参数，不能作为所有 Provider 的固定值。

失败率：

```text
失败率 = 可计入熔断的失败请求数 / 可计入统计的请求总数
```

只有达到最小样本数量，才能根据失败率触发熔断。

连续失败阈值可作为独立触发条件。

## 6.4 OPEN 状态

进入 OPEN 后：

1. 记录熔断开启时间。
2. 记录触发原因。
3. 拒绝普通请求。
4. Router 将 Provider 标记为暂不可用。
5. Application 可以选择其他符合条件的 Provider。
6. 到达熔断冷却时间后进入 HALF_OPEN。

初始冷却时间：

```text
30 秒
```

如果连续恢复失败，可以增加冷却时间。

建议采用指数退避：

```text
cooldown = min(
    baseCooldown * 2^failureCount,
    maxCooldown
)
```

例如：

| 连续熔断次数 | 冷却时间 |
|---|---:|
| 第一次 | 30 秒 |
| 第二次 | 60 秒 |
| 第三次 | 120 秒 |
| 第四次 | 240 秒 |
| 第五次及以上 | 300 秒 |

实际实现必须增加随机抖动，避免多个实例同时进行探测。

## 6.5 HALF_OPEN 状态

进入半开状态后：

- 允许少量探测请求。
- 不允许全部正常流量直接进入。
- 探测请求需要限制并发。
- 探测失败立即重新 OPEN。
- 探测成功达到阈值后恢复 CLOSED。

默认参数：

| 参数 | 初始值 |
|---|---:|
| 半开最大探测并发 | 1 |
| 半开成功阈值 | 3 |
| 半开失败阈值 | 1 |
| 探测超时 | 10 秒 |

半开探测应优先使用轻量级、低成本、无副作用请求。

如果 Provider 有专用健康检查接口，应优先使用。

如果没有专用接口：

- 使用支持的轻量级模型请求。
- 设置很小的输出长度。
- 不调用工具。
- 不发送敏感用户数据。
- 将探测请求标记为 `is_probe=true`。
- 单独记录探测成本。

不能把一次 HTTP TCP 连接成功直接视为模型服务恢复。

## 6.6 熔断统计排除规则

以下情况默认不计入熔断失败：

- 用户主动取消。
- 用户请求参数错误。
- 本地限流拒绝。
- 本地并发限制拒绝。
- 熔断器主动拒绝。
- 鉴权失败。
- Provider 被管理员禁用。
- 预算不足。
- 模型不存在。
- 用户没有调用权限。

以下情况可以计入熔断失败：

- 网络连接失败。
- DNS 故障。
- 上游连接超时。
- 上游读取超时。
- 500。
- 502。
- 503。
- 504。
- 明确的上游服务不可用。

429 应独立处理：

- 短时 RPM/TPM 限流：触发限流退避。
- 账户额度耗尽：标记 Quota Exhausted。
- 长期持续 429：可以通过独立限流熔断策略暂时摘除。
- 不应将所有 429 都作为普通服务故障计算。

## 6.7 熔断作用范围

默认熔断粒度：

```text
Provider Instance
```

如果一个 Provider 实例下有多个模型，可以根据实际故障范围进一步细分：

- Provider 级熔断：账户、网络或整个服务异常。
- Model 级熔断：单个模型故障。
- Endpoint 级熔断：特定 API Endpoint 故障。

建议第一阶段实现 Provider 级熔断，保留 Model 级熔断扩展接口。

注意：

如果单个模型返回 404，不能因此熔断整个 Provider。

如果账户 API Key 失效，则可以将 Provider 整体标记为 Authentication Error，并暂停调用。

---

# 7. 健康检查与熔断协同

## 7.1 主动健康检查

Health Manager 定期执行主动检查。

默认检查间隔：

| Provider 类型 | 检查间隔 |
|---|---:|
| OpenAI | 60 秒 |
| DeepSeek | 60 秒 |
| OpenAI Compatible | 60 秒 |
| Ollama | 30 秒 |

可按 Provider 配置覆盖。

健康检查内容：

1. DNS 是否正常。
2. TCP 是否可以连接。
3. TLS 是否正常。
4. HTTP 服务是否可访问。
5. API Key 是否有效（仅在安全、低成本的情况下）。
6. 模型是否可用。
7. 必要时执行轻量级模型调用。

不能为了检查健康状态频繁调用昂贵模型。

## 7.2 被动健康检查

被动健康检查来源于真实请求：

- 成功请求。
- 请求超时。
- 网络失败。
- 上游 5xx。
- 429。
- 鉴权失败。

真实请求的结果比单纯 TCP 连接检查更能反映实际可用性。

## 7.3 健康状态定义

```go
type ProviderHealthStatus string

const (
    HealthHealthy      ProviderHealthStatus = "healthy"
    HealthDegraded     ProviderHealthStatus = "degraded"
    HealthUnavailable  ProviderHealthStatus = "unavailable"
    HealthUnknown      ProviderHealthStatus = "unknown"
    HealthDisabled     ProviderHealthStatus = "disabled"
    HealthAuthError    ProviderHealthStatus = "auth_error"
    HealthQuotaExhausted ProviderHealthStatus = "quota_exhausted"
)
```

状态说明：

| 状态 | 说明 |
|---|---|
| healthy | 正常 |
| degraded | 延迟高、失败率升高或受到部分限流 |
| unavailable | 服务不可用 |
| unknown | 尚无有效健康数据 |
| disabled | 管理员禁用 |
| auth_error | 鉴权异常 |
| quota_exhausted | 账户额度耗尽 |

## 7.4 健康状态与熔断状态关系

两套状态不能互相覆盖。

例如：

- Health = Healthy，Circuit = CLOSED。
- Health = Unavailable，Circuit = OPEN。
- Health = Unknown，Circuit = CLOSED，但路由可以降低优先级。
- Health = Auth Error，Circuit 不一定开启，但 Provider 必须从普通路由候选中排除。
- Health = Degraded，Circuit 可能仍然 CLOSED。

最终是否允许路由，需要综合：

```text
Provider Enabled
AND Health Eligibility
AND Circuit Eligibility
AND Rate Limit Eligibility
AND Concurrency Eligibility
```

---

# 8. 统一重试机制

## 8.1 重试原则

重试由 RetryExecutor 统一执行。

不能由 Adapter、Application、HTTP Client 各自叠加重试。

必须防止：

```text
Application 重试 3 次
    |
RetryExecutor 重试 3 次
    |
HTTP Client 再重试 3 次
```

最终产生 27 次请求。

第一阶段要求：

- Adapter 不主动重试业务请求。
- HTTP Client 不配置隐式业务重试。
- RetryExecutor 是唯一业务重试入口。

## 8.2 默认重试配置

```go
type RetryPolicy struct {
    Enabled bool

    MaxAttempts int

    BaseDelay time.Duration
    MaxDelay  time.Duration

    Multiplier float64
    Jitter     float64

    MaxElapsedTime time.Duration

    RetryableErrors []string
}
```

建议初始值：

| 参数 | 默认值 |
|---|---:|
| 最大尝试次数 | 3 次（含首次调用） |
| 初始延迟 | 500ms |
| 最大延迟 | 8 秒 |
| 指数倍数 | 2 |
| 随机抖动 | 20% |
| 最大重试时间 | 20 秒 |

具体策略需要根据剩余请求 Deadline 动态调整。

## 8.3 指数退避

```text
delay = min(
    baseDelay * multiplier^(attempt - 1),
    maxDelay
)
```

加入随机抖动：

```text
actualDelay = delay * random(1-jitter, 1+jitter)
```

避免大量请求同时重试。

## 8.4 Retry-After

如果上游返回 Retry-After：

1. 优先解析 Retry-After 秒数。
2. 支持 HTTP 日期格式。
3. 与本地最大退避时间比较。
4. 超过请求剩余 Deadline 时不重试。
5. 不允许忽略上游明确要求的等待时间而立即重试。

如果等待时间超过当前请求允许范围：

- 结束当前请求。
- 返回限流错误。
- 记录 Provider 冷却信息。
- 后续请求由限流器控制。

## 8.5 可重试错误

| 错误 | 默认策略 |
|---|---|
| DNS 临时故障 | 可重试 |
| TCP 连接失败 | 可重试 |
| Connect Timeout | 可重试 |
| 读取超时 | 需检查执行状态 |
| HTTP 408 | 有条件重试 |
| HTTP 429 | 按 Retry-After 限制 |
| HTTP 500 | 可重试 |
| HTTP 502 | 可重试 |
| HTTP 503 | 可重试 |
| HTTP 504 | 有条件重试 |
| HTTP 400 | 不重试 |
| HTTP 401 | 不重试 |
| HTTP 403 | 不重试 |
| HTTP 404 | 不重试 |
| HTTP 413 | 不重试 |
| HTTP 422 | 不重试 |
| 账户余额不足 | 不重试 |
| 模型不存在 | 不重试 |
| 本地并发拒绝 | 不进入上游重试 |
| 熔断开启 | 不重试当前 Provider |

## 8.6 请求幂等性

所有请求需要标记：

```go
type RetrySafety struct {
    IsIdempotent bool

    HasSideEffect bool

    HasToolCalls bool

    IdempotencyKey string

    ExecutionState ExecutionState
}
```

重试规则：

### 可以重试

- 明确未发送到上游。
- DNS 解析失败。
- TCP 连接建立失败且请求未发送。
- 明确的临时连接故障。

### 需要谨慎

- 请求已经发送。
- 上游可能已经开始生成。
- 客户端没有收到完整响应。
- 响应读取中断。
- 发生 504，但上游执行状态未知。

### 禁止无条件重试

- 工具调用包含支付、下单、删除、发送邮件等副作用。
- 已经执行过外部工具。
- 已经产生不可确认的业务结果。
- 已经输出部分流式内容。

即使支持 Idempotency-Key，也必须确认上游真正支持幂等语义。

不能仅仅在本地生成一个 UUID，就认为第三方模型服务不会重复执行。

## 8.7 重试与故障转移的区别

重试：

```text
同一个 Provider
同一个 Model
重新执行请求
```

故障转移：

```text
Provider A 失败
      |
Router 重新选择
      |
Provider B
```

两者必须分别记录。

建议默认策略：

- 短暂网络错误：先尝试同 Provider 重试。
- Provider 明确不可用：可直接进入故障转移。
- 429：优先遵守 Retry-After，必要时选择其他符合条件的 Provider。
- 鉴权失败：排除该 Provider，不进行同 Provider 重试。
- 额度耗尽：排除该 Provider，不进行同 Provider 重试。

---

# 9. 故障转移设计

## 9.1 故障转移流程

```text
请求 Provider A
      |
      v
执行失败
      |
      v
错误分类
      |
      v
判断是否允许重试
      |
   +--+---+
   |      |
  是      否
   |      |
   v      v
同Provider Router重新选择
重试      |
   |      |
   +---+--+
       |
       v
是否存在备用候选模型
       |
   +---+---+
   |       |
  有       无
   |       |
   v       v
检查能力   返回错误
质量预算
隐私限制
   |
   v
调用备用 Provider
```

## 9.2 故障转移条件

必须满足：

1. 备用 Provider 已启用。
2. Provider 健康状态允许调用。
3. 熔断状态允许调用。
4. 限流允许。
5. 并发资源可用。
6. 模型能力满足原始请求。
7. 上下文窗口足够。
8. 隐私策略允许数据发送。
9. Tenant 权限允许。
10. 预算允许。
11. 请求尚未产生不可恢复的流式输出。
12. 工具调用和幂等条件允许。

## 9.3 非流式请求

非流式请求可以在未向客户端输出结果前进行故障转移。

但必须注意：

如果 Provider A 已经执行完成，只是响应丢失，那么 Provider B 重新执行可能产生重复费用。

应记录：

```text
execution_state = unknown
```

并由 Retry Safety Policy 决定是否允许继续执行。

## 9.4 流式请求

流式请求必须遵守严格规则：

**首个可见内容输出给客户端后，禁止直接切换到另一个模型并拼接结果。**

原因：

- 上下文不同。
- 生成过程不同。
- 已输出内容无法撤销。
- Tool Call 可能已经部分生成。
- JSON 输出可能已经不完整。

允许的处理：

### 尚未输出任何内容

如果上游失败，可以根据请求幂等条件重新选择 Provider。

### 已输出部分内容

- 停止当前上游请求。
- 关闭上游连接。
- 向客户端发送适当的流式错误事件（协议允许时）。
- 记录部分响应。
- 记录成本状态。
- 不切换模型拼接。

## 9.5 故障转移次数

建议：

```text
最大 Provider 切换次数：2
```

也就是：

```text
Provider A → Provider B → Provider C
```

不得无限切换。

总调用次数必须同时受到：

- 最大重试次数。
- 最大 Provider 切换次数。
- 总请求 Deadline。
- 预算。
- Provider 限流。
- 并发限制。

约束。

---

# 10. Provider Runtime 设计

## 10.1 Runtime 结构

每个 Provider 实例需要一个 Runtime。

```go
type ProviderRuntime struct {
    ProviderID string

    Enabled bool

    Health *ProviderHealthManager

    CircuitBreaker *CircuitBreaker

    RateLimiter *RateLimiter

    ConcurrencyLimiter *ConcurrencyLimiter

    TimeoutConfig TimeoutConfig

    RetryPolicy RetryPolicy

    Adapter ProviderAdapter

    UpdatedAt time.Time
}
```

## 10.2 生命周期

Provider Runtime 生命周期：

```text
CREATED
   |
   v
INITIALIZING
   |
   v
READY
   |
   +----------+
   |          |
   v          v
DEGRADED   UNAVAILABLE
   |          |
   +-----+----+
         |
         v
      RECOVERING
         |
         v
       READY
         |
         v
      STOPPING
         |
         v
       STOPPED
```

Runtime 状态和 Circuit Breaker 状态独立维护。

## 10.3 配置热更新

修改以下配置后，应支持热更新：

- RPM。
- TPM。
- 最大并发。
- 超时时间。
- 重试策略。
- 熔断阈值。
- 熔断冷却时间。
- 健康检查间隔。

热更新要求：

1. 新请求使用新配置。
2. 正在执行的请求不应突然中断，除非管理员主动禁用或安全策略要求停止。
3. 正在使用的旧 Runtime 通过引用计数或安全替换方式释放。
4. 不允许配置更新导致旧并发许可无法释放。
5. 配置更新需要审计。

---

# 11. 多实例与状态一致性

## 11.1 单实例模式

适用于：

- 开发环境。
- Windows 单机。
- 单机 Docker Compose。

熔断状态、令牌桶、并发计数可保存在进程内。

重启后：

- 健康状态重新检查。
- 熔断状态重新初始化。
- 不直接将未知 Provider 认定为健康。
- 未完成的请求按照实际执行状态处理。

## 11.2 多实例模式

多个 Gateway 实例需要避免：

- 熔断状态不一致。
- 多实例同时半开探测。
- 多实例共享限额超卖。
- 健康检查重复执行。
- 同一 Provider 被不同实例错误判断。

建议采用 PostgreSQL 作为共享状态存储。

可选后续方案：

- Redis 共享限流。
- Redis 分布式熔断状态。
- PostgreSQL Advisory Lock。
- 分布式租约。

第一阶段优先使用 PostgreSQL。

## 11.3 半开探测锁

半开状态必须保证同一个 Provider 在集群范围内不会被大量实例同时探测。

可使用 PostgreSQL Advisory Lock 或租约表实现。

建议逻辑：

```text
尝试获取 Provider Probe Lock
        |
        v
获取成功？
   +----+----+
   |         |
  是         否
   |         |
   v         v
执行探测   等待或跳过
   |
   v
更新状态
   |
   v
释放锁
```

锁必须有租约或明确的异常恢复机制，防止进程崩溃后永久占用。

---

# 12. 数据库设计

本设计沿用 MF-02 数据库总体设计和 Provider 管理表结构，不重复定义 Provider 基础实体。

建议增加以下表或字段。具体表名、字段类型应与项目现有数据库命名规范保持一致。

## 12.1 provider_health_snapshots

Provider 健康状态快照。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| provider_id | UUID | Provider ID |
| health_status | VARCHAR(32) | 健康状态 |
| circuit_state | VARCHAR(32) | 熔断状态 |
| failure_rate | NUMERIC | 失败率 |
| consecutive_failures | INTEGER | 连续失败数 |
| avg_latency_ms | BIGINT | 平均延迟 |
| last_success_at | TIMESTAMPTZ | 最近成功时间 |
| last_failure_at | TIMESTAMPTZ | 最近失败时间 |
| last_probe_at | TIMESTAMPTZ | 最近探测时间 |
| updated_at | TIMESTAMPTZ | 更新时间 |

要求：

- 每个 Provider 维护当前状态。
- 高频指标不要全部写入快照表。
- 历史趋势使用独立统计或监控系统。
- 当前状态应支持快速查询。

## 12.2 provider_failure_events

故障事件记录。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| provider_id | UUID | Provider ID |
| model_id | UUID NULL | 模型 ID |
| request_id | VARCHAR(128) | 请求 ID |
| error_code | VARCHAR(128) | 错误编码 |
| error_category | VARCHAR(64) | 错误分类 |
| http_status | INTEGER | HTTP 状态码 |
| execution_state | VARCHAR(32) | 执行状态 |
| retryable | BOOLEAN | 是否可重试 |
| retry_attempt | INTEGER | 重试次数 |
| latency_ms | BIGINT | 请求耗时 |
| created_at | TIMESTAMPTZ | 发生时间 |

要求：

- 不保存 API Key。
- 不默认保存完整 Prompt。
- 支持按 Provider、错误类型、时间查询。
- 支持按时间归档和清理。

## 12.3 provider_circuit_breaker_states

熔断器当前状态。

| 字段 | 类型 | 说明 |
|---|---|---|
| provider_id | UUID | Provider ID |
| state | VARCHAR(32) | CLOSED/OPEN/HALF_OPEN |
| opened_at | TIMESTAMPTZ NULL | 熔断开启时间 |
| next_probe_at | TIMESTAMPTZ NULL | 下次探测时间 |
| failure_count | INTEGER | 连续熔断次数 |
| half_open_successes | INTEGER | 半开成功数 |
| half_open_failures | INTEGER | 半开失败数 |
| lock_owner | VARCHAR(128) NULL | 锁持有者 |
| lease_expires_at | TIMESTAMPTZ NULL | 锁租约到期 |
| version | BIGINT | 乐观锁版本 |
| updated_at | TIMESTAMPTZ | 更新时间 |

建议：

- `provider_id` 作为主键。
- 更新使用版本号或原子条件更新。
- 半开探测使用租约锁。
- 状态变化必须写入审计事件。

## 12.4 provider_rate_limit_configs

Provider 限流配置。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| provider_id | UUID | Provider ID |
| rpm | INTEGER | 每分钟请求数 |
| tpm | BIGINT | 每分钟 Token 数 |
| burst_rpm | INTEGER | 突发请求数 |
| burst_tpm | BIGINT | 突发 Token 数 |
| max_concurrent | INTEGER | 最大并发 |
| enabled | BOOLEAN | 是否启用 |
| updated_at | TIMESTAMPTZ | 更新时间 |

## 12.5 provider_rate_limit_events

限流事件。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| provider_id | UUID | Provider ID |
| model_id | UUID NULL | 模型 ID |
| tenant_id | UUID NULL | Tenant ID |
| limit_type | VARCHAR(32) | RPM/TPM/CONCURRENCY |
| requested_value | BIGINT | 请求消耗 |
| allowed_value | BIGINT | 可用额度 |
| retry_after_ms | BIGINT | 建议等待时间 |
| created_at | TIMESTAMPTZ | 创建时间 |

## 12.6 数据存储要求

- 当前状态与历史事件分离。
- 高频统计优先放在内存或监控指标中。
- 不允许每个 Token 都写入数据库。
- 故障事件必须有保留期限。
- 熔断状态需要支持实例重启恢复。
- 状态更新必须考虑并发竞争。

---

# 13. 核心接口设计

## 13.1 CircuitBreaker 接口

```go
type CircuitBreaker interface {
    Allow(ctx context.Context) (Permit, error)

    RecordSuccess(
        ctx context.Context,
        permit Permit,
        latency time.Duration,
    ) error

    RecordFailure(
        ctx context.Context,
        permit Permit,
        err *ProviderError,
    ) error

    GetState(ctx context.Context) (CircuitState, error)

    ForceOpen(
        ctx context.Context,
        reason string,
    ) error

    Reset(
        ctx context.Context,
        operatorID string,
    ) error
}
```

`Permit` 用于标识一次允许的调用或半开探测许可。

必须防止同一个 Permit 被重复提交成功或失败结果。

## 13.2 RateLimiter 接口

```go
type RateLimiter interface {
    AllowRequest(
        ctx context.Context,
        key string,
    ) (*RateLimitPermit, error)

    ReserveTokens(
        ctx context.Context,
        key string,
        estimatedTokens int64,
    ) (*TokenPermit, error)

    CommitTokens(
        ctx context.Context,
        permit *TokenPermit,
        actualTokens int64,
    ) error

    Release(
        ctx context.Context,
        permit *TokenPermit,
    ) error

    GetStatus(
        ctx context.Context,
        key string,
    ) (*RateLimitStatus, error)
}
```

要求：

- Permit 必须支持幂等提交和释放。
- 不允许重复归还令牌。
- 预留和实际消耗需要有差额调整。
- 统计信息需要标记估算值或实际值。

## 13.3 Health Manager 接口

```go
type ProviderHealthManager interface {
    Check(
        ctx context.Context,
        providerID string,
    ) (*HealthResult, error)

    RecordSuccess(
        ctx context.Context,
        providerID string,
        latency time.Duration,
    ) error

    RecordFailure(
        ctx context.Context,
        providerID string,
        err *ProviderError,
    ) error

    GetStatus(
        ctx context.Context,
        providerID string,
    ) (*ProviderHealth, error)

    ListStatus(
        ctx context.Context,
    ) ([]ProviderHealth, error)
}
```

## 13.4 Retry Executor 接口

```go
type RetryExecutor interface {
    Execute(
        ctx context.Context,
        policy RetryPolicy,
        operation Operation,
    ) (*ExecutionResult, error)
}
```

Operation 必须包含：

- Provider ID。
- Model ID。
- 请求标识。
- 请求截止时间。
- 幂等策略。
- 执行状态。
- 取消函数。
- 调用函数。

## 13.5 Provider Runtime 接口

```go
type ProviderRuntimeManager interface {
    GetRuntime(
        ctx context.Context,
        providerID string,
    ) (*ProviderRuntime, error)

    Reload(
        ctx context.Context,
        providerID string,
    ) error

    Disable(
        ctx context.Context,
        providerID string,
    ) error

    Enable(
        ctx context.Context,
        providerID string,
    ) error
}
```

---

# 14. Go 项目目录建议

在现有 Provider 模块基础上扩展：

```text
internal/
├── provider/
│   ├── adapter/
│   │   ├── openai/
│   │   ├── deepseek/
│   │   ├── ollama/
│   │   ├── openai_compatible/
│   │   ├── volcplan/          # volc_agent_plan / volc_coding_plan
│   │   └── aliyunplan/        # aliyun_token_plan
│   │
│   ├── runtime/
│   │   ├── runtime.go
│   │   ├── manager.go
│   │   └── lifecycle.go
│   │
│   ├── health/
│   │   ├── manager.go
│   │   ├── checker.go
│   │   ├── passive.go
│   │   └── status.go
│   │
│   ├── circuitbreaker/
│   │   ├── breaker.go
│   │   ├── state.go
│   │   ├── policy.go
│   │   ├── memory_store.go
│   │   └── postgres_store.go
│   │
│   ├── ratelimit/
│   │   ├── limiter.go
│   │   ├── token_bucket.go
│   │   ├── concurrency.go
│   │   ├── reservation.go
│   │   └── postgres_store.go
│   │
│   ├── retry/
│   │   ├── executor.go
│   │   ├── policy.go
│   │   ├── backoff.go
│   │   └── safety.go
│   │
│   ├── errors/
│   │   ├── errors.go
│   │   ├── classifier.go
│   │   └── mapper.go
│   │
│   └── events/
│       ├── event.go
│       └── publisher.go
│
├── application/
│   ├── executor.go
│   ├── failover.go
│   └── request_lifecycle.go
│
└── router/
    ├── candidate_filter.go
    └── availability.go
```

要求：

- 目录和现有项目结构冲突时优先遵循现有结构。
- 不得为了实现本模块重复创建 Provider Adapter。
- 熔断、限流、重试接口必须可单元测试。
- 所有时间相关逻辑尽可能注入 Clock，避免测试依赖真实等待。

---

# 15. 管理后台功能设计

## 15.1 Provider 状态列表

管理后台 Provider 列表需要增加：

| 字段 | 说明 |
|---|---|
| Provider | Provider 名称 |
| 类型 | OpenAI、DeepSeek、Ollama 等 |
| 启用状态 | Enabled/Disabled |
| 健康状态 | Healthy/Degraded/Unavailable |
| 熔断状态 | Closed/Open/Half Open |
| 失败率 | 时间窗口失败率 |
| 平均延迟 | 平均请求耗时 |
| RPM | 当前请求速率 |
| TPM | 当前 Token 速率 |
| 并发 | 当前并发请求数 |
| 最近成功 | 最近一次成功时间 |
| 最近故障 | 最近一次故障时间 |

## 15.2 Provider 详情页

建议提供以下标签页：

1. 基本信息。
2. 模型列表。
3. 健康状态。
4. 故障事件。
5. 熔断记录。
6. 限流配置。
7. 请求统计。
8. 配置历史。

## 15.3 管理操作

支持：

- 手动健康检查。
- 手动开启熔断。
- 手动重置熔断。
- 临时禁用 Provider。
- 恢复 Provider。
- 修改限流参数。
- 修改并发参数。
- 修改重试策略。
- 查看最近错误。
- 查看最近探测记录。

危险操作必须：

- 二次确认。
- 权限校验。
- 记录操作人。
- 记录操作时间。
- 记录修改前后值。
- 记录操作原因。

手动 Reset 不能直接将 Provider 视为健康。

建议：

```text
管理员重置熔断
      |
      v
进入 HALF_OPEN 或等待主动健康检查
      |
      v
探测成功
      |
      v
恢复 CLOSED
```

这样可以避免上游仍然故障时管理员误操作导致故障流量重新进入。

## 15.4 状态颜色建议

- Healthy：绿色。
- Degraded：黄色。
- Unavailable：红色。
- Unknown：灰色。
- Circuit Open：红色。
- Circuit Half Open：橙色。

---

# 16. 监控指标与告警

## 16.1 必须采集的指标

建议使用 Prometheus 格式暴露指标。

### 请求指标

```text
modelflow_provider_requests_total
modelflow_provider_requests_success_total
modelflow_provider_requests_failed_total
modelflow_provider_request_duration_seconds
```

标签：

- provider_id
- provider_type
- model_id
- error_category
- request_mode

禁止直接使用 request_id、user_id 作为 Prometheus 标签，避免高基数。

### 熔断指标

```text
modelflow_provider_circuit_state
modelflow_provider_circuit_transitions_total
modelflow_provider_circuit_probe_total
```

### 限流指标

```text
modelflow_provider_rate_limit_rejected_total
modelflow_provider_rate_limit_requests_per_second
modelflow_provider_rate_limit_tokens_per_second
modelflow_provider_concurrent_requests
modelflow_provider_concurrency_rejected_total
```

### 重试指标

```text
modelflow_provider_retry_attempts_total
modelflow_provider_retry_exhausted_total
modelflow_provider_failover_total
```

### 健康指标

```text
modelflow_provider_health_status
modelflow_provider_health_check_total
modelflow_provider_health_check_duration_seconds
```

## 16.2 告警规则

| 告警名称 | 触发条件 | 级别 |
|---|---|---|
| Provider 不可用 | Unavailable 持续 2 分钟 | Critical |
| Provider 熔断 | Circuit Open | Warning |
| Provider 持续熔断 | Open 持续 5 分钟 | Critical |
| Provider 高失败率 | 5 分钟失败率超过 30% | Warning |
| Provider 严重失败 | 5 分钟失败率超过 60% | Critical |
| Provider 高延迟 | P95 超过配置阈值 | Warning |
| Provider 429 激增 | 5 分钟 429 比例超过 20% | Warning |
| Provider 认证错误 | 连续出现 401/403 | Critical |
| Provider 额度耗尽 | Quota Exhausted | Critical |
| 限流持续触发 | 持续超过配置阈值 | Warning |
| 熔断探测失败 | 半开探测失败 | Warning |

告警必须增加最小样本量条件，避免低流量 Provider 因少量请求失败产生误报。

---

# 17. 安全要求

## 17.1 API Key 保护

- API Key 使用 Secret Manager 管理。
- 数据库只存储加密后的凭据。
- 日志不得输出完整密钥。
- 健康检查不能将密钥暴露给前端。
- 错误响应不能包含 Authorization Header。

## 17.2 SSRF 防护

Provider Base URL 需要：

- 限制允许的协议。
- 默认只允许 HTTPS。
- Ollama 本地地址使用明确的配置白名单。
- 防止访问云平台 Metadata 地址。
- 防止访问不允许的内网地址。
- DNS 解析后检查最终 IP。
- 防止 DNS Rebinding。
- 限制重定向目标。
- 禁止通过重定向泄露 Authorization Header。

## 17.3 故障探测安全

- 不使用真实用户 Prompt 做健康检查。
- 不将用户隐私数据发送到其他 Provider。
- 探测请求设置独立标识。
- 探测调用成本独立统计。
- 探测接口限制频率。
- 管理员手动探测必须审计。

## 17.4 防止重试攻击

- 限制最大重试次数。
- 使用指数退避和抖动。
- 限制全局重试并发。
- 取消后禁止继续重试。
- 预算不足禁止继续重试。
- 熔断状态下禁止普通重试。
- 对有副作用工具调用执行幂等检查。

---

# 18. 异常场景处理

| 场景 | 处理方式 |
|---|---|
| Provider 连接失败 | 分类记录，有限重试，必要时熔断 |
| Provider 429 | 解析 Retry-After，限流退避 |
| Provider 401 | 标记认证异常，不重试 |
| Provider 403 | 标记权限异常，不重试 |
| Provider 500 | 计入失败统计，有限重试 |
| Provider 503 | 计入失败统计，必要时熔断 |
| Provider 响应超时 | 检查执行状态，再决定重试 |
| Provider 响应丢失 | 标记执行状态未知 |
| Ollama 服务退出 | 标记不可用，执行恢复检查 |
| Ollama 模型未加载 | 区分模型加载和服务故障 |
| Ollama 显存不足 | 记录资源错误，限制并发 |
| 多实例同时半开 | 使用共享探测锁 |
| 数据库暂时不可用 | 根据部署模式使用保守策略 |
| Redis 不可用 | 降级到本地限流并告警，不能假装全局限流仍然有效 |
| 用户取消请求 | 取消上游，不计入熔断失败 |
| Gateway 重启 | 恢复配置，重新检查健康状态 |
| 流式输出中断 | 停止当前调用，不拼接其他模型结果 |
| 工具执行结果未知 | 不自动重复执行副作用工具 |

## 18.1 数据库不可用时的降级

熔断、限流的状态存储如果不可用，必须有明确策略。

单实例模式：

- 本地熔断器继续工作。
- 本地限流继续工作。
- 标记状态存储降级。

多实例模式：

- 不允许宣称共享熔断和共享限流仍然有效。
- 可以进入保守本地限流模式。
- 关键 Provider 可以暂时停止接收新请求。
- 记录数据库异常。
- 数据库恢复后重新同步状态。

---

# 19. 测试设计

## 19.1 单元测试

### Error Classifier

测试：

- HTTP 400。
- HTTP 401。
- HTTP 403。
- HTTP 404。
- HTTP 429。
- HTTP 500。
- HTTP 503。
- DNS 错误。
- TCP 错误。
- 超时。
- Context Cancel。
- Provider 专属错误码。
- 账户额度耗尽。

### Circuit Breaker

测试：

1. CLOSED 正常允许请求。
2. 达到失败阈值后 OPEN。
3. OPEN 拒绝普通请求。
4. 冷却时间未到不能进入 HALF_OPEN。
5. 冷却时间到后进入 HALF_OPEN。
6. 半开只允许配置数量的探测。
7. 半开成功达到阈值后 CLOSED。
8. 半开失败重新 OPEN。
9. 忽略不应计入熔断的错误。
10. 并发状态更新不会破坏状态机。
11. Permit 不能重复提交。
12. 重启后状态恢复符合配置。

### Rate Limiter

测试：

- RPM 限流。
- TPM 限流。
- Burst。
- Token 预留。
- Token 差额调整。
- 预留释放。
- 重复提交。
- 并发请求。
- 多维度限流。
- 多实例共享限额。
- 限流器异常降级。

### Retry Executor

测试：

- 最大重试次数。
- 指数退避。
- 随机抖动。
- Retry-After。
- 请求 Deadline。
- Context Cancel。
- 不可重试错误。
- 幂等检查。
- 有副作用工具调用禁止无条件重试。
- 执行状态未知时的安全判断。

## 19.2 集成测试

必须模拟以下 Provider：

| 模拟场景 | 预期结果 |
|---|---|
| 正常返回 | 请求成功 |
| 延迟 10 秒 | 超时策略生效 |
| 连续返回 500 | 达到阈值后熔断 |
| 连续返回 429 | 限流策略生效 |
| 返回 Retry-After | 按要求等待 |
| 连接直接断开 | 分类为网络异常 |
| 请求发送后断开 | 执行状态标记未知 |
| 认证失败 | 不重试 |
| 模型不存在 | 不熔断整个 Provider |
| 服务恢复 | 半开探测成功后恢复 |
| 多实例同时探测 | 只允许受控探测 |
| 流式中断 | 不拼接备用模型内容 |

## 19.3 并发测试

至少测试：

- 100 个并发请求。
- 1000 个并发请求的限流压力测试。
- 多个 Worker 同时重试。
- 多个实例同时触发熔断。
- 多个实例同时进入半开。
- Provider 配置热更新期间请求执行。
- 请求取消期间并发许可释放。

以上是测试场景规模，不代表必须支持 1000 个并发模型请求。实际性能目标应根据部署资源另行验收。

## 19.4 故障注入

建议提供 Mock Provider：

```text
/internal/test/mock-provider
```

仅允许在测试环境启用。

支持模拟：

- 500。
- 502。
- 503。
- 504。
- 429。
- Timeout。
- Connection Reset。
- Slow Response。
- Invalid JSON。
- Stream Interrupted。
- Partial Stream。
- Quota Exhausted。

生产环境必须禁用该接口。

---

# 20. AI 编程工具开发任务拆分

## Phase 1：统一错误体系（P0）

任务：

1. 创建 ProviderError。
2. 创建 ErrorCategory。
3. 创建 ExecutionState。
4. 实现标准 HTTP 错误映射。
5. 实现 OpenAI 错误映射。
6. 实现 DeepSeek 错误映射。
7. 实现 Ollama 错误映射。
8. 实现 Compatible Provider 错误映射。
9. 增加错误单元测试。

验收：

- 所有 Adapter 返回统一错误。
- 不丢失原始 HTTP 状态码。
- 不记录敏感凭据。
- 能识别 429 和账户额度耗尽。
- 能识别请求是否可能已经发送。

## Phase 2：超时与并发控制（P0）

任务：

1. 建立 TimeoutConfig。
2. 配置 HTTP Transport。
3. 实现整体请求 Deadline。
4. 实现 Read Idle Timeout。
5. 实现 Concurrency Limiter。
6. 实现并发许可释放。
7. 为 Ollama 配置独立并发策略。
8. 增加取消和超时测试。

验收：

- 所有上游请求受 Deadline 控制。
- 请求结束后并发许可必定释放。
- 取消请求能够取消上游。
- 本地 Ollama 不会无限堆积请求。

## Phase 3：重试系统（P0）

任务：

1. 实现 RetryPolicy。
2. 实现 RetryExecutor。
3. 实现指数退避。
4. 实现随机抖动。
5. 实现 Retry-After。
6. 实现请求幂等判断。
7. 实现总 Deadline 控制。
8. 实现重试事件记录。
9. 禁止 Adapter 内部重复重试。

验收：

- 所有重试由统一执行器控制。
- 不可重试错误不重复调用。
- 超过最大次数停止。
- 请求取消后停止重试。
- 有副作用工具调用不能无条件重试。

## Phase 4：熔断系统（P0）

任务：

1. 实现 Circuit Breaker 状态机。
2. 实现 CLOSED 状态统计。
3. 实现 OPEN 状态。
4. 实现 HALF_OPEN 探测。
5. 实现冷却时间指数退避。
6. 实现半开探测许可。
7. 实现内存存储。
8. 实现 PostgreSQL 存储。
9. 实现状态恢复。
10. 实现并发测试。

验收：

- 熔断状态转换正确。
- 熔断开启后普通请求被拒绝。
- 半开探测并发受控。
- 多实例不会无控制地同时探测。
- 状态可以持久化和恢复。

## Phase 5：健康检查系统（P0）

任务：

1. 实现主动健康检查。
2. 实现被动健康统计。
3. 实现健康状态枚举。
4. 实现健康状态更新。
5. 实现恢复检查。
6. 实现健康检查调度。
7. 实现探测成本记录。
8. 实现 Provider 状态 API。

验收：

- 管理后台能看到 Provider 健康状态。
- 主动和被动健康检查均有效。
- 健康检查不会频繁消耗模型费用。
- 鉴权异常和服务故障可以区分。

## Phase 6：限流系统（P0）

任务：

1. 实现 Token Bucket。
2. 实现 RPM 限流。
3. 实现 TPM 预留和提交。
4. 实现 Provider 并发限制。
5. 实现 Model 级限流。
6. 实现 Tenant 级限流接口。
7. 实现 PostgreSQL 共享限流。
8. 实现限流状态 API。
9. 实现限流事件记录。

验收：

- 超过限额的请求被正确拒绝。
- 不发生明显并发超卖。
- Token 预留可以提交和释放。
- 多实例限流模式有明确状态标识。

## Phase 7：Application 故障转移（P0）

任务：

1. 接入 RetryExecutor。
2. 接入 Circuit Breaker。
3. 接入 Rate Limiter。
4. 接入 Health Manager。
5. 实现候选 Provider 过滤。
6. 实现非流式故障转移。
7. 实现流式安全处理。
8. 实现预算二次校验。
9. 实现故障转移次数限制。
10. 实现成本核算和执行状态记录。

验收：

- 非流式请求可以安全故障转移。
- 不满足能力的模型不会被选中。
- 隐私限制不会被绕过。
- 流式输出后不会跨模型拼接。
- 故障转移不会造成无限调用。

## Phase 8：管理后台与监控（P1）

任务：

1. Provider 健康状态列表。
2. 熔断状态展示。
3. 限流参数配置。
4. 并发参数配置。
5. 手动健康检查。
6. 熔断重置。
7. 故障事件列表。
8. 指标展示。
9. 告警配置。
10. 管理操作审计。

验收：

- 管理员可以查看和管理 Provider 故障状态。
- 所有危险操作经过权限检查。
- 修改记录完整。
- 状态展示与后端一致。

---

# 21. 功能优先级

| 功能 | 优先级 | 说明 |
|---|---|---|
| 统一错误分类 | P0 | 基础能力 |
| 请求超时 | P0 | 必须实现 |
| 并发限制 | P0 | 防止资源耗尽 |
| 统一重试 | P0 | 防止重试失控 |
| 熔断状态机 | P0 | 防止故障扩散 |
| Provider 健康检查 | P0 | 支持路由筛选 |
| RPM 限流 | P0 | 基础账户保护 |
| TPM 限流 | P0 | 成本与账户保护 |
| 非流式故障转移 | P0 | 提高可用性 |
| 流式中断保护 | P0 | 防止输出错误 |
| 多实例熔断状态 | P1 | 生产集群能力 |
| 多实例共享限流 | P1 | 集群配额管理 |
| 模型级熔断 | P1 | 更细粒度隔离 |
| 自适应限流 | P2 | 根据实时表现动态调整 |
| 自动限流学习 | P2 | 根据上游响应优化配置 |

---

# 22. 性能与可靠性要求

## 22.1 性能要求

- 本地熔断检查应保持低延迟。
- 本地限流检查不得进行不必要的数据库往返。
- Provider 状态查询应支持缓存。
- 高频请求统计不得全部同步写入数据库。
- 限流拒绝应快速返回。
- 健康检查不得阻塞普通业务请求。
- 熔断状态更新应避免全局锁竞争。

## 22.2 可靠性要求

- 所有并发许可必须能够释放。
- 所有重试必须有次数上限。
- 所有请求必须有 Deadline。
- 所有熔断状态必须可观测。
- 所有故障事件必须能够追踪。
- 多实例探测必须有锁或租约。
- 数据库异常必须有降级策略。
- Provider 恢复后必须能够自动恢复路由资格。

## 22.3 成本控制要求

必须统计：

- 正常请求成本。
- 重试请求成本。
- 故障转移请求成本。
- 健康探测成本。
- 失败但可能已经执行的请求成本。
- 本地 Ollama 资源成本。

不能因为请求最终失败就将所有调用成本归零。

对于执行状态未知的请求，应记录：

```text
cost_status = pending_reconciliation
```

后续通过 Provider usage、账单或其他可用信息进行核对。

---

# 23. 最终验收标准

本模块完成后必须满足：

1. 所有 Provider Adapter 使用统一错误结构。
2. 所有请求支持独立超时配置。
3. 所有请求受并发控制。
4. 重试由统一 RetryExecutor 管理。
5. 不允许 Adapter 内部无限重试。
6. 支持指数退避和随机抖动。
7. 支持 Retry-After。
8. 支持请求幂等判断。
9. 支持 CLOSED、OPEN、HALF_OPEN 三态熔断。
10. 支持自动熔断和自动恢复。
11. 支持主动健康检查和被动健康检查。
12. 支持 RPM、TPM 和并发限制。
13. 支持 Provider 级限流。
14. 支持 Model 级限流扩展。
15. 支持非流式故障转移。
16. 流式输出后禁止跨模型拼接。
17. 不允许对有副作用工具调用无条件重试。
18. 不允许绕过预算和隐私策略进行故障转移。
19. 支持故障事件和恢复事件审计。
20. 管理后台能够展示健康、熔断和限流状态。
21. Linux Docker 环境能够正常运行。
22. Windows 环境能够正常运行。
23. 支持单实例运行，不强制依赖 Redis。
24. 为多实例共享状态预留实现能力。
25. 通过单元测试、集成测试、并发测试和故障注入测试。

---

# 24. 交付物清单

开发完成后需要提交：

| 交付物 | 内容 |
|---|---|
| ProviderError | 统一错误体系 |
| ErrorClassifier | 错误分类器 |
| TimeoutManager | 超时管理 |
| RetryExecutor | 统一重试执行器 |
| CircuitBreaker | 熔断器 |
| RateLimiter | 限流器 |
| ConcurrencyLimiter | 并发控制器 |
| HealthManager | 健康检查管理器 |
| ProviderRuntime | Provider 运行时 |
| FailoverExecutor | 故障转移执行器 |
| Database Migration | 数据库迁移 |
| Management API | 状态管理接口 |
| Frontend | Provider 状态管理页面 |
| Metrics | Prometheus 指标 |
| Tests | 自动化测试 |
| Documentation | 配置与运维说明 |

---

# 25. 与后续模块的关系

本模块是 Provider 可靠性基础设施，后续模块需要遵循以下约束：

1. Prompt Engine 不直接操作 Provider 熔断状态。
2. Router 必须读取 Provider 可用性信息。
3. Quality 不直接重试或切换 Provider。
4. Application 负责调用重试和故障转移编排。
5. Cost 负责核算所有实际发生的调用成本。
6. Budget 负责重试前的预算预留和最终结算。
7. Logging 负责记录故障、熔断、恢复和限流事件。
8. Worker 需要使用相同的重试和限流规范。
9. Provider Adapter 不允许绕过统一 Runtime 执行调用。

**本设计的最终目标不是让每个 Provider 永远不出故障，而是在 Provider 发生故障时，将影响范围、恢复时间、额外费用和用户体验损失控制在可接受范围内。**