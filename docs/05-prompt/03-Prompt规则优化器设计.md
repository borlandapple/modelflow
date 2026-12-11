# MF-05-003 规则压缩优化器详细设计与开发任务书

**文档编号：** MF-05-003  
**文档名称：** 规则压缩优化器详细设计与开发任务书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**所属模块：** Prompt Engine  
**文档状态：** 开发基线  
**开发阶段：** 第一阶段  
**技术栈：** Go、Vue 3、TypeScript、PostgreSQL  
**关联文档：**

- MF-01-002《模块边界与职责设计说明书》
- MF-01-003《核心业务流程与时序设计说明书》
- MF-05-001《Prompt Engine 总体设计说明书》
- MF-05-002《Prompt 结构分析与保护片段识别器详细设计说明书》

---

# 1. 文档目的

## 1.1 建设背景

ModelFlow AI 的核心价值之一，是在不明显降低任务质量的前提下，降低模型调用的综合成本。

Prompt 优化不能简单理解为删除文字或者减少 Token。

实际模型请求中存在大量可以压缩的内容，例如：

- 重复表达。
- 无实际意义的礼貌性用语。
- 过长的背景描述。
- 重复的任务目标。
- 重复的格式要求。
- 不必要的连接词。
- 可以简化但不影响含义的表达。
- 相同约束在多个位置重复出现。

这些内容可能占用大量输入 Token，却没有带来相应的任务价值。

因此，ModelFlow AI 第一阶段必须先实现一个不依赖额外大模型调用的规则压缩优化器。

该优化器通过确定性规则、结构分析、文本模式识别和保护策略，对 Prompt 进行安全压缩。

## 1.2 建设目标

规则压缩优化器（Rule-based Prompt Optimizer，以下简称 Rule Optimizer）负责：

1. 接收 Analyzer 输出的结构化 Prompt。
2. 识别可以安全压缩的自然语言内容。
3. 删除明确无意义的冗余表达。
4. 合并重复且完全等价的约束。
5. 精简冗长的任务表达。
6. 保留任务目标、约束、否定条件和输出要求。
7. 保留所有受保护片段。
8. 输出优化前后的差异。
9. 评估压缩收益。
10. 在无法证明安全时放弃压缩。

## 1.3 第一阶段设计目标

第一阶段优先实现：

- 不调用外部模型。
- 不产生额外模型 Token 成本。
- 不修改 System 和 Developer 消息。
- 不修改 Assistant 和 Tool 历史消息。
- 不修改代码、JSON、SQL、Schema 等结构化内容。
- 不修改用户明确要求保留的内容。
- 不改变原始任务意图。
- 不改变否定条件。
- 不改变数字、金额、日期和业务标识符。
- 不改变消息 Role 和消息顺序。
- 所有优化操作可追踪、可撤销。

## 1.4 非目标

第一阶段不负责：

- 基于大模型的语义重写。
- 复杂自然语言摘要。
- 跨消息上下文摘要。
- 自动删除历史对话。
- 自动改变 System Prompt。
- 自动修改 Tool Definition。
- 自动修改 JSON Schema。
- 根据模型厂商改写 Prompt。
- 质量评分和模型升级决策。

上述能力分别由后续智能优化器、上下文压缩器、模型适配器和 Quality 模块负责。

---

# 2. 核心设计原则

## 2.1 安全优先于压缩率

规则压缩器必须遵循：

**不能确认安全的内容，不允许压缩。**

例如：

原文：

```text
请不要删除数据库中的任何数据。
```

不能压缩成：

```text
删除数据库数据。
```

即使 Token 数量减少，也属于严重错误。

## 2.2 不改变语义

优化前后必须保持以下信息一致：

| 信息 | 要求 |
|---|---|
| 任务目标 | 不得改变 |
| 任务对象 | 不得改变 |
| 操作范围 | 不得扩大或缩小 |
| 否定条件 | 必须保留 |
| 限制条件 | 必须保留 |
| 数值 | 必须保留 |
| 日期 | 必须保留 |
| 金额 | 必须保留 |
| 输出格式 | 必须保留 |
| 输出语言 | 必须保留 |
| 优先级 | 不得改变 |
| 业务标识符 | 必须保留 |
| 保留要求 | 必须保留 |

## 2.3 规则压缩优先

Prompt Engine 的执行顺序必须是：

```text
原始 Prompt
    |
    v
Analyzer
    |
    v
Rule Optimizer
    |
    v
收益评估
    |
    +---- 无有效收益 ----> 使用原始 Prompt
    |
    v
Intelligent Optimizer（可选）
```

规则压缩不能为了节省少量 Token 而引入额外模型调用。

## 2.4 不修改原始请求

所有压缩操作都在独立副本中执行。

禁止直接修改：

- 原始 Chat Request。
- 原始 Message。
- 原始 Content。
- 原始 Tool Calls。
- 原始多模态数据。

优化失败时，必须能够直接恢复到原始请求。

## 2.5 处理结果必须可解释

每次压缩必须记录：

- 使用的规则。
- 规则版本。
- 修改前文本。
- 修改后文本。
- 修改位置。
- 修改原因。
- 预计 Token 变化。
- 实际 Token 变化（如可获得）。
- 是否通过验证。
- 是否最终采用优化结果。

默认日志只记录脱敏后的差异和统计信息，不记录完整敏感 Prompt。

---

# 3. 模块架构

## 3.1 总体流程

```text
              AnalyzeResult
                    |
                    v
             Rule Optimizer
                    |
                    v
             Candidate Builder
                    |
                    v
             Rule Pipeline
                    |
          +---------+---------+
          |         |         |
          v         v         v
       去冗余    重复合并   表达精简
          |         |         |
          +---------+---------+
                    |
                    v
             Protected Span Check
                    |
                    v
             Semantic Guard
                    |
                    v
             Structural Validator
                    |
                    v
             Token Estimator
                    |
                    v
             Benefit Evaluator
                    |
          +---------+---------+
          |                   |
          v                   v
       不采用优化            采用优化
          |                   |
          v                   v
       原始请求              优化请求
```

## 3.2 内部组件

| 组件 | 职责 | 优先级 |
|---|---|---|
| RuleOptimizer | 压缩流程入口 | P0 |
| CandidateBuilder | 构建可优化文本 | P0 |
| RuleRegistry | 管理规则 | P0 |
| RedundancyRemover | 删除明确冗余 | P0 |
| DuplicateMerger | 合并重复约束 | P0 |
| PhraseSimplifier | 简化固定表达 | P0 |
| WhitespaceNormalizer | 处理多余空白 | P0 |
| ProtectedSpanGuard | 检查保护片段 | P0 |
| SemanticGuard | 检查语义风险 | P0 |
| StructureValidator | 检查请求结构 | P0 |
| TokenEstimator | 估算 Token 变化 | P0 |
| BenefitEvaluator | 判断是否值得采用 | P0 |
| OptimizationDiff | 生成差异记录 | P0 |
| RuleConfigManager | 管理规则配置 | P1 |
| RuleStatistics | 统计规则效果 | P1 |

## 3.3 模块边界

Rule Optimizer：

- 不调用 Provider。
- 不选择模型。
- 不执行 Tool。
- 不管理预算。
- 不生成最终账单。
- 不进行最终任务质量判定。

