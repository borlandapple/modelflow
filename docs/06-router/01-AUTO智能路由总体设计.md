# MF-06-001-AUTO 智能模型路由总体设计说明书

**文档编号：** MF-06-001  
**文档名称：** AUTO 智能模型路由总体设计说明书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**所属模块：** 06-router  
**文档状态：** 开发基线  
**适用阶段：** 第一阶段核心功能开发

---

## 1. 文档目的

本文档用于定义 ModelFlow AI 的 AUTO 智能模型路由系统总体设计，明确模型路由的业务目标、架构边界、核心决策流程、模型候选筛选机制、评分体系、成本与质量权衡、故障处理、预算约束、数据结构、接口边界和实施要求。

本文档是以下后续设计与开发任务的上位依据：

- 任务复杂度识别器详细设计。
- 模型能力匹配详细设计。
- 模型综合评分与排序详细设计。
- 成本、延迟与可靠性预测设计。
- 模型故障转移与质量升级设计。
- 路由决策日志与可解释性设计。

AI 编程工具必须以本文档和后续专项详细设计为依据实现，不得自行改变路由职责、决策流程或评分规则。

## 2. 产品目标与设计原则

### 2.1 产品目标

ModelFlow AI 的 AUTO 路由目标不是简单地选择最便宜的模型，也不是固定优先使用本地模型，而是在满足任务要求的前提下，选择综合成本更合理、质量更可靠、响应速度更合适的模型。

核心目标：

1. 保证模型具备完成当前任务所需的能力。
2. 尽量降低完成有效任务所需的总成本。
3. 避免为了节省 Token 而导致任务质量下降。
4. 在质量、成本、延迟、可靠性之间进行动态权衡。
5. 结合用户预算、隐私策略和模型可用状态进行决策。
6. 在模型故障或质量不达标时提供受控升级与故障转移。
7. 保留完整路由决策依据，使每次模型选择可追溯、可解释。

产品期望通过优化模型选择和 Prompt 处理降低云端调用成本。云端费用降低 30%-50% 可以作为后续实验目标，但不能作为系统保证或对用户的收益承诺。

### 2.2 核心设计原则

| 原则 | 具体要求 |
|---|---|
| 能力优先 | 不具备任务必要能力的模型不得进入候选评分 |
| 约束优先 | 权限、隐私、预算和上下文窗口属于硬约束 |
| 质量优先 | 不能单纯根据价格选择模型 |
| 总成本优先 | 统计完成任务的全部模型调用成本 |
| 动态决策 | 根据任务特征、模型状态和历史表现动态选择 |
| 可解释 | 每次决策记录候选、过滤原因和评分明细 |
| 可配置 | 策略权重、阈值和预算规则支持配置 |
| 可回滚 | 路由策略变更支持版本管理和回滚 |
| 安全隔离 | 路由器不能直接访问或泄露 Provider 密钥 |
| 职责单一 | Router 只负责决策，不直接调用模型 |

### 2.3 不允许的实现方式

以下行为禁止：

- 仅根据模型价格排序选择模型。
- 默认所有任务都优先本地 Ollama。
- 根据 Provider 名称直接推断模型具备某项能力。
- 忽略上下文窗口、隐私策略或用户权限。
- 为了降低 Token 数量直接降低模型能力等级。
- 在预算不足时绕过 Budget 模块继续调用。
- 在 Router 内直接实现 HTTP Provider 调用。
- 在 Router 内直接执行工具调用。
- 在 Router 内执行最终答案质量评估。
- 未经授权将私有数据发送到云端模型。
- 使用未经验证的历史质量数据直接淘汰新模型。
- 将模型超时、限流、上下文溢出等所有错误统一处理为可重试错误。
- 流式响应已经输出内容后，直接切换模型并拼接新模型结果。

## 3. 系统架构定位

### 3.1 模块位置

Router 位于 Application 和 Provider 之间的决策层。

整体调用关系：

```text
Client
  |
  v
Gateway
  |
  v
Auth
  |
  v
Application
  |
  +----------------------+
  |                      |
  v                      v
Prompt Engine         Budget
  |                      |
  +----------+-----------+
             |
             v
       Router Engine
             |
     +-------+--------+
     |       |        |
     v       v        v
 Task     Capability  Model
 Analyzer Matcher    Registry
     |       |        |
     +-------+--------+
             |
             v
       Candidate Filter
             |
             v
       Scoring Engine
             |
             v
       Route Decision
             |
             v
       Application
             |
             v
       Provider Manager
             |
             v
       Provider Adapter
             |
             v
       Upstream Model
```

Router 依赖以下模块提供信息：

- Model Registry：模型注册信息、能力声明和启用状态。
- Provider Manager：Provider 实例状态、健康状态和并发状态。
- Task Analyzer：任务类型、复杂度和能力需求。
- Capability Matcher：模型能力匹配结果。
- Cost：模型价格、历史成本和成本估算。
- Quality：历史质量表现及模型质量统计。
- Config：路由策略及权重配置。
- Budget：预算可用额度和预留结果。
- Logging：决策记录和审计记录。

### 3.2 模块职责边界

| 模块 | 职责 | 禁止职责 |
|---|---|---|
| Application | 业务流程编排、调用 Router、执行最终调用决策 | 不自行维护模型评分算法 |
| Router | 候选筛选、模型评分、模型排序、路由决策 | 不调用 Provider |
| Task Analyzer | 识别任务类型、复杂度、需求 | 不选择最终模型 |
| Capability Matcher | 检查模型能力是否满足任务要求 | 不进行成本评分 |
| Model Registry | 管理模型元数据、能力和状态 | 不负责实际模型调用 |
| Provider Manager | 管理 Provider 实例和运行状态 | 不决定任务使用哪个模型 |
| Provider Adapter | 执行上游模型协议调用 | 不负责模型选择 |
| Quality | 评估最终输出质量 | 不直接修改路由结果 |
| Cost | 估算、核算模型调用成本 | 不决定最终模型 |
| Budget | 预算预留、提交和释放 | 不执行模型选择 |
| Logging | 保存决策与执行记录 | 不修改决策结果 |

### 3.3 核心调用规则

Router 输出的是一个路由决策对象，而不是模型响应。

Application 根据路由决策：

1. 检查预算预留结果。
2. 获取对应 Provider Adapter。
3. 构建实际模型请求。
4. 发起模型调用。
5. 记录实际 Usage。
6. 根据 Quality 结果决定是否继续升级。
7. 根据实际调用结果进行成本结算。

Router 不应持有 Provider API Key，也不能直接构造上游 HTTP 请求。

## 4. AUTO 路由策略定义

### 4.1 策略模式

系统第一阶段支持以下路由模式：

| 模式 | 说明 | 使用场景 |
|---|---|---|
| AUTO | 综合能力、质量、成本、延迟和可靠性自动选择 | 默认推荐模式 |
| LOW_COST | 满足能力和质量要求后优先选择预计总成本较低的模型 | 成本敏感任务 |
| HIGH_QUALITY | 满足能力和预算约束后优先选择质量表现更好的模型 | 高质量任务 |
| LOW_LATENCY | 优先选择预计响应延迟较低的模型 | 实时交互 |
| LOCAL_ONLY | 仅允许使用符合要求的本地模型 | 隐私或离线场景 |
| CLOUD_ONLY | 仅允许使用符合要求的云端模型 | 用户明确要求云端 |
| FIXED | 使用指定模型或模型别名 | 兼容已有调用方式 |

说明：

- AUTO 是核心策略。
- 其他策略可以复用候选筛选能力，但采用不同的评分偏好。
- LOCAL_ONLY 和 CLOUD_ONLY 属于执行范围限制，不得绕过能力、健康、预算和权限检查。
- FIXED 也必须检查模型是否启用、能力是否满足、Provider 是否健康以及预算是否允许。
- 用户明确指定模型时，系统不得悄悄改用其他模型；如需故障转移，必须遵循用户配置的 fallback 授权策略。

### 4.2 AUTO 策略目标函数

AUTO 路由不是简单的单一指标最优化，而是带硬约束的多指标决策。

