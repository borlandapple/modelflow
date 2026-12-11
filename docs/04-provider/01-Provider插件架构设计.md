# MF-04-001 Provider 插件架构与适配器开发规范

- **文档编号**：MF-04-001
- **文档名称**：Provider 插件架构与适配器开发规范
- **版本**：V1.0
- **所属项目**：ModelFlow AI
- **所属模块**：Provider
- **适用阶段**：第一阶段及后续 Provider 扩展
- **目标读者**：后端开发人员、AI 编程工具、测试人员、系统架构人员
- **技术栈**：Go
- **部署环境**：Linux Docker、Windows
- **数据库**：PostgreSQL

---

## 1. 文档目的

### 1.1 建设目标

ModelFlow AI 通过统一 Gateway 接收 OpenAI Compatible API 请求，通过 Provider 模块连接不同 AI 模型服务。

不同模型服务之间存在以下差异：

1. API 请求路径不同。
2. 鉴权方式不同。
3. 请求参数不同。
4. 模型名称不同。
5. 模型能力不同。
6. Token 统计方式不同。
7. 流式响应格式不同。
8. 错误响应格式不同。
9. 模型上下文窗口不同。
10. 工具调用、JSON 输出、多模态能力存在差异。
11. 价格、限流和并发限制不同。
12. 健康检查及模型列表查询方式不同。

如果业务层直接针对每个 Provider 编写特殊逻辑，将导致：

- Application 层出现大量 Provider 判断。
- Router 与具体模型服务耦合。
- 增加一个 Provider 需要修改多个业务模块。
- 错误处理和计费逻辑不统一。
- 不同模型的能力信息无法统一管理。
- 后续维护成本持续增加。

因此，必须建立统一的 Provider 插件架构。

### 1.2 核心目标

Provider 模块需要实现：

- 统一 Provider 生命周期管理。
- 统一模型调用接口。
- 统一流式响应接口。
- 统一模型能力描述。
- 统一错误转换。
- 统一健康检查。
- 统一 Token Usage 解析。
- 统一超时和取消传播。
- 统一 Provider 配置管理。
- 统一密钥读取与保护。
- 支持本地模型和云端模型。
- 支持后续新增 Provider Adapter。

### 1.3 第一阶段支持范围

第一阶段至少支持：

| Provider | 类型 | 接入方式 | 优先级 |
|---|---|---|---|
| Ollama | 本地模型 | Ollama HTTP API | P0 |
| OpenAI | 云端模型 | OpenAI API | P0 |
| DeepSeek | 云端模型 | DeepSeek API | P0 |
| OpenAI Compatible | 兼容服务 | 可配置 Base URL | P0 |
| 火山 Agent Plan | 云端订阅套餐 | 火山方舟 `/api/plan/v3` | P1 |
| 火山 Coding Plan | 云端订阅套餐 | 火山方舟 `/api/coding/v3` | P1 |
| 阿里云百炼 Token Plan | 云端订阅套餐 | 百炼 `compatible-mode/v1` | P1 |

三种订阅套餐均复用 OpenAI 兼容适配器，但使用套餐专属 Key（不可与按量 Key 混用），并由类型自动带出默认端点。

Anthropic 官方 API 已作为 `anthropic_payg` 落地（原生 Messages 协议出站，见 `16-Anthropic官方API接入规范.md`）。

后续可扩展：

- Google Gemini
- Azure OpenAI
- 智谱 AI
- 通义千问
- SiliconFlow
- vLLM
- LocalAI
- 其他兼容 OpenAI API 的服务

以上扩展项不应影响第一阶段统一接口设计。

---

## 2. 架构设计原则

### 2.1 分层原则

Provider 模块必须遵循以下职责划分：

| 模块 | 职责 | 禁止承担的职责 |
|---|---|---|
| Gateway | 接收外部请求、协议转换 | 直接调用 Provider |
| Application | 组织完整业务流程 | 实现具体 Provider 协议 |
| Router | 筛选和排序候选模型 | 直接执行模型请求 |
| Model Registry | 管理模型能力和配置 | 执行模型请求 |
| Provider Manager | 管理 Provider 实例和生命周期 | 决定业务路由策略 |
| Provider Adapter | 实现具体上游 API 调用 | 自行选择其他模型 |
| Cost | 计算模型调用成本 | 修改 Provider 返回结果 |
| Quality | 评估模型输出质量 | 直接发起模型升级 |
| Budget | 预算预留和结算 | 选择 Provider |

### 2.2 核心原则

1. Provider 只负责执行，不负责路由决策。
2. Provider 不直接访问业务数据库。
3. Provider 不负责 Prompt 优化。
4. Provider 不负责质量评分。
5. Provider 不直接修改预算。
6. Provider 不自行切换模型。
7. Provider 不在内部实施不可见的无限重试。
8. Provider 不自行计算最终业务成本。
9. Provider 不保存 API Key 明文。
10. Provider 必须支持 context.Context 取消传播。
11. Provider Adapter 必须能够独立测试。
12. 所有 Provider 必须输出统一内部响应结构。

### 2.3 依赖关系

```text
Gateway
   |
   v
Application
   |
   +------ Router
   |          |
   |          v
   |     Model Registry
   |
   v
Provider Manager
   |
   +------ Ollama Adapter
   |
   +------ OpenAI Adapter
   |
   +------ DeepSeek Adapter
   |
   +------ OpenAI Compatible Adapter
              |
              v
         External API
```

Provider Manager 不应该依赖 Router。

Router 只负责向 Application 返回候选模型及排序结果，Application 再通过 Provider Manager 获取对应适配器执行调用。

---

## 3. Provider 插件总体架构

### 3.1 核心组件

Provider 模块划分为以下组件：

| 组件 | 职责 |
|---|---|
| Provider Manager | Provider 实例管理 |
| Provider Registry | Provider 类型注册 |
| Provider Factory | 创建 Provider Adapter |
| Provider Adapter | 具体协议实现 |
| Provider Config | Provider 配置模型 |
| Credential Manager | 密钥读取和解密 |
| Model Capability | 模型能力描述 |
| Health Checker | 健康检查 |
| Error Mapper | 上游错误映射 |
| Usage Parser | Token Usage 解析 |
| Request Converter | 请求转换 |
| Response Converter | 响应转换 |
| Stream Converter | 流式响应转换 |
| HTTP Client Factory | HTTP 客户端创建 |
| Provider Metrics | 调用指标采集 |

### 3.2 组件交互

```mermaid
flowchart TD
    A[Application] --> B[Provider Manager]
    B --> C[Provider Registry]
    B --> D[Provider Factory]
    D --> E[Provider Adapter]
    E --> F[Credential Manager]
    E --> G[HTTP Client Factory]
    E --> H[Request Converter]
    E --> I[Response Converter]
    E --> J[Error Mapper]
    E --> K[Usage Parser]
    E --> L[Health Checker]
    E --> M[Metrics]
    G --> N[External Provider]
```

### 3.3 Provider 类型注册机制

采用 Go 接口注册机制，不建议第一阶段使用 Go 动态插件机制。

原因：

- Go plugin 存在操作系统和编译环境限制。
- 动态插件对 Docker 和 Windows 部署不够友好。
- 插件 ABI 和依赖版本管理复杂。
- 插件异常可能影响主进程。
- 当前 Provider 数量有限，静态编译更容易维护。

