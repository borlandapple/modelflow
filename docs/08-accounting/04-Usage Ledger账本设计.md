# MF-08-003 Usage Ledger、成本账本与预算结算一致性设计说明书

**文档编号：** MF-08-003  
**文档名称：** Usage Ledger、成本账本与预算结算一致性设计说明书  
**版本：** V1.0  
**所属模块：** 08-accounting / Usage & Cost & Budget  
**适用产品：** ModelFlow AI  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL + Docker Compose  
**部署环境：** Linux Docker / Windows  
**文档状态：** 开发实施基线

---

# 1. 文档目的

本文档定义 ModelFlow AI 中 Usage Ledger、Cost Ledger 和 Budget 之间的一致性设计，指导开发人员实现可靠的用量记录、费用核算、预算预留、预算提交和异常恢复机制。

ModelFlow AI 的一次逻辑请求可能产生多次实际调用：

- Prompt 优化调用。
- 上下文压缩调用。
- 首次模型生成。
- Provider 故障转移。
- 请求重试。
- Quality Judge 评估。
- 质量升级调用。
- Embedding 或 Rerank 调用。
- 本地模型资源消耗。

每一次实际调用都可能产生费用。

如果这些费用没有统一记录和可靠结算，就可能出现：

1. Provider 已经完成请求，但服务进程崩溃，Usage 没有入库。
2. Provider 重复发送 Usage 事件，导致重复统计。
3. Cost Worker 重复执行，导致费用重复入账。
4. Budget 提交成功，但 Cost Ledger 没有提交。
5. Cost Ledger 提交成功，但 Budget 没有扣减。
6. 预算预留成功，但请求没有真正执行，预留金额一直占用。
7. 流式请求中断，Usage 不完整，却被记为零费用。
8. 多个并发请求同时使用同一预算，造成预算超支。
9. 质量升级产生的额外费用没有归入原始逻辑任务。
10. 服务重启后无法判断哪些费用已经处理、哪些还需要补偿。

本文档建立统一机制，确保：

- Usage 事件不丢失。
- Usage 事件不重复生效。
- Cost Ledger 不重复入账。
- Budget 不重复结算。
- 未知费用不会被错误记为零。
- 每次模型 Attempt 都有独立的计量和费用记录。
- 一次逻辑任务的全部费用可以追溯和汇总。
- 服务故障后可以恢复未完成的结算。
- 多模块之间不依赖不可靠的内存状态。

# 2. 总体设计原则

## 2.1 三类核心数据

系统采用三类独立事实记录。

| 数据对象 | 核心职责 | 记录内容 |
|---|---|---|
| Usage Ledger | 记录实际用量 | Token、模态用量、来源、精度 |
| Cost Ledger | 记录费用事实 | 费用项目、价格依据、金额 |
| Budget Ledger | 记录预算变化 | 预留、提交、释放、调整 |

三者不能相互替代。

Usage Ledger 记录使用量，不直接记录预算扣减。

Cost Ledger 记录费用，不负责预算额度控制。

Budget Ledger 记录预算资金变化，不负责判断模型实际使用了多少 Token。

## 2.2 一致性原则

必须遵守：

1. 原始 Usage 事件不可变。
2. Usage 归一化结果可追溯到原始事件。
3. 同一 Usage 事件只能被有效处理一次。
4. 每个 Attempt 必须有独立 Usage 记录或明确的缺失状态。
5. 每笔实际费用必须关联 Usage 和 Price Snapshot，特殊调整费用除外。
6. 每笔预算变化必须生成独立 Budget Ledger 事件。
7. 账本提交必须具备幂等键。
8. 账本采用追加式记录，不直接覆盖历史。
9. 未知金额与零金额必须区分。
10. 跨模块状态最终一致，不依赖跨模块数据库事务。
11. 所有关键状态变化必须能够恢复。
12. 所有补偿操作必须幂等。
13. 所有金额使用 Decimal。
14. 所有结算必须关联 Tenant、Request 和 Attempt。
15. 所有实际费用必须纳入逻辑任务成本。

## 2.3 一致性目标

本系统不要求所有模块在同一瞬间完成状态更新，而要求：

- 已发生的业务事实不能丢失。
- 重复处理不能产生重复财务效果。
- 暂时不一致能够被发现。
- 暂时不一致能够自动恢复。
- 无法自动恢复时能够进入人工处理。
- 最终可以通过对账证明账本一致。

采用：

**本地数据库事务 + Transactional Outbox + 幂等消费者 + Saga 补偿 + 定期对账。**

# 3. 总体架构

## 3.1 模块关系

```text
                   Application
                        |
                        v
                  Budget Service
                        |
                  Budget Reserve
                        |
                        v
                    Provider
                        |
                        v
                  Usage Metering
                        |
                        v
                   Usage Ledger
                        |
                 Usage Outbox Event
                        |
                        v
                   Cost Worker
                        |
                        v
                  Cost Calculator
                        |
                        v
                   Cost Ledger
                        |
                 Cost Outbox Event
                        |
                        v
                  Budget Settlement
                        |
                        v
                   Budget Ledger
                        |
                        v
                Request Cost Summary
```

## 3.2 模块职责

### Usage Metering

负责：

- 接收 Provider 返回的 Usage。
- 解析 Provider Usage。
- 归一化字段。
- 标记计量来源。
- 标记精度。
- 区分零值和缺失值。
- 生成 Usage Record。

不负责：

- 价格查询。
- 费用计算。
- 预算扣减。

### Usage Ledger

负责：

- 持久化 Usage 事实。
- 记录原始 Usage。
- 保存归一化 Usage。
- 处理重复事件。
- 管理 Usage 状态。
- 发布 Usage 已确认事件。

### Cost Accounting

负责：

- 获取 Price Snapshot。
- 根据 Usage 计算费用。
- 生成 Cost Calculation。
- 生成 Cost Ledger。
- 管理费用调整。
- 汇总任务成本。

### Budget

负责：

- 查询预算余额。
- 预留预算。
- 提交实际费用。
- 释放剩余预留。
- 管理超支。
- 管理预算交易账本。

### Application

负责：

- 编排整个请求流程。
- 控制预留预算时机。
- 控制请求完成后的结算时机。
- 管理失败恢复和请求状态。
- 处理流式取消。
- 协调重试、故障转移和质量升级。

### Worker

负责：

- 异步处理 Usage。
- 计算费用。
- 提交 Cost Ledger。
- 触发 Budget Settlement。
- 恢复超时预留。
- 执行对账。
- 处理死信事件。

# 4. 核心业务对象

## 4.1 Tenant

租户是预算和账本隔离的基本边界。

所有 Usage、Cost 和 Budget 记录必须关联 Tenant。

对于系统内部任务，可以使用明确的系统租户标识，不允许使用空 Tenant 绕过隔离。

## 4.2 Request

Request 表示一次逻辑 API 请求。

例如：

用户向 ModelFlow AI 发送一次聊天请求。

Request 可能包含多个 Attempt。

## 4.3 Task

Task 表示业务执行任务。

在简单同步调用中，Request 和 Task 可以是一对一关系。

在复杂工作流中，一个 Task 可能包含多个 Request。

## 4.4 Attempt

Attempt 表示一次真实的模型执行尝试。

例如：

```text
Request R001
  |
  +-- Attempt A001: DeepSeek
  |
  +-- Attempt A002: OpenAI
  |
  +-- Attempt A003: OpenAI Judge
```

每次实际 Provider 调用必须创建独立 Attempt。

Prompt 优化、Judge、重试和质量升级都不能共用一个 Attempt。

## 4.5 Usage Record

Usage Record 表示某个 Attempt 的实际用量归一化结果。

## 4.6 Cost Record

Cost Record 表示某个 Attempt 的费用计算结果。

## 4.7 Budget Reservation

Budget Reservation 表示某个请求或 Attempt 对预算额度的预留。

## 4.8 Ledger Event

Ledger Event 表示一次不可变的账本变化事件。

包括：

- Usage Recorded。
- Cost Committed。
- Budget Reserved。
- Budget Committed。
- Budget Released。
- Budget Adjusted。

# 5. 统一结算生命周期

## 5.1 完整流程

```text
1. 收到用户请求
       |
       v
2. 创建 Request
       |
       v
3. Router 选择模型
       |
       v
4. 创建 Attempt
       |
       v
5. 生成 Price Snapshot
       |
       v
6. Budget 原子预留
       |
       v
7. Provider 执行请求
       |
       v
8. 接收 Provider Response
       |
       v
9. Usage Metering 生成 Usage
       |
       v
10. Usage Ledger 持久化
       |
       v
11. Cost Worker 计算费用
       |
       v
12. Cost Ledger 提交
       |
       v
13. Budget 提交实际费用
       |
       v
14. 释放未使用预算
       |
       v
15. Request Cost Summary 更新
       |
       v
16. 结算完成
```

## 5.2 必须先持久化事实，再异步处理

Provider 返回结果后，系统必须尽快将 Usage 和相关调用结果持久化。

不能采用：

```text
Provider 返回
    |
    v
直接在内存中计算费用
    |
    v
直接更新预算
```

原因：

- 进程可能崩溃。
- 网络可能中断。
- Worker 可能重启。
- 数据库事务可能失败。
- 结算可能重复触发。

正确方式：

```text
Provider 返回
    |
    v
持久化 Attempt 结果和 Usage
    |
    v
提交数据库事务
    |
    v
Outbox 发布事件
    |
    v
Worker 异步计算和结算
```