设候选模型为 \(m\)，综合评分：

\[
Score(m)=
w_c C(m)+
w_q Q(m)+
w_p P(m)+
w_l L(m)+
w_r R(m)
\]

其中：

| 指标 | 符号 | 含义 | 默认权重 |
|---|---|---|---:|
| 能力匹配度 | C | 模型对当前任务能力需求的满足程度 | 0.35 |
| 历史质量 | Q | 模型历史任务质量表现 | 0.25 |
| 成本表现 | P | 预计任务成本表现 | 0.20 |
| 延迟表现 | L | 预计响应速度表现 | 0.10 |
| 可靠性 | R | Provider 和模型可用性表现 | 0.10 |

默认权重总和为 1.0。

以上权重是第一阶段默认配置，不是永久固定值。管理员可以通过策略版本配置调整，但必须满足：

- 权重不能为负数。
- 所有参与评分的权重之和必须大于 0。
- 保存每次决策实际使用的权重快照。
- 权重变更必须记录操作人和变更时间。
- 不允许通过降低能力权重让不满足任务要求的模型进入候选集。

**特别说明：能力匹配既是硬约束，也是软评分。**

硬约束负责判断是否满足必要能力；软评分负责区分多个满足要求的模型在能力适配程度上的差异。

### 4.3 评分边界

每个评分项统一归一化到 0-100。

- 100：当前指标表现优秀。
- 80：表现良好。
- 60：可以接受。
- 40：表现较差。
- 0：无法满足该评分项的要求。

评分必须有明确的数据来源。

不允许：

- 缺少质量数据时默认质量为 100。
- 缺少价格数据时默认成本为 0。
- 缺少延迟数据时默认延迟为 0。
- Provider 未知状态时默认可靠性为 100。

对于缺少历史数据的新模型，应采用保守的先验评分，并明确标记为 `cold_start`，不得伪造历史表现。

## 5. 路由输入模型

### 5.1 路由请求

Router 接收 Application 传入的结构化请求。

建议 Go 结构：

```go
type RouteRequest struct {
    RequestID       string
    TenantID        string
    UserID          string

    Strategy        RouteStrategy
    ModelAlias      string
    PreferredModel  string

    TaskProfile     TaskProfile
    CapabilityNeeds CapabilityRequirements

    ContextTokens   int64
    OutputTokens    int64

    PrivacyPolicy   PrivacyPolicy
    BudgetContext   BudgetContext

    Stream          bool
    HasTools        bool
    HasImages       bool
    HasAudio        bool
    HasVideo        bool

    Constraints     RouteConstraints

    RequestTime     time.Time
}
```

字段说明：

| 字段 | 说明 |
|---|---|
| RequestID | 当前请求唯一标识 |
| TenantID | 租户标识 |
| UserID | 用户标识 |
| Strategy | 路由策略 |
| ModelAlias | 用户指定的模型别名 |
| PreferredModel | 用户偏好模型 |
| TaskProfile | 任务分类与复杂度信息 |
| CapabilityNeeds | 任务需要的模型能力 |
| ContextTokens | 当前输入 Token 估算值 |
| OutputTokens | 预计最大输出 Token |
| PrivacyPolicy | 数据隐私限制 |
| BudgetContext | 当前预算上下文 |
| Stream | 是否流式 |
| HasTools | 是否包含工具定义或工具调用需求 |
| HasImages | 是否包含图片 |
| HasAudio | 是否包含音频 |
| HasVideo | 是否包含视频 |
| Constraints | 额外路由约束 |
| RequestTime | 决策时间 |

### 5.2 TaskProfile

```go
type TaskProfile struct {
    TaskType          string
    Complexity        string

    RequiresReasoning bool
    RequiresCoding    bool
    RequiresVision    bool
    RequiresTools     bool
    RequiresJSON      bool

    ExpectedQuality   float64
    LatencyPriority   float64

    Confidence        float64
}
```

TaskType 示例：

- `general_chat`
- `summarization`
- `translation`
- `coding`
- `code_review`
- `reasoning`
- `data_analysis`
- `structured_output`
- `vision`
- `document_analysis`
- `tool_execution`
- `classification`

Complexity 示例：

- `simple`
- `normal`
- `complex`
- `expert`

复杂度只是任务特征，不得直接映射为固定模型。最终模型仍需经过能力、隐私、预算和评分判断。

### 5.3 CapabilityRequirements

```go
type CapabilityRequirements struct {
    ChatCompletion   bool
    Streaming        bool
    ToolCalling      bool
    StructuredOutput bool
    JSONMode         bool

    Vision           bool
    AudioInput       bool
    AudioOutput      bool
    VideoInput       bool

    Reasoning        bool
    LongContext      bool
    Embedding        bool

    MinContextTokens int64
    MinOutputTokens  int64
}
```

能力要求应根据请求实际内容生成。

例如：

- 请求包含图片，则要求 Vision。
- 请求包含 Tool Definition，则要求 Tool Calling。
- 请求明确要求 JSON Schema 输出，则要求 Structured Output 或经过验证的兼容能力。
- 请求开启流式，则要求 Streaming。
- 输入和输出预计 Token 总量超过模型上下文能力，则直接过滤。

### 5.4 RouteConstraints

```go
type RouteConstraints struct {
    AllowedProviders []string
    DeniedProviders  []string

    AllowedModels    []string
    DeniedModels     []string

    LocalOnly        bool
    CloudOnly        bool

    MaxEstimatedCost int64
    MaxLatencyMS     int64

    RequireHealthy   bool
    AllowFallback    bool

    MinQualityScore  float64
}
```

成本单位使用统一的最小货币单位，例如 USD micro-dollar 或项目内部统一货币最小单位，不能使用浮点数直接进行账务计算。

`MaxEstimatedCost` 和 `MaxLatencyMS` 需要明确单位及币种，建议在实际公共接口中使用带单位的类型，避免不同模块误用。

## 6. 模型候选集构建

### 6.1 基本流程

候选模型必须从 Model Registry 获取，不能在 Router 内硬编码模型列表。

```text
RouteRequest
    |
    v
Load Enabled Models
    |
    v
Provider Status Check
    |
    v
Capability Filter
    |
    v
Context Window Filter
    |
    v
Privacy Filter
    |
    v
Permission Filter
    |
    v
Budget Filter
    |
    v
Concurrency Filter
    |
    v
Candidate Set
```

### 6.2 第一层：模型启用状态

过滤条件：

- 模型必须已注册。
- 模型必须处于启用状态。
- 所属 Provider 必须允许使用。
- 模型不能处于管理员禁用状态。
- 模型不能处于永久封禁或策略隔离状态。

模型状态建议：

```text
enabled
disabled
maintenance
deprecated
suspended
```

其中：

- `enabled`：允许参与路由。
- `disabled`：管理员主动关闭。
- `maintenance`：维护期间暂时不可用。
- `deprecated`：不推荐新请求使用。
- `suspended`：安全或异常原因暂停使用。

### 6.3 第二层：Provider 健康状态

健康状态建议：

```text
healthy
degraded
unhealthy
unknown
maintenance
```

处理规则：

| 状态 | AUTO 默认行为 |
|---|---|
| healthy | 正常参与候选 |
| degraded | 可以参与，但降低可靠性评分 |
| unhealthy | 过滤 |
| unknown | 根据策略决定，默认不参与生产 AUTO |
| maintenance | 过滤 |

健康状态必须来自 Provider 健康检查、实际调用表现和状态管理模块。

Router 不负责执行健康检查，只读取状态和指标。

### 6.4 第三层：能力过滤

能力过滤是关键硬约束。

例如：

| 任务需求 | 模型要求 |
|---|---|
| 普通聊天 | Chat Completion |
| 流式输出 | Streaming |
| 图片理解 | Vision |
| 工具调用 | Tool Calling |
| JSON Schema | Structured Output |
| 长文档分析 | 足够的 Context Window |
| 音频理解 | Audio Input |
| 音频生成 | Audio Output |
| 向量生成 | Embedding |