第一阶段采用：

**统一接口 + Factory 注册表 + 独立 Adapter 包。**

后续如确实需要第三方独立开发和动态加载，再考虑进程隔离式插件架构。

---

## 4. Provider 统一接口设计

### 4.1 Provider 接口

所有 Provider Adapter 必须实现统一接口。

建议接口：

```go
package provider

import (
    "context"
)

type Adapter interface {
    Type() ProviderType

    Initialize(
        ctx context.Context,
        config ProviderConfig,
    ) error

    Chat(
        ctx context.Context,
        request *ChatRequest,
    ) (*ChatResponse, error)

    ChatStream(
        ctx context.Context,
        request *ChatRequest,
    ) (Stream, error)

    HealthCheck(
        ctx context.Context,
    ) (*HealthStatus, error)

    Close() error
}
```

接口说明：

| 方法 | 说明 |
|---|---|
| Type | 返回 Provider 类型 |
| Initialize | 初始化 Provider |
| Chat | 执行非流式调用 |
| ChatStream | 执行流式调用 |
| HealthCheck | 检查 Provider 健康状态 |
| Close | 释放连接和资源 |

### 4.2 接口实现要求

#### Initialize

负责：

- 解析 Provider 配置。
- 验证 Base URL。
- 验证模型服务配置。
- 初始化 HTTP Client。
- 初始化连接池。
- 验证必要参数。
- 加载认证信息。
- 初始化 Provider 内部状态。

禁止：

- 在初始化阶段执行长时间模型推理。
- 将 API Key 输出到日志。
- 将密钥写入普通配置文件。
- 初始化时无限等待远程服务。

建议初始化超时：5 秒，可配置。

#### Chat

负责：

- 将统一请求转换为上游请求。
- 生成上游请求 ID。
- 发送 HTTP 请求。
- 解析上游响应。
- 转换为统一响应。
- 解析 Token Usage。
- 将上游错误转换为统一错误。

不得：

- 直接调用 Router。
- 自动切换其他模型。
- 修改用户原始 Prompt。
- 自行执行 Prompt 优化。
- 忽略 context 取消。

#### ChatStream

负责：

- 建立上游流式连接。
- 解析 SSE 或 Provider 专有流协议。
- 将响应转换为统一 Stream Event。
- 正确传递结束原因。
- 正确处理上游错误。
- 处理连接关闭和客户端取消。

#### HealthCheck

健康检查必须有超时，不能无限等待。

应区分：

- Healthy：正常。
- Degraded：可访问，但存在异常。
- Unhealthy：不可用。
- Unknown：尚未检查或状态未知。

HealthCheck 不应默认执行昂贵的模型推理。

#### Close

负责释放：

- HTTP 连接资源。
- 内部 Goroutine。
- 流式请求资源。
- Provider 专用资源。

重复调用 Close 应保持安全。

---

## 5. Provider 基础数据结构

### 5.1 ProviderType

```go
type ProviderType string

const (
    ProviderOllama           ProviderType = "ollama"
    ProviderOpenAI           ProviderType = "openai"
    ProviderDeepSeek         ProviderType = "deepseek"
    ProviderOpenAICompatible ProviderType = "openai_compatible"
    // 订阅套餐类型：走 OpenAI 兼容协议，但必须用套餐专属 Key，
    // 不能与同平台按量 Key 混用；默认端点由 DefaultBaseURL 提供。
    ProviderTypeVolcAgentPlan  ProviderType = "volc_agent_plan"
    ProviderTypeVolcCodingPlan ProviderType = "volc_coding_plan"
    ProviderTypeAliyunTokenPlan  ProviderType = "aliyun_token_plan"
    ProviderTypeAliyunCodingPlan ProviderType = "aliyun_coding_plan"
    ProviderTypeAliyunPayg       ProviderType = "aliyun_payg"
    // 智谱 GLM：标准 API 按量 / Coding Plan 订阅，Key 与端点互不通用。
    ProviderTypeGlmPayg       ProviderType = "glm_payg"
    ProviderTypeGlmCodingPlan ProviderType = "glm_coding_plan"
    // Kimi：开放平台按量 / Code 会员订阅，Key、端点与模型 ID 前缀均不同。
    ProviderTypeKimiPayg       ProviderType = "kimi_payg"
    ProviderTypeKimiCodingPlan ProviderType = "kimi_coding_plan"
    // MiniMax：按量（sk-api-）/ M Plan 订阅（sk-cp-），端点主机相同但计费身份不同。
    ProviderTypeMinimaxPayg  ProviderType = "minimax_payg"
    ProviderTypeMinimaxMPlan ProviderType = "minimax_m_plan"
    // 百度千帆：按量标准 API / Token Plan 订阅，Key 与端点互不通用。
    ProviderTypeBaiduPayg      ProviderType = "baidu_payg"
    ProviderTypeBaiduTokenPlan ProviderType = "baidu_token_plan"
    // 腾讯混元（TokenHub）：按量 API / Token Plan 订阅，Key 与额度互不通用。
    ProviderTypeHunyuanPayg      ProviderType = "hunyuan_payg"
    ProviderTypeHunyuanTokenPlan ProviderType = "hunyuan_token_plan"
    // Anthropic 官方 API 按量，出站走原生 Messages 协议（非 OpenAI 兼容）。
    ProviderTypeAnthropicPayg ProviderType = "anthropic_payg"
)

const (
    VolcAgentPlanBaseURL   = "https://ark.cn-beijing.volces.com/api/plan/v3"
    VolcCodingPlanBaseURL  = "https://ark.cn-beijing.volces.com/api/coding/v3"
    AliyunTokenPlanBaseURL = "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1"
    AliyunCodingPlanBaseURL = "https://coding.dashscope.aliyuncs.com/v1"
    AliyunPaygBaseURL       = "https://dashscope.aliyuncs.com/compatible-mode/v1"
    GlmPaygBaseURL          = "https://open.bigmodel.cn/api/paas/v4"
    GlmCodingPlanBaseURL    = "https://open.bigmodel.cn/api/coding/paas/v4"
    KimiPaygBaseURL         = "https://api.moonshot.cn/v1"
    KimiCodingPlanBaseURL   = "https://api.kimi.com/coding/v1"
    MinimaxPaygBaseURL      = "https://api.minimax.cn/v1"
    MinimaxMPlanBaseURL     = "https://api.minimax.cn/v1"
    BaiduPaygBaseURL        = "https://qianfan.baidubce.com/v2"
    BaiduTokenPlanBaseURL   = "https://qianfan.baidubce.com/v2/tokenplan/team"
    HunyuanPaygBaseURL      = "https://tokenhub.tencentmaas.com/v1"
    HunyuanTokenPlanBaseURL = "https://tokenhub.tencentmaas.com/plan/v3"
    AnthropicPaygBaseURL    = "https://api.anthropic.com/v1" // 原生 /v1/messages
)

// DefaultBaseURL 返回套餐类型的预置端点；其余类型返回空串，需显式配置。
func DefaultBaseURL(t ProviderType) string
```

### 5.2 ProviderConfig