## 5.3 用户响应与费用结算的关系

费用结算不应成为普通非流式响应返回的唯一前置条件。

建议：

- Provider 执行成功后，先可靠持久化结果和 Usage。
- Cost 和 Budget 结算可以异步完成。
- 用户响应可以在业务要求允许时先返回。
- Request 状态标记为 `settlement_pending`。
- 后续 Worker 完成结算后更新为 `completed`。

但必须确保 Usage 已经可靠写入数据库。

如果 Usage 还没有持久化成功，系统不能假装结算任务已经可靠创建。

对于无法可靠持久化 Usage 的情况，应按异常策略处理，并记录可能发生的未知费用。

# 6. Usage Ledger 详细设计

## 6.1 Usage Ledger 定位

Usage Ledger 是模型调用用量的事实账本。

所有 Usage 数据必须可以追溯到：

- Provider。
- Model。
- Request。
- Attempt。
- Provider 原始响应。
- Usage 归一化规则版本。

## 6.2 Usage 来源

统一支持：

```go
type UsageSource string

const (
    UsageSourceProviderReported UsageSource = "provider_reported"
    UsageSourceModelTokenizer   UsageSource = "tokenizer_estimated"
    UsageSourceHeuristic        UsageSource = "heuristic_estimated"
    UsageSourceManual           UsageSource = "manual"
    UsageSourceUnknown          UsageSource = "unknown"
)
```

精度独立于来源：

```go
type UsageAccuracy string

const (
    UsageAccuracyReported  UsageAccuracy = "reported"
    UsageAccuracyModel     UsageAccuracy = "model_tokenizer_estimated"
    UsageAccuracyHeuristic UsageAccuracy = "heuristic_estimated"
    UsageAccuracyUnknown   UsageAccuracy = "unknown"
)
```

不能因为来源是 Provider，就认为其计量绝对无误。

必须保留 Provider 原始字段和归一化结果。

## 6.3 Usage 状态

```go
type UsageStatus string

const (
    UsageStatusPending     UsageStatus = "pending"
    UsageStatusRecorded    UsageStatus = "recorded"
    UsageStatusIncomplete  UsageStatus = "incomplete"
    UsageStatusEstimated   UsageStatus = "estimated"
    UsageStatusUnknown     UsageStatus = "unknown"
    UsageStatusReconciled  UsageStatus = "reconciled"
    UsageStatusAdjusted    UsageStatus = "adjusted"
)
```

状态说明：

| 状态 | 说明 |
|---|---|
| pending | 等待 Usage |
| recorded | 已记录完整用量 |
| incomplete | 部分用量已知 |
| estimated | 只有估算数据 |
| unknown | 无法获得有效用量 |
| reconciled | 已完成用量核对 |
| adjusted | 存在修正事件 |

## 6.4 Usage Record 结构

```go
type UsageRecord struct {
    ID string

    TenantID string
    RequestID string
    AttemptID string

    ProviderID string
    ModelID string

    UsagePurpose string

    InputTokens int64
    OutputTokens int64
    TotalTokens int64

    CachedInputTokens int64
    CacheCreationTokens int64
    ReasoningTokens int64

    UsageSource UsageSource
    Accuracy UsageAccuracy
    Status UsageStatus

    ProviderRawUsage json.RawMessage

    TokenizerName string
    TokenizerVersion string

    NormalizationVersion string

    IsComplete bool

    MeasuredAt time.Time
    RecordedAt time.Time
}
```

实际实现中应使用 nullable 字段或明确的字段存在性标记，区分：

- 真实为零。
- 字段缺失。
- 字段不适用。

例如 `input_tokens=0` 不一定表示真实零输入。

## 6.5 多模态 Usage

多模态 Usage 独立保存。

```go
type UsageComponent struct {
    ID string

    UsageRecordID string

    Modality string
    Component string

    Quantity decimal.Decimal
    UnitType string

    Source UsageSource
    Accuracy UsageAccuracy

    IncludedInTokenTotal bool

    Metadata map[string]any
}
```

例如：

- audio_input_seconds。
- audio_output_seconds。
- image_count。
- image_tokens。
- video_frames。
- video_seconds。

不同计量单位不能直接相加。

## 6.6 Usage 原始数据保存

必须保留 Provider 返回的原始 Usage JSON。

但要注意：

- 只保存必要字段。
- 不保存 API Key。
- 不保存无关敏感 Header。
- 不默认保存完整 Prompt。
- 对原始数据设置大小限制。
- 对敏感字段执行脱敏。

原始 Usage 的保存策略必须与业务数据保留规范一致。

## 6.7 Usage 事件幂等

每个 Usage 事件必须具备稳定的幂等标识。

推荐：

```text
tenant_id + attempt_id + usage_revision
```

对于同一个 Attempt：

- 首次完整 Usage：revision 1。
- Provider 后续补充 Usage：revision 2。
- 对账修正：revision 3。

不能简单地对重复到达的 Usage 做累加。

如果 Provider 返回同一份 Usage 两次，第二次应被识别为重复事件。

## 6.8 Usage 不可变原则

已经记录的 Usage 事实不能直接覆盖。

如果原始 Usage 有误：

1. 保留原始记录。
2. 创建新的 Usage Adjustment Event。
3. 关联原始 Usage。
4. 记录调整原因。
5. 重新计算差异费用。
6. 生成 Cost Adjustment。
7. 触发 Budget 差额结算。

# 7. Cost Ledger 详细设计

## 7.1 Cost Ledger 定位

Cost Ledger 是 ModelFlow AI 的费用事实账本。

每笔成本必须能够追溯：

```text
Cost Ledger
    |
    +-- Request ID
    |
    +-- Attempt ID
    |
    +-- Usage Record ID
    |
    +-- Price Snapshot ID
    |
    +-- Calculation Version
    |
    +-- Cost Items
```

## 7.2 Cost Ledger 结构

```go
type CostLedger struct {
    ID string

    TenantID string

    RequestID string
    AttemptID string

    UsageRecordID string
    PriceSnapshotID string

    CostType string

    Amount decimal.Decimal
    Currency string

    AmountKnown bool
    Completeness string
    Precision string

    CalculationID string
    CalculationVersion string

    IdempotencyKey string

    Status string

    OccurredAt time.Time
    CreatedAt time.Time
}
```

## 7.3 费用明细

每笔账本必须允许存在多条费用明细：

```go
type CostLedgerItem struct {
    ID string
    LedgerID string

    Component string

    Quantity decimal.Decimal
    UnitType string

    UnitPrice decimal.Decimal
    UnitQuantity decimal.Decimal

    Amount decimal.Decimal
    Currency string

    Metadata map[string]any
}
```

例如：

```text
Attempt A001
  |
  +-- input_tokens       0.20 USD
  |
  +-- cached_tokens      0.01 USD
  |
  +-- output_tokens      0.16 USD
  |
  +-- request            0.001 USD
  |
  +-- total              0.371 USD
```

以上仅为费用结构示例。

## 7.4 Cost Ledger 幂等

幂等键建议：

```text
cost:{tenant_id}:{attempt_id}:{cost_type}:{revision}
```

如果一个 Attempt 有多种成本类型，应使用不同的 Cost Type。

如果同一费用类型允许多个分项，应将分项作为 Ledger Item，不应通过重复创建同类型 Ledger 来绕过幂等约束。

## 7.5 账本不可变

Cost Ledger 一旦提交，不允许：

- 修改原始金额。
- 修改价格版本。
- 删除费用明细。
- 更改原始 Usage ID。
- 直接覆盖币种。

发生差异时创建 Adjustment Event。

## 7.6 Cost 状态

```go
type CostLedgerStatus string

const (
    CostPending     CostLedgerStatus = "pending"
    CostCalculated  CostLedgerStatus = "calculated"
    CostCommitted   CostLedgerStatus = "committed"
    CostIncomplete  CostLedgerStatus = "incomplete"
    CostUnknown     CostLedgerStatus = "unknown"
    CostAdjusted    CostLedgerStatus = "adjusted"
    CostReconciled  CostLedgerStatus = "reconciled"
)
```

## 7.7 部分费用

如果输入 Token 和输出 Token 已知，但音频费用未知：

- 已知项目可以保存。
- Cost Completeness 标记为 incomplete。
- 已知金额可以用于内部展示。
- 不能把已知金额称为完整总费用。
- Budget 必须根据未知费用策略继续保留风险额度，或标记为待核对。

不能因为一个项目未知就删除所有已经确认的费用明细。

# 8. Budget Ledger 详细设计

## 8.1 Budget Ledger 定位

Budget Ledger 是预算资金变化的不可变记录。

预算不是一个简单的余额字段。

预算至少要维护：

- 总额度。
- 已使用金额。
- 已预留金额。
- 可用余额。
- 待核对金额。
- 超支金额。

## 8.2 预算余额公式

\[
Available = Limit - Committed - Reserved
\]

其中：

- Limit：预算总额度。
- Committed：已经确认使用的金额。
- Reserved：已经预留但尚未最终结算的金额。

如果启用待核对费用额度，应在业务策略中明确是否从 Available 中额外扣减，不能在不同查询中采用不同口径。

## 8.3 Budget Ledger 类型

```go
type BudgetLedgerType string

const (
    BudgetReserve  BudgetLedgerType = "reserve"
    BudgetCommit   BudgetLedgerType = "commit"
    BudgetRelease  BudgetLedgerType = "release"
    BudgetAdjust   BudgetLedgerType = "adjust"
    BudgetRefund   BudgetLedgerType = "refund"
    BudgetExpire   BudgetLedgerType = "expire"
)
```

