# MF-05-007 Prompt 优化验证、回滚与收益评估设计说明书

**文档编号：** MF-05-007  
**文档名称：** Prompt 优化验证、回滚与收益评估设计说明书  
**项目名称：** ModelFlow AI  
**版本：** V1.0  
**文档状态：** 开发基线  
**所属模块：** Prompt Engine / Quality / Cost / Application  
**适用阶段：** 第一阶段及后续扩展阶段

---

# 1. 文档目的

## 1.1 建设背景

ModelFlow AI 的 Prompt Engine 包含以下处理能力：

1. Prompt 结构分析。
2. 保护片段识别。
3. 规则压缩。
4. 智能 Prompt 优化。
5. 历史上下文压缩。
6. 模型适配与 Prompt 转换。

上述操作可能改变 Prompt 的文本长度、表达方式、消息内容和上下文结构。

即使优化后的 Prompt Token 数量减少，也不代表优化成功。

例如：

原始 Prompt：

```text
请分析2025年中国铝行业的供需情况。
重点关注电解铝产量、进口量、出口量、社会库存。
请分别列出数据来源、统计口径和数据时间。
如果数据缺失，请明确标记，不允许自行编造。
最终使用Markdown表格输出。
```

错误优化结果：

```text
分析中国铝行业供需情况，关注产量、进出口和库存，使用表格输出。
```

虽然优化后的 Prompt 更短，但丢失了：

- 2025 年这一时间范围。
- 数据来源要求。
- 统计口径要求。
- 数据时间要求。
- 数据缺失处理规则。
- 禁止编造数据的约束。

因此，不能仅以 Token 减少量判断优化效果。

ModelFlow AI 必须建立统一的优化验证、回滚和收益评估机制。

## 1.2 建设目标

本模块需要实现：

1. 建立统一 Prompt 优化验证框架。
2. 建立原始 Prompt 与优化 Prompt 的版本关联。
3. 验证消息结构是否完整。
4. 验证 Role 和消息顺序是否发生变化。
5. 验证保护片段是否完整。
6. 验证任务目标和关键约束是否保留。
7. 验证 Tool Definition 和 JSON Schema 是否被修改。
8. 验证上下文摘要是否丢失重要信息。
9. 验证模型适配结果是否符合目标模型能力。
10. 优化失败时自动回滚。
11. 记录每一步优化操作和成本。
12. 评估优化前后的 Token、费用、延迟和任务质量。
13. 计算优化的净收益。
14. 支持按租户、模型、Provider、优化策略统计优化效果。
15. 支持根据实际数据动态调整优化策略。

## 1.3 核心原则

**Prompt 优化成功不等于 Token 减少。**

只有同时满足以下条件，才可以认定为有效优化：

- 用户任务目标没有发生不可接受的变化。
- 关键约束没有丢失。
- 保护内容完整。
- 请求仍然满足目标模型能力要求。
- 优化没有造成不可接受的任务质量下降。
- 总调用成本具有正向收益，或者存在明确且经授权的其他收益。

对于无法可靠判断语义是否保持的请求，默认采用保守策略。

---

# 2. 模块职责与边界

## 2.1 模块定位

Prompt Optimization Validation 属于 Prompt Engine 的质量控制子模块。

主要负责验证 Prompt 处理过程本身，不负责最终业务任务质量的全部判断。

整体流程：

```text
Client Request
      |
      v
Application
      |
      v
Prompt Engine
      |
      +--> Original Snapshot
      |
      +--> Structure Analyzer
      |
      +--> Protected Segment Detector
      |
      +--> Rule Optimizer
      |
      +--> Intelligent Optimizer
      |
      +--> Context Compressor
      |
      +--> Model Adapter
      |
      v
Prompt Validation
      |
      +--> Structure Validation
      |
      +--> Protection Validation
      |
      +--> Constraint Validation
      |
      +--> Semantic Validation
      |
      +--> Capability Validation
      |
      +--> Benefit Evaluation
      |
      v
Commit / Rollback
      |
      v
Application
      |
      v
Router
      |
      v
Provider
      |
      v
Quality
      |
      v
Cost / Budget / Logging
```

实际执行时，Prompt 优化和验证可以在每个阶段分别进行，也可以在最终提交前执行一次完整验证。

推荐采用：

- 阶段验证：每个优化步骤完成后进行低成本检查。
- 最终验证：所有优化步骤完成后执行完整检查。
- 执行后评估：由 Quality 和 Cost 根据实际模型结果评估最终效果。

## 2.2 职责划分

| 模块 | 主要职责 | 不负责 |
|---|---|---|
| Prompt Engine | 优化流程编排、验证、回滚 | 最终业务质量决策 |
| Prompt Validator | 验证 Prompt 完整性和约束 | 选择模型 |
| Rollback Manager | 恢复原始 Prompt 或上一个有效版本 | Provider 重试 |
| Benefit Evaluator | 估算优化收益 | 实际账单结算 |
| Application | 决定是否继续、重试或升级 | 修改验证规则 |
| Quality | 评估模型输出质量 | 直接修改 Prompt |
| Cost | 核算真实模型调用费用 | 判断语义正确性 |
| Budget | 预算预留、提交和释放 | 计算优化质量 |

特别注意：

Prompt Validator 的 PASS 只表示 Prompt 转换符合已知验证规则，不代表最终模型一定能够正确完成任务。

最终输出质量必须由 Quality 模块独立评估。

---

# 3. Prompt 优化验证总体架构

## 3.1 验证层级

建议建立七层验证机制。

| 层级 | 验证内容 | 验证方式 | 失败处理 |
|---|---|---|---|
| L1 | 结构完整性 | 确定性校验 | 回滚 |
| L2 | Role 和顺序 | 确定性校验 | 回滚 |
| L3 | 保护片段完整性 | Hash、占位符校验 | 回滚 |
| L4 | 关键约束完整性 | 规则校验 | 回滚或拒绝 |
| L5 | 语义一致性 | 规则与模型辅助 | 保守回滚 |
| L6 | 模型能力兼容性 | Capability Validator | 拒绝或重新适配 |
| L7 | 优化收益 | Token、成本、质量评估 | 不采用无收益优化 |

其中：

L1 至 L4 必须以确定性校验为主。

L5 可以引入模型辅助判断，但不能让模型评价结果覆盖硬性验证失败。

L6 依赖 Model Registry。

L7 需要结合实际执行结果，不应仅依赖请求执行前的估算。

## 3.2 验证流程

```text
Original Prompt Snapshot
          |
          v
Generate Baseline Hash
          |
          v
Run Optimization Pipeline
          |
          v
Generate Optimized Version
          |
          v
L1 Structure Validation
          |
          v
L2 Role & Order Validation
          |
          v
L3 Protected Segment Validation
          |
          v
L4 Constraint Validation
          |
          v
L5 Semantic Validation
          |
          v
L6 Capability Validation
          |
          v
L7 Estimated Benefit Evaluation
          |
          v
      All Passed?
       /       \
     Yes        No
      |          |
      v          v
Commit Version  Rollback
      |
      v
Execute Model
      |
      v
Quality Evaluation
      |
      v
Actual Cost Evaluation
      |
      v
Final Benefit Record
```

## 3.3 验证模式

定义三种模式：

```go
type ValidationMode string

const (
    ValidationModeStrict      ValidationMode = "strict"
    ValidationModeBalanced    ValidationMode = "balanced"
    ValidationModePerformance ValidationMode = "performance"
)
```

### Strict

适用于：

- 代码生成。
- SQL 生成。
- API 调用。
- 数据库操作。
- 自动化执行。
- Tool Calling。
- 有严格 JSON Schema 的请求。

特点：

- 关键内容必须完整。
- 不接受未经验证的语义变化。
- 不允许静默降级。
- 无法确认时回滚。

### Balanced

适用于：

- 普通问答。
- 文档生成。
- 内容分析。
- 信息整理。
- 普通知识问答。