模型能力信息必须来自 Model Registry 的显式声明，并可标记验证状态：

- `verified`：已通过真实调用或可靠能力测试。
- `declared`：Provider 或管理员声明，尚未完整验证。
- `unsupported`：明确不支持。
- `unknown`：未知。

默认生产策略：

- 必需能力必须为 `verified`。
- 对于允许试验的租户，可配置允许部分 `declared` 能力。
- `unknown` 不得自动视为支持。
- 能力声明变更必须记录版本和来源。

### 6.5 第四层：上下文窗口过滤

必须计算模型实际需要容纳的内容：

\[
RequiredTokens =
InputTokens + ReservedOutputTokens + SafetyMargin
\]

其中：

- InputTokens：实际输入 Token。
- ReservedOutputTokens：预留输出 Token。
- SafetyMargin：安全余量。

只有满足以下条件才可进入候选：

\[
ContextWindow \ge RequiredTokens
\]

不能仅检查输入 Token 而忽略输出预留。

当 Token 数量为估算值时，必须采用合理的安全余量。

建议第一阶段：

- 精确 Token 统计：额外预留 5%。
- 通用估算：额外预留 15%-25%。
- 超长文档或多模态任务：根据具体模型能力配置更高余量。

这些数值是初始工程参数，需要通过实际请求验证。

### 6.6 第五层：隐私过滤

隐私策略属于硬约束。

示例：

| 隐私策略 | 允许模型范围 |
|---|---|
| LOCAL_ONLY | 仅允许本地模型 |
| CLOUD_ALLOWED | 允许符合条件的云端模型 |
| CLOUD_APPROVED_ONLY | 仅允许已批准的云端 Provider |
| SENSITIVE_DATA_RESTRICTED | 按数据分类和脱敏策略决定 |
| NO_EXTERNAL_TRANSFER | 禁止向外部 Provider 传输 |

隐私策略优先级高于所有评分。

即使某个云端模型价格最低、质量最高，只要不满足隐私策略，也必须过滤。

Router 负责执行隐私约束判断，但具体的数据识别、脱敏和授权管理由 Security、Application 等模块提供。

### 6.7 第六层：权限过滤

根据以下条件过滤：

- 租户是否允许使用该 Provider。
- 用户是否有对应模型使用权限。
- Provider 是否属于当前租户。
- 模型是否在租户白名单中。
- 是否超过租户配置的并发上限。
- 是否属于管理员禁止使用的模型。

不得通过客户端直接传入模型名称绕过权限控制。

### 6.8 第七层：预算过滤

预算过滤需要区分：

1. 已确定的预算限制。
2. 预计调用成本。
3. 尚未结算的预留金额。
4. 预算策略是否允许升级。

预算检查由 Budget 模块提供。

Router 可以根据 Budget Context 排除明显超出预算的候选模型，但最终预算预留必须由 Application 调用 Budget 完成。

禁止 Router 自己修改预算余额。

### 6.9 第八层：并发过滤

Provider 和模型可能具有不同的并发限制。

例如：

- Provider 最大并发 100。
- 模型最大并发 30。
- 租户最大并发 10。
- 用户最大并发 3。

Router 可以读取可用并发状态并排除已达到硬限制的模型。

但并发资源的最终占用必须由统一执行层通过原子机制完成，不能仅依靠 Router 的瞬时查询结果。

对于并发状态发生变化的情况，Application 执行时应重新申请资源；申请失败后可重新进行路由决策。

## 7. 综合评分体系

### 7.1 评分阶段

通过硬过滤的候选模型进入评分阶段。

```text
Candidate Set
    |
    v
Capability Score
    |
    v
Quality Score
    |
    v
Cost Score
    |
    v
Latency Score
    |
    v
Reliability Score
    |
    v
Weighted Score
    |
    v
Candidate Ranking
```

### 7.2 能力匹配评分

能力评分衡量模型与任务的适配程度。

建议综合考虑：

- 必需能力满足情况。
- 上下文窗口余量。
- 输出长度支持情况。
- 任务类型适配情况。
- Tool Calling 或 Structured Output 的实际验证表现。
- 多模态输入适配能力。

硬性能力不满足时直接过滤，不允许通过其他评分项补偿。

示例：

| 模型 | 能力匹配分 |
|---|---:|
| 模型 A | 100 |
| 模型 B | 95 |
| 模型 C | 82 |

能力评分不能简单使用模型参数量或厂商宣传信息。

### 7.3 质量评分

质量评分主要来自 Quality 模块的历史评估结果。

建议统计维度：

- 任务成功率。
- 结构化输出正确率。
- 语义质量。
- 工具调用成功率。
- 代码任务测试通过率。
- 人工反馈结果。
- 同类型任务的历史质量表现。

不同任务类型必须分别统计。

例如：

- Coding 任务的表现不能直接代表 Translation 任务表现。
- Vision 任务的表现不能直接代表普通聊天表现。
- JSON 输出成功率不能直接代表复杂推理能力。

建议质量数据采用分层统计：

```text
Model
  ├── Task Type
  │     ├── Quality Score
  │     ├── Success Rate
  │     ├── Sample Count
  │     └── Confidence
  │
  └── Global Quality Score
```

新模型没有历史数据时：

- 使用保守先验值。
- 标记 `cold_start`。
- 记录样本量为 0。
- 不得伪造历史质量记录。
- 可以通过灰度流量积累数据。

### 7.4 成本评分

成本评分衡量完成任务的预计总成本。

预计成本至少包括：

- 输入 Token 费用。
- 输出 Token 费用。
- 缓存 Token 费用（如果 Provider 单独计价）。
- 图片、音频等多模态费用。
- 工具调用相关的模型费用。
- 本地模型计算资源成本。
- 可能发生的重试和升级成本。

基础成本估算：

\[
Cost_{estimated} =
Cost_{input} +
Cost_{output} +
Cost_{multimodal} +
Cost_{resource}
\]

对于模型 \(m\)：

\[
Cost_{input} =
\frac{InputTokens}{PriceUnit}
\times InputPrice
\]

\[
Cost_{output} =
\frac{OutputTokens}{PriceUnit}
\times OutputPrice
\]

价格数据必须来自 Cost 模块中的价格版本，记录价格币种、生效时间和适用范围。

本地模型不能默认成本为零，应考虑：

- 设备采购折旧。
- 电力消耗。
- GPU/CPU 资源占用。
- 显存占用带来的资源机会成本。
- 并发资源竞争。
- 运维成本。

第一阶段可使用简化的本地资源成本模型，后续逐步细化。

成本评分可以采用相对成本归一化：

\[
P(m)=100\times
\frac{Cost_{min}}{\max(Cost(m),Cost_{min})}
\]

其中 Cost_min 为当前候选集中的最低预计成本。

需要注意：成本评分只能在已经满足能力和硬约束的候选集内计算。

对于缺少价格数据的模型：

- 不得默认零成本。
- 可以使用管理员配置的估算价格。
- 无可靠价格数据时标记 `unknown`。
- 严格成本策略下默认过滤未知成本模型。
- 其他策略下可以允许参与，但应使用保守成本估算并明确标记。

### 7.5 延迟评分

延迟评分用于衡量模型响应速度。

数据来源：

- 历史请求总耗时。
- 首 Token 延迟（TTFT）。
- Token 输出速度。
- Provider 网络耗时。
- 上游排队时间。
- 当前并发负载。

建议分别统计：

- `latency_p50`
- `latency_p90`
- `latency_p95`
- `ttft_p50`
- `ttft_p95`
- `tokens_per_second`

不能只用平均延迟。

对于实时交互场景，应优先参考 P95 和 TTFT。

延迟评分可以采用分段函数或相对归一化方式，避免单个异常延迟样本严重影响评分。

### 7.6 可靠性评分

可靠性来自 Provider 和 Model 的历史运行表现。

建议考虑：

- 请求成功率。
- 超时率。
- 连接失败率。
- 限流率。
- 服务不可用时间。
- 连续失败次数。
- 熔断状态。
- 健康检查状态。

可以使用平滑成功率：

