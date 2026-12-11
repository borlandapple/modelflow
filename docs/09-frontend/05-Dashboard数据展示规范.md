# MF-09-004 前端 Dashboard 与数据可视化设计说明书

**文档编号：** MF-09-004  
**文档名称：** 前端 Dashboard 与数据可视化设计说明书  
**项目名称：** ModelFlow AI  
**版本：** V1.0  
**文档类型：** 前端详细设计说明书  
**技术栈：** Vue 3 + TypeScript + ECharts + Element Plus  
**适用范围：** 管理后台 Dashboard、成本分析、Usage 分析、模型分析、质量分析、路由分析、Provider 监控  
**文档状态：** 开发基线

---

# 1. 文档概述

## 1.1 编写目的

本文档用于规范 ModelFlow AI 前端 Dashboard 和数据可视化功能的设计、开发与验收。

Dashboard 是用户了解系统运行情况、模型调用成本、Prompt 优化效果和路由策略收益的主要入口。

本设计重点解决以下问题：

1. 如何展示系统总体运行状态。
2. 如何展示模型调用量、Token 使用量和费用。
3. 如何分析模型和 Provider 的成本差异。
4. 如何展示 Prompt 优化的真实收益。
5. 如何分析 AUTO 路由策略的效果。
6. 如何展示质量评估结果。
7. 如何监控 Provider 健康状态。
8. 如何展示单位有效任务成本。
9. 如何避免统计口径不一致造成错误决策。
10. 如何保证 Dashboard 的数据准确性、可追溯性和可解释性。

## 1.2 产品设计原则

Dashboard 必须遵循以下原则：

- 业务指标优先于装饰性图表。
- 实际账本数据优先于预测数据。
- 实际质量结果优先于模型自评。
- 单位有效任务成本优先于单纯 Token 价格。
- 成本降低必须同时观察质量和任务完成率。
- 未知费用不能显示为零。
- 估算数据必须明确标记。
- 部分数据不能显示成完整数据。
- 所有图表必须能够追溯到明确的指标定义。
- 所有业务数据必须遵循租户权限和数据访问范围。

## 1.3 技术选型

| 技术 | 用途 | 说明 |
|---|---|---|
| Vue 3 | 前端框架 | Composition API |
| TypeScript | 类型系统 | strict 模式 |
| ECharts | 图表引擎 | 折线图、柱状图、饼图、散点图 |
| Element Plus | UI 组件 | 卡片、选择器、日期范围 |
| Pinia | 状态管理 | Dashboard 筛选和偏好 |
| Vue Router | 页面路由 | 页面导航和权限 |
| Axios | HTTP 请求 | 统一 API Client |
| Day.js | 日期处理 | 时间范围和时区转换 |

第一阶段统一使用 ECharts，不建议同时引入多个图表库。

---

# 2. Dashboard 总体规划

## 2.1 页面结构

Dashboard 采用模块化布局。

```text
Dashboard
│
├── GlobalFilter
│   ├── 时间范围
│   ├── Provider
│   ├── Model
│   ├── Tenant
│   └── 自动刷新
│
├── SystemOverview
│   ├── 总调用量
│   ├── 总成本
│   ├── 总 Token
│   ├── 有效任务数
│   ├── 单位有效任务成本
│   └── 质量通过率
│
├── CostOverview
│   ├── 成本趋势
│   ├── 成本构成
│   └── Provider 成本排行
│
├── UsageOverview
│   ├── Token 趋势
│   ├── 输入输出 Token
│   └── 模型调用分布
│
├── QualityOverview
│   ├── 质量通过率
│   ├── 失败分类
│   └── 质量变化趋势
│
├── RouterOverview
│   ├── 路由分布
│   ├── 模型选择分布
│   └── 故障转移与升级
│
├── PromptOptimizationOverview
│   ├── 优化请求量
│   ├── Token 变化
│   ├── 优化成本
│   └── 实际收益
│
└── ProviderHealthOverview
    ├── Provider 状态
    ├── 延迟
    ├── 错误率
    └── 可用性
```

## 2.2 Dashboard 页面分层

建议采用三个层次：

| 层次 | 页面 | 主要目标 |
|---|---|---|
| L1 | 总览 Dashboard | 快速了解系统运行状态和经营指标 |
| L2 | 专项分析页面 | 成本、Usage、质量、路由和优化收益分析 |
| L3 | 详情页面 | 单个请求、模型、Provider、任务和账本追踪 |

总览页面不承担全部详细分析功能。

每张图表必须支持跳转到对应的专项分析页面，并自动携带必要筛选条件。

## 2.3 页面布局

建议采用以下布局：

```text
┌─────────────────────────────────────────────────────────┐
│ ModelFlow AI Dashboard                                  │
│ 时间范围 | Provider | Model | 刷新时间                  │
├──────────┬──────────┬──────────┬──────────┬──────────────┤
│ 总调用量 │ 总成本   │ 总Token  │ 有效任务 │ 单位有效成本 │
├──────────┴──────────┴──────────┴──────────┴──────────────┤
│ 成本趋势                       │ Token 使用趋势           │
├────────────────────────────────┼─────────────────────────┤
│ Provider 成本排行              │ 模型调用分布             │
├────────────────────────────────┼─────────────────────────┤
│ 质量通过率                     │ 路由策略分布             │
├────────────────────────────────┼─────────────────────────┤
│ Prompt 优化收益                │ Provider 健康状态        │
└────────────────────────────────┴─────────────────────────┘
```

布局要求：

- 桌面端优先。
- 支持卡片自适应。
- 图表容器宽度变化时自动 resize。
- 不允许图表溢出卡片。
- 不同指标使用一致的单位和格式。
- 用户可以根据权限看到不同的指标模块。

