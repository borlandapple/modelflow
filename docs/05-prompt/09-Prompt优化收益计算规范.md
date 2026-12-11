# Prompt 优化收益计算规范

> 版本：v1.0（2026-11-25 补做，对应 P1-7）
> 依赖：docs/03-api/06「saving 响应对象」、docs/03-api/07 §13「毛节省与净节省」、docs/05-prompt/04「智能优化器设计」
> 状态：已落地，实现见 `internal/prompt/evaluator/benefit.go`

---

## 1. 目的与口径

Prompt 优化（规则压缩 + 可选智能改写）会减少输入 Token，但智能改写本身要调用 LLM 并产生费用。
只报「节省了多少 Token」会高估收益。本文统一定义三个数：

| 指标 | 字段 | 含义 |
|---|---|---|
| 毛节省 | `gross_saving` | 因 Token 减少而**少花**的钱（未扣优化成本） |
| 优化成本 | `optimization_cost` | 为得到优化后 Prompt **额外花**的钱（智能优化调用费） |
| 净收益 | `net_saving` | 毛节省 − 优化成本，真正落到账上的收益 |

币种字段 `currency` 与模型价格版本一致（本项目当前为 `USD`，与 `model_price_versions` 单价单位相同）。

---

## 2. 计算公式

### 2.1 单次优化（本规范落地范围）

```
tokens_saved      = original_tokens - optimized_tokens          （优化前后同一 tokenizer 估算）
gross_saving      = tokens_saved / 1000 × input_price_per_1k    （仅输入侧；输出未被优化改写）
optimization_cost = intelligent_stats.cost                      （智能优化调用费；纯规则优化为 0）
net_saving        = gross_saving - optimization_cost
saving_rate       = tokens_saved / original_tokens             （现有字段 savings_ratio）
```

- `input_price_per_1k` 取目标模型当前生效价格版本；无价格版本时按 0 处理，`net_saving` 退化为 `-optimization_cost`，并在 `price_source` 标注 `unpriced`。
- 规则优化不调用 LLM，`optimization_cost = 0`，故 `net_saving = gross_saving`。
- 毛节省只计输入侧：优化输出的是 Prompt（输入），不改动模型输出长度，重复扣输出单价属口径错误。

### 2.2 全局净节省（docs/03-api/07 §13.2，后续 Dashboard 用）

```
NetSaving = GrossSaving - OptimizerCost - JudgeCost - AdditionalRetryCost - AdditionalResourceCost
```

**避免重复扣减**：若本地资源成本已计入 `ActualBusinessCost`，不得再从 NetSaving 中二次扣除。
本报告口径要求所有成本项列出组成说明，`confidence` 标注数据可信度（HIGH/MEDIUM/LOW）。

---

## 3. 数据落点

1. `prompt_optimization_runs.optimization_cost`：智能优化调用费（该列在 0001 已存在，P1-7 前写死为 0）。
2. `prompt_optimization_runs.metadata.benefit`：单次优化的 `{gross_saving, optimization_cost, net_saving, currency, price_source}` 三元组快照。
3. `usage_ledger.optimization_cost`：**主链路**中该请求因优化而额外产生的费用（P1-7 迁移 0027 新增），仅智能优化执行时非零。
4. `OptimizedPrompt.stats` 新增 `gross_saving / optimization_cost / net_saving / currency`，供 `/v1/prompt/optimize` 与前端 Playground 直接展示。

毛节省本身不重复落库为独立列：它可由 `tokens_saved` 与价格版本重算，存快照即可满足审计与展示。

---

## 4. 边界与降级

| 场景 | 行为 |
|---|---|
| 无价格版本 | `gross_saving = 0`，`price_source = unpriced`，净收益仅为负的优化成本 |
| 无 pricer 注入（独立网关/单测） | 同上，三数字段仍返回，避免前端 `undefined` |
| 智能优化失败/回滚 | `optimization_cost` 记实际已花费用（LLM 可能已计费），`tokens_saved` 以最终生效版本为准 |
| 优化后 Token 反增 | `tokens_saved < 0` → `gross_saving < 0`，净收益为负，如实呈现 |
| 货币精度 | 金额保留 8 位小数（与 `NUMERIC(20,8)` 一致），展示层再四舍五入 |

---

## 5. 验收

- [x] `internal/prompt/evaluator` 提供纯函数计算三元组，含无价格/负节省边界用例。
- [x] 优化记录展示毛节省 / 优化成本 / 净收益三个数（API `stats` + 记录 `metadata.benefit`）。
- [x] `usage_ledger` 增加 `optimization_cost`，智能优化费用写入账本。
- [x] 前端 Playground 与优化记录列表展示三数，替换原「$0.5/1k 演示口径」硬编码。