\[
Reliability =
\frac{SuccessCount+\alpha}
{TotalCount+\alpha+\beta}
\times 100
\]

其中 \(\alpha\) 和 \(\beta\) 是可配置先验参数。

对于熔断状态为 OPEN 的 Provider，应直接过滤，而不是只降低可靠性分数。

### 7.7 评分示例

假设某次任务有三个候选模型：

| 指标 | 模型 A | 模型 B | 模型 C |
|---|---:|---:|---:|
| 能力匹配 | 100 | 95 | 90 |
| 历史质量 | 92 | 96 | 85 |
| 成本表现 | 90 | 70 | 100 |
| 延迟表现 | 80 | 90 | 85 |
| 可靠性 | 98 | 95 | 90 |

使用默认权重：

\[
Score=0.35C+0.25Q+0.20P+0.10L+0.10R
\]

| 模型 | 综合评分 |
|---|---:|
| 模型 A | 93.00 |
| 模型 B | 89.75 |
| 模型 C | 90.25 |

模型 A 综合评分最高，因此 AUTO 优先选择模型 A。

以上仅为计算示例，不代表任何真实模型的性能、价格或质量数据。

## 8. 路由决策与执行策略

### 8.1 路由决策结果

建议统一结构：

```go
type RouteDecision struct {
    DecisionID string
    RequestID  string

    Strategy   RouteStrategy

    Selected   ModelCandidate
    Alternatives []ModelCandidate

    Score      float64

    ReasonCode string
    ReasonText string

    PolicyVersion string
    ScoreWeights  ScoreWeights

    EstimatedCost Money
    EstimatedLatencyMS int64

    DecisionTime time.Time
}
```

`Alternatives` 仅保存允许作为后备的候选模型，不能意味着 Application 必须按顺序无条件重试。

### 8.2 候选模型评分结果

```go
type ModelCandidate struct {
    ProviderID string
    ModelID    string

    ModelName  string
    ModelAlias string

    CapabilityScore  float64
    QualityScore     float64
    CostScore        float64
    LatencyScore     float64
    ReliabilityScore float64

    TotalScore float64

    EstimatedInputCost  Money
    EstimatedOutputCost Money
    EstimatedTotalCost  Money

    EstimatedLatencyMS int64

    DataConfidence float64
    ColdStart      bool
}
```

评分数据必须能追溯到：

- 使用的质量统计时间窗口。
- 使用的价格版本。
- 使用的延迟指标窗口。
- 使用的 Provider 健康状态。
- 使用的模型能力声明版本。
- 使用的策略配置版本。

### 8.3 无可用模型

当候选集为空时：

- 不得随意选择一个不满足条件的模型。
- 不得自动忽略隐私限制。
- 不得绕过预算限制。
- 不得默认使用一个未经注册的模型。

返回明确的路由失败原因，例如：

```text
NO_ENABLED_MODEL
NO_CAPABLE_MODEL
NO_HEALTHY_PROVIDER
PRIVACY_POLICY_BLOCKED
BUDGET_LIMIT_EXCEEDED
CONTEXT_WINDOW_EXCEEDED
CONCURRENCY_LIMIT_EXCEEDED
MODEL_PERMISSION_DENIED
```

Application 将失败结果转换为统一 API 错误响应。

### 8.4 分数相同时的处理

当多个候选模型综合评分接近时，建议按以下顺序确定：

1. 质量评分较高者优先。
2. 预计总成本较低者优先。
3. 可靠性较高者优先。
4. 延迟较低者优先。
5. 使用稳定的模型 ID 作为最终确定性排序依据。

避免相同输入在相同数据快照下出现不可解释的随机选择。

可配置一个评分差异阈值，允许评分非常接近的模型采用成本或延迟优先的二次排序。

## 9. 任务复杂度与模型选择关系

### 9.1 复杂度识别

任务复杂度由 Task Analyzer 提供。

初始分类：

| 复杂度 | 典型任务 | 路由倾向 |
|---|---|---|
| trivial | 极短问答、明确分类、单步改写 | 优先低成本模型，预期输出默认 80 token |
| simple | 简单问答、短文本改写、基础分类 | 优先考虑低成本模型，预期输出默认 200 token |
| medium | 常规总结、翻译、一般代码解释 | 平衡质量和成本，预期输出默认 500 token |
| complex | 多步骤分析、复杂代码任务、高难度推理 | 提高质量权重，可事前升云，预期输出默认 1500 token |

等级按五信号命中数判定（0/1/2/3+），另输出的 0–100 加权分与置信度用于调整路由权重；设计阶段 `simple/normal/complex/expert` 的旧命名已对齐为上述四级。

路由倾向不是固定模型映射。

例如，简单任务也可能因为需要视觉理解而必须使用具备 Vision 能力的模型；复杂任务也可能因为明确的隐私策略而只能使用本地模型。

### 9.2 复杂度置信度

Task Analyzer 应输出置信度。

当置信度较低时：

- 不应过度依赖复杂度评分。
- 优先使用任务明确声明的能力需求。
- 可以采用保守的质量权重。
- 必要时由 Application 根据执行结果触发质量升级。

不能仅凭一段文本长度判断任务复杂度。

### 9.3 复杂度与评分权重

AUTO 可以根据任务类型调整权重。

建议初始策略：

| 任务类型 | 能力 | 质量 | 成本 | 延迟 | 可靠性 |
|---|---:|---:|---:|---:|---:|
| 简单聊天 | 0.30 | 0.20 | 0.30 | 0.10 | 0.10 |
| 普通总结 | 0.35 | 0.25 | 0.25 | 0.05 | 0.10 |
| 复杂推理 | 0.35 | 0.35 | 0.10 | 0.05 | 0.15 |
| Coding | 0.35 | 0.35 | 0.10 | 0.05 | 0.15 |
| 实时交互 | 0.30 | 0.20 | 0.15 | 0.25 | 0.10 |
| 结构化输出 | 0.40 | 0.30 | 0.15 | 0.05 | 0.10 |

这些权重属于初始可配置策略模板。

管理员可以调整，但不能降低硬能力约束，也不能让质量要求被成本评分完全抵消。

## 10. 成本与质量联合决策

### 10.1 不能只看单次调用成本

模型路由的实际目标是降低完成有效任务的总成本。

例如：

- 模型 A 单次调用成本 0.01 美元，任务成功率 95%。
- 模型 B 单次调用成本 0.003 美元，任务成功率 50%。

如果模型 B 经常需要重试或升级，实际成本可能高于模型 A。

因此必须考虑：

\[
ExpectedTaskCost =
InitialCost +
ExpectedRetryCost +
ExpectedUpgradeCost
\]

如果模型历史失败率较高，应将预期重试和升级成本纳入决策。

### 10.2 单位有效任务成本

核心经营指标：

\[
EffectiveTaskCost =
\frac{TotalModelCost}
{SuccessfulEffectiveTasks}
\]

其中 TotalModelCost 应包括：

- 初始模型调用。
- Prompt 智能优化调用。
- 质量升级调用。
- 重试调用。
- 其他参与任务完成的模型调用。
- 本地模型资源成本。

SuccessfulEffectiveTasks 由业务任务成功状态和质量验收结果共同确定。

不得将仅仅返回 HTTP 200 的请求视为成功有效任务。

### 10.3 质量底线

AUTO 必须支持最低质量阈值。

例如：

```text
min_quality_score = 75
```

低于最低质量阈值的候选模型可以被过滤。

但必须注意：

- 质量评分需要与任务类型匹配。
- 新模型需要采用冷启动策略。
- 历史样本量过少时，不能将评分视为绝对可靠。
- 质量阈值不应替代执行后的实际质量验证。

### 10.4 成本收益评估

路由系统应统计：

- 路由前预计成本。
- 实际初始调用成本。
- 重试成本。
- 升级成本。
- 最终任务总成本。
- 任务成功状态。
- 质量评估结果。
- 如果使用固定基准模型，其模拟或实际对照成本。

通过这些数据评估 AUTO 是否真正降低单位有效任务成本。

## 11. 故障转移与质量升级边界