## 8.4 预算交易记录

```go
type BudgetLedger struct {
    ID string

    TenantID string
    BudgetID string

    RequestID string
    AttemptID string

    ReservationID string

    Type BudgetLedgerType

    Amount decimal.Decimal
    Currency string

    IdempotencyKey string

    RelatedLedgerID string

    Status string

    CreatedAt time.Time
}
```

金额正负规则必须统一。

建议：

- Reserve：增加 Reserved，不减少 Committed。
- Commit：增加 Committed，同时减少对应 Reserved。
- Release：减少 Reserved。
- Adjust：根据正负金额调整 Committed。
- Refund：减少 Committed，必须关联原始 Commit。

数据库中可以统一保存正数金额，通过交易类型表达方向，避免不同业务代码对正负号理解不一致。

## 8.5 预算预留

请求执行前：

1. 估算最大可能成本。
2. 检查可用预算。
3. 原子创建 Reservation。
4. 增加 Reserved。
5. 创建 Budget Ledger Reserve 事件。

预留操作必须在同一 PostgreSQL 事务中完成。

## 8.6 预算提交

请求结束后：

1. 获取实际成本。
2. 查询对应 Reservation。
3. 计算实际应提交金额。
4. 原子减少 Reserved。
5. 原子增加 Committed。
6. 创建 Budget Ledger Commit 事件。
7. 保存结算状态。

## 8.7 预算释放

如果实际费用小于预留：

```text
Reserved Amount = 1.00 USD
Actual Cost = 0.30 USD

Commit = 0.30 USD
Release = 0.70 USD
```

Commit 和 Release 应在同一事务中完成，避免出现预留额度被释放但实际费用尚未提交的中间状态。

## 8.8 预算超支

如果实际成本超过预留：

```text
Reserved Amount = 1.00 USD
Actual Cost = 1.30 USD
```

必须真实记录 1.30 USD 的费用。

预算系统应：

- 提交原预留的 1.00 USD。
- 记录额外 0.30 USD 的超支或追加预算交易。
- 更新超支状态。
- 触发预算告警。
- 按预算策略限制后续请求。

不能为了维持预算不超支而篡改实际成本。

# 9. Reservation 设计

## 9.1 Reservation 对象

```go
type BudgetReservation struct {
    ID string

    TenantID string
    BudgetID string

    RequestID string
    AttemptID string

    ReservedAmount decimal.Decimal
    CommittedAmount decimal.Decimal
    ReleasedAmount decimal.Decimal

    Currency string

    Status string

    ExpiresAt time.Time

    IdempotencyKey string

    CreatedAt time.Time
    UpdatedAt time.Time
}
```

## 9.2 Reservation 状态机

```text
created
   |
   v
reserved
   |
   +----------+
   |          |
   v          v
committed   released
   |
   v
partially_released
   |
   v
closed
```

实际实现可以采用：

- `reserved`
- `partially_settled`
- `settled`
- `released`
- `expired`
- `overdue`
- `reconciliation_required`

## 9.3 预留超时

Reservation 必须设置过期时间。

例如：

- 普通同步请求：根据请求最大执行时间配置。
- 长时间流式请求：根据最大流式持续时间配置。
- 异步任务：根据任务执行期限配置。

超时不能直接认为没有费用。

Worker 应先检查：

1. Attempt 是否仍在运行。
2. Provider 是否可能仍在处理。
3. 是否存在已记录的 Usage。
4. 是否存在 Cost Ledger。
5. 是否存在未完成的结算任务。

只有确认业务状态后才能释放或转为待核对状态。

# 10. 三账本状态机

## 10.1 Usage 状态机

```text
pending
   |
   +----------+
   |          |
   v          v
recorded   unknown
   |
   +----------+
   |          |
   v          v
processed  incomplete
   |          |
   v          v
reconciled reconciled
```

其中：

- recorded 表示用量已经持久化。
- processed 表示已经完成后续 Cost 处理。
- incomplete 表示用量部分已知。
- unknown 表示无法确定有效用量。
- reconciled 表示后续完成核对。

## 10.2 Cost 状态机

```text
pending
   |
   v
calculated
   |
   +----------------+
   |                |
   v                v
committed        incomplete
   |                |
   v                v
reconciled       adjusted
```

未知费用不能直接进入 committed 的完整费用状态。

可以存在已知金额账本和独立未知费用状态，但任务总成本必须明确显示不完整。

## 10.3 Budget 状态机

```text
reserved
   |
   +-------------------+
   |                   |
   v                   v
settlement_pending   expired
   |
   +-----------------------+
   |                       |
   v                       v
settled              reconciliation_required
```

预算状态必须与 Budget Ledger 交易记录一致。

不能仅根据 Reservation 状态字段推导所有历史资金变化。

## 10.4 三账本关联状态

建议 Request Settlement 状态：

```go
type SettlementStatus string

const (
    SettlementNotStarted SettlementStatus = "not_started"
    SettlementPending    SettlementStatus = "pending"
    SettlementProcessing SettlementStatus = "processing"
    SettlementPartial    SettlementStatus = "partial"
    SettlementCompleted  SettlementStatus = "completed"
    SettlementUnknown    SettlementStatus = "unknown"
    SettlementFailed     SettlementStatus = "failed"
    SettlementManual     SettlementStatus = "manual_review"
)
```

Request 的结算状态是汇总状态，不能替代三类账本各自的事实状态。

# 11. PostgreSQL 事务一致性设计

## 11.1 不使用跨模块分布式事务

第一阶段建议所有账本使用同一个 PostgreSQL 实例。

但仍然按照模块边界分别管理事务。

不使用：

- 跨服务数据库事务。
- 依赖内存锁的资金控制。
- 不可靠的 Redis 计数作为唯一预算余额。
- Provider 请求与数据库事务保持长时间锁定。

Provider 网络请求期间不得持有数据库事务和行锁。

## 11.2 原子预留预算

预算预留必须通过数据库原子操作完成。

示例：

```sql
BEGIN;

SELECT id, budget_limit, committed_amount, reserved_amount
FROM budgets
WHERE id = $1
  AND tenant_id = $2
FOR UPDATE;

-- 应用层计算：
-- available = budget_limit - committed_amount - reserved_amount

-- 检查 available >= requested_amount

UPDATE budgets
SET reserved_amount = reserved_amount + $3,
    updated_at = NOW()
WHERE id = $1
  AND tenant_id = $2;

INSERT INTO budget_reservations (
    id,
    tenant_id,
    budget_id,
    request_id,
    attempt_id,
    reserved_amount,
    currency,
    status,
    idempotency_key,
    created_at
)
VALUES (
    $4,
    $2,
    $1,
    $5,
    $6,
    $3,
    $7,
    'reserved',
    $8,
    NOW()
);

INSERT INTO budget_ledger (
    id,
    tenant_id,
    budget_id,
    request_id,
    attempt_id,
    reservation_id,
    type,
    amount,
    currency,
    idempotency_key,
    created_at
)
VALUES (
    $9,
    $2,
    $1,
    $5,
    $6,
    $4,
    'reserve',
    $3,
    $7,
    $10,
    NOW()
);

COMMIT;
```

正式实现必须增加：

- 幂等键唯一约束。
- 币种一致性检查。
- 预算状态检查。
- 金额大于零检查。
- Reservation 与 Attempt 关联检查。
- 并发冲突处理。

## 11.3 原子提交预算

Commit 和 Release 必须在同一事务中完成。

伪代码：

```go
func SettleReservation(
    ctx context.Context,
    reservationID string,
    actualCost decimal.Decimal,
    idempotencyKey string,
) error {
    return db.Transaction(ctx, func(tx Tx) error {
        reservation, err := lockReservation(tx, reservationID)
        if err != nil {
            return err
        }

        if reservation.IsSettled() {
            return verifyExistingSettlement(
                tx,
                reservation,
                actualCost,
                idempotencyKey,
            )
        }

        if actualCost.LessThan(decimal.Zero) {
            return ErrInvalidAmount
        }

        reserved := reservation.RemainingReservedAmount()

        commitFromReservation := decimal.Min(actualCost, reserved)
        extra := actualCost.Sub(commitFromReservation)
        release := reserved.Sub(commitFromReservation)

        if err := commitBudgetAmount(
            tx,
            reservation,
            commitFromReservation,
        ); err != nil {
            return err
        }

        if extra.GreaterThan(decimal.Zero) {
            if err := recordBudgetOverage(
                tx,
                reservation,
                extra,
            ); err != nil {
                return err
            }
        }

        if release.GreaterThan(decimal.Zero) {
            if err := releaseBudgetAmount(
                tx,
                reservation,
                release,
            ); err != nil {
                return err
            }
        }

        return markReservationSettled(tx, reservation)
    })
}
```

注意：

实际预算策略可能要求超支前先追加额度授权。

无论采用哪种策略，已经发生的实际费用必须完整记录，不能静默截断。

## 11.4 并发预算控制

建议采用：

- PostgreSQL 行锁。
- 预算余额原子更新。
- Reservation 幂等键。
- 交易唯一约束。
- 事务隔离级别和锁顺序规范。

不要依赖：

```go
if available >= requested {
    available -= requested
}
```

这种纯内存逻辑来保证预算安全。

多个 Go 实例并发时，内存状态不能保证一致。

## 11.5 锁顺序

