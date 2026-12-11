# MF-04-004 DeepSeek Provider Adapter 详细设计与开发任务书

**文档编号：** MF-04-004  
**文档名称：** DeepSeek Provider Adapter 详细设计与开发任务书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**所属模块：** Provider  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL  
**目标部署环境：** Linux Docker / Windows  
**文档状态：** 开发实施基线

---

## 1. 文档目的

本文档用于指导 AI 编程工具完成 ModelFlow AI 中 DeepSeek Provider Adapter 的设计、编码、测试和集成。

DeepSeek Provider Adapter 是 ModelFlow AI 接入 DeepSeek 云端模型的协议适配组件，负责将 ModelFlow AI 内部统一请求转换为 DeepSeek API 请求，并将 DeepSeek 返回的数据转换为内部统一响应。

本模块必须实现：

1. DeepSeek Provider 实例配置与连接管理。
2. DeepSeek 模型注册与模型能力声明。
3. Chat Completions 非流式调用。
4. Chat Completions SSE 流式调用。
5. Tool Calling 协议转换。
6. JSON / Structured Output 能力适配。
7. Reasoning / 思考过程相关字段的兼容处理。
8. Token Usage 解析。
9. DeepSeek 错误响应映射。
10. 超时、取消、限流和连接异常处理。
11. 健康检查和连接测试。
12. 密钥安全与日志脱敏。
13. Provider 与 Model Registry 集成。
14. 完整的自动化测试。

本文档不负责重新定义 ModelFlow AI 的总体 Provider 架构。具体模块边界以以下文档为准：

- `MF-01-001-系统总体架构设计说明书-V1.0.md`
- `MF-01-002-模块边界与职责设计说明书-V1.0.md`
- `MF-01-003-核心业务流程与时序设计说明书-V1.0.md`
- `MF-03-004-Provider 管理与模型注册 API 详细设计说明书-V1.0.md`
- `MF-04-001-Provider 插件架构与适配器开发规范-V1.0.md`
- `MF-03-002-OpenAI兼容API详细设计说明书-V1.0.md`

---

## 2. 模块定位与职责边界

### 2.1 模块定位

DeepSeek Adapter 是 Provider 层中的一个具体协议实现。

内部统一调用关系：

```text
Gateway
   |
   v
Application
   |
   v
Router
   |
   v
Provider Manager
   |
   v
DeepSeek Provider Adapter
   |
   v
DeepSeek API
```

Adapter 只负责协议适配和上游请求执行，不负责业务决策。

### 2.2 必须实现的职责

| 功能 | 是否负责 | 说明 |
|---|---|---|
| DeepSeek API 请求转换 | 是 | 内部请求转换为上游协议 |
| DeepSeek API 调用 | 是 | 发送 HTTP 请求 |
| SSE 数据解析 | 是 | 解析上游流式事件 |
| Tool Calling 转换 | 是 | 仅转换协议，不执行工具 |
| Usage 解析 | 是 | 解析上游 Token 用量 |
| 错误码转换 | 是 | 映射为内部错误 |
| 健康检查 | 是 | 测试上游连接状态 |
| 模型能力声明 | 配合 | 由 Model Registry 管理 |
| 模型选择 | 否 | 由 Router 决策 |
| Prompt 优化 | 否 | 由 Prompt Engine 负责 |
| 质量评估 | 否 | 由 Quality 模块负责 |
| 预算控制 | 否 | 由 Budget 模块负责 |
| 成本计算 | 否 | 由 Cost 模块负责 |
| 工具执行 | 否 | 由 Application / Tool Executor 负责 |
| 自动故障转移 | 否 | 由 Application / RetryExecutor 负责 |

### 2.3 设计原则

1. 不在 Adapter 中硬编码路由策略。
2. 不在 Adapter 中进行 Prompt 优化。
3. 不直接修改用户原始消息。
4. 不将 System、Developer、User、Assistant、Tool 消息混合。
5. 不在 Adapter 中执行工具调用。
6. 不在 Adapter 内部无限重试。
7. 不将 Usage 缺失解释为零成本。
8. 不将 DeepSeek 本地化为独立的业务逻辑中心。
9. 所有调用均支持 Context 取消。
10. 所有错误必须转换为 ModelFlow AI 统一错误结构。

---

## 3. DeepSeek API 接入规范

### 3.1 API 基本配置

DeepSeek 官方 API 采用 OpenAI 兼容的 Chat Completions 接口形式。

默认配置：

| 配置项 | 默认值 |
|---|---|
| Provider Type | `deepseek` |
| Provider Name | `DeepSeek` |
| Base URL | `https://api.deepseek.com` |
| Chat Endpoint | `/chat/completions` |
| Models Endpoint | `/models` |
| Authentication | Bearer Token |
| Content-Type | `application/json` |
| Accept | `application/json` 或 `text/event-stream` |
| 默认协议 | OpenAI Compatible Chat Completions |

实际部署时允许管理员修改 Base URL，但必须经过 SSRF 和出站访问安全校验。

API Key 必须通过 Secret Manager 管理。

### 3.2 API 地址拼接

Adapter 统一使用内部 URL Builder 生成请求地址。

```go
type EndpointConfig struct {
    BaseURL       string
    ChatPath      string
    ModelsPath    string
    HealthPath    string
}
```

默认配置：

```go
EndpointConfig{
    BaseURL:    "https://api.deepseek.com",
    ChatPath:   "/chat/completions",
    ModelsPath: "/models",
}
```

要求：

- Base URL 和 Endpoint Path 分开保存。
- 不允许直接字符串拼接造成重复斜杠或路径错误。
- 不允许用户传入完整的任意请求 URL 覆盖内部 Endpoint。
- 仅允许 HTTP/HTTPS 中经过安全策略批准的地址。
- 生产环境默认要求 HTTPS。
- 禁止请求跳转到未授权域名。
- 不得允许自定义 Base URL 绕过 SSRF 防护。

### 3.3 认证方式

请求头：

```http
Authorization: Bearer YOUR_DEEPSEEK_API_KEY
Content-Type: application/json
Accept: application/json
```

认证实现要求：

1. API Key 从 Secret Manager 读取。
2. 不将 API Key 保存到普通 Provider 配置 JSON。
3. 不允许 API Key 出现在日志、错误信息、Trace 或审计详情中。
4. 管理后台只能展示脱敏结果。
5. 更新 API Key 时采用独立 Secret 更新流程。
6. API Key 不允许通过普通 GET 接口返回。
7. 删除 Provider 时根据密钥引用关系执行安全清理。

---

## 4. DeepSeek 模型注册设计

### 4.1 模型注册原则

Provider 与 Model Registry 必须分离。

一个 DeepSeek Provider 实例可以注册多个模型。

模型名称以 DeepSeek 官方实际支持的模型标识为准，不允许根据历史型号或网上资料直接认定某模型仍然可用。

初始模型标识可配置为：

