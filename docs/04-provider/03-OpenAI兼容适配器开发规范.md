# MF-04-005 OpenAI Compatible Provider Adapter 详细设计与开发任务书

**文档编号：** MF-04-005  
**文档名称：** OpenAI Compatible Provider Adapter 详细设计与开发任务书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**所属模块：** Provider  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL  
**部署环境：** Linux Docker / Windows  
**文档状态：** 开发实施基线

---

## 1. 文档目的

本文档用于指导 AI 编程工具实现 ModelFlow AI 的通用 OpenAI Compatible Provider Adapter。

OpenAI Compatible Provider Adapter 是 ModelFlow AI 的通用协议适配器，用于接入采用 OpenAI 风格 API 的第三方模型服务。

通过该模块，用户可以自行配置：

- 第三方云端模型服务。
- 企业内部 AI 模型网关。
- 自建模型推理服务。
- 兼容 OpenAI API 的模型聚合平台。
- 本地或私有化部署模型服务。
- 使用 OpenAI SDK 协议的其他模型服务。

核心目标是：

**只要第三方服务在协议和能力上满足配置要求，就可以通过配置接入 ModelFlow AI，而不必为每个 Provider 编写独立代码。**

本模块需要实现：

1. 通用 OpenAI Compatible Provider 配置。
2. 自定义 Base URL 和 Endpoint。
3. API Key 与无认证模式。
4. Chat Completions 非流式调用。
5. SSE 流式调用。
6. Tool Calling 协议转换。
7. JSON Mode 和 Structured Output 兼容。
8. 模型列表发现。
9. 模型手动注册。
10. 模型能力声明。
11. Token Usage 解析。
12. 自定义参数与扩展字段。
13. 上游错误映射。
14. 超时、限流、连接异常处理。
15. SSRF 和出站网络安全防护。
16. Provider 健康检查。
17. 多种 OpenAI Compatible 服务的兼容性测试。
18. 与 ModelFlow AI 统一 Provider 管理体系集成。

---

## 2. 模块定位

### 2.1 架构位置

```text
                    ModelFlow AI
                          |
                          v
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
               OpenAI Compatible Adapter
                          |
             +------------+-------------+
             |            |             |
             v            v             v
          云端服务      私有网关       本地服务
             |            |             |
             v            v             v
        第三方模型     企业模型服务    自建推理服务
```

### 2.2 主要职责

| 职责 | 是否负责 | 说明 |
|---|---|---|
| OpenAI 兼容协议转换 | 是 | 统一请求和响应格式 |
| HTTP 请求执行 | 是 | 调用上游服务 |
| SSE 解析 | 是 | 解析流式响应 |
| Tool Calling 转换 | 是 | 转换工具协议 |
| Usage 解析 | 是 | 解析上游用量 |
| 模型列表发现 | 是 | 尝试调用 Models API |
| 模型能力声明 | 配合 | Model Registry 负责最终管理 |
| 自定义参数映射 | 是 | 受控扩展字段 |
| Provider 健康检查 | 是 | 提供检测结果 |
| 模型路由 | 否 | Router 负责 |
| Prompt 优化 | 否 | Prompt Engine 负责 |
| 质量评估 | 否 | Quality 负责 |
| 成本核算 | 否 | Cost 负责 |
| 预算控制 | 否 | Budget 负责 |
| 工具执行 | 否 | Application / Tool Executor 负责 |

### 2.3 与专用 Adapter 的关系

OpenAI Compatible Adapter 与 OpenAI、DeepSeek、Ollama Adapter 的关系：

| Adapter | 定位 |
|---|---|
| OpenAI Adapter | 官方 OpenAI API 专用适配 |
| DeepSeek Adapter | DeepSeek API 专用适配 |
| Ollama Adapter | Ollama 原生接口及相关能力适配 |
| OpenAI Compatible Adapter | 通用 OpenAI 风格协议适配 |

不应为了统一而强制所有 Provider 使用 OpenAI Compatible Adapter。

专用 Adapter 可以更准确地处理厂商特有能力；通用 Adapter 则负责降低新 Provider 接入成本。

---

## 3. 核心设计原则

### 3.1 协议兼容不等于能力完全兼容

不同服务商即使使用相同的 `/chat/completions` 接口，也可能存在以下差异：

- 不支持 `/models`。
- 不支持 SSE。
- 不支持 Tool Calling。
- 不支持 JSON Mode。
- 不支持严格 JSON Schema。
- 不支持多模态输入。
- 不支持某些采样参数。
- 不返回完整 Usage。
- 使用不同的 Usage 字段扩展。
- 对请求参数有不同限制。
- 使用不同的错误响应结构。

因此，不能仅凭 Base URL 或接口路径就认定某个服务具备完整 OpenAI API 能力。

### 3.2 能力必须显式声明

每个 Provider 实例和模型必须有独立能力配置。

未知能力必须设置为 `unknown`，不能默认设置为 `supported`。

### 3.3 不静默丢弃用户参数

当用户明确要求某项功能，而目标服务不支持时：

- 返回明确的能力不支持错误；或者
- 由 Application / Router 按策略选择其他模型。

不得在 Adapter 中偷偷删除用户参数后继续调用，并让用户误以为参数已经生效。

### 3.4 原始请求保护

必须保留：

- 消息 Role。
- 消息顺序。
- System Prompt。
- Developer Prompt。
- Tool Definition。
- Function Schema。
- JSON Schema。
- 用户指定的模型参数。
- 代码块和业务标识符。

Adapter 只做协议映射，不负责 Prompt 优化。

### 3.5 安全优先

由于该模块允许用户输入任意第三方 Base URL，SSRF 和内网访问风险高于固定官方 Provider。

所有出站访问必须经过统一安全检查。

---

## 4. 支持的协议范围

### 4.1 P0 支持范围

第一阶段必须实现：

| 功能 | 优先级 |
|---|---|
| Chat Completions 非流式 | P0 |
| Chat Completions 流式 | P0 |
| 自定义 Base URL | P0 |
| API Key 认证 | P0 |
| 无认证模式 | P0 |
| 手动模型注册 | P0 |
| Models API 发现 | P0 |
| 基础参数映射 | P0 |
| Usage 解析 | P0 |
| 错误映射 | P0 |
| Tool Calling | P0 |
| 连接测试 | P0 |
| 健康检查 | P0 |
| SSRF 防护 | P0 |
| 自定义请求 Header 白名单 | P0 |
| Linux Docker / Windows | P0 |

### 4.2 P1 支持范围

| 功能 | 优先级 |
|---|---|
| JSON Mode | P1 |
| Structured Output | P1 |
| 厂商扩展参数 | P1 |
| 图片输入 | P1 |
| 多模态消息结构 | P1 |
| Usage 扩展字段解析 | P1 |
| 自定义模型 Endpoint | P1 |
| 自定义健康检查 Endpoint | P1 |
| 兼容性测试配置文件 | P1 |

### 4.3 P2 支持范围

| 功能 | 优先级 |
|---|---|
| Audio API | P2 |
| Embeddings API | P2 |
| Images API | P2 |
| Moderations API | P2 |
| Batch API | P2 |
| Responses API | P2 |
| 厂商专用协议插件 | P2 |