为降低死锁风险，涉及多行锁时统一：

1. Tenant。
2. Budget。
3. Reservation。
4. Cost Ledger。
5. Budget Ledger。

具体锁顺序应在实现中统一封装。

尽量减少事务锁定范围。

# 12. Transactional Outbox 设计

## 12.1 为什么需要 Outbox

错误实现：

```text
1. Usage 写入数据库
2. 提交数据库事务
3. 发布消息到队列
```

如果第 2 步成功，但第 3 步失败：

Usage 已经入库，但 Worker 不知道需要处理。

反过来：

```text
1. 先发布消息
2. 数据库提交失败
```

Worker 可能收到一条没有对应事实数据的事件。

Transactional Outbox 用于解决这个问题。

## 12.2 Outbox 规则

在同一个数据库事务中：

- 写入 Usage Record。
- 写入 Usage Event。
- 写入 Outbox Event。

三者同时成功或同时失败。

## 12.3 Outbox 表结构

```sql
CREATE TABLE transactional_outbox (
    id UUID PRIMARY KEY,

    tenant_id UUID NOT NULL,

    aggregate_type VARCHAR(64) NOT NULL,
    aggregate_id UUID NOT NULL,

    event_type VARCHAR(128) NOT NULL,
    event_version INTEGER NOT NULL DEFAULT 1,

    event_key VARCHAR(255) NOT NULL,

    payload JSONB NOT NULL,

    status VARCHAR(32) NOT NULL DEFAULT 'pending',

    retry_count INTEGER NOT NULL DEFAULT 0,

    next_retry_at TIMESTAMPTZ NULL,

    locked_until TIMESTAMPTZ NULL,

    published_at TIMESTAMPTZ NULL,

    last_error TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(event_key)
);

CREATE INDEX idx_outbox_pending
ON transactional_outbox(status, next_retry_at, created_at);
```

## 12.4 Outbox 发布流程

```text
Outbox Worker
     |
     v
查询 pending 事件
     |
     v
使用 FOR UPDATE SKIP LOCKED
     |
     v
标记 processing
     |
     v
发布事件
     |
     v
确认发布
     |
     v
标记 published
```

发布过程中可能发生：

- 消息已经发布。
- Worker 在标记 published 前崩溃。

因此消费者必须支持幂等。

不能假设消息只会投递一次。

## 12.5 第一阶段消息传递方案

ModelFlow AI 第一阶段可以不引入 Kafka、RabbitMQ 等独立消息中间件。

建议：

- PostgreSQL 保存 Outbox。
- Worker 定时扫描。
- 使用 `FOR UPDATE SKIP LOCKED` 抢占任务。
- 使用租约防止长时间占用。
- 消费者使用幂等表。

后续业务规模增大时，可以将 Outbox 事件发布到独立消息系统。

即使引入消息中间件，数据库 Outbox 和消费者幂等仍然需要保留。

# 13. 幂等消费设计

## 13.1 消费者必须假设消息会重复

事件至少可能被投递一次。

因此：

**不要求消息只投递一次，而要求同一个业务事件重复处理不会重复产生账本效果。**

## 13.2 Processed Events 表

```sql
CREATE TABLE processed_events (
    id UUID PRIMARY KEY,

    consumer_name VARCHAR(128) NOT NULL,

    event_key VARCHAR(255) NOT NULL,

    payload_hash VARCHAR(128) NOT NULL,

    status VARCHAR(32) NOT NULL,

    processed_at TIMESTAMPTZ NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(consumer_name, event_key)
);
```

## 13.3 消费事务

消费者处理：

1. 开启数据库事务。
2. 插入 Processed Event。
3. 如果唯一键冲突，说明已经处理。
4. 如果是首次处理，执行业务逻辑。
5. 写入目标账本。
6. 写入下一阶段 Outbox。
7. 标记事件处理成功。
8. 提交事务。

以上步骤必须在同一数据库事务内完成。

示例：

```go
func HandleUsageRecorded(
    ctx context.Context,
    event UsageRecordedEvent,
) error {
    return db.Transaction(ctx, func(tx Tx) error {
        inserted, err := insertProcessedEvent(
            tx,
            "cost-worker",
            event.EventKey,
            event.PayloadHash,
        )
        if err != nil {
            return err
        }

        if !inserted {
            return verifyDuplicateEvent(tx, event)
        }

        usage, err := loadUsage(tx, event.UsageRecordID)
        if err != nil {
            return err
        }

        result, err := calculateCost(tx, usage)
        if err != nil {
            return err
        }

        if err := saveCostCalculation(tx, result); err != nil {
            return err
        }

        if err := commitCostLedger(tx, result); err != nil {
            return err
        }

        if err := insertBudgetSettlementOutbox(tx, result); err != nil {
            return err
        }

        return markEventProcessed(tx, event.EventKey)
    })
}
```

如果业务计算依赖外部服务，不能在事务中持有长时间数据库锁。

应先获取所需数据，再通过适当的状态和版本检查完成短事务提交。

## 13.4 重复事件冲突

同一个 `event_key` 如果对应不同的 `payload_hash`：

不能简单认为是重复事件。

应：

- 拒绝覆盖。
- 记录幂等冲突。
- 进入异常队列。
- 触发告警。
- 必要时人工核查。

# 14. Saga 补偿设计

## 14.1 为什么需要 Saga

Usage、Cost 和 Budget 虽然使用同一个 PostgreSQL 实例，但它们仍属于不同业务模块。

不应通过一个巨大事务完成整个模型请求生命周期。

原因：

- Provider 调用时间不可控。
- 模型响应可能持续数分钟。
- 流式请求可能持续很久。
- 质量升级可能产生多个 Attempt。
- 数据库事务不能跨越长时间网络调用。

因此采用 Saga 思路管理多步骤业务流程。

## 14.2 Saga 步骤

```text
Create Request
      |
      v
Create Attempt
      |
      v
Create Price Snapshot
      |
      v
Reserve Budget
      |
      v
Call Provider
      |
      v
Persist Usage
      |
      v
Calculate Cost
      |
      v
Commit Cost Ledger
      |
      v
Settle Budget
      |
      v
Complete Settlement
```

## 14.3 补偿动作

| 步骤 | 失败情况 | 补偿动作 |
|---|---|---|
| Create Attempt | 后续失败 | 标记 Attempt 失败 |
| Price Snapshot | 快照失败 | 禁止进入调用阶段 |
| Reserve Budget | 预留失败 | 不调用 Provider |
| Provider Call | 明确未产生费用 | 释放预留 |
| Provider Call | 结果未知 | 保留预留，进入核对 |
| Persist Usage | 数据库失败 | 重试持久化；无法确认时标记未知 |
| Calculate Cost | 计算失败 | 保留 Usage，重试计算 |
| Commit Cost | 账本提交失败 | 重试提交 |
| Budget Settlement | 预算提交失败 | 重试预算结算 |
| Release Budget | 释放失败 | 重试释放 |
| Summary Update | 更新失败 | 通过 Outbox 重建 |

## 14.4 补偿不等于删除历史

例如预算预留后 Provider 调用失败。

不能直接删除 Reservation 和 Budget Ledger。

应创建 Release 事件。

例如：

```text
Reserve 1.00 USD
Release 1.00 USD
```

历史记录完整保留。

# 15. 关键故障场景处理

## 15.1 Provider 成功，但 Usage 尚未入库时进程崩溃

风险：

Provider 已经产生费用，但 ModelFlow AI 没有 Usage。

处理：

- 尽可能在接收响应时同步持久化 Usage。
- 通过 Request/Attempt 状态发现未完成记录。
- 对有 Provider 请求查询能力的适配器，尝试查询原请求状态。
- 无法恢复时标记 Usage Unknown。
- 保留预算风险额度或转入待核对状态。
- 禁止直接按零费用结算。

对于不支持查询原请求的 Provider，无法保证外部调用结果在进程崩溃后一定可恢复。

必须明确这一限制，不能宣称 exactly-once Provider 执行。

## 15.2 Usage 已入库，但 Cost Worker 崩溃

处理：

- Usage Record 保持不变。
- Outbox Event 保持 pending 或租约过期。
- Worker 重启后重新领取。
- 根据 Event Key 幂等处理。
- 已提交的 Cost Ledger 不重复创建。

## 15.3 Cost Ledger 已提交，但 Budget 尚未结算

处理：

- Cost Ledger 事务同时写入 Budget Settlement Outbox。
- Budget Worker 重试结算。
- 通过 Cost Ledger ID 作为关联幂等键。
- 不能重复增加 Committed。

## 15.4 Budget 已结算，但 Worker 未确认

可能发生：

Budget 数据库事务已经成功，但 Worker 在确认事件前崩溃。

处理：

- Worker 重试。
- Budget Settlement 根据幂等键查找已存在的交易。
- 返回原有结算结果。
- 不重复扣减。

## 15.5 Usage 重复上报

处理：

- 使用 Event Key。
- 使用 Attempt ID。
- 使用 Revision。
- 检查 Payload Hash。
- 重复事件不产生第二份 Usage 事实。

## 15.6 Cost 重复计算

处理：

- Calculation ID。
- Attempt ID。
- Calculation Version。
- Cost Ledger 幂等键。
- 唯一约束。

相同输入和计算版本重复执行，应返回同一计算结果。

## 15.7 预算预留后请求超时

不能直接释放。

首先检查：

- Provider 请求是否已经发出。
- Attempt 是否仍在运行。
- 是否收到部分响应。
- 是否存在 Usage。
- 是否存在 Cost Ledger。