| 模型标识 | 用途定位 | 注册要求 |
|---|---|---|
| `deepseek-chat` | 通用对话模型 | 以官方当前模型说明为准 |
| `deepseek-reasoner` | 推理模型 | 以官方当前模型说明为准 |

上述名称只是初始配置参考，不能将其永久写死为唯一可用模型。

模型名称、上下文窗口、最大输出 Token、工具调用能力、JSON 输出能力、视觉能力、推理能力等均由 Model Registry 保存。

### 4.2 Model Registry 数据结构

```go
type DeepSeekModelConfig struct {
    ModelID              string
    DisplayName          string
    ProviderID           string

    Enabled              bool

    ContextWindow        int
    MaxOutputTokens      int

    SupportsStreaming    bool
    SupportsToolCalling  bool
    SupportsJSONMode     bool
    SupportsReasoning    bool

    SupportsVision       bool
    SupportsEmbeddings   bool

    SupportsTemperature bool
    SupportsTopP         bool

    InputPricePerMillion  float64
    OutputPricePerMillion float64

    PriceCurrency         string
    PriceVersion          string

    Metadata              map[string]any
}
```

说明：

- 该结构是注册配置的设计示例。
- 实际价格必须通过 Cost 模块维护。
- 价格不得作为 Adapter 内部固定常量。
- 不确定的能力必须标记为 `unknown`，不能默认支持。
- 模型能力变化时应更新能力快照和版本。

### 4.3 模型能力声明

建议采用统一能力字段：

```go
type ModelCapabilities struct {
    ChatCompletion  CapabilityStatus
    Streaming       CapabilityStatus
    ToolCalling     CapabilityStatus
    JSONMode        CapabilityStatus
    Reasoning       CapabilityStatus
    Vision          CapabilityStatus
    Embeddings      CapabilityStatus
    FunctionCalling CapabilityStatus
}
```

状态：

```go
type CapabilityStatus string

const (
    CapabilitySupported CapabilityStatus = "supported"
    CapabilityUnsupported CapabilityStatus = "unsupported"
    CapabilityUnknown CapabilityStatus = "unknown"
)
```

Router 只能使用 Model Registry 中已经确认的能力。

例如：

- Tool Calling 请求不能路由到未确认支持 Tool Calling 的模型。
- 图片输入不能路由到未确认支持 Vision 的模型。
- JSON Mode 请求不能路由到未确认支持 JSON 输出的模型。

---

## 5. 内部统一接口设计

### 5.1 Provider Adapter 接口

DeepSeek Adapter 必须实现项目统一 Provider 接口。

```go
type ProviderAdapter interface {
    Type() string

    ValidateConfig(
        ctx context.Context,
        config ProviderConfig,
    ) error

    TestConnection(
        ctx context.Context,
        config ProviderConfig,
    ) (*ConnectionTestResult, error)

    ListModels(
        ctx context.Context,
        config ProviderConfig,
    ) ([]ProviderModel, error)

    Chat(
        ctx context.Context,
        request ChatRequest,
    ) (*ChatResponse, error)

    ChatStream(
        ctx context.Context,
        request ChatRequest,
    ) (<-chan StreamEvent, error)

    HealthCheck(
        ctx context.Context,
        config ProviderConfig,
    ) (*HealthStatus, error)
}
```

如果现有统一接口与上述示例存在差异，以项目统一接口为准，不允许为 DeepSeek 单独创建一套不兼容的调用体系。

### 5.2 Provider 配置结构

```go
type DeepSeekProviderConfig struct {
    ProviderID string

    BaseURL string

    APIKeySecretRef string

    TimeoutSeconds int

    MaxIdleConns int
    MaxConnsPerHost int

    ProxyEnabled bool
    ProxySecretRef string

    TLSVerify bool

    Enabled bool

    ExtraHeaders map[string]string
}
```

安全要求：

- `APIKeySecretRef` 只保存 Secret 引用。
- 禁止通过 `ExtraHeaders` 覆盖 Authorization、Host、Content-Length 等受保护请求头。
- 禁止通过配置关闭生产环境 TLS 证书验证。
- 代理地址必须经过安全校验。
- 代理认证信息必须使用 Secret Manager。

### 5.3 内部 Chat 请求结构

Adapter 接收统一内部请求：

```go
type ChatRequest struct {
    RequestID string

    ProviderID string
    ModelID string

    Messages []Message

    Temperature *float64
    TopP *float64

    MaxTokens *int

    Stop []string

    Stream bool

    Tools []ToolDefinition
    ToolChoice any

    ResponseFormat *ResponseFormat

    Metadata map[string]any
}
```

必须保留：

- 原始消息 Role。
- 消息顺序。
- 文本内容。
- Tool Call ID。
- Tool Result 对应关系。
- 图片等多模态内容引用。
- 结构化输出约束。

不得在 Adapter 内部擅自删除或合并消息。

---

## 6. Chat Completions 请求转换

### 6.1 请求接口

```http
POST /chat/completions
```

### 6.2 请求结构

示例：

```json
{
  "model": "deepseek-chat",
  "messages": [
    {
      "role": "system",
      "content": "You are a helpful assistant."
    },
    {
      "role": "user",
      "content": "Explain aluminum futures."
    }
  ],
  "stream": false
}
```

Adapter 必须实现内部请求与 DeepSeek 请求之间的双向结构映射。

### 6.3 参数映射

| 内部字段 | 上游字段 | 处理规则 |
|---|---|---|
| ModelID | model | 必须映射 |
| Messages | messages | 必须映射 |
| Temperature | temperature | 按能力声明处理 |
| TopP | top_p | 按能力声明处理 |
| MaxTokens | max_tokens / max_completion_tokens | 按官方接口版本及模型支持情况处理 |
| Stop | stop | 按能力声明处理 |
| Stream | stream | 必须支持 |
| Tools | tools | 按模型能力处理 |
| ToolChoice | tool_choice | 按模型能力处理 |
| ResponseFormat | response_format | 按能力处理 |

参数处理原则：

1. 不支持的参数不得静默伪装为已生效。
2. 用户明确指定参数时，若模型不支持，应返回可识别的参数错误，或由上层根据策略决定是否允许忽略。
3. 不得擅自改变用户指定的采样参数。
4. 不得向上游发送未经验证的任意参数。
5. 对厂商特有参数采用显式扩展字段。
6. 不同模型之间的参数差异由 Model Registry 和参数映射层处理。

### 6.4 Max Tokens 兼容

不同 API 版本或模型可能使用不同的输出长度参数。

实现时必须：

- 明确支持的参数名称。
- 避免同时发送互相冲突的长度字段。
- 不允许简单将所有请求统一改为某一个字段而不考虑模型兼容性。
- 发生参数不兼容错误时，映射为 `UPSTREAM_INVALID_PARAMETER`。
- 不得通过无限次删参数重试来掩盖配置错误。

### 6.5 请求体扩展字段

允许通过受控的扩展结构支持厂商特有参数。

```go
type ProviderRequestExtension struct {
    ProviderType string
    Fields map[string]any
}
```

约束：

