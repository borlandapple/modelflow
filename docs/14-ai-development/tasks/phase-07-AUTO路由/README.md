# Phase 07 - AUTO 智能路由

> 📌 **历史快照**：本文"规格取舍"段落描述的是 2026-11-19 阶段完成时的状态（复杂度 3 级、静态质量分、隐私未接）。**现行实现**已升级为复杂度四级（trivial/simple/medium/complex）+ 8 维评分与置信度、质量画像样本 ≥5 回灌路由、`MOMELFLOW_FEATURE_PRIVACY_ENFORCED` 隐私硬约束、策略 draft→publish 版本化。现行能力以 `docs/HELP.md` 与 `docs/03-api/` 为准。

**阶段编号：** P07  
**优先级：** P0（核心能力，可与 P02/P03 并行）  
**前置依赖：** P00 项目基础设施  
**目标产出：** 完整的 AUTO 智能路由系统  

---

## 1. 阶段目标

实现 ModelFlow AI 的核心差异化能力——AUTO 智能路由：

1. **任务复杂度识别**：判断当前请求是简单/中等/复杂任务。
2. **模型能力匹配**：从候选模型中筛选具备必需能力的模型。
3. **模型综合评分**：基于质量、成本、延迟、可靠性进行多维评分。
4. **成本预测**：预估候选模型的调用成本。
5. **延迟预测**：基于历史数据预测候选模型响应时间。
6. **故障转移**：模型不可用或质量不达标时自动切换。
7. **路由决策可解释**：记录每次选择的完整依据（候选、过滤原因、评分明细）。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| AUTO 智能路由总体设计 | `docs/06-router/01-AUTO智能路由总体设计.md` |
| 任务复杂度识别算法 | `docs/06-router/02-任务复杂度识别算法.md` |
| 模型能力匹配算法 | `docs/06-router/03-模型能力匹配算法.md` |
| 模型综合评分算法 | `docs/06-router/04-模型综合评分算法.md` |
| 成本与延迟预测算法 | `docs/06-router/05-成本与延迟预测算法.md` |
| 模型故障转移与升级策略 | `docs/06-router/06-模型故障转移与升级策略.md` |
| 路由决策日志规范 | `docs/06-router/07-路由决策日志规范.md` |

---

## 3. 模块目录

```
internal/router/
├── service/
│   └── routing_service.go             # 主流程：筛选 → 评分 → 排序 → 选最优
├── repository/
│   ├── routing_decision_repo.go       # 路由决策日志
│   └── routing_strategy_repo.go       # 策略配置（权重、阈值）
├── types/
│   ├── task_complexity.go             # 复杂度分类
│   ├── candidate.go                   # 候选模型
│   ├── score.go                       # 各维度评分
│   ├── decision.go                    # 最终决策
│   └── upgrade_rule.go                # 故障转移规则
├── interface/
│   ├── model_query.go                 # 查询模型列表 + 能力（Router 定义，Model Registry 实现）
│   ├── cost_query.go                  # 查询模型价格（Router 定义，Cost 实现）
│   └── health_query.go                # 查询 Provider/模型健康（Router 定义，Provider 实现）
├── algorithm/
│   ├── complexity_analyzer.go         # 任务复杂度识别
│   ├── capability_matcher.go           # 能力匹配过滤
│   ├── constraint_checker.go          # 硬约束检查（预算、隐私、窗口）
│   ├── scoring.go                      # 多维评分聚合
│   ├── cost_predictor.go              # 成本预测
│   ├── latency_predictor.go            # 延迟预测
│   └── quality_predictor.go           # 质量预测（基于历史表现）
└── module.go
```

---

## 4. 任务清单

### TASK-P07-001 路由决策主流程