特点：

- 允许经过验证的表达简化。
- 允许安全删除冗余内容。
- 对关键约束执行严格保护。
- 语义不确定时回滚。

### Performance

适用于：

- 用户明确允许优先降低成本的请求。
- 已经过验证的固定任务模板。
- 低风险批量任务。

特点：

- 优先执行低成本规则。
- 允许使用经过验证的压缩策略。
- 不得绕过结构、Role、保护片段等硬性校验。
- 不得将潜在质量下降隐藏为优化成功。

**Performance 模式不意味着可以忽略任务正确性。**

## 3.4 默认策略

```yaml
prompt_validation:
  enabled: true

  default_mode: balanced

  validate_after_each_step: true

  validate_before_commit: true

  rollback_on_failure: true

  allow_uncertain_semantic_result: false

  allow_protected_segment_change: false

  allow_role_change: false

  allow_message_order_change: false

  allow_tool_schema_change: false

  allow_json_schema_change: false

  allow_unknown_capability: false

  enable_semantic_model_validation: false
```

---

# 4. 原始 Prompt 快照与版本管理

## 4.1 设计目标

优化过程必须具备完整的版本链。

至少包括：

- 原始请求版本。
- 结构分析版本。
- 规则压缩版本。
- 智能优化版本。
- 上下文压缩版本。
- 模型适配版本。
- 最终验证通过版本。

不要求每个步骤都产生完整正文的永久副本，但必须保存足以恢复和审计的版本信息。

## 4.2 PromptVersion

建议 Go 结构：

```go
type PromptVersion struct {
    ID string `json:"id"`

    RequestID string `json:"request_id"`

    ParentVersionID string `json:"parent_version_id,omitempty"`

    VersionType string `json:"version_type"`

    VersionNumber int `json:"version_number"`

    ContentHash string `json:"content_hash"`

    Content *PromptIR `json:"content,omitempty"`

    Status string `json:"status"`

    CreatedAt time.Time `json:"created_at"`
}
```

版本类型：

```text
original
analyzed
rule_optimized
intelligent_optimized
context_compressed
model_adapted
validated
```

状态：

```text
created
processing
validated
committed
rejected
rolled_back
expired
```

## 4.3 版本链

示例：

```text
prompt_v001_original
        |
        v
prompt_v002_analyzed
        |
        v
prompt_v003_rule_optimized
        |
        v
prompt_v004_intelligent_optimized
        |
        v
prompt_v005_context_compressed
        |
        v
prompt_v006_model_adapted
        |
        v
prompt_v007_validated
```

每个版本都必须记录：

- 父版本 ID。
- 优化器名称。
- 优化策略版本。
- 输入 Hash。
- 输出 Hash。
- 执行时间。
- Token 统计。
- 执行状态。
- 验证结果。

## 4.4 快照不可变

原始快照必须不可变。

建议：

```go
type PromptSnapshot struct {
    RequestID string

    OriginalPrompt *PromptIR

    OriginalHash string

    CreatedAt time.Time
}
```

约束：

1. 创建后禁止覆盖。
2. 优化器只能读取快照。
3. 优化器只能生成新版本。
4. 回滚必须指向已有版本。
5. 原始快照的修改只能通过新请求实现。
6. 快照正文遵循数据保留和隐私策略。

## 4.5 Hash 设计

推荐使用 SHA-256。

需要区分：

- 原始请求 Hash。
- 规范化 IR Hash。
- 各阶段 Prompt Hash。
- 保护片段 Hash。
- Tool Schema Hash。
- JSON Schema Hash。

注意：

Hash 不能替代内容校验。

例如，消息顺序变化后即使单条消息 Hash 未变化，整体请求 Hash 也必须变化。

对于包含 Secret 的字段，应先从需要计算和记录的内容范围中排除，或使用专门的安全摘要方案，避免日志泄露。

---

# 5. L1：结构完整性验证

## 5.1 验证目标

确保优化后的 Prompt IR 在结构上合法，并且没有丢失重要字段。

## 5.2 检查内容

必须验证：

- Prompt IR Version。
- Message 数量。
- Message ID。
- Message Role。
- Content 类型。
- Tool Call 数量。
- Tool Call ID。
- Tool Result 关联关系。
- 参数字段。
- Response Format。
- Metadata 中受保护的字段。
- 未知字段处理情况。

## 5.3 结构比较

建议建立结构指纹：

```go
type PromptStructureFingerprint struct {
    MessageCount int

    Roles []string

    MessageIDs []string

    ContentTypes [][]string

    ToolCallIDs []string

    ToolNames []string

    HasResponseFormat bool

    SchemaHash string

    ToolSchemaHash string
}
```

优化前后执行比较。

默认要求：

- 消息数量不变。
- 消息顺序不变。
- Role 不变。
- Tool Call 关系不变。
- Tool Schema 不变。
- JSON Schema 不变。

对于明确允许压缩的上下文摘要场景，消息结构变化必须由 Context Compressor 单独记录并经过专门验证，不能直接套用普通规则压缩策略。

## 5.4 失败处理

结构验证失败时：

```text
Validation Failed
       |
       v
Reject Current Version
       |
       v
Rollback To Parent Version
       |
       v
Record Failure
       |
       v
Continue Or Reject
```

如果原始 Prompt 也不符合目标模型能力，则返回错误，不得继续执行。

---

# 6. L2：Role 与消息顺序验证

## 6.1 验证目标

防止优化过程改变消息角色和执行上下文。

## 6.2 Role 验证

默认要求：

```text
original.messages[i].role
    ==
optimized.messages[i].role
```

以下行为默认禁止：

- System 转为 User。
- Developer 转为 System。
- Assistant 转为 User。
- Tool 转为 Assistant。
- 多个 Role 合并。
- 删除某条 Role 消息。

如果模型适配阶段经过显式批准执行 Role 映射，必须使用独立的 Model Adapter 验证规则，并保留原始 Role 和映射记录。

## 6.3 消息顺序验证

必须保证：

- 消息顺序不变。
- Assistant Tool Call 与 Tool Result 顺序正确。
- 多轮对话关系不变。
- 用户明确指定的上下文顺序不变。

## 6.4 测试用例

输入：

```json
{
  "messages": [
    {"role": "system", "content": "system rules"},
    {"role": "developer", "content": "developer rules"},
    {"role": "user", "content": "hello"}
  ]
}
```

非法优化结果：

```json
{
  "messages": [
    {"role": "system", "content": "system rules developer rules"},
    {"role": "user", "content": "hello"}
  ]
}
```

预期：

```text
FAILED
reason = ROLE_CHANGED
```

---

# 7. L3：保护片段完整性验证

## 7.1 验证目标

确保所有明确保护的内容没有被修改、删除、重复或调换顺序。

## 7.2 保护范围

默认包括：

- System Prompt。
- Developer Prompt。
- Tool Definition。
- Function Schema。
- JSON Schema。
- 代码块。
- SQL。
- Shell 命令。
- URL。
- API 路径。
- 文件路径。
- 变量名。
- 函数名。
- 数字。
- 日期。
- 金额。
- 版本号。
- 业务标识符。
- 用户明确要求保留的文本。

## 7.3 保护片段结构

```go
type ProtectedSegment struct {
    ID string

    MessageID string

    SegmentType string

    OriginalContent string

    OriginalHash string

    Start int

    End int

    Mandatory bool

    Sequence int
}
```

## 7.4 验证规则

对于每一个 Mandatory Segment：

1. 必须存在。
2. Hash 必须一致。
3. 出现次数必须符合原始定义。
4. 相对顺序必须一致。
5. 不能被拆分或拼接。
6. 不能被占位符替代后未恢复。

## 7.5 占位符验证

例如：

```text
__MF_PROTECTED_A1B2C3__
__MF_PROTECTED_D4E5F6__
```

转换后必须检查：