---

# 3. Dashboard 全局筛选器

## 3.1 筛选器组成

全局筛选器包括：

| 筛选项 | 类型 | 默认值 |
|---|---|---|
| 时间范围 | 日期范围 | 最近 24 小时 |
| Provider | 多选 | 全部 |
| Model | 多选 | 全部 |
| Tenant | 单选或多选 | 当前授权范围 |
| Task Type | 多选 | 全部 |
| 调用类型 | 多选 | 全部 |
| 成本币种 | 单选 | 系统默认币种 |
| 数据精度 | 多选 | 全部 |

调用类型可区分：

- 用户请求。
- Prompt 优化器调用。
- Judge 评估调用。
- 上下文摘要调用。
- Retry 调用。
- Failover 调用。
- Quality Escalation 调用。

默认筛选条件不能造成用户误认为只统计用户请求，而忽略内部优化和评估成本。

## 3.2 时间范围

预设选项：

- 最近 1 小时。
- 最近 6 小时。
- 最近 24 小时。
- 最近 7 天。
- 最近 30 天。
- 本周。
- 本月。
- 自定义时间范围。

时间范围必须支持：

- 开始时间。
- 结束时间。
- 用户时区。
- 后端 UTC 时间转换。
- 合法范围校验。

不得默认查询无限历史数据。

## 3.3 筛选联动

全局筛选变化后：

1. 更新筛选状态。
2. 重置受影响图表的分页或分组状态。
3. 取消旧请求或忽略过期响应。
4. 重新获取各模块数据。
5. 更新数据时间和完整性状态。

不同图表如果有独立筛选条件，必须明确展示独立筛选条件，不能让用户误以为它们完全遵循全局筛选。

## 3.4 筛选状态管理

建议类型：

```typescript
export interface DashboardFilter {
  startTime: string
  endTime: string
  timezone: string
  providerIds: string[]
  modelIds: string[]
  tenantIds: string[]
  taskTypes: string[]
  purposes: string[]
  currency: string
  accuracyLevels: string[]
}
```

筛选状态可以同步到 URL Query，但不得把 Secret、Prompt 原文或其他敏感数据放入 URL。

## 3.5 数据刷新

建议支持：

- 手动刷新。
- 自动刷新。
- 暂停自动刷新。
- 显示最后更新时间。

自动刷新周期建议：

| 数据类型 | 建议刷新周期 |
|---|---|
| Provider 健康状态 | 15-30 秒 |
| 实时调用量 | 30-60 秒 |
| Token 趋势 | 1-5 分钟 |
| 成本趋势 | 1-5 分钟 |
| 质量统计 | 1-5 分钟 |
| 优化收益 | 5-15 分钟 |
| 历史分析 | 按需刷新 |

以上仅为前端建议，最终刷新频率由后端查询能力和数据更新机制共同决定。

页面不可见时可以暂停自动刷新。

---

# 4. 核心指标体系

Dashboard 必须使用统一指标定义，禁止不同页面自行计算相同指标却产生不同结果。

## 4.1 指标分组

| 分组 | 指标内容 |
|---|---|
| 请求指标 | 总请求量、成功量、失败量、取消量 |
| 任务指标 | 有效任务数、成功任务数、任务完成率 |
| Token 指标 | 输入、输出、缓存、推理 Token |
| 成本指标 | 总成本、云端成本、本地资源成本 |
| 质量指标 | 通过率、失败率、警告率、不确定率 |
| 路由指标 | 模型分布、路由成功率、升级率 |
| Prompt 指标 | 优化次数、Token 变化、优化成本 |
| Provider 指标 | 健康状态、延迟、错误率 |
| 资源指标 | CPU、GPU、内存、资源成本 |

## 4.2 总请求量

定义：

```text
total_requests = 指定时间范围内的逻辑请求数量
```

必须明确统计的是逻辑请求还是模型 Attempt。

一个逻辑请求可能产生多个模型调用，不能直接把所有 Attempt 数量当作请求量。

建议同时展示：

- 逻辑请求数。
- 模型 Attempt 数。
- 平均 Attempt 数/请求。

## 4.3 总成本

定义：

```text
total_cost = Σ 有效 Cost Ledger 成本分项
```

统计要求：

- 包含所有实际发生的模型调用费用。
- 包含 Prompt 优化器成本。
- 包含 Judge 评估成本。
- 包含 Retry、Failover 和 Quality Escalation 成本。
- 包含本地资源成本。
- 包含已确认的调整和冲正。
- 不把未知费用默认作为零。
- 多币种必须使用明确的汇率快照换算。

必须展示：

- 已确认成本。
- 估算成本。
- 未知或待对账成本。
- 数据完整性状态。

## 4.4 Token 总量

定义：

```text
total_tokens = input_tokens + output_tokens
```

但应遵循 Usage Ledger 的字段语义，避免重复计算缓存 Token、工具 Schema Token 和推理 Token。

展示维度：

- 输入 Token。
- 输出 Token。
- 缓存读取 Token。
- 缓存写入 Token。
- 推理 Token。
- 多模态用量。

不同 Provider 的多模态计费单位可能不同，无法统一换算时应保留原始单位，不能伪造 Token 数。

## 4.5 有效任务数

有效任务数必须来自明确的业务成功判定。

不能使用以下条件直接认定有效任务：

- HTTP 200。
- Provider 返回正常。
- 模型输出非空。
- 请求已经完成。
- 模型自评通过。

建议采用：

```text
effective_task =
  任务完成状态符合业务成功条件
  AND Quality 结果满足有效质量门槛
  AND 不存在未解决的关键失败
```

部分业务需要人工确认时，应单独标记人工确认状态。