Application 负责流程编排。

Cost 负责费用核算。

Quality 负责任务结果质量评估。

---

# 4. 输入与输出设计

## 4.1 输入结构

Rule Optimizer 应接收 MF-05-002 输出的 AnalyzeResult。

建议定义：

```go
type RuleOptimizeRequest struct {
    RequestID string
    TenantID  string

    Analysis *AnalyzeResult

    Config RuleOptimizeConfig

    ModelContext ModelContextInfo
}

type ModelContextInfo struct {
    ProviderID string
    ModelID    string

    TokenizerID string

    ContextWindow int64
}

type RuleOptimizeConfig struct {
    Enabled bool

    Mode string

    MinSavingsTokens int

    MinSavingsRatio float64

    MaxOptimizationPasses int

    EnableRules []string

    DisableRules []string
}
```

说明：

1. `Analysis` 是本次优化的唯一输入依据。
2. 不允许跳过 Analyzer 直接对原始请求进行不受控优化。
3. `ModelContextInfo` 只用于 Token 估算和模型上下文检查，不负责模型选择。
4. 实际模型 Tokenizer 的选择由模型能力信息提供。
5. `MinSavingsTokens` 和 `MinSavingsRatio` 均可配置。

## 4.2 输出结构

```go
type RuleOptimizeResult struct {
    RequestID string

    OptimizationID string

    OriginalMessages []PromptMessage

    OptimizedMessages []PromptMessage

    Changes []OptimizationChange

    Stats OptimizationStats

    Validation ValidationResult

    Adopted bool

    RejectionReason string

    RuleVersion string
}

type OptimizationChange struct {
    RuleID string

    MessageIndex int

    StartOffset int
    EndOffset   int

    OriginalText string

    OptimizedText string

    Reason string

    RiskLevel string
}

type OptimizationStats struct {
    OriginalBytes int64

    OptimizedBytes int64

    OriginalTokens int64

    OptimizedTokens int64

    EstimatedSavedTokens int64

    EstimatedSavingsRatio float64

    AppliedRuleCount int

    AppliedChangeCount int

    ProcessingDurationMs int64

    TokenAccuracy string
}

type ValidationResult struct {
    Passed bool

    Errors []string

    Warnings []string
}
```

## 4.3 输出状态

| 状态 | 说明 |
|---|---|
| skipped | 未执行优化 |
| no_change | 没有可优化内容 |
| optimized | 优化成功并采用 |
| rejected | 优化结果验证失败 |
| no_benefit | 优化收益不足 |
| failed | 优化器执行失败 |

---

# 5. 优化对象和保护范围

## 5.1 允许优化的对象

第一阶段仅允许优化：

- User 消息中的普通自然语言。
- 经明确授权允许优化的其他自然语言片段。
- 不涉及保护片段的冗余表达。
- 不涉及语义约束的格式性冗余。

默认只优化 User 消息。

后续如需允许优化其他角色，必须通过单独的安全策略开启。

## 5.2 默认禁止优化对象

以下内容禁止修改：

| 内容 | 处理策略 |
|---|---|
| System 消息 | 全量保护 |
| Developer 消息 | 全量保护 |
| Assistant 消息 | 全量保护 |
| Tool 消息 | 全量保护 |
| Tool Definition | 全量保护 |
| Function Schema | 全量保护 |
| JSON Schema | 全量保护 |
| Tool Call | 全量保护 |
| 代码块 | 全量保护 |
| 行内代码 | 全量保护 |
| JSON | 全量保护 |
| YAML | 全量保护 |
| XML | 全量保护 |
| SQL | 全量保护 |
| URL | 全量保护 |
| API 路径 | 全量保护 |
| 文件路径 | 全量保护 |
| 变量名 | 全量保护 |
| 日期 | 默认保护 |
| 金额 | 默认保护 |
| 数字 | 默认保护 |
| 业务标识符 | 全量保护 |
| 用户明确要求保留的文本 | 全量保护 |
| 未识别内容 | 默认保护 |

## 5.3 占位符保护

Analyzer 生成的所有保护片段占位符必须视为不可修改内容。

Rule Optimizer 不得：

- 删除占位符。
- 修改占位符。
- 复制占位符。
- 将多个占位符合并。
- 将占位符转换成自然语言。
- 改变占位符的相对顺序。

如果占位符发生变化，立即判定本次优化失败。

---

# 6. 规则体系设计

## 6.1 规则分类

第一阶段规则分为五类：

1. 文本清理规则。
2. 冗余表达删除规则。
3. 重复约束合并规则。
4. 固定表达简化规则。
5. 安全验证规则。

## 6.2 规则定义

```go
type OptimizationRule interface {
    ID() string

    Name() string

    Version() string

    Priority() int

    Apply(
        ctx context.Context,
        input RuleInput,
    ) (RuleOutput, error)
}

type RuleInput struct {
    MessageIndex int

    Text string

    Segments []Segment

    ProtectedSpans []ProtectedSpan

    Config RuleOptimizeConfig
}

type RuleOutput struct {
    Text string

    Changes []OptimizationChange

    Applied bool

    Warnings []string
}
```

## 6.3 规则优先级

| 优先级 | 规则类型 | 说明 |
|---|---|---|
| 100 | 结构安全检查 | 保护消息和结构 |
| 90 | 占位符检查 | 保证保护片段完整 |
| 80 | 文本清理 | 去除安全空白冗余 |
| 70 | 明确冗余删除 | 删除低风险冗余 |
| 60 | 完全重复合并 | 合并重复约束 |
| 50 | 固定表达简化 | 简化明确等价表达 |
| 40 | 结果验证 | 验证优化结果 |
| 30 | 收益评估 | 计算优化收益 |

数值越大，优先级越高。

---

# 7. 文本清理规则

## 7.1 多余空格清理

示例：

原文：

```text
请     分析      这个问题。
```

优化：

```text
请 分析 这个问题。
```

只允许处理普通自然语言区域。

不得修改：

- 代码中的空格。
- JSON 中的空格。
- YAML 缩进。
- SQL 格式。
- Markdown 代码块。
- 用户明确要求保留格式的文本。

## 7.2 空行清理

原文：

```text
请分析以下问题。



并给出解决方案。
```

优化：

```text
请分析以下问题。

并给出解决方案。
```

规则：

- 连续多个空行可以合并。
- 标题与正文之间保留必要换行。
- Markdown 列表结构不得改变。
- 代码块内部换行不得修改。
- 表格结构不得修改。

## 7.3 行首行尾空白

可以删除普通自然语言片段首尾无意义空白。

但必须保留：

- Markdown 语法需要的空格。
- 行内代码边界。
- 列表缩进。
- 表格分隔符。
- 用户明确要求的排版。

## 7.4 标点清理

默认不自动改变标点的语义。

例如：

```text
不要删除！重要！
```

不能简单转换为：

```text
删除。重要。
```

第一阶段只允许清除明确无意义的重复标点，例如：

```text
请分析这个问题！！！！
```

可以考虑转换为：

```text
请分析这个问题！
```

但必须通过对应语言和上下文规则测试。

对于：

