# MF-08-001 Token 统计、计量与准确性管理设计说明书

**文档编号：** MF-08-001  
**文档名称：** Token 统计、计量与准确性管理设计说明书  
**版本：** V1.0  
**所属模块：** 08-accounting / Cost & Usage  
**适用项目：** ModelFlow AI  
**技术栈：** Go、Vue 3、TypeScript、PostgreSQL、Docker Compose  
**文档状态：** 开发设计基线

---

## 1. 文档目标

本文档用于指导 ModelFlow AI Token 统计、计量和准确性管理模块的设计、开发、测试及验收。

ModelFlow AI 通过统一 Gateway 接收用户请求，并根据任务特征选择不同 Provider 和模型。不同模型在 Tokenizer、计量规则、Usage 返回格式、缓存计费、多模态计费及价格单位等方面存在差异。

因此，平台必须建立统一的 Token 计量体系，解决以下问题：

1. 统一统计输入 Token、输出 Token、总 Token。
2. 支持不同模型和 Provider 的 Token 计量方式。
3. 区分 Provider 实际返回值、Tokenizer 精确计算值和通用估算值。
4. 在调用前预测 Token，在调用后校准 Token。
5. 统计 Prompt 优化、上下文压缩、模型升级、重试等过程产生的额外 Token。
6. 支持文本、图片、音频、视频等多模态请求的计量扩展。
7. 识别 Token Usage 缺失、异常、重复、冲突及无法核实的情况。
8. 为 Cost、Budget、Router、Quality 和 Dashboard 提供统一计量数据。
9. 支持按租户、API Key、Provider、模型、请求、任务和时间范围统计。
10. 保证 Token 统计过程可追溯、可校准、可审计。

本模块的核心目标不是简单累加 Token，而是建立一套可解释、可追踪、可校准的统一计量基础。

## 2. 模块定位与职责边界

### 2.1 模块定位

Token Metering 是 ModelFlow AI Accounting 子系统中的基础计量能力。

负责在模型调用前、调用中和调用后采集、估算、校验及记录 Token 使用量，为成本核算、预算管理、模型路由和运营分析提供数据。

整体关系：

```text
                    Gateway
                       |
                  Application
                       |
             +---------+----------+
             |                    |
        Prompt Engine           Router
             |                    |
             |               Token Predictor
             |                    |
             +---------+----------+
                       |
                 Provider Adapter
                       |
                  上游模型
                       |
                 Provider Usage
                       |
                Token Metering
                       |
             +---------+----------+
             |                    |
         Cost Ledger          Usage Analytics
             |                    |
          Budget             Dashboard
```

### 2.2 职责范围

| 功能 | 是否负责 | 说明 |
|---|---|---|
| 输入 Token 统计 | 是 | 统计请求输入 Token |
| 输出 Token 统计 | 是 | 统计模型输出 Token |
| 总 Token 统计 | 是 | 汇总输入和输出 Token |
| Token 预估 | 是 | 调用前预测 |
| Token 实际值采集 | 是 | 解析 Provider Usage |
| Tokenizer 计算 | 是 | 调用模型专属 Tokenizer |
| 通用 Token 估算 | 是 | 缺少专属 Tokenizer 时降级 |
| 多模态计量 | 是 | 记录图片、音频、视频等计量信息 |
| Token 准确性评估 | 是 | 记录来源、精度和校准结果 |
| 模型价格管理 | 否 | 由 Cost 模块负责 |
| 最终费用计算 | 否 | 由 Cost 模块负责 |
| 预算预留与扣减 | 否 | 由 Budget 模块负责 |
| 模型选择 | 否 | 由 Router 负责 |
| Prompt 优化 | 否 | 由 Prompt Engine 负责 |
| Provider 协议转换 | 否 | 由 Provider Adapter 负责 |

### 2.3 模块设计原则

必须遵循以下原则：

1. Token 统计和费用计算分离。
2. 调用前估算和调用后实际统计分离。
3. 实际 Usage、Tokenizer 计算值和通用估算值必须明确区分。
4. 不允许将未知 Token 数量默认记为零。
5. 不允许将估算值标记为 Provider 实际 Usage。
6. 不同 Provider 的 Usage 字段必须通过 Adapter 转换成统一结构。
7. 原始 Usage 数据应保留必要快照，方便排查计量差异。
8. 任何 Token 计量修正都必须保留修正前后的数据。
9. 每次模型调用必须拥有独立的计量记录。
10. 一个业务任务可能产生多次模型调用，不能把任务和调用混为一条记录。
11. Prompt 优化、Judge 评估、重试和质量升级产生的 Token 必须计入任务总消耗。
12. Token 统计不应因为某个 Provider 返回异常而阻塞用户请求。

## 3. Token 计量基础模型

### 3.1 计量对象

系统至少支持以下计量对象：

| 对象 | 说明 |
|---|---|
| Request | Gateway 接收到的一次外部 API 请求 |
| Task | Application 内部完整业务任务 |
| Attempt | Task 中的一次模型调用尝试 |
| Provider Call | 一次实际 Provider 上游请求 |
| Optimization | Prompt 优化过程中的模型调用 |
| Evaluation | Quality Judge 评估过程中的模型调用 |
| Tool Interaction | 工具调用相关的模型请求和响应 |
| Stream | 流式模型调用 |
| Modality | 图片、音频、视频等非纯文本输入输出 |

一个 Task 可以包含多个 Attempt，一个 Attempt 可以对应一个 Provider Call。

例如：

```text
Task: task_001
  |
  +-- Attempt 1
  |     +-- Provider Call: deepseek-chat
  |
  +-- Quality Evaluation
  |     +-- Provider Call: judge-model
  |
  +-- Attempt 2
        +-- Provider Call: openai-model
```

上述过程产生的 Token 必须分别记录，最终统一汇总到 Task。

### 3.2 Token 类型

统一定义以下 Token 计量字段：

| 字段 | 含义 |
|---|---|
| input_tokens | 输入 Token |
| output_tokens | 输出 Token |
| total_tokens | 总 Token |
| cached_input_tokens | 缓存命中的输入 Token |
| cache_creation_tokens | 写入缓存的 Token |
| reasoning_tokens | 推理 Token |
| audio_input_tokens | 音频输入 Token |
| audio_output_tokens | 音频输出 Token |
| image_input_units | 图片输入计量单位 |
| video_input_units | 视频输入计量单位 |
| tool_related_tokens | 工具交互相关 Token |

注意：

- `total_tokens` 通常表示 Provider 定义的输入和输出 Token 总量。
- 缓存 Token、推理 Token 等细分字段可能是 `input_tokens` 或 `output_tokens` 的子集。
- 不得把所有细分字段再次累加到 `total_tokens`，否则会重复统计。
- 图片和视频的计量单位不一定是文本 Token，必须单独保存。
- Provider 未返回某个字段时，应记录为未知，而不是强制填零。
- 对于没有可靠统一计量方式的多模态单位，不得伪装成标准 Token。

### 3.3 Token 计量单位

系统统一使用非负整数记录 Token 数量。

Go 类型建议：

```go
type TokenCount int64

type TokenUsage struct {
    InputTokens         *TokenCount `json:"input_tokens,omitempty"`
    OutputTokens        *TokenCount `json:"output_tokens,omitempty"`
    TotalTokens         *TokenCount `json:"total_tokens,omitempty"`

    CachedInputTokens   *TokenCount `json:"cached_input_tokens,omitempty"`
    CacheCreationTokens *TokenCount `json:"cache_creation_tokens,omitempty"`
    ReasoningTokens     *TokenCount `json:"reasoning_tokens,omitempty"`

    AudioInputTokens    *TokenCount `json:"audio_input_tokens,omitempty"`
    AudioOutputTokens   *TokenCount `json:"audio_output_tokens,omitempty"`

    ImageInputUnits     *TokenCount `json:"image_input_units,omitempty"`
    VideoInputUnits     *TokenCount `json:"video_input_units,omitempty"`
}
```

使用指针表示字段可能未知，避免将未知和零混淆。

禁止使用负数。

数据库使用 BIGINT 存储，并通过 CHECK 约束限制非负值。

### 3.4 计量精度等级

定义统一精度等级：