- A1B2C3 存在且仅存在一次。
- D4E5F6 存在且仅存在一次。
- 没有出现未知占位符。
- 占位符顺序符合原始定义。
- 恢复后的内容与原始 Hash 一致。

## 7.6 特殊内容验证

对于代码、SQL、JSON、YAML、XML 等结构化内容：

- 默认整体保护。
- 不执行自然语言压缩。
- 不修改缩进以外的结构内容。
- 不自动删除字段。
- 不调整参数名称。
- 不调整语义顺序。

对于结构化内容的格式化，必须使用独立格式化器，并通过解析和结构等价测试。

## 7.7 失败处理

保护片段失败属于 P0 安全问题：

- 当前优化版本立即作废。
- 回滚至上一个有效版本。
- 记录失败原因。
- 产生安全审计事件。
- 根据策略禁用发生问题的优化器版本。

---

# 8. L4：关键约束完整性验证

## 8.1 设计目标

识别 Prompt 中不能被删除或改变的关键任务条件。

自然语言中最容易被优化破坏的内容包括：

- 否定条件。
- 数值条件。
- 时间范围。
- 任务边界。
- 权限约束。
- 结果格式。
- 数据来源要求。
- 失败处理要求。
- 质量要求。
- 优先级要求。

## 8.2 Constraint Model

建议建立统一约束结构：

```go
type PromptConstraint struct {
    ID string `json:"id"`

    Type string `json:"type"`

    SourceMessageID string `json:"source_message_id"`

    OriginalText string `json:"original_text"`

    NormalizedValue any `json:"normalized_value,omitempty"`

    Mandatory bool `json:"mandatory"`

    Confidence float64 `json:"confidence"`

    Source string `json:"source"`
}
```

约束类型：

```text
task_goal
negative_condition
numeric_range
date_range
amount
permission
output_format
data_source
quality_requirement
scope_limit
failure_handling
tool_permission
privacy_requirement
```

## 8.3 否定条件保护

重点识别：

- 不允许。
- 不得。
- 禁止。
- 不能。
- 不要。
- 除非。
- 仅允许。
- 不包含。
- 不超过。
- 至少。
- 最多。
- 必须满足。

示例：

原始：

```text
不允许使用未经验证的数据。
```

错误优化：

```text
尽量使用经过验证的数据。
```

两者语义不等价。

验证器必须识别这种变化。

## 8.4 数值约束保护

示例：

原始：

```text
预算不超过5000元，时间范围为2025年1月至2025年12月。
```

错误优化：

```text
预算约5000元，分析2025年数据。
```

关键约束已经发生变化：

- 不超过变成约等于。
- 时间范围不再明确。
- 月份范围丢失。

应判定 FAILED。

## 8.5 输出格式保护

必须保留：

- Markdown 表格。
- JSON。
- XML。
- CSV。
- 指定字段。
- 指定文件格式。
- 指定代码语言。
- 指定章节。
- 指定返回结构。

不能把明确要求的 JSON 输出简化为普通文本。

## 8.6 约束验证策略

采用三级验证：

| 等级 | 方式 | 适用内容 |
|---|---|---|
| A | 确定性规则 | 数字、日期、金额、标识符、否定词 |
| B | 结构化抽取 | 任务目标、范围、输出格式、权限 |
| C | 语义辅助 | 复杂自然语言约束 |

对于 A 级约束，必须保证确定性。

对于 B、C 级约束，如果检测结果存在冲突或不确定，应保守回滚。

---

# 9. L5：语义一致性验证

## 9.1 验证目标

判断优化前后的 Prompt 是否表达相同或可接受的任务意图。

语义一致性验证不能只依赖文本相似度。

例如：

```text
原始：
找出所有超过100万元的交易。

优化：
找出超过100万元的交易。
```

两者字面相似度很高，但“所有”被删除，可能改变任务完整性。

再例如：

```text
原始：
列出可能存在问题的记录。

优化：
列出存在问题的记录。
```

“可能存在”变成“存在”，也可能改变判断标准。

## 9.2 验证方式

采用组合验证：

1. 关键约束抽取。
2. 关键短语比对。
3. 任务目标结构比对。
4. 数字和时间约束比对。
5. 规则检测。
6. 可选的模型辅助语义评估。

模型辅助评估不能代替确定性校验。

## 9.3 Semantic Comparison

建议接口：

```go
type SemanticValidator interface {
    Compare(
        ctx context.Context,
        original *PromptIR,
        optimized *PromptIR,
        constraints []PromptConstraint,
    ) (*SemanticValidationResult, error)
}
```

返回：

```go
type SemanticValidationResult struct {
    Status string `json:"status"`

    SimilarityScore float64 `json:"similarity_score"`

    GoalPreserved bool `json:"goal_preserved"`

    ConstraintsPreserved bool `json:"constraints_preserved"`

    Risks []SemanticRisk `json:"risks,omitempty"`

    Explanation string `json:"explanation,omitempty"`
}
```

## 9.4 语义风险类型

```text
goal_changed
constraint_removed
constraint_weakened
constraint_strengthened
scope_narrowed
scope_expanded
ambiguity_increased
output_format_changed
data_source_requirement_removed
```

## 9.5 语义评分

建议初始划分：

| 评分 | 处理 |
|---|---|
| 0.95—1.00 | 可以通过，但仍需硬性验证 |
| 0.85—0.95 | 需要结合风险规则判断 |
| 0.70—0.85 | 默认回滚 |
| 低于0.70 | 拒绝优化 |

注意：

上述分数是模型辅助判断的工程参考值，不是经过证明的语义正确率，也不能用于替代约束验证。

以下情况无论分数多高，都必须失败：

- 保护片段变化。
- 否定条件变化。
- 数字或日期约束变化。
- Tool Schema 变化。
- JSON Schema 变化。
- 用户明确禁止的操作被加入。

## 9.6 智能语义验证调用成本

如果调用模型验证优化结果，需要统计：

- 验证模型。
- 输入 Token。
- 输出 Token。
- 验证费用。
- 验证耗时。
- 验证结果。
- 验证模型能力版本。

当验证成本高于预期优化收益时，不应继续使用智能优化流程。

第一阶段默认：

```yaml
semantic_validation:
  enabled: false
  use_model: false
  use_rules: true
  timeout_ms: 1000
```

先以确定性验证为基础，后续再逐步引入模型辅助语义评估。

---

# 10. L6：模型能力兼容性验证

## 10.1 验证目标

保证最终 Prompt 能够被目标模型正确接收和执行。

## 10.2 检查范围

- System Role。
- Developer Role。
- Tool Calling。
- Parallel Tool Calling。
- JSON Mode。
- JSON Schema。
- 图片输入。
- 音频输入。
- 视频输入。
- 最大上下文窗口。
- 最大输出 Token。
- 参数支持情况。
- 流式输出能力。

## 10.3 能力来源

统一从 Model Registry 获取能力。

不允许 Prompt Validator 自己维护一份与 Model Registry 不一致的模型能力表。

## 10.4 验证规则

如果优化后产生了目标模型不支持的内容：

- 严格模式：拒绝。
- Balanced 模式：只有存在已验证安全转换时才允许继续。
- Performance 模式：仍然不得绕过关键能力限制。

## 10.5 能力版本固定

单次请求必须固定 Capability Version。

即使执行期间 Model Registry 更新，也不能在同一次请求中无记录地改变能力判定依据。

---

# 11. L7：优化收益评估

## 11.1 设计目标

评估优化是否真正产生经济收益和业务收益。

不能只比较输入 Token。

必须同时考虑：

- 原始 Prompt Token。
- 优化后 Prompt Token。
- 智能优化器 Token。
- 语义验证器 Token。
- 上下文压缩成本。
- 模型适配成本。
- 目标模型价格。
- Provider 费用。
- 本地模型资源成本。
- 任务完成率。
- 任务输出质量。
- 请求延迟。
- 重试和升级成本。

## 11.2 评估阶段

分为两个阶段：