- 扩展字段必须经过白名单验证。
- 不允许覆盖 `model`、`messages`、`stream` 等核心字段。
- 不允许传递内部 Secret。
- 不允许透传内部路由策略和预算信息。
- 扩展字段必须记录 Schema 版本。

---

## 7. Reasoning 模型兼容设计

### 7.1 设计目标

DeepSeek 推理模型可能存在专用的推理内容字段和 Token 统计字段。

ModelFlow AI 必须能够区分：

- 用户可见回答。
- 模型推理相关内容。
- 输入 Token。
- 输出 Token。
- 推理 Token（如果上游提供）。
- 缓存命中 Token（如果上游提供）。

不得将推理内容错误地拼接到普通回答中。

### 7.2 内部响应结构

建议扩展统一响应结构：

```go
type ChatResponse struct {
    ID string

    Model string

    Choices []ChatChoice

    Usage UsageResult

    ProviderMetadata map[string]any
}

type ChatChoice struct {
    Index int

    Message Message

    FinishReason string

    ReasoningContent string
}
```

注意：

- `ReasoningContent` 是否可获得，取决于实际上游响应。
- 不得假定所有模型都会返回推理内容。
- 不得将推理内容自动暴露给普通终端用户。
- 是否记录或保存推理内容由隐私与审计策略决定。
- 如果上游只返回普通回答，内部字段保持空值。
- 不得通过猜测或文本规则生成虚假的推理内容。

### 7.3 推理内容安全

推理内容应视为敏感的模型内部数据。

默认规则：

1. 不进入普通业务日志。
2. 不在管理后台默认展示。
3. 不作为用户可见回答输出。
4. 不用于 Prompt 自动拼接。
5. 只有明确授权的调试或审计功能才允许查看。
6. 必须遵循数据保留和删除策略。

---

## 8. Tool Calling 适配

### 8.1 功能目标

Adapter 负责将 ModelFlow AI 内部工具定义转换为 DeepSeek Tool Calling 请求格式，并解析模型返回的工具调用结果。

Adapter 不执行工具。

调用流程：

```text
Application
    |
    v
DeepSeek Adapter
    |
    v
DeepSeek API
    |
    v
返回 Tool Calls
    |
    v
DeepSeek Adapter 解析
    |
    v
Application
    |
    v
Tool Executor 执行工具
```

### 8.2 工具定义

内部工具结构：

```go
type ToolDefinition struct {
    Type string

    Function FunctionDefinition
}

type FunctionDefinition struct {
    Name string

    Description string

    Parameters map[string]any
}
```

转换为上游结构：

```json
{
  "type": "function",
  "function": {
    "name": "get_weather",
    "description": "Get current weather",
    "parameters": {
      "type": "object",
      "properties": {
        "city": {
          "type": "string"
        }
      },
      "required": [
        "city"
      ]
    }
  }
}
```

### 8.3 Tool Call 响应解析

Adapter 必须解析：

- Tool Call ID。
- Function Name。
- Arguments。
- Tool Call Index（流式场景）。
- Finish Reason。

内部结构：

```go
type ToolCall struct {
    ID string

    Type string

    Function ToolCallFunction
}

type ToolCallFunction struct {
    Name string

    Arguments string
}
```

### 8.4 安全要求

1. 不执行任何工具。
2. 不将 Tool Arguments 直接解释为可信命令。
3. 不自动执行 Shell、SQL 或 HTTP 请求。
4. 不在 Adapter 中进行工具权限判断。
5. 不得丢失 Tool Call ID。
6. 不得将工具结果错误归属到其他请求。
7. 工具调用参数必须交由 Application / Tool Executor 做 Schema 和权限校验。

### 8.5 副作用与重试

以下情况不能自动重试：

- 支付。
- 订单创建。
- 资金转移。
- 数据删除。
- 资源创建。
- 其他有副作用的工具执行。

Adapter 只负责上游模型调用，不负责工具执行，但必须保留必要的调用关联信息。

---

## 9. JSON Mode 与结构化输出

### 9.1 JSON Mode

当 Model Registry 确认目标模型支持 JSON 输出时，Adapter 可以将内部 ResponseFormat 转换为上游支持的 JSON Mode。

示例：

```json
{
  "type": "json_object"
}
```

实际支持形式必须以当前 DeepSeek 官方 API 文档和模型能力为准。

### 9.2 JSON Schema

如果内部请求要求严格 JSON Schema：

1. 检查目标模型是否明确支持对应结构化输出能力。
2. 不支持时不能假装已启用严格约束。
3. 根据上层策略返回能力不支持错误，或由 Router 选择其他模型。
4. 不得擅自删除 Schema 的 required、enum 或类型限制。
5. 不得仅因为模型能够输出 JSON 就声明其支持严格 JSON Schema。

### 9.3 输出验证

Adapter 不负责语义质量评估。

可以执行基础协议解析，但以下工作由 Quality 模块完成：

- JSON 语法验证。
- JSON Schema 验证。
- 业务字段验证。
- 语义完整性验证。

Adapter 不得因为 JSON 格式不符合业务要求而自行切换模型。

---

## 10. SSE 流式响应设计

### 10.1 接口

```http
POST /chat/completions
Content-Type: application/json
```

请求参数：

```json
{
  "model": "deepseek-chat",
  "messages": [
    {
      "role": "user",
      "content": "Hello"
    }
  ],
  "stream": true
}
```

### 10.2 SSE 处理要求

Adapter 必须支持：

- `data:` 数据解析。
- 多行 SSE 数据处理。
- JSON 事件解析。
- `data: [DONE]` 结束标记。
- Choice Index。
- Delta Content。
- Tool Call Delta。
- Finish Reason。
- Usage 事件（若上游支持）。
- Context 取消。
- 网络中断。
- 非预期 EOF。
- 上游错误事件。

### 10.3 内部 StreamEvent

```go
type StreamEvent struct {
    RequestID string

    Type StreamEventType

    ChoiceIndex int

    Delta string

    ToolCall *ToolCallDelta

    FinishReason string

    Usage *UsageResult

    Error *AppError

    CreatedAt time.Time
}
```

事件类型：

```go
const (
    StreamEventContent   = "content"
    StreamEventToolCall  = "tool_call"
    StreamEventReasoning = "reasoning"
    StreamEventUsage     = "usage"
    StreamEventFinish    = "finish"
    StreamEventError     = "error"
)
```

### 10.4 SSE 解析逻辑

伪代码：

```go
func (a *DeepSeekAdapter) ChatStream(
    ctx context.Context,
    req ChatRequest,
) (<-chan StreamEvent, error) {

    httpReq, err := a.buildRequest(ctx, req)
    if err != nil {
        return nil, err
    }

    resp, err := a.httpClient.Do(httpReq)
    if err != nil {
        return nil, mapTransportError(err)
    }

    if resp.StatusCode < 200 || resp.StatusCode >= 300 {
        return nil, parseUpstreamError(resp)
    }

    events := make(chan StreamEvent)

    go func() {
        defer close(events)
        defer resp.Body.Close()

        parseSSEStream(ctx, resp.Body, events)
    }()

    return events, nil
}
```

