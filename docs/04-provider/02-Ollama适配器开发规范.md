# MF-04-002 Ollama Provider Adapter 详细设计与开发任务书

- **文档编号**：MF-04-002
- **文档名称**：Ollama Provider Adapter 详细设计与开发任务书
- **版本**：V1.0
- **所属项目**：ModelFlow AI
- **所属模块**：Provider
- **适用阶段**：第一阶段 P0
- **目标读者**：Go 后端开发人员、AI 编程工具、测试人员
- **技术栈**：Go
- **目标部署环境**：Linux Docker、Windows
- **上游服务**：Ollama
- **文档依据**：MF-04-001 Provider 插件架构与适配器开发规范

---

# 1. 项目背景与开发目标

## 1.1 开发背景

ModelFlow AI 需要通过统一 Gateway 接入不同 AI 模型服务，并通过 Router 根据任务能力、质量、成本、延迟、可靠性、隐私和预算等因素选择合适模型。

Ollama 是第一阶段需要支持的重要 Provider，主要用于接入用户本地或私有网络部署的开源模型。

典型部署结构：

```text
Windows / Linux
       |
       v
ModelFlow AI
       |
       v
Provider Manager
       |
       v
Ollama Adapter
       |
       | HTTP API
       v
Ollama Server
       |
       v
本地模型
       |
       +-- Qwen
       +-- Llama
       +-- DeepSeek
       +-- Gemma
       +-- Mistral
       +-- 其他 Ollama 支持的模型
```

Ollama Adapter 负责屏蔽 Ollama API 与 ModelFlow AI 内部统一模型调用接口之间的差异。

## 1.2 开发目标

完成 Ollama Adapter 后，ModelFlow AI 必须能够：

1. 添加一个 Ollama Provider。
2. 配置 Ollama Base URL。
3. 测试 Ollama 服务连接。
4. 获取 Ollama 已安装模型列表。
5. 注册 Ollama 模型到 Model Registry。
6. 调用指定模型执行 Chat。
7. 支持非流式调用。
8. 支持流式调用。
9. 支持工具调用能力（以实际模型和 Ollama 版本支持情况为准）。
10. 支持 JSON 格式输出。
11. 获取 Token Usage。
12. 获取模型运行信息。
13. 检查 Ollama 服务健康状态。
14. 正确处理模型不存在、服务未启动、模型加载超时等异常。
15. 支持请求取消和超时。
16. 支持多并发调用。
17. 将调用结果统一转换为 ModelFlow AI 内部 ChatResponse。

## 1.3 第一阶段功能边界

| 功能 | 第一阶段要求 | 优先级 |
|---|---|---|
| Provider 初始化 | 必须 | P0 |
| Base URL 配置 | 必须 | P0 |
| 服务连接测试 | 必须 | P0 |
| 模型列表发现 | 必须 | P0 |
| 模型详情查询 | 必须 | P0 |
| 非流式 Chat | 必须 | P0 |
| 流式 Chat | 必须 | P0 |
| Usage 解析 | 必须 | P0 |
| 错误映射 | 必须 | P0 |
| 健康检查 | 必须 | P0 |
| Context 取消 | 必须 | P0 |
| JSON 输出 | 能力允许时支持 | P0 |
| Tool Calling | 能力允许时支持 | P0 |
| 图片输入 | 按模型能力支持 | P1 |
| Embeddings | 预留接口，后续实现 | P2 |
| 模型拉取 | 管理功能，后续实现 | P2 |
| 模型删除 | 管理功能，后续实现 | P2 |
| GPU 监控 | 后续扩展 | P2 |

注意：Ollama 的模型能力取决于具体模型、模型模板、Ollama 版本和 API 实现，不能将 Provider 级别的能力等同于每个模型的能力。

---

# 2. Ollama API 接口范围

## 2.1 API 基础地址

Ollama 默认服务地址：

```text
http://localhost:11434
```

常用 API：

| API | 方法 | 用途 | 第一阶段 |
|---|---|---|---|
| `/api/version` | GET | 获取 Ollama 版本 | 必须 |
| `/api/tags` | GET | 获取本地模型列表 | 必须 |
| `/api/show` | POST | 获取模型详情 | 必须 |
| `/api/chat` | POST | Chat 对话 | 必须 |
| `/api/generate` | POST | 文本生成 | 可选 |
| `/api/ps` | GET | 查看当前加载模型 | P1 |
| `/api/embed` | POST | 生成 Embedding | P2 |
| `/api/pull` | POST | 下载模型 | P2 |
| `/api/delete` | DELETE | 删除模型 | P2 |

第一阶段以 `/api/chat` 作为主要模型调用接口。

不要为了兼容不同用途而在第一阶段把 `/api/generate` 和 `/api/chat` 混成一个不明确的内部接口。

## 2.2 Ollama API 文档依据

官方接口文档：

- API 文档：https://docs.ollama.com/api
- Chat API：https://docs.ollama.com/api/chat
- List Models：https://docs.ollama.com/api/tags
- Show Model：https://docs.ollama.com/api/show
- Version：https://docs.ollama.com/api/version

实现时应以当前部署版本和官方 API 文档为准。

对于不同 Ollama 版本存在的字段差异，采用兼容解析策略，不允许因为某个非关键字段缺失而导致整个 Adapter 无法使用。

## 2.3 API 兼容策略

必须考虑：

- Ollama 不同版本之间的字段差异。
- 不同模型返回的元数据差异。
- 某些模型不支持工具调用。
- 某些模型不支持 JSON Schema 输出。
- 部分模型的 Usage 字段不完整。
- 部分模型可能不返回完整运行时间。
- 流式和非流式响应字段可能存在差异。

不得假设所有 Ollama 版本都具有完全相同的响应结构。

---

# 3. Ollama Provider 配置设计

## 3.1 Provider 配置结构

建议内部配置结构：

