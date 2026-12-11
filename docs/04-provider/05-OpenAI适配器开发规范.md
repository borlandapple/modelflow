# MF-04-003 OpenAI Provider Adapter 详细设计与开发任务书

- **文档编号**：MF-04-003
- **文档名称**：OpenAI Provider Adapter 详细设计与开发任务书
- **版本**：V1.0
- **所属项目**：ModelFlow AI
- **所属模块**：Provider
- **实施阶段**：第一阶段 P0
- **目标读者**：Go 后端开发人员、AI 编程工具、测试人员
- **技术栈**：Go
- **部署环境**：Linux Docker、Windows
- **上游服务**：OpenAI API
- **依赖文档**：MF-04-001 Provider 插件架构与适配器开发规范、MF-03-009 统一错误码、异常响应与重试策略 API 详细设计说明书

---

# 1. 项目背景与开发目标

## 1.1 项目背景

ModelFlow AI 通过统一 Gateway 接收 OpenAI Compatible API 请求，再由 Application、Prompt Engine、Router 和 Provider Adapter 完成模型调用。

OpenAI Provider Adapter 负责连接 OpenAI 官方模型服务，将 ModelFlow AI 内部统一请求转换为 OpenAI API 请求，并将上游响应转换为内部统一响应。

架构如下：

```text
Client
  |
  v
ModelFlow Gateway
  |
  v
Application
  |
  +---- Prompt Engine
  |
  +---- Router
  |
  v
Provider Manager
  |
  v
OpenAI Provider Adapter
  |
  | HTTPS
  v
OpenAI API
  |
  +---- Chat Completions API
  |
  +---- Responses API
  |
  +---- Models API
```

OpenAI Adapter 只负责协议适配和上游调用，不负责：

- 选择模型。
- Prompt 优化。
- 质量评估。
- 成本预算决策。
- 工具实际执行。
- 跨 Provider 故障转移。

这些职责由 ModelFlow AI 对应模块负责。

## 1.2 开发目标

完成后必须支持：

1. 配置 OpenAI API Key。
2. 配置 OpenAI API Base URL。
3. 验证 API Key 和服务连通性。
4. 获取可访问模型列表。
5. 查询模型信息。
6. 注册 OpenAI 模型到 Model Registry。
7. 支持非流式模型调用。
8. 支持流式模型调用。
9. 支持 Tool Calling。
10. 支持 Structured Outputs。
11. 支持 JSON Mode（模型和接口支持时）。
12. 支持图片输入（模型支持时）。
13. 支持音频及其他多模态能力的扩展。
14. 获取 Token Usage。
15. 解析 Finish Reason。
16. 解析上游错误。
17. 支持请求超时和取消。
18. 支持并发调用。
19. 支持健康检查。
20. 支持模型能力注册和验证。

## 1.3 第一阶段功能范围

| 功能 | 优先级 | 说明 |
|---|---|---|
| Provider 初始化 | P0 | 必须 |
| API Key 管理 | P0 | Secret 加密保存 |
| Base URL 配置 | P0 | 默认官方 API |
| Models API | P0 | 模型发现 |
| Chat Completions | P0 | 非流式 |
| Chat Streaming | P0 | 流式 |
| Tool Calling | P0 | 按模型能力 |
| JSON Mode | P0 | 按模型能力 |
| Structured Outputs | P0 | 按模型能力 |
| Usage 解析 | P0 | 必须 |
| 错误映射 | P0 | 必须 |
| 健康检查 | P0 | 必须 |
| Responses API | P1 | 独立接口实现 |
| 图片输入 | P1 | 按模型能力 |
| 音频接口 | P2 | 后续扩展 |
| 视频接口 | P2 | 后续扩展 |
| Embeddings | P2 | 后续扩展 |
| Batch API | P2 | 后续扩展 |
| Fine-tuning 管理 | P2 | 后续扩展 |

**第一阶段采用 Chat Completions 作为统一 Chat Adapter 的主要上游协议。** Responses API 单独实现适配层，不得在未完成语义转换的情况下将两套 API 混用。

---

# 2. OpenAI API 接口范围

## 2.1 基础地址

官方默认地址：

```text
https://api.openai.com/v1
```

配置时建议保存不带具体接口路径的 Base URL。

例如：

```text
https://api.openai.com/v1
```

最终请求路径：

```text
POST /chat/completions
GET  /models
```

## 2.2 第一阶段 API

| API | 方法 | 用途 | 优先级 |
|---|---|---|---|
| `/v1/models` | GET | 获取模型列表 | P0 |
| `/v1/chat/completions` | POST | Chat 调用 | P0 |
| `/v1/responses` | POST | Responses API | P1 |
| `/v1/embeddings` | POST | Embeddings | P2 |
| `/v1/files` | 多种 | 文件管理 | P2 |
| `/v1/batches` | 多种 | 批量任务 | P2 |

官方文档：