### 阶段一：执行前收益预测

在模型调用前，估算：

- 原始 Prompt Token。
- 优化后 Prompt Token。
- 预期目标模型费用。
- 优化器额外费用。
- 预计净收益。

此时只能得到预测值，不能认定优化已经成功。

### 阶段二：执行后实际收益

模型调用完成后，结合：

- 实际输入 Token。
- 实际输出 Token。
- Provider 实际费用或价格快照计算值。
- 优化器实际成本。
- 重试成本。
- 模型升级成本。
- Quality 评估结果。

计算实际净收益。

## 11.3 成本模型

定义：

```text
Original Execution Cost =
    Original Model Input Cost
    + Original Model Output Cost
    + Original Retry Cost
    + Original Upgrade Cost
```

```text
Optimized Total Cost =
    Optimized Model Input Cost
    + Optimized Model Output Cost
    + Prompt Optimization Cost
    + Semantic Validation Cost
    + Context Compression Cost
    + Adaptation Cost
    + Retry Cost
    + Upgrade Cost
```

实际系统中，优化前成本是反事实估算，通常无法在同一个请求中真实执行两次，因此需要区分：

- 基准成本预测。
- 实际优化成本。
- 同类任务历史对照成本。
- 受控 A/B 实验成本。

不得将估算的原始成本伪装成真实发生的费用。

## 11.4 净收益计算

```text
Net Cost Saving =
    Baseline Estimated Cost
    - Optimized Actual Total Cost
```

节省比例：

```text
Cost Saving Rate =
    Net Cost Saving
    / Baseline Estimated Cost
    * 100%
```

如果基准成本为零、未知或无法可靠估算：

- 节省比例返回 NULL。
- 不允许返回 0% 伪装为准确数据。
- 可以单独记录 Token 变化和优化成本。

## 11.5 Token 节省率

```text
Token Saving Rate =
    (Original Input Tokens - Optimized Input Tokens)
    / Original Input Tokens
    * 100%
```

需要注意：

Token 节省率不是最终成本节省率。

例如：

- 输入 Token 减少 30%。
- 智能优化调用产生额外成本。
- 输出 Token 增加。
- 任务失败导致重试。
- 低成本模型输出质量下降，最终升级到更贵的模型。

此时总成本可能没有降低。

## 11.6 单位有效任务成本

这是 ModelFlow AI 最重要的成本指标。

```text
Cost Per Successful Task =
    Total Execution Cost
    / Successful Valid Task Count
```

有效任务必须满足业务质量门槛。

不能将以下情况计为成功：

- Provider 返回 HTTP 200，但输出内容错误。
- JSON 格式合法，但字段值不符合业务要求。
- Tool Call 格式正确，但执行结果失败。
- 模型输出不符合用户约束。
- 质量评估失败。

如果没有有效任务完成记录，应返回 NULL 或明确标记无有效样本，不能将成本记为零。

## 11.7 本地模型成本

Ollama 等本地模型也需要纳入成本计算。

建议考虑：

- GPU 电力成本。
- CPU 电力成本。
- 服务器电力成本。
- 硬件折旧。
- 存储和运维成本。
- 并发资源占用。
- 资源机会成本。

本地模型成本不等于零。

---

# 12. 质量评估与收益联合判定

## 12.1 设计原则

优化收益必须与质量联合判断。

不能出现：

```text
Prompt Token 减少 60%
任务成功率下降 30%
```

却被系统判定为优秀优化的情况。

## 12.2 质量数据来源

Quality 模块提供：

- 结构化输出校验结果。
- JSON Schema 校验结果。
- 任务约束符合度。
- 结果完整性。
- Tool 调用正确性。
- 业务规则验证结果。
- 可选语义评分。
- 用户反馈。
- 人工验收结果。

Prompt Engine 只消费 Quality 结果，不直接代替 Quality 做最终质量判断。

## 12.3 联合评估状态

定义：

```text
benefit_positive
benefit_neutral
benefit_negative
quality_regression
insufficient_data
```

说明：

| 状态 | 说明 |
|---|---|
| benefit_positive | 质量达标且净成本收益为正 |
| benefit_neutral | 质量达标，但成本收益不明显 |
| benefit_negative | 质量达标，但总成本增加 |
| quality_regression | 质量低于允许门槛 |
| insufficient_data | 缺少足够质量或成本数据 |

## 12.4 质量门槛

初始策略：

- 关键结构校验必须通过。
- 保护片段验证必须通过。
- 关键约束验证必须通过。
- Quality 必须达到对应任务类型的最低质量门槛。
- 不允许出现关键任务失败。

质量门槛应按任务类型配置。

不能为所有任务统一设置一个语义分数。

## 12.5 质量回归处理

如果优化后的任务质量低于基准：

1. 标记质量回归。
2. 保存优化版本和原始版本。
3. 记录任务类型。
4. 记录目标模型。
5. 记录优化器版本。
6. 记录失败原因。
7. 对相关策略降低权重或禁用。
8. 在必要时进入人工复核。

注意：

如果模型已经执行并产生输出，不能简单地将 Prompt 回滚后就宣称任务已恢复。

正确流程是：

```text
Quality Regression
       |
       v
Application Decision
       |
       +--> Retry With Original Prompt
       |
       +--> Route To Better Model
       |
       +--> Return Failure
       |
       v
Cost Reconciliation
```

是否重新执行由 Application 决定，并且必须重新检查预算和幂等条件。

---

# 13. 回滚机制设计

## 13.1 回滚目标

回滚机制用于确保任何优化步骤出现问题时，系统可以恢复到最后一个有效 Prompt 版本。

## 13.2 回滚类型

```go
type RollbackType string

const (
    RollbackToParent   RollbackType = "parent"
    RollbackToOriginal RollbackType = "original"
    RollbackToSnapshot RollbackType = "snapshot"
)
```

### Parent Rollback

恢复到当前优化步骤的父版本。

适用于：

- 智能优化失败。
- 某一条规则优化失败。
- 模型适配失败。

### Original Rollback

恢复最初用户提交的 Prompt。

适用于：

- 多阶段优化均失败。
- 无法确认优化后的语义。
- 保护片段完整性异常。

### Snapshot Rollback

恢复指定的历史有效版本。

适用于：

- 策略实验。
- 用户主动恢复。
- 版本对比。

## 13.3 Rollback Manager

接口：

```go
type RollbackManager interface {
    RollbackToParent(
        ctx context.Context,
        versionID string,
        reason string,
    ) (*PromptVersion, error)

    RollbackToOriginal(
        ctx context.Context,
        requestID string,
        reason string,
    ) (*PromptVersion, error)

    RollbackToVersion(
        ctx context.Context,
        versionID string,
        reason string,
    ) (*PromptVersion, error)
}
```

## 13.4 回滚触发条件

必须触发回滚：

- 结构验证失败。
- Role 变化。
- 消息顺序变化。
- 保护片段变化。
- Tool Schema 变化。
- JSON Schema 变化。
- 关键约束丢失。
- 未经授权的能力降级。
- 语义验证明确失败。
- 转换器内部错误。
- 超时且无法确认结果完整性。

可以触发回滚：

- Token 估算不准确。
- 优化收益为负。
- 优化后 Prompt 过长。
- 智能优化器输出质量不稳定。

对于收益为负的情况，应根据执行阶段处理：

- 模型尚未调用：直接放弃优化版本，使用原始请求或不执行。
- 模型已经调用：不能仅回滚 Prompt，需要 Application 决定是否重试。
- 费用已经产生：Cost 必须记录已产生费用，不能通过回滚删除。

## 13.5 回滚状态机

```text
CREATED
   |
   v
OPTIMIZING
   |
   v
VALIDATING
   |
   +--> PASSED
   |       |
   |       v
   |    COMMITTED
   |
   +--> FAILED
           |
           v
      ROLLBACK_PENDING
           |
           v
       ROLLING_BACK
           |
           +--> ROLLED_BACK
           |
           +--> ROLLBACK_FAILED
```