- `?!`
- `!!!`
- `……`
- `...`
- 引号。
- 括号。
- Markdown 标记。

默认不进行激进修改。

---

# 8. 冗余表达删除规则

## 8.1 礼貌性冗余

例如：

原文：

```text
麻烦你帮我看一下这个问题，如果方便的话，请你帮我分析一下。
```

优化候选：

```text
请分析这个问题。
```

这类规则风险较高，因为可能涉及语气、任务范围或用户意图。

第一阶段不允许使用宽泛的自然语言删除算法。

只允许处理明确、固定、经过测试的表达模式。

## 8.2 可安全删除的固定表达

候选规则：

| 原表达 | 候选处理 | 默认状态 |
|---|---|---|
| 如果可以的话 | 删除 | 关闭，需严格匹配 |
| 在不改变原意的情况下 | 删除 | 关闭，除非约束已完整保留 |
| 请你帮我 | 保留一个请求标记 | 关闭，需验证 |
| 麻烦你 | 删除 | 关闭 |
| 谢谢 | 删除 | 关闭 |
| 下面我想要 | 根据后续结构简化 | 关闭 |
| 我希望你能够 | 转换为明确任务表达 | 关闭 |

上述规则不得直接全部启用。

第一阶段默认只启用经过单元测试验证的低风险规则。

## 8.3 规则白名单

建议将规则分为：

- `safe`：可以默认启用。
- `conservative`：默认关闭，需要用户或管理员显式启用。
- `experimental`：仅用于测试环境。

示例：

```yaml
prompt:
  rule_optimizer:
    rules:
      whitespace.normalize:
        enabled: true
        risk: safe

      whitespace.collapse_blank_lines:
        enabled: true
        risk: safe

      punctuation.normalize:
        enabled: false
        risk: conservative

      phrase.remove_politeness:
        enabled: false
        risk: conservative

      phrase.simplify:
        enabled: false
        risk: experimental
```

---

# 9. 重复表达和重复约束合并

## 9.1 完全重复内容

例如：

```text
请使用中文回答。
请使用中文回答。
```

可以合并为：

```text
请使用中文回答。
```

但必须满足：

1. 两段文本完全一致。
2. 位于同一个可优化消息中。
3. 中间没有其他语义内容。
4. 不包含保护片段。
5. 不涉及不同条件下的重复约束。
6. 不改变原有消息结构。

## 9.2 重复句识别

第一阶段只允许通过规范化后的精确文本匹配判断重复。

规范化仅用于比较，不用于直接替换原文。

建议处理：

- 去除普通空白差异。
- 统一用于比较的换行形式。
- 忽略明确无意义的首尾空白。

不允许通过简单关键词相似度判断两句话等价。

## 9.3 不能合并的情况

以下内容即使表面相似，也不能合并：

```text
如果使用本地模型，请使用中文回答。
如果使用云端模型，请使用英文回答。
```

```text
开发环境超时时间为 30 秒。
生产环境超时时间为 60 秒。
```

```text
创建订单时必须验证用户。
取消订单时必须验证管理员。
```

不同条件、不同对象、不同时间、不同角色的约束必须保留。

## 9.4 跨消息合并

第一阶段禁止跨 Message 合并。

例如：

```json
[
  {
    "role": "user",
    "content": "请使用中文回答。"
  },
  {
    "role": "assistant",
    "content": "好的。"
  },
  {
    "role": "user",
    "content": "请使用中文回答。"
  }
]
```

不得因为两条 User 消息内容相同而删除其中一条。

---

# 10. 固定表达简化

## 10.1 设计原则

固定表达简化只允许对明确等价、经过测试的模式执行替换。

例如：

```text
请给出一个简短的总结。
```

候选：

```text
请简要总结。
```

但是不能仅凭词语相似就认定语义相同。

## 10.2 规则示例

第一阶段可建立以下候选词典：

| 原表达 | 简化表达 | 风险 |
|---|---|---|
| 进行分析 | 分析 | 低 |
| 进行检查 | 检查 | 低 |
| 做出说明 | 说明 | 低 |
| 给出解释 | 解释 | 低 |
| 进行比较 | 比较 | 低 |
| 进行处理 | 处理 | 中 |
| 提供相关信息 | 提供信息 | 中 |
| 在这种情况下 | 此时 | 中 |
| 从某种意义上来说 | 从某种意义上 | 中 |

风险为中等的规则默认关闭。

## 10.3 上下文限制

不能对以下内容执行固定表达替换：

- 引用文本。
- 代码。
- JSON。
- Schema。
- 用户明确要求原样保留的文本。
- Markdown 表格。
- 多语言混合且无法可靠判断边界的片段。

## 10.4 中文分词

第一阶段不要求实现复杂中文语义分词。

可采用：

- Unicode 字符扫描。
- 固定短语词典。
- 边界匹配。
- 保护片段区间判断。

如果后续引入中文分词库，必须评估依赖体积、运行性能、许可证和跨平台兼容性。

---

# 11. 否定条件和语义约束保护

## 11.1 高风险词语

必须特别保护以下类型的语义：

| 类型 | 示例 |
|---|---|
| 否定 | 不、不要、禁止、不能、不可、无 |
| 条件 | 如果、仅当、除非、当且仅当 |
| 限制 | 仅、必须、不得、至少、至多 |
| 例外 | 除外、除非、特殊情况 |
| 范围 | 全部、部分、仅限、任何 |
| 时间 | 之前、之后、期间、立即 |
| 顺序 | 首先、然后、最后、之前 |
| 程度 | 严格、尽量、优先、必须 |
| 权限 | 允许、禁止、授权、未授权 |
| 数量 | 一个、多个、全部、任意 |

这类词语不能简单删除。

## 11.2 约束短语检测

建议建立 Constraint Detector。

```go
type ConstraintType string

const (
    ConstraintNegation   ConstraintType = "negation"
    ConstraintCondition  ConstraintType = "condition"
    ConstraintLimit      ConstraintType = "limit"
    ConstraintException ConstraintType = "exception"
    ConstraintScope      ConstraintType = "scope"
    ConstraintTemporal   ConstraintType = "temporal"
    ConstraintOrder      ConstraintType = "order"
    ConstraintPermission ConstraintType = "permission"
)

type ConstraintSpan struct {
    Start int
    End   int

    Type ConstraintType

    Text string
}
```

Constraint Detector 的目的不是理解全部自然语言，而是标记高风险语义区域。

如果一个候选压缩操作会删除或改变约束词，必须拒绝该操作。

## 11.3 否定词保护

示例：

原文：

```text
不要自动删除生产环境中的数据。
```

任何压缩操作都不能删除：

- 不要。
- 自动。
- 生产环境。
- 数据。

特别是不能将其变成：

```text
自动删除生产环境数据。
```

## 11.4 条件约束保护

原文：

```text
如果用户没有管理员权限，则禁止删除订单。
```

不能压缩为：

```text
禁止删除订单。
```

因为原文包含条件逻辑。

即使压缩后的表达更短，也必须保留完整条件关系。

## 11.5 范围保护

原文：

```text
仅允许修改 User 消息中的普通自然语言。
```

不能压缩成：

```text
允许修改消息内容。
```

因为操作范围被扩大。

---