```go
package ollama

type Config struct {
    BaseURL string `json:"base_url"`

    TimeoutSeconds int `json:"timeout_seconds"`

    ConnectTimeoutSeconds int `json:"connect_timeout_seconds"`

    MaxIdleConns int `json:"max_idle_conns"`

    MaxConnsPerHost int `json:"max_conns_per_host"`

    MaxResponseBytes int64 `json:"max_response_bytes"`

    KeepAlive string `json:"keep_alive"`

    DefaultContextWindow int64 `json:"default_context_window"`

    EnableModelDiscovery bool `json:"enable_model_discovery"`

    AllowPrivateNetwork bool `json:"allow_private_network"`

    ExtraHeaders map[string]string `json:"extra_headers"`
}
```

说明：

1. BaseURL 默认可以设置为 `http://localhost:11434`，但实际运行时必须根据 ModelFlow AI 的部署拓扑配置。
2. TimeoutSeconds 是默认请求超时。
3. ConnectTimeoutSeconds 控制连接建立超时。
4. KeepAlive 对应 Ollama 请求中的 keep_alive 参数，具体格式应按 Ollama API 支持情况处理。
5. DefaultContextWindow 仅用于未能获得可靠上下文窗口时的管理员兜底配置。
6. EnableModelDiscovery 控制是否允许模型发现。
7. AllowPrivateNetwork 是部署安全策略的一部分，不允许普通租户随意覆盖全局 SSRF 策略。
8. ExtraHeaders 必须使用白名单，不允许覆盖 Host、Authorization、Connection 等受保护 Header。

## 3.2 配置示例

```json
{
  "base_url": "http://127.0.0.1:11434",
  "timeout_seconds": 180,
  "connect_timeout_seconds": 5,
  "max_idle_conns": 20,
  "max_conns_per_host": 20,
  "max_response_bytes": 10485760,
  "keep_alive": "5m",
  "default_context_window": 8192,
  "enable_model_discovery": true,
  "allow_private_network": true,
  "extra_headers": {}
}
```

以上只是本地部署示例。

如果 ModelFlow AI 使用 Docker Compose，而 Ollama 部署在宿主机或另一个容器中，不能直接假设 `127.0.0.1:11434` 可以访问。

例如：

```text
Docker Compose:
    modelflow-api
    ollama

正确连接地址通常为：
    http://ollama:11434
```

如果 Ollama 运行在宿主机，则需要使用适合当前操作系统和 Docker 网络的宿主机访问地址。

Windows、Linux 和 Docker 的地址解析方式必须在部署文档中分别说明。

## 3.3 配置校验

初始化时至少验证：

- BaseURL 不为空。
- BaseURL 必须为 http 或 https。
- URL 不得包含用户名和密码。
- URL 不得包含非法端口。
- TimeoutSeconds 必须大于 0。
- MaxResponseBytes 必须大于 0。
- MaxIdleConns 不得为负数。
- MaxConnsPerHost 不得为负数。
- ExtraHeaders 不得包含受保护 Header。
- 默认上下文窗口不得为负数。

配置非法时返回明确错误，不允许静默使用危险默认值。

---

# 4. Ollama Adapter 目录结构

建议实现：

```text
internal/provider/adapter/ollama/
├── adapter.go
├── factory.go
├── config.go
├── client.go
├── endpoints.go
│
├── request/
│   ├── chat.go
│   └── common.go
│
├── response/
│   ├── chat.go
│   ├── stream.go
│   ├── tags.go
│   ├── show.go
│   └── version.go
│
├── converter/
│   ├── request.go
│   ├── response.go
│   ├── message.go
│   ├── tools.go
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

如果项目现有目录结构不同，可以调整，但必须保持：

- Adapter 主体。
- HTTP Client。
- Request Converter。
- Response Converter。
- Stream Parser。
- Model Discovery。
- Health Check。
- Error Mapper。

这些职责清晰分离。

---

# 5. Ollama Adapter 接口实现

## 5.1 Adapter 定义

```go
package ollama

import (
    "context"

    "modelflow/internal/provider"
)

type Adapter struct {
    config Config
    client *Client
}

func (a *Adapter) Type() provider.ProviderType {
    return provider.ProviderOllama
}

func (a *Adapter) Initialize(
    ctx context.Context,
    config provider.ProviderConfig,
) error {
    // 解析 Provider 配置
    // 校验 Base URL
    // 初始化 HTTP Client
    // 验证安全策略
    return nil
}

func (a *Adapter) Chat(
    ctx context.Context,
    request *provider.ChatRequest,
) (*provider.ChatResponse, error) {
    // 非流式调用
    return nil, nil
}

func (a *Adapter) ChatStream(
    ctx context.Context,
    request *provider.ChatRequest,
) (provider.Stream, error) {
    // 流式调用
    return nil, nil
}

func (a *Adapter) HealthCheck(
    ctx context.Context,
) (*provider.HealthStatus, error) {
    // 健康检查
    return nil, nil
}

func (a *Adapter) Close() error {
    // 释放资源
    return nil
}
```

以上仅为接口骨架，实际交付不得保留空实现或 TODO 代替核心逻辑。

## 5.2 Factory

```go
type Factory struct{}

func NewFactory() *Factory {
    return &Factory{}
}

func (f *Factory) Type() provider.ProviderType {
    return provider.ProviderOllama
}