| 等级 | 枚举值 | 说明 |
|---|---|---|
| 精确实际值 | provider_actual | Provider 返回的实际 Usage |
| 模型专属计算 | tokenizer_exact | 使用对应模型专属 Tokenizer 计算 |
| 模型专属估算 | tokenizer_estimated | Tokenizer 不完整或使用近似模型 |
| 通用估算 | generic_estimated | 使用通用估算算法 |
| 未知 | unknown | 无法获得可靠数据 |
| 部分实际值 | partially_actual | 部分字段实际、部分字段估算或未知 |

精度等级必须和数据来源一起保存。

例如：

```json
{
  "input_tokens": 1200,
  "output_tokens": 300,
  "total_tokens": 1500,
  "precision": "provider_actual",
  "source": "provider_usage"
}
```

如果输入 Token 是 Tokenizer 计算，输出 Token 是 Provider 返回，则应记录字段级来源，不能简单把整个记录标记为 `provider_actual`。

## 4. 统一 Token Usage 数据结构

### 4.1 TokenUsageResult

统一定义计量结果：

```go
type TokenUsageResult struct {
    TaskID         string `json:"task_id"`
    RequestID      string `json:"request_id"`
    AttemptID      string `json:"attempt_id"`
    ProviderCallID string `json:"provider_call_id"`

    ProviderID string `json:"provider_id"`
    ModelID    string `json:"model_id"`

    Usage TokenUsage `json:"usage"`

    InputSource  string `json:"input_source"`
    OutputSource string `json:"output_source"`
    TotalSource  string `json:"total_source"`

    Precision string `json:"precision"`

    IsEstimated bool `json:"is_estimated"`

    IsComplete bool `json:"is_complete"`

    MeasurementStage string `json:"measurement_stage"`

    TokenizerName    string `json:"tokenizer_name,omitempty"`
    TokenizerVersion string `json:"tokenizer_version,omitempty"`

    ProviderUsageRaw map[string]any `json:"provider_usage_raw,omitempty"`

    MeasuredAt time.Time `json:"measured_at"`
    CreatedAt  time.Time `json:"created_at"`
}
```

`ProviderUsageRaw` 仅用于保存经过大小限制、脱敏和字段筛选后的原始 Usage 数据，不得保存 API Key 或无关敏感响应内容。

### 4.2 字段级来源

建议每种计量字段使用独立来源：

```go
type MeasurementSource string

const (
    SourceProviderUsage     MeasurementSource = "provider_usage"
    SourceModelTokenizer    MeasurementSource = "model_tokenizer"
    SourceGenericEstimator  MeasurementSource = "generic_estimator"
    SourceDerived           MeasurementSource = "derived"
    SourceUnknown           MeasurementSource = "unknown"
)
```

例如：

```json
{
  "input_tokens": {
    "value": 1200,
    "source": "provider_usage"
  },
  "output_tokens": {
    "value": 300,
    "source": "provider_usage"
  },
  "total_tokens": {
    "value": 1500,
    "source": "derived"
  }
}
```

如果 Provider 同时返回 input、output 和 total，必须验证三者之间的关系，并保留 Provider 原始值。

### 4.3 计量阶段

统一定义：

```go
type MeasurementStage string

const (
    StagePreflight    MeasurementStage = "preflight"
    StageStreaming    MeasurementStage = "streaming"
    StageFinal        MeasurementStage = "final"
    StageReconciled   MeasurementStage = "reconciled"
)
```

含义：

- `preflight`：模型调用之前的 Token 预估。
- `streaming`：流式调用过程中的增量统计。
- `final`：模型调用结束后的最终计量。
- `reconciled`：完成后续校准或对账的记录。

预估值和实际值必须使用不同记录或不同版本保存，禁止覆盖预估历史。

## 5. Token 统计来源与优先级

### 5.1 总体优先级

实际调用结束后的统计优先级：

1. Provider 官方 Usage 返回值。
2. 对应模型的专属 Tokenizer。
3. 已验证的模型专属估算算法。
4. 通用 Token 估算算法。
5. 未知。

注意：调用前无法获得 Provider 最终 Usage，因此调用前必须采用可用的 Tokenizer 或估算器。

调用后如果 Provider Usage 缺失，可以使用 Tokenizer 对完整请求和响应进行补充计算，但结果必须标记为 Tokenizer 计算值，不能伪装为 Provider 实际值。

### 5.2 Provider Usage

Provider Adapter 负责将不同上游的 Usage 格式转换成统一结构。

示例：

```json
{
  "prompt_tokens": 1200,
  "completion_tokens": 300,
  "total_tokens": 1500
}
```

转换为：

```json
{
  "input_tokens": 1200,
  "output_tokens": 300,
  "total_tokens": 1500,
  "source": "provider_usage"
}
```

不同 Provider 可能使用不同字段：

| Provider 类型 | 可能的 Usage 字段 |
|---|---|
| OpenAI | prompt_tokens、completion_tokens、total_tokens |
| DeepSeek | prompt_tokens、completion_tokens、total_tokens |
| Ollama | prompt_eval_count、eval_count |
| OpenAI Compatible | 由实际上游协议决定 |

不能仅凭 Provider 类型推断 Usage 一定存在。

对于 OpenAI Compatible Provider，必须支持不同厂商的字段差异和自定义映射。

### 5.3 Provider Usage 解析规则

Adapter 需要实现：

```go
type UsageParser interface {
    ParseUsage(
        raw map[string]any,
    ) (*TokenUsageResult, error)
}
```

解析规则：

1. 检查字段是否存在。
2. 检查字段类型是否合法。
3. 检查是否为非负整数。
4. 检查是否超出系统允许的最大值。
5. 检查输入、输出和总量之间是否存在明显冲突。
6. 识别缓存 Token、推理 Token 等细分字段。
7. 保留必要原始字段。
8. 标记未知字段和不支持字段。
9. 不允许把解析失败的 Usage 直接转换为零。
10. 解析失败不应直接导致成功响应失败，但必须生成计量异常记录。

### 5.4 Tokenizer 计算

Tokenizer 必须支持按模型选择。

建议接口：

```go
type Tokenizer interface {
    Name() string

    Version() string

    SupportsModel(modelID string) bool

    CountTokens(
        ctx context.Context,
        input TokenizerInput,
    ) (TokenCountResult, error)
}
```

输入结构：

```go
type TokenizerInput struct {
    ModelID string

    Messages []TokenizerMessage

    Tools []TokenizerTool

    ResponseFormat map[string]any

    Output string

    Mode string
}

type TokenizerMessage struct {
    Role    string
    Content any
}

type TokenCountResult struct {
    Tokens TokenCount

    Precision string

    TokenizerName string

    TokenizerVersion string
}
```

Tokenizer 必须考虑：

- 消息 Role。
- 消息分隔符和协议开销。
- Tool Definition。
- Function Schema。
- JSON Schema。
- 图片和音频等多模态内容。
- 模型特定的特殊 Token。
- 上游协议可能额外加入的隐藏 Token。
- System、Developer、User 等不同角色的消息结构。

仅对纯文本内容进行分词，不能代表完整模型请求的精确 Token 数量。

如果 Tokenizer 无法准确处理 Tool Definition 或多模态输入，必须明确降低精度等级。

### 5.5 通用估算器

当没有对应模型 Tokenizer 时，使用通用估算器。

建议接口：

```go
type TokenEstimator interface {
    Estimate(
        ctx context.Context,
        input TokenizerInput,
    ) (TokenCountResult, error)
}
```

通用估算器可以根据：

- 字符数量。
- UTF-8 字节数。
- 中文、英文及其他语言占比。
- 标点和空格比例。
- 代码占比。
- JSON 结构复杂度。
- 消息数量。
- Tool Schema 大小。

进行近似估算。

禁止将固定字符除以固定数字作为所有模型的精确计量方式。

通用估算结果必须：

```json
{
  "tokens": 1000,
  "precision": "generic_estimated",
  "is_estimated": true
}
```

通用估算器应使用历史真实 Usage 数据持续校准。

## 6. 调用前 Token 预估

### 6.1 预估目标

在模型调用之前，Token Metering 必须提供：

- 预估输入 Token。
- 预估输出 Token。
- 预估总 Token。
- 预估置信度。
- 估算算法版本。
- 估算来源。
- 可能的计量误差范围。

预估结果用于：

1. Router 成本预测。
2. Budget 预算预留。
3. 上下文窗口检查。
4. 模型候选过滤。
5. Prompt 优化收益预测。
6. 任务最大 Token 控制。

### 6.2 输入 Token 预估

输入 Token 应基于完整的模型请求进行估算，而不是只计算 User Content。