以上代码仅为结构示例，实际实现必须补齐：

- 响应体大小限制。
- SSE 单事件大小限制。
- Scanner Buffer 上限。
- 事件解析错误处理。
- Context 取消。
- Goroutine 退出。
- Channel 阻塞处理。
- 上游连接释放。
- 错误事件发送策略。

### 10.5 流式连接生命周期

必须遵循：

1. 收到调用请求后创建上游 HTTP 请求。
2. 建立连接失败时返回同步错误。
3. 收到有效响应后开始解析 SSE。
4. 下游取消时立即取消上游请求。
5. 解析失败时关闭连接并发送内部错误事件。
6. 正常结束时发送 Finish 事件。
7. 完成后释放所有资源。

### 10.6 禁止跨模型拼接

流式响应一旦已经向客户端输出可见内容，不允许 Application 直接将另一个模型的结果拼接到当前输出。

允许在首个可见内容输出前，且满足重试安全条件时，由 Application 执行重试或故障转移。

Adapter 不负责决定故障转移。

### 10.7 流式 Usage

如果上游支持流式 Usage：

- 解析并发送 Usage 事件。
- 记录是否为最终用量。
- 防止重复累计。
- 不能将每次事件中的累计值误认为增量值。
- 缺失 Usage 时交由 Cost 模块估算。
- 记录 `usage_source` 和 `is_estimated`。

---

## 11. Token Usage 解析

### 11.1 Usage 结构

建议统一内部结构：

```go
type UsageResult struct {
    InputTokens int64

    OutputTokens int64

    TotalTokens int64

    CachedInputTokens int64

    ReasoningTokens int64

    UsageSource string

    IsEstimated bool

    RawUsage map[string]any
}
```

### 11.2 字段映射

| 内部字段 | 上游字段 | 说明 |
|---|---|---|
| InputTokens | prompt_tokens | 输入 Token |
| OutputTokens | completion_tokens | 输出 Token |
| TotalTokens | total_tokens | 总 Token |
| CachedInputTokens | prompt_cache_hit_tokens 等 | 缓存命中 Token，按实际返回字段解析 |
| ReasoningTokens | completion_tokens_details.reasoning_tokens 等 | 如果上游提供则解析 |
| RawUsage | usage | 保留必要的原始计量数据 |

具体字段名称必须根据实际响应结构适配，不允许假设所有响应都包含缓存或推理 Token 明细。

### 11.3 Usage 来源

统一标记：

```text
provider_reported
tokenizer_calculated
estimated
unknown
```

优先级：

1. DeepSeek Provider 返回的 Usage。
2. 可确认适用于该模型的 Tokenizer。
3. 通用估算。
4. 无法计算时标记 unknown。

禁止：

```go
usage := UsageResult{
    InputTokens: 0,
    OutputTokens: 0,
    TotalTokens: 0,
}
```

然后将其视为真实零用量。

### 11.4 计量规则

- 不能重复结算。
- 不能因为流式事件重复收到 Usage 而重复计费。
- 不得将缓存命中 Token 错误地重复计算为普通输入 Token。
- 不得将推理 Token 在没有计费规则依据时额外重复计费。
- 原始 Usage 应保留必要的审计信息。
- Cost 模块负责根据价格版本计算实际金额。

### 11.5 成本核算边界

Adapter 只提供用量，不负责计算金额。

以下内容由 Cost 模块处理：

- DeepSeek 输入 Token 价格。
- DeepSeek 输出 Token 价格。
- 缓存命中价格。
- 模型价格版本。
- 价格生效时间。
- 汇率换算。
- 费用快照。
- 实际费用与估算费用的差异。

价格必须支持动态更新，禁止写死在 Adapter 中。

---

## 12. 错误处理与状态码映射

### 12.1 错误分类

建议映射到统一内部错误：

| DeepSeek / HTTP 场景 | 内部错误 | 默认可重试 |
|---|---|---|
| 401 | `UPSTREAM_AUTH_FAILED` | 否 |
| 402（如适用） | `UPSTREAM_PAYMENT_REQUIRED` | 否 |
| 403 | `UPSTREAM_PERMISSION_DENIED` | 否 |
| 404 | `UPSTREAM_MODEL_NOT_FOUND` | 否 |
| 422（如适用） | `UPSTREAM_INVALID_REQUEST` | 否 |
| 429 | `UPSTREAM_RATE_LIMITED` | 有条件 |
| 500 | `UPSTREAM_INTERNAL_ERROR` | 有条件 |
| 502 | `UPSTREAM_BAD_GATEWAY` | 有条件 |
| 503 | `UPSTREAM_UNAVAILABLE` | 有条件 |
| 504 | `UPSTREAM_TIMEOUT` | 有条件 |
| DNS 失败 | `UPSTREAM_DNS_ERROR` | 有条件 |
| TLS 失败 | `UPSTREAM_TLS_ERROR` | 通常否 |
| 连接重置 | `UPSTREAM_CONNECTION_ERROR` | 有条件 |
| 响应解析失败 | `UPSTREAM_PROTOCOL_ERROR` | 有条件 |
| 参数不支持 | `UPSTREAM_INVALID_PARAMETER` | 否 |

注意：表格中的 HTTP 状态码只是映射参考。最终分类应结合上游响应体中的错误类型和请求执行阶段。

### 12.2 内部错误结构

```go
type AppError struct {
    Code string

    Message string

    ProviderCode string

    HTTPStatus int

    Retryable bool

    RetryAfter time.Duration

    RequestID string

    ProviderRequestID string

    Details map[string]any
}
```

### 12.3 错误处理要求

1. 不向客户端暴露 API Key。
2. 不暴露内部代理认证信息。
3. 不直接返回包含敏感 Header 的上游错误。
4. 保留上游 Request ID。
5. 保留 HTTP 状态码。
6. 记录错误发生阶段。
7. 将错误分类交给 Application。
8. 是否重试由 RetryExecutor 决策。
9. 不允许 Adapter 无限重试。
10. 不允许 Adapter 自行切换模型。

### 12.4 Retry-After

当上游返回有效的 `Retry-After` 时：

- 解析秒数或 HTTP 日期格式。
- 传递给内部错误结构。
- 由 RetryExecutor 决定是否遵守。
- 遵守最大重试时间和总请求超时。
- 不允许突破租户预算和请求截止时间。

---

## 13. HTTP Client 设计

### 13.1 设计要求

每个 Provider 实例不应随每次请求重复创建 HTTP Client。

建议采用可复用 HTTP Client。

```go
type DeepSeekAdapter struct {
    config       DeepSeekProviderConfig
    httpClient   *http.Client
    secretManager SecretManager
    logger       Logger
}
```

### 13.2 Transport 配置

```go
transport := &http.Transport{
    MaxIdleConns:        100,
    MaxIdleConnsPerHost: 20,
    MaxConnsPerHost:     50,
    IdleConnTimeout:     90 * time.Second,
    TLSHandshakeTimeout: 10 * time.Second,
    ExpectContinueTimeout: 1 * time.Second,
}
```

