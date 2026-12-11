# Phase 03 - Cost & Accounting

> 📌 **历史快照**：下方任务清单保留 2026-11 阶段规划时的原始勾选状态，仅作历史记录；相关模块均已实现并验收。现行能力以 `docs/HELP.md`、`docs/03-api/` 与 `docs/13-operations/08-系统调优清单.md` 为准。

**阶段编号：** P03  
**优先级：** P0  
**前置依赖：** P00 项目基础设施  
**目标产出：** Token 统计 + 模型价格体系 + Usage Ledger + Budget 管理  

---

## 1. 阶段目标

建立 ModelFlow AI 的成本计量体系，包括：

1. 统一 Token 计量（支持多 Provider 不同计量方式）。
2. 模型价格体系（价格版本化）。
3. Usage Ledger（调用账本，原子写入）。
4. Budget 管理（预留 → 结算的两阶段扣减）。
5. 本地模型资源成本折算。
6. 调用后成本自动记录和统计。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| Token 统计规范 | `docs/08-accounting/01-Token统计规范.md` |
| 模型价格与计费规则 | `docs/08-accounting/02-模型价格与计费规则.md` |
| 本地模型资源成本计算规范 | `docs/08-accounting/03-本地模型资源成本计算规范.md` |
| Usage Ledger 账本设计 | `docs/08-accounting/04-Usage Ledger账本设计.md` |
| 成本统计与优化收益分析 | `docs/08-accounting/05-成本统计与优化收益分析.md` |
| 数据库总体设计（账本相关表） | `docs/02-database/01-数据库总体设计.md` |

---

## 3. 模块目录

```
internal/
├── cost/                             # Token + Usage 计量
│   ├── service/
│   │   ├── token_meter.go            # Token 计量
│   │   ├── price_calculator.go       # 价格计算
│   │   └── usage_recorder.go         # 账本写入
│   ├── repository/
│   │   ├── model_price_repo.go
│   │   ├── usage_ledger_repo.go
│   │   └── optimization_ledger_repo.go
│   ├── types/
│   │   ├── token_usage.go
│   │   ├── model_price.go
│   │   └── usage_record.go
│   ├── interface/
│   │   └── cost.go                   # 对外暴露的计量接口
│   └── module.go
│
└── budget/                           # Budget 管理
    ├── service/
    │   ├── budget_service.go         # 预算检查
    │   ├── reservation_service.go    # 预留（原子）
    │   └── settlement_service.go     # 结算（与 Usage Ledger 联动）
    ├── repository/
    │   ├── budget_repo.go
    │   └── reservation_repo.go
    ├── types/
    │   ├── budget.go
    │   └── reservation.go
    ├── interface/
    │   └── budget.go
    └── module.go
```

---

## 4. 任务清单

### TASK-P03-001 Token Meter 核心

- [ ] 统一 Token 计量模型：输入 Token、输出 Token、总 Token
- [ ] 支持三种数据来源：Provider 返回值（精确）、Tokenizer 计算（精确）、估算值
- [ ] Token 值精度标记：`PRECISE_PROVIDER` / `PRECISE_TOKENIZER` / `ESTIMATED`
- [ ] Token 预测器（调用前估算）
- [ ] Token 校准器（调用后用 Provider 返回值校准预测）

### TASK-P03-002 Tokenizer 集成

- [ ] 轻量级 `pkg/tokenizer/` 包
- [ ] 支持主流模型的 Token 估算（GPT-4 家族、Ollama 默认、DeepSeek）
- [ ] 可插拔 Tokenizer 接口（便于后续接入 tiktoken 等精确库）
- [ ] 禁止引入重依赖（如 Python tiktoken 绑定），先估算后校准

### TASK-P03-003 模型价格体系

- [ ] 模型价格表 CRUD（参考价格版本化设计）
- [ ] 价格版本化：变更时创建新版本，历史保留
- [ ] 按模型版本和时间区间查询有效价格
- [ ] 价格单位：每 1K 输入 Token、每 1K 输出 Token
- [ ] 本地模型价格：可配置为 0（免费）或按 GPU 占用折算