### 11.1 故障转移与质量升级不是同一概念

**故障转移：**

原模型由于网络、限流、服务不可用等原因无法正常完成调用，需要由 Application 决定是否尝试其他模型。

**质量升级：**

原模型成功返回结果，但 Quality 模块判断输出质量不满足任务要求，需要由 Application 决定是否调用更合适的模型重新处理。

两者必须使用不同的决策原因和统计指标。

### 11.2 故障转移流程

```text
Application
    |
    v
Call Selected Model
    |
    v
Provider Result
    |
    +---- Success ----> Continue
    |
    +---- Failure
             |
             v
      Classify Error
             |
             v
      Retry Policy Check
             |
             v
      Fallback Allowed?
             |
       +-----+------+
       |            |
      No           Yes
       |            |
       v            v
     Return     Select Alternative
     Error          |
                    v
               Budget Reserve
                    |
                    v
               Call Alternative
```

Router 可以提供备选模型列表，但是否进行故障转移由 Application 根据错误类型、请求幂等性和预算情况决定。

### 11.3 质量升级流程

```text
Initial Model Call
        |
        v
   Model Response
        |
        v
   Quality Module
        |
        +---- Pass ----> Return Result
        |
        +---- Fail
                |
                v
        Upgrade Allowed?
                |
          +-----+-----+
          |           |
         No          Yes
          |           |
          v           v
      Return       Router Re-evaluate
      Failure          |
                       v
                 Higher Quality
                   Candidate
                       |
                       v
                 Budget Reserve
                       |
                       v
                  Second Call
```

Quality 只提供评估结果，不直接选择模型。

Application 决定是否重新调用 Router。

### 11.4 流式调用特殊限制

流式响应必须严格遵守以下规则：

- 在第一个可见内容输出之前，可以根据幂等性和错误类型进行安全重试。
- 一旦已有内容输出给客户端，不得直接切换另一个模型并拼接其结果。
- 已输出内容后如果上游断连，应记录部分响应状态。
- 已发生的 Token 和费用仍需核算。
- 不允许为了隐藏故障而伪造完整成功响应。
- 如需支持流式质量升级，应设计独立的延迟返回或缓冲模式，不能默认开启。

第一阶段默认采用：

**流式响应一旦输出首个可见内容，禁止自动跨模型切换。**

### 11.5 工具调用重试限制

涉及外部副作用的工具调用必须考虑幂等性。

例如：

- 创建订单。
- 转账。
- 删除文件。
- 发送邮件。
- 创建用户。
- 修改数据库。

不能因为模型调用超时就无条件重新执行工具。

Provider Adapter 只负责工具协议转换，工具执行和幂等管理由 Application/Tool Execution 层负责。

## 12. 路由策略配置

### 12.1 配置结构

建议使用版本化 JSON 配置：

```json
{
  "strategy": "AUTO",
  "enabled": true,
  "weights": {
    "capability": 0.35,
    "quality": 0.25,
    "cost": 0.20,
    "latency": 0.10,
    "reliability": 0.10
  },
  "constraints": {
    "require_verified_capability": true,
    "require_healthy_provider": true,
    "allow_unknown_price": false,
    "allow_cold_start_model": true
  },
  "quality": {
    "min_quality_score": 75,
    "min_sample_count": 20
  },
  "cost": {
    "max_estimated_cost": null,
    "unknown_price_penalty": 100
  },
  "latency": {
    "max_latency_ms": null,
    "use_p95": true
  },
  "fallback": {
    "enabled": true,
    "max_attempts": 2,
    "allow_stream_fallback_before_output": true
  }
}
```

配置说明：

- `max_attempts` 是 Application 执行链路的整体尝试次数约束，不是 Router 自己执行重试。
- `unknown_price_penalty` 只是评分或策略控制参数，不能代替真实成本核算。
- `min_sample_count` 用于判断质量数据可信度，不得将其当成模型能力过滤条件。
- 实际配置应支持租户级覆盖，但租户配置不能突破系统安全限制。

### 12.2 配置优先级

建议优先级：

```text
System Security Policy
        >
Tenant Policy
        >
User Policy
        >
Request Constraints
        >
Default AUTO Policy
```

注意：

- 更高优先级的安全策略不可被低优先级配置覆盖。
- 用户可以指定偏好，但不能突破租户授权。
- 请求参数只能缩小允许范围，不能扩大权限范围。
- 所有策略覆盖都应记录最终生效配置。

### 12.3 配置版本管理

每次策略更新必须产生新版本。

建议保存：

- 策略 ID。
- 策略版本号。
- 策略名称。
- 生效范围。
- 配置 JSON。
- 修改人。
- 修改时间。
- 变更说明。
- 是否启用。
- 回滚来源版本。

每次路由决策必须保存实际使用的策略版本。

不能只保存策略 ID，否则后续策略变化会导致历史决策无法复现。

## 13. 数据库设计建议

Router 专属数据表建议如下。已有 Provider、Model、Usage、Quality、Cost 等业务表应复用，不重复建立事实表。

### 13.1 `router_strategies`

路由策略主表。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID nullable | 租户 ID，NULL 表示系统策略 |
| strategy_code | VARCHAR(64) | 策略代码 |
| strategy_name | VARCHAR(128) | 策略名称 |
| description | TEXT | 描述 |
| enabled | BOOLEAN | 是否启用 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 更新时间 |

### 13.2 `router_strategy_versions`

策略版本表。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| strategy_id | UUID | 策略 ID |
| version | INTEGER | 版本号 |
| config_json | JSONB | 完整策略配置 |
| change_note | TEXT | 变更说明 |
| created_by | UUID nullable | 修改人 |
| created_at | TIMESTAMPTZ | 创建时间 |
| is_active | BOOLEAN | 是否生效 |

唯一约束：

```sql
UNIQUE(strategy_id, version)
```

同一个策略同时只能有一个生效版本，应通过事务和约束机制保证。

### 13.3 `router_decisions`

路由决策主表。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 决策 ID |
| request_id | UUID | 请求 ID |
| tenant_id | UUID | 租户 ID |
| strategy_id | UUID | 策略 ID |
| strategy_version_id | UUID | 策略版本 |
| task_type | VARCHAR(64) | 任务类型 |
| complexity | VARCHAR(32) | 任务复杂度 |
| selected_provider_id | UUID nullable | 选中 Provider |
| selected_model_id | UUID nullable | 选中模型 |
| selected_score | NUMERIC(8,4) | 综合评分 |
| estimated_cost | BIGINT nullable | 预计成本最小单位 |
| currency | VARCHAR(8) | 币种 |
| estimated_latency_ms | BIGINT nullable | 预计延迟 |
| decision_status | VARCHAR(32) | 决策状态 |
| reason_code | VARCHAR(64) | 原因代码 |
| decision_snapshot | JSONB | 决策快照 |
| created_at | TIMESTAMPTZ | 决策时间 |

索引建议：

```sql
CREATE INDEX idx_router_decisions_request
ON router_decisions(request_id);

CREATE INDEX idx_router_decisions_tenant_time
ON router_decisions(tenant_id, created_at DESC);

CREATE INDEX idx_router_decisions_model_time
ON router_decisions(selected_model_id, created_at DESC);
```

### 13.4 `router_decision_candidates`

候选模型评分明细表。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| decision_id | UUID | 决策 ID |
| provider_id | UUID | Provider ID |
| model_id | UUID | Model ID |
| candidate_status | VARCHAR(32) | 候选状态 |
| filtered_reason | VARCHAR(128) nullable | 过滤原因 |
| capability_score | NUMERIC(8,4) | 能力评分 |
| quality_score | NUMERIC(8,4) | 质量评分 |
| cost_score | NUMERIC(8,4) | 成本评分 |
| latency_score | NUMERIC(8,4) | 延迟评分 |
| reliability_score | NUMERIC(8,4) | 可靠性评分 |
| total_score | NUMERIC(8,4) nullable | 综合评分 |
| estimated_cost | BIGINT nullable | 预计成本 |
| estimated_latency_ms | BIGINT nullable | 预计延迟 |
| data_confidence | NUMERIC(8,4) nullable | 数据置信度 |
| score_snapshot | JSONB | 评分数据快照 |
| created_at | TIMESTAMPTZ | 创建时间 |