- [OpenAI API Reference](https://platform.openai.com/docs/api-reference)
- [Chat Completions](https://platform.openai.com/docs/api-reference/chat)
- [Models](https://platform.openai.com/docs/api-reference/models)
- [Responses API](https://platform.openai.com/docs/api-reference/responses)
- [Structured Outputs](https://platform.openai.com/docs/guides/structured-outputs)
- [Function Calling](https://platform.openai.com/docs/guides/function-calling)

具体字段和模型能力以实际 API 版本及官方文档为准。Adapter 不得假设所有模型支持相同参数。

## 2.3 API 协议选择

建议在 Provider 配置中明确：

```go
type OpenAIAPIProtocol string

const (
    ProtocolChatCompletions OpenAIAPIProtocol = "chat_completions"
    ProtocolResponses       OpenAIAPIProtocol = "responses"
)
```

第一阶段：

- Chat Completions 为默认协议。
- Responses API 作为后续独立能力。
- Model Registry 记录模型支持的 API 协议。
- Router 只选择满足请求协议和能力要求的模型。

不能仅因为一个模型属于 OpenAI，就假设它同时支持 Chat Completions 和 Responses API。

---

# 3. Provider 配置设计

## 3.1 配置结构

```go
package openai

type Config struct {
    BaseURL string `json:"base_url"`

    APIKeyRef string `json:"api_key_ref"`

    Organization string `json:"organization,omitempty"`

    Project string `json:"project,omitempty"`

    TimeoutSeconds int `json:"timeout_seconds"`

    ConnectTimeoutSeconds int `json:"connect_timeout_seconds"`

    MaxIdleConns int `json:"max_idle_conns"`

    MaxConnsPerHost int `json:"max_conns_per_host"`

    MaxResponseBytes int64 `json:"max_response_bytes"`

    EnableModelDiscovery bool `json:"enable_model_discovery"`

    DefaultAPIProtocol string `json:"default_api_protocol"`

    ExtraHeaders map[string]string `json:"extra_headers,omitempty"`
}
```

API Key 不允许直接以明文保存在普通 Provider 配置 JSON 中。

`APIKeyRef` 应关联统一 Secret/Credential 管理模块。

## 3.2 配置示例

```json
{
  "base_url": "https://api.openai.com/v1",
  "api_key_ref": "secret_openai_xxx",
  "organization": "",
  "project": "",
  "timeout_seconds": 180,
  "connect_timeout_seconds": 10,
  "max_idle_conns": 50,
  "max_conns_per_host": 50,
  "max_response_bytes": 20971520,
  "enable_model_discovery": true,
  "default_api_protocol": "chat_completions",
  "extra_headers": {}
}
```

## 3.3 配置校验

必须校验：

- BaseURL 格式合法。
- APIKeyRef 对应 Secret 存在且可读取。
- BaseURL 必须是 http 或 https。
- 官方 OpenAI Provider 默认要求 HTTPS。
- URL 不允许包含用户名和密码。
- TimeoutSeconds 大于 0。
- MaxResponseBytes 大于 0。
- DefaultAPIProtocol 必须为已支持协议。
- ExtraHeaders 不得覆盖 Authorization、Host、Content-Length 等受保护 Header。
- Organization、Project 仅允许在受支持的场景中配置。

## 3.4 API Key 注入

请求时从 Secret Manager 获取密钥：

```go
apiKey, err := credentialManager.GetSecret(
    ctx,
    config.APIKeyRef,
)
if err != nil {
    return nil, err
}

req.Header.Set(
    "Authorization",
    "Bearer "+apiKey,
)
```

要求：

1. 不将 API Key 写入日志。
2. 不在错误信息中回显 API Key。
3. 不通过普通管理 API 返回 API Key。
4. 更新密钥后应支持连接测试。
5. 删除 Provider 时按密钥引用关系处理 Secret。
6. 不允许不同租户未经授权共享 Secret。

---

# 4. 目录结构

建议：

```text
internal/provider/adapter/openai/
├── adapter.go
├── factory.go
├── config.go
├── client.go
├── endpoints.go
├── protocol.go
│
├── request/
│   ├── chat.go
│   ├── message.go
│   ├── tools.go
│   └── format.go
│
├── response/
│   ├── chat.go
│   ├── stream.go
│   ├── models.go
│   └── usage.go
│
├── converter/
│   ├── request.go
│   ├── response.go
│   ├── message.go
│   ├── tools.go
│   ├── format.go
│   └── usage.go
│
├── stream/
│   ├── reader.go
│   ├── parser.go
│   └── event.go
│
├── discovery/
│   ├── models.go
│   └── capability.go
│
├── health/
│   └── checker.go
│
├── errors/
│   └── mapper.go
│
└── adapter_test.go
```

如果项目已有统一的 HTTP Client、Stream Parser 或 Provider 错误模块，应优先复用，不得重复实现相同基础设施。

---

# 5. Adapter 接口实现

## 5.1 主接口

```go
package openai

type Adapter struct {
    config     Config
    client     *Client
    credential CredentialProvider
}

func (a *Adapter) Type() provider.ProviderType {
    return provider.ProviderOpenAI
}

func (a *Adapter) Initialize(
    ctx context.Context,
    config provider.ProviderConfig,
) error {
    // 解析配置
    // 校验配置
    // 加载凭据引用
    // 初始化 HTTP Client
    return nil
}

func (a *Adapter) Chat(
    ctx context.Context,
    request *provider.ChatRequest,
) (*provider.ChatResponse, error) {
    return nil, nil
}

func (a *Adapter) ChatStream(
    ctx context.Context,
    request *provider.ChatRequest,
) (provider.Stream, error) {
    return nil, nil
}

func (a *Adapter) HealthCheck(
    ctx context.Context,
) (*provider.HealthStatus, error) {
    return nil, nil
}

func (a *Adapter) Close() error {
    return nil
}
```

正式代码必须使用项目实际 Provider 接口签名。以上为职责示例，不得为了照抄示例而修改已经确定的公共接口。

## 5.2 Factory

Factory 负责：

- 创建 Adapter。
- 解析 Provider 配置。
- 检查必要依赖。
- 初始化 HTTP Client。
- 注册 Provider 类型。

Factory 不负责：

- 自动调用模型。
- 自动修改模型能力。
- 自动下载模型。
- 自动发起大额测试请求。

---

# 6. HTTP Client 设计

## 6.1 Client 结构

```go
type Client struct {
    baseURL    *url.URL
    httpClient *http.Client

    credentials CredentialProvider
    config      Config
}
```

## 6.2 HTTP Transport

建议：

```go
transport := &http.Transport{
    Proxy: http.ProxyFromEnvironment,

    DialContext: (&net.Dialer{
        Timeout:   10 * time.Second,
        KeepAlive: 30 * time.Second,
    }).DialContext,

    MaxIdleConns:        100,
    MaxIdleConnsPerHost: 50,
    MaxConnsPerHost:     50,

    IdleConnTimeout:     90 * time.Second,
    TLSHandshakeTimeout: 10 * time.Second,
}
```

配置值必须由统一配置管理提供，不得在多个地方重复定义。

## 6.3 请求 Header

官方 API 请求一般使用：

```http
Authorization: Bearer <API_KEY>
Content-Type: application/json
Accept: application/json
```

部分请求还可以带：

```http
OpenAI-Organization: <ORGANIZATION_ID>
OpenAI-Project: <PROJECT_ID>
```

是否发送 Organization 和 Project Header 应根据实际配置决定。

## 6.4 请求 ID

应保留上游返回的请求标识（例如 `x-request-id`，如果存在），并与 ModelFlow AI 自身 request_id 关联。

建议记录：

```go
type UpstreamMetadata struct {
    RequestID string
    StatusCode int
    ProcessingTime time.Duration
}
```

不得将 OpenAI 上游请求 ID 当作 ModelFlow AI 自己的 request_id。

## 6.5 HTTP 请求安全

必须：

- 使用 Context 控制请求生命周期。
- 限制响应体大小。
- 复用连接。
- 正确关闭 Response Body。
- 不自动跟随不可信重定向。
- 不向非授权域名转发 API Key。
- 校验 BaseURL。
- 不允许用户通过 ExtraHeaders 覆盖 Authorization。
- 处理 TLS 错误。
- 不在日志中记录完整请求 Header。

对于自定义 BaseURL，必须执行 SSRF 和出站网络策略校验。

---

# 7. Models API 与模型发现

## 7.1 获取模型列表

请求：

```http
GET /v1/models
Authorization: Bearer <API_KEY>
```

典型响应：

```json
{
  "object": "list",
  "data": [
    {
      "id": "gpt-example",
      "object": "model",
      "created": 1700000000,
      "owned_by": "openai"
    }
  ]
}
```

以上仅为响应结构示意，实际模型列表及字段以当前账号权限为准。

## 7.2 Go 结构

```go
type ModelsResponse struct {
    Object string      `json:"object"`
    Data   []ModelInfo `json:"data"`
}

type ModelInfo struct {
    ID      string `json:"id"`
    Object  string `json:"object"`
    Created int64  `json:"created"`
    OwnedBy string `json:"owned_by"`
}
```

## 7.3 模型发现接口

```go
func (a *Adapter) ListModels(
    ctx context.Context,
) ([]provider.DiscoveredModel, error) {
    // GET /v1/models
    // 解析模型列表
    // 转换统一结构
    return nil, nil
}
```

## 7.4 模型发现限制

`/v1/models` 返回的模型列表不一定完整代表当前账号的全部可用能力。

必须注意：

1. 模型可见不代表模型一定可调用。
2. 模型可调用不代表支持全部参数。
3. 模型列表不一定包含上下文窗口。
4. 模型列表不一定包含准确价格。
5. 模型列表不一定包含多模态能力。
6. 模型列表不一定包含质量等级。

模型能力必须由 Model Registry 管理，不能只依赖 Models API。

## 7.5 模型注册流程

```text
OpenAI Models API
        |
        v
Model Discovery
        |
        v
字段标准化
        |
        v
Model Registry
        |
        v
能力信息补充
        |
        v
管理员确认
        |
        v
启用模型
```

模型发现不能自动覆盖：

- 已维护的价格。
- 已确认的上下文窗口。
- 模型能力人工校准结果。
- 模型质量基线。
- Router 权重和策略。

---

# 8. Chat Completions 请求转换

## 8.1 上游请求

```http
POST /v1/chat/completions
Content-Type: application/json
Authorization: Bearer <API_KEY>
```

请求示例：

```json
{
  "model": "gpt-example",
  "messages": [
    {
      "role": "system",
      "content": "You are a helpful assistant."
    },
    {
      "role": "user",
      "content": "你好"
    }
  ],
  "stream": false,
  "temperature": 0.7
}
```

## 8.2 请求结构

```go
type ChatCompletionRequest struct {
    Model string `json:"model"`

    Messages []Message `json:"messages"`

    Stream bool `json:"stream,omitempty"`

    Temperature *float64 `json:"temperature,omitempty"`

    TopP *float64 `json:"top_p,omitempty"`

    MaxTokens *int `json:"max_tokens,omitempty"`

    MaxCompletionTokens *int `json:"max_completion_tokens,omitempty"`

    Stop any `json:"stop,omitempty"`

    PresencePenalty *float64 `json:"presence_penalty,omitempty"`

    FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`

    Seed *int64 `json:"seed,omitempty"`

    Tools []Tool `json:"tools,omitempty"`

    ToolChoice any `json:"tool_choice,omitempty"`

    ResponseFormat json.RawMessage `json:"response_format,omitempty"`

    User string `json:"user,omitempty"`
}
```

正式实现应根据当前 API 和模型支持情况维护字段清单，不应无限制地接受任意 JSON 参数。

## 8.3 参数映射

| ModelFlow 内部参数 | OpenAI 参数 | 说明 |
|---|---|---|
| model | model | 上游模型名 |
| messages | messages | 消息 |
| temperature | temperature | 采样温度 |
| top_p | top_p | 核采样 |
| max_tokens | max_tokens | 兼容旧接口，需检查模型支持情况 |
| max_completion_tokens | max_completion_tokens | 适用模型使用 |
| stop | stop | 停止序列 |
| presence_penalty | presence_penalty | 存在惩罚 |
| frequency_penalty | frequency_penalty | 频率惩罚 |
| seed | seed | 支持时使用 |
| tools | tools | 工具定义 |
| tool_choice | tool_choice | 工具选择策略 |
| response_format | response_format | JSON 输出控制 |

## 8.4 参数兼容策略

部分模型不支持部分参数。

处理规则：

1. Model Registry 必须维护模型参数能力。
2. Adapter 只能发送已确认支持的参数。
3. 不支持的必需参数应返回明确错误。
4. 不允许静默删除用户明确要求的参数。
5. 可选参数的降级必须经过明确策略授权。
6. 每次调用应记录实际使用的参数摘要。
7. 不得将内部参数未经映射直接转发到 OpenAI API。

## 8.5 System 与 Developer 消息

必须保持消息角色语义。

禁止：

- 无条件将 Developer 合并到 System。
- 将 System 与 User 合并。
- 删除空消息但不记录转换结果。
- 重排消息顺序。
- 将不同 Role 的消息拼接。

如果目标接口或模型不支持某个角色，应通过模型能力检查或明确的兼容规则处理。

---

# 9. Tool Calling

## 9.1 工具请求

示例：

```json
{
  "model": "gpt-example",
  "messages": [
    {
      "role": "user",
      "content": "查询北京天气"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "获取指定城市天气",
        "parameters": {
          "type": "object",
          "properties": {
            "city": {
              "type": "string"
            }
          },
          "required": ["city"],
          "additionalProperties": false
        },
        "strict": true
      }
    }
  ]
}
```

具体 Schema 限制应根据 OpenAI Structured Outputs 和 Function Calling 文档校验。

## 9.2 Tool Choice

需要支持：

- `auto`
- `none`
- `required`
- 指定工具

内部统一 ToolChoice 应转换为上游对应结构。

## 9.3 工具调用响应

示例：

```json
{
  "id": "chatcmpl-example",
  "object": "chat.completion",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "tool_calls": [
          {
            "id": "call_example",
            "type": "function",
            "function": {
              "name": "get_weather",
              "arguments": "{\"city\":\"北京\"}"
            }
          }
        ]
      },
      "finish_reason": "tool_calls"
    }
  ]
}
```

转换为统一内部 ToolCall 时必须保留：

- Tool Call ID。
- Function Name。
- Arguments。
- Call Index。
- 原始关联信息（如需要审计）。

## 9.4 工具执行边界

OpenAI Adapter 只负责工具协议转换，不负责执行工具。

工具执行由 Application 的 Tool Execution Layer 负责。

必须避免：

- Adapter 直接执行系统命令。
- Adapter 直接访问任意 URL。
- Adapter 直接执行数据库操作。
- 因模型请求超时重复执行有副作用工具。

## 9.5 Tool Call 流式处理

需要支持：

- Tool Call ID。
- Function Name。
- Arguments 增量片段。
- 多个 Tool Call。
- Tool Call Index。
- 最终 Finish Reason。

不能假设每个流式 Chunk 都包含完整工具调用。

---

# 10. Structured Outputs 与 JSON Mode

## 10.1 JSON Mode

示例：

```json
{
  "type": "json_object"
}
```

## 10.2 Structured Outputs

示例：

```json
{
  "type": "json_schema",
  "json_schema": {
    "name": "result_schema",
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
```

## 10.3 转换要求

必须：

1. 保留 Schema。
2. 校验 Schema。
3. 根据模型能力判断是否支持。
4. 不擅自修改用户 Schema。
5. 保留 strict 等约束。
6. 对上游不支持的结构返回明确错误。

## 10.4 输出验证

即使上游声明支持 Structured Outputs，ModelFlow AI 仍应根据业务配置决定是否进行本地 JSON Schema 验证。

验证失败时：

- 返回质量验证结果。
- 由 Application 决定是否升级模型。
- Quality 模块不直接发起重试。
- 不允许 Adapter 自行修复用户输出。

---

# 11. 多模态请求

## 11.1 图片输入

内部消息不能只使用简单字符串表示。

建议统一结构：

```go
type MessageContentPart struct {
    Type string

    Text string

    ImageURL *ImageURLContent
}

type ImageURLContent struct {
    URL    string
    Detail string
}
```

支持的图片内容应按具体 OpenAI 模型和接口要求转换。

## 11.2 图片处理规则

- 支持 URL 图片输入时必须进行安全校验。
- Base64 图片必须限制大小。
- 不允许无限制下载远程图片。
- 不允许通过图片 URL 形成 SSRF。
- 图片内容不写入普通日志。
- 不支持 Vision 的模型不得接收图片请求。

如果图片 URL 需要由 ModelFlow AI 服务端下载，应通过独立、安全的媒体处理模块完成，不应在 Adapter 中直接任意抓取 URL。

## 11.3 音频与视频

第一阶段预留统一多模态扩展接口：

```go
type Modality string

const (
    ModalityText  Modality = "text"
    ModalityImage Modality = "image"
    ModalityAudio Modality = "audio"
    ModalityVideo Modality = "video"
)
```

音频和视频不纳入第一阶段 Chat Adapter 完整验收范围。

后续应根据具体 API 类型建立独立 Adapter 或专门的协议子模块，避免将不同媒体任务强行抽象为普通 Chat 消息。

---

# 12. 非流式响应转换

## 12.1 响应示例

```json
{
  "id": "chatcmpl-example",
  "object": "chat.completion",
  "created": 1700000000,
  "model": "gpt-example",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "你好，有什么可以帮助你的？"
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 20,
    "completion_tokens": 30,
    "total_tokens": 50
  }
}
```

## 12.2 内部响应结构

```go
type ChatCompletionResponse struct {
    ID      string   `json:"id"`
    Object  string   `json:"object"`
    Created int64    `json:"created"`
    Model   string   `json:"model"`

    Choices []Choice `json:"choices"`

    Usage *Usage `json:"usage,omitempty"`
}

type Choice struct {
    Index        int      `json:"index"`
    Message      Message  `json:"message"`
    FinishReason *string  `json:"finish_reason"`
}

type Usage struct {
    PromptTokens     int64 `json:"prompt_tokens"`
    CompletionTokens int64 `json:"completion_tokens"`
    TotalTokens      int64 `json:"total_tokens"`
}
```

## 12.3 Finish Reason 映射

| OpenAI Finish Reason | 内部结束原因 |
|---|---|
| stop | stop |
| length | length |
| tool_calls | tool_calls |
| content_filter | content_filter |
| null | 未完成或未知 |

不能将所有 Finish Reason 都映射成 `stop`。

## 12.4 Usage 转换

```go
func ConvertUsage(
    usage *Usage,
) provider.UsageResult {
    if usage == nil {
        return provider.UsageResult{
            Source: provider.UsageSourceUnknown,
            IsEstimated: true,
        }
    }

    return provider.UsageResult{
        PromptTokens: usage.PromptTokens,
        CompletionTokens: usage.CompletionTokens,
        TotalTokens: usage.TotalTokens,
        Source: provider.UsageSourceProvider,
        IsEstimated: false,
    }
}
```

正式实现还需要验证：

- Token 数不能为负数。
- TotalTokens 与分项统计不一致时如何处理。
- Usage 缺失时标记 unknown。
- 不得把缺失统计默认认定为零成本。

如果 API 返回更详细的输入、输出 Token 细分信息，应在统一 UsageResult 扩展字段中保留，不得丢失可用于成本核算的信息。

---

# 13. 流式响应

## 13.1 SSE 格式

OpenAI Chat Completions Streaming 使用 Server-Sent Events。

典型响应：

```text
data: {"id":"chatcmpl-example","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"你"},"finish_reason":null}]}

data: {"id":"chatcmpl-example","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"好"},"finish_reason":null}]}

data: {"id":"chatcmpl-example","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: [DONE]
```

## 13.2 Stream Reader

建议：

```go
type OpenAIStream struct {
    body io.ReadCloser

    reader *bufio.Reader

    closed atomic.Bool

    usage *provider.UsageResult
}
```

必须支持：

- `data:` 解析。
- 空行分隔。
- 多行数据处理。
- `[DONE]` 结束标志。
- JSON 解码。
- Tool Call 增量解析。
- Usage 提取。
- Context 取消。
- Close 幂等。
- 上游错误事件。

## 13.3 StreamEvent 转换

| OpenAI 字段 | ModelFlow 字段 |
|---|---|
| id | ResponseID |
| model | Model |
| choices[].index | ChoiceIndex |
| delta.content | Delta.Content |
| delta.tool_calls | Delta.ToolCalls |
| finish_reason | FinishReason |
| usage | Usage |

## 13.4 Usage 处理

流式请求必须尽可能请求上游提供最终 Usage。

如果当前 API 和模型支持，应使用相应的流式 Usage 选项。

但不能假设所有模型和接口都能在流式结束时返回完整 Usage。

处理规则：

- 收到 Usage：按 Provider 精确统计。
- 未收到 Usage：标记 unknown。
- 可以使用 Tokenizer 估算时，标记 estimated。
- 不得重复结算。
- Usage 不完整时标记 partial。

## 13.5 流式错误

建连之前发生错误，可以返回正常 HTTP 错误响应。

HTTP 200 已经发送后，不能再修改 HTTP Status Code。

必须根据 OpenAI SSE 协议约定发送错误事件，或者结束连接并记录错误。

严禁：

- 已经输出内容后切换另一个模型拼接。
- 将上游异常当作正常完成。
- 在没有 `[DONE]` 的情况下无条件标记成功。
- 忽略客户端断连。

客户端断连后：

1. 取消请求 Context。
2. 关闭上游 Response Body。
3. 停止解析。
4. 释放并发资源。
5. 记录部分输出状态。
6. 处理已产生但未获取 Usage 的成本核算。

---

# 14. Responses API 扩展设计

## 14.1 设计原则

Responses API 与 Chat Completions API 存在协议和语义差异。

不能简单地将：

```text
POST /v1/responses
```

当成：

```text
POST /v1/chat/completions
```

的别名。

Responses API 具有独立的输入结构、输出项、工具调用和事件体系。

## 14.2 内部协议接口

建议：

```go
type OpenAIProtocolAdapter interface {
    Chat(
        ctx context.Context,
        request *provider.ChatRequest,
    ) (*provider.ChatResponse, error)

    ChatStream(
        ctx context.Context,
        request *provider.ChatRequest,
    ) (provider.Stream, error)
}
```

具体实现：

```text
OpenAI Adapter
    |
    +---- ChatCompletionsProtocol
    |
    +---- ResponsesProtocol
```

## 14.3 Responses 转换原则

必须处理：

- input。
- instructions。
- output。
- output_text。
- function_call。
- function_call_output。
- response status。
- incomplete details。
- usage。
- stream events。

具体字段必须以当前 Responses API 官方文档为准。

## 14.4 第一阶段要求

第一阶段：

- 预留独立协议接口。
- Model Registry 记录协议能力。
- 不将 Responses API 标记为已完整支持。
- Chat Completions 功能验收不依赖 Responses API。

Responses API 应作为独立 P1 开发任务完成后再开放。

---

# 15. 健康检查

## 15.1 检查策略

可以使用：

```http
GET /v1/models
```

验证：

- Base URL 可访问。
- API Key 有效。
- 当前账号能够访问模型列表。

健康检查不得执行高成本模型推理。

## 15.2 健康状态

建议：

```go
type HealthStatus struct {
    State       provider.HealthState
    LatencyMS   int64
    CheckedAt   time.Time
    ErrorCode   string
    Message     string
}
```

## 15.3 健康状态规则

| 场景 | 状态 |
|---|---|
| API 正常，模型列表可访问 | Healthy |
| 网络超时 | Unhealthy |
| DNS 失败 | Unhealthy |
| API Key 无效 | Unhealthy |
| API Key 权限不足 | Degraded 或 Unhealthy |
| 上游 429 | Degraded |
| 上游 5xx | Degraded 或 Unhealthy |

单次失败不能直接将 Provider 永久禁用。

健康检查结果由 Health Manager 统一管理。

---

# 16. 错误映射

## 16.1 错误分类

| 上游情况 | ModelFlow 错误码 | HTTP |
|---|---|---:|
| API Key 缺失 | AUTH_MISSING_CREDENTIALS | 401 |
| API Key 无效 | PROVIDER_AUTH_FAILED | 502 或按管理接口映射 |
| API Key 过期或撤销 | PROVIDER_AUTH_FAILED | 502 |
| 权限不足 | PROVIDER_REQUEST_REJECTED | 502 |
| 请求参数错误 | REQ_INVALID_FIELD | 400 |
| 模型不存在 | MODEL_NOT_FOUND | 404 |
| 模型不支持参数 | MODEL_CAPABILITY_UNSUPPORTED | 422 |
| Rate Limit | PROVIDER_RATE_LIMITED | 429 |
| 上游过载 | PROVIDER_OVERLOADED | 503 |
| 上游超时 | PROVIDER_TIMEOUT | 504 |
| 上游服务错误 | PROVIDER_UNAVAILABLE | 502 或 503 |
| 无效响应 | PROVIDER_BAD_RESPONSE | 502 |
| 本地 Context 取消 | SYS_CANCELED | 按取消语义处理 |

上表中的 HTTP Status 是对 ModelFlow 外部请求的建议映射，不代表直接透传 OpenAI 上游状态码。

## 16.2 错误响应解析

应解析上游错误中的安全字段：

```go
type OpenAIErrorResponse struct {
    Error OpenAIError `json:"error"`
}

type OpenAIError struct {
    Message string `json:"message"`

    Type string `json:"type"`

    Param string `json:"param"`

    Code string `json:"code"`
}
```

映射时：

- 保留上游错误类别。
- 保留经过清洗的上游错误码。
- 生成 ModelFlow 稳定错误码。
- 不直接将上游 Message 原样暴露给客户端。
- 不回显 API Key、Prompt 或内部配置。

## 16.3 429 处理

上游可能通过响应 Header 提供 `Retry-After` 或其他限流信息。

Adapter 必须：

1. 解析可用重试时间。
2. 限制最大等待时间。
3. 将重试信息传递给统一 RetryPolicy。
4. 不在 Adapter 内部自行无限重试。
5. 将失败尝试纳入成本和调用记录。

## 16.4 重试职责

遵循 MF-03-009：

- Adapter 负责识别错误。
- Application 负责决定是否重试。
- RetryExecutor 负责执行有限重试。
- Router 负责选择下一候选模型。
- Quality 负责评估结果，不负责触发重试。

有副作用的工具调用不得无条件重试。

---

# 17. 超时、取消和并发

## 17.1 超时类型

至少区分：

| 超时类型 | 建议初始值 | 说明 |
|---|---:|---|
| 连接超时 | 10 秒 | 建立 TCP 连接 |
| TLS 超时 | 10 秒 | TLS 握手 |
| 首 Token 超时 | 60 秒 | 等待首个可见内容 |
| 非流式请求超时 | 180 秒 | 整体请求 |
| 流式请求超时 | 由 Request Deadline 控制 | 允许长时间流式输出 |
| 健康检查超时 | 5 秒 | 不执行推理 |

以上均为初始建议值，应由统一配置控制，并根据模型和业务场景调整。

## 17.2 Context 取消

必须保证：

```go
req, err := http.NewRequestWithContext(
    ctx,
    http.MethodPost,
    endpoint,
    body,
)
```

当客户端取消：

- 停止上游请求。
- 关闭响应体。
- 停止流解析。
- 释放并发槽位。
- 结束相关 Goroutine。

## 17.3 并发控制

建议使用统一 Provider 并发控制器。

维度：

- Provider 级。
- Model 级。
- Tenant 级。

Adapter 不应自己维护与 Budget、Router 重复的并发计数系统。

并发不足时应返回统一限流或资源繁忙错误。

---

# 18. 成本与 Usage 集成

## 18.1 Usage 数据来源

优先级：

1. OpenAI Provider 返回的 Usage。
2. 模型专属 Tokenizer。
3. 通用估算。

必须记录：

- UsageSource。
- IsEstimated。
- PromptTokens。
- CompletionTokens。
- TotalTokens。
- 缓存 Token（上游返回时）。
- 其他可计费 Token 分类（上游返回时）。

## 18.2 价格管理

OpenAI Adapter 不负责价格计算。

价格由 Cost 模块维护。

必须区分：

- 输入 Token 价格。
- 输出 Token 价格。
- 缓存输入 Token 价格。
- 其他特殊计费项目。
- 生效时间。
- 价格版本。

不得将价格写死在 Adapter 代码中。

## 18.3 成本结算

流程：

```text
Application
    |
    v
Budget Reserve
    |
    v
OpenAI Adapter
    |
    v
OpenAI API
    |
    v
Usage Result
    |
    v
Cost Calculation
    |
    v
Budget Commit
```

如果请求已经发出但 Usage 未知：

- 不得直接记为零成本。
- 标记成本 unknown 或 estimated。
- 按账本核对流程处理。
- 不得因重试而漏记前一次调用费用。

---

# 19. 安全要求

## 19.1 API Key 安全

- Secret 加密存储。
- API Key 运行时按需读取。
- 日志脱敏。
- 错误脱敏。
- 前端不返回完整密钥。
- 密钥更新有审计记录。
- 不同租户之间严格隔离。

## 19.2 Base URL 安全

默认只允许配置经过授权的 OpenAI API 地址。

如果允许自定义 Base URL：

- 必须启用 SSRF 防护。
- 校验 DNS 解析结果。
- 限制重定向。
- 禁止访问云元数据地址。
- 禁止任意 Header 转发。
- 禁止向未授权域名发送 API Key。

## 19.3 Prompt 与响应安全

- 不在普通日志保存完整 Prompt。
- 不记录图片 Base64。
- 不记录敏感工具参数。
- 不将模型输出直接执行。
- 不信任模型返回的 Tool Call 参数。
- 工具参数必须由 Application 校验 Schema 和权限。

## 19.4 数据隐私

云端 OpenAI 调用必须遵循 ModelFlow AI 用户配置的隐私策略。

Router 选择模型前必须检查：

- 数据是否允许发送到云端。
- 是否允许使用该 Provider。
- 是否存在租户级限制。
- 是否需要脱敏或拒绝发送。

---

# 20. 日志与监控

## 20.1 日志字段

建议：

```json
{
  "provider_type": "openai",
  "provider_id": "provider_xxx",
  "model_id": "model_xxx",
  "upstream_model": "gpt-example",
  "request_id": "req_xxx",
  "attempt_id": "attempt_xxx",
  "upstream_request_id": "upstream_xxx",
  "latency_ms": 1234,
  "prompt_tokens": 100,
  "completion_tokens": 200,
  "usage_source": "provider",
  "status": "success"
}
```

## 20.2 指标

```text
openai_requests_total
openai_errors_total
openai_latency_seconds
openai_stream_active
openai_first_token_latency_seconds
openai_prompt_tokens_total
openai_completion_tokens_total
openai_usage_unknown_total
openai_rate_limit_total
openai_timeout_total
openai_upstream_5xx_total
```

指标标签不能直接使用无限制的用户输入，避免高基数问题。

---

# 21. 测试设计

## 21.1 单元测试

| 编号 | 测试内容 | 预期 |
|---|---|---|
| OPENAI-UT-001 | Adapter 初始化 | 成功 |
| OPENAI-UT-002 | 缺少 API Key | 明确报错 |
| OPENAI-UT-003 | 非法 Base URL | 配置错误 |
| OPENAI-UT-004 | Chat 请求转换 | 正确 |
| OPENAI-UT-005 | Message 转换 | Role 保留 |
| OPENAI-UT-006 | 参数映射 | 正确 |
| OPENAI-UT-007 | Tool Calling 转换 | 正确 |
| OPENAI-UT-008 | Structured Outputs | Schema 保留 |
| OPENAI-UT-009 | 图片输入 | 能力正确检查 |
| OPENAI-UT-010 | 响应解析 | 正确 |
| OPENAI-UT-011 | Finish Reason | 正确 |
| OPENAI-UT-012 | Usage 解析 | 正确 |
| OPENAI-UT-013 | Usage 缺失 | 标记 unknown |
| OPENAI-UT-014 | SSE 解析 | 正确 |
| OPENAI-UT-015 | Tool Call Stream | 增量正确 |
| OPENAI-UT-016 | `[DONE]` | 正确结束 |
| OPENAI-UT-017 | 429 错误 | 正确映射 |
| OPENAI-UT-018 | 401 错误 | 凭据错误映射 |
| OPENAI-UT-019 | 500 错误 | 正确映射 |
| OPENAI-UT-020 | Context 取消 | 及时退出 |
| OPENAI-UT-021 | 超大响应 | 安全拒绝 |
| OPENAI-UT-022 | Close | 幂等 |

## 21.2 Mock 测试

使用 `httptest.Server` 模拟：

- `/v1/models` 正常返回。
- `/v1/models` 返回 401。
- Chat 正常响应。
- Chat 返回 400。
- Chat 返回 429。
- Chat 返回 500。
- Chat 超时。
- SSE 正常输出。
- SSE 中途断开。
- SSE 返回错误事件。
- Tool Call 增量输出。
- Usage 缺失。
- 超大响应体。
- 非 JSON 响应。

## 21.3 真实 API 集成测试

真实 API 测试必须通过独立环境变量提供 API Key：

```bash
export OPENAI_API_KEY="..."
```

测试要求：

- 不提交真实 API Key 到 Git。
- 不在 CI 日志输出 API Key。
- 控制测试调用次数和预算。
- 使用低成本测试模型。
- 对测试产生的费用进行记录。
- 默认不执行真实 API 集成测试，需显式启用。

---

# 22. AI 编程工具执行任务书

## 22.1 总体任务

实现 ModelFlow AI 的 OpenAI Provider Adapter。

要求：

- 遵循 MF-04-001。
- 使用现有 Provider 接口。
- 使用现有 Secret Manager。
- 使用统一 AppError。
- 使用统一 UsageResult。
- 使用统一 Stream 接口。
- 使用统一 Health Manager。
- 使用统一 Cost 和 Budget 模块。
- 不修改 Gateway 对外协议。
- 不将 OpenAI 专有逻辑泄漏到 Application。
- 支持 Linux Docker 和 Windows。

## 22.2 任务一：基础结构

实现：

- Adapter。
- Factory。
- Config。
- Client。
- Secret 注入。
- HTTP Transport。
- 初始化与关闭。

验收：

- 能正常创建 Provider。
- API Key 安全注入。
- HTTP Client 可复用。
- 配置校验完整。
- 不存在明文密钥日志。

## 22.3 任务二：模型发现

实现：

- Models API。
- ModelInfo 转换。
- DiscoveredModel 转换。
- 模型注册辅助接口。

验收：

- 能获取模型列表。
- 模型能力不被错误推断。
- 不覆盖人工维护的能力和价格。

## 22.4 任务三：非流式 Chat

实现：

- Request Converter。
- Message Converter。
- Parameter Converter。
- Tool Calling。
- JSON Mode。
- Structured Outputs。
- Response Converter。
- Usage Converter。

验收：

- 正常 Chat 可运行。
- 多消息顺序不变。
- Role 语义不变。
- Tool Schema 不丢失。
- Usage 正确。

## 22.5 任务四：流式 Chat

实现：

- SSE Reader。
- SSE Parser。
- StreamEvent Converter。
- Tool Call Delta。
- Usage 处理。
- Context 取消。
- Close。

验收：

- 能逐块输出。
- `[DONE]` 正确处理。
- Tool Call 增量正确。
- 流式错误不伪装成功。
- 不发生 Goroutine 泄漏。

## 22.6 任务五：错误处理

实现：

- OpenAI Error Parser。
- Provider Error Mapper。
- Retry-After Parser。
- Timeout Mapping。
- Authentication Error Mapping。

验收：

- 401、403、429、5xx 正确分类。
- 不暴露 API Key。
- 不在 Adapter 中隐式重试。
- 上游请求 ID 可以关联。

## 22.7 任务六：Responses API 预留

实现：

- 协议接口。
- Protocol Registry。
- Model Capability 字段。
- 独立测试结构。

第一阶段允许不实现完整 Responses API，但不得错误标记为已支持。

## 22.8 任务七：测试与文档

执行：

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./internal/provider/adapter/openai/...
```

交付：

- 完整源码。
- 单元测试。
- Mock 测试。
- 集成测试说明。
- 配置示例。
- README。
- 已知限制。
- 验收报告。

---

# 23. Definition of Done

## 23.1 功能验收

- [ ] OpenAI Provider 可以注册。
- [ ] Secret Manager 能提供 API Key。
- [ ] Base URL 配置可用。
- [ ] Models API 可用。
- [ ] 非流式 Chat 可用。
- [ ] 流式 Chat 可用。
- [ ] Tool Calling 可用。
- [ ] JSON Mode 可用。
- [ ] Structured Outputs 可用。
- [ ] Usage 可解析。
- [ ] Finish Reason 可解析。
- [ ] 健康检查可用。
- [ ] 错误码符合统一规范。

## 23.2 稳定性验收

- [ ] HTTP Client 复用。
- [ ] 支持超时。
- [ ] 支持 Context 取消。
- [ ] 支持并发请求。
- [ ] 流式资源正确释放。
- [ ] 上游断连正确处理。
- [ ] 无明显 Goroutine 泄漏。
- [ ] Race 测试通过。

## 23.3 安全验收

- [ ] API Key 加密保存。
- [ ] API Key 不出现在日志。
- [ ] 自定义 Base URL 有 SSRF 防护。
- [ ] 响应体大小受限。
- [ ] ExtraHeaders 有白名单。
- [ ] 不执行 Tool Call。
- [ ] 不记录完整 Prompt。
- [ ] 多租户数据隔离。

## 23.4 工程验收

- [ ] Go 单元测试通过。
- [ ] Mock 测试通过。
- [ ] Linux Docker 构建通过。
- [ ] Windows 编译通过。
- [ ] README 完整。
- [ ] 配置文档完整。
- [ ] 没有核心 TODO。
- [ ] 没有空实现冒充完成。

---

# 24. 后续扩展

后续可以增加：

1. Responses API 完整支持。
2. Embeddings API。
3. 音频输入和输出。
4. 视频输入。
5. Batch API。
6. Files API。
7. Fine-tuning 管理。
8. 更丰富的模型能力发现。
9. 模型价格自动同步。
10. 上游模型状态和可用性分析。

扩展功能应使用独立协议模块，避免不断扩大基础 Chat Adapter 的职责。

---

# 25. 最终交付要求

最终提交必须包含：

| 交付物 | 要求 |
|---|---|
| OpenAI Adapter | 完整可运行 |
| Factory | 可注册 |
| HTTP Client | 可复用 |
| Secret 注入 | 安全 |
| Models API | 可用 |
| Chat Completions | 可用 |
| Streaming | 可用 |
| Tool Calling | 可用 |
| Structured Outputs | 可用 |
| Usage 解析 | 可用 |
| 错误映射 | 符合统一规范 |
| 健康检查 | 可用 |
| 单元测试 | 完整 |
| Mock 测试 | 完整 |
| 集成测试 | 有运行说明 |
| README | 完整 |
| 验收报告 | 明确结果 |

最终目标是让 OpenAI 成为 ModelFlow AI 中一个标准化 Provider，而不是在 Application 中为 OpenAI 编写一套特殊调用逻辑。

**必须保证：未来增加 DeepSeek、其他 OpenAI Compatible Provider 或新的云端模型服务时，不需要修改 OpenAI Adapter 的核心职责，也不需要修改 ModelFlow AI 的统一 Gateway 协议。**