### TASK-P03-004 价格计算

- [ ] 根据模型价格 + Token 用量计算费用
- [ ] 调用前费用预估（用于 Router 成本预测）
- [ ] 调用后实际费用计算（使用价格快照）
- [ ] 价格快照：计算时锁定当时生效的价格版本，保证历史数据可追溯

### TASK-P03-005 Usage Ledger 账本

- [ ] Usage Ledger 表 CRUD
- [ ] 账本写入：Provider 每次调用完成后原子写入
- [ ] 账本字段：request_id、provider_call_id、模型、Token、费用、价格版本 ID、精度标记
- [ ] 账本与 Budget 结算的关联字段
- [ ] 写入失败进入死信队列（Worker 补偿）

### TASK-P03-006 Budget 服务

- [ ] Budget 配置表 CRUD（每 API Key 预算）
- [ ] 预算检查：调用前检查余额是否充足
- [ ] 预算预留：调用开始时原子预留（乐观锁 + 事务）
- [ ] 预算结算：调用成功后从预留中扣减实际金额
- [ ] 预算释放：调用失败后释放预留金额
- [ ] 并发安全：同一 API Key 并发预留不超支

### TASK-P03-007 Cost Interface（供其他模块调用）

```go
// 由 Application 定义，Cost 模块实现

type CostMeter interface {
    // 调用前：预估 Token 和费用
    Predict(ctx context.Context, modelID string, promptTokens int) (*Prediction, error)
    // 调用后：记录实际用量
    Record(ctx context.Context, record *UsageRecord) error
    // 查询历史
    Query(ctx context.Context, filter UsageFilter) ([]UsageRecord, error)
}

type BudgetManager interface {
    Check(ctx context.Context, apiKeyID string, estimatedCost float64) error
    Reserve(ctx context.Context, apiKeyID string, estimatedCost float64) (string, error)  // 返回 reservation_id
    Settle(ctx context.Context, reservationID string, actualCost float64) error
    Release(ctx context.Context, reservationID string) error
}
```

### TASK-P03-008 管理后台 API

- [ ] `GET /api/v1/models/{id}/prices` — 模型价格历史
- [ ] `POST /api/v1/models/{id}/prices` — 新增价格版本
- [ ] `GET /api/v1/usage` — 按时间范围查用量
- [ ] `GET /api/v1/costs` — 按时间范围查费用
- [ ] `GET /api/v1/budget` — 当前 API Key 预算状态
- [ ] `PUT /api/v1/budget` — 修改预算上限

### TASK-P03-009 单元测试

- [ ] 价格版本化查询测试
- [ ] 乐观锁并发预留/结算测试（关键！必须覆盖）
- [ ] Token 估算 → Provider 实际返回值校准测试
- [ ] 账本写入幂等测试（同一 provider_call_id 重复写入不产生重复记录）

---

## 5. 验收标准

| # | 标准 | 验证方式 |
|---|---|---|
| 1 | Token 计量完整 | 一次 Provider 调用完整记录 input_tokens + output_tokens + total |
| 2 | 费用计算正确 | 手动核对：Token/1000 × 价格 = 费用 |
| 3 | 预算原子性 | 并发 100 次预留，不超支、不遗漏 |
| 4 | 账本可追溯 | 任意一条 Usage 记录可查到 request_id → provider_call_id → 价格版本 → 模型 |
| 5 | 价格版本化 | 价格变更后历史记录仍用旧价格计算 |
| 6 | 预算不足拦截 | Balance = 0 时调用被拒绝，返回 402 |

---

## 6. 与并行阶段的协作

| 消费方 | 调用时机 |
|---|---|
| Application | 调用前 Budget.Check + Reserve，调用后 Cost.Record + Budget.Settle |
| Router | 调用前 Cost.Predict 估算成本，作为评分维度 |
| Dashboard | 读取 Usage/Cost 数据展示 |
