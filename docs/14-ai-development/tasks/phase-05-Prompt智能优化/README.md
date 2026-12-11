# Phase 05 - Prompt 智能优化

> 📌 **历史快照**：下方任务清单保留 2026-11 阶段规划时的原始勾选状态，仅作历史记录；相关模块均已实现并验收。现行能力以 `docs/HELP.md`、`docs/03-api/` 与 `docs/13-operations/08-系统调优清单.md` 为准。

**阶段编号：** P05  
**优先级：** P2（依赖 P04 完成基础能力）  
**前置依赖：** P00 + P04  
**目标产出：** 基于 LLM 的 Prompt 智能改写与优化  

---

## 1. 阶段目标

在 Phase 04 规则优化基础上，加入 LLM 驱动的智能优化能力：

1. **智能改写**：调用轻量模型重写冗长 Prompt，保持语义的同时减少 Token。
2. **Prompt 翻译**：根据目标模型调整 Prompt 风格（如 Claude 风格 vs GPT 风格）。
3. **System Prompt 精炼**：用 LLM 提炼 System Prompt 的核心指令。
4. **多轮对话摘要**：对早于最近 N 轮的对话用 LLM 生成摘要。
5. **优化成本控制**：智能优化本身产生的 Token 和费用纳入总成本计算。
6. **优化失败安全**：智能优化失败自动回退到规则优化结果。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| Prompt Engine 总体设计 | `docs/05-prompt/01-Prompt引擎总体设计.md` |
| Prompt 智能优化器设计 | `docs/05-prompt/04-Prompt智能优化器设计.md` |
| Prompt 验证器设计 | `docs/05-prompt/07-Prompt验证器设计.md` |

---

## 3. 模块目录

在 Phase 04 目录基础上新增：

```
internal/prompt/
├── optimizer/
│   ├── rule_compressor.go          # Phase 04 已有
│   └── intelligent_optimizer.go    # ★ 新增：智能优化主流程
├── adapter/
│   ├── model_adapter.go             # 模型适配引擎（Phase 06）
│   └── prompt_translator.go         # ★ 新增：目标模型 Prompt 翻译
├── service/
│   └── prompt_engine.go             # 修改：在规则优化后可触发智能优化
└── interface/
    └── optimizer_port.go            # ★ 新增：调用优化模型的端口
```

---

## 4. 任务清单

### TASK-P05-001 智能优化专用 Prompt 模板

- [ ] **System Prompt 精炼模板**：让优化模型输出提炼后的 System Prompt
- [ ] **历史对话摘要模板**：让优化模型生成不丢关键信息的摘要
- [ ] **Prompt 改写模板**：保持语义、Protected 片段、Tool Definition 的改写
- [ ] **所有模板中必须包含**：Protected 片段清单 → 明确告知优化模型绝对不可修改这些内容

### TASK-P05-002 智能优化接口（端口定义）

```go
// 由 Prompt 模块定义，由 Application 实现
type OptimizationModelExecutor interface {
    // 调用指定模型执行 Prompt 优化任务
    ExecuteOptimization(ctx context.Context, params OptimizationParams) (*OptimizationResult, error)
}

type OptimizationParams struct {
    SystemPrompt string   // 智能优化本身的 System Prompt
    UserPrompt   string   // 待优化内容 + Protected 片段清单
    ModelHint    string   // 建议使用的优化模型（如 ollama/qwen3.5:9b）
    MaxTokens    int      // 优化结果最大 Token
}

type OptimizationResult struct {
    OptimizedContent string
    ProviderCallID   string  // 关联 Cost 计量
    InputTokens      int
    OutputTokens     int
    Cost             float64
}
```

### TASK-P05-003 智能优化主流程

```
1. 接收 Phase 04 规则优化后的 Prompt
2. 判断是否开启智能优化（Feature Flag + Prompt 长度阈值）
3. 构造智能优化请求（Template + Protected 清单 + 规则优化结果）
4. 调用 OptimizationModelExecutor
5. 验证优化结果：
   a. Protected 片段完整存在
   b. 非空
   c. Token 比规则优化结果少或差不多（增加 > 10% 则拒绝）
6. 成功 → 记录快照 + 成本 → 返回智能优化结果
7. 失败 → 记录 Warning + 使用规则优化结果 + 继续
```

### TASK-P05-004 成本纳入

- [ ] 智能优化产生的 Token 和费用**必须**写入 Usage Ledger
- [ ] 关联到同一个 request_id，但独立的 provider_call_id
- [ ] Router 的"优化后总成本"计算需包含这部分
- [ ] 如果智能优化成本 > 节省的成本 → 后续策略可自动关闭智能优化（Phase 08）

### TASK-P05-005 智能优化验证器

在 Phase 04 验证器基础上增加：

- [ ] **语义保持检查**（简单版）：关键动词/名词在优化后仍存在
- [ ] **Protected 严格检查**：任何一个 Protected 片段缺失 → 验证失败
- [ ] **长度约束**：优化后不少于原长度 60%
- [ ] **Token 效率检查**：智能优化节省 Token 是否值得其自身成本

### TASK-P05-006 智能优化降级策略

| 故障 | 处理 |
|---|---|
| 优化模型不可用（Ollama 停了） | 跳过智能优化，使用规则优化结果，Warning 日志 |
| 优化模型超时 | 跳过智能优化，使用规则优化结果 |
| 优化结果验证失败 | 跳过智能优化，使用规则优化结果 |
| 优化结果 Token 反而增加 | 拒绝智能优化结果，使用规则优化 |

### TASK-P05-007 单元测试

- [ ] Protected 片段在智能优化后 100% 保留
- [ ] 智能优化成本正确计量
- [ ] 所有降级路径测试（模型不可用、超时、验证失败）
- [ ] 智能优化后反而增加 Token → 自动拒绝测试

---

## 5. 验收标准

| # | 标准 | 验证 |
|---|---|---|
| 1 | Protected 零丢失 | 智能优化后 grep 每个 Protected 片段 |
| 2 | 成本可控 | 智能优化费用 ≤ 其节省的费用（长期统计） |
| 3 | 自动降级 | 关闭 Ollama → 请求仍成功，使用规则优化 |
| 4 | 成本可追溯 | Usage Ledger 中能查到智能优化的独立调用记录 |

---

## 6. 设计注意事项

| 项 | 说明 |
|---|---|
| 优化模型选择 | 优先本地 Ollama（避免额外云端费用），V1.0 默认 qwen3.5:9b |
| 最大触发长度 | 仅对 > 500 Token 的 Prompt 开启智能优化（短 Prompt 不值得） |
| 超时 | 智能优化超时 15s（主请求超时的一半） |
| 并发限制 | 智能优化与主请求串行执行（避免额外并发成本） |