func (f *Factory) Create(
    config provider.ProviderConfig,
) (provider.Adapter, error) {
    adapter := &Adapter{}

    if err := adapter.Initialize(
        context.Background(),
        config,
    ); err != nil {
        return nil, err
    }

    return adapter, nil
}
```

正式实现时应确保初始化过程受限于启动超时，并且不应使用无约束的后台 Context 执行业务网络请求。

Factory 只负责创建实例，不应在创建过程中自动下载模型或执行昂贵推理。

---

# 6. Ollama HTTP Client

## 6.1 Client 结构

```go
type Client struct {
    baseURL    string
    httpClient *http.Client
}
```

要求：

- HTTP Client 复用。
- Transport 复用。
- 支持 TLS。
- 支持连接池。
- 支持 Context 取消。
- 支持超时。
- 支持响应体大小限制。
- 支持优雅关闭。

## 6.2 HTTP Client 创建

建议：

```go
transport := &http.Transport{
    Proxy: http.ProxyFromEnvironment,

    DialContext: (&net.Dialer{
        Timeout:   5 * time.Second,
        KeepAlive: 30 * time.Second,
    }).DialContext,

    MaxIdleConns:        100,
    MaxIdleConnsPerHost: 20,
    MaxConnsPerHost:     20,

    IdleConnTimeout:     90 * time.Second,
    TLSHandshakeTimeout: 5 * time.Second,
}
```

正式实现应将配置值传入 Transport，不能在 Adapter 中重复维护多套配置。

流式请求的整体超时应由调用方 Context 控制，不能因为设置一个过短的 HTTP Client 全局超时而导致长时间正常流式请求被提前中断。

## 6.3 请求构造

```go
func (c *Client) NewRequest(
    ctx context.Context,
    method string,
    path string,
    body io.Reader,
) (*http.Request, error) {
    endpoint := strings.TrimRight(c.baseURL, "/") + path

    req, err := http.NewRequestWithContext(
        ctx,
        method,
        endpoint,
        body,
    )
    if err != nil {
        return nil, err
    }

    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Accept", "application/json")

    return req, nil
}
```

正式实现必须使用经过验证的 URL 构造方法，避免字符串拼接产生路径异常。

## 6.4 HTTP 响应处理

必须处理：

- 非 2xx 状态码。
- 空响应体。
- JSON 解析失败。
- 响应体过大。
- 连接中断。
- Context 取消。
- 上游返回 HTML 错误页面。
- 上游返回非预期 Content-Type。

错误响应读取必须限制最大字节数，不能直接无限读取。

---

# 7. 模型发现 API

## 7.1 获取 Ollama 版本

请求：

```http
GET /api/version HTTP/1.1
Host: localhost:11434
```

响应示例：

```json
{
  "version": "0.x.x"
}
```

内部结构：

```go
type VersionResponse struct {
    Version string `json:"version"`
}
```

用途：

- 判断 Ollama 服务是否可访问。
- 记录服务版本。
- 为版本兼容性处理提供依据。

不能仅凭版本字符串推断所有功能一定可用。

## 7.2 获取本地模型列表

请求：

```http
GET /api/tags HTTP/1.1
Host: localhost:11434
```

响应示例：

```json
{
  "models": [
    {
      "name": "qwen3.5:9b",
      "model": "qwen3.5:9b",
      "modified_at": "2026-11-01T10:00:00Z",
      "size": 4683089336,
      "digest": "example-digest",
      "details": {
        "format": "gguf",
        "family": "qwen2",
        "families": ["qwen2"],
        "parameter_size": "7.6B",
        "quantization_level": "Q4_K_M"
      }
    }
  ]
}
```

以上字段仅为结构示例，实际响应应以 Ollama 版本为准。

Go 结构：

```go
type TagsResponse struct {
    Models []ModelInfo `json:"models"`
}

type ModelInfo struct {
    Name       string         `json:"name"`
    Model      string         `json:"model"`
    ModifiedAt time.Time      `json:"modified_at"`
    Size       int64          `json:"size"`
    Digest     string         `json:"digest"`
    Details    ModelDetails   `json:"details"`
}

type ModelDetails struct {
    Format           string   `json:"format"`
    Family           string   `json:"family"`
    Families         []string `json:"families"`
    ParameterSize    string   `json:"parameter_size"`
    QuantizationLevel string  `json:"quantization_level"`
}
```

字段解析必须容忍非关键字段缺失。

## 7.3 内部模型发现接口

建议：

```go
type ModelDiscovery interface {
    ListModels(
        ctx context.Context,
    ) ([]provider.DiscoveredModel, error)
}
```

实现：

```go
func (a *Adapter) ListModels(
    ctx context.Context,
) ([]provider.DiscoveredModel, error) {
    // GET /api/tags
    // 转换 Ollama 模型列表
    // 返回统一模型结构
    return nil, nil
}
```

## 7.4 模型注册规则

模型发现结果不应自动覆盖已有 Model Registry 数据。

处理流程：

```text
Ollama /api/tags
       |
       v
Model Discovery
       |
       v
字段标准化
       |
       v
与 Model Registry 比对
       |
       +---- 已存在：提示更新或人工确认
       |
       +---- 不存在：创建待确认模型
       |
       v
管理员启用
```

禁止：

- 自动修改历史模型价格。
- 自动删除已注册模型。
- 自动将未验证能力设置为真实能力。
- 仅凭模型名称确定上下文窗口。
- 仅凭参数规模确定模型质量。

---

# 8. 模型详情查询 API

## 8.1 请求

```http
POST /api/show HTTP/1.1
Content-Type: application/json
```

请求示例：

```json
{
  "model": "qwen3.5:9b",
  "verbose": true
}
```

## 8.2 响应处理

根据 Ollama 返回的模型详情，提取：

- Model Name。
- Model Family。
- Parameter Size。
- Quantization Level。
- Format。
- Model Parameters。
- Template。
- Modelfile。
- 模型能力相关元数据。

注意：

`template`、`modelfile` 等可能包含敏感或较长内容，不应默认向管理后台所有用户完整返回。

对于 Modelfile、Template 的展示应由独立的权限和信息脱敏策略控制。

## 8.3 能力识别

通过模型详情可以辅助识别：

- 模型系列。
- 模型架构。
- 参数规模。
- 量化类型。
- 部分上下文参数。
- 模型模板信息。

但这些信息不能直接证明模型具备 Tool Calling、Vision 或 Structured Output 能力。

能力信息需要结合：

1. Ollama 官方模型元数据。
2. Ollama API 版本。
3. 管理员配置。
4. 受控的能力测试。

能力来源必须记录。

---

# 9. Chat API 请求转换

## 9.1 Ollama Chat API

请求：

```http
POST /api/chat
Content-Type: application/json
```

典型请求：

```json
{
  "model": "qwen3.5:9b",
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
  "options": {
    "temperature": 0.7,
    "top_p": 0.9
  }
}
```

## 9.2 OllamaChatRequest

建议结构：

```go
type ChatRequest struct {
    Model    string          `json:"model"`
    Messages []Message       `json:"messages"`

    Stream   *bool           `json:"stream,omitempty"`

    Format   json.RawMessage `json:"format,omitempty"`

    Options  map[string]any  `json:"options,omitempty"`

    KeepAlive any            `json:"keep_alive,omitempty"`

    Tools    []Tool          `json:"tools,omitempty"`
}
```

## 9.3 消息结构

```go
type Message struct {
    Role      string `json:"role"`
    Content   string `json:"content,omitempty"`

    Images    []string `json:"images,omitempty"`

    ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}