```go
type ProviderConfig struct {
    ID          string
    TenantID    string
    Name        string
    Type        ProviderType

    BaseURL     string
    APIKeyRef   string

    Enabled     bool
    Timeout     int

    MaxRetries  int
    MaxConns    int

    ExtraConfig map[string]any
}
```

说明：

- APIKeyRef 只引用密钥存储记录，不存储明文。
- ExtraConfig 仅用于 Provider 特有配置。
- ExtraConfig 必须经过 Schema 验证。
- 不允许 ExtraConfig 覆盖安全策略。
- Timeout、MaxRetries 等应具有明确默认值。
- Provider 配置应支持租户隔离。

### 5.3 ChatMessage

```go
type ChatMessage struct {
    Role       string
    Content    any
    Name       string
    ToolCallID string
    ToolCalls  []ToolCall
}
```

Role 至少支持：

- system
- developer
- user
- assistant
- tool

不得在 Provider 层擅自合并不同 Role 的消息。

Content 使用结构化类型或受控的接口类型，不能在转换时丢弃多模态内容。

### 5.4 ChatRequest

```go
type ChatRequest struct {
    RequestID string
    TraceID   string

    Model     string
    Messages  []ChatMessage

    Temperature      *float64
    TopP             *float64
    MaxTokens        *int
    MaxCompletionTokens *int

    Stream           bool
    Stop             []string

    Tools            []ToolDefinition
    ToolChoice       any

    ResponseFormat   *ResponseFormat

    Metadata         map[string]string
}
```

要求：

1. Model 是 Model Registry 中的模型标识或已经解析的上游模型名称，必须明确两者边界。
2. Provider Adapter 只能使用经过 Model Registry 校验的模型配置。
3. Temperature、TopP 等使用指针，以区分未提供和零值。
4. 未支持的参数必须明确处理，不能静默丢弃。
5. Metadata 不得携带密钥或未授权敏感数据。
6. Stream 与非 Stream 必须走各自正确的协议转换路径。

### 5.5 ChatResponse

```go
type ChatResponse struct {
    ID        string
    Model     string
    Provider  string

    Choices   []ChatChoice
    Usage     UsageResult

    CreatedAt int64

    FinishReason string
}
```

### 5.6 ChatChoice

```go
type ChatChoice struct {
    Index        int
    Message      ChatMessage
    FinishReason string
}
```

### 5.7 UsageResult

```go
type UsageResult struct {
    PromptTokens     int64
    CompletionTokens int64
    TotalTokens      int64

    Source           UsageSource
    IsEstimated      bool

    RawUsage         map[string]any
}
```

UsageSource：

```go
type UsageSource string

const (
    UsageSourceProvider  UsageSource = "provider"
    UsageSourceTokenizer UsageSource = "tokenizer"
    UsageSourceEstimate  UsageSource = "estimate"
    UsageSourceUnknown   UsageSource = "unknown"
)
```

要求：

- Provider 返回的 Usage 优先采用。
- 没有 Usage 时，由上层选择模型专属 Tokenizer。
- 无法精确计算时允许估算。
- 所有估算必须标记。
- RawUsage 仅供内部审计和排查，必须限制大小和敏感字段。
- 不得将未知 Usage 当成零费用。

---

## 6. 流式响应统一设计

### 6.1 Stream 接口

```go
type Stream interface {
    Recv() (*StreamEvent, error)
    Close() error
}
```

### 6.2 StreamEvent

```go
type StreamEvent struct {
    ID      string
    Model   string

    ChoiceIndex int

    Delta       *ChatMessage
    FinishReason string

    Usage       *UsageResult

    Error       error

    Done        bool
}
```

### 6.3 流式事件类型

内部可以使用统一事件类型：

```go
type StreamEventType string

const (
    StreamEventContent   StreamEventType = "content"
    StreamEventToolCall StreamEventType = "tool_call"
    StreamEventUsage    StreamEventType = "usage"
    StreamEventFinish   StreamEventType = "finish"
    StreamEventError    StreamEventType = "error"
)
```

### 6.4 流式转换要求

不同 Provider 的流式协议可能存在以下差异：

- OpenAI 使用 SSE。
- Ollama 使用 JSON Lines。
- 部分兼容服务可能使用不同的 SSE 格式。
- 部分 Provider 在最后一个事件中返回 Usage。
- 部分 Provider 不返回 Usage。
- 部分 Provider 的 Tool Call 会拆分为多个 Chunk。

Adapter 必须将这些协议转换为统一 StreamEvent。

### 6.5 流式异常处理

必须遵循：

1. 上游连接建立失败，返回普通错误。
2. 已建立连接但尚未向客户端输出内容时，可由 Application 根据幂等和执行状态决定是否重试。
3. 已输出可见内容后，不允许直接切换模型拼接结果。
4. 上游流异常必须通过统一错误体系向 Application 传递。
5. 客户端取消时必须取消上游请求。
6. Close 必须关闭上游响应体。
7. 不允许为了等待 Usage 而无限阻塞。
8. Usage 缺失时标记 partial 或 estimated。

Provider Adapter 不负责判断客户端是否已经收到可见内容，该状态由 Application/Gateway 管理。

---

## 7. Provider Factory 与注册机制

### 7.1 Factory 接口

```go
type Factory interface {
    Type() ProviderType

    Create(
        config ProviderConfig,
    ) (Adapter, error)
}
```

### 7.2 Registry

```go
type Registry interface {
    Register(factory Factory) error

    Get(
        providerType ProviderType,
    ) (Factory, error)

    List() []ProviderType
}
```

### 7.3 注册示例

```go
func RegisterBuiltinProviders(reg Registry) error {
    factories := []Factory{
        NewOllamaFactory(),
        NewOpenAIFactory(),
        NewDeepSeekFactory(),
        NewOpenAICompatibleFactory(),
    }

    for _, factory := range factories {
        if err := reg.Register(factory); err != nil {
            return err
        }
    }

    return nil
}
```

### 7.4 注册约束

- Provider Type 必须唯一。
- 不允许覆盖已注册类型。
- 未知 Provider Type 必须返回明确错误。
- Provider Factory 创建失败不能导致整个系统崩溃。
- 注册完成后应有启动检查。
- 不允许使用用户输入直接构造任意 Go 类型。

### 7.5 Provider Manager

```go
type Manager interface {
    Get(
        ctx context.Context,
        providerID string,
    ) (Adapter, error)

    Reload(
        ctx context.Context,
        providerID string,
    ) error

    Remove(
        ctx context.Context,
        providerID string,
    ) error

    List(
        ctx context.Context,
    ) ([]ProviderInstance, error)
}
```

Manager 应支持：

- Provider 实例缓存。
- 配置变更重新加载。
- 禁用 Provider。
- 关闭 Provider。
- 实例状态查询。
- 初始化失败状态记录。
- 并发安全。
- 租户隔离。

配置更新时不得直接关闭仍有活动请求的实例。建议使用引用计数、实例版本或优雅替换机制。

---

## 8. 模型能力描述规范

### 8.1 设计目标

Provider 负责提供模型能力信息，Model Registry 负责持久化和管理，Router 负责使用能力信息进行筛选。

不能简单通过模型名称判断模型能力。

例如，不能因为模型名称中包含 `vision` 就直接认定其支持图像输入。

### 8.2 ModelCapability