有效任务口径应与 MF-08-004 的成本收益分析定义保持一致。

## 4.6 单位有效任务成本

核心指标：

```text
unit_cost_per_effective_task =
  指定范围内任务总成本
  /
  有效任务数
```

统计要求：

- 分子包含有效和无效任务产生的全部相关成本。
- 不能只计算成功 Attempt 的成本。
- 必须纳入重试、升级、Prompt 优化和 Judge 成本。
- 未知成本必须单独标记。
- 有效任务数为零时显示 N/A，不显示零。
- 多币种使用统一报表币种。

这是 ModelFlow AI 判断系统优化是否真正产生价值的重要指标。

## 4.7 质量通过率

```text
quality_pass_rate =
  Quality passed 的已评估任务数
  /
  已完成质量评估的任务数
```

需要同时展示：

- Passed。
- Warning。
- Failed。
- Inconclusive。
- Pending。

未评估任务不能默认算作通过。

## 4.8 成本节省率

```text
cost_saving =
  baseline_expected_cost - actual_total_cost
```

```text
saving_rate =
  cost_saving / baseline_expected_cost
```

前提：

- 基线必须有效。
- 基线成本必须大于零。
- 对比任务必须具备可比性。
- 必须扣除优化器和额外评估成本。
- 必须检查质量非劣和任务完成率。

没有可靠基线时显示“暂无可验证收益”，不得用模型预测值直接宣称节省。

---

# 5. 系统总览 Dashboard

## 5.1 核心指标卡片

建议展示六个核心指标：

| 指标 | 展示内容 | 说明 |
|---|---|---|
| 总调用量 | 请求数量 | 逻辑请求数 |
| 总成本 | 金额 | 已确认成本及未知成本提示 |
| Token 使用量 | Token 数 | 输入 + 输出 |
| 有效任务数 | 任务数量 | 业务成功且满足质量门槛 |
| 单位有效任务成本 | 金额/任务 | 核心经营指标 |
| 质量通过率 | 百分比 | 已完成评估的任务 |

每个指标卡片应支持：

- 当前值。
- 对比上一周期变化。
- 单位。
- 数据更新时间。
- 数据精度或完整性提示。
- 点击进入专项分析页面。

## 5.2 指标卡片数据结构

```typescript
export interface MetricCardData {
  key: string
  title: string
  value: string | number | null
  unit?: string
  change?: number
  changeType?: 'increase' | 'decrease' | 'neutral'
  comparisonLabel?: string
  status: 'normal' | 'partial' | 'stale' | 'unknown'
  updatedAt?: string
  description?: string
}
```

注意：

成本增加通常是负面变化，质量通过率提高通常是正面变化，不能统一使用“增加为绿色”的规则。

## 5.3 趋势对比

默认对比上一相同长度时间窗口。

例如：

当前周期：最近 7 天。

对比周期：此前 7 天。

必须保证：

- 时间范围相同。
- 时区口径一致。
- 统计维度一致。
- 数据完整性状态可比较。

如果当前周期尚未结束，应明确标注“进行中周期”，避免和完整历史周期直接比较。

---

# 6. 成本分析可视化

## 6.1 成本趋势图

图表类型：折线图或面积图。

展示：

- 总成本。
- 云端成本。
- 本地资源成本。
- Prompt 优化成本。
- Judge 成本。
- 重试与升级成本。

建议使用堆叠面积图展示成本构成，必要时提供独立折线视图。

要求：

- 支持小时、天、周、月聚合。
- 支持 Provider 筛选。
- 支持 Model 筛选。
- 支持任务类型筛选。
- 支持币种切换。
- 支持点击时间点查看明细。

## 6.2 成本构成图

图表类型：环形图。

成本分类：

```text
总成本
├── 用户任务模型调用
├── Prompt 优化器
├── Judge 评估
├── Retry
├── Failover
├── Quality Escalation
└── 本地资源成本
```

未知成本应独立展示，不能混入已确认成本分类后消失。

## 6.3 Provider 成本排行

图表类型：横向柱状图。

展示：

- Provider 名称。
- 总成本。
- 请求数。
- Token 使用量。
- 有效任务数。
- 单位有效任务成本。
- 质量通过率。

排序方式：

- 总成本。
- 单位有效任务成本。
- 有效任务数量。
- 请求数量。

注意：单纯总成本最低不代表 Provider 最经济，必须结合质量和有效任务数量。

## 6.4 模型成本比较

支持模型之间的横向比较：

| 指标 | Model A | Model B |
|---|---:|---:|
| 请求量 | 后端统计 | 后端统计 |
| 平均输入 Token | 后端统计 | 后端统计 |
| 平均输出 Token | 后端统计 | 后端统计 |
| 总成本 | 后端统计 | 后端统计 |
| 单位有效任务成本 | 后端统计 | 后端统计 |
| 质量通过率 | 后端统计 | 后端统计 |
| P95 延迟 | 后端统计 | 后端统计 |

必须允许用户按照任务类型筛选，避免将不同任务难度的模型直接比较。

## 6.5 成本异常分析

建议展示：

- 成本突然增长。
- 单位有效任务成本增长。
- 某 Provider 成本占比异常。
- 重试成本上升。
- Judge 成本过高。
- 未知费用比例上升。
- 本地资源成本异常。

异常阈值由后端配置或监控规则提供，前端负责展示，不自行认定真实告警。

---

# 7. Token 与 Usage 可视化

## 7.1 Token 趋势

图表类型：堆叠柱状图或折线图。

维度：

- Input Tokens。
- Output Tokens。
- Cached Input Tokens。
- Reasoning Tokens。

缓存 Token 的展示必须遵循后端 Usage 字段定义，避免把缓存 Token 作为额外 Token 重复相加。