必须包含：

- System Prompt。
- Developer Prompt。
- User Message。
- 历史对话。
- Tool Definition。
- Function Schema。
- JSON Schema。
- 多模态输入。
- 模型协议开销。

如果某些字段不能精确计算，必须在结果中标记估算误差。

### 6.3 输出 Token 预估

输出 Token 不能简单等于最大输出 Token。

应结合：

- 任务类型。
- 任务复杂度。
- 历史同类任务输出长度。
- 用户要求的输出格式。
- 代码生成比例。
- 是否要求详细解释。
- 是否需要结构化输出。
- `max_tokens` 或 `max_completion_tokens`。
- 模型自身输出长度特征。

例如：

| 任务类型 | 预估方式 |
|---|---|
| 简单问答 | 历史同类任务中位数 |
| 摘要 | 输入长度与压缩比例 |
| 翻译 | 输入长度与语言差异 |
| 代码生成 | 代码任务历史输出分布 |
| 长文档生成 | 任务规模和目标长度 |
| JSON 抽取 | Schema 复杂度和字段数量 |

预估结果不能超过用户指定的最大输出 Token 限制。

### 6.4 预估结果结构

```go
type TokenEstimate struct {
    RequestID string
    TaskID    string

    ModelID    string
    ProviderID string

    InputTokens  TokenCount
    OutputTokens TokenCount
    TotalTokens  TokenCount

    InputPrecision  string
    OutputPrecision string

    Confidence float64

    LowerBound TokenCount
    UpperBound TokenCount

    EstimatorName    string
    EstimatorVersion string

    EstimatedAt time.Time
}
```

`Confidence` 取值范围为 0 到 1。

置信度不能只由模型名称决定，应考虑算法覆盖程度、历史样本数量和近期预测误差。

### 6.5 上下文窗口检查

上下文窗口检查应由 Router 的候选过滤模块负责，Token Metering 提供计量结果。

检查公式：

```text
预计输入 Token
+ 预留输出 Token
+ 安全边界
<= 模型上下文窗口
```

其中：

- 输入 Token 使用当前候选模型对应的 Tokenizer 或估算器。
- 输出 Token 使用用户配置和任务预测值。
- 安全边界用于覆盖协议开销及估算误差。

不同模型的上下文窗口必须来自 Model Registry 的能力声明，不能根据模型名称硬编码推断。

## 7. 调用后 Token 实际计量

### 7.1 计量流程

```text
Provider 返回响应
       |
       v
解析 Provider Usage
       |
       v
检查字段合法性
       |
       v
是否存在有效 Usage？
       |
   +---+---+
   |       |
  是       否
   |       |
   v       v
记录实际值  Tokenizer 计算
   |       |
   |       v
   |    Tokenizer 是否支持？
   |       |
   |    +--+--+
   |    |     |
   |   是     否
   |    |     |
   |    v     v
   |  计算值  通用估算
   |    |     |
   +----+-----+
        |
        v
字段级精度标记
        |
        v
写入 Token Usage Ledger
        |
        v
Cost 模块消费计量结果
```

### 7.2 实际 Usage 与估算值冲突

当 Provider 返回 Usage 与 Tokenizer 计算值不一致时：

1. 保留 Provider 原始 Usage。
2. 保留 Tokenizer 计算值。
3. 记录差异数量和差异比例。
4. 根据 Provider Usage 的可信度确定正式计量来源。
5. 生成校准样本。
6. 不允许静默覆盖历史数据。

例如：

```json
{
  "provider_usage": {
    "input_tokens": 1200,
    "output_tokens": 300
  },
  "tokenizer_usage": {
    "input_tokens": 1240,
    "output_tokens": 300
  },
  "input_difference": 40,
  "difference_ratio": 0.0333,
  "selected_source": "provider_usage",
  "reconciliation_status": "mismatch"
}
```

### 7.3 Provider Usage 不完整

例如 Provider 只返回输入 Token：

```json
{
  "input_tokens": 1200,
  "output_tokens": null,
  "total_tokens": null
}
```

系统不得自动认定输出 Token 为零。

处理方式：

- 尝试通过 Tokenizer 计算输出 Token。
- 无法计算时标记输出 Token 为 unknown。
- 总 Token 只有在所有必要字段可靠时才生成。
- Cost 模块必须知道哪些计量字段未知。

### 7.4 流式 Token 统计

流式调用可能存在以下情况：

- Provider 在最后一个 Chunk 返回 Usage。
- Provider 不返回 Usage。
- 中途断开。
- 客户端取消。
- 上游超时。
- 未收到最终结束标志。

系统必须支持：

1. 记录流式调用开始时间。
2. 记录首个输出 Token 到达时间。
3. 记录收到的输出内容。
4. 在流式过程中进行可选增量估算。
5. 优先使用最终 Usage。
6. 最终 Usage 缺失时，对完整已接收输出进行 Tokenizer 计算。
7. 未完整接收输出时标记为部分计量。
8. 记录中断原因。
9. 对可能已经产生费用但无法确认完整 Usage 的调用标记 `usage_unknown`。

流式输出的增量估算只能用于监控和过程观察，不能直接当作最终结算值。

### 7.5 流式中断计量

定义状态：

| 状态 | 含义 |
|---|---|
| completed | 正常完成 |
| client_cancelled | 客户端取消 |
| upstream_timeout | 上游超时 |
| upstream_error | 上游错误 |
| connection_lost | 连接断开 |
| incomplete | 无法确认是否完整 |

发生中断时：

- 保留已经收到的输出。
- 记录已知 Usage。
- 对可计算部分进行估算。
- 标记完整性。
- 不将未知费用按零处理。
- 将计量状态传递给 Cost 模块。

## 8. 多模态 Token 计量扩展

### 8.1 设计原则

多模态计量必须和文本 Token 计量分开管理。

图片、音频和视频的计费方式可能因模型、Provider、分辨率、时长和处理模式不同而变化。

不能把所有多模态内容简单转换为字符数。

### 8.2 图片计量

图片请求至少记录：

- 图片数量。
- 图片格式。
- 图片尺寸。
- 图片分辨率。
- 图片处理模式。
- Provider 返回的图片 Token（如果存在）。
- 对应模型和能力版本。

示例：

```json
{
  "modality": "image",
  "image_count": 2,
  "images": [
    {
      "width": 1920,
      "height": 1080,
      "format": "jpeg"
    },
    {
      "width": 1024,
      "height": 1024,
      "format": "png"
    }
  ],
  "token_usage": {
    "value": null,
    "source": "unknown"
  }
}
```

图片输入费用由 Cost 模块根据 Provider 和模型的实际计价规则计算。

### 8.3 音频计量

至少支持：

- audio_input_tokens。
- audio_output_tokens。
- audio_duration_seconds。
- audio_input_units。
- audio_output_units。
- transcription_text_tokens。

音频时长与音频 Token 必须分别记录，避免混淆。

### 8.4 视频计量

至少支持：

- 视频数量。
- 视频时长。
- 视频帧数。
- 抽取帧数。
- 视频输入计量单位。
- Provider 返回的 Usage。

### 8.5 多模态扩展接口

```go
type ModalityUsage struct {
    Modality string

    UnitType string

    UnitCount int64

    UnitName string

    ProviderReported bool

    Precision string

    Metadata map[string]any
}

type MultimodalUsageParser interface {
    ParseModalityUsage(
        ctx context.Context,
        raw map[string]any,
    ) ([]ModalityUsage, error)
}
```

不得在没有明确计价规则时，把图片、音频或视频单位强制折算成统一文本 Token。

## 9. Prompt Engine 相关 Token 计量

### 9.1 计量范围

Prompt Engine 可能产生以下额外消耗：

1. 智能 Prompt 优化模型调用。
2. 历史上下文摘要调用。
3. 上下文压缩调用。
4. 模型适配处理中的模型调用。
5. 优化失败后的重试调用。

规则压缩器如果仅使用本地确定性规则，不产生模型 Token 消耗，但应记录本地处理耗时。

### 9.2 原始请求与优化请求分别计量

必须同时记录：

- 原始 Prompt 输入 Token。
- 优化后 Prompt 输入 Token。
- 优化器自身输入 Token。
- 优化器自身输出 Token。
- 优化前后 Token 差值。
- 优化器费用所需计量数据。

示例：