```go
type ModelCapability struct {
    Chat              bool
    Streaming         bool

    ToolCalling       bool
    ParallelToolCalls bool

    JSONMode          bool
    StructuredOutput  bool

    Vision            bool
    AudioInput        bool
    AudioOutput       bool

    Embeddings        bool
    Reasoning         bool

    ContextWindow     int64
    MaxOutputTokens   int64
}
```

### 8.3 能力来源

能力信息应标记来源：

```go
type CapabilitySource string

const (
    CapabilitySourceProvider  CapabilitySource = "provider"
    CapabilitySourceManual    CapabilitySource = "manual"
    CapabilitySourceDiscovery CapabilitySource = "discovery"
    CapabilitySourceInferred  CapabilitySource = "inferred"
)
```

每个模型能力记录建议包含：

- 来源。
- 验证时间。
- 验证状态。
- 能力版本。
- 适用的模型 ID。
- 能力置信度或可信级别。

### 8.4 能力声明原则

1. Provider 官方接口明确声明的能力可以标记为 provider。
2. 管理员手工设置的能力标记为 manual。
3. 从上游模型列表获取的能力标记为 discovery。
4. 根据模型名称推断的能力只能标记为 inferred。
5. inferred 能力不能直接覆盖人工确认的能力。
6. 能力不确定时采用保守策略。
7. 能力变更必须保留审计记录。

### 8.5 参数能力

除模型基础能力外，还应维护参数支持情况：

| 参数 | 说明 |
|---|---|
| temperature | 温度 |
| top_p | 采样概率 |
| max_tokens | 最大输出 Token |
| max_completion_tokens | 最大完成 Token |
| stop | 停止序列 |
| tools | 工具定义 |
| tool_choice | 工具选择 |
| response_format | 响应格式 |
| seed | 随机种子 |
| frequency_penalty | 频率惩罚 |
| presence_penalty | 存在惩罚 |

参数能力建议采用：

- supported
- unsupported
- unknown

不能把所有 OpenAI 参数无条件发送给所有 Provider。

---

## 9. Provider 请求转换规范

### 9.1 请求转换流程

```text
ChatRequest
    |
    v
参数能力校验
    |
    v
模型 ID 映射
    |
    v
消息格式转换
    |
    v
工具定义转换
    |
    v
响应格式转换
    |
    v
Provider Request
```

### 9.2 模型 ID 映射

必须区分：

- ModelFlow 内部模型 ID。
- Model Alias。
- Provider 模型 ID。
- 上游 API 实际使用的 model 字段。

示例：

```text
内部模型 ID:
model_001

用户调用别名:
fast-chat

Provider:
DeepSeek

上游模型 ID:
deepseek-chat
```

Provider Adapter 最终只接收经过验证的上游模型 ID。

### 9.3 参数转换

参数转换必须遵循：

- 不支持的参数不得静默丢弃。
- 可以安全映射的参数执行映射。
- 存在语义差异的参数必须明确标记。
- 不可映射参数返回 `MODEL_CAPABILITY_UNSUPPORTED` 或 `REQ_UNSUPPORTED_PARAMETER`。
- 允许通过明确的兼容配置启用安全降级，但必须记录。

### 9.4 消息转换

消息转换不得：

- 丢弃 system 消息。
- 将 developer 消息合并进 user 消息。
- 修改受保护的代码块。
- 随意删除 tool_call_id。
- 修改工具调用参数。
- 丢弃多模态消息内容。

如果目标 Provider 不支持某种消息格式，应返回明确错误，而不是静默转换成不等价的格式。

---

## 10. Provider 响应转换规范

### 10.1 统一响应要求

无论上游返回什么结构，最终都必须转换成 ChatResponse。

转换包括：

- Response ID。
- Model。
- Choices。
- Message。
- Tool Calls。
- Finish Reason。
- Usage。
- CreatedAt。

### 10.2 Finish Reason 统一

建议内部统一：

| 内部值 | 说明 |
|---|---|
| stop | 正常结束 |
| length | 达到输出长度限制 |
| tool_calls | 工具调用 |
| content_filter | 内容过滤 |
| error | 异常结束 |
| unknown | 上游未提供或无法识别 |

上游原始值应保留在内部诊断信息中，不直接依赖上游原始枚举作为内部业务判断。

### 10.3 Tool Calls

必须正确处理：

- 工具名称。
- 工具调用 ID。
- 参数 JSON。
- 流式参数分片。
- 多工具调用。
- 并行工具调用能力。

Provider Adapter 只转换工具调用信息，不执行工具。

### 10.4 JSON 输出

如果 Provider 声称支持 JSON Mode 或 Structured Output：

- 必须根据实际接口转换参数。
- 必须区分 JSON Mode 与 JSON Schema Structured Output。
- 不支持时不能伪装支持。
- 响应 JSON 格式的最终验证由上层负责。

---

## 11. Provider 错误转换规范

### 11.1 统一错误模型

Provider Adapter 必须将上游错误转换为内部 AppError。

建议结构：

```go
type ProviderError struct {
    ProviderType string
    ProviderCode string

    HTTPStatus   int
    Message      string

    RetryAfter   time.Duration

    Category     ProviderErrorCategory

    Cause        error
}
```

ProviderError 应由统一错误模块包装为 AppError，避免维护两套互相独立的业务错误体系。

### 11.2 ProviderErrorCategory

```go
type ProviderErrorCategory string

const (
    ProviderErrAuthentication ProviderErrorCategory = "authentication"
    ProviderErrRateLimit      ProviderErrorCategory = "rate_limit"
    ProviderErrTimeout        ProviderErrorCategory = "timeout"
    ProviderErrUnavailable    ProviderErrorCategory = "unavailable"
    ProviderErrOverloaded     ProviderErrorCategory = "overloaded"
    ProviderErrInvalidRequest ProviderErrorCategory = "invalid_request"
    ProviderErrBadResponse    ProviderErrorCategory = "bad_response"
    ProviderErrUnknown        ProviderErrorCategory = "unknown"
)
```

### 11.3 错误映射表

| 上游错误 | 内部错误码 | HTTP | 重试建议 |
|---|---|---:|---|
| 认证失败 | PROVIDER_AUTH_FAILED | 502 | 否 |
| 上游限流 | PROVIDER_RATE_LIMITED | 429 | 条件重试 |
| 上游超时 | PROVIDER_TIMEOUT | 504 | 条件重试 |
| 连接失败 | PROVIDER_CONNECTION_FAILED | 502 | 条件重试 |
| 服务不可用 | PROVIDER_UNAVAILABLE | 503 | 条件重试 |
| 上游过载 | PROVIDER_OVERLOADED | 503 | 条件重试 |
| 响应格式错误 | PROVIDER_BAD_RESPONSE | 502 | 通常否 |
| 请求被拒绝 | PROVIDER_REQUEST_REJECTED | 400/422 | 否 |
| 熔断开启 | PROVIDER_CIRCUIT_OPEN | 503 | 等待恢复或换候选 |

具体错误码及对外 HTTP 映射以 MF-03-009 为准。

### 11.4 错误信息脱敏

不得向客户端暴露：