如果请求可能已经产生费用，应该保留待核对状态。

## 15.8 流式请求中断

必须记录：

- 已输出内容长度。
- 是否收到 Provider Usage。
- 是否收到正常结束标记。
- 是否发生客户端取消。
- 是否发生 Provider 断连。
- 是否有部分响应。
- Usage 是否完整。

如果没有收到最终 Usage：

- 标记 incomplete 或 unknown。
- 允许通过模型专属估算得到临时估算费用。
- 不能将估算费用标记为 Provider Reported。
- 不能直接把未使用预留全部释放。

## 15.9 质量升级产生多个 Attempt

例如：

```text
Request R001
  |
  +-- Attempt A001: 第一次生成
  |
  +-- Attempt A002: 质量升级
  |
  +-- Attempt A003: Judge 评估
```

每个 Attempt 独立：

- Usage Record。
- Price Snapshot。
- Cost Ledger。
- Budget 交易关联。

最终 Request 成本为所有有效费用的汇总。

不能只计算最终成功的 Attempt。

## 15.10 价格版本发生变化

调用前创建 Price Snapshot。

即使之后价格调整：

- 原 Attempt 使用原快照。
- 新 Attempt 使用新快照。
- 历史 Cost Ledger 不自动修改。

# 16. Request 与 Attempt 预算模型

## 16.1 两种预留模式

### 模式 A：Request 级预留

整个逻辑请求统一预留预算。

适合：

- 简单模型调用。
- 预估费用较稳定。
- 重试次数较少的场景。

优点：

- 实现简单。
- 多 Attempt 统一管理。
- 更容易限制整个任务最大成本。

缺点：

- 可能预留较多额度。
- 并发 Attempt 的额度管理更复杂。

### 模式 B：Attempt 级预留

每次模型调用前独立预留。

适合：

- 多模型路由。
- 质量升级。
- 多阶段工作流。
- 多个 Provider 并行执行。

优点：

- 费用边界清楚。
- 每次调用独立结算。
- 更容易分析单个模型成本。

缺点：

- Reservation 数量较多。
- 需要 Request 级总预算控制。

## 16.2 推荐采用混合模式

ModelFlow AI 推荐：

**Request 级总预算限制 + Attempt 级实际预算预留。**

逻辑：

```text
Request Budget Limit
       |
       v
Request Budget Controller
       |
       +-- Attempt A001 Reservation
       |
       +-- Attempt A002 Reservation
       |
       +-- Attempt A003 Reservation
       |
       v
Request Total Cost
```

Request Controller 负责：

- 限制整个任务最大费用。
- 限制最大 Attempt 数量。
- 限制质量升级次数。
- 限制总执行时间。

Attempt Reservation 负责：

- 单次调用预算预留。
- 单次费用结算。
- 单次费用释放。

## 16.3 避免重复预留

同一 Request 下多个 Attempt 同时执行时，必须确保：

```text
所有 Attempt 的预留金额总和
<= Request 可用预算
```

Request 级预留也应采用原子数据库事务。

# 17. 事务 Outbox 与 Worker 实现规范

## 17.1 Worker 任务模型

建议 Worker Task：

```go
type SettlementTask struct {
    ID string

    TenantID string

    RequestID string
    AttemptID string

    TaskType string

    AggregateID string

    IdempotencyKey string

    Status string

    RetryCount int

    NextRetryAt *time.Time

    LockedUntil *time.Time

    CreatedAt time.Time
}
```

## 17.2 Worker 状态

```text
pending
   |
   v
processing
   |
   +----------------+
   |                |
   v                v
completed        retry_wait
                    |
                    v
                 pending
                    |
                    v
                  dead
```

## 17.3 任务抢占

使用 PostgreSQL：

```sql
SELECT id
FROM settlement_tasks
WHERE status = 'pending'
   OR (
       status = 'retry_wait'
       AND next_retry_at <= NOW()
   )
   OR (
       status = 'processing'
       AND locked_until < NOW()
   )
ORDER BY created_at
FOR UPDATE SKIP LOCKED
LIMIT 20;
```

领取任务后：

- 设置 processing。
- 设置 locked_until。
- 记录 Worker ID。
- 增加执行次数。
- 提交事务。

## 17.4 租约机制

Worker 执行期间需要定期续租。

如果 Worker 崩溃：

- 租约到期。
- 其他 Worker 可以重新领取。
- 幂等机制防止重复结算。

不能只依赖 Worker 内存中的执行状态。

## 17.5 重试策略

建议：

- 第一次失败：1 秒。
- 第二次失败：2 秒。
- 第三次失败：5 秒。
- 第四次失败：10 秒。
- 后续失败：指数退避并增加随机抖动。

必须设置：

- 最大重试次数。
- 最大执行时间。
- 死信状态。
- 人工重放入口。

账本结算任务可以比普通请求拥有更长的重试周期，因为结算不能因为短暂故障丢失。

# 18. 数据库表结构

本节给出一致性机制需要增加或补充的核心表。

实际项目应复用 MF-02 数据库规范和 MF-08-001、MF-08-002 已定义的表，避免重复建表。

## 18.1 usage_ledger_events

```sql
CREATE TABLE usage_ledger_events (
    id UUID PRIMARY KEY,

    tenant_id UUID NOT NULL,

    request_id UUID NOT NULL,
    attempt_id UUID NOT NULL,

    event_key VARCHAR(255) NOT NULL,

    revision INTEGER NOT NULL DEFAULT 1,

    event_type VARCHAR(64) NOT NULL,

    payload JSONB NOT NULL,

    payload_hash VARCHAR(128) NOT NULL,

    usage_source VARCHAR(32) NOT NULL,

    status VARCHAR(32) NOT NULL,

    occurred_at TIMESTAMPTZ NOT NULL,

    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, event_key),

    UNIQUE(attempt_id, revision)
);
```

## 18.2 usage_records

沿用 MF-08-001 的 Usage Record 设计。

需要确保：

- Attempt 唯一性策略明确。
- Revision 可追溯。
- 原始 Usage 不被覆盖。
- 多模态组件独立保存。
- 未知和零值能够区分。

如果允许一个 Attempt 存在多个 Usage 修订版本，应将唯一约束设计为 Attempt + Revision，而不是简单限制 Attempt 唯一。

## 18.3 cost_calculation_events

```sql
CREATE TABLE cost_calculation_events (
    id UUID PRIMARY KEY,

    tenant_id UUID NOT NULL,

    request_id UUID NOT NULL,
    attempt_id UUID NOT NULL,

    usage_event_id UUID NOT NULL,

    calculation_version VARCHAR(32) NOT NULL,

    input_hash VARCHAR(128) NOT NULL,

    output_hash VARCHAR(128),

    status VARCHAR(32) NOT NULL,

    error_code VARCHAR(64),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    completed_at TIMESTAMPTZ NULL,

    UNIQUE(
        attempt_id,
        usage_event_id,
        calculation_version
    )
);
```

## 18.4 budget_reservations

沿用 MF-08-002 的 Reservation 设计，并补充：

```sql
ALTER TABLE budget_reservations
ADD COLUMN IF NOT EXISTS remaining_reserved_amount
NUMERIC(30, 12);

ALTER TABLE budget_reservations
ADD COLUMN IF NOT EXISTS settlement_version BIGINT
NOT NULL DEFAULT 0;

ALTER TABLE budget_reservations
ADD COLUMN IF NOT EXISTS last_settlement_key VARCHAR(255);

ALTER TABLE budget_reservations
ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ;
```

具体字段是否新增应先检查现有表结构。

## 18.5 budget_ledger

沿用 MF-08-002 的 Budget Ledger 设计。

建议补充：

```sql
ALTER TABLE budget_ledger
ADD COLUMN IF NOT EXISTS source_type VARCHAR(32);

ALTER TABLE budget_ledger
ADD COLUMN IF NOT EXISTS source_id UUID;

ALTER TABLE budget_ledger
ADD COLUMN IF NOT EXISTS payload_hash VARCHAR(128);

ALTER TABLE budget_ledger
ADD COLUMN IF NOT EXISTS related_cost_ledger_id UUID;
```

## 18.6 settlement_tasks

```sql
CREATE TABLE settlement_tasks (
    id UUID PRIMARY KEY,

    tenant_id UUID NOT NULL,

    request_id UUID NOT NULL,
    attempt_id UUID NULL,

    task_type VARCHAR(64) NOT NULL,

    aggregate_id UUID NOT NULL,

    idempotency_key VARCHAR(255) NOT NULL,

    status VARCHAR(32) NOT NULL DEFAULT 'pending',

    retry_count INTEGER NOT NULL DEFAULT 0,

    next_retry_at TIMESTAMPTZ NULL,

    locked_by VARCHAR(128),

    locked_until TIMESTAMPTZ NULL,

    last_error TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, idempotency_key)
);
```

## 18.7 settlement_attempts

记录每次 Worker 执行。

```sql
CREATE TABLE settlement_attempts (
    id UUID PRIMARY KEY,

    task_id UUID NOT NULL
        REFERENCES settlement_tasks(id),

    worker_id VARCHAR(128) NOT NULL,

    attempt_number INTEGER NOT NULL,

    status VARCHAR(32) NOT NULL,

    error_code VARCHAR(64),

    error_message TEXT,

    started_at TIMESTAMPTZ NOT NULL,

    finished_at TIMESTAMPTZ NULL
);
```

## 18.8 request_settlement_summaries