```text
原始 Prompt：3000 Tokens
优化后 Prompt：2100 Tokens
节省：900 Tokens

智能优化器自身消耗：
  Input：500 Tokens
  Output：150 Tokens
  Total：650 Tokens

不能直接将 900 Tokens 认定为最终节省。
```

最终是否产生收益，需要结合主模型实际调用、优化器费用、质量变化及可能的重试成本计算。

### 9.3 优化 Token 归属

优化器调用必须关联原始 Task，但不能与主模型调用合并为一条 Attempt。

建议记录：

```json
{
  "task_id": "task_001",
  "attempt_id": "attempt_optimizer_001",
  "operation_type": "prompt_optimization",
  "provider_id": "provider_001",
  "model_id": "model_001",
  "input_tokens": 500,
  "output_tokens": 150,
  "total_tokens": 650
}
```

## 10. Quality 模块相关 Token 计量

Quality 模块可能调用 Judge Model 进行语义质量评估。

必须统计：

- Judge 输入 Token。
- Judge 输出 Token。
- Judge 总 Token。
- Judge Provider。
- Judge Model。
- Judge 调用耗时。
- Judge 计量精度。
- 对应 Task 和 Attempt。

质量评估调用不能作为免费内部操作处理。

如果某次任务触发多次质量评估，必须分别记录。

质量评估成本最终由 Cost 模块计入任务总成本。

## 11. Token 校准与准确性管理

### 11.1 校准目标

Token 校准用于评估不同计量来源的误差，持续提高预估准确性。

主要解决：

- Tokenizer 与 Provider Usage 不一致。
- 通用估算器误差较大。
- 不同语言的 Token 估算偏差。
- 代码和 JSON 的估算偏差。
- 多模态 Usage 解析不完整。
- 不同 Provider 协议开销差异。
- 模型升级导致 Tokenizer 规则变化。

### 11.2 校准数据来源

优先使用具备可信 Provider Usage 的调用记录。

校准样本建议包含：

| 字段 | 说明 |
|---|---|
| provider_id | Provider |
| model_id | 模型 |
| tokenizer_name | Tokenizer |
| tokenizer_version | Tokenizer 版本 |
| language | 主要语言 |
| content_type | 文本、代码、JSON 等 |
| input_length | 输入长度 |
| estimated_tokens | 估算 Token |
| actual_tokens | Provider 实际 Token |
| error_count | 误差数量 |
| error_ratio | 误差比例 |
| sample_time | 样本时间 |

不应把未知或估算出来的值作为真实校准标签。

### 11.3 误差计算

定义绝对误差：

\[
AE = |T_{estimate} - T_{actual}|
\]

定义相对误差：

\[
RE = \frac{|T_{estimate}-T_{actual}|}
{\max(T_{actual},1)}
\]

定义平均绝对百分比误差：

\[
MAPE = \frac{1}{N}\sum_{i=1}^{N}
\frac{|E_i-A_i|}{\max(A_i,1)}
\]

其中：

- \(E_i\)：估算 Token。
- \(A_i\)：实际 Token。
- \(N\)：有效样本数量。

当实际值为零时，使用绝对误差或其他适合的指标，不应通过除以零得到异常结果。

还应统计：

- MAE。
- P50 误差。
- P90 误差。
- P95 误差。
- 高估比例。
- 低估比例。
- 按模型分组误差。
- 按语言分组误差。
- 按内容类型分组误差。

### 11.4 校准策略

建议采用以下阶段：

**第一阶段：统计校准**

- 收集真实 Provider Usage。
- 比较 Tokenizer 和通用估算值。
- 生成模型维度误差报表。
- 不自动修改生产计量规则。

**第二阶段：参数校准**

- 按模型、语言和内容类型计算误差系数。
- 调整通用估算器参数。
- 记录参数版本。
- 通过离线样本集验证后发布。

**第三阶段：动态预测**

- 根据历史调用特征预测输入和输出 Token。
- 使用滑动窗口更新估算参数。
- 对样本量不足的模型使用保守先验。
- 对模型版本变化触发重新校准。

不得在生产请求中根据单个样本立即修改估算算法。

### 11.5 校准样本质量

只有满足以下条件的样本才能作为高可信校准数据：

1. Provider Usage 来源明确。
2. Provider Call 状态可确认。
3. 请求与响应关联正确。
4. 没有重复入账。
5. Usage 字段通过合法性检查。
6. 模型和 Provider 身份明确。
7. 计量字段定义清晰。
8. 不存在明显协议解析错误。

异常样本可以进入隔离区，但不得直接用于模型校准。

## 12. Token 计量异常处理

### 12.1 异常类型

定义以下异常类型：

| 错误码 | 含义 | 处理 |
|---|---|---|
| USAGE_NOT_FOUND | Provider 未返回 Usage | 尝试 Tokenizer |
| USAGE_PARSE_FAILED | Usage 解析失败 | 记录异常并降级 |
| USAGE_FIELD_INVALID | 字段类型或数值非法 | 拒绝该字段 |
| USAGE_NEGATIVE_VALUE | Token 数为负数 | 拒绝计量 |
| USAGE_TOTAL_MISMATCH | 总量与输入输出不一致 | 标记差异 |
| USAGE_INCOMPLETE | Usage 字段不完整 | 保留已知字段 |
| TOKENIZER_NOT_SUPPORTED | 无对应 Tokenizer | 使用估算器 |
| TOKENIZER_FAILED | Tokenizer 执行失败 | 降级估算 |
| ESTIMATOR_FAILED | 通用估算失败 | 标记 unknown |
| USAGE_DUPLICATED | 重复计量 | 幂等处理 |
| USAGE_RECONCILIATION_FAILED | 校准对账失败 | 进入异常队列 |
| MULTIMODAL_USAGE_UNKNOWN | 多模态计量未知 | 保留独立未知状态 |

### 12.2 异常处理原则

1. Token 统计异常不应默认导致模型响应失败。
2. 已经完成的模型调用不能因为计量失败而被重新执行。
3. 计量失败必须写入可查询异常记录。
4. 不允许用零值掩盖计量失败。
5. 未知 Usage 必须传递给 Cost 模块。
6. 计量异常不能阻塞用户请求的正常返回。
7. 关键账务数据必须支持异步补偿和人工核对。

### 12.3 数据异常状态

建议统一定义：

```go
type UsageStatus string

const (
    UsagePending       UsageStatus = "pending"
    UsageComplete      UsageStatus = "complete"
    UsageEstimated     UsageStatus = "estimated"
    UsagePartial       UsageStatus = "partial"
    UsageUnknown       UsageStatus = "unknown"
    UsageMismatch      UsageStatus = "mismatch"
    UsageReconciled    UsageStatus = "reconciled"
    UsageInvalid       UsageStatus = "invalid"
)
```

## 13. 幂等与数据一致性

### 13.1 幂等要求

每次 Provider Call 必须有唯一计量标识。

建议唯一约束：

```text
UNIQUE(provider_call_id, measurement_stage, revision)
```

对于最终计量，同一个 Provider Call 默认只能存在一个有效正式版本。

如果后续对账需要修正：

- 不直接覆盖原始记录。
- 新增修正版本。
- 标记旧版本失效或 superseded。
- 保存修正原因和操作者。
- 通知 Cost 模块重新核算相关账目。

### 13.2 写入时机

建议采用以下流程：

```text
Provider Call 完成
       |
       v
生成 Usage 计量事件
       |
       v
写入 Usage Ledger
       |
       v
发布 Usage Recorded Event
       |
       v
Cost 模块消费
       |
       v
生成费用账单
```

如果 Usage Ledger 和 Cost Ledger 使用同一个 PostgreSQL 数据库，可以在适当范围内使用事务和 Outbox Pattern 保证事件可靠投递。

如果 Cost 模块消费失败：

- 保留 Usage Ledger。
- 重试事件投递。
- 不重新调用 Provider。
- 通过幂等事件 ID 避免重复计费。

### 13.3 预估值和正式值分离

预估值用于预算预留，不应直接成为最终消费账目。

正式 Usage 应尽可能基于 Provider 实际返回值。

如果最终 Usage 只能估算，则 Cost 必须明确标记该费用为估算费用，并支持后续修正。

## 14. 数据库设计

建议使用 PostgreSQL。

以下为建议表结构，实际开发时应与 MF-02 数据库总体设计及核心业务表保持统一命名和字段规范。

### 14.1 token_usage_records

Token 计量主表。