```
routing_service.Decide(ctx, prompt, request_constraints) →

1. 约束检查（硬约束，一票否决）
   ├─ 预算是否充足？
   ├─ 上下文窗口是否足够？
   ├─ 隐私策略是否允许？
   └─ 用户指定排除的模型？

2. 获取所有候选模型
   └─ 调用 ModelQuery.ListAll()

3. 任务复杂度识别
   └─ complexity_analyzer.Analyze(prompt) → simple/medium/complex

4. 能力匹配过滤
   └─ capability_matcher.Filter(candidates, required_capabilities) → 具备必需能力的候选

5. 健康检查过滤
   └─ health_query.IsHealthy(modelID) → 移除不健康模型

6. 综合评分
   ├─ cost_predictor → cost_score
   ├─ latency_predictor → latency_score
   ├─ quality_predictor → quality_score
   └─ scoring.Aggregate() → 综合分

7. 排序 + 选择 Top 1

8. 记录路由决策日志
   └─ 完整记录候选、过滤原因、每个维度评分、最终选择
```

### TASK-P07-002 任务复杂度识别器

- [x] Prompt 长度（Token 数）→ 复杂度因子
- [x] 是否包含代码请求 → 复杂度 +1
- [x] 是否包含多步骤任务（"先...然后...最后..."）→ 复杂度 +1
- [x] 是否包含 JSON Schema 输出要求 → 复杂度 +1
- [x] 是否包含工具调用 → 复杂度 +1
- [x] 总分映射：0 → simple、1-2 → medium、3+ → complex

### TASK-P07-003 能力匹配

- [x] 模型能力标签：`supports_code`、`supports_json_output`、`supports_tools`、`supports_images`、`context_window`、`reasoning` 等
- [x] 从 Prompt 中推断任务需要的能力
- [x] 不具备必需能力的模型直接排除

### TASK-P07-004 成本预测

- [x] 从 Cost 模块查询模型价格
- [x] 从 Token Meter 估算输入 Token
- [x] 预估输出 Token（基于任务复杂度的经验值：simple=200、medium=500、complex=1500）
- [x] 成本 = (input/1000 × input_price) + (output/1000 × output_price)

### TASK-P07-005 延迟预测

- [x] 记录每个模型的历史响应时间（EWMA 指数加权平均）
- [x] 冷启动模型（无历史数据）使用同类型模型默认值
- [ ] 本地模型（Ollama）延迟估算基于 GPU 并发数

### TASK-P07-006 质量预测

- [x] 每个模型的历史任务成功率（Quality 模块反馈）
- [ ] 任务类型 × 模型的历史质量表现
- [x] 新模型无历史数据时使用保守默认值

### TASK-P07-007 综合评分算法

```text
final_score = w_quality × quality_score
            + w_cost × cost_score（成本越低分越高，归一化）
            + w_latency × latency_score
            + w_reliability × reliability_score

默认权重：quality=0.4, cost=0.3, latency=0.2, reliability=0.1
权重可通过管理后台调整（策略版本化）
```

### TASK-P07-008 硬约束检查器

| 约束 | 来源 | 不满足时 |
|---|---|---|
| 预算 | Cost/Budget 模块 | 从候选中排除超出预算的模型 |
| 隐私 | 用户配置 | 隐私敏感任务排除云端模型 |
| 上下文窗口 | Model Registry | 排除窗口不够的模型 |
| Provider 健康 | Provider 模块 | 排除不健康 Provider 上的模型 |

### TASK-P07-009 故障转移与升级规则

```
主模型不可用 / 质量不达标时：

1. 取路由决策时记录的排序第二候选
2. 检查第二候选是否仍满足约束
3. 调用第二候选
4. 如果第二候选也失败 → 第三候选
5. 所有候选失败 → 返回明确错误
```

### TASK-P07-010 路由决策日志

- [x] 每次决策完整记录：
  - `request_id`、`trace_id`
  - 原始 Prompt 摘要（不存全文）
  - 所有候选模型列表
  - 每个候选的过滤原因（为什么被排除）
  - 每个通过筛选的候选在各维度的评分明细
  - 最终选择
  - 决策耗时