以上是默认配置示例，应支持通过受控配置调整。

要求：

- 连接池可复用。
- TLS 验证默认开启。
- HTTP 请求超时可配置。
- 建立连接超时可配置。
- 响应头超时可配置。
- 空闲连接可回收。
- 支持 Context 取消。
- 限制最大响应体。
- 禁止无限读取错误响应体。
- 代理配置必须经过安全校验。

### 13.3 超时策略

至少区分：

| 超时类型 | 建议默认值 |
|---|---:|
| DNS / 连接建立 | 10 秒 |
| TLS 握手 | 10 秒 |
| 响应头 | 30 秒 |
| 普通请求总超时 | 120 秒 |
| 流式空闲超时 | 90 秒 |

以上为初始工程默认值，不是 DeepSeek 服务保证值。

实际超时由 Provider 配置、模型类型、租户策略和请求截止时间共同决定。

流式请求不能因为整体响应持续时间较长而被不合理地提前中断。

---

## 14. 健康检查与连接测试

### 14.1 功能目标

支持：

- Provider 配置校验。
- API Key 有效性测试。
- API 连接测试。
- 模型列表测试。
- 指定模型可用性测试。
- 延迟测量。
- 上游错误识别。

### 14.2 模型列表

接口：

```http
GET /models
```

内部方法：

```go
func (a *DeepSeekAdapter) ListModels(
    ctx context.Context,
    config ProviderConfig,
) ([]ProviderModel, error)
```

要求：

1. 使用正确的认证方式。
2. 解析返回模型 ID。
3. 保留模型原始 ID。
4. 不自动将所有返回模型注册为可路由模型。
5. 管理员确认后才能正式启用模型。
6. 模型列表不可用时允许手动配置模型。
7. 不能因为 `/models` 接口失败就直接判定所有 Chat 接口不可用。

### 14.3 连接测试

建议连接测试分为三个等级：

| 测试等级 | 内容 | 是否产生模型费用 |
|---|---|---|
| Basic | DNS、TLS、API 连接 | 通常不产生模型调用费用 |
| Auth | 认证和接口访问 | 视实际接口而定 |
| Model | 发送最小 Chat 请求 | 可能产生费用 |

执行 Model 测试时：

- 必须告知用户可能产生费用。
- 使用最小输入。
- 限制最大输出。
- 设置短超时。
- 不执行工具调用。
- 不记录完整敏感 Prompt。

### 14.4 健康状态

建议：

```go
type HealthStatus struct {
    Healthy bool

    Status string

    LatencyMS int64

    LastCheckAt time.Time

    LastSuccessAt *time.Time

    LastErrorCode string

    Message string
}
```

状态：

```text
healthy
degraded
unhealthy
unknown
disabled
```

健康状态由 Provider Manager 管理，Adapter 只提供检测结果。

---

## 15. 日志、监控与链路追踪

### 15.1 日志字段

建议记录：

```json
{
  "request_id": "req_xxx",
  "provider_id": "provider_xxx",
  "provider_type": "deepseek",
  "model_id": "deepseek-chat",
  "operation": "chat",
  "stream": false,
  "duration_ms": 1200,
  "http_status": 200,
  "usage_source": "provider_reported",
  "input_tokens": 100,
  "output_tokens": 200,
  "error_code": null
}
```

### 15.2 禁止记录内容

默认禁止记录：

- API Key。
- Authorization Header。
- 完整用户 Prompt。
- 完整 System Prompt。
- 完整 Developer Prompt。
- 推理内容。
- 敏感 Tool Arguments。
- 用户隐私信息。
- 上游完整敏感响应。

调试日志必须通过明确的授权策略开启，并具备脱敏、访问控制和保留期限。

### 15.3 监控指标

建议暴露：

```text
modelflow_provider_requests_total
modelflow_provider_request_duration_seconds
modelflow_provider_request_errors_total
modelflow_provider_stream_requests_total
modelflow_provider_stream_disconnects_total
modelflow_provider_upstream_http_status_total
modelflow_provider_usage_tokens_total
modelflow_provider_health_status
modelflow_provider_connection_errors_total
```

标签建议：

- provider_type
- provider_id
- model_id
- operation
- status
- error_code

禁止将 Request ID、用户 ID 等高基数标识作为 Prometheus 常规指标标签。

### 15.4 Trace

建议 Trace Span：

```text
modelflow.request
  └── application.execute
        └── provider.invoke
              └── deepseek.http_request
```

Trace 应记录：

- Provider 类型。
- Provider ID。
- Model ID。
- 请求模式。
- 上游状态码。
- 请求耗时。
- Usage 来源。

不得记录密钥和未经脱敏的用户内容。

---

## 16. 安全设计

### 16.1 API Key 管理

- 使用 Secret Manager 加密保存。
- 数据库只保存 Secret 引用或密文。
- 禁止明文返回。
- 禁止写入普通配置文件。
- 禁止写入日志。
- 管理员更新密钥时采用独立 API。
- 支持密钥轮换。
- 支持密钥失效后的健康状态更新。

### 16.2 SSRF 防护

Base URL 必须进行严格校验：

1. 仅允许配置策略批准的协议。
2. 生产默认 HTTPS。
3. 禁止访问云元数据地址。
4. 禁止访问环回地址，除非明确配置为可信本地服务。
5. 禁止访问未经授权的内网地址。
6. DNS 解析后检查目标 IP。
7. 防止 DNS Rebinding。
8. 禁止自动跟随跨域重定向。
9. 对代理地址执行同等安全校验。
10. 请求过程中不得绕过网络访问策略。

### 16.3 Header 安全

允许的自定义 Header 必须采用白名单。

以下字段禁止用户覆盖：

```text
Authorization
Host
Content-Length
Connection
Transfer-Encoding
```

同时应防止通过大小写变体绕过检查。

### 16.4 响应体安全

- 限制错误响应体大小。
- 限制 SSE 单事件大小。
- 防止异常超大 JSON。
- 防止恶意压缩响应造成资源耗尽。
- 正确关闭响应体。
- 限制单个请求占用的内存。
- 限制并发连接数量。

---

## 17. 数据库与配置管理

### 17.1 Provider 配置

Provider 实例使用统一 Provider 表，不创建 DeepSeek 专属 Provider 表，除非项目数据库总体设计明确要求扩展表。

建议配置：

```json
{
  "provider_type": "deepseek",
  "base_url": "https://api.deepseek.com",
  "chat_path": "/chat/completions",
  "models_path": "/models",
  "timeout_seconds": 120,
  "tls_verify": true,
  "enabled": true
}
```

API Key 不允许放在上述 JSON 中。

### 17.2 模型注册

模型信息使用统一 Model Registry 表保存。

建议字段：

```text
id
provider_id
model_id
display_name
enabled
context_window
max_output_tokens
capabilities
metadata
created_at
updated_at
```