P2 功能应采用独立协议模块，不应将大量不相关接口塞入 Chat Adapter。

---

## 5. Provider 配置设计

### 5.1 Provider Type

统一类型：

```text
openai_compatible
```

Provider 实例示例：

```json
{
  "name": "My AI Provider",
  "provider_type": "openai_compatible",
  "enabled": true
}
```

### 5.2 完整配置结构

```go
type OpenAICompatibleConfig struct {
    ProviderID string

    DisplayName string

    BaseURL string

    ChatPath string
    ModelsPath string

    APIKeySecretRef string

    AuthMode string

    TimeoutSeconds int

    ConnectTimeoutSeconds int
    ResponseHeaderTimeoutSeconds int
    StreamIdleTimeoutSeconds int

    TLSVerify bool

    ProxyEnabled bool
    ProxySecretRef string

    SupportsModelsAPI bool

    CustomHeaders map[string]string

    DefaultHeaders map[string]string

    ExtensionConfig map[string]any

    Enabled bool
}
```

### 5.3 AuthMode

支持：

```text
bearer
api_key_header
none
```

含义：

| 模式 | 说明 |
|---|---|
| bearer | `Authorization: Bearer` |
| api_key_header | 使用指定且经过白名单批准的 API Key Header |
| none | 不使用认证 |

自定义 Header 认证必须额外配置 Header 名称。

不允许通过普通 Header 配置自由覆盖任意请求头。

### 5.4 配置示例

```json
{
  "provider_type": "openai_compatible",
  "base_url": "https://api.example.com/v1",
  "chat_path": "/chat/completions",
  "models_path": "/models",
  "auth_mode": "bearer",
  "timeout_seconds": 120,
  "connect_timeout_seconds": 10,
  "response_header_timeout_seconds": 30,
  "stream_idle_timeout_seconds": 90,
  "tls_verify": true,
  "supports_models_api": true,
  "enabled": true
}
```

API Key 必须单独保存为 Secret，不能出现在此配置中。

### 5.5 配置校验

必须验证：

1. Base URL 格式。
2. Endpoint Path 格式。
3. 认证模式合法性。
4. TLS 配置。
5. 超时配置范围。
6. Header 名称是否合法。
7. Header 是否属于受保护字段。
8. 是否存在重复 Header。
9. 扩展字段是否符合 Schema。
10. URL 是否违反出站访问策略。

---

## 6. Base URL 与 Endpoint 设计

### 6.1 Base URL 处理

兼容服务可能使用以下形式：

```text
https://api.example.com
https://api.example.com/v1
https://gateway.example.com/openai/v1
http://192.168.1.100:8000/v1
```

最后一个地址只允许在明确授权的可信网络环境中使用。

### 6.2 Endpoint 规则

默认：

```text
POST /chat/completions
GET  /models
```

必须支持自定义 Endpoint Path。

例如：

```json
{
  "base_url": "https://gateway.example.com/openai/v1",
  "chat_path": "/chat/completions",
  "models_path": "/models"
}
```

最终请求地址：

```text
https://gateway.example.com/openai/v1/chat/completions
```

### 6.3 URL 拼接要求

实现统一 URL Builder：

```go
type EndpointBuilder interface {
    Build(
        baseURL string,
        endpointPath string,
    ) (string, error)
}
```

禁止：

- 直接字符串拼接。
- 任意 Endpoint 路径跳转到其他主机。
- 使用 `..` 绕过路径限制。
- 使用 URL 编码绕过路径校验。
- 将 API Key 拼接到 URL Query。
- 允许用户在 Endpoint Path 中覆盖 Host。

### 6.4 路径兼容

部分服务的 Base URL 已经包含 `/v1`，部分服务不包含。

系统必须采用明确配置，不得在请求失败后自动猜测并尝试多个 Endpoint。

如果需要提供自动探测功能，应作为独立的连接诊断能力，并记录实际尝试的路径。

---

## 7. 模型注册与能力管理

### 7.1 模型注册方式

支持两种方式：

**方式一：自动发现**

通过：

```http
GET /models
```

获取模型列表。

**方式二：手动注册**

管理员输入模型 ID 和能力配置。

手动注册是必要能力，因为部分服务：

- 不提供 Models API。
- Models API 只返回部分模型。
- Models API 返回的模型信息不完整。
- 实际可调用模型与返回模型列表不一致。

### 7.2 模型配置结构

```go
type CompatibleModelConfig struct {
    ProviderID string

    ModelID string

    DisplayName string

    Enabled bool

    ContextWindow int

    MaxOutputTokens int

    Capabilities ModelCapabilities

    ParameterCapabilities ParameterCapabilities

    Metadata map[string]any
}
```

### 7.3 能力声明

建议统一结构：

```go
type ModelCapabilities struct {
    ChatCompletion CapabilityStatus

    Streaming CapabilityStatus

    ToolCalling CapabilityStatus

    JSONMode CapabilityStatus

    StructuredOutput CapabilityStatus

    Vision CapabilityStatus

    Audio CapabilityStatus

    Embeddings CapabilityStatus

    Reasoning CapabilityStatus
}
```

能力状态：

```text
supported
unsupported
unknown
```

### 7.4 参数能力

部分服务不支持某些 OpenAI 参数，因此必须独立维护参数能力。

```go
type ParameterCapabilities struct {
    Temperature CapabilityStatus

    TopP CapabilityStatus

    MaxTokens CapabilityStatus

    MaxCompletionTokens CapabilityStatus

    Stop CapabilityStatus

    FrequencyPenalty CapabilityStatus

    PresencePenalty CapabilityStatus

    Seed CapabilityStatus

    Logprobs CapabilityStatus

    TopLogprobs CapabilityStatus
}
```

不得假设所有服务都支持 OpenAI 的全部参数。

### 7.5 上下文窗口管理

上下文窗口不能根据模型名称猜测。

来源优先级：

1. 管理员手动确认。
2. 可信服务商模型说明。
3. 经验证的模型元数据。
4. 未知。

未知时应标记 `unknown`，由 Router 根据系统策略处理。

---

## 8. 内部统一请求结构