## 7.2 Token 精度分布

展示：

| 来源 | 含义 |
|---|---|
| Provider Reported | Provider 返回 |
| Tokenizer Estimated | 专属 Tokenizer 估算 |
| Heuristic Estimated | 通用启发式估算 |
| Unknown | 无法确定 |

建议使用环形图和占比指标卡片。

需要展示估算比例：

```text
estimated_usage_ratio =
  估算 Usage 记录数
  /
  全部 Usage 记录数
```

该指标是数据质量指标，不代表模型调用质量。

## 7.3 模型 Usage 分布

展示：

- 模型调用次数。
- 输入 Token。
- 输出 Token。
- 缓存 Token。
- 平均 Token/请求。
- 模型调用占比。

支持切换按调用量或 Token 数统计。

## 7.4 多模态 Usage

对于图像、音频和视频等使用量：

- 展示 Provider 原始计量单位。
- 展示模型和 Provider。
- 展示时长、帧数、图片数量等适用字段。
- 如果存在统一 Token 等价值，可以作为独立估算字段展示。
- 不允许把无法换算的数据伪装成 Token 数。

---

# 8. Prompt 优化收益可视化

这是 ModelFlow AI 的核心差异化分析页面之一。

## 8.1 总体指标

建议展示：

- Prompt 优化请求数。
- 优化成功数。
- 优化失败数。
- 优化回滚数。
- 原始 Token 总量。
- 优化后 Token 总量。
- Token 变化比例。
- 优化器自身成本。
- 优化后任务总成本。
- 实际可验证节省金额。
- 质量通过率变化。

## 8.2 优化前后 Token 对比

图表类型：分组柱状图。

对比：

- 原始 Prompt Token。
- 优化后 Prompt Token。
- 上下文压缩 Token。
- 最终请求 Token。

注意区分单次优化结果和完整任务调用过程。

## 8.3 优化收益瀑布图

建议展示：

```text
原始方案预计成本
       |
       v
优化后生成成本变化
       |
       v
Prompt 优化器额外成本
       |
       v
Judge 评估额外成本
       |
       v
重试与质量升级成本
       |
       v
本地资源成本变化
       |
       v
最终实际成本差额
```

实际数据必须来自成本账本和可比较基线。

## 8.4 优化质量对比

至少展示：

- 优化前质量通过率。
- 优化后质量通过率。
- 任务完成率。
- 严重失败率。
- 人工确认比例。

如果成本下降但质量明显下降，应显示“成本下降但质量存在退化风险”，不能将其标记为有效收益。

## 8.5 A/B 实验分析

支持：

- 原始 Prompt 组。
- 优化 Prompt 组。
- 随机分流比例。
- 样本数量。
- 实验开始时间。
- 实验结束时间。
- 质量差异。
- 成本差异。
- 延迟差异。
- 置信区间。

只有在实验条件可比且样本量足够时，才能给出相对可信的优化收益结论。

样本不足时显示“样本不足，暂不下结论”。

---

# 9. AUTO 路由分析可视化

## 9.1 路由分布

图表类型：环形图或柱状图。

展示：

- 各模型被选中次数。
- 各 Provider 被选中次数。
- 本地模型调用比例。
- 云端模型调用比例。
- 不同任务类型的模型分布。

本地调用比例只描述调用分布，不代表本地方案必然更经济。

## 9.2 路由评分分布

展示各模型的评分维度：

- Capability Fit。
- Historical Quality。
- Cost Efficiency。
- Latency。
- Reliability。

建议使用雷达图或横向分组柱状图。

必须展示评分策略版本和权重。

不得将缺失维度自动补为 0 后误导用户。

## 9.3 候选过滤统计

展示：

- 初始候选数。
- 能力不满足数量。
- Provider 不健康数量。
- 上下文窗口不足数量。
- 隐私策略不允许数量。
- 预算不足数量。
- 权限不满足数量。
- 最终可选候选数。

点击过滤原因应进入路由决策详情。

## 9.4 故障转移与质量升级

展示：

- Retry 次数。
- Failover 次数。
- Quality Escalation 次数。
- 各原因占比。
- 成功恢复次数。
- 恢复后质量通过率。
- 额外成本。

必须区分：

- 请求重试。
- Provider 故障转移。
- 质量升级。

三者不能合并成一个笼统的“重试次数”。

## 9.5 路由收益分析

对比不同策略：

| 指标 | Strategy A | Strategy B |
|---|---:|---:|
| 总成本 | 统计值 | 统计值 |
| 有效任务数 | 统计值 | 统计值 |
| 单位有效任务成本 | 统计值 | 统计值 |
| 质量通过率 | 统计值 | 统计值 |
| P95 延迟 | 统计值 | 统计值 |
| 故障转移率 | 统计值 | 统计值 |

支持策略版本和时间窗口比较。

---

# 10. Quality 质量分析可视化

## 10.1 质量状态分布

图表类型：环形图。

状态：

- Passed。
- Warning。
- Failed。
- Inconclusive。
- Pending。

展示数量和占比。

## 10.2 质量趋势

图表类型：折线图。

展示：

- 质量通过率。
- 质量失败率。
- Warning 比例。
- Inconclusive 比例。

统计口径必须统一，未评估任务不能进入已评估任务的分母。

## 10.3 质量失败原因

图表类型：横向柱状图。

建议分类：

- invalid_json。
- schema_violation。
- task_incomplete。
- constraint_violation。
- semantic_quality_low。
- safety_violation。
- truncated_output。
- tool_call_schema_violation。
- factual_support_insufficient。
- evaluation_inconclusive。

实际原因码应来自后端统一枚举。

## 10.4 质量与成本关系