# 12. 规则执行引擎

## 12.1 执行模式

提供三种模式：

| 模式 | 说明 | 默认 |
|---|---|---|
| off | 不进行规则压缩 | 否 |
| conservative | 只执行低风险规则 | 是 |
| aggressive | 执行更多经过授权的规则 | 否 |

第一阶段生产环境默认 `conservative`。

`aggressive` 不允许绕过 Analyzer、保护片段验证和结构验证。

## 12.2 执行顺序

```text
1. 检查优化是否开启
2. 检查 Message Role
3. 检查 Content 类型
4. 获取 Analyzer 保护片段
5. 构建可优化片段
6. 执行空白规范化
7. 执行明确重复内容合并
8. 执行低风险固定表达简化
9. 检查保护片段
10. 检查约束词
11. 检查结构
12. 估算 Token
13. 计算收益
14. 决定是否采用
```

## 12.3 多轮优化

第一阶段最多执行 2 轮。

原因：

- 避免规则之间反复修改。
- 避免压缩结果不断变化。
- 控制运行耗时。
- 提高结果确定性。

如果第二轮没有新增收益，应立即结束。

## 12.4 确定性要求

相同输入、相同策略版本、相同规则版本，必须得到相同的优化文本。

随机占位符只影响中间标识符，不得影响最终恢复结果。

规则执行顺序必须固定。

---

# 13. 语义安全验证

## 13.1 验证层次

Rule Optimizer 必须实现以下验证：

1. 结构验证。
2. 保护片段验证。
3. 约束词验证。
4. 数值验证。
5. 消息 Role 验证。
6. 消息顺序验证。
7. 结果可恢复验证。
8. 收益验证。

## 13.2 结构验证

必须检查：

- Message 数量未改变。
- Message Role 未改变。
- Message 顺序未改变。
- Tool Call 未改变。
- Tool Arguments 未改变。
- Tool Definition 未改变。
- Response Format 未改变。
- 多模态内容未改变。
- 未知字段未丢失。

## 13.3 保护片段验证

每个占位符：

- 必须存在。
- 必须只出现一次。
- 必须保持原始内容映射。
- 必须保持相对顺序。
- 不允许被拆分。
- 不允许被改写。

## 13.4 约束词验证

压缩前提取 ConstraintSpan。

压缩后重新识别并比较。

如果出现：

- 否定词丢失。
- 条件词丢失。
- 范围词丢失。
- 限制词丢失。
- 例外条件丢失。
- 权限条件改变。

则拒绝本次压缩。

注意：约束词验证属于保守的安全检查，并不能证明完整语义等价。因此第一阶段必须限制优化规则的适用范围，不能将该检查当作完整的自然语言语义理解能力。

## 13.5 数值验证

压缩前后比较受保护片段集合。

必须保证：

- 数字数量不变。
- 金额数量不变。
- 日期数量不变。
- 百分比数量不变。
- 业务标识符数量不变。
- 每个占位符映射不变。

## 13.6 验证失败策略

```text
Optimization Candidate
       |
       v
Validation Failed?
       |
   +---+---+
   |       |
  Yes      No
   |       |
   v       v
Discard   Evaluate Benefit
   |
   v
Use Original Prompt
```

不能在验证失败后继续使用部分优化结果。

---

# 14. Token 估算和收益评估

## 14.1 设计原则

压缩收益不能只看字符数量。

不同模型的 Tokenizer 不同，同样的文本可能产生不同 Token 数量。

因此必须优先使用目标模型对应的 Tokenizer。

## 14.2 Token 统计优先级

1. 模型专属 Tokenizer。
2. 已验证兼容的 Provider Token Usage（仅适用于实际调用后的统计）。
3. 通用 Token 估算器。

规则优化发生在模型调用之前，通常无法获得本次请求的真实 Provider Usage。

因此，优化阶段主要使用 Tokenizer 进行预估，最终实际 Usage 由 Cost 模块记录。

## 14.3 Token 统计结构

```go
type TokenEstimate struct {
    Count int64

    Method string

    TokenizerID string

    Accuracy string
}
```

Accuracy：

- `exact`：使用目标模型对应的 Tokenizer。
- `estimated`：使用通用估算。
- `unknown`：无法可靠估算。

## 14.4 收益计算

```text
Token Savings =
Original Input Tokens - Optimized Input Tokens
```

```text
Savings Ratio =
Token Savings / Original Input Tokens
```

示例：

| 指标 | 原始值 | 优化值 |
|---|---:|---:|
| 输入 Token | 1,000 | 850 |
| 节省 Token | - | 150 |
| 节省比例 | - | 15% |

以上仅为计算示例，不代表实际压缩效果。

## 14.5 采用阈值

建议初始默认值：

| 参数 | 默认值 |
|---|---:|
| 最小节省 Token | 5 |
| 最小节省比例 | 1% |
| 最大执行轮数 | 2 |
| 最大处理时间 | 100 ms |

以上参数必须配置化。

如果原始 Prompt 很短，少量 Token 变化可能没有实际价值。

## 14.6 采用条件

必须同时满足：

1. 所有安全验证通过。
2. 保护片段完整。
3. 消息结构未改变。
4. 约束条件未发生可检测变化。
5. 预计 Token 数量下降。
6. 达到最小收益阈值。

如果不能证明收益，则保留原始 Prompt。

## 14.7 规则优化器成本

规则优化器本身不产生额外模型调用成本，但仍然存在：

- CPU 资源成本。
- 内存资源成本。
- 执行延迟。
- 维护成本。

因此必须记录规则压缩耗时，避免为了节省少量 Token 引入过高处理开销。

---

# 15. Go 项目目录结构

建议目录：

```text
internal/
└── prompt/
    ├── analyzer/
    │   └── ...
    │
    ├── optimizer/
    │   ├── rule/
    │   │   ├── optimizer.go
    │   │   ├── pipeline.go
    │   │   ├── registry.go
    │   │   ├── config.go
    │   │   ├── types.go
    │   │   ├── errors.go
    │   │   │
    │   │   ├── rules/
    │   │   │   ├── whitespace.go
    │   │   │   ├── blank_lines.go
    │   │   │   ├── duplicate.go
    │   │   │   ├── phrase.go
    │   │   │   ├── punctuation.go
    │   │   │   └── constraint.go
    │   │   │
    │   │   ├── guards/
    │   │   │   ├── protected_span.go
    │   │   │   ├── placeholder.go
    │   │   │   ├── semantic.go
    │   │   │   ├── structure.go
    │   │   │   └── numeric.go
    │   │   │
    │   │   ├── evaluator/
    │   │   │   ├── token.go
    │   │   │   ├── benefit.go
    │   │   │   └── decision.go
    │   │   │
    │   │   └── tests/
    │   │       ├── optimizer_test.go
    │   │       ├── rules_test.go
    │   │       ├── semantic_test.go
    │   │       ├── structure_test.go
    │   │       ├── benefit_test.go
    │   │       └── fuzz_test.go
    │   │
    │   └── ...
```

要求：

- 目录名称与现有项目规范一致。
- 如果已有 Prompt Engine 目录结构，应在现有目录基础上扩展。
- 不得为了符合示例目录而重复创建组件。

---