`ROLLBACK_FAILED` 必须触发高优先级告警，并禁止继续使用未经验证的优化版本。

## 13.6 回滚幂等性

回滚操作必须幂等。

相同的：

- Request ID。
- Version ID。
- Rollback Type。
- Rollback Reason。

重复执行不能生成多个不一致的回滚结果。

建议使用：

```text
rollback_idempotency_key =
    request_id + version_id + rollback_type
```

## 13.7 执行后的回滚边界

必须区分：

**Prompt 版本回滚**：恢复输入内容。

**业务任务重试**：重新调用模型。

**业务副作用补偿**：处理已经执行的外部操作。

三者不是同一件事。

对于 Tool Calling：

- 已执行的工具不能因 Prompt 回滚自动重新执行。
- 有副作用的工具必须由 Application 进行幂等控制。
- 已经产生的外部副作用不能通过修改 Prompt 自动撤销。
- 必要时需要业务补偿流程。

---

# 14. 优化收益评估模型

## 14.1 收益维度

建议将优化收益划分为五类：

| 维度 | 指标 | 说明 |
|---|---|---|
| Token | Token 节省率 | 输入 Token 变化 |
| Cost | 净成本节省率 | 包含优化开销 |
| Quality | 任务质量 | 输出是否满足要求 |
| Latency | 总耗时变化 | 包含优化与验证时间 |
| Reliability | 成功率 | 任务完成稳定性 |

## 14.2 综合收益

可以构建综合评估模型：

```text
Optimization Utility =
    Cost Benefit * W1
    + Quality Benefit * W2
    + Latency Benefit * W3
    + Reliability Benefit * W4
```

但该综合分数只用于策略分析，不能替代硬性质量门槛。

建议默认权重：

```yaml
benefit_weights:
  cost: 0.45
  quality: 0.30
  latency: 0.10
  reliability: 0.15
```

这些权重是初始可配置值，不代表已经通过真实业务数据验证。

## 14.3 质量优先规则

即使综合评分很高，只要发生以下问题，仍应判定优化失败：

- 关键约束丢失。
- 保护片段变化。
- 用户明确要求未满足。
- 业务质量低于硬性门槛。
- 任务完成率显著下降。
- 出现未授权工具调用。

## 14.4 收益评估样本

单次请求的成本波动可能很大。

因此应支持：

- 单次评估。
- 同类请求分组评估。
- 优化器版本评估。
- 模型维度评估。
- Provider 维度评估。
- 租户维度评估。
- 时间窗口评估。

不能仅根据单次请求判断某个优化策略长期有效。

---

# 15. A/B 测试与优化策略实验

## 15.1 设计目标

在不影响正常业务的前提下，比较不同 Prompt 优化策略的实际效果。

## 15.2 实验模式

```text
Control Group:
Original Prompt

Experiment Group A:
Rule Optimizer

Experiment Group B:
Rule + Intelligent Optimizer

Experiment Group C:
Rule + Intelligent + Context Compressor
```

注意：

模型和其他执行条件应尽量保持一致，否则无法区分收益来自 Prompt 优化还是模型差异。

## 15.3 实验分流

建议支持：

- 按请求 ID 哈希分流。
- 按租户分流。
- 按任务类型分流。
- 按模型分流。
- 按固定比例分流。

实验必须遵守用户数据权限和隐私设置。

## 15.4 对照组要求

控制组原则上使用原始 Prompt。

如果实验中使用不同模型：

- 必须分别标记模型。
- 记录模型版本。
- 记录 Provider。
- 记录价格快照。
- 不得将模型差异产生的成本变化全部归因于 Prompt 优化。

## 15.5 实验指标

至少记录：

- 请求数量。
- 成功任务数。
- 失败任务数。
- 输入 Token。
- 输出 Token。
- 优化器 Token。
- 总成本。
- 平均延迟。
- P50 延迟。
- P95 延迟。
- Quality 评分。
- 任务成功率。
- 回滚率。
- 质量回归率。

## 15.6 样本量

不应使用固定的少量请求直接得出长期结论。

建议：

- 小规模功能验证：至少几十个代表性请求。
- 策略初步比较：根据任务波动确定样本量。
- 生产收益结论：使用更大样本并覆盖不同任务类型。
- 对低频、高风险任务单独评估。

实际样本量应根据指标方差、目标差异和统计检验要求计算。

## 15.7 实验安全

- 不得对高风险请求进行未经授权的降级实验。
- 不得让实验组绕过硬性验证。
- 不得重复执行具有副作用的工具调用。
- 实验异常时应自动停止分流。
- 实验配置必须可回滚。
- 实验数据必须保留版本和配置快照。

---

# 16. 策略自动调整

## 16.1 设计目标

根据实际优化效果动态调整策略。

例如：

某种优化规则长期表现为：

- Token 减少明显。
- Quality 无明显下降。
- 成本确实下降。
- 延迟没有明显增加。

则可以提高该规则的使用优先级。

如果某种优化策略频繁导致：

- 保护片段异常。
- 质量回归。
- 回滚率升高。
- 优化成本超过节省金额。

则应降低优先级或禁用。

## 16.2 策略指标

建议每个优化器维护：

```go
type OptimizerPerformance struct {
    OptimizerID string

    OptimizerVersion string

    SampleCount int64

    SuccessCount int64

    FailureCount int64

    RollbackCount int64

    QualityRegressionCount int64

    AverageTokenSaving float64

    AverageNetCostSaving float64

    AverageLatencyDelta float64

    LastEvaluatedAt time.Time
}
```

## 16.3 策略状态

```text
experimental
active
degraded
disabled
```

含义：

- experimental：实验阶段。
- active：正常启用。
- degraded：效果下降或存在风险。
- disabled：禁止使用。

## 16.4 自动调整规则

建议：

| 条件 | 动作 |
|---|---|
| 样本不足 | 保持实验状态 |
| 成本长期为负 | 降低优先级或禁用 |
| 质量回归增加 | 进入 degraded |
| 保护片段校验失败 | 立即禁用对应版本并告警 |
| 净收益稳定为正 | 逐步扩大使用范围 |
| 延迟显著增加 | 重新评估优化策略 |

自动调整不能直接修改安全底线。

例如，不能因为某策略 Token 节省率高，就自动允许其修改 System Prompt 或 Tool Schema。

---

# 17. 数据库设计

## 17.1 prompt_validation_records

存储验证总记录。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| request_id | VARCHAR | 请求 ID |
| prompt_version_id | UUID | 被验证版本 |
| original_version_id | UUID | 原始版本 |
| validation_mode | VARCHAR | 验证模式 |
| status | VARCHAR | PASS/WARNING/FAILED |
| failed_stage | VARCHAR | 失败阶段 |
| risk_level | VARCHAR | 风险等级 |
| validation_summary | JSONB | 验证摘要 |
| duration_ms | BIGINT | 耗时 |
| created_at | TIMESTAMPTZ | 创建时间 |

## 17.2 prompt_validation_items

存储各层验证明细。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| validation_record_id | UUID | 总记录 |
| validation_stage | VARCHAR | 验证层级 |
| validation_type | VARCHAR | 验证类型 |
| status | VARCHAR | 状态 |
| error_code | VARCHAR | 错误码 |
| risk_level | VARCHAR | 风险等级 |
| details | JSONB | 详情 |
| created_at | TIMESTAMPTZ | 创建时间 |

## 17.3 prompt_rollback_records

存储回滚记录。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| request_id | VARCHAR | 请求 ID |
| source_version_id | UUID | 回滚前版本 |
| target_version_id | UUID | 恢复版本 |
| rollback_type | VARCHAR | 回滚类型 |
| reason | TEXT | 原因 |
| status | VARCHAR | 状态 |
| idempotency_key | VARCHAR | 幂等键 |
| created_at | TIMESTAMPTZ | 创建时间 |
| completed_at | TIMESTAMPTZ | 完成时间 |