```sql
CREATE TABLE token_usage_records (
    id BIGSERIAL PRIMARY KEY,

    usage_id VARCHAR(64) NOT NULL UNIQUE,

    tenant_id VARCHAR(64) NOT NULL,

    request_id VARCHAR(64) NOT NULL,
    task_id VARCHAR(64) NOT NULL,

    attempt_id VARCHAR(64),
    provider_call_id VARCHAR(64) NOT NULL,

    provider_id VARCHAR(64) NOT NULL,
    model_id VARCHAR(128) NOT NULL,

    operation_type VARCHAR(32) NOT NULL DEFAULT 'generation',

    input_tokens BIGINT,
    output_tokens BIGINT,
    total_tokens BIGINT,

    cached_input_tokens BIGINT,
    cache_creation_tokens BIGINT,
    reasoning_tokens BIGINT,

    audio_input_tokens BIGINT,
    audio_output_tokens BIGINT,

    input_source VARCHAR(32) NOT NULL,
    output_source VARCHAR(32) NOT NULL,
    total_source VARCHAR(32) NOT NULL,

    precision VARCHAR(32) NOT NULL,

    usage_status VARCHAR(32) NOT NULL,

    measurement_stage VARCHAR(32) NOT NULL,

    is_estimated BOOLEAN NOT NULL DEFAULT FALSE,
    is_complete BOOLEAN NOT NULL DEFAULT TRUE,

    tokenizer_name VARCHAR(128),
    tokenizer_version VARCHAR(64),

    provider_usage_raw JSONB,

    measured_at TIMESTAMPTZ NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (input_tokens IS NULL OR input_tokens >= 0),
    CHECK (output_tokens IS NULL OR output_tokens >= 0),
    CHECK (total_tokens IS NULL OR total_tokens >= 0),
    CHECK (cached_input_tokens IS NULL OR cached_input_tokens >= 0),
    CHECK (cache_creation_tokens IS NULL OR cache_creation_tokens >= 0),
    CHECK (reasoning_tokens IS NULL OR reasoning_tokens >= 0)
);
```

建议索引：

```sql
CREATE INDEX idx_token_usage_task
ON token_usage_records(task_id);

CREATE INDEX idx_token_usage_request
ON token_usage_records(request_id);

CREATE INDEX idx_token_usage_provider_model
ON token_usage_records(provider_id, model_id);

CREATE INDEX idx_token_usage_tenant_time
ON token_usage_records(tenant_id, created_at DESC);

CREATE INDEX idx_token_usage_status
ON token_usage_records(usage_status, created_at);
```

唯一约束应结合正式计量和修正版本策略设计，不能因为同一 Provider Call 存在预估、流式和最终记录而产生错误冲突。

### 14.2 token_usage_measurements

用于保存字段级计量值和来源。

```sql
CREATE TABLE token_usage_measurements (
    id BIGSERIAL PRIMARY KEY,

    usage_id VARCHAR(64) NOT NULL,

    metric_name VARCHAR(64) NOT NULL,

    metric_value BIGINT,

    source VARCHAR(32) NOT NULL,

    precision VARCHAR(32) NOT NULL,

    revision INTEGER NOT NULL DEFAULT 1,

    is_selected BOOLEAN NOT NULL DEFAULT FALSE,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (usage_id, metric_name, revision),

    CHECK (metric_value IS NULL OR metric_value >= 0)
);
```

用途：

- 同一个字段保留多个来源。
- 比较 Provider Usage 和 Tokenizer 计算值。
- 保存修正版本。
- 记录最终选择的计量来源。

### 14.3 token_estimation_records

调用前 Token 预估记录。

```sql
CREATE TABLE token_estimation_records (
    id BIGSERIAL PRIMARY KEY,

    estimate_id VARCHAR(64) NOT NULL UNIQUE,

    tenant_id VARCHAR(64) NOT NULL,

    request_id VARCHAR(64) NOT NULL,
    task_id VARCHAR(64) NOT NULL,

    provider_id VARCHAR(64),
    model_id VARCHAR(128) NOT NULL,

    input_tokens BIGINT,
    output_tokens BIGINT,
    total_tokens BIGINT,

    confidence NUMERIC(5,4),

    lower_bound BIGINT,
    upper_bound BIGINT,

    estimator_name VARCHAR(128) NOT NULL,
    estimator_version VARCHAR(64) NOT NULL,

    precision VARCHAR(32) NOT NULL,

    feature_snapshot JSONB,

    estimated_at TIMESTAMPTZ NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (input_tokens IS NULL OR input_tokens >= 0),
    CHECK (output_tokens IS NULL OR output_tokens >= 0),
    CHECK (total_tokens IS NULL OR total_tokens >= 0),
    CHECK (confidence IS NULL OR (confidence >= 0 AND confidence <= 1))
);
```

`feature_snapshot` 只保存完成预测所需的非敏感特征，不默认保存完整 Prompt 原文。

### 14.4 token_calibration_records

校准记录。

```sql
CREATE TABLE token_calibration_records (
    id BIGSERIAL PRIMARY KEY,

    calibration_id VARCHAR(64) NOT NULL UNIQUE,

    provider_id VARCHAR(64) NOT NULL,
    model_id VARCHAR(128) NOT NULL,

    tokenizer_name VARCHAR(128),
    tokenizer_version VARCHAR(64),

    metric_name VARCHAR(64) NOT NULL,

    estimated_value BIGINT NOT NULL,
    actual_value BIGINT NOT NULL,

    absolute_error BIGINT NOT NULL,

    relative_error NUMERIC(12,6),

    content_type VARCHAR(32),
    language VARCHAR(32),

    sample_quality VARCHAR(32) NOT NULL,

    sample_time TIMESTAMPTZ NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (estimated_value >= 0),
    CHECK (actual_value >= 0),
    CHECK (absolute_error >= 0)
);
```

### 14.5 token_usage_anomalies

计量异常记录。

```sql
CREATE TABLE token_usage_anomalies (
    id BIGSERIAL PRIMARY KEY,

    anomaly_id VARCHAR(64) NOT NULL UNIQUE,

    usage_id VARCHAR(64),

    provider_call_id VARCHAR(64) NOT NULL,

    anomaly_type VARCHAR(64) NOT NULL,

    severity VARCHAR(16) NOT NULL,

    description TEXT,

    details JSONB,

    status VARCHAR(32) NOT NULL DEFAULT 'open',

    resolved_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### 14.6 多模态计量表

建议使用独立表：

```sql
CREATE TABLE modality_usage_records (
    id BIGSERIAL PRIMARY KEY,

    usage_id VARCHAR(64) NOT NULL,

    modality VARCHAR(32) NOT NULL,

    unit_type VARCHAR(64) NOT NULL,

    unit_count BIGINT,

    unit_name VARCHAR(32),

    precision VARCHAR(32) NOT NULL,

    metadata JSONB,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (unit_count IS NULL OR unit_count >= 0)
);
```

### 14.7 数据保留

建议初始保留策略：

| 数据 | 建议保留 |
|---|---|
| 正式 Token Usage | 长期保留 |
| 计量来源和修正记录 | 长期保留 |
| 成本相关计量数据 | 与 Cost Ledger 保持一致 |
| 预估明细 | 90 天起，可配置 |
| 校准样本 | 180 天起，可配置 |
| 异常记录 | 至少 180 天，重大账务异常长期保留 |
| 原始 Usage 快照 | 按数据最小化和审计策略配置 |

Token Usage 属于成本核算的重要依据，不应被普通日志清理任务删除。

## 15. Go 代码结构建议

建议目录：

```text
internal/
  accounting/
    token/
      domain/
        usage.go
        estimate.go
        measurement.go
        calibration.go
        anomaly.go

      service/
        usage_service.go
        estimate_service.go
        reconciliation_service.go
        calibration_service.go

      provider/
        usage_parser.go
        openai_usage_parser.go
        deepseek_usage_parser.go
        ollama_usage_parser.go
        compatible_usage_parser.go

      tokenizer/
        tokenizer.go
        tokenizer_registry.go
        model_tokenizer.go

      estimator/
        estimator.go
        generic_estimator.go
        text_estimator.go
        code_estimator.go
        output_estimator.go

      repository/
        usage_repository.go
        estimate_repository.go
        calibration_repository.go
        anomaly_repository.go

      worker/
        reconciliation_worker.go
        calibration_worker.go

      metrics/
        metrics.go

      tests/
        usage_parser_test.go
        tokenizer_test.go
        estimator_test.go
        reconciliation_test.go