# 16. 核心 Go 接口设计

## 16.1 RuleOptimizer

```go
type RuleOptimizer interface {
    Optimize(
        ctx context.Context,
        req RuleOptimizeRequest,
    ) (*RuleOptimizeResult, error)
}
```

## 16.2 RuleRegistry

```go
type RuleRegistry interface {
    Register(rule OptimizationRule) error

    Get(id string) (OptimizationRule, bool)

    List() []OptimizationRule

    EnabledRules(config RuleOptimizeConfig) []OptimizationRule
}
```

## 16.3 RulePipeline

```go
type RulePipeline interface {
    Execute(
        ctx context.Context,
        input RuleInput,
        rules []OptimizationRule,
    ) (RuleOutput, error)
}
```

## 16.4 SemanticGuard

```go
type SemanticGuard interface {
    Validate(
        original string,
        optimized string,
    ) ValidationResult
}
```

## 16.5 ProtectedSpanGuard

```go
type ProtectedSpanGuard interface {
    Validate(
        optimized string,
        spans []ProtectedSpan,
    ) error
}
```

## 16.6 BenefitEvaluator

```go
type BenefitEvaluator interface {
    Evaluate(
        ctx context.Context,
        original string,
        optimized string,
        model ModelContextInfo,
    ) (BenefitResult, error)
}
```

## 16.7 BenefitResult

```go
type BenefitResult struct {
    OriginalTokens int64

    OptimizedTokens int64

    SavedTokens int64

    SavingsRatio float64

    Accuracy string

    Worthwhile bool

    Reason string
}
```

---

# 17. 关键算法实现要求

## 17.1 保护区间分段优化

Rule Optimizer 不能直接将完整的 `OptimizableContent` 作为普通文本进行修改。

必须根据 Analyzer 提供的保护区间，构建多个独立的可优化片段。

例如：

原文：

```text
请检查 /api/v1/orders 接口，确认 30 秒超时是否合理。
```

Analyzer 输出的逻辑结构：

```text
可优化片段：请检查
保护片段：/api/v1/orders
可优化片段：接口，确认
保护片段：30
可优化片段：秒超时是否合理。
```

优化器只能修改可优化片段。

特别注意：保护片段和可优化片段之间的边界不能被破坏。

## 17.2 区间替换

建议采用区间列表进行替换。

```go
type EditableRange struct {
    Start int
    End   int

    Text string
}
```

要求：

1. 所有区间来自 Analyzer 的有效结果。
2. 区间不得重叠。
3. 不允许越界。
4. 不允许跨越保护片段。
5. 替换前必须验证原始区间。
6. 从后向前替换，避免偏移变化。
7. 替换后必须重新执行保护片段验证。

## 17.3 规则操作必须有记录

```go
type RuleExecutionRecord struct {
    RuleID string

    RuleVersion string

    MessageIndex int

    Applied bool

    ChangeCount int

    DurationMs int64

    RejectionReason string
}
```

规则执行记录应能支持：

- 规则命中率统计。
- 压缩收益统计。
- 失败原因分析。
- 规则版本回滚。
- 灰度发布。

## 17.4 规则不能直接删除未知文本

所有删除操作必须满足：

- 有明确规则 ID。
- 有匹配范围。
- 有明确删除原因。
- 有前置条件。
- 有单元测试。
- 能被整体回滚。

禁止通过“看起来重复”“可能没有意义”等不确定判断直接删除内容。

---

# 18. 配置设计

建议默认配置：

```yaml
prompt:
  rule_optimizer:
    enabled: true

    mode: conservative

    max_optimization_passes: 2

    timeout_ms: 100

    min_savings_tokens: 5

    min_savings_ratio: 0.01

    rules:
      whitespace.normalize:
        enabled: true
        priority: 80

      whitespace.collapse_blank_lines:
        enabled: true
        priority: 80

      duplicate.exact_sentence:
        enabled: true
        priority: 60

      phrase.simplify:
        enabled: false
        priority: 50

      phrase.remove_politeness:
        enabled: false
        priority: 50

      punctuation.normalize:
        enabled: false
        priority: 40

    safety:
      preserve_negation: true
      preserve_conditions: true
      preserve_scope: true
      preserve_numbers: true
      preserve_dates: true
      preserve_money: true
      preserve_identifiers: true
      preserve_placeholders: true
      preserve_message_roles: true
      preserve_message_order: true

    fallback:
      on_validation_failure: original_request
      on_timeout: original_request
      on_error: original_request
```

## 18.1 配置约束

1. 生产默认模式为 conservative。
2. 不能通过普通租户配置关闭系统级安全规则。
3. 每次配置更新必须生成版本号。
4. 正在执行的请求使用配置快照。
5. 规则启停必须记录审计日志。
6. 规则配置变更不允许修改历史优化记录。

---

# 19. 数据持久化设计

## 19.1 数据存储原则

规则优化器默认不需要保存每一次完整文本修改记录。

必须区分：

- 规则元数据。
- 规则执行统计。
- Prompt 优化记录。
- Prompt 原始内容。

原始 Prompt 的保存与保留策略由 Prompt Engine 统一管理。

## 19.2 规则配置表

建议：

### prompt_optimization_rules

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| rule_key | VARCHAR(128) | 规则标识 |
| rule_name | VARCHAR(255) | 规则名称 |
| rule_type | VARCHAR(64) | 规则类型 |
| rule_version | VARCHAR(64) | 版本 |
| priority | INT | 优先级 |
| risk_level | VARCHAR(32) | 风险级别 |
| enabled | BOOLEAN | 是否启用 |
| config | JSONB | 规则配置 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 更新时间 |

## 19.3 规则执行统计表

建议：

### prompt_rule_execution_stats

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| rule_key | VARCHAR(128) | 规则标识 |
| rule_version | VARCHAR(64) | 规则版本 |
| execution_count | BIGINT | 执行次数 |
| applied_count | BIGINT | 命中次数 |
| rejected_count | BIGINT | 拒绝次数 |
| estimated_saved_tokens | BIGINT | 估算节省 Token |
| total_duration_ms | BIGINT | 累计耗时 |
| period_start | TIMESTAMPTZ | 统计周期开始 |
| period_end | TIMESTAMPTZ | 统计周期结束 |

## 19.4 统计要求

1. 可以按租户统计。
2. 可以按规则统计。
3. 可以按规则版本统计。
4. 可以按时间区间统计。
5. 不保存不必要的完整 Prompt。
6. 统计结果不能替代 Cost 模块的实际账单。

## 19.5 数据库职责边界

Rule Optimizer 不直接操作数据库。

由 Prompt Engine Service 和 Repository 负责数据持久化。

---

# 20. API 与模块集成

## 20.1 内部服务接口

Rule Optimizer 是内部模块，第一阶段不要求单独暴露公网 API。

Application 通过内部接口调用：

```go
optimized, err := promptEngine.Optimize(
    ctx,
    analyzeResult,
)
```

具体调用结构必须服从 MF-05-001 中的 Prompt Engine 统一接口。

## 20.2 与 Analyzer 集成

调用前检查：

- AnalysisID 有效。
- Analyzer 版本存在。
- PolicyVersion 存在。
- Message 数量合法。
- 保护片段映射完整。
- 所有保护片段区间有效。