价格数据由 Cost 模块管理，不应直接依赖模型表中的固定价格字段。

### 17.3 配置变更审计

以下操作必须审计：

- 创建 Provider。
- 修改 Base URL。
- 更新 API Key。
- 修改超时时间。
- 启用或停用 Provider。
- 添加模型。
- 修改模型能力。
- 修改模型上下文窗口。
- 修改模型别名。
- 修改价格版本。

---

## 18. Go 代码目录结构

建议结构：

```text
internal/
├── provider/
│   ├── adapter.go
│   ├── manager.go
│   ├── registry.go
│   ├── types.go
│   │
│   ├── deepseek/
│   │   ├── adapter.go
│   │   ├── config.go
│   │   ├── constants.go
│   │   ├── client.go
│   │   ├── endpoint.go
│   │   ├── request.go
│   │   ├── response.go
│   │   ├── stream.go
│   │   ├── tool_call.go
│   │   ├── usage.go
│   │   ├── errors.go
│   │   ├── health.go
│   │   ├── model.go
│   │   └── adapter_test.go
│   │
│   └── openai/
│       └── ...
│
├── cost/
├── router/
├── application/
├── security/
├── secret/
└── logging/
```

### 18.1 文件职责

| 文件 | 职责 |
|---|---|
| adapter.go | Adapter 主入口 |
| config.go | 配置结构与校验 |
| constants.go | 默认地址、常量、错误映射 |
| client.go | HTTP Client 构建 |
| endpoint.go | URL 拼接和安全检查 |
| request.go | 请求结构转换 |
| response.go | 非流式响应解析 |
| stream.go | SSE 解析 |
| tool_call.go | Tool Calling 转换 |
| usage.go | Usage 解析 |
| errors.go | 上游错误映射 |
| health.go | 健康检查 |
| model.go | 模型列表与能力映射 |
| adapter_test.go | 集成测试入口 |

如果项目已经有成熟的 Provider 公共基础层，应优先复用，不得重复实现通用 HTTP Client、Secret Manager 或错误体系。

---

## 19. 核心实现任务拆分

### Task 1：DeepSeek Adapter 基础骨架

开发内容：

- 注册 `deepseek` Provider Type。
- 实现统一 Adapter 接口。
- 实现配置结构。
- 实现配置校验。
- 实现默认 Endpoint。
- 实现 Provider Manager 注册。
- 编写基础单元测试。

验收：

- Provider Manager 能识别 DeepSeek。
- 错误配置能被拒绝。
- Adapter 可以被统一接口调用。
- 不影响其他 Provider。

### Task 2：HTTP Client 与安全请求层

开发内容：

- 构建可复用 HTTP Client。
- 支持超时配置。
- 支持 Context 取消。
- 支持 Secret Manager。
- 实现 Authorization Header。
- 实现 Base URL 校验。
- 实现 SSRF 防护。
- 实现 Header 白名单。
- 实现响应体大小限制。

验收：

- 请求使用正确认证方式。
- API Key 不出现在日志。
- 不允许访问未经授权的内网地址。
- 取消请求后连接能够释放。

### Task 3：模型列表与连接测试

开发内容：

- 实现 `/models` 请求。
- 解析模型 ID。
- 实现 Basic Connection Test。
- 实现 Auth Test。
- 实现指定模型测试。
- 实现延迟记录。
- 实现错误映射。

验收：

- 正确获取模型列表。
- 无效密钥返回认证错误。
- 模型不存在返回模型错误。
- 连接测试不泄露密钥。

### Task 4：Chat Completions 非流式调用

开发内容：

- 请求结构转换。
- 消息 Role 映射。
- 参数映射。
- 请求发送。
- 响应解析。
- Finish Reason 映射。
- Usage 解析。
- 错误处理。

验收：

- 普通文本请求成功。
- 多轮对话请求成功。
- 多条消息顺序保持一致。
- Usage 能正确解析。
- 上游错误能映射为内部错误。

### Task 5：Tool Calling

开发内容：

- 工具定义转换。
- Tool Choice 转换。
- Tool Call 响应解析。
- Tool Arguments 保留。
- Tool Call ID 保留。
- 多工具调用解析。
- 工具调用流式 Delta 解析。

验收：

- Tool Calling 请求正确转换。
- 返回多个工具调用时不丢失数据。
- Tool Arguments 不被擅自修改。
- Adapter 不执行任何工具。

### Task 6：Reasoning 兼容

开发内容：

- 推理模型能力声明。
- 推理相关字段解析。
- 普通内容与推理内容分离。
- Reasoning Usage 解析。
- 推理内容日志脱敏。

验收：

- 不支持推理字段的模型不产生错误。
- 支持推理字段的响应能够解析。
- 不将推理内容自动暴露给用户。
- 推理 Token 缺失时标记未知，而不是默认零。

### Task 7：JSON Mode

开发内容：

- ResponseFormat 转换。
- JSON Mode 参数验证。
- 不支持模型的错误处理。
- 与 Model Registry 集成。

验收：

- 支持 JSON Mode 的模型请求正确转换。
- 不支持的模型不会被错误声明为支持。
- 不丢失用户 JSON Schema。

### Task 8：SSE 流式调用

开发内容：

- 建立 SSE 请求。
- 解析事件。
- 解析 Content Delta。
- 解析 Tool Call Delta。
- 解析 Reasoning Delta。
- 解析 Finish Reason。
- 解析 Usage。
- 处理断连。
- 处理取消。
- 处理异常 EOF。

验收：

- 流式文本正常输出。
- 多事件顺序正确。
- Tool Call Delta 正确聚合。
- 取消请求后 Goroutine 退出。
- 不发生响应体泄漏。
- 不将累计 Usage 重复相加。

### Task 9：监控与审计

开发内容：

- 请求日志。
- 连接错误指标。
- 请求耗时指标。
- Usage 指标。
- Provider 健康状态。
- Trace 属性。
- 配置变更审计。

验收：

- 能按 Provider 和 Model 查询调用情况。
- 能定位上游错误。
- 不记录敏感密钥和 Prompt。

### Task 10：集成测试与发布

开发内容：

- Mock Server 测试。
- DeepSeek 实际 API 测试。
- 异常测试。
- 并发测试。
- Linux Docker 测试。
- Windows 测试。
- 文档和示例配置。

验收：

- CI 自动运行单元和 Mock 集成测试。
- 实际 API 测试通过后才能标记真实服务验证完成。
- Linux Docker 和 Windows 均能运行。

---

## 20. 自动化测试设计

### 20.1 单元测试

必须覆盖：

| 测试项 | 测试内容 |
|---|---|
| Config | 配置正确性 |
| Endpoint | URL 拼接 |
| Auth | Bearer Token |
| Request | 请求转换 |
| Response | 响应解析 |
| Usage | Token 解析 |
| Errors | 错误映射 |
| Tool Calling | 工具调用转换 |
| Reasoning | 推理字段处理 |
| JSON Mode | JSON 参数转换 |
| SSE | 流式事件解析 |
| Context | 请求取消 |
| Security | SSRF 与 Header 校验 |