```

注意：

图片数据的具体编码必须按 Ollama API 要求转换。内部图片内容不能未经校验就直接塞入字符串字段。

多模态消息需要使用明确的内部消息类型，不能因为 Ollama 某个接口只提供字符串 Content 就丢弃其他内容。

## 9.4 角色映射

| ModelFlow Role | Ollama Role | 处理方式 |
|---|---|---|
| system | system | 保留 |
| developer | developer | 根据 Ollama 版本和实际模型协议验证支持情况 |
| user | user | 保留 |
| assistant | assistant | 保留 |
| tool | tool | 保留，按工具调用协议转换 |

如果目标 Ollama 版本或具体模型不支持某个 Role，必须明确处理：

- 支持时原样映射。
- 可以安全映射时按明确兼容规则转换。
- 无法安全映射时返回能力不支持错误。

不得将 developer 消息默认合并进 system 或 user 消息。

## 9.5 参数映射

ModelFlow AI 内部参数与 Ollama 参数映射：

| 内部参数 | Ollama 参数 | 说明 |
|---|---|---|
| temperature | options.temperature | 温度 |
| top_p | options.top_p | 核采样 |
| top_k | options.top_k | 额外参数 |
| max_tokens | options.num_predict | 最大生成长度 |
| stop | options.stop | 停止序列 |
| seed | options.seed | 随机种子 |
| presence_penalty | options.presence_penalty | 存在惩罚 |
| frequency_penalty | options.frequency_penalty | 频率惩罚 |

`max_completion_tokens` 与 `max_tokens` 应先经过统一参数规范化，再转换为 Ollama 的 `num_predict`。

参数映射应根据实际 Ollama API 版本进行验证。

### 9.5.1 参数处理规则

1. 只转换有明确语义对应关系的参数。
2. 对于语义不同的参数，不得简单复制字段名称。
3. 不支持的参数必须返回明确错误或经过显式授权的降级结果。
4. 不得静默丢弃影响输出质量的参数。
5. 必须记录实际发送给上游的参数摘要。
6. 不能在普通日志中记录完整敏感 Prompt。

## 9.6 Format 参数

Ollama Chat API 支持根据具体版本和模型配置使用格式参数。

需要支持：

- 普通文本。
- JSON Mode。
- JSON Schema Structured Output（在上游接口支持的情况下）。

内部 ResponseFormat 转换时：

```go
type ResponseFormat struct {
    Type       string
    JSONSchema json.RawMessage
}
```

如果上游不支持请求的格式，返回：

`MODEL_CAPABILITY_UNSUPPORTED`

不能仅将响应声明为 JSON，就假设模型输出一定是合法 JSON。

---

# 10. Tool Calling 转换

## 10.1 工具定义

内部工具结构：

```go
type ToolDefinition struct {
    Type     string
    Function FunctionDefinition
}