Adapter 使用 ModelFlow AI 的统一 ChatRequest。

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

    Extensions map[string]any
}
```

注意：实际字段以项目统一数据结构为准。

必须遵守：

1. 不修改消息 Role。
2. 不改变消息顺序。
3. 不删除空消息，除非统一协议明确规定。
4. 不合并 System 和 Developer。
5. 不改变 Tool Call ID。
6. 不修改工具名称。
7. 不丢失多模态内容。
8. 不擅自改变 Max Tokens。
9. 不擅自改变采样参数。
10. 不将内部管理字段发送给上游。

---

## 9. 请求参数映射

### 9.1 标准字段映射

| ModelFlow AI 字段 | OpenAI Compatible 字段 |
|---|---|
| ModelID | model |
| Messages | messages |
| Temperature | temperature |
| TopP | top_p |
| MaxTokens | max_tokens 或 max_completion_tokens |
| Stop | stop |
| Stream | stream |
| Tools | tools |
| ToolChoice | tool_choice |
| ResponseFormat | response_format |
| Extensions | 经过白名单验证后映射 |

### 9.2 Max Tokens 兼容

不同兼容服务可能支持：

- `max_tokens`
- `max_completion_tokens`

不得无条件同时发送。

应由模型参数能力配置决定实际使用哪个字段。

如果目标服务明确不支持对应字段：

- 返回参数不支持错误；或
- 由 Application 按策略重新路由。

不得在 Adapter 中通过无限删参数、重试请求来实现兼容。

### 9.3 默认参数

原则：

- 未提供的参数默认不发送。
- 不在 Adapter 中替用户补充采样参数。
- 不同 Provider 的默认参数不应污染用户原始请求。
- 如果业务需要默认参数，由 Application 或模型配置层显式设置。

### 9.4 扩展参数

支持厂商扩展参数：

```go
type ExtensionField struct {
    Name string

    Value any

    ValueType string

    Description string

    Enabled bool
}
```

扩展字段配置必须有 Schema。

例如：

```json
{
  "extensions": {
    "enable_thinking": true,
    "thinking_budget": 4096
  }
}
```

以上仅为扩展机制示例，不代表所有 OpenAI Compatible 服务支持这些字段。

### 9.5 扩展字段安全

禁止扩展字段覆盖：

```text
model
messages
stream
tools
tool_choice
authorization
```

禁止通过扩展字段传入：

- API Key。
- 内部 Tenant ID。
- 内部用户权限。
- 预算信息。
- 内部路由评分。
- 内部审计数据。

---

## 10. 非流式 Chat Completions

### 10.1 接口

```http
POST /chat/completions
```

### 10.2 请求示例

```json
{
  "model": "my-model",
  "messages": [
    {
      "role": "user",
      "content": "Hello"
    }
  ],
  "stream": false
}
```

### 10.3 响应示例

```json
{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "model": "my-model",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "Hello!"
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 10,
    "completion_tokens": 5,
    "total_tokens": 15
  }
}
```

### 10.4 响应解析要求

必须解析：

- ID。
- Model。
- Object。
- Choices。
- Message。
- Finish Reason。
- Usage。
- Provider Request ID。
- 允许保留的扩展字段。

未知字段不能导致整个响应解析失败。

关键字段缺失时必须根据响应类型决定是否返回协议错误。

### 10.5 Finish Reason 映射

建议映射：

| 上游 Finish Reason | 内部值 |
|---|---|
| stop | stop |
| length | length |
| tool_calls | tool_calls |
| content_filter | content_filter |
| function_call | function_call |
| null | unknown |

不得将未知 Finish Reason 强行转换为 `stop`。

---

## 11. SSE 流式响应

### 11.1 功能要求

支持 OpenAI 风格 SSE：

```text
data: {"choices":[{"delta":{"content":"Hello"}}]}

data: {"choices":[{"delta":{"content":" world"}}]}