请求级结算汇总表。

```sql
CREATE TABLE request_settlement_summaries (
    id UUID PRIMARY KEY,

    tenant_id UUID NOT NULL,

    request_id UUID NOT NULL,

    currency CHAR(3) NOT NULL,

    known_amount NUMERIC(30, 12) NOT NULL DEFAULT 0,

    unknown_component_count INTEGER NOT NULL DEFAULT 0,

    incomplete_component_count INTEGER NOT NULL DEFAULT 0,

    total_attempt_count INTEGER NOT NULL DEFAULT 0,

    settled_attempt_count INTEGER NOT NULL DEFAULT 0,

    status VARCHAR(32) NOT NULL,

    version BIGINT NOT NULL DEFAULT 0,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE(tenant_id, request_id, currency)
);
```

此表是可重建的聚合数据，不是原始账本。

# 19. 关键唯一约束与索引

建议：

```sql
CREATE UNIQUE INDEX uq_usage_event_key
ON usage_ledger_events(tenant_id, event_key);

CREATE UNIQUE INDEX uq_cost_ledger_idempotency
ON cost_ledger(tenant_id, idempotency_key);

CREATE UNIQUE INDEX uq_budget_ledger_idempotency
ON budget_ledger(tenant_id, idempotency_key);

CREATE UNIQUE INDEX uq_reservation_idempotency
ON budget_reservations(tenant_id, idempotency_key);

CREATE UNIQUE INDEX uq_settlement_task_key
ON settlement_tasks(tenant_id, idempotency_key);

CREATE INDEX idx_settlement_tasks_pending
ON settlement_tasks(status, next_retry_at, created_at);

CREATE INDEX idx_settlement_tasks_lease
ON settlement_tasks(status, locked_until);

CREATE INDEX idx_usage_events_attempt
ON usage_ledger_events(attempt_id, revision);

CREATE INDEX idx_cost_ledger_attempt
ON cost_ledger(attempt_id, created_at);

CREATE INDEX idx_budget_ledger_reservation
ON budget_ledger(reservation_id, created_at);
```

注意：

如果 MF-08-002 已经创建了相同唯一约束，不要重复建立。

生产数据库的唯一约束必须覆盖实际租户隔离范围。

# 20. API 设计

## 20.1 Usage 查询 API

| Method | Path | 功能 |
|---|---|---|
| GET | `/api/v1/admin/usage` | Usage 列表 |
| GET | `/api/v1/admin/usage/{id}` | Usage 详情 |
| GET | `/api/v1/admin/usage/requests/{request_id}` | Request Usage |
| GET | `/api/v1/admin/usage/attempts/{attempt_id}` | Attempt Usage |
| GET | `/api/v1/admin/usage/events` | Usage 事件列表 |

## 20.2 Cost 查询 API

| Method | Path | 功能 |
|---|---|---|
| GET | `/api/v1/admin/costs` | 成本账本列表 |
| GET | `/api/v1/admin/costs/{id}` | 成本详情 |
| GET | `/api/v1/admin/costs/requests/{request_id}` | Request 成本 |
| GET | `/api/v1/admin/costs/attempts/{attempt_id}` | Attempt 成本 |
| GET | `/api/v1/admin/costs/settlements` | 结算任务列表 |

## 20.3 Budget 查询 API

| Method | Path | 功能 |
|---|---|---|
| GET | `/api/v1/admin/budgets` | 预算列表 |
| GET | `/api/v1/admin/budgets/{id}` | 预算详情 |
| GET | `/api/v1/admin/budgets/{id}/ledger` | 预算交易记录 |
| GET | `/api/v1/admin/reservations/{id}` | 预留详情 |
| GET | `/api/v1/admin/requests/{request_id}/settlement` | 请求结算详情 |

## 20.4 内部结算 API

以下接口只允许内部服务或受授权的 Worker 调用：

```http
POST /internal/v1/settlements/usage
POST /internal/v1/settlements/cost
POST /internal/v1/settlements/budget
POST /internal/v1/settlements/reconcile
```

每个接口必须支持：

- Idempotency-Key。
- Tenant ID。
- Request ID。
- Attempt ID。
- 关联账本 ID。
- 请求版本。
- 完整错误码。

不得向普通客户端暴露可以直接修改账本金额的接口。

## 20.5 Request 结算详情响应

```json
{
  "request_id": "request-001",
  "settlement_status": "partial",
  "currency": "USD",
  "known_amount": "0.074000000000",
  "unknown_component_count": 1,
  "attempts": [
    {
      "attempt_id": "attempt-001",
      "usage_status": "recorded",
      "cost_status": "committed",
      "budget_status": "settled",
      "amount": "0.024000000000"
    },
    {
      "attempt_id": "attempt-002",
      "usage_status": "incomplete",
      "cost_status": "incomplete",
      "budget_status": "reconciliation_required",
      "amount": null
    }
  ]
}
```

金额为 `null` 表示未知，不表示零。

# 21. 与 Application 的集成规范

## 21.1 请求开始阶段

Application：

1. 创建 Request。
2. 创建 Attempt。
3. 生成 Price Snapshot。
4. 请求 Budget Reserve。
5. 只有预留成功才进入 Provider 调用。
6. 持久化调用状态。

## 21.2 Provider 执行阶段

Provider Adapter：

- 发送请求。
- 获取响应。
- 解析 Usage。
- 返回标准响应和原始 Usage。
- 不直接修改 Cost Ledger。
- 不直接扣减 Budget。

## 21.3 Provider 返回阶段

Application：

1. 接收 Provider 响应。
2. 保存 Attempt 结果。
3. 保存 Usage Record。
4. 写入 Usage Event。
5. 写入 Outbox Event。
6. 提交数据库事务。
7. 返回业务响应或进入后续 Quality 流程。

## 21.4 Quality 阶段

如果需要 Judge：

- 新建 Judge Attempt。
- 生成 Judge Price Snapshot。
- 预留预算。
- 执行 Judge。
- 记录 Judge Usage。
- 生成 Judge Cost。
- 提交 Judge Budget。

Judge 的费用属于同一个逻辑 Request，但不能和原始生成 Attempt 混为一条记录。

## 21.5 结束阶段

Application：

- 根据全部 Attempt 状态判断任务是否完成。
- 生成 Request Settlement Summary。
- 检查所有应结算 Attempt。
- 对仍未完成的结算任务标记 pending。
- 不得将未完成结算误标记为 completed。

# 22. 与 Prompt Engine 的集成

Prompt Engine 可能发生：

- 智能 Prompt 优化调用。
- 上下文摘要调用。
- 模型适配辅助调用。

每一次真正调用模型，都必须创建独立 Attempt。

例如：

```text
Request R001
  |
  +-- Prompt Optimize Attempt A001
  |
  +-- Context Summary Attempt A002
  |
  +-- Generation Attempt A003
  |
  +-- Quality Judge Attempt A004
```

所有 Attempt 的费用都应归入 Request。

规则压缩等不调用模型的本地操作不应虚构 Provider Usage，但如果需要计量本地 CPU 资源，可以单独生成资源成本记录。

# 23. 与 Router 的集成

Router 在调用前需要使用：

- 价格快照。
- 成本预测。
- Request 剩余预算。
- Attempt 预算上限。
- 历史费用画像。

Router 不直接执行 Budget Commit。

Router 返回模型候选后，由 Application：

1. 创建 Attempt。
2. 获取 Price Snapshot。
3. 请求 Budget Reserve。
4. 执行 Provider。

如果预算不足：

- Application 可以请求 Router 重新提供预算范围内的候选。
- 也可以返回预算不足错误。
- 不允许通过绕过预算检查直接调用模型。

# 24. 费用一致性检查任务

## 24.1 对账目的

定期发现：

- 有 Usage 无 Cost。
- 有 Cost 无 Usage。
- 有 Cost 无 Budget Commit。
- 有 Budget Reserve 无对应 Attempt。
- 有已结束 Attempt 但没有 Usage 状态。
- 有过期 Reservation。
- 有重复账本。
- 有金额不一致。
- 有 Request Summary 与明细不一致。

## 24.2 检查规则

| 检查项 | 异常条件 |
|---|---|
| Usage → Cost | 已记录 Usage 长时间没有 Cost |
| Cost → Budget | 已提交 Cost 没有对应 Budget 结算 |
| Budget → Cost | 已提交预算但没有对应 Cost |
| Reservation | 已过期但仍未结算 |
| Attempt | 已结束但没有 Usage 状态 |
| Request Summary | 汇总金额与明细不一致 |
| Duplicate | 相同业务幂等键出现多条有效账本 |
| Currency | 不同币种被直接汇总 |
| Unknown | 未知费用长期未处理 |

## 24.3 自动修复范围

允许自动修复：

- Outbox 重试。
- Settlement Task 重试。
- 缺失的 Request Summary 重建。
- 已存在账本的状态同步。
- 明确可证明的 Reservation 释放。
- 幂等任务重新执行。

不允许自动修复：

- 未知 Provider 费用直接设为零。
- 修改历史 Cost Ledger。
- 删除历史 Budget Ledger。
- 自动覆盖 Usage 原始值。
- 未经验证地修改历史价格快照。
- 对账差异直接记为已解决。

## 24.4 人工处理

以下问题进入人工处理：

- Provider 账单与内部记录差异较大。
- Usage 无法恢复。
- 实际费用超过预算策略限制。
- 幂等冲突。
- 账本数据不一致。
- 币种不一致。
- 价格版本错误。
- 同一 Attempt 存在多个冲突的原始 Usage。

