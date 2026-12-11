# 03 AUTO 智能路由使用

`model=auto` 时平台自动决定"这次请求交给哪个模型"。本文说明决策逻辑、调优手段与追溯方法。

## 决策管道（8 步）

```
1 读取路由策略（权重/阈值/候选数）
2 拉取候选模型（model_registry：启用 + active + Provider 启用）
3 识别任务复杂度：trivial / simple / medium / complex，并计算 8 维评分与置信度
4 能力硬过滤：代码/JSON/工具/视觉需求 vs 模型能力标签
5 健康过滤：Provider unhealthy 或熔断 OPEN 的模型出局
6 四维候选评分（0-100）：质量 · 成本 · 延迟 · 可靠性；复杂度评分与置信度参与权重调整，complex 可事前升云
7 加权排序，取 Top-N（N = max_candidates，默认 3）
8 落决策日志（完整候选、过滤原因、逐项得分、耗时）
```

### 复杂度识别（5 信号计数法）

| 信号 | 判定依据 |
|---|---|
| 长 Prompt | 输入 ≥ 1000 token |
| 代码请求 | 代码围栏、`func/class/def/import/function/代码` 等特征 |
| 多步骤 | `1. 2. 3.` 枚举行 ≥2，或「步骤/一步步/step by step」 |
| JSON 输出要求 | 出现 `json` / `schema` |
| 工具调用 | 请求携带 `tools` |

0 信号 = trivial，1 = simple，2 = medium，3+ = complex。复杂度影响：预期输出 Token 估算（默认 trivial 80 / simple 200 / medium 500 / complex 1500）→ 成本预估与上下文窗口约束。

此外还会输出 8 维复杂度分（步骤数、推理、约束、输入、领域、输出、上下文、精确性）与置信度；它们不替代上面的等级映射，而是参与路由权重调整：分数与置信度越高，质量/可靠性偏置越强；complex 等级可触发事前升云。低置信度时更依赖显式能力需求，避免凭文本长度误判。

### 评分公式（默认权重）

```
final = 0.4×quality + 0.3×cost + 0.2×latency + 0.1×reliability
```

| 维度 | 数据来源 |
|---|---|
| quality | 质量引擎历史均分（≥5 样本时）→ 策略静态分 → 默认 60 |
| cost | 输入 token 实测 + 复杂度预期输出，按价格表 per-1k 计算；候选间反向归一（越便宜分越高） |
| latency | 每模型最近调用延迟 EWMA；冷启动用策略默认值（2000ms） |
| reliability | 最近调用成功率；冷启动 100 |

### 硬约束（一票否决，不可关闭）

- **上下文窗口**：`输入 token + 预期输出 ≤ context_window`，超出报 `context_window_exceeded:...`
- **预算**：Cost 预估 × Budget 检查，超限报 `budget_exceeded`
- **Provider 健康 / 熔断**：`provider_unhealthy` / `circuit_open`
- **能力**：请求需要 JSON 而模型未声明 `supports_json_output` → `capability_missing:...`
  - 特例：capabilities 为空（未声明）的模型视为"未知"，软通过不误杀。

## 调优：路由策略

后台「路由策略」页可视化调整，或 API：

```bash
curl -X PUT http://<host>/api/v1/routing/strategies/<id> \
  -H "Authorization: Bearer <JWT>" -H "Content-Type: application/json" \
  -d '{
    "weights": {"quality": 0.5, "cost": 0.2, "latency": 0.2, "reliability": 0.1},
    "expected_output_tokens": {"trivial": 80, "simple": 200, "medium": 500, "complex": 1500},
    "latency_cold_start_ms": 2000,
    "max_candidates": 3,
    "enabled": true
  }'
```

规则：权重每项 ≥0 且**和必须为 1**（否则 400）；max_candidates 1–10。PUT 只保存为 draft，**不会立即影响路由**；必须调用 `POST /api/v1/routing/strategies/<id>/publish` 发布该版本才生效（后台策略页的「保存并发布」按钮在保存后自动完成这一步，所以页面上看到的仍是保存即生效）。发布会把旧生效版本归档，决策日志会记录所用策略版本，便于回滚。

常用策略倾向：
- 更在意质量：quality 提到 0.5~0.6（配合质量引擎历史数据效果好）
- 更省钱：cost 权重 0.5+，把 reliability 压低
- 追求响应速度：latency 0.3+

## 失败与转移行为

| 场景 | 行为 |
|---|---|
| 候选 Provider 503/超时/限流 | 自动切换下一候选（call_type=retry），最多 max_candidates 次 |
| 预算 402 / 鉴权失败 / 参数错误 | 立即终止，不转移（换模型也无法解决） |
| 质量不合格（STRUCTURE/RULE/CODE/SEMANTIC 四类） | 升级下一候选重做一次（call_type=upgrade，最多 1 次） |
| 流式已输出后失败 | 不跨模型拼接，直接终止 |
| 全部候选失败 | 返回最后一个 Provider 错误 |

无任何候选通过：400 `NO_CANDIDATE_MODEL`（决策日志仍会写明每个候选被排除的原因，先查日志）。
策略 `enabled=false`：403→503 `ROUTING_DISABLED`（auto 请求全部拒绝，显式模型不受影响）。

## 追溯每一次决策

```bash
# 列表（可按模型/时间/request_record_id 过滤）
curl "http://<host>/api/v1/routing/decisions?limit=10&model_id=<uuid>" -H "Authorization: Bearer <JWT>"

# 单条详情：candidates 内含每个模型的四维得分或排除原因
curl http://<host>/api/v1/routing/decisions/<id> -H "Authorization: Bearer <JWT>"
```

后台「路由决策」页同数据可视化版（候选评分条形图 + 选中高亮）。决策日志保留 180 天（v1.0 未开自动清理，磁盘敏感环境按需归档）。

## 使用建议

1. 先接入 ≥2 个价格/能力有差异的模型，AUTO 才有选择空间。
2. 给模型标注 capabilities（后台模型编辑页），复杂任务路由精度显著提升。
3. 开启质量引擎（默认开），跑一段时间后 quality 维度会从静态 60 进化为真实历史分。
4. 观察 `modelflow_warnings` 与决策日志一周，再按实际成本曲线调权重。