type FunctionDefinition struct {
    Name        string
    Description string
    Parameters  json.RawMessage
}
```

Ollama 工具定义转换必须保留：

- 工具名称。
- 工具描述。
- 参数 JSON Schema。
- 必要的 Schema 属性。
- required 字段。
- 参数类型。

## 10.2 请求转换

典型 Ollama 工具请求结构：

```json
{
  "model": "qwen3.5:9b",
  "messages": [
    {
      "role": "user",
      "content": "查询当前天气"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "获取天气",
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

该请求只表示协议格式示例，实际支持情况必须由 Ollama 版本和模型能力共同确认。

## 10.3 响应转换

需要将 Ollama 返回的工具调用转换为内部统一 ToolCall：

```go
type ToolCall struct {
    ID       string
    Type     string
    Function ToolCallFunction
}

type ToolCallFunction struct {
    Name      string
    Arguments json.RawMessage
}
```

如果 Ollama 上游未提供工具调用 ID，Adapter 可以生成内部关联 ID，但必须明确标记为 Adapter 生成，不能伪装成上游原始 ID。

## 10.4 工具执行边界

Ollama Adapter 不得执行工具。

流程：

```text
Application
    |
    v
Ollama Adapter
    |
    v
Ollama Chat API
    |
    v
Tool Call Response
    |
    v
Application
    |
    v
Tool Execution Layer
```

有副作用的工具调用不得因为模型请求超时就无条件重试。

---

# 11. 非流式响应转换

## 11.1 Ollama 响应示例

```json
{
  "model": "qwen3.5:9b",
  "created_at": "2026-11-01T10:00:00Z",
  "message": {
    "role": "assistant",
    "content": "你好，有什么可以帮助你的？"
  },
  "done": true,
  "total_duration": 1234567890,
  "load_duration": 123456789,
  "prompt_eval_count": 20,
  "prompt_eval_duration": 234567890,
  "eval_count": 30,
  "eval_duration": 345678901
}
```

以上为字段示意。

## 11.2 内部响应转换

| Ollama 字段 | ModelFlow 字段 |
|---|---|
| model | Model |
| created_at | CreatedAt |
| message | Choices.Message |
| message.content | Message.Content |
| message.tool_calls | Message.ToolCalls |
| done_reason | FinishReason（若存在） |
| prompt_eval_count | Usage.PromptTokens |
| eval_count | Usage.CompletionTokens |
| 两者之和 | Usage.TotalTokens |

注意：

- `done` 表示是否结束，不等于 OpenAI 的 finish_reason。
- 不能简单把 `done=true` 转换为 `stop` 而丢弃其他结束原因。
- 上游未返回明确结束原因时才使用合理默认值。
- Tool Calling 的结束原因需要根据实际响应内容转换。

## 11.3 Usage 解析

Ollama 常见统计字段：

| 字段 | 含义 |
|---|---|
| prompt_eval_count | 输入 Token 数 |
| eval_count | 输出 Token 数 |
| total_duration | 总耗时，纳秒 |
| load_duration | 模型加载耗时，纳秒 |
| prompt_eval_duration | 输入处理耗时，纳秒 |
| eval_duration | 输出处理耗时，纳秒 |

Usage：

```go
func ConvertUsage(resp OllamaChatResponse) provider.UsageResult {
    prompt := int64(resp.PromptEvalCount)
    completion := int64(resp.EvalCount)

    return provider.UsageResult{
        PromptTokens:     prompt,
        CompletionTokens: completion,
        TotalTokens:      prompt + completion,
        Source:           provider.UsageSourceProvider,
        IsEstimated:      false,
    }
}
```

正式实现应处理字段缺失、零值和异常负值。

如果 Usage 不完整：

- 不得将未知部分自动认定为零。
- 必须标记 partial 或 unknown。
- 由上层决定是否使用模型专属 Tokenizer 补充估算。

## 11.4 本地推理性能指标

可采集：

- total_duration。
- load_duration。
- prompt_eval_duration。
- eval_duration。

注意单位转换：

Ollama 的上述时间字段通常以纳秒表示。

换算：

```go
duration := time.Duration(value)
latencyMS := duration.Milliseconds()
```

必须避免把纳秒误认为毫秒。

---

# 12. 流式响应实现

## 12.1 Ollama 流式特点

Ollama Chat API 的流式响应采用 JSON Lines 风格。

典型结构：

```text
{"model":"qwen3.5:9b","message":{"role":"assistant","content":"你"},"done":false}
{"model":"qwen3.5:9b","message":{"role":"assistant","content":"好"},"done":false}
{"model":"qwen3.5:9b","message":{"role":"assistant","content":"。"},"done":true,"prompt_eval_count":10,"eval_count":3}
```

每一行通常是独立 JSON 对象。

不能使用只支持 SSE 的解析器处理 Ollama JSON Lines 响应。

## 12.2 Stream Reader

建议结构：

```go
type OllamaStream struct {
    body   io.ReadCloser
    reader *bufio.Reader

    closed atomic.Bool

    current *provider.StreamEvent
}
```

正式实现需要增加：

- Context 取消处理。
- 最大单行长度。
- JSON 解码异常处理。
- EOF 处理。
- done 状态。
- Usage 提取。
- 错误响应处理。
- Close 幂等。

## 12.3 流式读取接口

```go
func (s *OllamaStream) Recv() (
    *provider.StreamEvent,
    error,
) {
    // 读取一行
    // 解码 JSON
    // 转换成统一 StreamEvent
    // 返回事件
    return nil, nil
}
```

要求：

- 一行对应一个上游 Chunk。
- 不能假设每个 Chunk 都有 content。
- Tool Call 可能分布在多个事件中。
- 最终事件可能包含 Usage。
- 最终事件必须正确标记 Done。
- EOF 但未收到 Done 时应判断是否属于异常中断。

## 12.4 流式事件转换

| Ollama 字段 | StreamEvent |
|---|---|
| message.content | Delta.Content |
| message.tool_calls | Delta.ToolCalls |
| model | Model |
| done | Done |
| done_reason | FinishReason |
| prompt_eval_count | Usage.PromptTokens |
| eval_count | Usage.CompletionTokens |

如果一个 Chunk 同时包含文本和工具调用，必须保留完整信息。

## 12.5 流式结束

当 Ollama 返回：

```json
{
  "done": true
}
```

应执行：

1. 解析最终 Usage。
2. 解析结束原因。
3. 生成最后一个 StreamEvent。
4. 标记 Done。
5. 关闭上游 Response Body。
6. 结束读取。

如果最终事件已经包含 Usage，应避免重复发送或重复结算。

## 12.6 流式异常

需要覆盖：

- 上游连接断开。
- JSON 行不完整。
- JSON 格式错误。
- 上游返回错误对象。
- 客户端主动取消。
- 上游长期没有新 Chunk。
- 最终 Done 未到达。
- 最终 Usage 缺失。

流式请求已经向客户端输出可见内容后，禁止 Application 直接切换其他模型并拼接响应。

---

# 13. 健康检查

## 13.1 检查接口

第一阶段优先使用：

```http
GET /api/version
```

必要时配合：

```http
GET /api/tags
```

## 13.2 HealthCheck 实现

```go
func (a *Adapter) HealthCheck(
    ctx context.Context,
) (*provider.HealthStatus, error) {
    start := time.Now()

    version, err := a.client.GetVersion(ctx)
    if err != nil {
        return &provider.HealthStatus{
            State: provider.HealthUnhealthy,
            LatencyMS: time.Since(start).Milliseconds(),
            ErrorCode: MapErrorCode(err),
        }, err
    }

    return &provider.HealthStatus{
        State: provider.HealthHealthy,
        LatencyMS: time.Since(start).Milliseconds(),
        Message: "Ollama service is reachable: " + version.Version,
    }, nil
}
```

正式实现必须限制 Message 长度并清洗敏感内容。

## 13.3 健康检查要求

- 默认检查间隔 60 秒，可配置。
- 默认超时 5 秒，可配置。
- 不执行模型推理。
- 不自动下载模型。
- 不因模型列表为空就认定 Ollama 服务不可用。
- 不将单次失败直接认定为永久故障。
- 健康状态由 Health Manager 统一维护。

---

# 14. Ollama 错误映射

## 14.1 常见错误场景

| 场景 | 内部错误码 | HTTP 映射建议 |
|---|---|---:|
| Ollama 未启动 | PROVIDER_UNAVAILABLE | 503 |
| TCP 连接失败 | PROVIDER_CONNECTION_FAILED | 502 |
| 上游超时 | PROVIDER_TIMEOUT | 504 |
| 模型不存在 | MODEL_NOT_FOUND | 404 |
| 模型加载失败 | PROVIDER_UNAVAILABLE | 503 |
| 请求参数无效 | REQ_INVALID_FIELD | 400 |
| 模型上下文超限 | MODEL_CONTEXT_WINDOW_EXCEEDED | 422 |
| 上游返回异常 JSON | PROVIDER_BAD_RESPONSE | 502 |
| 上游过载 | PROVIDER_OVERLOADED | 503 |
| 请求被取消 | SYS_CANCELED | 按请求取消语义处理 |
| 本地磁盘或内存资源不足 | PROVIDER_UNAVAILABLE | 503 |

具体错误映射必须遵循 MF-03-009。

## 14.2 模型不存在判断

当 Ollama 返回类似模型不存在的错误时：

1. 解析上游错误。
2. 判断是否明确指向模型不存在。
3. 转换为 MODEL_NOT_FOUND。
4. 记录 Provider ID 和 Model ID。
5. 不记录完整敏感请求内容。

不能将所有 HTTP 404 都判定为模型不存在。

例如：

- Base URL 错误。
- API 路径错误。
- 反向代理配置错误。

这些情况可能同样产生 HTTP 404。

## 14.3 网络错误分类

至少区分：

- DNS 解析失败。
- TCP 连接拒绝。
- 连接超时。
- TLS 握手失败。
- 连接中断。
- 响应读取超时。
- Context 取消。

这些错误应转换为统一 AppError，并保留 Cause。

---

# 15. 重试与模型故障处理

## 15.1 Adapter 不负责模型切换

Ollama Adapter 不能自行决定切换模型。

例如：

```text
qwen3.5:9b 调用失败
       |
       v
Ollama Adapter
       |
       v
返回统一错误
       |
       v
Application
       |
       v
Router 重新选择候选模型
```

## 15.2 重试规则

| 错误 | Adapter 内部重试 | Application 决策 |
|---|---|---|
| Ollama 未启动 | 否 | 可选择其他 Provider |
| 模型不存在 | 否 | 不重试原模型 |
| 模型加载中 | 默认否 | 根据错误分类决定 |
| 请求超时 | 否 | 根据幂等和预算判断 |
| 客户端取消 | 否 | 直接终止 |
| JSON 参数错误 | 否 | 修正请求后再发起 |
| 上游过载 | 否 | 可等待或切换 |
| 上游连接失败 | 默认否 | 有条件重试 |

第一阶段不在 Adapter 中实现隐式重试循环。

## 15.3 本地模型特殊情况

Ollama 可能在首次请求时加载模型，耗时较长。

必须区分：

- 服务不可访问。
- 模型尚未加载。
- 模型正在加载。
- 模型推理耗时过长。
- 系统资源不足。

不能将模型首次加载的慢响应直接视为服务故障。

---

# 16. Ollama 特有运行参数

## 16.1 keep_alive

用于控制模型在内存中的保留时间。

例如：

```json
{
  "model": "qwen3.5:9b",
  "messages": [
    {
      "role": "user",
      "content": "你好"
    }
  ],
  "keep_alive": "5m"
}
```

需要允许管理员配置默认值，并允许经过授权的请求策略覆盖。

不得允许普通外部 API 用户无限制地设置超长模型驻留时间。

## 16.2 options

Ollama 支持多种推理参数，例如：

- temperature
- top_p
- top_k
- num_predict
- repeat_penalty
- seed
- stop

第一阶段只映射明确支持且有业务价值的参数。

其他参数通过受控配置逐步开放。

## 16.3 num_ctx

`num_ctx` 用于控制上下文相关设置，但实际支持与生效行为可能受模型和 Ollama 版本影响。

必须注意：

1. `num_ctx` 不一定等于模型的真实最大上下文能力。
2. 管理员配置的上下文值不能超过模型实际能力。
3. 不能仅通过修改 `num_ctx` 就认定模型支持更长上下文。
4. Router 应使用经过验证的 Model Registry 上下文能力。
5. 超出能力时应在调用前拦截。

## 16.4 并发参数

Ollama 的并发和模型驻留行为受服务端配置及硬件资源影响。

ModelFlow AI 不能仅通过增加 HTTP 并发连接就假设推理吞吐量会线性增加。

必须提供 Provider 级最大并发控制，并允许管理员按本地硬件情况调整。

---

# 17. Model Registry 能力同步

## 17.1 模型信息结构

建议统一输出：

```go
type DiscoveredModel struct {
    ProviderModelID string

    DisplayName string

    Family string

    ParameterSize string

    Quantization string

    SizeBytes int64

    ModifiedAt time.Time

    Capabilities provider.ModelCapability

    CapabilitySource provider.CapabilitySource
}
```

## 17.2 能力识别规则

| 能力 | 自动识别方式 | 可信级别 |
|---|---|---|
| Chat | Ollama Chat API 可用 | 高 |
| Streaming | Chat API 流式能力 | 高 |
| Vision | 模型元数据和管理员确认 | 中 |
| Tool Calling | 模型能力测试或人工确认 | 中 |
| JSON Mode | API 与模型测试 | 中 |
| Structured Output | 具体版本和 Schema 测试 | 中 |
| Context Window | 可信模型元数据或管理员配置 | 中 |
| Reasoning | 模型资料与人工确认 | 低至中 |

不能因为 Ollama API 支持某个字段，就认为所有模型都能正确执行该能力。

## 17.3 能力测试

可在管理后台提供能力测试功能：

- 普通 Chat 测试。
- Streaming 测试。
- JSON 输出测试。
- Tool Calling 测试。
- Vision 测试（需要提供测试图片）。

能力测试应记录：

- 测试模型。
- Ollama 版本。
- 测试时间。
- 测试结果。
- 测试请求类型。
- 错误信息。
- 能力验证来源。

能力测试不能在普通健康检查中自动执行。

---

# 18. 安全要求

## 18.1 Base URL 安全

必须防范：

- SSRF。
- 云元数据地址访问。
- 未授权内网访问。
- 任意端口访问。
- DNS Rebinding。
- 恶意重定向。

Ollama 通常需要访问本地或私有网络地址，因此应通过部署级安全策略明确授权。

不能为了方便接入 Ollama 而关闭所有 SSRF 防护。

## 18.2 Prompt 安全

Ollama Adapter：

- 不修改 System Prompt。
- 不修改 Developer Prompt。
- 不执行 Prompt 优化。
- 不删除保护内容。
- 不改变工具 Schema。
- 不将原始 Prompt 写入普通日志。

## 18.3 响应安全

必须限制：

- 最大响应体大小。
- 最大单行长度。
- 最大 JSON 嵌套深度（如采用自定义解析器）。
- 异常字段长度。
- 错误信息长度。

## 18.4 本地服务信任边界

本地 Ollama 不等于可信服务。

可能存在：

- 本地端口被其他进程占用。
- 服务返回恶意响应。
- 被修改的 Ollama 代理服务。
- 恶意模型输出。
- 非法 Tool Call。
- 超大响应。

所有上游响应必须经过格式验证。

模型输出不得直接获得系统命令执行权限。

---

# 19. 日志与监控

## 19.1 日志字段

建议记录：

```json
{
  "provider_type": "ollama",
  "provider_id": "provider_xxx",
  "model_id": "model_xxx",
  "upstream_model": "qwen3.5:9b",
  "request_id": "req_xxx",
  "attempt_id": "attempt_xxx",
  "latency_ms": 1234,
  "prompt_tokens": 100,
  "completion_tokens": 200,
  "usage_source": "provider",
  "status": "success"
}
```

以上为结构示例。

不得记录完整 Prompt、密钥、敏感工具参数。

## 19.2 关键指标

```text
ollama_requests_total
ollama_errors_total
ollama_latency_seconds
ollama_stream_active
ollama_model_load_seconds
ollama_prompt_eval_seconds
ollama_eval_seconds
ollama_usage_unknown_total
ollama_connection_failures_total
```

## 19.3 本地模型性能分析

可根据 Ollama 返回的运行时间字段计算：

- 模型加载耗时。
- 输入处理耗时。
- 输出生成耗时。
- 输出 Token 速度。

输出 Token 速度：

```text
tokens_per_second =
    eval_count / (eval_duration / 1_000_000_000)
```

当 `eval_duration <= 0` 或 `eval_count` 缺失时，不得计算。

该指标用于运行性能分析，不代表模型回答质量。

---

# 20. 测试任务与测试用例

## 20.1 单元测试

至少包含：

| 测试编号 | 测试内容 | 预期结果 |
|---|---|---|
| OLLAMA-UT-001 | Provider 初始化 | 成功 |
| OLLAMA-UT-002 | 非法 Base URL | 返回配置错误 |
| OLLAMA-UT-003 | Chat 请求转换 | 字段正确 |
| OLLAMA-UT-004 | Role 转换 | 保留或明确拒绝 |
| OLLAMA-UT-005 | 参数转换 | 映射正确 |
| OLLAMA-UT-006 | Tool Call 转换 | Schema 不丢失 |
| OLLAMA-UT-007 | 响应转换 | 统一结构正确 |
| OLLAMA-UT-008 | Usage 解析 | Token 正确 |
| OLLAMA-UT-009 | Usage 缺失 | 标记 unknown |
| OLLAMA-UT-010 | Finish Reason | 正确映射 |
| OLLAMA-UT-011 | 模型列表解析 | 正确 |
| OLLAMA-UT-012 | 模型详情解析 | 正确 |
| OLLAMA-UT-013 | 错误映射 | 正确 |
| OLLAMA-UT-014 | 流式解析 | 正确 |
| OLLAMA-UT-015 | 流式 EOF | 正确处理 |
| OLLAMA-UT-016 | Context 取消 | 及时退出 |
| OLLAMA-UT-017 | Close | 资源释放 |
| OLLAMA-UT-018 | 超大响应 | 安全拒绝 |

## 20.2 集成测试

需要准备一个真实运行的 Ollama 服务。

建议使用小型测试模型，以降低测试资源消耗。

至少测试：

1. `/api/version`。
2. `/api/tags`。
3. `/api/show`。
4. 普通 Chat。
5. Streaming Chat。
6. Tool Calling（选用明确支持的模型）。
7. JSON 输出。
8. 模型不存在。
9. Ollama 停止服务。
10. 请求取消。
11. 并发请求。
12. 模型首次加载。

## 20.3 Mock 测试

使用 Go `httptest.Server` 模拟 Ollama。

必须模拟：

- 正常 JSON 响应。
- JSON Lines 正常流。
- JSON Lines 不完整数据。
- 上游 404。
- 上游 500。
- 错误 JSON。
- 空响应。
- 响应超大。
- 延迟响应。
- 连接中断。
- 客户端取消。

## 20.4 并发测试

执行：

```bash
go test -race ./internal/provider/adapter/ollama/...
```

必须验证：

- 并发 Chat。
- 并发 Stream。
- Stream Close。
- Adapter Close。
- Manager Reload。
- HealthCheck 并发执行。

---

# 21. AI 编程工具执行任务书

本章节可直接作为 AI 编程工具的开发任务输入。

## 21.1 总体任务

实现 ModelFlow AI 的 Ollama Provider Adapter。

技术要求：

- 使用 Go。
- 遵循 MF-04-001。
- 使用项目现有 Provider Adapter 接口。
- 使用项目现有 AppError。
- 使用项目现有 Provider Manager。
- 使用项目现有 Credential Manager（如 Ollama 不需要 API Key，也不能绕过统一安全配置）。
- 使用项目现有 HTTP Client 规范。
- 支持 Linux Docker 和 Windows。
- 不修改其他 Provider 的核心业务实现。
- 不修改 Gateway 对外 API 协议。

## 21.2 任务一：Adapter 基础结构

实现：

- Adapter。
- Factory。
- Config。
- Client。
- Endpoints。
- 初始化和关闭。

验收：

- 能够成功创建 Adapter。
- 配置错误能被正确识别。
- HTTP Client 可复用。
- Close 幂等。
- 不存在空实现。

## 21.3 任务二：模型发现

实现：

- GetVersion。
- ListModels。
- ShowModel。
- DiscoveredModel 转换。

验收：

- 能读取 Ollama 版本。
- 能获取本地模型列表。
- 能获取模型详情。
- 不支持的元数据不会导致整个列表解析失败。
- 不自动覆盖已有 Model Registry 能力配置。

## 21.4 任务三：非流式 Chat

实现：

- ChatRequest 转换。
- 消息转换。
- 参数转换。
- Tool Calling 转换。
- JSON Format 转换。
- 响应解析。
- Usage 解析。
- Finish Reason 转换。

验收：

- 能调用本地 Ollama 模型。
- 返回统一 ChatResponse。
- Usage 解析正确。
- 错误正确映射。
- 参数不支持时明确返回错误。

## 21.5 任务四：流式 Chat

实现：

- JSON Lines Reader。
- Stream Parser。
- StreamEvent Converter。
- Usage 处理。
- Done 处理。
- Close 和 Context 取消。

验收：

- 能持续返回内容。
- 最终事件正确。
- 客户端取消能关闭上游请求。
- 不完整 JSON 行不会导致程序崩溃。
- 不发生 Goroutine 泄漏。
- 不会把已输出内容后的错误伪装成正常完成。

## 21.6 任务五：健康检查和错误处理

实现：

- Version Health Check。
- 错误分类。
- AppError 转换。
- 超时处理。
- 模型不存在识别。
- 网络异常处理。

验收：

- Ollama 不可用时返回 PROVIDER_UNAVAILABLE 或更具体的错误码。
- 模型不存在时返回 MODEL_NOT_FOUND。
- 超时返回 PROVIDER_TIMEOUT。
- 客户端取消不被错误归类为 Provider 故障。

## 21.7 任务六：能力识别

实现：

- ModelCapability。
- CapabilitySource。
- 能力发现。
- 管理员覆盖能力。
- 能力验证记录。

验收：

- 不将所有模型默认标记为支持 Tool Calling。
- 不根据模型名称直接认定 Vision。
- 不将未知上下文窗口伪装成准确值。
- 能力来源可追溯。

## 21.8 任务七：测试与交付

执行：

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./internal/provider/adapter/ollama/...
```

提供：

- 完整代码。
- 单元测试。
- Mock 测试。
- 集成测试说明。
- 配置示例。
- README。
- 已知限制。
- 验收结果。

---

# 22. 任务完成定义（Definition of Done）

以下条件全部满足，才允许将 Ollama Adapter 标记为完成。

## 22.1 功能

- [ ] Ollama Provider 可以正常注册。
- [ ] Provider 可以正常初始化。
- [ ] 支持 Base URL 配置。
- [ ] 支持 `/api/version`。
- [ ] 支持 `/api/tags`。
- [ ] 支持 `/api/show`。
- [ ] 支持非流式 Chat。
- [ ] 支持流式 Chat。
- [ ] 支持 Usage 解析。
- [ ] 支持 Tool Calling（按模型能力）。
- [ ] 支持 JSON 输出（按模型能力）。
- [ ] 支持健康检查。

## 22.2 稳定性

- [ ] 支持并发调用。
- [ ] 支持超时。
- [ ] 支持 Context 取消。
- [ ] 支持连接关闭。
- [ ] 支持异常 JSON 处理。
- [ ] 支持流式中断处理。
- [ ] 无明显 Goroutine 泄漏。
- [ ] 无数据竞争。

## 22.3 安全

- [ ] Base URL 经过安全校验。
- [ ] SSRF 防护有效。
- [ ] 响应体大小受限。
- [ ] 日志不包含完整 Prompt。
- [ ] 日志不包含凭据。
- [ ] 不执行模型返回的工具调用。
- [ ] 不允许跨租户访问 Provider。

## 22.4 工程

- [ ] Go 单元测试通过。
- [ ] Race 测试通过。
- [ ] Mock 测试通过。
- [ ] Linux Docker 启动成功。
- [ ] Windows 编译通过。
- [ ] Windows 启动成功。
- [ ] 文档完整。
- [ ] 不存在核心 TODO。
- [ ] 不存在用空实现冒充功能完成的情况。

---

# 23. 后续扩展预留

第一阶段不必实现，但代码结构必须允许扩展：

1. Ollama Embeddings。
2. Ollama 模型下载和删除管理。
3. 当前加载模型列表 `/api/ps`。
4. GPU/CPU 资源监控。
5. 模型加载状态管理。
6. 模型预热。
7. 模型驻留时间策略。
8. 本地模型资源成本估算。
9. 多 Ollama 节点管理。
10. 多节点负载分配。
11. 模型能力自动测试。

多节点负载均衡不应放在单个 Ollama Adapter 中，应由 Provider 管理或 Router 负责。

---

# 24. 最终交付要求

最终提交必须包含：

| 交付物 | 要求 |
|---|---|
| Ollama Adapter 源码 | 完整可运行 |
| Factory | 可注册 |
| HTTP Client | 可复用 |
| 模型发现 | 可调用 |
| 非流式 Chat | 可运行 |
| 流式 Chat | 可运行 |
| Usage 解析 | 可验证 |
| 错误映射 | 符合统一错误规范 |
| 健康检查 | 可用 |
| 单元测试 | 完整 |
| Mock 测试 | 完整 |
| 集成测试 | 有运行说明 |
| README | 配置和使用说明 |
| 验收记录 | 明确通过情况 |

最终目标不是仅仅实现一个能够请求 `http://localhost:11434/api/chat` 的 HTTP 客户端，而是构建一个能够被 ModelFlow AI 统一管理、统一路由、统一计费、统一监控的完整 Ollama Provider Adapter。

**必须保证：新增 Ollama Adapter 不需要修改 Application 核心流程，不需要为 Ollama 单独建立一套错误体系，也不需要改变对外 OpenAI Compatible API。**