# 25. 监控和告警

## 25.1 关键指标

```text
modelflow_usage_records_total
modelflow_usage_unknown_total
modelflow_usage_incomplete_total
modelflow_usage_duplicate_events_total

modelflow_cost_calculations_total
modelflow_cost_commits_total
modelflow_cost_unknown_total
modelflow_cost_incomplete_total

modelflow_budget_reservations_total
modelflow_budget_commits_total
modelflow_budget_releases_total
modelflow_budget_overages_total

modelflow_settlement_tasks_pending
modelflow_settlement_tasks_processing
modelflow_settlement_tasks_dead
modelflow_settlement_task_retries_total

modelflow_outbox_pending
modelflow_outbox_publish_failures_total

modelflow_settlement_consistency_failures_total
modelflow_settlement_lag_seconds
```

## 25.2 告警规则

| 告警 | 触发条件 |
|---|---|
| Usage 未落账 | Usage 事件持续未被处理 |
| Cost 未结算 | Cost 已生成但 Budget 未完成 |
| Budget 预留超时 | Reservation 超过有效时间 |
| Outbox 堆积 | Pending 事件持续增长 |
| Worker 死信 | 结算任务进入 dead |
| 重复事件异常 | 同一事件出现冲突 Payload |
| 未知费用增长 | Unknown Cost 比例超过阈值 |
| 账本不一致 | 定期对账发现差异 |
| 结算延迟 | P95 结算时间超过阈值 |

建议按模块、事件类型和状态设置指标，不要将 Request ID 等高基数字段作为 Prometheus Label。

# 26. 安全要求

## 26.1 租户隔离

所有账本查询必须包含 Tenant 范围。

禁止：

- 根据用户传入的 Request ID 直接跨租户查询。
- 使用未校验的 Tenant ID 修改预算。
- 将一个 Tenant 的 Cost Ledger 关联到另一个 Tenant 的 Reservation。

## 26.2 账本防篡改

建议：

- 追加式账本。
- 数据库权限限制。
- 审计日志。
- 关键表禁止普通业务账号 DELETE。
- 定期备份。
- 定期恢复演练。
- 关键账本导出归档。

可以为账本记录计算 Hash，形成审计校验链。

但 Hash 只能帮助发现数据变化，不能替代数据库权限、备份和外部可信存储。

## 26.3 敏感信息保护

账本中不需要保存：

- API Key。
- Authorization Header。
- 完整 Prompt。
- 用户完整原始文件。
- 与费用核算无关的敏感数据。

只保存完成计量、费用计算和审计所需的关联 ID 与元数据。

# 27. 性能与容量设计

## 27.1 数据写入原则

账本写入是关键业务路径。

建议：

- 使用批量插入处理独立 Usage Components。
- 控制单次事务大小。
- 避免长事务。
- 避免在事务内调用 Provider。
- Outbox 与账本在同一事务内写入。
- Worker 批量领取任务。
- 汇总数据异步更新。

## 27.2 数据分区

当 Usage Ledger、Cost Ledger 和 Budget Ledger 持续增长后，可以按时间分区。

建议：

- Usage Events：按月。
- Cost Ledger：按月。
- Budget Ledger：根据租户规模按月或按年。
- Settlement Attempts：按月。

分区前必须验证：

- 唯一约束设计。
- 幂等键设计。
- 外键约束。
- 分区清理策略。
- 历史查询性能。

不能为了分区而破坏跨分区幂等性。

## 27.3 数据保留

建议：

| 数据 | 保留策略 |
|---|---|
| Usage Ledger | 按业务和审计要求长期保留 |
| Cost Ledger | 长期保留 |
| Budget Ledger | 长期保留 |
| Price Snapshot | 随对应账本保留 |
| Outbox | 成功发布后按周期归档或清理 |
| Processed Events | 至少保留覆盖最大重放周期 |
| Settlement Attempts | 按审计和故障排查要求保留 |
| Request Summary | 可重建，可定期归档 |

关键账本不得被普通日志清理任务删除。

## 27.4 Outbox 与幂等数据保留

Processed Events 的清理时间必须晚于：

- 最大消息重放窗口。
- 最大任务重试窗口。
- 最大故障恢复窗口。
- 历史数据重放窗口。

如果需要支持长期重放，幂等依据应保留在账本唯一键或归档索引中，不能仅依赖短期 Processed Events 表。

# 28. 测试设计

## 28.1 Usage Ledger 测试

必须覆盖：

- 正常 Usage 入库。
- Provider Usage 缺失。
- Usage 真实零值。
- Usage 字段缺失。
- Usage 不完整。
- Usage 估算。
- 重复事件。
- 冲突 Payload。
- Usage 修订。
- 多模态组件。
- Attempt 关联错误。
- Tenant 隔离。

## 28.2 Cost Ledger 测试

必须覆盖：

- 正常费用计算。
- 多费用项目。
- 价格快照关联。
- 未知费用。
- 部分费用。
- 重复提交。
- 相同幂等键不同金额。
- Calculation Version 变化。
- Adjustment。
- 历史账本不可修改。

## 28.3 Budget 测试

必须覆盖：

- 正常预留。
- 预算不足。
- 并发预留。
- 重复预留。
- 正常提交。
- 正常释放。
- 部分释放。
- 实际费用超过预留。
- 重复提交。
- 重复释放。
- 过期 Reservation。
- 预算调整。
- 多币种隔离。

## 28.4 故障注入测试

必须模拟：

1. Usage 入库前服务崩溃。
2. Usage 入库后 Outbox 发布失败。
3. Outbox 发布后 Worker 崩溃。
4. Cost Ledger 写入前数据库失败。
5. Cost Ledger 写入后 Budget Outbox 未确认。
6. Budget Commit 成功后 Worker 崩溃。
7. 两个 Worker 同时领取任务。
8. 两个请求同时预留同一预算。
9. Worker 租约过期。
10. PostgreSQL 短暂不可用。
11. Provider 超时但可能已经执行。
12. 流式请求中途断开。

验收重点：

**故障恢复后不能丢失已经持久化的业务事实，也不能产生重复账本效果。**

## 28.5 并发测试

必须验证：

- 多实例并发预算预留。
- 同一 Attempt 并发结算。
- 同一 Outbox 事件并发消费。
- 同一 Reservation 并发提交。
- 同一 Request 多 Attempt 同时结算。
- 预算余额不会因并发而变为负数，除非明确允许超支并通过独立状态记录。

# 29. 开发实施阶段

## Phase 1：Usage Ledger 持久化

开发内容：

1. Usage Event。
2. Usage Record。
3. Usage Component。
4. Usage 幂等键。
5. Usage Revision。
6. 原始 Usage 保存。
7. Usage 状态机。
8. Outbox 集成。
9. 单元测试。

验收：

- Usage 可持久化。
- 重复事件不重复生效。
- 原始 Usage 不被覆盖。
- 缺失和零值明确区分。

## Phase 2：Cost Ledger 一致性

开发内容：

1. Cost Calculation Event。
2. Cost Calculation。
3. Cost Ledger。
4. Cost Ledger Items。
5. Cost 幂等。
6. Cost Outbox。
7. Cost 状态机。
8. 未知费用处理。
9. 调整事件。

验收：

- Usage 可以稳定触发费用计算。
- 重复执行不重复入账。
- Cost 可追溯 Price Snapshot。
- 未知费用不被记为零。

## Phase 3：Budget Ledger 和 Reservation

开发内容：

1. Budget Reservation。
2. Budget Ledger。
3. 原子预留。
4. 原子提交。
5. 原子释放。
6. 超支记录。
7. 并发控制。
8. 幂等结算。
9. 预算状态机。

验收：

- 并发预留不会突破预算控制规则。
- Commit 和 Release 保持一致。
- 预算交易不可重复生效。
- 实际费用不会被预算额度截断。

## Phase 4：Worker 与故障恢复

开发内容：

1. Transactional Outbox Worker。
2. Settlement Worker。
3. Processed Events。
4. 租约机制。
5. 重试策略。
6. 死信队列。
7. 任务恢复。
8. 对账任务。
9. 告警。

验收：

- 服务重启后能够恢复未完成任务。
- 重复事件不会重复结算。
- Worker 崩溃后可以重新执行。
- 死信任务可以人工重放。

## Phase 5：全链路集成

开发内容：

1. Application 集成。
2. Provider 集成。
3. Usage Metering 集成。
4. Cost Accounting 集成。
5. Budget 集成。
6. Prompt Engine 集成。
7. Quality Judge 集成。
8. Router 集成。
9. Request Summary。
10. 前端结算详情。

验收：

能够完整展示一次逻辑任务的所有 Attempt、Usage、Cost 和 Budget 交易。

## Phase 6：生产可靠性验证

开发内容：

1. 并发压力测试。
2. 故障注入。
3. 数据库恢复演练。
4. Outbox 堆积恢复。
5. 账本一致性扫描。
6. 预算超时恢复。
7. 数据备份与恢复。
8. 生产监控。

验收：

- 无重复账本。
- 无静默费用丢失。
- 未知费用能够被识别。
- 结算任务能够恢复。
- 账本可以通过对账验证。

# 30. AI 编程工具执行任务书

## 30.1 任务目标

请在 ModelFlow AI 现有项目中实现 Usage Ledger、Cost Ledger 与 Budget Ledger 的一致性机制。

重点不是简单增加三张表，而是完成可靠的：