### 20.2 Mock API 测试

必须构造本地 Mock Server。

至少覆盖：

1. HTTP 200 正常响应。
2. HTTP 401。
3. HTTP 403。
4. HTTP 404。
5. HTTP 429。
6. HTTP 500。
7. HTTP 503。
8. 请求超时。
9. DNS 错误模拟。
10. TLS 证书错误。
11. JSON 响应损坏。
12. SSE 正常结束。
13. SSE 中途断开。
14. SSE 事件缺少字段。
15. SSE 返回错误事件。
16. Tool Call。
17. 多 Tool Call。
18. Reasoning 字段。
19. Usage 字段缺失。
20. Usage 重复事件。

### 20.3 安全测试

必须测试：

- API Key 不出现在日志。
- API Key 不出现在错误响应。
- Base URL 不允许访问未授权内网。
- Base URL 不允许访问云元数据服务。
- DNS Rebinding 防护。
- 跨域重定向防护。
- 自定义 Header 不能覆盖 Authorization。
- 超大响应体被限制。
- 超大 SSE 事件被限制。
- Context 取消后无 Goroutine 泄漏。

### 20.4 并发测试

建议测试：

- 100 个并发非流式请求。
- 50 个并发流式请求。
- 同一 Provider 多模型并发。
- 多个 Provider 实例并发。
- 大量请求取消。
- HTTP Client 连接池复用。

以上为初始工程测试规模，不代表生产环境性能承诺。

必须通过：

```bash
go test ./...
go test -race ./...
go vet ./...
```

### 20.5 Windows 与 Linux 验证

Linux：

```bash
docker compose up -d
docker compose logs -f modelflow
```

Windows：

```powershell
go test ./...
go build ./...
```

要求：

- 不依赖 Linux 专有命令。
- 不依赖固定路径。
- 不依赖环境变量名称大小写差异。
- 超时和取消逻辑在 Windows 下正常。
- Docker 环境下 DNS、TLS 和代理行为正常。

---

## 21. 与 ModelFlow AI 其他模块的集成

### 21.1 与 Provider Manager

Provider Manager 负责：

- 创建 DeepSeek Adapter 实例。
- 管理实例生命周期。
- 读取 Provider 配置。
- 注入 Secret Manager。
- 管理健康状态。
- 启停 Provider。

### 21.2 与 Model Registry

Model Registry 负责：

- 注册 DeepSeek 模型。
- 管理模型能力。
- 管理模型上下文窗口。
- 管理模型启用状态。
- 管理模型别名。
- 向 Router 提供模型能力快照。

### 21.3 与 Router

Router 负责：

- 判断模型是否适合当前任务。
- 检查模型能力。
- 计算模型评分。
- 选择 DeepSeek 或其他 Provider。
- 处理候选模型排序。

DeepSeek Adapter 不参与以上决策。

### 21.4 与 Application

Application 负责：

- 调用 Adapter。
- 处理请求状态机。
- 决定是否重试。
- 决定是否故障转移。
- 处理流式生命周期。
- 将最终结果返回 Gateway。

### 21.5 与 Cost

Adapter 提供 Usage，Cost 负责：

- 计算费用。
- 读取价格版本。
- 记录 Usage Ledger。
- 计算实际成本。
- 处理估算用量。
- 记录价格快照。

### 21.6 与 Quality

Adapter 不负责评估回答质量。

Quality 可以使用：

- 结构合法性。
- JSON Schema 验证。
- 任务完成情况。
- 业务规则。
- 必要时的语义评估。

是否升级模型由 Application 决策。

---

## 22. 版本兼容与官方 API 变化

### 22.1 API 兼容原则

DeepSeek API 可能发生变化，因此不能把某一时刻的参数和字段结构视为永久不变。

必须：

1. 将请求转换与响应解析独立封装。
2. 将厂商特有字段集中管理。
3. 对未知响应字段保持兼容。
4. 对关键字段缺失进行显式处理。
5. 通过 Mock Fixture 固定协议测试。
6. 记录协议适配版本。
7. 官方 API 发生变化时独立升级 Adapter。

### 22.2 官方文档核对

开发时必须核对 DeepSeek 官方最新文档：

- API Overview：`https://api-docs.deepseek.com/`
- Models & Pricing：`https://api-docs.deepseek.com/quick_start/pricing`
- Chat Completion：`https://api-docs.deepseek.com/api/create-chat-completion`
- Models API：`https://api-docs.deepseek.com/api/list-models`

注意：

- 以上链接是开发核对入口，不代表所有字段永远有效。
- 以开发实施时官方最新协议为准。
- 对模型名称、价格、上下文窗口、参数支持和 Usage 字段必须进行实际核验。
- 不得仅依据第三方文章或旧代码确定生产配置。

### 22.3 协议测试夹具

建议目录：

```text
testdata/
└── deepseek/
    ├── models_success.json
    ├── chat_success.json
    ├── chat_error_401.json
    ├── chat_error_429.json
    ├── chat_tool_call.json
    ├── chat_reasoning.json
    ├── chat_json_mode.json
    ├── stream_content.sse
    ├── stream_tool_call.sse
    ├── stream_reasoning.sse
    └── stream_usage.sse
```

所有夹具应注明：

- 来源：官方文档示例、真实脱敏响应或人工构造。
- 协议版本。
- 验证日期。
- 对应测试用例。

人工构造的夹具不能标记为真实官方响应。

---

## 23. 暂不纳入本阶段的功能

以下功能不纳入本任务书的 P0 范围：

| 功能 | 优先级 | 说明 |
|---|---|---|
| DeepSeek 专属模型微调 | P2 | 暂不支持 |
| DeepSeek 专属批处理接口 | P2 | 后续独立设计 |
| DeepSeek 专属异步任务 API | P2 | 后续独立设计 |
| 多模态视觉扩展 | P1/P2 | 先核验官方模型能力 |
| Embeddings | P1/P2 | 独立适配任务 |
| 专属成本优化 | P2 | 由 Cost / Router 统一实现 |
| 自动 Prompt 重写 | 不属于 Adapter | 由 Prompt Engine 实现 |

本阶段重点是稳定、正确地完成 Chat Completions 协议适配。

---

## 24. 开发完成验收标准

### 24.1 功能验收

- [ ] DeepSeek Provider 可以创建和启用。
- [ ] API Key 可以安全保存和更新。
- [ ] API Key 不会明文返回。
- [ ] 能正确获取模型列表。
- [ ] 能手动注册模型。
- [ ] 能正确调用 Chat Completions。
- [ ] 支持多轮对话。
- [ ] 支持非流式响应。
- [ ] 支持 SSE 流式响应。
- [ ] 支持 Tool Calling。
- [ ] 支持多个 Tool Calls。
- [ ] 支持 JSON Mode（以模型能力为准）。
- [ ] 能正确处理 Reasoning 字段（以响应为准）。
- [ ] 能正确解析 Usage。
- [ ] 能正确处理 Usage 缺失。
- [ ] 能映射上游错误。
- [ ] 能正确处理 429 和 Retry-After。
- [ ] 支持 Context 取消。
- [ ] 支持健康检查。
- [ ] 支持连接测试。