data: [DONE]
```

### 11.2 StreamEvent

使用 ModelFlow AI 统一 StreamEvent。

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

### 11.3 SSE 解析要求

必须处理：

1. 多行 SSE 数据。
2. 空行分隔事件。
3. `data:` 字段。
4. `data: [DONE]`。
5. 多 Choice。
6. Content Delta。
7. Tool Call Delta。
8. Finish Reason。
9. Usage。
10. 上游错误事件。
11. 非标准但可兼容的事件格式。
12. 异常 EOF。

### 11.4 解析器限制

必须配置：

- 单事件最大字节数。
- 单次请求最大累计接收字节数。
- 最大 SSE 行长度。
- 流式空闲超时。
- 最大并发流数量。

不得使用没有 Buffer 上限的无限读取方式。

### 11.5 流式取消

下游取消请求时：

- 取消上游 HTTP Context。
- 关闭响应体。
- 停止 SSE 解析。
- 释放 Channel。
- 确保 Goroutine 退出。
- 记录已接收内容长度。
- 对尚未确认的 Usage 标记未知或估算。

### 11.6 流式错误

必须区分：

- 建立连接失败。
- 收到 HTTP 错误响应。
- 收到 SSE 错误事件。
- SSE JSON 解析失败。
- 上游主动断开。
- 下游主动取消。
- 网络超时。
- 正常结束。

### 11.7 禁止流式跨模型拼接

流式输出首个可见内容后，不允许将另一个模型的回答拼接到当前响应。

首个可见内容输出前，只有满足重试安全条件时，Application 才能决定重试。

Adapter 不负责故障转移。

---

## 12. Tool Calling 兼容

### 12.1 请求转换

标准格式：

```json
{
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "Get weather",
        "parameters": {
          "type": "object",
          "properties": {
            "city": {
              "type": "string"
            }
          },
          "required": ["city"]
        }
      }
    }
  ]
}
```

### 12.2 响应解析

必须解析：

- Tool Call ID。
- Function Name。
- Arguments。
- Choice Index。
- Tool Call Index。
- Finish Reason。

### 12.3 Tool Arguments

Arguments 可能是 JSON 字符串。

Adapter 必须：

- 保留原始参数字符串。
- 不擅自格式化后丢失原始信息。
- 不自动执行。
- 不自动修复参数。
- 不把参数当成可信输入。
- 允许 Application 再做 Schema 校验。

### 12.4 兼容差异

部分服务可能：

- 返回不完整的 Tool Call。
- 返回多个 Tool Calls。
- 不支持 `tool_choice: required`。
- 不支持自动工具选择。
- 不支持严格工具参数 Schema。

必须通过模型能力配置声明。

---

## 13. JSON Mode 与 Structured Output

### 13.1 JSON Mode

标准请求示例：

```json
{
  "response_format": {
    "type": "json_object"
  }
}
```

### 13.2 Structured Output

部分服务支持：

```json
{
  "response_format": {
    "type": "json_schema",
    "json_schema": {
      "name": "result",
      "strict": true,
      "schema": {
        "type": "object",
        "properties": {
          "answer": {
            "type": "string"
          }
        },
        "required": ["answer"],
        "additionalProperties": false
      }
    }
  }
}
```

此结构仅在目标服务和模型明确支持时使用。

### 13.3 能力判定

必须区分：

- 支持 JSON Mode。
- 支持 JSON Schema。
- 支持严格模式。
- 只支持普通文本生成 JSON。
- 未知。

不能因为模型能生成 JSON 就声明支持 Structured Output。

### 13.4 验证职责

Adapter 只做协议映射和基础解析。

Quality 模块负责：

- JSON 语法验证。
- JSON Schema 验证。
- 字段类型验证。
- 业务约束验证。

---

## 14. 多模态消息兼容

### 14.1 设计目标

部分 OpenAI Compatible 服务支持图片输入或其他多模态内容。

Adapter 应支持统一内部消息结构的扩展，但不能将所有兼容服务都声明为多模态模型。

### 14.2 图片输入

标准消息内容可能包含：

```json
{
  "role": "user",
  "content": [
    {
      "type": "text",
      "text": "Describe this image."
    },
    {
      "type": "image_url",
      "image_url": {
        "url": "https://example.com/image.jpg"
      }
    }
  ]
}
```

### 14.3 图片处理要求

- 保留图片内容引用。
- 不擅自下载用户图片。
- 不将图片 URL 写入普通日志。
- 不擅自转换图片格式。
- 不将图片输入发送到未声明支持 Vision 的模型。
- 不允许通过图片 URL 绕过系统出站网络安全策略。
- 对 Base64 图片设置大小限制。
- 对不支持的图片细节返回能力错误。

### 14.4 其他多模态

Audio、Video 等功能暂不纳入 P0。

后续通过独立能力扩展实现。

---

## 15. Token Usage 解析

### 15.1 统一结构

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

### 15.2 常见字段

| 内部字段 | 兼容字段 |
|---|---|
| InputTokens | prompt_tokens |
| OutputTokens | completion_tokens |
| TotalTokens | total_tokens |
| CachedInputTokens | prompt_tokens_details.cached_tokens 等 |
| ReasoningTokens | completion_tokens_details.reasoning_tokens 等 |

不同服务可能使用不同扩展字段。

解析时必须采用可配置映射，不能假设所有服务返回相同结构。

### 15.3 Usage 缺失

来源标记：

```text
provider_reported
tokenizer_calculated
estimated
unknown
```

优先级：

1. 上游真实 Usage。
2. 模型专属 Tokenizer。
3. 通用估算。
4. unknown。

禁止将 Usage 缺失视为真实零费用。

### 15.4 Usage 字段映射配置

建议：

```go
type UsageMappingConfig struct {
    InputTokensPath string

    OutputTokensPath string

    TotalTokensPath string

    CachedInputTokensPath string

    ReasoningTokensPath string
}
```

字段路径必须经过白名单和安全校验，不能允许任意代码执行。

### 15.5 成本边界

Adapter 只负责用量解析。

Cost 模块负责：

- 价格版本。
- 输入价格。
- 输出价格。
- 缓存价格。
- 推理价格。
- 本地资源成本。
- 费用快照。
- 账本记录。

本地模型资源成本不是零，但不属于本 Adapter 的成本计算职责。

---

## 16. 错误处理与重试策略

### 16.1 统一错误映射

| HTTP 状态码 | 内部错误 | 默认可重试 |
|---|---|---|
| 400 | UPSTREAM_INVALID_REQUEST | 否 |
| 401 | UPSTREAM_AUTH_FAILED | 否 |
| 402 | UPSTREAM_PAYMENT_REQUIRED | 否 |
| 403 | UPSTREAM_PERMISSION_DENIED | 否 |
| 404 | UPSTREAM_MODEL_NOT_FOUND | 否 |
| 408 | UPSTREAM_TIMEOUT | 有条件 |
| 413 | UPSTREAM_REQUEST_TOO_LARGE | 否 |
| 422 | UPSTREAM_INVALID_REQUEST | 否 |
| 429 | UPSTREAM_RATE_LIMITED | 有条件 |
| 500 | UPSTREAM_INTERNAL_ERROR | 有条件 |
| 502 | UPSTREAM_BAD_GATEWAY | 有条件 |
| 503 | UPSTREAM_UNAVAILABLE | 有条件 |
| 504 | UPSTREAM_TIMEOUT | 有条件 |

不同兼容服务可能返回不同错误体，因此不能只根据 HTTP 状态码判断全部错误语义。

### 16.2 错误结构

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

### 16.3 重试边界

Adapter 不负责重试决策。

RetryExecutor 负责：

- 最大重试次数。
- 指数退避。
- 随机抖动。
- Retry-After。
- 总请求截止时间。
- 幂等性判断。
- 是否切换 Provider。
- 是否升级模型。

有副作用的工具调用必须具备幂等保障。

### 16.4 错误响应安全

不得将以下内容直接返回用户：

- API Key。
- 内部 Secret。
- 代理认证信息。
- 内网 IP 和内部网络拓扑。
- 敏感请求 Header。
- 未脱敏的上游错误堆栈。

---

## 17. HTTP Client 与连接池

### 17.1 HTTP Client 复用

每个 Provider 实例应复用 HTTP Client，不得每次请求重新创建连接池。

```go
type OpenAICompatibleAdapter struct {
    config OpenAICompatibleConfig

    httpClient *http.Client

    secretManager SecretManager

    logger Logger
}
```

### 17.2 Transport 配置

建议默认配置：

```go
transport := &http.Transport{
    MaxIdleConns:          100,
    MaxIdleConnsPerHost:   20,
    MaxConnsPerHost:       50,
    IdleConnTimeout:       90 * time.Second,
    TLSHandshakeTimeout:   10 * time.Second,
    ExpectContinueTimeout: 1 * time.Second,
}
```

以上为初始工程参数，必须支持受控配置。

### 17.3 超时配置

| 类型 | 初始默认值 |
|---|---:|
| 连接超时 | 10 秒 |
| TLS 握手超时 | 10 秒 |
| 响应头超时 | 30 秒 |
| 普通请求总超时 | 120 秒 |
| 流式空闲超时 | 90 秒 |

实际超时必须受请求截止时间约束。

### 17.4 流式请求

不能简单使用普通请求总超时中断长时间正常生成的流式响应。

应采用：

- 请求总时限。
- 流式空闲超时。
- 上游 Context。
- 下游取消信号。

---

## 18. SSRF 与出站访问安全

这是本模块最重要的安全设计之一。

### 18.1 风险来源

用户可以自行填写：

```text
Base URL
Proxy URL
Health Check URL
Custom Endpoint
```

如果缺少校验，攻击者可能利用 Provider 配置访问：

- 云服务器元数据服务。
- 内部管理后台。
- 数据库。
- Redis。
- Docker API。
- 内网 HTTP 服务。
- 本地环回地址。
- 其他租户内部服务。

### 18.2 URL 校验

必须实现统一的 Outbound Security Policy。

```go
type OutboundPolicy interface {
    ValidateURL(
        ctx context.Context,
        rawURL string,
    ) error

    ValidateResolvedIPs(
        ctx context.Context,
        hostname string,
        ips []net.IP,
    ) error

    ValidateRedirect(
        ctx context.Context,
        previousURL *url.URL,
        nextURL *url.URL,
    ) error
}
```

### 18.3 必须拦截的目标

默认禁止访问：

- `127.0.0.0/8`
- `10.0.0.0/8`
- `172.16.0.0/12`
- `192.168.0.0/16`
- `169.254.0.0/16`
- `::1/128`
- `fc00::/7`
- `fe80::/10`
- 云元数据服务地址
- 其他未授权内部网络

注意：部分企业会合法使用内网模型服务，因此必须支持管理员明确授权的网络白名单。

不能简单地全局禁止所有内网地址，导致私有化部署无法使用。

### 18.4 DNS Rebinding 防护

必须：

1. DNS 解析后检查所有目标 IP。
2. 拒绝解析结果中包含未授权地址的情况。
3. 连接时确保实际连接 IP 与经过校验的解析结果一致。
4. 防止 DNS 变化导致访问目标被替换。
5. 重定向时重新执行完整安全检查。

### 18.5 重定向

默认禁止自动跟随跨主机重定向。

如允许同主机重定向：

- 重新校验 URL。
- 不向其他主机转发 Authorization。
- 限制最大跳转次数。
- 禁止协议降级。
- 记录安全审计事件。

### 18.6 内网白名单

建议支持：

```text
Outbound Allowlist
```

由管理员配置：

- 域名白名单。
- IP/CIDR 白名单。
- 端口白名单。
- 协议白名单。
- Provider 级访问权限。

白名单不能允许普通租户自行绕过全局安全策略。

### 18.7 部署安全

Docker 环境建议配合：

- 网络隔离。
- 容器非特权运行。
- 最小出站访问权限。
- 禁止访问 Docker Socket。
- 禁止访问宿主机敏感管理接口。

Windows 环境也必须执行应用层 URL 校验，不能仅依赖操作系统防火墙。

---

## 19. 自定义 Header 与认证设计

### 19.1 支持的认证模式

| 模式 | 请求示例 |
|---|---|
| Bearer | Authorization: Bearer xxx |
| API Key Header | X-API-Key: xxx |
| None | 不发送认证信息 |

### 19.2 自定义 Header

配置示例：

```json
{
  "auth_mode": "api_key_header",
  "api_key_header_name": "X-API-Key",
  "custom_headers": {
    "X-Client-Name": "ModelFlow"
  }
}
```

### 19.3 保护字段

禁止自定义 Header 覆盖：

```text
Authorization
Host
Content-Length
Connection
Transfer-Encoding
Proxy-Authorization
```

同时必须防止 Header 大小写变体绕过。

### 19.4 Header 值安全

- 不允许 CRLF 注入。
- 限制 Header 数量。
- 限制 Header 长度。
- 限制敏感 Header 的读取权限。
- Header 中的 Secret 使用 Secret Manager。
- 日志中必须脱敏。

---

## 20. 模型列表发现

### 20.1 Models API

默认：

```http
GET /models
```

### 20.2 响应示例

```json
{
  "object": "list",
  "data": [
    {
      "id": "example-model",
      "object": "model",
      "created": 1700000000,
      "owned_by": "example"
    }
  ]
}
```

### 20.3 解析规则

必须提取：

- model ID。
- object。
- owned_by。
- created。
- 可选 metadata。

不得根据 `owned_by` 自动推断模型能力。

### 20.4 Models API 不可用

当服务不支持 Models API 时：

- 允许管理员手动注册模型。
- Provider 不应因此直接判定为不可用。
- 记录 Models API 不支持状态。
- Chat API 健康检查独立执行。

### 20.5 自动发现不能自动启用

模型发现结果先进入待确认状态。

管理员确认模型能力和上下文窗口后，才允许启用路由。

---

## 21. 连接测试与健康检查

### 21.1 测试类型

| 类型 | 内容 | 费用风险 |
|---|---|---|
| URL Test | DNS、TLS、网络连接 | 通常无模型费用 |
| Auth Test | 认证接口访问 | 取决于服务 |
| Models Test | 获取模型列表 | 通常无模型调用费用 |
| Chat Test | 最小模型请求 | 可能产生费用 |
| Stream Test | 最小流式请求 | 可能产生费用 |

### 21.2 Chat Test

必须：

- 使用管理员选择的模型。
- 使用最短测试 Prompt。
- 限制输出 Token。
- 设置短超时。
- 不启用工具。
- 不使用用户真实业务数据。
- 提醒可能产生费用。

### 21.3 健康状态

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

健康检查结果由 Provider Manager 管理。

### 21.4 不同能力独立健康

建议分别维护：

- Network Status。
- Auth Status。
- Models API Status。
- Chat API Status。
- Streaming Status。

例如 Models API 不支持，不代表 Chat API 不可用。

---

## 22. 与 ModelFlow AI 其他模块集成

### 22.1 Provider Manager

负责：

- 创建 Adapter 实例。
- 管理生命周期。
- 管理 Provider 配置。
- 注入 Secret Manager。
- 管理启停。
- 更新健康状态。

### 22.2 Model Registry

负责：

- 注册模型。
- 管理能力。
- 管理上下文窗口。
- 管理模型启停。
- 管理别名。
- 提供路由能力快照。

### 22.3 Router

Router 负责：

1. 检查模型能力。
2. 检查上下文窗口。
3. 检查 Provider 健康状态。
4. 检查预算。
5. 检查权限。
6. 计算模型评分。
7. 选择候选模型。

Adapter 不参与模型选择。

### 22.4 Application

Application 负责：

- 调用 Adapter。
- 处理请求状态。
- 决定是否重试。
- 决定是否故障转移。
- 管理流式生命周期。
- 处理取消和超时。
- 汇总最终响应。

### 22.5 Prompt Engine

Prompt Engine 负责：

- 规则压缩。
- 智能优化。
- 上下文压缩。
- 模型适配。

Adapter 不得自行优化 Prompt。

### 22.6 Quality

Quality 负责：

- 输出结构验证。
- JSON Schema 验证。
- 语义质量评估。
- 任务完整性判断。

Adapter 只负责协议转换。

### 22.7 Cost

Cost 负责：

- Token 用量核算。
- 价格版本。
- 实际费用。
- 估算费用。
- Usage Ledger。

### 22.8 Budget

Budget 负责：

- 预算预留。
- 预算提交。
- 预算释放。
- 预算超限控制。

Adapter 不直接操作预算。

---

## 23. 管理后台配置要求

### 23.1 Provider 创建表单

前端需要提供以下字段：

| 字段 | 类型 | 必填 |
|---|---|---|
| Provider 名称 | Input | 是 |
| Provider 类型 | 固定值 | 是 |
| Base URL | Input | 是 |
| Chat Path | Input | 是 |
| Models Path | Input | 否 |
| Auth Mode | Select | 是 |
| API Key | Password | 视认证模式 |
| API Key Header Name | Input | 条件必填 |
| Timeout | Number | 是 |
| TLS Verify | Switch | 是 |
| Models API Enabled | Switch | 是 |
| Enabled | Switch | 是 |

### 23.2 模型管理页面

需要支持：

- 自动获取模型。
- 手动添加模型。
- 编辑模型 ID。
- 设置显示名称。
- 设置上下文窗口。
- 设置最大输出 Token。
- 设置能力状态。
- 设置参数能力。
- 启用和停用模型。
- 执行模型连接测试。

### 23.3 能力配置 UI

能力状态建议使用三态选择：

```text
支持 / 不支持 / 未知
```

未知状态不能被前端自动转换为支持。

### 23.4 连接测试 UI

展示：

- URL 测试结果。
- TLS 测试结果。
- 认证测试结果。
- Models API 测试结果。
- Chat API 测试结果。
- 测试延迟。
- 错误码。
- 费用风险提示。

### 23.5 安全提示

当管理员配置内网 Base URL 时，必须：

- 提示该地址属于内网访问。
- 检查管理员是否有相应配置权限。
- 要求通过全局网络白名单。
- 记录配置审计。

---

## 24. Go 代码目录结构

建议：

```text
internal/
├── provider/
│   ├── adapter.go
│   ├── manager.go
│   ├── registry.go
│   ├── types.go
│   │
│   ├── openai_compatible/
│   │   ├── adapter.go
│   │   ├── config.go
│   │   ├── constants.go
│   │   ├── client.go
│   │   ├── endpoint.go
│   │   ├── auth.go
│   │   ├── request.go
│   │   ├── response.go
│   │   ├── stream.go
│   │   ├── tool_call.go
│   │   ├── multimodal.go
│   │   ├── usage.go
│   │   ├── errors.go
│   │   ├── models.go
│   │   ├── health.go
│   │   ├── extensions.go
│   │   └── adapter_test.go
│   │
│   └── security/
│       ├── outbound_policy.go
│       ├── dns_validation.go
│       ├── redirect_policy.go
│       └── header_policy.go
│
├── secret/
├── router/
├── application/
├── cost/
├── budget/
└── logging/
```

### 24.1 文件职责

| 文件 | 职责 |
|---|---|
| adapter.go | Adapter 入口 |
| config.go | 配置结构与校验 |
| constants.go | 协议常量 |
| client.go | HTTP Client |
| endpoint.go | Endpoint 构建 |
| auth.go | 认证处理 |
| request.go | 请求转换 |
| response.go | 响应解析 |
| stream.go | SSE 解析 |
| tool_call.go | 工具调用转换 |
| multimodal.go | 多模态转换 |
| usage.go | Usage 解析 |
| errors.go | 错误映射 |
| models.go | 模型发现 |
| health.go | 健康检查 |
| extensions.go | 扩展参数 |
| outbound_policy.go | 出站网络策略 |
| dns_validation.go | DNS 校验 |
| redirect_policy.go | 重定向安全 |
| header_policy.go | Header 校验 |

如果现有项目已有通用安全组件，必须优先复用，不得创建重复的 SSRF 防护体系。

---

## 25. 核心开发任务拆分

### Task 1：项目现状分析

检查：

1. Provider 统一接口。
2. Provider Manager。
3. OpenAI Adapter。
4. DeepSeek Adapter。
5. Ollama Adapter。
6. Secret Manager。
7. HTTP Client 公共组件。
8. Model Registry。
9. 统一错误结构。
10. StreamEvent。
11. UsageResult。
12. Outbound Security Policy。

输出：

- 现有架构分析。
- 可复用代码清单。
- 需要扩展的公共接口。
- 需要新增的文件。
- 与现有 Adapter 的差异。

禁止重复开发已有公共组件。

### Task 2：基础配置和注册

开发：

- `openai_compatible` Provider Type。
- 配置结构。
- 配置校验。
- Provider Manager 注册。
- 默认 Endpoint。
- 配置持久化。
- Secret 引用。

验收：

- 可以创建 Provider。
- 可以启停 Provider。
- API Key 不会写入普通配置。
- 配置校验覆盖非法输入。

### Task 3：Endpoint 与安全层

开发：

- URL Builder。
- Base URL 校验。
- Path 校验。
- DNS 检查。
- IP 白名单。
- DNS Rebinding 防护。
- 重定向策略。
- Header 白名单。
- 代理配置安全。

验收：

- 未授权内网地址被拒绝。
- 经过授权的私有模型服务可以正常接入。
- 重定向不会绕过安全策略。
- Header 不能覆盖认证字段。

### Task 4：认证与 HTTP Client

开发：

- Bearer Token。
- 自定义 API Key Header。
- 无认证模式。
- Secret Manager 集成。
- HTTP Client 复用。
- 连接池。
- 超时配置。
- Context 取消。

验收：

- 三种认证方式正常。
- Secret 不进入日志。
- HTTP Client 可复用。
- 取消请求能释放资源。

### Task 5：Models API

开发：

- GET Models。
- 模型 ID 解析。
- 未知字段兼容。
- Models API 不支持处理。
- 手动模型注册接口集成。

验收：

- 能解析标准 Models API。
- Models API 不可用时仍可手动添加模型。
- 不自动启用发现模型。

### Task 6：非流式 Chat

开发：

- 消息转换。
- 参数映射。
- Max Tokens 兼容。
- 扩展字段。
- 请求发送。
- 响应解析。
- Finish Reason 映射。
- 错误处理。

验收：

- 普通请求成功。
- 多轮对话正常。
- 消息顺序不变。
- 未知参数不会静默丢失。

### Task 7：Tool Calling

开发：

- Tools 转换。
- Tool Choice 转换。
- Tool Call 解析。
- 多工具调用。
- 参数字符串保留。
- Tool Call ID 保留。

验收：

- 工具定义正确传递。
- 多工具调用完整返回。
- 不执行工具。
- 不丢失工具调用关联关系。

### Task 8：SSE 流式

开发：

- SSE 解析器。
- Content Delta。
- Tool Call Delta。
- Finish Reason。
- Usage 事件。
- 错误事件。
- Context 取消。
- 异常 EOF。
- 资源释放。

验收：

- 流式响应实时输出。
- 事件顺序正确。
- 下游取消时上游连接关闭。
- 不存在明显 Goroutine 泄漏。
- Usage 不重复累计。

### Task 9：JSON 和多模态

开发：

- JSON Mode。
- Structured Output。
- 图片消息转换。
- 图片大小限制。
- 能力检查。
- 不支持能力的错误处理。

验收：

- 不支持的模型不能被误判为支持。
- 不丢失 JSON Schema。
- 不支持的图片请求返回明确错误。
- 不发生未经授权的图片 URL 请求。

### Task 10：Usage 与错误映射

开发：

- Usage 标准字段解析。
- Usage 扩展映射。
- 缓存 Token 解析。
- 推理 Token 解析。
- Unknown Usage 处理。
- 错误分类。
- Retry-After 解析。

验收：

- 不重复累计 Token。
- 缺失 Usage 不当作零。
- 上游错误正确映射。
- Adapter 不执行重试决策。

### Task 11：管理后台集成

开发：

- Provider 创建表单。
- Base URL 配置。
- 认证模式配置。
- Secret 更新。
- 模型发现。
- 手动模型添加。
- 能力配置。
- 连接测试。
- 健康状态展示。

验收：

- 用户可以通过管理后台完成配置。
- Secret 不会被回显。
- 未知能力保持未知。
- 内网服务需要授权。

### Task 12：完整集成测试

开发：

- Mock Server。
- 多 Provider 测试。
- 并发测试。
- 安全测试。
- Linux Docker 测试。
- Windows 测试。
- 文档和示例。

验收：

- 不影响 OpenAI Adapter。
- 不影响 DeepSeek Adapter。
- 不影响 Ollama Adapter。
- 所有自动化测试通过。

---

## 26. 自动化测试设计

### 26.1 单元测试

必须覆盖：

| 测试项 | 测试内容 |
|---|---|
| Config | 配置校验 |
| Endpoint | URL 构建 |
| Auth | 认证模式 |
| Header | Header 白名单 |
| Request | 请求转换 |
| Response | 响应解析 |
| Models | 模型发现 |
| Usage | Usage 映射 |
| Errors | 错误分类 |
| SSE | 流式解析 |
| Tool Calling | 工具转换 |
| JSON Mode | 结构化输出 |
| Multimodal | 图片消息转换 |
| Context | 请求取消 |
| SSRF | 网络访问限制 |
| Redirect | 重定向校验 |

### 26.2 Mock Server 测试

必须模拟：

1. 标准 Models API。
2. Models API 404。
3. Models API 401。
4. 正常 Chat。
5. Chat 401。
6. Chat 403。
7. Chat 404。
8. Chat 429。
9. Chat 500。
10. Chat 503。
11. 非标准错误响应。
12. 缺少 Usage。
13. 扩展 Usage。
14. SSE 正常结束。
15. SSE 中途断开。
16. SSE 错误事件。
17. Tool Calling。
18. 多 Tool Calls。
19. JSON Mode。
20. Structured Output。
21. 图片输入。
22. 超大响应体。
23. 超大 SSE 事件。
24. 慢响应。
25. Context 取消。
26. 跨主机重定向。

### 26.3 兼容性测试矩阵

建立可扩展测试矩阵：

| 测试类别 | 测试内容 |
|---|---|
| 协议 | Chat Completions |
| 模型发现 | Models API |
| 认证 | Bearer / API Key Header / None |
| 流式 | SSE |
| 工具 | Tool Calling |
| JSON | JSON Mode |
| 结构化输出 | JSON Schema |
| 多模态 | 图片输入 |
| 计量 | Usage |
| 异常 | 401 / 429 / 5xx |
| 安全 | SSRF / Redirect |
| 生命周期 | Cancel / Timeout |

### 26.4 并发测试

建议：

- 100 个并发非流式请求。
- 50 个并发流式请求。
- 多 Provider 并发。
- 多模型并发。
- 高比例取消请求。
- 长时间连接测试。

通过：

```bash
go test ./...
go test -race ./...
go vet ./...
```

### 26.5 安全测试

必须测试：

- SSRF。
- DNS Rebinding。
- 内网访问控制。
- 云元数据地址访问。
- Header 注入。
- CRLF 注入。
- 重定向绕过。
- API Key 泄漏。
- Secret 日志泄漏。
- 超大响应体。
- SSE 资源耗尽。
- 并发连接耗尽。

---

## 27. 性能要求

### 27.1 基本要求

Adapter 不应引入明显的额外网络延迟。

主要性能开销来自：

- 请求结构转换。
- JSON 序列化。
- HTTP 连接管理。
- SSE 事件解析。
- Usage 解析。

### 27.2 性能目标

以下为工程目标，最终需根据实际测试环境验证：

| 指标 | 目标 |
|---|---|
| 非流式本地转换开销 | P95 小于 10ms |
| SSE 单事件解析开销 | P95 小于 2ms |
| HTTP Client 连接复用 | 必须 |
| 请求取消响应 | 尽快释放资源 |
| 内存使用 | 有明确上限 |
| 并发连接 | 可配置和可观测 |

以上目标不包含上游模型推理时间。

### 27.3 性能测试要求

必须区分：

- Adapter 内部处理时间。
- 网络连接时间。
- 上游响应时间。
- 首 Token 时间。
- 完整响应时间。

不能将上游模型响应慢误判为 Adapter 性能问题。

---

## 28. 部署与配置

### 28.1 Linux Docker

必须支持：

- Docker Compose。
- 环境变量配置。
- 数据持久化。
- Secret 安全注入。
- DNS 配置。
- 网络访问策略。
- 容器健康检查。

### 28.2 Windows

必须支持：

- Windows 原生 Go 构建。
- Windows 路径。
- Windows 网络栈。
- Windows TLS 证书验证。
- Windows 代理环境。
- 配置文件读取。
- 服务退出和资源释放。

### 28.3 配置管理原则

- 不把 API Key 写入 Git。
- 不将 Secret 写入镜像。
- 不把真实 Provider 密钥放入测试夹具。
- 不将用户私有 Base URL 上传到外部日志。
- 配置变更必须有审计记录。

---

## 29. 日志、监控与审计

### 29.1 日志字段

建议：

```json
{
  "request_id": "req_xxx",
  "provider_id": "provider_xxx",
  "provider_type": "openai_compatible",
  "model_id": "example-model",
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

### 29.2 禁止记录

- API Key。
- Authorization。
- Proxy Authorization。
- 完整 Prompt。
- 完整 System Prompt。
- 敏感工具参数。
- 图片 Base64。
- 敏感图片 URL。
- 未脱敏响应体。

### 29.3 监控指标

建议：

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
modelflow_provider_outbound_policy_denied_total
```

### 29.4 审计事件

以下操作必须审计：

- Provider 创建。
- Base URL 修改。
- Endpoint 修改。
- 认证方式修改。
- API Key 更新。
- 自定义 Header 修改。
- 内网白名单授权。
- 模型注册。
- 模型能力修改。
- 模型启用或停用。

---

## 30. 与其他 Adapter 的兼容性要求

### 30.1 公共接口一致

所有 Adapter 必须实现统一接口。

不允许 OpenAI Compatible Adapter 单独使用另一套：

- Request。
- Response。
- Usage。
- Error。
- StreamEvent。

### 30.2 差异隔离

通用协议层只负责 OpenAI Compatible 的标准字段。

厂商差异通过：

- Provider 配置。
- Model Registry 能力声明。
- 参数映射规则。
- Usage Mapping。
- Extension Schema。

进行隔离。

### 30.3 不滥用通用适配器

如果某个厂商：

- 协议差异非常大。
- 有独特的流式协议。
- 有复杂多模态能力。
- 有专有身份认证。
- 有独特的异步任务流程。

应考虑开发独立 Adapter，而不是不断向通用 Adapter 添加特殊判断。

---

## 31. 版本管理与兼容性维护

### 31.1 配置版本

Provider 配置必须包含 Schema Version。

```go
type ProviderConfigEnvelope struct {
    Version int

    ProviderType string

    Config map[string]any
}
```

### 31.2 升级要求

配置结构发生变化时：

- 提供迁移逻辑。
- 保持历史配置可读取。
- 不丢失 Secret 引用。
- 不自动修改模型能力。
- 不自动更改 Base URL。
- 不自动开启未知能力。

### 31.3 协议兼容测试

每次升级 Adapter 时必须执行：

- 标准请求回归。
- SSE 回归。
- Tool Calling 回归。
- Usage 回归。
- 错误映射回归。
- SSRF 回归。
- 已有 Provider 配置兼容测试。

---

## 32. 暂不纳入本阶段的功能

| 功能 | 优先级 | 说明 |
|---|---|---|
| Responses API | P2 | 独立协议模块 |
| Audio API | P2 | 独立多模态模块 |
| Embeddings API | P2 | 独立任务 |
| Images API | P2 | 独立任务 |
| Batch API | P2 | 独立异步任务 |
| Moderations API | P2 | 独立安全模块 |
| 厂商专有训练接口 | P2 | 不属于 Chat Adapter |
| 自动发现所有模型能力 | P2 | 不可靠，先使用显式能力声明 |
| 自动适配任意非兼容协议 | 不支持 | 必须开发专用 Adapter |

---

## 33. 开发完成验收标准

### 33.1 功能验收

- [ ] 可以创建 OpenAI Compatible Provider。
- [ ] 支持自定义 Base URL。
- [ ] 支持自定义 Chat Endpoint。
- [ ] 支持自定义 Models Endpoint。
- [ ] 支持 Bearer Token。
- [ ] 支持自定义 API Key Header。
- [ ] 支持无认证模式。
- [ ] 支持模型列表发现。
- [ ] 支持手动模型注册。
- [ ] 支持非流式 Chat。
- [ ] 支持 SSE 流式 Chat。
- [ ] 支持 Tool Calling。
- [ ] 支持 JSON Mode。
- [ ] 支持能力声明。
- [ ] 支持 Usage 解析。
- [ ] 支持扩展字段。
- [ ] 支持错误映射。
- [ ] 支持连接测试。
- [ ] 支持健康检查。

### 33.2 安全验收

- [ ] Base URL 执行 SSRF 检查。
- [ ] DNS Rebinding 防护有效。
- [ ] 重定向重新校验。
- [ ] 内网白名单有效。
- [ ] API Key 安全存储。
- [ ] Header 覆盖保护有效。
- [ ] 不存在 CRLF 注入。
- [ ] TLS 验证默认开启。
- [ ] 不记录完整 Prompt。
- [ ] 不记录敏感图片数据。
- [ ] 响应体有大小限制。
- [ ] SSE 事件有大小限制。
- [ ] Context 取消正常释放资源。

### 33.3 工程验收

- [ ] `go test ./...` 通过。
- [ ] `go test -race ./...` 通过。
- [ ] `go vet ./...` 通过。
- [ ] Linux Docker 测试通过。
- [ ] Windows 构建通过。
- [ ] Mock Server 测试通过。
- [ ] 不影响 OpenAI Adapter。
- [ ] 不影响 DeepSeek Adapter。
- [ ] 不影响 Ollama Adapter。
- [ ] 配置迁移兼容。
- [ ] 文档齐全。

---

## 34. 交付物清单

开发完成后必须提交：

| 交付物 | 内容 |
|---|---|
| Adapter 源码 | 完整 Go 实现 |
| Provider 注册代码 | Provider Manager 集成 |
| 配置结构 | OpenAI Compatible 配置 |
| 模型能力配置 | Model Registry 集成 |
| Endpoint 安全组件 | URL、DNS、Redirect 校验 |
| 认证组件 | Bearer、API Key Header、None |
| SSE 解析器 | 流式协议实现 |
| Usage Mapping | 可配置 Usage 解析 |
| Mock Server | 兼容性测试服务 |
| 单元测试 | 核心功能测试 |
| 安全测试 | SSRF 和密钥测试 |
| 集成测试报告 | Provider 集成结果 |
| 部署测试报告 | Linux Docker / Windows |
| 管理后台 | Provider 和模型管理界面 |
| 开发文档 | 配置、运行、测试说明 |

---

## 35. 提交给 AI 编程工具的执行指令

请严格按照本任务书实施 OpenAI Compatible Provider Adapter。

### 第一阶段：项目分析

先检查：

1. Provider 统一接口。
2. Provider Manager。
3. OpenAI Adapter。
4. DeepSeek Adapter。
5. Ollama Adapter。
6. Secret Manager。
7. HTTP Client 公共组件。
8. Model Registry。
9. 统一错误体系。
10. Usage 体系。
11. SSE 解析器。
12. Outbound Security Policy。

输出架构分析报告，说明复用关系。

不得直接开始大规模重构。

### 第二阶段：基础实现

实现：

1. Provider Type。
2. Provider Config。
3. Auth Mode。
4. Endpoint Builder。
5. HTTP Client。
6. Secret Manager 集成。
7. URL 安全检查。
8. Header 安全检查。

完成后运行单元测试。

### 第三阶段：协议实现

依次实现：

1. Models API。
2. 非流式 Chat。
3. 参数映射。
4. 响应解析。
5. Usage 解析。
6. Tool Calling。
7. JSON Mode。
8. 扩展字段。

每个模块必须有独立测试。

### 第四阶段：流式实现

实现：

1. SSE Parser。
2. Content Delta。
3. Tool Call Delta。
4. Finish Reason。
5. Usage。
6. 错误事件。
7. Context 取消。
8. 资源释放。

必须验证长时间流式连接不会造成资源泄漏。

### 第五阶段：管理后台

实现：

1. Provider 创建。
2. Provider 编辑。
3. Secret 更新。
4. Base URL 配置。
5. 认证配置。
6. 模型发现。
7. 手动模型注册。
8. 模型能力配置。
9. 连接测试。
10. 健康状态展示。

### 第六阶段：安全和集成

实现：

1. SSRF 测试。
2. DNS Rebinding 测试。
3. Redirect 测试。
4. Header 注入测试。
5. Secret 泄漏测试。
6. 并发测试。
7. Linux Docker 测试。
8. Windows 测试。
9. 与其他 Adapter 回归测试。

### 第七阶段：交付

提交：

- 新增文件清单。
- 修改文件清单。
- 复用的公共组件清单。
- 关键接口说明。
- 配置示例。
- 测试报告。
- 安全测试报告。
- 性能测试报告。
- 未完成事项。
- 已知限制。

### 强制开发约束

1. 必须提交可编译、可运行的真实代码。
2. 不得只输出伪代码。
3. 不得重复实现已有公共组件。
4. 不得将模型能力全部默认设置为支持。
5. 不得将未知 Usage 当作零费用。
6. 不得将 API Key 写入普通配置。
7. 不得允许普通租户绕过 SSRF 策略。
8. 不得将自定义 Header 作为任意请求头注入入口。
9. 不得在 Adapter 内部执行模型路由。
10. 不得在 Adapter 内部实现预算决策。
11. 不得在 Adapter 内部执行工具。
12. 不得在流式已输出内容后切换模型拼接结果。
13. 不得通过删除用户参数来伪造兼容。
14. 不得影响现有 Provider。
15. 每个阶段必须运行对应测试。
16. 不得为了通过测试而删除失败用例。
17. 遇到公共接口冲突时先报告，不得擅自重构。
18. 所有安全策略必须在服务端执行，不能只依赖前端校验。

---

## 36. 最终完成定义

OpenAI Compatible Provider Adapter 完成后，ModelFlow AI 应具备以下能力：

1. 用户可以自行添加第三方 OpenAI Compatible 服务。
2. 用户可以配置 Base URL、Endpoint 和认证方式。
3. 用户可以自动发现或手动注册模型。
4. 用户可以配置每个模型的实际能力。
5. ModelFlow AI 可以统一调用不同兼容服务。
6. 普通 Chat 和流式 Chat 均正常工作。
7. Tool Calling 能正确转换。
8. JSON Mode 和结构化输出按能力声明工作。
9. Usage 可以正确解析或明确标记未知。
10. 上游错误能够转换为统一错误。
11. Provider 可以被 Router 统一选择。
12. 调用成本可以进入 Cost 和 Usage Ledger。
13. 自定义 Base URL 不会绕过网络安全策略。
14. Linux Docker 和 Windows 环境均可运行。
15. 新增兼容服务主要通过配置完成，而不是重复编写代码。

**最终目标：将 OpenAI Compatible Adapter 建设成 ModelFlow AI 的通用模型接入入口，让用户能够以配置方式接入大量第三方模型服务，同时保持统一的安全、计量、路由和质量管理体系。**