候选状态：

```text
eligible
selected
filtered
fallback
```

所有进入候选构建阶段的模型都可以记录过滤原因，以便解释为什么没有选择某个模型。

### 13.5 `router_model_metrics`

模型路由统计数据。

建议保存：

- Provider ID。
- Model ID。
- Task Type。
- 统计时间窗口。
- 请求总数。
- 成功数量。
- 失败数量。
- 超时数量。
- 限流数量。
- P50 延迟。
- P95 延迟。
- 平均输入 Token。
- 平均输出 Token。
- 平均任务成本。
- 平均质量评分。
- 样本数量。
- 数据更新时间。

统计表可以通过定时任务聚合 Usage、Quality 和 Provider 状态数据生成。

不得将聚合统计表作为唯一事实来源。

### 13.6 数据存储原则

- 决策记录必须能够追溯到策略版本。
- 候选评分必须保留实际使用的数据快照。
- 不保存不必要的原始 Prompt 正文。
- 不在路由日志中记录 API Key。
- 用户敏感内容不应写入评分明细。
- 历史决策记录不应因策略更新而被覆盖。
- 统计数据应可重新计算。
- 大规模数据应支持按时间分区和归档。

## 14. 内部接口设计

### 14.1 Router Engine

```go
type Router interface {
    Route(
        ctx context.Context,
        req RouteRequest,
    ) (*RouteDecision, error)
}
```

Router 只返回决策，不执行模型调用。

### 14.2 Task Analyzer

```go
type TaskAnalyzer interface {
    Analyze(
        ctx context.Context,
        req RouteRequest,
    ) (*TaskProfile, error)
}
```

Task Analyzer 可以使用规则或模型进行任务识别，但必须避免将分析过程变成无约束的额外模型调用。

第一阶段优先采用确定性规则和请求元数据，智能分析作为可选能力。

### 14.3 Capability Matcher

```go
type CapabilityMatcher interface {
    Match(
        req CapabilityRequirements,
        model ModelCapability,
    ) CapabilityMatchResult
}
```

```go
type CapabilityMatchResult struct {
    Eligible       bool
    Score          float64
    Missing        []string
    Unverified     []string
    ReasonCode     string
}
```

### 14.4 Candidate Provider

```go
type CandidateProvider interface {
    ListCandidates(
        ctx context.Context,
        scope RouteScope,
    ) ([]ModelCandidateInfo, error)
}
```

数据来源应由 Model Registry 和 Provider Manager 提供。

### 14.5 Scoring Engine

```go
type ScoringEngine interface {
    Score(
        ctx context.Context,
        req RouteRequest,
        candidates []ModelCandidateInfo,
        policy RoutePolicy,
    ) ([]ModelCandidate, error)
}
```

### 14.6 Policy Resolver

```go
type PolicyResolver interface {
    Resolve(
        ctx context.Context,
        tenantID string,
        userID string,
        request RouteRequest,
    ) (*RoutePolicy, error)
}
```

Policy Resolver 负责解析最终生效策略及其版本。

### 14.7 Route Decision Repository

```go
type RouteDecisionRepository interface {
    CreateDecision(
        ctx context.Context,
        decision RouteDecision,
    ) error

    GetDecision(
        ctx context.Context,
        decisionID string,
    ) (*RouteDecision, error)

    ListDecisions(
        ctx context.Context,
        query RouteDecisionQuery,
    ) ([]RouteDecision, error)
}
```

所有持久化操作应由 Repository 完成，Router Engine 不直接拼接 SQL。

## 15. 路由决策完整流程

### 15.1 标准 AUTO 流程

```text
1. Application 接收请求
2. 生成 Request ID
3. 读取用户和租户路由约束
4. 获取有效策略版本
5. 获取或生成 Task Profile
6. 解析能力需求
7. 获取模型候选列表
8. 过滤禁用模型
9. 过滤不健康 Provider
10. 过滤能力不匹配模型
11. 过滤上下文窗口不足模型
12. 过滤隐私不符合模型
13. 过滤权限不符合模型
14. 过滤预算明显不满足模型
15. 过滤并发不可用模型
16. 获取质量、成本、延迟、可靠性数据
17. 计算各项评分
18. 计算综合评分
19. 排序候选模型
20. 生成 Route Decision
21. 保存决策和候选快照
22. 返回 Application
23. Application 执行 Budget Reserve
24. Application 调用 Provider Manager
25. 记录实际执行结果
```

### 15.2 路由失败流程

如果没有合适候选：

1. 保存失败决策。
2. 记录各模型过滤原因。
3. 返回明确错误。
4. Application 生成统一错误响应。
5. 记录是否由隐私、预算、能力、权限或服务状态导致。

不能为了提高请求成功率而自动忽略硬约束。

### 15.3 路由重新决策

以下情况可以触发重新路由：

- 初始 Provider 调用失败。
- Provider 进入熔断状态。
- 模型并发资源申请失败。
- Quality 判定输出不合格。
- 预算允许更高质量模型升级。
- 原模型能力不足或上下文超限。

每次重新路由应创建独立决策记录，并通过 Request ID 或父决策 ID 关联。

## 16. 性能与并发设计

### 16.1 路由性能目标

第一阶段建议目标：

| 指标 | 初始目标 |
|---|---:|
| 本地规则路由 P50 | 小于 20ms |
| 本地规则路由 P95 | 小于 50ms |
| 路由内部缓存命中率 | 持续监控 |
| 单次路由数据库查询次数 | 尽量控制在少量批量查询 |
| 路由决策持久化 | 不阻塞不必要的模型调用准备 |
| 单节点并发路由 | 通过压测确定 |

以上是工程目标，不是未经测试的性能承诺。

### 16.2 缓存策略

适合缓存：

- 模型注册信息。
- 模型能力声明。
- 路由策略配置。
- 价格版本。
- 历史质量统计。
- 延迟统计。
- Provider 健康状态。

不适合直接缓存：

- 实时预算余额。
- 未锁定的并发名额。
- 用户实时权限变更。
- 需要强一致性的执行状态。

建议：

| 数据 | 建议缓存时间 |
|---|---|
| 模型基础信息 | 30-300 秒 |
| 模型能力 | 60-300 秒 |
| 策略配置 | 30-120 秒 |
| 价格版本 | 30-300 秒 |
| 质量统计 | 30-120 秒 |
| 延迟统计 | 10-60 秒 |
| Provider 健康状态 | 5-15 秒 |

以上缓存时间为初始建议，可根据实际系统规模调整。

### 16.3 缓存失效

当发生以下事件时主动失效：

- Provider 启用或禁用。
- Model 启用或禁用。
- 模型能力发生变更。
- 路由策略发布新版本。
- 价格发生变更。
- Provider 健康状态变化。
- 租户权限发生变化。

多实例部署需要通过事件通知、数据库版本号或其他一致性机制同步缓存失效。

### 16.4 并发一致性

路由过程中的状态可能随时变化。

因此：

- Router 决策不是并发资源的最终锁定。
- Budget Reserve 必须原子执行。
- Provider 并发额度必须原子申请。
- Application 在执行前应检查关键状态。
- 状态变化时允许重新路由。
- 不得依赖单纯的缓存查询保证预算和并发安全。

## 17. 安全与隐私要求

### 17.1 模型选择安全

Router 必须遵循：

- 租户模型白名单。
- Provider 访问权限。
- 数据隐私策略。
- 本地/云端使用限制。
- 管理员禁用状态。
- 模型安全隔离状态。

任何评分优势都不能突破这些限制。

### 17.2 敏感信息保护

路由决策日志不应保存：

- API Key。
- Provider Secret。
- 用户完整 Prompt。
- 未脱敏的敏感业务数据。
- 不必要的模型原始输出。

必要时保存：

- Prompt Hash。
- 请求长度。
- Token 数量。
- 任务类型。
- 能力需求。
- 决策结果。
- 过滤原因。