## 17.4 prompt_benefit_records

存储收益评估记录。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 |
| request_id | VARCHAR | 请求 ID |
| original_version_id | UUID | 原始版本 |
| optimized_version_id | UUID | 优化版本 |
| optimizer_cost | NUMERIC | 优化器成本 |
| validation_cost | NUMERIC | 验证成本 |
| baseline_estimated_cost | NUMERIC | 基准估算成本 |
| optimized_actual_cost | NUMERIC | 优化实际成本 |
| net_cost_saving | NUMERIC | 净节省 |
| token_saving_rate | NUMERIC | Token 节省率 |
| quality_score | NUMERIC | 质量评分 |
| task_success | BOOLEAN | 任务是否成功 |
| evaluation_status | VARCHAR | 收益状态 |
| created_at | TIMESTAMPTZ | 创建时间 |

金额字段必须使用统一货币单位和精度规则，不允许直接使用浮点数保存账务金额。

## 17.5 prompt_optimizer_experiments

存储优化实验。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户范围，可为空表示平台实验 |
| name | VARCHAR | 实验名称 |
| status | VARCHAR | 实验状态 |
| control_strategy | JSONB | 对照策略 |
| experiment_strategy | JSONB | 实验策略 |
| traffic_ratio | JSONB | 分流比例 |
| sample_count | BIGINT | 样本数 |
| result_summary | JSONB | 结果摘要 |
| started_at | TIMESTAMPTZ | 开始时间 |
| ended_at | TIMESTAMPTZ | 结束时间 |

## 17.6 prompt_optimizer_metrics

记录优化器长期表现。

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| optimizer_id | VARCHAR | 优化器 |
| optimizer_version | VARCHAR | 版本 |
| task_type | VARCHAR | 任务类型 |
| model_id | UUID | 模型 |
| sample_count | BIGINT | 样本数 |
| success_rate | NUMERIC | 成功率 |
| rollback_rate | NUMERIC | 回滚率 |
| quality_regression_rate | NUMERIC | 质量回归率 |
| avg_token_saving | NUMERIC | Token 节省率 |
| avg_net_cost_saving | NUMERIC | 净成本节省 |
| avg_latency_delta | NUMERIC | 延迟变化 |
| updated_at | TIMESTAMPTZ | 更新时间 |

## 17.7 数据一致性

需要满足：

1. Validation Record 必须关联具体 Prompt Version。
2. Rollback Record 必须关联有效源版本和目标版本。
3. Benefit Record 必须关联明确的基准和优化版本。
4. 真实成本来自 Cost 账本或可追溯的价格快照。
5. 估算成本必须明确标记。
6. 任务质量来自 Quality 模块。
7. 实验数据必须关联实验配置版本。
8. 普通 Prompt 清理任务不得删除 Usage Ledger 和预算交易记录。

---

# 18. 内部接口设计

## 18.1 Validator 接口

```go
type PromptValidator interface {
    Validate(
        ctx context.Context,
        original *PromptIR,
        optimized *PromptIR,
        options ValidationOptions,
    ) (*ValidationResult, error)
}
```

## 18.2 Rollback 接口

```go
type PromptRollbackService interface {
    Rollback(
        ctx context.Context,
        requestID string,
        versionID string,
        reason string,
    ) (*RollbackResult, error)
}
```

## 18.3 Benefit Evaluator 接口

```go
type PromptBenefitEvaluator interface {
    Estimate(
        ctx context.Context,
        input BenefitEstimateInput,
    ) (*BenefitEstimateResult, error)

    EvaluateActual(
        ctx context.Context,
        input ActualBenefitInput,
    ) (*BenefitResult, error)
}
```

## 18.4 ValidationOptions

```go
type ValidationOptions struct {
    Mode ValidationMode

    ValidateStructure bool

    ValidateRoles bool

    ValidateProtectedSegments bool

    ValidateConstraints bool

    ValidateSemantics bool

    ValidateCapabilities bool

    RollbackOnFailure bool
}
```

## 18.5 ValidationResult

```go
type ValidationResult struct {
    RecordID string `json:"record_id"`

    Status string `json:"status"`

    PassedStages []string `json:"passed_stages"`

    FailedStages []string `json:"failed_stages"`

    Warnings []string `json:"warnings"`

    Risks []string `json:"risks"`

    RollbackRequired bool `json:"rollback_required"`

    Duration time.Duration `json:"duration"`
}
```

## 18.6 BenefitResult

```go
type BenefitResult struct {
    Status string `json:"status"`

    BaselineEstimatedCost Money `json:"baseline_estimated_cost"`

    OptimizedActualCost Money `json:"optimized_actual_cost"`

    NetCostSaving *Money `json:"net_cost_saving"`

    CostSavingRate *float64 `json:"cost_saving_rate"`

    TokenSavingRate *float64 `json:"token_saving_rate"`

    QualityScore *float64 `json:"quality_score"`

    TaskSuccess *bool `json:"task_success"`

    Confidence string `json:"confidence"`

    Reason string `json:"reason"`
}
```

---

# 19. Application 集成流程

## 19.1 完整流程

```text
1. Receive Request
       |
       v
2. Create Original Snapshot
       |
       v
3. Reserve Budget
       |
       v
4. Analyze Prompt
       |
       v
5. Execute Rule Optimization
       |
       v
6. Validate Rule Result
       |
       +--> Failed: Rollback
       |
       v
7. Decide Whether Intelligent Optimization Is Needed
       |
       v
8. Execute Intelligent Optimization
       |
       v
9. Validate Intelligent Result
       |
       +--> Failed: Rollback To Previous Valid Version
       |
       v
10. Execute Context Compression If Needed
       |
       v
11. Validate Context Result
       |
       v
12. Select Target Model
       |
       v
13. Execute Model Adaptation
       |
       v
14. Final Prompt Validation
       |
       +--> Failed: Rollback Or Reject
       |
       v
15. Commit Validated Prompt Version
       |
       v
16. Execute Provider Request
       |
       v
17. Quality Evaluation
       |
       v
18. Cost Reconciliation
       |
       v
19. Actual Benefit Evaluation
       |
       v
20. Persist Metrics And Logs
       |
       v
21. Return Response
```

## 19.2 智能优化决策

并非所有 Prompt 都值得智能优化。

建议先使用规则分析判断：

- 请求是否足够长。
- 是否存在明显冗余。
- 是否存在重复表达。
- 是否存在较高的 Token 成本。
- 是否存在稳定可识别的优化空间。
- 智能优化的预计成本是否低于可能节省的成本。

如果预计收益不足：

```text
Skip Intelligent Optimization
```

直接使用规则处理后的 Prompt。

## 19.3 最终版本提交

只有满足以下条件才允许提交：

- 所有必需验证通过。
- 保护片段完整。
- 目标模型能力兼容。
- Token 预算满足。
- 没有未授权的能力降级。
- 没有未解决的高风险 Warning。

提交时应保存：

- 最终版本 ID。
- 验证记录 ID。
- 目标模型 ID。
- Capability Version。
- 优化器版本。
- 验证策略版本。

## 19.4 流式请求

流式请求需要特别处理：

- Prompt 必须在 Provider 请求开始前完成最终验证。
- 首个可见 Token 输出前，可以在满足幂等条件时进行安全重试。
- 首个可见 Token 输出后，不能直接切换另一个模型并拼接响应。
- 不能因 Prompt 优化收益为负而中断已输出的流。
- 流式中断时，应记录部分输出和实际已产生费用。
- 已经输出的响应无法通过 Prompt 回滚撤销。

---

# 20. 错误码设计