建议使用散点图。

横轴：单位有效任务成本。

纵轴：质量通过率。

每个点代表一个模型或路由策略。

用途：

帮助用户识别：

- 成本低但质量差的方案。
- 成本高但质量提升有限的方案。
- 成本和质量均较优的方案。

散点图必须标明样本数量和时间范围。

---

# 11. Provider 健康状态可视化

## 11.1 Provider 状态列表

展示：

- Provider 名称。
- 类型。
- 启用状态。
- 健康状态。
- 最近检查时间。
- 平均延迟。
- P95 延迟。
- 错误率。
- 当前熔断状态。

配置启用状态和健康状态必须分开展示。

## 11.2 延迟趋势

图表类型：折线图。

展示：

- TTFT。
- 总响应时间。
- Provider 请求耗时。
- P50。
- P95。

不能将 TTFT 和总响应时间混为同一指标。

## 11.3 错误率趋势

图表类型：折线图。

错误分类：

- Timeout。
- Rate Limit。
- Authentication。
- Provider Unavailable。
- Invalid Request。
- Network Error。
- Unknown Error。

统计错误率时必须明确分母是请求数还是 Attempt 数。

## 11.4 熔断状态

展示：

- Closed。
- Open。
- Half Open。

状态更新时间由后端提供。

前端不自行执行熔断判断。

---

# 12. 系统资源监控可视化

本地 Ollama 和其他本地模型服务需要监控资源使用情况。

## 12.1 资源指标

建议支持：

- CPU 使用率。
- GPU 使用率。
- GPU 显存。
- 系统内存。
- 模型加载状态。
- 模型推理耗时。
- 并发请求数。
- 队列等待时间。
- 本地资源成本。

## 12.2 资源成本

本地模型不能被视为零成本。

建议展示：

```text
本地模型资源成本 =
  CPU 成本
  + GPU 成本
  + 内存成本
  + 电力成本
  + 硬件折旧
  + 运维成本分摊
```

具体成本应由后端资源计量和 Cost 模块提供。

## 12.3 资源监控边界

前端只负责展示资源数据。

资源采集、资源分摊和资源成本计算由后端完成。

如果当前部署环境不支持 GPU 监控，应显示“不支持”或“暂无数据”，不能显示为 0%。

---

# 13. 图表组件设计规范

## 13.1 组件目录

```text
src/
├── components/
│   └── charts/
│       ├── ChartContainer/
│       ├── LineChart/
│       ├── BarChart/
│       ├── StackedBarChart/
│       ├── PieChart/
│       ├── ScatterChart/
│       ├── RadarChart/
│       ├── WaterfallChart/
│       └── HeatmapChart/
│
├── views/
│   └── dashboard/
│       ├── index.vue
│       ├── components/
│       │   ├── GlobalFilter.vue
│       │   ├── MetricCard.vue
│       │   ├── CostOverview.vue
│       │   ├── UsageOverview.vue
│       │   ├── QualityOverview.vue
│       │   ├── RouterOverview.vue
│       │   ├── PromptOptimizationOverview.vue
│       │   └── ProviderHealthOverview.vue
│       │
│       └── composables/
│           └── useDashboard.ts
│
└── services/
    └── modules/
        └── dashboard.ts
```

## 13.2 ChartContainer

所有图表必须使用统一容器。

功能：

- 标题。
- 描述。
- 时间范围说明。
- 加载状态。
- 空状态。
- 错误状态。
- 刷新按钮。
- 更多操作。
- 图表插槽。

建议 Props：

```typescript
export interface ChartContainerProps {
  title: string
  description?: string
  loading?: boolean
  error?: boolean
  empty?: boolean
  updatedAt?: string
  minHeight?: number
}
```

## 13.3 图表通用接口

```typescript
export interface BaseChartProps<T> {
  data: T[]
  loading?: boolean
  height?: number | string
  emptyText?: string
  animation?: boolean
  legend?: boolean
  tooltip?: boolean
}
```

## 13.4 图表生命周期

要求：

1. 组件挂载时初始化 ECharts。
2. 数据变化时更新 option。
3. 容器大小变化时调用 resize。
4. 组件卸载时 dispose。
5. 不允许重复初始化导致内存泄漏。
6. 图表数据变化不能重复绑定事件。
7. 图表错误不能影响整个 Dashboard。

建议使用 ResizeObserver 监听容器变化。

## 13.5 图表配色

统一定义语义色：

```typescript
export const chartColors = {
  primary: '#409EFF',
  success: '#67C23A',
  warning: '#E6A23C',
  danger: '#F56C6C',
  info: '#909399'
}
```

要求：

- 成本、质量、状态使用一致的语义颜色。
- 同一指标跨页面保持相同颜色。
- 不允许每个页面独立随意定义。
- 不能只通过颜色传达信息。
- 暗色主题需要单独验证图表对比度。

## 13.6 图表数据格式

建议统一使用：

```typescript
export interface TimeSeriesPoint {
  timestamp: string
  value: number | null
}

export interface TimeSeriesSeries {
  key: string
  name: string
  unit?: string
  data: TimeSeriesPoint[]
}
```

缺失数据使用 null，不得自动补零。

只有后端明确说明该时间桶的真实数值为零时，才允许显示零。

---

# 14. Dashboard API 数据契约

## 14.1 API 设计原则

Dashboard 不允许前端通过大量基础 API 自行聚合所有指标。

建议后端提供专门的统计聚合 API。

原因：

- 避免大量请求。
- 保证指标口径统一。
- 减少前端计算错误。
- 便于缓存。
- 便于数据权限控制。
- 便于未来引入物化视图或分析数据库。

前端只负责展示和轻量转换。

## 14.2 总览 API