### 17.3 Task Analyzer 安全

如果 Task Analyzer 使用模型分析用户任务：

- 用户输入必须被视为不可信内容。
- 分析结果必须经过结构校验。
- 不能让用户输入修改路由系统策略。
- 不允许分析器直接指定绕过权限的模型。
- 不允许分析器扩大允许 Provider 范围。
- 所有安全约束由可信策略解析模块执行。

### 17.4 防止模型选择操纵

不能允许用户仅通过在 Prompt 中写入“必须使用某某模型”就绕过路由规则。

只有经过认证和授权的 API 参数或管理配置才可指定模型。

## 18. 日志、监控与可观测性

### 18.1 路由日志

每次决策至少记录：

- Request ID。
- Decision ID。
- Tenant ID。
- Strategy。
- Policy Version。
- Task Type。
- Complexity。
- 能力需求。
- 候选模型数量。
- 各模型过滤原因。
- 各项评分。
- 综合评分。
- 最终选中模型。
- 预计成本。
- 预计延迟。
- 决策耗时。
- 决策状态。

### 18.2 核心监控指标

建议使用 Prometheus 指标：

```text
modelflow_router_requests_total
modelflow_router_decisions_total
modelflow_router_no_candidate_total
modelflow_router_fallback_total
modelflow_router_upgrade_total
modelflow_router_duration_seconds
modelflow_router_candidate_count
modelflow_router_selected_model_total
modelflow_router_filtered_candidates_total
modelflow_router_score_distribution
modelflow_router_estimated_cost
modelflow_router_actual_cost
```

建议标签：

- strategy
- task_type
- provider_id
- model_id
- reason_code
- status

不要把 Request ID、用户 ID、完整 Prompt 或其他高基数字段作为 Prometheus 标签。

### 18.3 关键业务指标

必须关注：

1. AUTO 路由成功率。
2. 无可用候选模型比例。
3. 各模型选中比例。
4. 各任务类型模型质量表现。
5. 模型平均成本。
6. 模型 P95 延迟。
7. 故障转移比例。
8. 质量升级比例。
9. 升级后任务成功率。
10. 单位有效任务成本。
11. AUTO 相对固定模型的成本变化。
12. AUTO 相对固定模型的质量变化。

### 18.4 路由解释

管理后台应提供路由决策详情。

至少展示：

- 为什么选中该模型。
- 为什么没有选择其他模型。
- 哪些模型因为能力不足被过滤。
- 哪些模型因为隐私策略被过滤。
- 哪些模型因为预算不足被过滤。
- 哪些模型因为 Provider 不健康被过滤。
- 各候选模型评分明细。
- 使用的策略版本。
- 预计与实际成本差异。

路由解释必须来自真实决策快照，不允许通过事后拼接文案伪造决策依据。

## 19. 测试要求

### 19.1 单元测试

必须覆盖：

- 各类路由策略解析。
- 权重合法性校验。
- 能力硬过滤。
- 上下文窗口过滤。
- 隐私策略过滤。
- 权限过滤。
- 预算过滤。
- Provider 健康状态过滤。
- 候选模型评分。
- 候选排序。
- 同分处理。
- 新模型冷启动评分。
- 价格未知处理。
- 质量数据不足处理。
- 无候选模型错误。
- 策略版本快照。

### 19.2 集成测试

必须覆盖：

1. Ollama 与云端模型共同参与 AUTO。
2. 复杂任务优先选择高质量模型。
3. 简单任务在质量达标时优先选择低成本模型。
4. 隐私限制阻止云端模型。
5. Provider 不健康时自动过滤。
6. 模型上下文不足时自动过滤。
7. 预算不足时不选择超预算模型。
8. 多租户模型权限隔离。
9. 价格变化后使用正确价格版本。
10. 质量统计更新后路由评分变化。
11. Provider 并发达到上限后重新决策。
12. 流式输出后禁止跨模型拼接。

### 19.3 评分正确性测试

必须准备固定输入和预期评分结果。

例如：

```go
func TestAutoScore(t *testing.T) {
    weights := ScoreWeights{
        Capability:  0.35,
        Quality:     0.25,
        Cost:        0.20,
        Latency:     0.10,
        Reliability: 0.10,
    }

    candidate := ModelCandidate{
        CapabilityScore:  100,
        QualityScore:     90,
        CostScore:        80,
        LatencyScore:     70,
        ReliabilityScore: 95,
    }

    score := CalculateScore(candidate, weights)

    // 35 + 22.5 + 16 + 7 + 9.5 = 90
    require.InDelta(t, 90.0, score, 0.0001)
}
```

### 19.4 安全测试

必须测试：

- 用户 Prompt 无法修改系统路由策略。
- 用户无法调用无权限 Provider。
- 隐私策略不可被低优先级配置覆盖。
- Provider Secret 不出现在日志中。
- 路由决策 API 不泄露其他租户数据。
- 模型禁用后不能通过缓存继续参与路由。
- 未验证能力不能被误判为已验证。
- 未知成本不能被误判为零成本。

### 19.5 性能测试

测试内容：

- 10、50、100、500 个模型候选下的路由耗时。
- 多租户并发路由。
- 策略缓存命中和失效。
- 大量历史质量统计数据。
- Provider 状态频繁变化。
- 决策日志写入性能。
- 数据库异常时的路由降级行为。

## 20. Go 项目代码结构建议

```text
internal/
├── router/
│   ├── domain/
│   │   ├── request.go
│   │   ├── decision.go
│   │   ├── candidate.go
│   │   ├── policy.go
│   │   ├── score.go
│   │   └── errors.go
│   │
│   ├── application/
│   │   ├── router_service.go
│   │   ├── policy_resolver.go
│   │   └── decision_service.go
│   │
│   ├── analyzer/
│   │   ├── task_analyzer.go
│   │   ├── rule_analyzer.go
│   │   └── complexity.go
│   │
│   ├── candidate/
│   │   ├── candidate_loader.go
│   │   ├── candidate_filter.go
│   │   ├── capability_matcher.go
│   │   ├── privacy_filter.go
│   │   └── budget_filter.go
│   │
│   ├── scoring/
│   │   ├── scoring_engine.go
│   │   ├── capability_score.go
│   │   ├── quality_score.go
│   │   ├── cost_score.go
│   │   ├── latency_score.go
│   │   ├── reliability_score.go
│   │   └── normalizer.go
│   │
│   ├── repository/
│   │   ├── decision_repository.go
│   │   ├── strategy_repository.go
│   │   └── metrics_repository.go
│   │
│   ├── service/
│   │   ├── auto_router.go
│   │   ├── low_cost_router.go
│   │   ├── high_quality_router.go
│   │   └── fixed_router.go
│   │
│   └── tests/
│       ├── router_test.go
│       ├── scoring_test.go
│       ├── filtering_test.go
│       └── integration_test.go
```

目录结构可以结合项目现有工程结构调整，但不能将 Router 与 Provider Adapter 混为一个模块。

## 21. 开发实施阶段

### Phase 1：路由基础能力

开发内容：

- Router Domain 数据结构。
- RouteRequest。
- RouteDecision。
- ModelCandidate。
- Policy Resolver。
- Model Registry 查询接口。
- Provider 健康状态读取。
- 基础能力过滤。
- 上下文窗口过滤。
- 固定策略和 AUTO 策略基础实现。

验收标准：

- 可以从 Model Registry 获取模型。
- 可以过滤禁用模型。
- 可以过滤能力不足模型。
- 可以过滤上下文不足模型。
- 可以返回一个有效候选模型。
- 无候选模型时返回明确错误。
- Router 不直接调用 Provider。

### Phase 2：综合评分

开发内容：

- 能力评分。
- 质量评分。
- 成本评分。
- 延迟评分。
- 可靠性评分。
- 权重配置。
- 候选排序。
- 冷启动处理。
- 未知价格处理。
- 评分快照保存。

验收标准：

- 可以根据不同任务计算不同评分。
- 可以通过配置调整权重。
- 权重变化后结果符合预期。
- 不完整统计数据不会被误认为优秀数据。
- 同样输入和相同数据快照得到确定性结果。