### 24.2 安全验收

- [ ] API Key 使用 Secret Manager。
- [ ] 日志不记录 API Key。
- [ ] 日志默认不记录完整 Prompt。
- [ ] Base URL 经过 SSRF 校验。
- [ ] 生产环境默认启用 TLS 验证。
- [ ] 禁止危险 Header 覆盖。
- [ ] 禁止未经授权的跨域跳转。
- [ ] 限制响应体和 SSE 事件大小。
- [ ] 不执行模型返回的工具调用。
- [ ] 不允许 Adapter 内部无限重试。

### 24.3 工程验收

- [ ] 通过 `go test ./...`。
- [ ] 通过 `go test -race ./...`。
- [ ] 通过 `go vet ./...`。
- [ ] Linux Docker 部署测试通过。
- [ ] Windows 构建测试通过。
- [ ] Mock API 集成测试通过。
- [ ] 代码格式符合项目规范。
- [ ] 日志和指标符合统一规范。
- [ ] 关键配置和协议字段有注释。
- [ ] 不影响现有 OpenAI、Ollama Provider。

### 24.4 真实服务验收

必须使用合法有效的 DeepSeek API Key 进行真实调用验证。

验收内容：

1. API Key 认证成功。
2. 普通 Chat 请求成功。
3. 流式 Chat 请求成功。
4. Tool Calling 请求成功（在当前模型支持的前提下）。
5. Usage 数据正确返回或明确标记缺失。
6. 错误密钥能被正确识别。
7. 不存在密钥泄漏。
8. 调用结果能进入统一 Usage Ledger。

真实 API 测试必须使用测试账号和有限预算，不能将 Mock 测试结果冒充真实服务验证结果。

---

## 25. 交付物清单

开发完成后必须提交：

| 交付物 | 内容 |
|---|---|
| DeepSeek Adapter 源码 | 完整 Go 实现 |
| Provider 注册代码 | Provider Manager 集成 |
| 模型能力配置 | Model Registry 初始配置 |
| 配置说明 | Base URL、超时、Secret 配置 |
| 单元测试 | 请求、响应、Usage、错误映射 |
| SSE 测试 | 流式事件解析 |
| Mock 测试 | 完整上游模拟测试 |
| 安全测试 | SSRF、密钥、Header、响应体限制 |
| 集成测试报告 | 与 ModelFlow AI 核心模块集成结果 |
| 部署测试报告 | Linux Docker、Windows |
| 开发说明 | 目录结构、接口、配置和运行方法 |

---

## 26. 提交给 AI 编程工具的执行指令

请严格按照本任务书实施 DeepSeek Provider Adapter。

### 第一阶段：代码现状分析

开始编码之前，先检查现有项目：

1. Provider Adapter 统一接口。
2. Provider Manager。
3. Provider Registry。
4. Model Registry。
5. Secret Manager。
6. HTTP Client 公共组件。
7. 统一错误结构。
8. ChatRequest 和 ChatResponse。
9. StreamEvent。
10. UsageResult。
11. Cost 模块。
12. 测试目录和 Mock Server。

输出代码现状分析报告，指出哪些组件可以复用、哪些接口需要扩展、哪些文件需要新增。

不得重复实现项目中已有的通用功能。

### 第二阶段：基础实现

依次完成：

1. DeepSeek Adapter 注册。
2. 配置结构。
3. Endpoint 构建。
4. HTTP Client。
5. Secret Manager 集成。
6. SSRF 安全检查。
7. 配置单元测试。

完成后先运行测试，再进入下一阶段。

### 第三阶段：协议实现

依次完成：

1. Models API。
2. 非流式 Chat。
3. 响应解析。
4. Usage 解析。
5. Tool Calling。
6. Reasoning 兼容。
7. JSON Mode。
8. 错误映射。

每完成一个子模块，必须新增对应测试。

### 第四阶段：流式实现

单独完成：

1. SSE 请求。
2. SSE 解析器。
3. Content Delta。
4. Tool Call Delta。
5. Reasoning Delta。
6. Finish Reason。
7. Usage 事件。
8. 断连处理。
9. Context 取消。
10. Goroutine 和响应体释放。

不得将流式功能简单实现为读取完整响应后再一次性输出。

### 第五阶段：集成与验证

1. 集成 Provider Manager。
2. 集成 Model Registry。
3. 集成 Application。
4. 集成 Cost。
5. 集成 Logging。
6. 完成 Mock 测试。
7. 完成并发测试。
8. 完成安全测试。
9. 完成 Linux Docker 测试。
10. 完成 Windows 构建测试。

### 第六阶段：交付

提交：

- 实际修改文件清单。
- 新增文件清单。
- 核心接口说明。
- 配置示例。
- 单元测试结果。
- 集成测试结果。
- 安全测试结果。
- 未完成事项。
- 已知限制。
- 后续风险。

### 强制开发约束

1. 不得只生成伪代码，必须提交可编译、可运行的真实代码。
2. 不得为了通过测试而删除测试用例。
3. 不得使用硬编码 API Key。
4. 不得将价格写死在 Adapter。
5. 不得将模型能力全部设置为 true。
6. 不得将未知 Usage 设为真实零用量。
7. 不得在 Adapter 内部实现模型路由。
8. 不得在 Adapter 内部实现预算决策。
9. 不得在 Adapter 内部执行工具。
10. 不得在流式已输出内容后切换模型拼接响应。
11. 不得引入未经批准的额外依赖。
12. 不得破坏已有 OpenAI 和 Ollama Adapter。
13. 每次提交前必须运行相关测试。
14. 所有协议兼容结论必须有官方文档或实际测试依据。
15. 遇到现有架构与本文档冲突时，先报告冲突，不得擅自重构公共接口。

---

## 27. 最终完成定义

DeepSeek Provider Adapter 的完成，不以代码文件创建为标准，而以以下结果为标准：

- ModelFlow AI 能通过统一 Gateway 调用 DeepSeek。
- Application 能通过 Provider Manager 找到 DeepSeek Adapter。
- Router 能根据 Model Registry 中的能力选择 DeepSeek 模型。
- 非流式和流式调用均可正常运行。
- Tool Calling 能正确转换并返回 Application。
- Reasoning 和 Usage 数据能够正确处理。
- 上游错误能被统一识别。
- Cost 能够获得可追踪的用量信息。
- API Key 不泄露。
- 流式连接和并发请求不存在明显资源泄漏。
- Linux Docker 和 Windows 环境均可运行。
- 自动化测试和真实 API 测试均有明确结果。

**本模块的最终交付目标：让 DeepSeek 成为 ModelFlow AI 中一个可配置、可观测、可计量、可路由、可安全管理的标准 Provider，而不是一个独立于系统架构之外的特殊调用实现。**