```http
GET /api/v1/dashboard/overview
```

请求参数：

```json
{
  "start_time": "2026-11-15T00:00:00Z",
  "end_time": "2026-11-16T00:00:00Z",
  "timezone": "Asia/Shanghai",
  "provider_ids": [],
  "model_ids": [],
  "currency": "USD"
}
```

响应建议：

```json
{
  "data": {
    "request_count": 12000,
    "attempt_count": 14500,
    "total_tokens": 25000000,
    "effective_tasks": 9000,
    "total_cost": "125.450000",
    "unknown_cost_count": 12,
    "unit_cost_per_effective_task": "0.013939",
    "quality_pass_rate": 0.96
  },
  "meta": {
    "currency": "USD",
    "generated_at": "2026-11-16T00:05:00Z",
    "data_status": "partial",
    "calculation_version": "v1"
  }
}
```

以上数值仅为接口结构示例，不代表真实业务数据。

## 14.3 成本趋势 API

```http
GET /api/v1/dashboard/cost-trend
```

参数：

- start_time。
- end_time。
- interval。
- provider_ids。
- model_ids。
- currency。
- purposes。

返回：

- 时间桶。
- 成本总额。
- 成本分项。
- 未知成本数量。
- 数据完整性状态。

## 14.4 Usage 趋势 API

```http
GET /api/v1/dashboard/usage-trend
```

返回：

- Input Tokens。
- Output Tokens。
- Cached Tokens。
- Reasoning Tokens。
- 多模态用量。
- Usage 精度分布。

## 14.5 质量分析 API

```http
GET /api/v1/dashboard/quality
```

返回：

- 评估总数。
- Passed。
- Warning。
- Failed。
- Inconclusive。
- 失败原因分布。
- 质量趋势。

## 14.6 路由分析 API

```http
GET /api/v1/dashboard/router
```

返回：

- 模型选择分布。
- Provider 选择分布。
- 候选过滤分布。
- 故障转移次数。
- Retry 次数。
- Quality Escalation 次数。
- 路由策略版本。

## 14.7 Prompt 优化收益 API

```http
GET /api/v1/dashboard/prompt-optimization
```

返回：

- 优化次数。
- 优化成功率。
- 原始 Token。
- 优化后 Token。
- 优化器成本。
- 实际调用总成本。
- 对比基线。
- 节省金额。
- 节省比例。
- 质量变化。
- 数据可信度状态。

## 14.8 Provider 健康 API

```http
GET /api/v1/dashboard/provider-health
```

返回：

- Provider 状态。
- 最近健康检查时间。
- 平均延迟。
- P95 延迟。
- 错误率。
- 熔断状态。
- 可用能力信息。

## 14.9 统一响应元数据

所有 Dashboard API 建议统一返回：

```typescript
export interface DashboardMeta {
  generatedAt: string
  dataStatus: 'complete' | 'partial' | 'stale' | 'unknown'
  calculationVersion: string
  currency?: string
  timezone?: string
  watermark?: string
}
```

数据状态必须由后端提供。

---

# 15. 数据完整性与可信度设计

## 15.1 数据状态

所有统计模块统一支持：

| 状态 | 含义 |
|---|---|
| complete | 当前统计范围内数据完整 |
| partial | 部分数据尚未到达或处理完成 |
| stale | 数据超过预期更新时间 |
| unknown | 无法确认数据完整性 |

## 15.2 未知数据处理

以下情况不能显示为零：

- Provider Usage 未返回。
- Cost 尚未完成对账。
- 多模态计费无法换算。
- Provider 状态未知。
- 历史质量数据缺失。
- 当前时间桶尚未结束。
- 本地资源计量未接入。

建议显示：

- 未知。
- 待对账。
- 暂无数据。
- 暂不支持。
- 数据不完整。

## 15.3 迟到数据

成本和 Usage 可能存在迟到数据。

Dashboard 应允许后端返回：

- 当前聚合时间。
- 最新账本水位线。
- 最近一次数据刷新时间。
- 当前统计是否最终确认。

历史数据补录后，聚合结果可能变化。

前端应以最新后端聚合结果为准，不能自行保留旧结果作为最终值。

## 15.4 指标口径版本

重要指标应提供计算版本。

例如：

```text
calculation_version = v1
```

当成本归因、有效任务定义或质量统计口径发生变化时，应由后端升级计算版本，并提供相应说明。

避免历史数据因为统计口径改变而无法解释。

---

# 16. 数据权限与安全

## 16.1 权限控制

Dashboard 模块建议权限：

```text
dashboard:view
dashboard:cost:view
dashboard:usage:view
dashboard:quality:view
dashboard:router:view
dashboard:provider:view
dashboard:optimization:view
```

不同角色可以拥有不同的分析权限。

## 16.2 多租户隔离

所有统计 API 必须在后端执行租户权限过滤。

前端传入 tenant_id 不能作为后端数据授权依据。

切换租户时必须清理或刷新：

- Dashboard 数据。
- 图表缓存。
- 筛选条件。
- 模型选择列表。
- Provider 选择列表。

## 16.3 敏感信息

Dashboard 不展示：

- 明文 API Key。
- Provider Secret。
- 用户密码。
- 未授权访问的原始 Prompt。
- 未授权访问的完整模型请求和响应。
- 内部系统连接信息。

请求详情应通过独立权限接口获取，并遵循敏感数据访问审计要求。

## 16.4 缓存隔离

Dashboard 缓存 Key 至少应考虑：

- Tenant。
- 用户授权范围。
- 时间范围。
- Provider。
- Model。
- Task Type。
- Currency。
- Calculation Version。

不得让不同租户共享未经隔离的统计缓存。

---

# 17. 前端性能设计