```

### 15.1 核心服务接口

```go
type TokenMeteringService interface {
    Estimate(
        ctx context.Context,
        req EstimateRequest,
    ) (*TokenEstimate, error)

    RecordProviderUsage(
        ctx context.Context,
        req RecordUsageRequest,
    ) (*TokenUsageResult, error)

    RecordEstimatedUsage(
        ctx context.Context,
        req RecordEstimatedUsageRequest,
    ) (*TokenUsageResult, error)

    Reconcile(
        ctx context.Context,
        providerCallID string,
    ) (*ReconciliationResult, error)

    GetUsage(
        ctx context.Context,
        usageID string,
    ) (*TokenUsageResult, error)
}
```

### 15.2 Tokenizer Registry

```go
type TokenizerRegistry interface {
    Register(tokenizer Tokenizer) error

    GetTokenizer(
        modelID string,
    ) (Tokenizer, bool)

    ListSupportedModels() []string
}
```

注册要求：

- 同一个模型不能存在未明确优先级的重复 Tokenizer。
- Tokenizer 必须有名称和版本。
- 模型与 Tokenizer 的映射需要可配置。
- Tokenizer 升级必须保留版本。
- 新版本发布前需要通过回归测试。

### 15.3 Usage Parser Registry

```go
type UsageParserRegistry interface {
    Register(
        providerType string,
        parser UsageParser,
    ) error

    Get(
        providerType string,
    ) (UsageParser, bool)
}
```

Provider Adapter 可以提供 Usage 原始数据，统一解析逻辑由对应 Parser 实现。

## 16. API 设计

Token 计量主要由内部服务调用，管理后台提供查询与校准管理接口。

### 16.1 查询 Token Usage

```http
GET /api/v1/usage/tokens
```

查询参数：

| 参数 | 说明 |
|---|---|
| tenant_id | 租户 ID |
| request_id | 请求 ID |
| task_id | 任务 ID |
| provider_id | Provider |
| model_id | 模型 |
| operation_type | generation、optimization、evaluation |
| precision | 计量精度 |
| usage_status | 计量状态 |
| start_time | 开始时间 |
| end_time | 结束时间 |
| page | 页码 |
| page_size | 每页数量 |

### 16.2 查询单次计量详情

```http
GET /api/v1/usage/tokens/{usage_id}
```

返回：

- 计量主记录。
- 字段级来源。
- Provider 原始 Usage 摘要。
- Tokenizer 计算结果。
- 计量精度。
- 异常信息。
- 修正历史。
- 对应 Request、Task、Attempt 和 Provider Call。

### 16.3 查询 Token 统计汇总

```http
GET /api/v1/usage/tokens/summary
```

支持按以下维度聚合：

- 时间。
- Tenant。
- Provider。
- Model。
- API Key。
- Operation Type。
- Usage Precision。
- Usage Status。

### 16.4 查询 Token 估算记录

```http
GET /api/v1/usage/tokens/estimates
```

用于比较调用前预估与调用后实际结果。

### 16.5 查询校准报告

```http
GET /api/v1/usage/tokens/calibration
```

返回：

- 样本数量。
- 平均误差。
- P50/P90/P95 误差。
- 高估比例。
- 低估比例。
- 模型分组统计。
- Tokenizer 版本。
- 估算器版本。

### 16.6 触发校准任务

```http
POST /api/v1/admin/usage/tokens/calibration/run
```

请求示例：

```json
{
  "provider_id": "provider_001",
  "model_id": "model_001",
  "start_time": "2026-11-01T00:00:00Z",
  "end_time": "2026-11-15T23:59:59Z",
  "dry_run": true
}
```

该接口必须具备管理员权限。

默认只生成校准报告，不自动修改生产参数。

## 17. 配置设计

建议配置文件：

```yaml
token_metering:
  enabled: true

  provider_usage:
    enabled: true
    strict_validation: true
    preserve_raw_usage: true
    raw_usage_max_bytes: 16384

  tokenizer:
    enabled: true
    default_fallback: generic
    timeout_ms: 1000
    max_input_bytes: 10485760

  estimator:
    enabled: true
    generic:
      enabled: true
      default_confidence: 0.5

    output:
      enabled: true
      history_window_days: 30
      min_samples: 50

  streaming:
    incremental_estimation: true
    finalize_on_disconnect: true

  calibration:
    enabled: true
    min_samples: 100
    auto_update: false
    report_interval: 24h

  reconciliation:
    enabled: true
    batch_size: 500
    max_retries: 5

  anomaly:
    alert_on_invalid_usage: true
    alert_on_high_mismatch: true
    mismatch_threshold: 0.10
```

要求：

- 关键参数可通过配置管理。
- 生产环境禁止未经验证自动调整估算参数。
- Tokenizer 和估算器版本必须可追踪。
- 计量开关关闭时，不得影响 Gateway 的基础调用功能，但必须明确告警计量能力不可用。
- 不允许因为计量模块关闭而把费用记为零。

## 18. 与 Cost、Budget、Router 的集成

### 18.1 与 Cost 模块

Token Metering 输出计量数据，Cost 模块负责价格匹配和费用核算。

职责关系：

```text
Token Metering
    |
    | Token Usage
    v
Cost Calculator
    |
    | 价格快照 + Token Usage
    v
Cost Ledger
```

Cost 模块必须能够区分：

- 实际 Token。
- Tokenizer 计算 Token。
- 通用估算 Token。
- 未知 Token。
- 多模态计量单位。

不同精度的计量数据应对应不同费用可信度。

### 18.2 与 Budget 模块

调用前：

1. Token Metering 估算输入 Token 和输出 Token。
2. Cost 预测费用。
3. Budget 预留预算。
4. Application 决定是否允许调用。

调用后：

1. Token Metering 记录最终 Usage。
2. Cost 核算实际或估算费用。
3. Budget 提交最终费用或进入待核对状态。

Token Metering 不直接修改预算余额。

### 18.3 与 Router 模块

Router 使用 Token 预估结果：

- 判断上下文窗口是否满足。
- 预测模型调用成本。
- 预测模型输出规模。
- 判断候选模型是否满足最大 Token 限制。
- 比较不同模型的预估消耗。

不同模型必须使用各自适用的 Tokenizer 或估算策略。

### 18.4 与 Application 模块

Application 负责协调计量生命周期：

```text
Request Received
    |
Token Estimate
    |
Budget Reserve
    |
Provider Call
    |
Token Usage Record
    |
Cost Calculation
    |
Budget Settlement
```

Application 必须确保每次 Provider Call 都有独立计量关联 ID。

## 19. 安全、隐私与性能要求

### 19.1 数据安全

- 不记录 API Key。
- 不记录 Provider Secret。
- 不将完整 Prompt 原文写入普通 Token Usage 表。
- 原始 Usage 快照必须限制字段和大小。
- 计量详情查询必须进行租户权限校验。
- 管理员修正数据必须记录审计日志。
- 校准样本应尽量保存特征摘要，不保存不必要的业务正文。

### 19.2 Prompt Injection 防护

Tokenizer 和估算器只处理输入数据，不执行其中的任何指令。

如果未来引入模型进行输出长度预测或估算：

- 必须将输入作为不可信数据。
- 不允许预测模型修改计量规则。
- 不允许其访问 Secret。
- 调用必须经过统一 Router、Provider、Budget 和 Cost 流程。
- 预测调用本身也必须计量。

### 19.3 性能要求

建议初始目标：

| 指标 | 目标 |
|---|---|
| 简单文本 Token 估算 P95 | 不超过 20ms |
| 本地 Tokenizer 计算 P95 | 不超过 100ms |
| Usage 解析 P95 | 不超过 5ms |
| Usage 写入额外延迟 | 尽量控制在 10ms 内 |
| 计量失败对请求成功率影响 | 不应导致已完成响应失败 |
| 计量记录幂等性 | 100% |
| 正式 Usage 重复记录 | 0 |

上述指标为初始工程目标，需通过实际环境压测验证。

### 19.4 大请求保护

必须限制：

- 最大输入字节数。
- 最大消息数量。
- 最大 Tool Definition 大小。
- 最大 Schema 大小。
- 最大多模态元数据大小。
- Tokenizer 单次计算超时。
- 单次计量记录大小。

避免超大输入导致 CPU、内存或数据库资源异常。

## 20. 日志、监控与告警

### 20.1 核心指标

建议 Prometheus 指标：

```text
modelflow_token_input_total
modelflow_token_output_total
modelflow_token_total