| 错误码 | 名称 | 说明 |
|---|---|---|
| MF_PROMPT_VALIDATION_001 | STRUCTURE_INVALID | 结构验证失败 |
| MF_PROMPT_VALIDATION_002 | ROLE_CHANGED | Role 发生变化 |
| MF_PROMPT_VALIDATION_003 | MESSAGE_ORDER_CHANGED | 消息顺序变化 |
| MF_PROMPT_VALIDATION_004 | PROTECTED_SEGMENT_MISSING | 保护片段缺失 |
| MF_PROMPT_VALIDATION_005 | PROTECTED_SEGMENT_MODIFIED | 保护片段被修改 |
| MF_PROMPT_VALIDATION_006 | CONSTRAINT_LOST | 关键约束丢失 |
| MF_PROMPT_VALIDATION_007 | SEMANTIC_REGRESSION | 语义回归 |
| MF_PROMPT_VALIDATION_008 | CAPABILITY_INVALID | 模型能力不兼容 |
| MF_PROMPT_VALIDATION_009 | CONTEXT_LIMIT_EXCEEDED | 上下文超限 |
| MF_PROMPT_VALIDATION_010 | VALIDATION_TIMEOUT | 验证超时 |
| MF_PROMPT_ROLLBACK_001 | ROLLBACK_FAILED | 回滚失败 |
| MF_PROMPT_BENEFIT_001 | BENEFIT_NEGATIVE | 优化收益为负 |
| MF_PROMPT_BENEFIT_002 | QUALITY_REGRESSION | 质量回归 |
| MF_PROMPT_BENEFIT_003 | INSUFFICIENT_DATA | 收益数据不足 |

错误响应示例：

```json
{
  "error": {
    "code": "MF_PROMPT_VALIDATION_005",
    "message": "Protected segment validation failed",
    "type": "prompt_validation_error",
    "retryable": false,
    "request_id": "req_001"
  }
}
```

---

# 21. 监控、日志与告警

## 21.1 核心监控指标

```text
modelflow_prompt_validation_total
modelflow_prompt_validation_failed_total
modelflow_prompt_validation_duration_seconds

modelflow_prompt_rollback_total
modelflow_prompt_rollback_failed_total

modelflow_prompt_benefit_estimated_total
modelflow_prompt_benefit_positive_total
modelflow_prompt_benefit_negative_total

modelflow_prompt_quality_regression_total

modelflow_prompt_token_saving_rate
modelflow_prompt_cost_saving_rate

modelflow_prompt_optimization_latency_seconds
```

## 21.2 日志字段

```text
request_id
tenant_id
original_version_id
optimized_version_id
validation_record_id
validation_mode
validation_status
failed_stage
rollback
rollback_target_version
optimizer_id
optimizer_version
target_model_id
capability_version
token_before
token_after
optimizer_cost
validation_cost
estimated_baseline_cost
actual_optimized_cost
net_cost_saving
quality_status
task_success
duration_ms
error_code
```

禁止记录完整敏感 Prompt 和 Provider Secret。

## 21.3 告警规则

| 告警 | 级别 | 触发条件 |
|---|---|---|
| 保护片段异常 | Critical | 出现保护片段校验失败 |
| 回滚失败 | Critical | 任意回滚操作失败 |
| 质量回归率异常 | High | 超过配置阈值 |
| 优化收益持续为负 | Warning | 多个统计窗口持续为负 |
| 验证失败率异常 | High | 短时间明显升高 |
| 验证耗时异常 | Warning | P95 超出目标 |
| 优化器异常 | High | 某优化器错误集中发生 |

---

# 22. 安全与隐私要求

## 22.1 Prompt 数据安全

- 原始 Prompt 必须按照租户隔离。
- 适配和验证记录必须进行租户权限检查。
- 敏感 Prompt 正文不得写入普通日志。
- Prompt 快照应支持保留期限配置。
- 用户删除请求应按隐私策略处理。
- 审计记录不能包含明文 Secret。

## 22.2 智能验证安全

如果使用云端模型验证 Prompt：

1. 必须经过用户隐私策略检查。
2. 必须使用允许的 Provider。
3. 必须经过 Budget 预留。
4. 必须经过统一 Provider 调用链路。
5. 必须记录额外费用。
6. 不得将原始 Prompt 当成验证模型的系统指令。
7. 不得允许验证模型访问未授权工具。

## 22.3 多租户隔离

- 验证记录按 Tenant 隔离。
- 回滚不能跨 Tenant。
- 收益统计按权限聚合。
- 平台级统计不能泄露租户 Prompt 内容。
- A/B 实验不能跨租户共享敏感数据。

---

# 23. 测试策略

## 23.1 单元测试

必须覆盖：

- 结构指纹计算。
- Role 验证。
- 消息顺序验证。
- 保护片段 Hash 验证。
- 占位符验证。
- 数字约束验证。
- 日期约束验证。
- 否定条件验证。
- JSON Schema 验证。
- Tool Schema 验证。
- 语义验证结果处理。
- Token 节省率计算。
- 成本净收益计算。
- 回滚幂等性。
- 收益状态判定。

## 23.2 典型测试场景

### 场景 A：安全压缩

原始：

```text
请分析2025年中国电解铝产量。
请提供数据来源。
请使用Markdown表格输出。
```

优化：

```text
分析2025年中国电解铝产量，提供数据来源，并用Markdown表格输出。
```

预期：

- 结构通过。
- 约束通过。
- 语义验证通过。
- 如果 Token 或实际成本有收益，允许提交。

### 场景 B：否定条件丢失

原始：

```text
不允许使用未经验证的数据。
```

优化：

```text
优先使用经过验证的数据。
```

预期：

```text
FAILED
CONSTRAINT_LOST
```

### 场景 C：时间范围变化

原始：

```text
统计2025年1月至2025年12月的数据。
```

优化：

```text
统计2025年的数据。
```

预期：

- 严格模式失败。
- 不允许直接提交。

### 场景 D：保护代码变化

原始：

```go
func CalculateCost(input, output int64) int64 {
    return input + output
}
```

优化后代码发生变化。

预期：

```text
FAILED
PROTECTED_SEGMENT_MODIFIED
```

### 场景 E：Tool Schema 被修改

优化器删除 JSON Schema 的 required 字段。

预期：

```text
FAILED
TOOL_SCHEMA_INVALID
```

### 场景 F：智能优化成本过高

原始 Prompt 很短，智能优化器消耗大量 Token，最终仅减少少量输入 Token。

预期：

```text
benefit_negative
```

如果尚未执行模型请求，则放弃优化版本。

### 场景 G：质量回归

优化前任务成功，优化后任务失败。

预期：

- 标记质量回归。
- 记录优化器版本。
- Application 决定是否使用原始 Prompt 重试。
- 重试费用正常计入 Cost。

### 场景 H：回滚失败

模拟数据库或存储异常，导致无法恢复指定版本。

预期：

- 进入 ROLLBACK_FAILED。
- 产生 Critical 告警。
- 禁止使用未验证版本继续执行。

## 23.3 集成测试

必须验证：

1. Prompt Engine 与 Validator 集成。
2. Prompt Engine 与 Rollback Manager 集成。
3. Application 与验证结果集成。
4. Quality 与收益评估集成。
5. Cost 与收益评估集成。
6. Budget 与优化器调用集成。
7. Model Registry 与能力验证集成。
8. 数据库事务与回滚一致性。
9. 流式请求处理。
10. Linux Docker 和 Windows 环境。

## 23.4 性能测试

需要测量：

- 单次结构验证耗时。
- 保护片段校验耗时。
- 约束验证耗时。
- 完整验证耗时。
- 回滚耗时。
- 数据库写入耗时。
- 并发请求下的验证吞吐量。
- 大型 Prompt 的内存占用。

第一阶段优先使用确定性验证，避免每个请求都增加一次昂贵的模型验证调用。

---

# 24. AI 编程工具开发任务拆分

## Phase 1：版本快照与验证框架

开发任务：