## 17.1 图表数量控制

首页不应一次性渲染所有历史分析图表。

建议：

- 首页优先展示核心指标。
- 非核心模块可以延迟加载。
- 复杂图表按需初始化。
- 图表离开可视区域时可暂停非必要更新。
- 历史明细使用分页。

## 17.2 大数据量处理

要求：

- 统计聚合由后端完成。
- 时间序列按合理粒度返回。
- 前端不处理数十万条原始账本记录来生成图表。
- 大型表格使用分页或虚拟滚动。
- 图表数据应控制在合理点数范围。

## 17.3 请求并发

首页可以并行请求独立模块，但必须控制并发数量。

建议：

- 总览指标优先加载。
- 成本和 Usage 次优先。
- 质量、路由和 Provider 状态随后加载。
- 低优先级模块延迟加载。

模块失败不能让整个 Dashboard 白屏。

## 17.4 缓存

可对只读 Dashboard 数据进行短时缓存。

要求：

- 缓存时间可配置。
- 数据刷新时正确失效。
- 租户切换时清理。
- 用户退出登录时清理用户范围数据。
- 不能缓存敏感 Prompt 原文。

---

# 18. 测试设计

## 18.1 单元测试

覆盖：

- 指标格式化。
- 金额格式化。
- Token 格式化。
- 时间范围计算。
- 百分比计算。
- 空数据处理。
- unknown 数据处理。
- partial 数据处理。
- 趋势数据转换。
- 图表 option 生成。

## 18.2 图表组件测试

覆盖：

1. 正常数据渲染。
2. 空数据。
3. 加载状态。
4. 错误状态。
5. 容器尺寸变化。
6. 数据刷新。
7. 组件卸载。
8. 图表销毁。
9. 暗色主题。
10. 缺失值显示。

## 18.3 Dashboard 集成测试

覆盖：

1. 默认时间范围。
2. 全局筛选。
3. Provider 筛选。
4. Model 筛选。
5. 时间范围切换。
6. 自动刷新。
7. 手动刷新。
8. 部分模块失败。
9. 多租户切换。
10. 权限差异。
11. URL 筛选状态恢复。
12. 数据完整性提示。

## 18.4 指标语义测试

必须重点验证：

- 总成本包含所有相关 Attempt。
- Prompt 优化成本没有遗漏。
- Judge 成本没有遗漏。
- Retry 和 Failover 成本没有遗漏。
- 本地资源成本没有被当成零。
- Unknown 费用没有被当成零。
- 有效任务数与质量规则一致。
- 单位有效任务成本分母正确。
- 质量通过率分母正确。
- 多币种换算使用正确快照。
- 缓存 Token 没有重复计量。

## 18.5 E2E 测试

至少实现：

**场景一：Dashboard 总览**

登录 → Dashboard → 查看指标卡片 → 切换时间范围 → 验证数据刷新。

**场景二：成本分析**

Dashboard → 点击总成本 → 进入成本分析 → 按 Provider 筛选 → 查看成本趋势。

**场景三：Prompt 优化收益**

Dashboard → Prompt 优化收益 → 查看基线 → 查看优化成本 → 查看质量变化。

**场景四：权限控制**

使用不同权限用户登录 → 查看 Dashboard → 验证无权限模块不显示 → 直接调用 API 验证后端拒绝未授权访问。

---

# 19. 开发实施计划

## Phase 1：Dashboard 基础框架

开发内容：

1. Dashboard 页面骨架。
2. GlobalFilter。
3. MetricCard。
4. ChartContainer。
5. ECharts 初始化与销毁。
6. 全局时间范围。
7. 请求状态管理。
8. Dashboard API Client。

验收：

- 页面布局正常。
- 筛选器可用。
- 核心指标卡片能够展示真实后端数据。
- 加载、错误、空状态完整。
- 页面刷新和请求取消正常。

## Phase 2：核心数据可视化

开发内容：

1. 成本趋势。
2. 成本构成。
3. Provider 成本排行。
4. Token 趋势。
5. 模型调用分布。
6. 质量状态分布。
7. Provider 健康状态。

验收：

- 数据来源明确。
- 指标口径一致。
- 支持筛选。
- 支持图表交互。
- 支持进入详情页面。

## Phase 3：智能优化分析

开发内容：

1. Prompt 优化收益。
2. 路由策略分析。
3. 模型综合评分。
4. 质量失败分析。
5. 单位有效任务成本。
6. 成本与质量关系。
7. A/B 实验分析。

验收：

- 可以比较不同模型和策略。
- 可以展示真实成本和质量。
- 支持基线对比。
- 不会将估算收益展示成实际收益。
- 数据量不足时能够正确提示。

## Phase 4：性能与安全

开发内容：

1. 图表懒加载。
2. 自动刷新。
3. 缓存。
4. 多租户隔离验证。
5. 权限验证。
6. 暗色主题。
7. 响应式。
8. 性能测试。
9. 完整 E2E 测试。

验收：

- 页面不存在明显内存泄漏。
- 图表可以正确销毁。
- 多租户数据不会混淆。
- 不存在敏感数据泄露。
- 生产构建成功。

---

# 20. AI 编程工具执行任务书

## 20.1 总体开发要求

请基于现有 ModelFlow AI 前端项目实现 Dashboard 和数据可视化功能。

技术栈：

- Vue 3。
- TypeScript。
- Vite。
- Element Plus。
- Pinia。
- ECharts。
- Day.js。
- Axios。

执行要求：