modelflow_token_usage_records_total

modelflow_token_usage_estimated_total
modelflow_token_usage_unknown_total
modelflow_token_usage_partial_total

modelflow_token_usage_parse_errors_total
modelflow_tokenizer_errors_total
modelflow_token_estimator_errors_total

modelflow_token_estimation_absolute_error
modelflow_token_estimation_relative_error

modelflow_token_usage_reconciliation_mismatch_total

modelflow_tokenizer_duration_seconds
modelflow_usage_parse_duration_seconds
modelflow_token_estimation_duration_seconds
```

Prometheus 标签不得直接使用 request_id、task_id、API Key 等高基数字段。

建议使用：

- provider_type。
- model_family。
- operation_type。
- precision。
- usage_status。

### 20.2 告警规则

| 告警 | 触发条件 |
|---|---|
| Usage 缺失率异常 | Provider Usage 缺失率持续超过阈值 |
| Usage 解析失败 | 解析失败率超过阈值 |
| Tokenizer 异常 | Tokenizer 错误持续增长 |
| 估算误差异常 | P95 相对误差超过配置阈值 |
| 计量数据积压 | Usage 事件处理延迟过高 |
| 校准任务失败 | 连续校准失败 |
| 未知计量增加 | Unknown 记录比例异常升高 |

### 20.3 日志字段

建议结构化日志：

```json
{
  "event": "token_usage_recorded",
  "request_id": "req_001",
  "task_id": "task_001",
  "attempt_id": "attempt_001",
  "provider_call_id": "call_001",
  "provider_id": "provider_001",
  "model_id": "model_001",
  "input_tokens": 1200,
  "output_tokens": 300,
  "total_tokens": 1500,
  "precision": "provider_actual",
  "usage_status": "complete"
}
```

日志不得包含完整 Prompt 和 API Key。

## 21. 测试策略

### 21.1 单元测试

必须覆盖：

- OpenAI Usage 解析。
- DeepSeek Usage 解析。
- Ollama Usage 解析。
- OpenAI Compatible Usage 解析。
- 缺失字段处理。
- 非法字段处理。
- 负数处理。
- 超大 Token 数处理。
- 输入输出总量不一致。
- Tokenizer 注册和选择。
- Tokenizer 版本管理。
- 通用估算。
- 中文 Token 估算。
- 英文 Token 估算。
- 代码 Token 估算。
- JSON Token 估算。
- 空消息和超长消息。
- 多模态计量。
- 流式增量计量。
- 流式中断计量。
- 校准误差计算。
- 计量幂等。
- 修正版本管理。

### 21.2 集成测试

必须覆盖：

1. Gateway 请求进入 Token Metering。
2. Token 预估进入 Router。
3. Token 预估进入 Budget。
4. Provider 返回 Usage。
5. Usage 进入 Token Usage Ledger。
6. Cost 消费 Usage 并生成费用记录。
7. Usage 缺失时 Tokenizer 降级。
8. Tokenizer 不支持时通用估算降级。
9. Prompt 优化调用独立计量。
10. Judge Model 调用独立计量。
11. 质量升级产生多个 Attempt 时正确汇总。
12. 重试不会重复计量。
13. 流式中断后保留部分计量。
14. Cost 消费失败后事件能够重试。
15. 计量修正后 Cost 能够重新核算。

### 21.3 准确性测试

建立固定测试样本集：

| 样本类型 | 测试内容 |
|---|---|
| 中文普通文本 | 日常中文输入 |
| 英文普通文本 | 英文自然语言 |
| 中英混合 | 混合语言 |
| 代码 | Go、Python、TypeScript |
| JSON | 深层嵌套 JSON |
| SQL | SQL 语句 |
| Markdown | 标题、列表、表格 |
| Tool Schema | 函数定义 |
| 长上下文 | 多轮对话 |
| 多模态 | 图片、音频、视频元数据 |

对有真实 Provider Usage 的样本，比较 Tokenizer 和实际 Usage。

### 21.4 并发与压力测试

测试场景：

- 多租户并发调用。
- 大量短请求。
- 少量超长请求。
- 高并发流式请求。
- Usage 事件集中写入。
- 校准 Worker 与正常请求并行。
- 数据库短暂不可用。
- Usage 事件重复投递。
- Worker 异常退出和恢复。

### 21.5 故障测试

至少模拟：

- Provider 返回空 Usage。
- Provider 返回格式错误 Usage。
- Tokenizer 进程异常。
- Tokenizer 超时。
- 数据库写入失败。
- Worker 重复消费。
- 网络断开。
- 客户端主动取消。
- 计量记录与 Cost 记录暂时不一致。

## 22. AI 编程工具实施任务拆分

### Phase 1：统一计量数据结构

任务：

1. 定义 TokenUsage。
2. 定义 TokenUsageResult。
3. 定义字段级计量来源。
4. 定义精度等级。
5. 定义计量状态。
6. 定义计量阶段。
7. 编写数据库 Migration。
8. 实现 Usage Repository。
9. 实现基础单元测试。

交付标准：

- 所有 Token 字段支持未知状态。
- 不允许负数。
- 能区分预估和实际值。
- 能保存字段级来源。

### Phase 2：Provider Usage 解析

任务：

1. 实现统一 UsageParser 接口。
2. 实现 OpenAI Usage Parser。
3. 实现 DeepSeek Usage Parser。
4. 实现 Ollama Usage Parser。
5. 实现 OpenAI Compatible Usage Parser。
6. 增加原始 Usage 数据校验。
7. 增加异常记录。
8. 增加解析单元测试。

交付标准：

- 能解析不同 Provider Usage。
- 非法字段不会被转换为零。
- 缺失字段保留未知状态。
- 能记录计量来源和解析错误。

### Phase 3：Tokenizer 与通用估算器

任务：

1. 实现 Tokenizer 接口。
2. 实现 Tokenizer Registry。
3. 实现模型和 Tokenizer 映射配置。
4. 接入至少一种经过验证的模型 Tokenizer。
5. 实现通用估算器。
6. 实现代码和 JSON 内容估算策略。
7. 实现超时和资源限制。
8. 建立固定准确性测试集。

交付标准：

- 能按模型选择 Tokenizer。
- 不支持时能自动降级。
- 估算值有明确精度标记。
- Tokenizer 错误不会阻塞正常业务响应。

### Phase 4：调用前 Token 预估

任务：

1. 实现 TokenEstimate。
2. 支持完整 ChatRequest 预估。
3. 支持 Tool Definition 计量。
4. 支持 JSON Schema 计量。
5. 支持输出 Token 预测。
6. 支持置信度和误差范围。
7. 接入 Router。
8. 接入 Budget。
9. 记录估算历史。

交付标准：

- Router 能获取各候选模型的 Token 预估。
- Budget 能根据预估结果进行预算预留。
- 估算记录可追踪。
- 不同模型可使用不同估算策略。

### Phase 5：调用后 Usage 计量

任务：

1. 接入 Provider Adapter Usage。
2. 实现 Usage 解析和校验。
3. 实现 Tokenizer 补充计算。
4. 实现通用估算降级。
5. 实现 Usage Ledger 写入。
6. 实现幂等控制。
7. 实现修正版本。
8. 接入 Cost 模块。

交付标准：

- 每次 Provider Call 有独立 Usage 记录。
- 不重复计量。
- 估算值与实际值明确区分。
- Cost 能获取计量精度和来源。

### Phase 6：流式与多模态计量

任务：

1. 支持流式 Usage。
2. 支持增量估算。
3. 支持断连和取消后的部分计量。
4. 支持图片计量元数据。
5. 支持音频计量元数据。
6. 支持视频计量元数据。
7. 建立多模态 Parser 接口。
8. 完善异常处理。

交付标准：

- 流式中断不会丢失已知计量信息。
- 多模态单位不会被错误转换为文本 Token。
- 不完整计量能被 Cost 识别。

### Phase 7：校准、对账和管理 API

任务：

1. 建立校准样本采集。
2. 实现误差分析。
3. 实现模型维度统计。
4. 实现校准报告 API。
5. 实现异常查询 API。
6. 实现对账 Worker。
7. 实现人工修正审计。
8. 实现监控和告警。

交付标准：

- 可以比较预估值和真实值。
- 可以定位误差较大的模型。
- 校准不会未经授权修改生产参数。
- 修正数据可追溯。

### Phase 8：管理后台与验收

任务：

1. 展示 Token Usage 总量。
2. 展示 Provider/Model Token 排行。
3. 展示实际值和估算值比例。
4. 展示计量异常。
5. 展示 Token 估算准确性。
6. 展示校准报告。
7. 展示单次 Task Token 明细。
8. 展示优化器和 Judge 的额外消耗。

交付标准：

- 用户能够查看 Token 使用情况。
- 管理员能够定位计量异常。
- 能查看单次任务完整调用链路。
- 能区分主模型、优化器和 Judge 的消耗。

## 23. AI 编程工具执行提示词

以下提示词可直接交给 AI 编程工具执行。

### 23.1 总体任务

你正在开发 ModelFlow AI 项目的 Token Metering 模块。

技术栈：

- 后端：Go
- 前端：Vue 3 + TypeScript
- 数据库：PostgreSQL
- 部署：Docker Compose
- 架构：模块化单体，后续可拆分服务

请严格遵守以下要求：

1. 先阅读现有项目目录、架构文档和数据库设计。
2. 不得自行修改既有模块边界。
3. Token Metering 只负责 Token 统计、预估、来源管理、校准和计量异常处理。
4. 不负责模型路由、Provider 调用、费用最终核算和预算扣减。
5. 所有计量字段必须支持未知状态。
6. Provider Usage、Tokenizer 和通用估算必须有明确来源。
7. 不得将未知 Token 默认填充为零。
8. 不得将估算值伪装成实际值。
9. 每次 Provider Call 必须有独立计量记录。
10. 计量必须幂等。
11. 计量异常不能导致已经完成的模型响应失败。
12. 不得记录 API Key、Secret 和不必要的 Prompt 原文。
13. 所有数据库变更必须通过 Migration。
14. 所有核心逻辑必须有单元测试和集成测试。
15. 不允许只创建空接口、空方法或伪实现来宣称任务完成。

### 23.2 编码执行顺序

必须按以下顺序开发：

```text
1. 数据结构与枚举
2. 数据库 Migration
3. Repository
4. Usage Parser
5. Tokenizer Registry
6. Generic Estimator
7. Token Estimate Service
8. Usage Recording Service
9. Reconciliation Service
10. Calibration Worker
11. API
12. Metrics
13. Frontend
14. Integration Tests
15. Documentation
```

每个阶段完成后：

- 执行 gofmt。
- 执行 go vet。
- 执行 go test。
- 检查数据库 Migration。
- 检查模块依赖。
- 输出实际修改文件列表。
- 输出测试执行结果。
- 说明未完成事项。

### 23.3 禁止行为

- 不允许使用字符数除以固定常数冒充精确 Token 计量。
- 不允许将所有模型映射到同一个 Tokenizer。
- 不允许把 Provider Usage 缺失当作零。
- 不允许覆盖原始 Usage。
- 不允许将预估 Usage 直接当作正式账单依据。
- 不允许在 Token Metering 中直接扣减 Budget。
- 不允许在 Token Metering 中自行调用 Provider。
- 不允许校准任务修改历史 Usage。
- 不允许校准任务未经验证自动修改生产估算参数。
- 不允许因计量失败而重复执行模型请求。
- 不允许把图片、音频、视频单位强行折算成文本 Token。

## 24. 验收标准

### 24.1 功能验收

| 编号 | 验收项目 | 验收要求 |
|---|---|---|
| T-001 | 统一 Usage 数据结构 | 支持输入、输出、总 Token |
| T-002 | 未知字段 | 能区分 NULL 和 0 |
| T-003 | Provider Usage | 支持多 Provider 解析 |
| T-004 | Usage 校验 | 非法数值不能进入正式计量 |
| T-005 | Tokenizer | 支持模型级映射 |
| T-006 | 通用估算 | 无 Tokenizer 时自动降级 |
| T-007 | 调用前预估 | 能输出 Token 预估及置信度 |
| T-008 | 调用后计量 | 能记录 Provider Usage |
| T-009 | 精度标记 | 区分实际值、Tokenizer 和通用估算 |
| T-010 | 冲突处理 | 能保留不同来源并记录差异 |
| T-011 | 流式计量 | 支持完整和部分计量 |
| T-012 | 多模态 | 支持独立计量单位 |
| T-013 | Prompt 优化 | 能统计优化器自身 Token |
| T-014 | Quality | 能统计 Judge Token |
| T-015 | 幂等 | 重复事件不会重复计量 |
| T-016 | 校准 | 能生成误差报告 |
| T-017 | 异常管理 | 能查询和处理计量异常 |
| T-018 | API | 支持 Usage 查询与汇总 |
| T-019 | 监控 | 能监控计量错误和未知比例 |
| T-020 | 数据审计 | 支持计量修正追溯 |

### 24.2 数据准确性验收

至少完成以下验证：

1. 对支持的模型 Tokenizer 使用固定测试集进行回归测试。
2. 对 Provider 返回的 Usage 进行字段一致性验证。
3. 对同一请求比较预估值和实际值。
4. 按模型统计估算误差。
5. 按中文、英文、代码和 JSON 等类型统计误差。
6. 对未知 Usage 验证不会错误记为零。
7. 对部分 Usage 验证不会错误推导完整总量。
8. 对重复事件验证不会产生重复计量。
9. 对修正事件验证保留原始历史。

对于通用估算器，建议初始目标为：在具有代表性的测试集上，普通文本 Token 估算 MAPE 不高于 20%。该目标仅是初始工程验收指标，不能作为所有模型、所有语言和多模态输入的统一保证。

对于模型专属 Tokenizer，应以其适用范围内的真实 Tokenizer 行为或 Provider Usage 对照结果为准，不能要求无法准确复现的隐藏协议开销也达到零误差。

### 24.3 性能验收

- Usage 解析不应成为明显的请求延迟瓶颈。
- Tokenizer 必须有超时和资源限制。
- 计量数据库写入支持批量处理。
- 校准 Worker 不得影响正常请求。
- 计量服务异常时应有明确降级路径。
- 大请求不能导致服务内存持续增长。

### 24.4 安全验收

- API Key 不出现在日志和计量数据中。
- 不同租户无法查询其他租户的 Usage。
- 管理员修正有审计记录。
- 原始 Prompt 不被无必要复制到计量表。
- 校准过程不能执行请求内容中的指令。
- 数据保留和清理符合项目统一隐私策略。

## 25. 最终交付物

开发完成后必须提交：

1. Token Usage 统一数据结构。
2. Token Usage 数据库 Migration。
3. Token Usage Repository。
4. Provider Usage Parser。
5. Tokenizer Registry。
6. 至少一种经过验证的模型专属 Tokenizer 集成。
7. 通用 Token Estimator。
8. Token Estimate Service。
9. Token Usage Recording Service。
10. 流式计量支持。
11. 多模态计量扩展接口。
12. Usage Reconciliation Service。
13. Token Calibration Worker。
14. Token Usage 查询 API。
15. Token Usage 汇总 API。
16. 校准报告 API。
17. Token 统计管理页面。
18. Prometheus Metrics。
19. 单元测试和集成测试。
20. 开发部署说明。
21. Token 计量准确性测试报告。
22. 与 Cost、Budget、Router 的集成验证报告。

## 26. 设计结论

Token Metering 是 ModelFlow AI 成本管理体系的基础设施，其可靠性直接影响：

- 模型调用成本核算。
- 预算预留与结算。
- AUTO 路由成本预测。
- Prompt 优化收益判断。
- 模型使用效率分析。
- 单位有效任务成本计算。

本模块必须坚持以下原则：

1. 实际值优先，估算值明确标记，未知值不伪装成零。
2. 预估与实际分离，原始计量与修正记录分离。
3. 每次 Provider Call 独立计量，所有调用统一归集到 Task。
4. Prompt 优化和 Quality Judge 等内部模型调用必须计入总消耗。
5. 多模态计量独立建模，不能混淆文本 Token 和其他计量单位。
6. 校准必须基于可信真实数据，不能让估算数据反过来污染真实样本。
7. Token Metering 负责计量，Cost 负责费用，Budget 负责预算，Router 负责选择，Application 负责整个业务流程。

**最终目标：建立可信、可解释、可追溯、可校准的 Token 计量体系，为 ModelFlow AI 实现真正的模型调用成本优化提供可靠数据基础。**