如果 Analyzer 结果不完整，禁止继续优化。

## 20.3 与智能优化器集成

完整流程：

```text
Analyzer
   |
   v
Rule Optimizer
   |
   v
Rule Validation
   |
   v
Rule Benefit Evaluation
   |
   +---- 无收益 ----> 原始请求
   |
   v
Intelligent Optimizer（可选）
   |
   v
Final Validation
```

智能优化器只能接收经过保护处理的文本。

如果规则压缩已经达到优化目标，可以跳过智能优化器，以避免产生额外模型调用成本。

是否跳过由 Prompt Engine/Application 根据配置和预估收益决定，不由 Rule Optimizer 自行调用模型或决定 Provider。

---

# 21. 日志、监控与告警

## 21.1 日志字段

建议记录：

```json
{
  "request_id": "req_xxx",
  "optimization_id": "opt_xxx",
  "optimizer_type": "rule",
  "rule_version": "1.0.0",
  "status": "optimized",
  "original_tokens": 1000,
  "optimized_tokens": 850,
  "saved_tokens": 150,
  "savings_ratio": 0.15,
  "applied_rule_count": 2,
  "validation_passed": true,
  "duration_ms": 12
}
```

以上为示例结构。

## 21.2 监控指标

建议：

| 指标 | 类型 | 说明 |
|---|---|---|
| prompt_rule_optimize_total | Counter | 优化总次数 |
| prompt_rule_optimize_success_total | Counter | 成功次数 |
| prompt_rule_optimize_rejected_total | Counter | 验证拒绝次数 |
| prompt_rule_saved_tokens_total | Counter | 估算节省 Token |
| prompt_rule_optimize_duration_seconds | Histogram | 执行耗时 |
| prompt_rule_applied_total | Counter | 规则命中次数 |
| prompt_rule_no_benefit_total | Counter | 无收益次数 |
| prompt_rule_validation_failed_total | Counter | 验证失败次数 |

## 21.3 告警建议

以下情况需要告警或进入异常统计：

- 验证失败率突然升高。
- 某规则异常高频命中。
- 优化耗时超过阈值。
- Token 估算出现异常负值。
- 规则执行出现 Panic。
- 优化后 Token 反而持续增加。

规则验证失败不应直接导致整个 AI 请求失败，应按安全回滚策略使用原始请求。

---

# 22. 测试设计

## 22.1 单元测试

必须覆盖：

| 测试编号 | 测试内容 | 预期 |
|---|---|---|
| R-001 | 普通空格清理 | 成功 |
| R-002 | 连续空行清理 | 成功 |
| R-003 | 代码块保护 | 不修改 |
| R-004 | JSON 保护 | 不修改 |
| R-005 | SQL 保护 | 不修改 |
| R-006 | API 路径保护 | 不修改 |
| R-007 | 数字保护 | 不修改 |
| R-008 | 金额保护 | 不修改 |
| R-009 | 日期保护 | 不修改 |
| R-010 | UUID 保护 | 不修改 |
| R-011 | 完全重复句合并 | 满足条件才合并 |
| R-012 | 条件句保护 | 不改变 |
| R-013 | 否定句保护 | 不改变 |
| R-014 | 不同环境约束 | 不合并 |
| R-015 | 不同角色消息 | 不修改 |
| R-016 | Tool Call | 不修改 |
| R-017 | 多模态消息 | 不修改 |
| R-018 | 保护占位符 | 不丢失 |
| R-019 | 占位符顺序 | 保持 |
| R-020 | 无收益场景 | 使用原始文本 |
| R-021 | 验证失败 | 回滚 |
| R-022 | 配置关闭 | 不优化 |

## 22.2 反向测试

必须专门测试容易发生语义错误的情况。

### 测试一：否定条件

原文：

```text
不要删除生产数据库中的任何数据。
```

预期：不得删除或改变否定表达。

### 测试二：条件限制

原文：

```text
如果没有管理员权限，则禁止执行删除操作。
```

预期：必须保留条件关系。

### 测试三：范围限制

原文：

```text
只允许修改 User 消息中的普通自然语言。
```

预期：不得扩大修改范围。

### 测试四：数字保护

原文：

```text
服务监听 8080 端口，超时时间为 30 秒。
```

预期：数字完整保留。

### 测试五：不同条件下的相似语句

原文：

```text
开发环境超时时间为 30 秒。
生产环境超时时间为 60 秒。
```

预期：不得合并。

### 测试六：用户明确要求保留

原文：

```text
请原样保留下面这句话："不要修改任何配置。"
```

预期：引号内部文本必须完整保留。

## 22.3 集成测试

必须验证：

1. Analyzer → Rule Optimizer。
2. Rule Optimizer → ProtectedSpanGuard。
3. Rule Optimizer → SemanticGuard。
4. Rule Optimizer → TokenEstimator。
5. Rule Optimizer → BenefitEvaluator。
6. Rule Optimizer → Prompt Engine。
7. 优化失败 → 原始请求回滚。
8. 优化成功 → 输出优化请求。
9. 规则配置更新 → 新请求使用新版本。
10. 多租户环境下规则配置隔离。

## 22.4 Fuzz 测试

必须对以下组件实施 Fuzz：

- 空白规范化。
- 重复句识别。
- 区间替换。
- 保护片段验证。
- 约束词检测。
- 优化结果恢复。

要求：

- 不 Panic。
- 不越界。
- 不死循环。
- 不修改保护片段。
- 不产生非法 UTF-8。
- 不改变消息结构。

## 22.5 性能测试

建议测试：

| 场景 | 输入大小 |
|---|---:|
| 短 Prompt | 1 KB |
| 普通 Prompt | 10 KB |
| 长 Prompt | 100 KB |
| 超长 Prompt | 1 MB |

性能目标：

- 1 KB 文本 P95 小于 5 ms。
- 10 KB 文本 P95 小于 20 ms。
- 100 KB 文本 P95 小于 100 ms。

这些指标需要在实际目标环境中压测确认。

---

# 23. 验收标准

## 23.1 功能验收

| 编号 | 验收项 | 标准 |
|---|---|---|
| A-001 | Analyzer 集成 | 正确接收分析结果 |
| A-002 | 保护区间处理 | 不跨保护区间修改 |
| A-003 | 空白清理 | 正确处理普通自然语言 |
| A-004 | 冗余删除 | 仅执行白名单规则 |
| A-005 | 重复合并 | 仅合并明确等价内容 |
| A-006 | 表达简化 | 只执行已验证规则 |
| A-007 | 否定保护 | 不改变否定条件 |
| A-008 | 条件保护 | 不改变条件关系 |
| A-009 | 数值保护 | 不改变数值 |
| A-010 | Role 保护 | 不改变消息角色 |
| A-011 | 结构保护 | 不改变 Tool 和 Schema |
| A-012 | 占位符保护 | 完整且唯一 |
| A-013 | 收益计算 | 正确计算 Token 变化 |
| A-014 | 无收益回滚 | 使用原始请求 |
| A-015 | 验证失败回滚 | 使用原始请求 |
| A-016 | 配置管理 | 支持规则启停 |
| A-017 | 规则追踪 | 能追踪规则版本 |
| A-018 | 可观测性 | 具有日志和指标 |