- [ ] 管理后台可查询：按 request_id、按时间范围、按模型查看被选中/被排除的次数

### TASK-P07-011 管理后台 API

- [x] `GET /api/v1/routing/decisions?request_id=xxx` — 单条决策详情
- [x] `GET /api/v1/routing/decisions?from=...&to=...` — 批量查询
- [x] `GET /api/v1/routing/strategies` — 当前策略权重
- [ ] `PUT /api/v1/routing/strategies` — 更新策略权重（版本化）

### TASK-P07-012 单元测试

- [x] 复杂度识别测试（简单/中等/复杂 Prompt 各 5 个）
- [x] 能力匹配过滤测试
- [x] 评分算法归一化测试
- [x] 故障转移路径测试（第一候选失败 → 第二候选启用）
- [x] 全候选失败测试
- [x] 预算约束测试（超出预算的模型被排除）

---

## 5. 验收标准

| # | 标准 | 验证 |
|---|---|---|
| 1 | 有合理候选时总能选出最优 | 50 个真实 Prompt 样本，检查路由结果合理性 |
| 2 | 硬约束零违反 | 预算不足时不选超预算模型；隐私任务不选云端模型 |
| 3 | 故障自动切换 | Mock 主模型 503 → 自动调用第二候选并成功 |
| 4 | 决策可追溯 | 任意一条路由决策可查到完整候选 + 评分明细 |
| 5 | 决策耗时 | 路由决策本身耗时 < 50ms（不包括 Provider 调用） |

---

## 6. 与并行阶段的协作

Router 调用以下 Interface（由 Router 定义，各模块实现）：

```go
type ModelQuery interface {
    ListAll(ctx context.Context) ([]ModelInfo, error)
    GetByID(ctx context.Context, modelID string) (*ModelInfo, error)
}

type CostQuery interface {
    PredictCost(ctx context.Context, modelID string, inputTokens int) (*CostPrediction, error)
}

type HealthQuery interface {
    IsHealthy(ctx context.Context, modelID string) (bool, error)
}
```

**Phase 07 开发期间，Model Registry 和 Cost 模块只需实现这些 Interface 即可**，不影响它们内部其他功能的开发进度。

---

## 7. 实现说明（2026-11-19）

已实现并验证（迁移 0008/0009；单测 + PG 集成测试 + httptest 假 Provider 端到端 503 故障转移全部通过）：

- 8 步决策管道、EWMA 延迟、成功率可靠性、四维评分（默认权重 0.4/0.3/0.2/0.1，可经 PUT 调整）、硬约束（预算/窗口/健康/熔断）、候选级决策日志、管理 API。
- 主链路接入：`/v1/chat/completions` `model="auto"`（非流式与流式）；流式在首个 chunk 转发后禁止跨模型切换；切换仅发生在 Provider 可恢复错误（不可用/超时/限流），预算与鉴权错误终止。
- 规格取舍（与本文档差异）：
  - 复杂度等级采用本文 3 级 simple/medium/complex（详细设计文档 MF-06-002 为 0-100 四级，留待后续）。
  - 能力未知的模型（capabilities 未声明）软通过、不硬排除，避免 registry 默认 `'[]'` 时全军覆没。
  - 质量分本期为策略静态 `quality_scores`（缺省 60）；P08 质量引擎上线后改为动态反馈。
  - 隐私硬约束本期未接（预留 Tenant 级扩展位）。
- 未勾选项说明：#005 Ollama GPU 并发估算、#006 任务类型×模型质量、决策计数聚合、策略版本化（draft→publish）均未在本期范围。
- 附带修复（迁移 0009）：`provider_credentials` 补 `UNIQUE(provider_id, credential_type)`，修复 P02 `SetEncryptedSecret` 的 `ON CONFLICT` 无对应约束的隐藏 bug。