1. 首先检查现有工程目录和已实现组件。
2. 优先复用 MF-09-003 定义的通用组件。
3. 不得重复实现已有 DataTable、MetricCard、Dialog 等组件。
4. 不得在前端自行计算复杂成本指标。
5. 不得自行推断 Provider 健康状态。
6. 不得将未知数据格式化为零。
7. 不得用模拟数据冒充真实数据。
8. 不得擅自修改后端 API。
9. 所有 API 数据必须有 TypeScript 类型。
10. 图表必须支持 loading、empty、error 和 partial 状态。

## 20.2 第一批任务

完成 Dashboard 框架：

- Dashboard 页面。
- GlobalFilter。
- MetricCard。
- ChartContainer。
- Dashboard API Service。
- Dashboard Type Definitions。
- useDashboard。

交付要求：

- 能够加载真实总览数据。
- 能够切换时间范围。
- 能够刷新数据。
- 能够显示数据完整性。

## 20.3 第二批任务

完成成本和 Usage：

- 成本趋势。
- 成本构成。
- Provider 成本排行。
- Token 趋势。
- Token 精度分布。
- 模型调用分布。

要求：

- 图表使用统一组件。
- 支持筛选。
- 支持 Tooltip。
- 支持点击跳转。
- 不在前端重复计算账本金额。

## 20.4 第三批任务

完成 Quality 和 Router：

- 质量通过率。
- 质量失败分类。
- 路由分布。
- 候选过滤统计。
- 故障转移分析。
- 质量升级分析。
- 模型评分展示。

要求：

- 评分数据必须来自后端。
- 展示策略版本。
- 展示样本量。
- 区分 Retry、Failover 和 Escalation。

## 20.5 第四批任务

完成 Prompt 优化收益：

- 优化前后 Token 对比。
- 优化器成本。
- 真实任务总成本。
- 基线对比。
- 质量变化。
- A/B 实验结果。

要求：

- 不得只根据 Token 下降计算收益。
- 优化器成本必须计入。
- Judge、Retry 和升级成本必须计入。
- 质量退化时不得显示为有效收益。
- 基线无效时显示暂无可验证收益。

## 20.6 第五批任务

完成：

- Provider 健康状态。
- 本地资源监控。
- 自动刷新。
- 权限控制。
- 多租户隔离。
- 暗色主题。
- E2E 测试。
- 性能测试。

## 20.7 开发交付报告

AI 编程工具完成任务后，必须输出：

1. 新增文件清单。
2. 修改文件清单。
3. 新增页面和组件清单。
4. API 接口使用清单。
5. 指标计算来源。
6. 图表清单。
7. 单元测试结果。
8. E2E 测试结果。
9. 构建结果。
10. 未完成内容。
11. 已知问题。
12. 下一阶段建议。

---

# 21. 统一验收标准

| 编号 | 验收项目 | 验收标准 |
|---|---|---|
| DB-001 | Dashboard 总览 | 正确展示核心指标 |
| DB-002 | 全局筛选 | 时间和业务筛选正常 |
| DB-003 | 成本趋势 | 正确展示成本分项 |
| DB-004 | Token 趋势 | 输入输出统计正确 |
| DB-005 | Usage 精度 | 正确区分精确和估算 |
| DB-006 | 有效任务成本 | 分子分母口径正确 |
| DB-007 | 质量分析 | 正确展示各质量状态 |
| DB-008 | 路由分析 | 正确展示模型选择分布 |
| DB-009 | 故障转移 | 区分 Retry、Failover、Escalation |
| DB-010 | 优化收益 | 扣除优化器及额外调用成本 |
| DB-011 | Provider 健康 | 显示真实后端状态 |
| DB-012 | 本地资源 | 能够展示资源成本和状态 |
| DB-013 | 未知数据 | 不将 unknown 显示为零 |
| DB-014 | 部分数据 | 正确显示 partial |
| DB-015 | 多币种 | 使用后端换算结果 |
| DB-016 | 多租户 | 数据隔离正确 |
| DB-017 | 权限 | 无权限用户不能获取受限数据 |
| DB-018 | 图表生命周期 | 初始化和销毁正确 |
| DB-019 | 自动刷新 | 不覆盖旧数据和用户操作 |
| DB-020 | 性能 | 页面和图表运行稳定 |

最终工程验收：

```bash
npm run type-check
npm run lint
npm run test
npm run build
```

实际命令应以项目现有 package.json 为准。

---

# 22. 后续扩展规划

V1.0 完成后，可以考虑增加：

1. 自定义 Dashboard。
2. 用户自定义指标卡片。
3. 图表拖拽布局。
4. 自定义报表。
5. 定时生成成本报告。
6. 邮件报告。
7. 成本异常告警。
8. 模型性能对比报告。
9. 路由策略实验报告。
10. Prompt 优化收益自动分析。
11. 多租户经营分析。
12. 本地模型资源利用率分析。

上述功能不作为 V1.0 必须实现的内容。

---

# 23. 最终设计约束

ModelFlow AI 的 Dashboard 不应成为简单的调用量统计页面，而应成为系统运行、成本控制和模型优化效果的统一分析入口。

必须坚持以下原则：

1. 以单位有效任务成本作为核心成本指标。
2. 以实际 Quality 评估结果作为质量依据。
3. 以 Usage Ledger 和 Cost Ledger 作为计量和成本事实来源。
4. 将 Prompt 优化器、Judge、Retry 和升级调用成本纳入总成本。
5. 将本地模型资源成本纳入分析。
6. 将估算数据和未知数据明确区分。
7. 将数据完整性状态展示给用户。
8. 将路由决策和实际执行结果建立关联。
9. 将 Dashboard 分析结果与底层账本、请求和任务关联。
10. 不以未经验证的节省百分比作为产品收益承诺。

**本文件作为 ModelFlow AI 前端 Dashboard 与数据可视化模块 V1.0 的开发基线。**