### Phase 3：隐私、预算和并发约束

开发内容：

- 租户权限过滤。
- 隐私策略过滤。
- 本地/云端范围限制。
- 预算上下文读取。
- 并发状态读取。
- 执行前重新检查。
- 无候选原因记录。

验收标准：

- 不会将禁止外发的数据路由到云端。
- 不会选择租户无权限模型。
- 不会选择超过明确预算上限的候选模型。
- 并发资源竞争时能够安全重新决策。
- 不能通过客户端参数绕过系统策略。

### Phase 4：历史数据驱动

开发内容：

- Quality 统计接入。
- Cost 统计接入。
- 延迟统计接入。
- Provider 可靠性统计接入。
- 统计时间窗口。
- 冷启动策略。
- 指标缓存。
- 路由数据快照。

验收标准：

- 模型评分能够反映历史表现。
- 不同任务类型使用独立统计数据。
- 统计数据缺失时有明确降级逻辑。
- 可以解释评分使用的数据来源。

### Phase 5：故障转移和质量升级协同

开发内容：

- 备选模型返回。
- 故障转移决策接口。
- Quality 升级决策接口。
- 重新路由。
- 父子决策关联。
- 流式限制。
- 预算和成本协同。
- 幂等和重试限制。

验收标准：

- Provider 故障时 Application 可以根据策略重新路由。
- 质量不达标时可以重新选择更合适模型。
- 预算不足时停止升级。
- 已输出流式内容后不跨模型拼接。
- 有副作用的工具调用不会无条件重试。

### Phase 6：管理后台与可观测性

开发内容：

- 路由策略管理。
- 策略版本管理。
- 权重编辑。
- 路由决策查询。
- 候选评分详情。
- 模型选择分布。
- 路由成本分析。
- 路由效果对比。
- 审计日志。

验收标准：

- 管理员能够查看策略版本。
- 管理员能够查看路由决策原因。
- 能够查看被过滤模型及原因。
- 能够比较预计成本和实际成本。
- 策略变更可追溯和回滚。

## 22. AI 编程工具执行要求

AI 编程工具必须按照以下顺序执行：

1. 阅读项目现有架构和模块边界文档。
2. 检查现有 Model Registry、Provider Manager、Cost、Quality 和 Budget 接口。
3. 不得重复实现已有模块。
4. 先建立 Router Domain 类型。
5. 实现基础候选加载。
6. 实现硬过滤。
7. 实现评分引擎。
8. 实现策略版本管理。
9. 实现决策记录。
10. 接入历史统计数据。
11. 接入 Application 调用链路。
12. 补齐单元测试、集成测试和安全测试。
13. 输出实现说明、变更文件清单和测试结果。

### 22.1 代码质量要求

- 使用 Go 标准错误处理和 `context.Context`。
- 不使用全局可变路由配置。
- 不在 Router 中直接访问 Provider Secret。
- 不允许 Router 直接发起 HTTP 模型调用。
- 评分算法必须可单元测试。
- 时间窗口和权重必须配置化。
- 金额使用整数最小货币单位或 Decimal 类型。
- 数据库操作必须通过 Repository。
- 所有决策必须能够关联 Request ID。
- 重要策略变更必须产生审计记录。
- 评分结果必须能够追溯数据来源。

### 22.2 禁止 AI 编程工具自行简化的内容

以下要求属于强制约束：

1. 不得删除能力硬过滤。
2. 不得删除隐私过滤。
3. 不得把未知价格当成零成本。
4. 不得把未知质量当成满分。
5. 不得把 Provider 不健康状态忽略。
6. 不得让 Router 直接调用 Provider。
7. 不得把故障转移和质量升级合并成无条件重试。
8. 不得在流式响应已经输出内容后跨模型拼接。
9. 不得将本地模型成本设定为永久零。
10. 不得将评分权重写死在代码中。
11. 不得在策略更新时覆盖历史版本。
12. 不得将模型能力仅根据模型名称推断。

## 23. 第一阶段验收标准

第一阶段 AUTO 路由功能达到以下条件，才能视为完成：

| 编号 | 验收项目 | 优先级 |
|---|---|---|
| R-001 | 支持 AUTO 路由策略 | P0 |
| R-002 | 支持固定模型策略 | P0 |
| R-003 | 从 Model Registry 动态获取模型 | P0 |
| R-004 | 模型启用状态过滤 | P0 |
| R-005 | Provider 健康状态过滤 | P0 |
| R-006 | 模型能力硬过滤 | P0 |
| R-007 | 上下文窗口过滤 | P0 |
| R-008 | 隐私策略过滤 | P0 |
| R-009 | 综合评分与排序 | P0 |
| R-010 | 权重配置化 | P0 |
| R-011 | 决策记录持久化 | P0 |
| R-012 | 无候选模型时返回明确错误 | P0 |
| R-013 | 未知成本安全处理 | P0 |
| R-014 | 新模型冷启动处理 | P1 |
| R-015 | 历史质量数据接入 | P1 |
| R-016 | 历史延迟数据接入 | P1 |
| R-017 | 故障转移协同 | P1 |
| R-018 | 质量升级协同 | P1 |
| R-019 | 路由决策管理页面 | P1 |
| R-020 | AUTO 成本收益分析 | P1 |

### 23.1 最终验收场景

至少完成以下端到端场景：

**场景 A：简单任务成本优化**

- 存在多个具备相同必要能力的模型。
- 低成本模型质量满足最低阈值。
- AUTO 可以选择预计总成本更合理的模型。
- 不因固定偏好而始终选择高价模型。

**场景 B：复杂任务质量优先**

- 存在多个满足必要能力的模型。
- 复杂任务的质量权重提高。
- AUTO 能够选择历史质量表现更好的模型。
- 不会仅因价格低而选择明显不合适的模型。

**场景 C：本地隐私任务**

- 用户或租户设置 LOCAL_ONLY。
- 本地模型能力满足任务要求。
- 云端模型即使评分更高也必须过滤。
- 如果本地没有合适模型，返回明确错误。

**场景 D：Provider 故障**

- 首选 Provider 不健康或调用失败。
- Application 根据故障分类和幂等条件决定是否故障转移。
- Router 返回合法备选模型。
- 全部调用成本能够被记录。

**场景 E：预算不足**

- 低预算候选无法满足任务质量要求。
- 高质量候选超出预算。
- 系统不得绕过预算强制调用。
- 返回明确预算错误或由 Application 采用已授权的降级策略。

**场景 F：流式调用中断**

- 首选模型已向客户端输出部分内容。
- 上游连接随后中断。
- 系统不得将另一个模型的回答直接拼接到已有输出后。
- 部分执行状态和已发生费用必须保留。

## 24. 后续专项设计文档

本总体设计文档确定 AUTO 路由的总体架构和核心规则。以下内容需要通过专项文档进一步细化：

| 文档编号 | 文档名称 | 主要内容 |
|---|---|---|
| MF-06-002 | 任务复杂度识别与任务分类器详细设计说明书 | 任务分类、复杂度识别、置信度、规则分析 |
| MF-06-003 | 模型能力匹配与候选过滤详细设计说明书 | 能力声明、硬过滤、上下文、隐私和权限过滤 |
| MF-06-004 | 模型综合评分与排序算法详细设计说明书 | 评分归一化、权重、冷启动、排序和确定性 |
| MF-06-005 | 模型成本、延迟与可靠性预测设计说明书 | 价格、资源成本、延迟预测、可靠性统计 |
| MF-06-006 | 模型故障转移与质量升级路由设计说明书 | Fallback、升级、重试、流式安全和预算协同 |
| MF-06-007 | 路由决策日志、解释与效果分析设计说明书 | 决策快照、可解释性、指标和成本收益分析 |

---

**文档结束**

**版本说明：** V1.0 建立 ModelFlow AI AUTO 智能路由的统一设计基线。后续专项设计和代码实现必须遵循本文档定义的模块边界、硬约束、评分体系、决策流程和安全要求。