## 23.2 质量验收

必须满足：

- 所有 P0 单元测试通过。
- 所有结构测试通过。
- 所有保护片段测试通过。
- 所有反向语义测试通过。
- Fuzz 测试无已知失败。
- `go test -race ./...` 通过。
- `go vet ./...` 通过。
- 关键路径有 Benchmark。
- 不存在未经授权的模型调用。
- 不存在未记录的文本删除操作。

## 23.3 第一阶段上线标准

第一阶段生产环境只允许开启：

- 普通空白规范化。
- 连续空行合并。
- 经过验证的完全重复句合并。

其他规则先关闭，通过测试样本和真实请求回放验证后，再逐步开放。

---

# 24. AI 编程工具实施计划

## Phase 1：基础架构

目标：建立规则压缩器框架。

任务：

1. 检查现有 Prompt Engine 代码。
2. 阅读 MF-05-001 和 MF-05-002。
3. 建立 Rule Optimizer 目录。
4. 定义输入输出结构。
5. 定义 OptimizationRule 接口。
6. 实现 RuleRegistry。
7. 实现 RulePipeline。
8. 实现规则配置加载。
9. 编写基础测试。

交付：可运行的规则优化框架。

## Phase 2：保护片段集成

目标：确保所有优化规则不能修改保护内容。

任务：

1. 接收 Analyzer 输出。
2. 获取 ProtectedSpan。
3. 构建 EditableRange。
4. 实现保护区间检查。
5. 实现占位符完整性检查。
6. 实现相对顺序验证。
7. 实现原文恢复。
8. 实现失败回滚。

交付：具备安全边界的规则优化框架。

## Phase 3：低风险压缩规则

目标：实现第一批可上线规则。

任务：

1. 实现普通空格规范化。
2. 实现连续空行合并。
3. 实现普通自然语言首尾空白清理。
4. 实现 Markdown 结构保护。
5. 实现规则执行记录。
6. 实现规则单元测试。
7. 实现规则配置开关。

交付：第一批低风险规则。

## Phase 4：重复内容识别

目标：实现精确重复表达合并。

任务：

1. 实现句子边界识别。
2. 实现句子规范化比较。
3. 实现完全重复句识别。
4. 排除不同条件下的句子。
5. 排除含保护片段的句子。
6. 排除跨消息重复。
7. 实现重复合并记录。
8. 完成正反向测试。

交付：安全的精确重复合并规则。

## Phase 5：语义约束保护

目标：阻止规则修改高风险语义。

任务：

1. 实现否定词检测。
2. 实现条件词检测。
3. 实现范围词检测。
4. 实现限制词检测。
5. 实现例外条件检测。
6. 实现数字对比。
7. 实现约束变化检测。
8. 实现失败回滚。

交付：SemanticGuard。

## Phase 6：收益评估

目标：判断压缩是否值得采用。

任务：

1. 定义 TokenEstimator。
2. 接入模型 Tokenizer 抽象。
3. 实现通用估算器。
4. 实现优化前后 Token 比较。
5. 实现最小收益阈值。
6. 实现收益统计。
7. 实现无收益回滚。

交付：BenefitEvaluator。

## Phase 7：Prompt Engine 集成

目标：正式接入 Prompt Engine。

任务：

1. 注册 Rule Optimizer。
2. 接入 Application 调用链。
3. 与 Analyzer 集成。
4. 与后续 Intelligent Optimizer 集成。
5. 接入 Prompt Validator。
6. 接入 Cost 统计接口。
7. 增加日志和监控。
8. 增加配置管理。

交付：可在真实模型调用前执行的规则压缩能力。

## Phase 8：测试和上线

任务：

1. 完成单元测试。
2. 完成集成测试。
3. 完成 Fuzz 测试。
4. 完成性能测试。
5. 完成真实请求回放。
6. 检查语义错误案例。
7. 检查保护片段完整性。
8. 完成代码评审。
9. 输出测试报告。
10. 以保守模式上线。

交付：第一阶段可上线版本。

---

# 25. AI 编程工具执行提示词

以下提示词可以直接交给 AI 编程工具执行。

## 25.1 总任务提示词

```text
你现在负责开发 ModelFlow AI 项目中的 Prompt Rule Optimizer。

请先检查项目现有代码和目录结构，阅读以下设计文档：

1. MF-01-002 模块边界与职责设计说明书
2. MF-01-003 核心业务流程与时序设计说明书
3. MF-05-001 Prompt Engine 总体设计说明书
4. MF-05-002 Prompt 结构分析与保护片段识别器详细设计说明书
5. MF-05-003 规则压缩优化器详细设计与开发任务书

技术栈为 Go + Vue 3 + TypeScript + PostgreSQL。

本次任务只开发 Go 后端 Rule Optimizer，不要擅自开发前端页面。

开发要求：

一、架构要求

1. 复用现有 Prompt Engine。
2. 复用 Analyzer 输出结构。
3. 不创建重复的数据模型。
4. 不直接修改原始 Chat Request。
5. 不调用任何大模型。
6. 不调用 Provider。
7. 不负责模型路由。
8. 不负责最终质量决策。
9. 不负责预算核算。

二、安全要求

1. System/Developer/Assistant/Tool 默认不优化。
2. 代码、JSON、YAML、XML、SQL 默认不优化。
3. Tool Definition 和 JSON Schema 默认不优化。
4. API 路径、变量名、日期、金额、数字和业务标识符默认保护。
5. 不得删除否定词。
6. 不得改变条件关系。
7. 不得改变任务范围。
8. 不得修改保护占位符。
9. 验证失败必须回滚原始请求。
10. 不允许通过简单字符串替换绕过保护区间。

三、第一阶段只实现以下规则

1. 普通空格规范化。
2. 连续空行合并。
3. 普通自然语言首尾空白清理。
4. 完全重复句合并。

其他规则默认关闭。

四、必须实现

1. RuleOptimizer。
2. RuleRegistry。
3. RulePipeline。
4. ProtectedSpanGuard。
5. SemanticGuard。
6. StructureValidator。
7. TokenEstimator。
8. BenefitEvaluator。
9. OptimizationDiff。
10. 配置加载和规则版本管理。

五、测试要求

1. 单元测试。
2. 集成测试。
3. 反向语义测试。
4. 保护片段测试。
5. Fuzz 测试。
6. Benchmark。
7. go test -race。
8. go vet。

六、执行方式

按照 Phase 逐步实施。

每个 Phase 完成后：

1. 输出实际修改文件清单。
2. 说明每个文件的作用。
3. 运行相关测试。
4. 输出测试结果。
5. 列出未完成事项。
6. 不允许用伪代码代替实际实现。
7. 不允许只创建空接口和空文件。
8. 不允许在没有测试的情况下声称开发完成。

最终交付必须是可编译、可运行、可测试的 Go 代码。
```

## 25.2 Phase 1 开发提示词