- 上游完整错误堆栈。
- Provider API Key。
- Authorization Header。
- 内部 Base URL 中的凭据。
- 数据库连接信息。
- 内部网络拓扑。
- 服务器文件路径。
- 内部请求头。
- 其他租户信息。

必须保留用于内部诊断的安全错误摘要。

---

## 12. HTTP Client 规范

### 12.1 HTTP Client 管理

每个 Provider 不应为每次请求创建一个全新的 HTTP Client。

建议：

- 复用 HTTP Transport。
- 连接池配置可调。
- 支持连接超时。
- 支持 TLS 验证。
- 支持代理配置。
- 支持最大空闲连接数。
- 支持最大连接数。
- 支持响应体大小限制。
- 支持连接资源清理。

### 12.2 推荐初始配置

以下为第一阶段建议默认值，必须配置化，不能作为不可修改的常量。

| 参数 | 建议值 |
|---|---:|
| 连接超时 | 5 秒 |
| TLS 握手超时 | 5 秒 |
| 空闲连接超时 | 90 秒 |
| 最大空闲连接数 | 100 |
| 单主机最大空闲连接数 | 20 |
| 单主机最大活动连接数 | 50 |
| 非流式请求默认超时 | 120 秒 |
| 流式请求默认总超时 | 300 秒 |
| 响应头超时 | 30 秒 |

长上下文或慢速模型可能需要更长超时，实际值由模型和 Provider 配置决定。

### 12.3 超时传播

所有上游调用必须接收 `context.Context`。

```go
func (a *OpenAIAdapter) Chat(
    ctx context.Context,
    req *ChatRequest,
) (*ChatResponse, error) {
    if err := ctx.Err(); err != nil {
        return nil, err
    }

    // 构造上游请求
    // 使用 ctx 发起 HTTP 请求
    // 解析响应
    // 返回统一结果

    return nil, nil
}
```

禁止：

- 使用不受控的 `context.Background()` 发起业务请求。
- 忽略客户端取消。
- 超时后继续读取上游响应。
- 在取消后继续执行无用 Goroutine。

### 12.4 SSRF 防护

Provider Base URL 属于高风险输入。

必须防范：

- localhost 非授权访问。
- 云元数据地址访问。
- 内网敏感服务访问。
- 任意端口扫描。
- DNS Rebinding。
- 通过 HTTP 重定向访问内网。
- 非法协议。
- URL 凭据泄露。

安全要求：

1. 仅允许 http/https。
2. 默认优先 https。
3. 本地 Ollama 等场景允许用户明确配置 HTTP。
4. 云端 Provider 不允许随意访问内网地址。
5. 对 DNS 解析结果进行 IP 策略校验。
6. 禁止或严格限制跨域重定向。
7. 限制端口范围。
8. 每次请求不得绕过安全校验。
9. 不允许用户通过 ExtraConfig 修改 SSRF 安全策略。
10. 所有安全例外必须显式授权并审计。

---

## 13. 认证与密钥管理

### 13.1 密钥管理原则

Provider API Key 必须通过 Credential Manager 管理。

业务数据库不得保存 API Key 明文。

建议存储结构：

```go
type CredentialRef struct {
    ID        string
    TenantID  string
    ProviderID string
    SecretRef string
}
```

### 13.2 密钥使用流程

```text
Provider Adapter
    |
    v
Credential Manager
    |
    v
读取加密凭据
    |
    v
解密到受控内存
    |
    v
构造 Authorization Header
    |
    v
发送上游请求
```

### 13.3 安全约束

- API Key 不得写入日志。
- API Key 不得写入错误详情。
- API Key 不得返回前端。
- 修改 API Key 时使用独立接口。
- 普通 Provider 更新接口不允许覆盖密钥字段。
- 密钥轮换必须支持（V1 口径：指单个 Key 的更新/替换，由 `PUT /api/v1/providers/{id}` 提供；**不是多 Key 并发轮换**，后者不在 V1 范围，见 `docs/14-ai-development/06` F3-2）。
- Provider 删除时按密钥保留策略处理。
- 密钥读取必须经过租户权限校验。
- 日志中对 Authorization Header 统一脱敏。

---

## 14. Provider 健康检查规范

### 14.1 健康状态

```go
type HealthState string

const (
    HealthHealthy   HealthState = "healthy"
    HealthDegraded  HealthState = "degraded"
    HealthUnhealthy HealthState = "unhealthy"
    HealthUnknown   HealthState = "unknown"
)
```

### 14.2 HealthStatus

```go
type HealthStatus struct {
    State       HealthState

    CheckedAt   time.Time
    LatencyMS   int64

    Message     string

    ErrorCode   string
}
```

### 14.3 健康检查层级

建议分为：

| 层级 | 检查方式 | 用途 |
|---|---|---|
| L1 | DNS/TCP/TLS | 网络连接检查 |
| L2 | Provider API | API 可访问性 |
| L3 | 模型列表或模型详情 | 模型服务可用性 |
| L4 | 实际推理 | 可选主动测试 |

第一阶段默认使用 L1/L2，必要时使用 L3。

L4 必须由管理员主动触发或通过低频受控任务执行，不应频繁消耗模型 Token。

### 14.4 健康检查频率

建议初始配置：

- 默认每 60 秒检查一次。
- 超时 5 秒。
- 连续失败 3 次标记 Unhealthy。
- 连续成功 2 次恢复 Healthy。

这些参数应可配置。

健康状态必须考虑：

- 检查结果时间。
- 最近一次失败。
- 最近一次成功。
- 错误类型。
- 是否人为禁用。
- 熔断状态。

健康检查失败不等于模型能力失效，必须分开记录。

---

## 15. Provider 与 Model Registry 的协作

### 15.1 职责划分

Provider 管理：

- Provider 类型。
- Base URL。
- 认证方式。
- 连接状态。
- Adapter 实例。
- 上游错误。
- 上游调用能力。

Model Registry 管理：

- Model ID。
- 模型名称。
- Provider 关联。
- 上游模型 ID。
- 模型能力。
- 上下文窗口。
- 最大输出 Token。
- 模型状态。
- 价格版本。
- 能力验证信息。

### 15.2 模型发现接口

建议增加可选能力：

```go
type ModelDiscovery interface {
    ListModels(
        ctx context.Context,
    ) ([]DiscoveredModel, error)
}
```

模型发现结果：

```go
type DiscoveredModel struct {
    ProviderModelID string
    DisplayName     string

    Capabilities    ModelCapability

    RawMetadata     map[string]any
}
```

发现接口不是所有 Provider 都必须支持。

不支持模型列表查询的 Provider，可以通过管理后台手动注册模型。

### 15.3 模型发现约束

- 不得自动将发现的模型直接启用。
- 不得自动覆盖管理员维护的模型能力。
- 不得自动修改模型价格。
- 不得因为上游模型暂时不可见就删除历史模型记录。
- 模型变更必须记录审计日志。
- 发现结果需要进行字段清洗。

---

## 16. Provider 调用生命周期

### 16.1 非流式调用

```mermaid
sequenceDiagram
    participant A as Application
    participant M as Provider Manager
    participant P as Provider Adapter
    participant U as Upstream API
    participant C as Cost

    A->>M: Get Provider
    M-->>A: Adapter
    A->>P: Chat
    P->>P: Validate Request
    P->>P: Convert Request
    P->>U: HTTP Request
    U-->>P: HTTP Response
    P->>P: Convert Response
    P-->>A: ChatResponse
    A->>C: Submit Usage
```