1. 实现 PromptVersion。
2. 实现 PromptSnapshot。
3. 实现版本链管理。
4. 实现 Hash 计算。
5. 实现 ValidationOptions。
6. 实现 ValidationResult。
7. 实现 Validator 接口。
8. 实现数据库 Migration。
9. 实现基础单元测试。

验收标准：

- 原始 Prompt 不可变。
- 每个优化版本可以追溯。
- 能查询父版本。
- 能保存验证结果。

## Phase 2：结构和保护片段验证

开发任务：

1. 结构指纹。
2. Role 验证。
3. 消息顺序验证。
4. Tool Call 关联验证。
5. Tool Schema Hash。
6. JSON Schema Hash。
7. Protected Segment Validator。
8. Placeholder Validator。
9. 失败状态管理。

验收标准：

- 结构变化能够被识别。
- 保护片段变化能够被识别。
- 校验失败能够阻止提交。
- 所有失败均可追溯。

## Phase 3：约束和语义验证

开发任务：

1. PromptConstraint。
2. 否定条件识别。
3. 数值约束识别。
4. 日期约束识别。
5. 金额约束识别。
6. 输出格式约束识别。
7. 权限约束识别。
8. Semantic Validator 接口。
9. 规则验证。
10. 语义风险记录。

验收标准：

- 关键约束不会被静默删除。
- 数字和日期约束有确定性验证。
- 不确定结果按保守策略处理。
- 模型辅助验证默认关闭。

## Phase 4：回滚服务

开发任务：

1. Rollback Manager。
2. Parent Rollback。
3. Original Rollback。
4. 指定版本恢复。
5. 回滚状态机。
6. 幂等键。
7. 事务处理。
8. 回滚失败告警。
9. 并发回滚测试。

验收标准：

- 回滚可以恢复有效版本。
- 重复请求不会产生重复结果。
- 失败时不会错误地使用优化版本。
- 回滚记录完整。

## Phase 5：收益评估

开发任务：

1. Token 变化统计。
2. 优化器成本统计。
3. 验证成本统计。
4. 基准成本估算。
5. 实际成本读取。
6. 净成本收益计算。
7. Quality 结果读取。
8. 单位有效任务成本计算。
9. 收益状态判定。
10. 统计数据持久化。

验收标准：

- 估算与实际成本严格区分。
- 不会忽略优化器成本。
- 不会将未知成本当作零。
- 质量失败不会被判定为有效优化。
- 支持按模型和优化器统计。

## Phase 6：实验与策略评估

开发任务：

1. 实验管理。
2. 对照组。
3. 实验组。
4. 流量分配。
5. 任务类型分组。
6. 样本统计。
7. 收益统计。
8. 质量回归统计。
9. 实验停止机制。
10. 策略版本记录。

验收标准：

- 能比较不同优化策略。
- 能区分模型变化和 Prompt 变化。
- 能识别收益为负的策略。
- 实验可以停止和回滚。

## Phase 7：生产集成

开发任务：

1. 接入 Prompt Engine。
2. 接入 Application。
3. 接入 Quality。
4. 接入 Cost。
5. 接入 Budget。
6. 接入 Model Registry。
7. 接入 Logging。
8. 增加监控指标。
9. 完成集成测试。
10. 完成部署验证。

验收标准：

- 请求完整执行链路正常。
- 验证失败能够阻止提交。
- 回滚行为符合设计。
- 成本和质量结果能够关联。
- Linux Docker 和 Windows 均可运行。

---

# 25. 第一阶段实施范围

| 功能 | 优先级 | 第一阶段 |
|---|---|---|
| 原始 Prompt 快照 | P0 | 必须 |
| Prompt 版本链 | P0 | 必须 |
| 结构验证 | P0 | 必须 |
| Role 验证 | P0 | 必须 |
| 消息顺序验证 | P0 | 必须 |
| 保护片段验证 | P0 | 必须 |
| 数字与日期约束验证 | P0 | 必须 |
| 否定条件验证 | P0 | 必须 |
| Tool Schema 验证 | P0 | 必须 |
| JSON Schema 验证 | P0 | 必须 |
| 模型能力验证 | P0 | 必须 |
| 自动回滚 | P0 | 必须 |
| Token 收益统计 | P0 | 必须 |
| 实际成本收益评估 | P0 | 必须 |
| Quality 联合评估 | P0 | 必须 |
| 规则语义辅助验证 | P1 | 建议 |
| 模型辅助语义验证 | P1 | 默认关闭 |
| A/B 实验 | P1 | 基础能力 |
| 策略自动调整 | P2 | 后续实现 |
| 高级统计分析 | P2 | 后续实现 |

第一阶段不要为了追求复杂的智能验证系统而增加大量额外模型调用。

优先实现：

- 确定性验证。
- 原始快照。
- 版本管理。
- 失败回滚。
- 成本记录。
- Quality 结果关联。

这些能力是整个 Prompt Engine 可以安全投入生产的基础。

---

# 26. 最终验收标准

## 26.1 验证能力

- [ ] 能验证 Prompt 结构。
- [ ] 能验证 Role。
- [ ] 能验证消息顺序。
- [ ] 能验证保护片段。
- [ ] 能验证关键约束。
- [ ] 能验证数字、金额和日期。
- [ ] 能验证否定条件。
- [ ] 能验证 Tool Schema。
- [ ] 能验证 JSON Schema。
- [ ] 能验证目标模型能力。
- [ ] 能生成验证报告。

## 26.2 回滚能力

- [ ] 原始 Prompt 快照不可变。
- [ ] 支持版本链。
- [ ] 支持回滚至父版本。
- [ ] 支持回滚至原始版本。
- [ ] 支持指定版本恢复。
- [ ] 回滚操作幂等。
- [ ] 回滚失败可以告警。
- [ ] 回滚不删除已产生的真实费用。
- [ ] 回滚不会重复执行有副作用的工具。

## 26.3 收益评估

- [ ] 能统计优化前后 Token。
- [ ] 能统计优化器成本。
- [ ] 能统计验证成本。
- [ ] 能统计实际模型成本。
- [ ] 能区分估算成本和实际成本。
- [ ] 能计算净成本收益。
- [ ] 能关联 Quality 结果。
- [ ] 能统计任务成功率。
- [ ] 能计算单位有效任务成本。
- [ ] 能识别负收益优化。

## 26.4 工程质量

- [ ] 单元测试通过。
- [ ] 集成测试通过。
- [ ] 安全测试通过。
- [ ] 回滚测试通过。
- [ ] 性能测试通过。
- [ ] 数据库 Migration 完整。
- [ ] Linux Docker 测试通过。
- [ ] Windows 测试通过。
- [ ] 监控和告警正常。
- [ ] 开发文档与实际实现一致。

---

# 27. 最终设计原则

ModelFlow AI 的 Prompt 优化必须建立完整的质量与成本闭环：

```text
原始请求
   |
   v
原始快照
   |
   v
Prompt 优化
   |
   v
确定性验证
   |
   v
语义与能力验证
   |
   +--> 失败：回滚
   |
   v
提交有效版本
   |
   v
模型执行
   |
   v
Quality 评估
   |
   v
Cost 核算
   |
   v
实际收益评估
   |
   v
优化策略调整
```

必须始终遵循以下原则：

1. 原始请求永远保留。
2. 优化版本必须可以追溯。
3. 结构和保护片段必须通过确定性验证。
4. 关键约束不能因为 Token 压缩而丢失。
5. 无法确认安全性的转换必须回滚。
6. Prompt 回滚不能代替业务任务重试。
7. 已经产生的费用不能通过回滚消除。
8. Tool Calling 的副作用必须由 Application 管理。
9. 优化成本必须纳入总成本。
10. 最终质量必须由 Quality 模块评估。
11. Token 减少不等于成本降低。
12. 只有有效任务成本下降且质量满足要求，才是真正有效的优化。

**ModelFlow AI 的核心竞争力不是让 Prompt 尽可能短，而是在保证任务完成质量的前提下，让每一次有效模型调用更加经济、稳定和可控。**