- 事件持久化。
- 幂等处理。
- 原子预算预留。
- 费用提交。
- 预算释放。
- 异步结算。
- 服务故障恢复。
- 对账和补偿。

## 30.2 开发前检查

先检查：

1. MF-02 数据库现有结构。
2. Request 表。
3. Attempt 表。
4. Usage Record 表。
5. Cost Ledger 表。
6. Budget 表。
7. Reservation 表。
8. Provider Adapter。
9. Application 编排逻辑。
10. Worker 框架。
11. 事务封装。
12. 统一错误码。
13. 日志和监控规范。

如果已有表或功能，应扩展而不是重复创建。

## 30.3 必须实现的功能

- [ ] Usage Event 持久化。
- [ ] Usage Ledger。
- [ ] Usage Revision。
- [ ] Usage 幂等处理。
- [ ] Usage 原始数据保留。
- [ ] Cost Calculation Event。
- [ ] Cost Ledger。
- [ ] Cost Ledger 幂等处理。
- [ ] Budget Ledger。
- [ ] Budget Reservation。
- [ ] 原子预算预留。
- [ ] 原子预算提交。
- [ ] 原子预算释放。
- [ ] 超支记录。
- [ ] Transactional Outbox。
- [ ] Processed Events。
- [ ] Settlement Worker。
- [ ] Worker Lease。
- [ ] Worker Retry。
- [ ] Dead Letter。
- [ ] Saga 补偿机制。
- [ ] Request Settlement Summary。
- [ ] 定期一致性扫描。
- [ ] 人工对账入口。
- [ ] 全链路测试。

## 30.4 强制约束

1. 不允许使用内存状态作为唯一账本。
2. 不允许依赖消息队列 Exactly Once。
3. 不允许没有幂等键的结算操作。
4. 不允许重复 Usage 累加。
5. 不允许重复 Cost 入账。
6. 不允许重复 Budget 扣减。
7. 不允许将未知费用记成零。
8. 不允许删除已经发生的预算交易。
9. 不允许直接修改已提交 Cost Ledger。
10. 不允许在 Provider 网络调用期间持有数据库事务。
11. 不允许跨模块直接操作其他模块内部数据库表。
12. 不允许在 Worker 失败时静默丢弃任务。
13. 不允许把预测成本作为实际费用提交。
14. 不允许在 Budget 结算失败时丢弃 Cost Ledger。
15. 不允许因预算不足而篡改真实费用。

## 30.5 交付物

必须交付：

- Go 源代码。
- PostgreSQL Migration。
- Usage Ledger 实现。
- Cost Ledger 实现。
- Budget Ledger 实现。
- Outbox Worker。
- Settlement Worker。
- 幂等处理。
- 故障恢复机制。
- 一致性扫描任务。
- API。
- 前端结算详情页面。
- 单元测试。
- 集成测试。
- 并发测试。
- 故障注入测试。
- Docker 部署验证。
- Windows 部署验证。
- 测试报告。
- 开发文档。

# 31. 最终验收场景

必须通过以下完整测试。

## 场景一：正常调用

```text
Request 创建
    |
Attempt 创建
    |
Budget Reserve
    |
Provider 成功
    |
Usage 入库
    |
Cost 计算
    |
Cost Ledger Commit
    |
Budget Commit
    |
Budget Release
    |
Settlement Completed
```

预期：

- Usage 只有一份有效记录。
- Cost 只有一份有效账本。
- Budget 只有一次有效结算。
- Request 成本汇总正确。

## 场景二：重复事件

```text
Usage Recorded Event
       |
       +-- Worker 1 消费
       |
       +-- Worker 2 重复消费
```

预期：

- Usage 不重复。
- Cost 不重复。
- Budget 不重复。
- Worker 2 返回已处理结果。

## 场景三：Cost 成功，Budget 失败

```text
Cost Ledger Commit
       |
Budget Settlement Failed
```

预期：

- Cost Ledger 保留。
- Budget Settlement Outbox 保留。
- Worker 自动重试。
- 最终 Budget 正确提交。
- 不重复创建 Cost Ledger。

## 场景四：Budget Commit 成功，Worker 崩溃

```text
Budget Commit Success
       |
Worker Crash
       |
Task Retry
```

预期：

- 重试识别已有 Budget Ledger。
- 不重复扣减。
- 任务最终完成。

## 场景五：实际费用超过预留

```text
Reserved: 1.00 USD
Actual:   1.30 USD
```

预期：

- Cost Ledger 记录 1.30 USD。
- Budget Ledger 记录 1.00 USD 的原预留结算和 0.30 USD 的超支处理。
- 触发预算超支状态。
- 不丢失真实费用。

## 场景六：Provider 超时，实际执行状态未知

预期：

- Attempt 标记为执行结果未知。
- 不盲目释放预算。
- 不把 Usage 记为零。
- 根据 Provider 能力尝试查询状态。
- 无法确认时进入人工核对或未知费用状态。

## 场景七：服务重启

预期：

- Outbox 事件可以恢复。
- Worker 未完成任务可以恢复。
- 租约过期任务可以重新领取。
- 账本不会重复。
- 最终状态能够收敛。

# 32. 最终设计结论

ModelFlow AI 的 Usage、Cost 和 Budget 必须采用三套独立账本。

它们分别回答三个问题：

**Usage Ledger：实际使用了多少资源？**

**Cost Ledger：这些资源产生了多少费用？**

**Budget Ledger：预算额度发生了什么变化？**

三者通过 Request ID、Attempt ID、Usage Record ID、Cost Ledger ID、Reservation ID 和幂等键建立关联。

最终架构：

```text
             Application
                  |
                  v
           Budget Reservation
                  |
                  v
               Provider
                  |
                  v
             Usage Ledger
                  |
             Transactional
                Outbox
                  |
                  v
             Cost Worker
                  |
                  v
              Cost Ledger
                  |
             Transactional
                Outbox
                  |
                  v
            Budget Settlement
                  |
                  v
              Budget Ledger
                  |
                  v
          Consistency Checker
                  |
                  v
           Request Summary
```

必须实现以下最终能力：

1. 业务事实持久化。
2. 账本追加式记录。
3. 幂等事件消费。
4. 预算原子预留。
5. 预算原子结算。
6. 未知费用处理。
7. 异步任务恢复。
8. Saga 补偿。
9. 自动一致性扫描。
10. 人工对账和审计。

**最终目标：即使 ModelFlow AI 的 API 服务、Worker、Provider 或数据库发生短暂故障，也不能因为重复执行或异常恢复而重复扣费、丢失已经记录的费用，或者将未知费用错误地当成零费用。**


---

## 附录 A：V1.0.1 落地实现（2026-11-25，P0-1）

上文「异步任务恢复 + Saga 补偿」已落地为真实实现，相关组件：

### 数据层（迁移 0019_worker_outbox）

- `outbox_events`：不可变补偿事件表，幂等键 `UNIQUE(idempotency_key)`，状态 `pending → processing → processed / failed / dead`。
- `worker_tasks`：持久化队列表，`SELECT ... FOR UPDATE SKIP LOCKED` 认领，支持指数退避（`run_at`）、重试上限（`max_attempts`）、僵死锁回收（`locked_at` 超时）、死信（`dead`）。

### 应用层（chat_service）

结算 / 记账 / 释放失败时由 `emitCompensation` 写 Outbox，幂等键分别为：

| 失败路径 | 事件类型 | 任务类型 | 幂等键 |
|---|---|---|---|
| `budget.Settle` 失败 | `budget.settle_failed` | `ledger_settle_retry` | `settle:<reservation_id>` |
| `meter.Record` 失败 | `usage.record_failed` | `ledger_record_retry` | `usage:<call_record_id>` |
| `budget.Release` 失败 | `budget.release_failed` | `budget_release_retry` | `release:<reservation_id>` |

写入失败只记录 ERROR 日志，不影响已经交付的模型响应（best-effort 原则保持不变）。

### Worker（cmd/worker）

- `internal/worker/repository`：Emit（事件+任务同事务）、Claim（单事务 SKIP LOCKED）、Complete、Fail（重排/死信）、Stats。
- `internal/worker/service`：轮询循环、并发消费、指数退避 + Full Jitter、优雅关停。
- `internal/worker/handler`：三种补偿处理器，直接复用 Budget 的 Settle/Release 与 Cost 的 Record——**这些操作本身幂等**（`status='settled'` 直接返回、`usage_ledger.call_record_id` 唯一约束），因此 Worker 重复消费不会二次扣费。

### 配置

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `MOMELFLOW_QUEUE_POLL_INTERVAL` | `5s` | 轮询间隔 |
| `MOMELFLOW_QUEUE_CONCURRENCY` | `4` | 并发消费数 |

### 验收记录（2026-11-25 实测）

- 单元测试：`internal/app` 三条失败路径均写出正确事件与幂等键；Outbox 写入失败不影响主链路响应。
- 集成测试：幂等入队、多 Worker SKIP LOCKED 不重复认领、失败退避重排与死信、完成同步 Outbox 状态。
- 端到端：真实预算预留 → 注入结算失败 → Emit → 补偿 Settle → 预留状态 `settled`、实际费用 0.8、余额仅扣一次（幂等复验）。
- 进程实测：`cmd/worker` 连库启动、认领探针任务、未注册任务类型进入 `dead` 死信，日志完整。

尚未实现（后续版本）：自动一致性扫描（Consistency Checker）、人工对账 UI、Outbox 事件独立审计页。