### 16.2 流式调用

```mermaid
sequenceDiagram
    participant A as Application
    participant P as Provider Adapter
    participant U as Upstream API

    A->>P: ChatStream
    P->>U: Open Stream
    U-->>P: Stream Connected
    P-->>A: Stream
    loop Stream Events
        U-->>P: Provider Chunk
        P->>P: Parse Chunk
        P-->>A: StreamEvent
    end
    A->>P: Close
    P->>U: Close Response Body
```

### 16.3 状态要求

Provider Adapter 内部应明确：

- 初始化状态。
- 可调用状态。
- 关闭状态。
- 连接异常状态。

关闭中的 Adapter 不应继续接受新请求。

正在执行的请求应按优雅关闭策略处理。

---

## 17. 超时、重试与故障转移

### 17.1 重试责任

Provider Adapter 负责：

- 返回准确的错误类别。
- 解析 Retry-After。
- 保留上游请求状态信息。
- 正确释放资源。

Application 的统一 Retry Executor 负责：

- 决定是否重试。
- 选择等待时间。
- 控制最大尝试次数。
- 决定是否切换模型。
- 校验预算。
- 校验请求幂等性。

Router 只负责候选模型选择和排序。

### 17.2 禁止重复重试

不得在 Gateway、Application、Provider Adapter 三层分别配置独立重试循环。

所有重试必须纳入统一请求的尝试次数和时间预算。

### 17.3 Provider Adapter 重试要求

默认不执行隐式业务重试。

特殊场景下，仅允许在能够证明请求尚未发送、连接尚未建立或协议层明确安全的情况下进行受控底层重试，并且必须向上层暴露尝试信息。

### 17.4 故障转移

非流式请求可以由 Application 重新选择候选模型，但必须满足：

- 当前错误允许切换。
- 请求可以安全重放。
- 工具调用不存在未处理副作用。
- 预算允许。
- 请求 deadline 尚未到期。
- 候选模型满足能力和隐私要求。

流式请求一旦向客户端输出可见内容，禁止切换模型拼接结果。

详细规则以 MF-03-009 为准。

---

## 18. 并发与资源隔离

### 18.1 并发控制

每个 Provider 应支持：

- 最大并发请求数。
- 最大流式连接数。
- 最大 HTTP 活动连接数。
- 请求队列限制。
- 连接池限制。

### 18.2 Bulkhead

不同 Provider 之间应进行资源隔离。

例如：

```text
Ollama Provider
    最大并发：4

DeepSeek Provider
    最大并发：30

OpenAI Provider
    最大并发：50
```

以上仅为配置示例，不代表真实服务能力。

某个 Provider 阻塞时，不得耗尽整个 ModelFlow AI 的所有请求处理资源。

### 18.3 本地 Ollama 特殊要求

Ollama 属于本地模型服务，必须考虑：

- GPU 显存不足。
- CPU 推理资源不足。
- 模型加载耗时。
- 模型切换耗时。
- 并发推理限制。
- 模型不存在。
- Ollama 服务未启动。
- 模型正在下载。
- 模型上下文配置差异。

不得将 Ollama 请求超时简单判定为服务永久不可用。

本地模型并非零成本，资源成本由 Cost 模块核算，不由 Provider Adapter 自行计算。

---

## 19. Provider 监控与日志

### 19.1 结构化日志字段

每次 Provider 调用建议记录：

| 字段 | 说明 |
|---|---|
| request_id | 请求 ID |
| trace_id | 链路追踪 ID |
| attempt_id | 单次尝试 ID |
| tenant_id | 租户 ID |
| provider_id | Provider ID |
| provider_type | Provider 类型 |
| model_id | 内部模型 ID |
| upstream_model | 上游模型 ID |
| latency_ms | 调用耗时 |
| status | 成功或失败 |
| error_code | 错误码 |
| http_status | 上游 HTTP 状态 |
| stream | 是否流式 |
| usage_source | Usage 来源 |
| prompt_tokens | 输入 Token |
| completion_tokens | 输出 Token |

### 19.2 禁止记录的字段

- API Key。
- Authorization Header。
- 完整用户 Prompt。
- 完整工具参数。
- 用户隐私信息。
- 未脱敏上游错误响应。
- 密钥解密结果。

### 19.3 关键监控指标

建议至少提供：

```text
provider_requests_total
provider_errors_total
provider_latency_seconds
provider_active_requests
provider_stream_active
provider_timeout_total
provider_retry_total
provider_health_state
provider_usage_unknown_total
provider_connection_errors_total
```

指标标签必须控制基数。

不要将 request_id、user_id、API Key 等高基数字段作为 Prometheus Label。

---

## 20. 数据库与配置管理要求

Provider 配置和模型配置应与 Provider Adapter 代码分离。

建议涉及以下实体：

### 20.1 providers

主要字段：

- id
- tenant_id
- name
- provider_type
- base_url
- credential_ref
- enabled
- timeout_seconds
- max_concurrency
- config_json
- created_at
- updated_at

### 20.2 provider_health

主要字段：

- id
- provider_id
- state
- last_checked_at
- last_success_at
- last_failure_at
- latency_ms
- error_code
- updated_at

### 20.3 models

主要字段：

- id
- tenant_id
- provider_id
- model_name
- upstream_model_id
- enabled
- context_window
- max_output_tokens
- capabilities_json
- capability_source
- capability_verified_at
- created_at
- updated_at

### 20.4 model_prices

主要字段：

- id
- model_id
- input_price
- output_price
- currency
- effective_from
- effective_to
- version
- created_at

价格信息应支持版本化，不允许直接覆盖已经生效的历史价格。

具体数据库结构以 MF-02 系列文档为准，本文件不重新定义数据库的最终 Schema。

---

## 21. 标准 Adapter 开发规范

### 21.1 目录结构

```text
internal/
├── provider/
│   ├── adapter/
│   │   ├── interface.go
│   │   ├── types.go
│   │   ├── registry.go
│   │   ├── factory.go
│   │   ├── manager.go
│   │   │
│   │   ├── ollama/
│   │   │   ├── adapter.go
│   │   │   ├── factory.go
│   │   │   ├── client.go
│   │   │   ├── request.go
│   │   │   ├── response.go
│   │   │   ├── stream.go
│   │   │   ├── error.go
│   │   │   └── adapter_test.go
│   │   │
│   │   ├── openai/
│   │   │   ├── adapter.go
│   │   │   ├── factory.go
│   │   │   ├── client.go
│   │   │   ├── request.go
│   │   │   ├── response.go
│   │   │   ├── stream.go
│   │   │   ├── error.go
│   │   │   └── adapter_test.go
│   │   │
│   │   ├── deepseek/
│   │   │   ├── adapter.go
│   │   │   ├── factory.go
│   │   │   ├── client.go
│   │   │   ├── request.go
│   │   │   ├── response.go
│   │   │   ├── stream.go
│   │   │   ├── error.go
│   │   │   └── adapter_test.go
│   │   │
│   │   ├── anthropicpayg/       # anthropic_payg：原生 Messages 协议，独立实现四个接口方法
│   │   │   ├── adapter.go
│   │   │   └── adapter_test.go
│   │   │
│   │   └── openai_compatible/
│   │       ├── adapter.go
│   │       ├── factory.go
│   │       ├── client.go
│   │       ├── request.go
│   │       ├── response.go
│   │       ├── stream.go
│   │       ├── error.go
│   │       └── adapter_test.go
│   │
│   ├── capability/
│   │   ├── capability.go
│   │   └── validator.go
│   │
│   ├── credential/
│   │   ├── manager.go
│   │   └── encryption.go
│   │
│   ├── health/
│   │   ├── checker.go
│   │   └── scheduler.go
│   │
│   ├── httpclient/
│   │   ├── factory.go
│   │   └── transport.go
│   │
│   └── errors/
│       ├── mapper.go
│       └── provider_error.go
```