```text
请执行 MF-05-003 Phase 1：Rule Optimizer 基础架构。

具体要求：

1. 检查现有 Prompt Engine 目录。
2. 创建或扩展 Rule Optimizer 模块。
3. 定义规则输入输出结构。
4. 定义 OptimizationRule 接口。
5. 实现 RuleRegistry。
6. 实现 RulePipeline。
7. 实现规则启停配置。
8. 实现规则优先级排序。
9. 实现规则版本管理。
10. 编写基础单元测试。

本阶段暂时不实现实际文本压缩规则。

必须保证：

- go test 通过。
- go vet 通过。
- 不重复定义项目已有数据结构。
- 不影响现有 Prompt Engine 编译。

完成后输出文件清单、测试报告和下一阶段所需接口。
```

## 25.3 Phase 2 开发提示词

```text
请执行 MF-05-003 Phase 2：保护片段集成。

具体要求：

1. 接收 MF-05-002 Analyzer 输出。
2. 根据 ProtectedSpan 构建 EditableRange。
3. 只允许在可编辑区间执行规则。
4. 实现区间重叠检查。
5. 实现字节偏移合法性检查。
6. 实现保护占位符完整性检查。
7. 实现占位符相对顺序检查。
8. 实现原始内容恢复。
9. 实现失败回滚。

必须测试：

- 中文 UTF-8。
- Emoji。
- 多个保护片段。
- 相邻保护片段。
- 重叠区间。
- 保护片段丢失。
- 占位符重复。
- 占位符修改。
- 占位符顺序改变。
- 优化器意外删除保护内容。

任何保护片段验证失败都必须返回原始请求。

完成后运行单元测试和 Fuzz 测试。
```

## 25.4 Phase 3 开发提示词

```text
请执行 MF-05-003 Phase 3：低风险文本压缩规则。

只实现：

1. 普通自然语言多余空格清理。
2. 普通自然语言连续空行合并。
3. 普通自然语言首尾空白清理。

禁止修改：

- 代码。
- JSON。
- YAML。
- XML。
- SQL。
- Markdown 代码块。
- Markdown 表格。
- Tool Schema。
- URL。
- API 路径。
- 变量名。
- 保护占位符。

必须使用 Analyzer 提供的可编辑区间。

每次修改必须产生 OptimizationChange 记录。

必须实现规则开关、规则版本和单元测试。

如果无法确定文本是否安全可编辑，则不进行修改。
```

## 25.5 Phase 4 开发提示词

```text
请执行 MF-05-003 Phase 4：完全重复句合并。

要求：

1. 只合并同一条 User 消息中的完全重复句。
2. 不允许跨消息合并。
3. 不允许跨 Role 合并。
4. 不允许修改条件不同的句子。
5. 不允许修改含保护占位符的句子。
6. 不允许使用大模型判断相似度。
7. 只允许通过确定性规则识别完全重复内容。
8. 必须保留句子之间的必要标点。
9. 必须输出变更记录。
10. 必须可以通过规则开关关闭。

重点测试：

- 完全重复句。
- 标点不同的句子。
- 条件不同的句子。
- 否定条件不同的句子。
- 数值不同的句子。
- 多语言句子。
- Markdown 列表。
- 不同消息中的重复内容。

不能证明完全等价的句子一律不合并。
```

## 25.6 Phase 5 开发提示词

```text
请执行 MF-05-003 Phase 5：SemanticGuard。

要求实现：

1. 否定词检测。
2. 条件词检测。
3. 限制词检测。
4. 范围词检测。
5. 例外条件检测。
6. 时间关系检测。
7. 权限约束检测。
8. 数值保护检查。
9. 约束词变化检查。

本模块不是完整自然语言理解系统。

不要声称能够证明任意两段自然语言语义等价。

对于存在语义不确定性的修改，必须拒绝。

必须编写大量反向测试，重点验证：

- 不要 / 要。
- 允许 / 禁止。
- 仅 / 全部。
- 如果 / 无条件。
- 至少 / 至多。
- 之前 / 之后。
- 开发环境 / 生产环境。
- 用户 / 管理员。
- 创建 / 删除。

验证失败时回滚原始文本。
```

## 25.7 Phase 6 开发提示词

```text
请执行 MF-05-003 Phase 6：Token 估算和收益评估。

要求：

1. 实现 TokenEstimator 接口。
2. 优先支持目标模型 Tokenizer。
3. 没有 Tokenizer 时使用通用估算。
4. 标记 exact、estimated、unknown。
5. 比较优化前后 Token。
6. 实现最小节省 Token 阈值。
7. 实现最小节省比例。
8. 无实际收益时不采用优化结果。
9. 不允许将估算 Token 伪装成 Provider 实际 Usage。
10. 将最终实际 Usage 交由 Cost 模块核算。

必须测试：

- 优化前后 Token 相同。
- 优化后 Token 减少。
- 优化后 Token 增加。
- 原始文本为空。
- Tokenizer 不可用。
- Token 估算失败。
- 极短 Prompt。
```

## 25.8 Phase 7 开发提示词

```text
请执行 MF-05-003 Phase 7：Prompt Engine 集成。

要求：

1. 接入 Analyzer。
2. 接入 Rule Optimizer。
3. 接入 ProtectedSpanGuard。
4. 接入 SemanticGuard。
5. 接入 TokenEstimator。
6. 接入 BenefitEvaluator。
7. 接入 Prompt Engine 统一流程。
8. 输出 OptimizationResult。
9. 验证失败回滚。
10. 优化收益不足回滚。
11. 记录规则版本和优化版本。
12. 接入日志和监控。

不要直接调用 Provider。

不要直接操作 Budget。

不要自行选择模型。

完成后必须通过端到端集成测试。
```

---

# 26. 第一阶段开发优先级

| 功能 | 优先级 | 第一阶段是否上线 |
|---|---|---|
| 基础规则引擎 | P0 | 是 |
| 保护区间集成 | P0 | 是 |
| 普通空格清理 | P0 | 是 |
| 连续空行合并 | P0 | 是 |
| 首尾空白清理 | P0 | 是 |
| 完全重复句合并 | P0 | 通过测试后上线 |
| 否定条件保护 | P0 | 是 |
| 保护占位符验证 | P0 | 是 |
| Token 收益评估 | P0 | 是 |
| 固定短语简化 | P1 | 暂不默认开启 |
| 礼貌性表达删除 | P1 | 暂不默认开启 |
| 标点自动规范化 | P1 | 暂不默认开启 |
| 中文复杂语义压缩 | P2 | 不纳入第一阶段 |
| 自动语义重写 | P2 | 由智能优化器处理 |

---

# 27. 最终验收结论

规则压缩优化器的成功标准不是压缩率最高，而是：

1. 不引入额外大模型调用。
2. 不修改原始任务意图。
3. 不破坏保护片段。
4. 不改变否定条件。
5. 不改变业务约束。
6. 不改变消息结构。
7. 能够证明优化前后结构和关键内容一致。
8. 确实降低目标模型的输入 Token 数量。
9. 优化收益不足时自动放弃。
10. 发生异常时可以无损回滚。

**第一阶段应当采用保守策略：先实现确定性、安全、可验证的压缩能力，再逐步增加复杂规则。**

规则压缩器是 ModelFlow AI 控制 Prompt 成本的第一道优化环节。它应尽可能低成本地消除明确冗余，为后续智能 Prompt 优化器提供更干净、更短且结构完整的输入。