目录可以根据实际代码组织调整，但不得将所有 Provider 实现堆放在同一个文件中。

### 21.2 Adapter 命名规范

统一使用：

```text
OllamaAdapter
OpenAIAdapter
DeepSeekAdapter
OpenAICompatibleAdapter
```

Factory：

```text
OllamaFactory
OpenAIFactory
DeepSeekFactory
OpenAICompatibleFactory
```

### 21.3 开发约束

- Adapter 不得直接操作数据库。
- Adapter 不得直接修改 Provider 配置。
- Adapter 不得读取任意环境变量绕过配置管理。
- Adapter 不得在包初始化阶段执行网络请求。
- Adapter 不得将密钥写入结构体日志。
- Adapter 必须支持并发调用。
- Adapter 必须支持 context 取消。
- Adapter 必须正确关闭 HTTP Response Body。
- Adapter 必须设置请求和响应大小限制。
- Adapter 必须处理 JSON 解码异常。
- Adapter 必须处理 SSE 不完整数据。
- Adapter 必须对上游协议异常返回明确错误。

---

## 22. 第一阶段 Adapter 实施要求

### 22.1 Ollama Adapter

必须实现：

- Ollama Base URL 配置。
- 本地服务连接。
- Chat 请求转换。
- 非流式响应。
- 流式响应。
- 模型名称映射。
- 模型列表发现（可选接口）。
- 健康检查。
- Token Usage 解析。
- Ollama 错误映射。

重点测试：

- Ollama 未启动。
- 模型不存在。
- 模型加载超时。
- GPU/CPU 推理慢。
- 流式 JSON Lines 解析。
- 客户端取消。
- 多并发调用。

### 22.2 OpenAI Adapter

必须实现：

- API Key 认证。
- Base URL。
- Chat Completions。
- 非流式响应。
- 流式响应。
- Tool Calling。
- Usage 解析。
- Finish Reason 转换。
- 错误映射。
- 健康检查。

其他 API 能力如 Embeddings，应通过独立能力接口逐步扩展，不得混入 Chat Adapter 中形成不清晰职责。

### 22.3 DeepSeek Adapter

必须实现：

- API Key 认证。
- Base URL 配置。
- 模型 ID 映射。
- Chat 请求。
- 非流式响应。
- 流式响应。
- Tool Calling（根据实际模型和 API 能力）。
- Usage 解析。
- 错误映射。
- 健康检查。

DeepSeek 的不同模型可能存在能力差异，不能把 Provider 级能力直接当作所有模型的能力。

### 22.4 OpenAI Compatible Adapter

必须实现：

- 自定义 Base URL。
- API Key 配置。
- 自定义模型名称。
- Chat Completions。
- 非流式响应。
- 流式响应。
- 可配置请求头（白名单）。
- 可配置超时。
- 错误映射。
- 健康检查。

注意：

OpenAI Compatible 不代表所有参数和响应格式完全一致。

必须提供兼容能力配置：

```json
{
  "compatibility": {
    "chat_completions": true,
    "streaming": true,
    "tool_calling": false,
    "json_mode": false,
    "usage_in_stream": false
  }
}
```

该配置必须经过 Schema 验证，不能由不可信输入随意修改。

---

## 23. 测试规范

### 23.1 单元测试

每个 Adapter 必须包含：

- 配置初始化测试。
- 请求转换测试。
- 响应转换测试。
- 错误转换测试。
- Usage 解析测试。
- Finish Reason 测试。
- Tool Call 测试。
- 流式解析测试。
- 超时测试。
- 取消测试。
- Close 测试。

### 23.2 Mock HTTP 测试

使用 `httptest.Server` 模拟上游服务。

至少模拟：

1. HTTP 200 正常响应。
2. HTTP 400 参数错误。
3. HTTP 401 认证错误。
4. HTTP 429 限流。
5. HTTP 500 上游异常。
6. HTTP 502 网关错误。
7. HTTP 503 服务不可用。
8. HTTP 504 上游超时。
9. 错误 JSON。
10. 空响应体。
11. 超大响应体。
12. SSE 正常流。
13. SSE 中途断开。
14. SSE 格式错误。
15. 客户端主动取消。

### 23.3 并发测试

必须执行：

```bash
go test -race ./internal/provider/...
```

重点验证：

- 多 Goroutine 并发调用。
- 配置重新加载。
- Provider Close。
- Stream Close。
- Manager 实例缓存。
- 健康状态更新。

### 23.4 集成测试

每种 Provider 至少需要：

- 一个真实可用环境的手工集成测试。
- 一个非流式测试。
- 一个流式测试。
- 一个异常测试。

真实 Provider 集成测试应使用独立测试密钥和可控预算，不能成为 CI 必须依赖的外部服务。

---

## 24. 安全测试要求

必须覆盖：

- API Key 脱敏。
- Authorization Header 脱敏。
- Base URL SSRF 防护。
- DNS Rebinding 防护。
- 非法 URL。
- 重定向限制。
- 响应体大小限制。
- 超时和取消。
- 租户 Provider 隔离。
- 跨租户 Credential 访问。
- ExtraConfig 非法字段。
- 日志敏感字段扫描。

禁止通过错误日志或调试接口返回完整上游请求内容。

---

## 25. AI 编程工具实施约束

AI 编程工具必须遵循以下要求：

### 25.1 开发前

先检查：

- 现有 Provider 模块代码。
- AppError 实现。
- Model Registry 接口。
- Provider 数据表。
- Credential Manager。
- HTTP Client 公共实现。
- OpenAI Compatible API 数据结构。

禁止重复创建已有功能。

### 25.2 开发过程中

必须按以下顺序：

1. 定义统一接口。
2. 定义统一请求和响应结构。
3. 实现 Provider Registry。
4. 实现 Factory。
5. 实现 Provider Manager。
6. 实现 HTTP Client Factory。
7. 实现 Credential Manager 接入。
8. 实现统一错误映射。
9. 实现非流式调用。
10. 实现流式调用。
11. 实现 Usage 解析。
12. 实现健康检查。
13. 实现单元测试。
14. 实现集成测试。

### 25.3 禁止行为

- 不允许为每个 Provider 单独设计完全不同的业务接口。
- 不允许把 Provider 判断写入 Application 核心业务流程。
- 不允许在 Adapter 内部自行路由。
- 不允许在 Adapter 内部无上限重试。
- 不允许把 Token Usage 缺失当成零。
- 不允许将未知模型能力默认为全部支持。
- 不允许把密钥写入日志。
- 不允许忽略流式连接关闭。
- 不允许静默丢弃不支持的参数。
- 不允许使用空实现冒充功能完成。
- 不允许只编译通过而没有测试。

### 25.4 代码交付要求

每个 Adapter 交付时必须提供：

- 完整 Go 源码。
- 接口实现。
- 配置 Schema。
- 单元测试。
- Mock HTTP 测试。
- 流式测试。
- 错误映射表。
- 能力支持表。
- README。
- 已知限制说明。

---

## 26. 第一阶段开发任务拆分

### P0：Provider 基础架构

| 任务编号 | 任务 | 交付内容 |
|---|---|---|
| MF-PROV-001 | 定义 Provider 接口 | Adapter、Stream、Factory |
| MF-PROV-002 | 定义统一数据结构 | ChatRequest、ChatResponse、Usage |
| MF-PROV-003 | 实现 Provider Registry | 类型注册和查询 |
| MF-PROV-004 | 实现 Provider Factory | Adapter 实例创建 |
| MF-PROV-005 | 实现 Provider Manager | 实例管理、重载、关闭 |
| MF-PROV-006 | 实现 HTTP Client Factory | 连接池、超时、TLS |
| MF-PROV-007 | 接入 Credential Manager | 密钥安全读取 |
| MF-PROV-008 | 实现统一错误映射 | ProviderError → AppError |

### P0：首批 Adapter

| 任务编号 | 任务 | 交付内容 |
|---|---|---|
| MF-PROV-009 | Ollama Adapter | 本地模型调用 |
| MF-PROV-010 | OpenAI Adapter | OpenAI API 调用 |
| MF-PROV-011 | DeepSeek Adapter | DeepSeek API 调用 |
| MF-PROV-012 | OpenAI Compatible Adapter | 自定义兼容接口 |

### P1：能力与运维

| 任务编号 | 任务 | 交付内容 |
|---|---|---|
| MF-PROV-013 | 模型能力描述 | Capability Schema |
| MF-PROV-014 | 模型发现 | ListModels |
| MF-PROV-015 | 健康检查 | Health Checker |
| MF-PROV-016 | Provider Metrics | 监控指标 |
| MF-PROV-017 | 并发隔离 | Bulkhead |
| MF-PROV-018 | 配置热加载 | 优雅切换实例 |

### P2：扩展能力

| 任务编号 | 任务 | 交付内容 |
|---|---|---|
| MF-PROV-019 | Anthropic Adapter | ✅ 已交付：`anthropic_payg`，原生 Messages 协议出站 + 网关入站兼容 `/v1/messages`；Gemini 等新协议待接入 |
| MF-PROV-020 | Gemini Adapter | 新协议接入 |
| MF-PROV-021 | Azure OpenAI Adapter | 企业服务接入 |
| MF-PROV-022 | vLLM Adapter | 自托管推理接入 |

---

## 27. 验收标准

### 27.1 架构验收

- [ ] 所有 Provider 实现统一 Adapter 接口。
- [ ] Provider 可以通过 Factory 创建。
- [ ] Provider 可以通过 Manager 管理。
- [ ] Provider 类型可以注册和查询。
- [ ] 新增 Provider 不需要修改 Application 核心流程。
- [ ] Provider 不直接访问业务数据库。
- [ ] Router 与 Provider Adapter 解耦。

### 27.2 功能验收

- [ ] Ollama 非流式调用成功。
- [ ] Ollama 流式调用成功。
- [ ] OpenAI 非流式调用成功。
- [ ] OpenAI 流式调用成功。
- [ ] DeepSeek 非流式调用成功。
- [ ] DeepSeek 流式调用成功。
- [ ] OpenAI Compatible 非流式调用成功。
- [ ] OpenAI Compatible 流式调用成功。
- [ ] 所有 Provider 返回统一 ChatResponse。
- [ ] 所有 Provider 正确解析 Finish Reason。
- [ ] 所有 Provider 正确处理 Usage 缺失。

### 27.3 稳定性验收

- [ ] 支持并发调用。
- [ ] 支持 context 取消。
- [ ] 支持超时控制。
- [ ] 支持流式断连处理。
- [ ] 支持连接资源释放。
- [ ] 支持 Provider 配置重载。
- [ ] 不发生无限重试。
- [ ] 不发生无上限 Goroutine 泄漏。

### 27.4 安全验收

- [ ] API Key 不以明文持久化。
- [ ] API Key 不出现在日志中。
- [ ] Base URL SSRF 防护有效。
- [ ] 不允许跨租户访问 Provider。
- [ ] ExtraConfig 经过验证。
- [ ] 上游错误响应经过脱敏。
- [ ] 不暴露内部服务地址和堆栈。

### 27.5 工程验收

必须通过：

```bash
gofmt -w .
go vet ./...
go test ./...
go test -race ./internal/provider/...
```

同时完成：

- Linux Docker 测试。
- Windows 编译测试。
- Windows 实际启动测试。
- 本地 Ollama 集成测试。
- 云端 Provider 集成测试。
- 流式请求长连接测试。

---

## 28. 与其他设计文档的关系

本规范必须与以下文档保持一致：

| 文档 | 关系 |
|---|---|
| MF-01-001 系统总体架构设计说明书 | Provider 模块整体架构 |
| MF-01-002 模块边界与职责设计说明书 | 模块职责和依赖边界 |
| MF-01-003 核心业务流程与时序设计说明书 | Provider 调用时序 |
| MF-02 数据库系列文档 | Provider、Model 数据存储 |
| MF-03-001 统一 API 接口总体设计说明书 | API 统一协议 |
| MF-03-002 OpenAI 兼容 API 详细设计说明书 | 对外请求和响应 |
| MF-03-003 管理后台 API 详细设计说明书 | Provider 管理接口 |
| MF-03-004 Provider 管理与模型注册 API 详细设计说明书 | Provider 管理与模型注册 |
| MF-03-009 统一错误码、异常响应与重试策略 API 详细设计说明书 | 错误和重试 |
| 后续 MF-04-002 Ollama Adapter 详细开发任务书 | Ollama 实现 |
| 后续 MF-04-003 OpenAI Compatible Adapter 详细开发任务书 | 兼容接口实现 |

如果具体 Adapter 实现与统一规范存在冲突，应先明确差异并更新对应设计文档，不允许在代码中无记录地形成特殊规则。

---

## 29. 最终设计结论

ModelFlow AI 的 Provider 模块采用：

**统一 Adapter 接口 + 静态 Factory 注册 + Provider Manager + Model Capability + 统一错误映射 + 统一流式事件模型。**

第一阶段优先完成 Ollama、OpenAI、DeepSeek 和 OpenAI Compatible 四种 Adapter。

Provider 只负责上游模型服务的协议适配与调用执行；Application 负责业务编排和重试决策；Router 负责模型候选筛选和排序；Model Registry 负责模型能力管理；Cost 和 Budget 分别负责费用核算与预算控制。

通过该设计，后续增加新的模型服务时，原则上只需要新增对应 Adapter、Factory、能力声明和测试，不应修改 Gateway、Router 或 Application 的核心业务逻辑。

**本规范是所有 Provider Adapter 的强制开发基线。**