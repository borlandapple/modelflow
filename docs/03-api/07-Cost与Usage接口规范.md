# MF-03-008-成本与 Usage 管理 API 详细设计说明书

**文档编号：** MF-03-008  
**文档名称：** 成本与 Usage 管理 API 详细设计说明书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**文档类型：** 技术设计 / API 详细设计  
**适用阶段：** 第一阶段  
**目标读者：** 后端开发人员、前端开发人员、测试工程师、AI 编程工具  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL + Docker Compose

---

# 1. 文档目的

本文档定义 ModelFlow AI 成本核算与 Usage 管理模块的管理 API、核心数据结构、计费规则、账本设计、预算联动、统计口径、Go 实现要求及验收标准。

Cost 模块负责统一记录、计算和查询平台产生的模型调用成本及相关资源成本。

ModelFlow AI 的核心目标不是单纯减少 Token，而是在不明显降低有效任务质量的前提下，降低完成有效任务所需的总成本。

因此，成本核算不能只关注 Provider 返回的输入 Token 和输出 Token，还必须覆盖：

1. 用户业务请求产生的模型调用费用。
2. Prompt 智能优化产生的模型调用费用。
3. AI Judge 质量评估产生的模型调用费用。
4. 模型重试、故障转移和质量升级产生的额外费用。
5. 本地 Ollama 模型运行产生的资源成本。
6. 其他可量化的推理和平台资源成本。
7. 预算预留、实际结算、释放和差额调整。
8. 价格版本变化带来的成本差异。
9. Token 统计不准确、Provider usage 缺失等情况下的估算成本。

本模块需要形成完整的成本闭环：

```text
用户请求
   |
Application
   |
Provider 模型调用
   |
Usage 采集
   |
Cost 计算
   |
Budget 结算
   |
Usage Ledger
   |
成本统计与分析
```

同时，Prompt Engine 和 Quality 产生的内部模型调用也必须进入同一核算体系。

---

# 2. 模块定位与职责边界

## 2.1 Cost 模块在整体架构中的位置

Cost 是 ModelFlow AI 的统一费用核算模块。

主要依赖关系：

```text
                 Application
                      |
                      v
                   Provider
                      |
                      v
                 Usage Result
                      |
                      v
                    Cost
                      |
          +-----------+-----------+
          |                       |
          v                       v
      Price Registry          Usage Ledger
          |                       |
          v                       v
      Price Snapshot          Cost Reports
                                  |
                                  v
                              Management UI

                   Budget
                     |
          Reserve / Commit / Release
                     |
                   Cost
```

## 2.2 Cost 模块职责

| 功能 | 说明 |
|---|---|
| Token 统计 | 记录输入、输出及其他 Token |
| Usage 标准化 | 将不同 Provider usage 转换成统一结构 |
| 价格管理 | 管理 Provider、Model 的价格 |
| 成本计算 | 根据价格快照计算调用费用 |
| 本地成本计算 | 估算 Ollama 等本地模型资源成本 |
| 成本账本 | 记录每次调用的实际成本 |
| 费用调整 | 处理补记、差额和账单核对 |
| 成本统计 | 提供日、月、模型、Provider 等维度统计 |
| 成本分析 | 分析优化前后成本变化 |
| 成本导出 | 导出 Usage 和费用明细 |
| 预算联动 | 为 Budget 提供实际成本和结算数据 |

## 2.3 Cost 不负责的工作

| 工作 | 所属模块 |
|---|---|
| 预算额度控制 | Budget |
| 预算预留 | Budget |
| 预算审批 | Budget |
| 选择模型 | Router |
| 执行模型请求 | Provider |
| 请求流程编排 | Application |
| Prompt 优化 | Prompt Engine |
| 质量判断 | Quality |
| Provider 健康检查 | Provider / Model Registry |

Cost 负责回答：

- 这次调用消耗了多少 Token？
- Token 统计来自哪里？
- 应采用哪个价格版本？
- 这次调用实际花费多少？
- 费用是否准确？
- 是否存在待核对费用？
- 优化器自身消耗了多少费用？

Budget 负责回答：

- 用户还能使用多少预算？
- 本次请求是否允许执行？
- 是否需要预留额度？
- 请求完成后应提交多少费用？
- 请求失败后应释放多少预留额度？

两个模块必须分离，不能把 Budget 余额直接作为 Cost 账本。

---

# 3. 核心设计原则

## 3.1 统一成本核算口径

平台所有模型调用统一使用 Usage 标准数据结构。

不能让每个 Provider、Prompt Engine、Quality 分别定义不同的成本字段。

统一记录：

- Tenant ID。
- Request ID。
- Invocation ID。
- Provider ID。
- Model ID。
- 调用用途。
- 输入 Token。
- 输出 Token。
- 缓存输入 Token。
- 推理 Token。
- Token 来源。
- 价格快照。
- 费用金额。
- 币种。
- 估算标记。
- 调用开始和结束时间。

## 3.2 成本必须覆盖所有内部调用

以下调用都必须计入 Cost：

| 调用来源 | 是否计费 |
|---|---|
| 用户业务模型调用 | 是 |
| Prompt 智能优化 | 是 |
| AI Judge | 是 |
| 模型故障转移 | 是 |
| 质量失败升级 | 是 |
| 自动重试 | 是 |
| 模型能力探测 | 根据实际调用策略 |
| Provider 健康检查 | 根据实际调用策略 |
| 管理员手动测试 | 是 |
| 本地 Ollama 推理 | 资源成本估算 |

不能只核算最终返回给用户的模型调用。

## 3.3 Token 来源必须可追踪

优先级：

1. Provider 返回的 usage。
2. 对应模型专属 Tokenizer。
3. 通用 Token 估算器。

每一笔 Usage 必须记录来源：

```text
PROVIDER
TOKENIZER
ESTIMATED
UNKNOWN
```

不能把估算 Token 伪装成 Provider 精确 usage。

即使 Provider 返回 usage，也应保留其原始 usage 字段，以便后续核对。

## 3.4 成本计算必须使用价格快照

不能只保存 Provider 和 Model ID，然后在查询时使用当前价格重新计算历史成本。

原因：

- Provider 价格可能调整。
- 模型可能更换计费方式。
- 缓存 Token 价格可能变化。
- 输入和输出价格可能分别变化。
- 汇率可能变化。
- 本地资源成本参数可能变化。

因此每笔费用必须关联实际使用的价格版本或不可变价格快照。

## 3.5 金额禁止使用浮点数累计

禁止：

```go
var totalCost float64
totalCost += price
```

建议：

- 使用十进制定点数库。
- 或使用足够精度的整数最小货币单位。
- 数据库使用 `NUMERIC(p,s)`。
- 统一金额精度和舍入规则。

## 3.6 本地模型成本不能默认等于零

本地 Ollama 不存在云端 API 账单，不代表没有成本。

需要考虑：

- GPU 电力消耗。
- CPU 电力消耗。
- GPU 使用时间。
- CPU 使用时间。
- 内存资源。
- 硬件折旧。
- 设备维护。
- 可选的共享基础设施成本。

第一阶段可以先实现可配置的资源成本估算。

## 3.7 成本和质量必须关联

不能仅根据 Token 下降认定优化有效。

必须同时观察：

- Token 变化。
- 模型调用费用变化。
- Prompt 优化器成本。
- AI Judge 成本。
- 重试成本。
- 质量评估结果。
- 成功完成的有效任务数量。

最终重点指标：

\[
\text{单位有效任务成本}
=
\frac{\text{全部相关调用成本 + 本地资源成本}}
{\text{成功完成的有效任务数量}}
\]

---

# 4. 成本分类与统计口径

## 4.1 成本类型

建议统一定义：

| 成本类型 | 标识 | 说明 |
|---|---|---|
| 业务推理成本 | INFERENCE | 用户业务请求模型调用 |
| Prompt 优化成本 | PROMPT_OPTIMIZATION | 智能 Prompt 优化 |
| 质量评估成本 | QUALITY_EVALUATION | AI Judge |
| 重试成本 | RETRY | 失败后重试 |
| 升级成本 | ESCALATION | 切换更高能力模型 |
| 本地推理成本 | LOCAL_INFERENCE | Ollama 等本地模型 |
| 资源成本 | RESOURCE | GPU、CPU、内存等 |
| 管理测试成本 | ADMIN_TEST | 管理后台手动测试 |
| 其他成本 | OTHER | 其他可核算费用 |

每笔调用只能有一个主要 Cost Category。

如果一次调用同时具有多个业务标签，应使用附加维度或关联表，不得重复记账。

## 4.2 调用用途

建议增加 `purpose` 字段：

```text
USER_REQUEST
PROMPT_OPTIMIZER
QUALITY_JUDGE
MODEL_PROBE
HEALTH_CHECK
ADMIN_TEST
BACKGROUND_TASK
```

`category` 与 `purpose` 不完全相同：

- category 表示成本归类。
- purpose 表示调用目的。

例如 AI Judge 调用：

```text
category = QUALITY_EVALUATION
purpose  = QUALITY_JUDGE
```

## 4.3 费用构成

一次云端模型调用费用：

\[
C =
C_{input}
+
C_{output}
+
C_{cached}
+
C_{reasoning}
+
C_{other}
\]

实际计算必须依据 Provider 价格模型，不能假设所有 Provider 都采用相同计费方式。

示例：

\[
C_{input} =
\frac{T_{input}\times P_{input}}{10^6}
\]

\[
C_{output} =
\frac{T_{output}\times P_{output}}{10^6}
\]

其中：

- \(T\)：Token 数量。
- \(P\)：每百万 Token 的价格。

如果 Provider 对缓存输入、推理 Token 或其他类型采用单独价格，应使用独立价格项。

## 4.4 不能重复计费的 Token

不同 Provider 的 usage 字段可能存在包含关系。

例如：

- 输出 Token 已经包含推理 Token。
- 缓存 Token 已经包含在输入 Token 中。
- 输入 Token 统计包含图片或音频对应的 Token。

必须在 Provider Adapter 标准化阶段明确字段含义。

不能简单地将所有字段相加，否则可能重复收费。

建议标准结构中区分：

```text
input_tokens_total
input_tokens_uncached
input_tokens_cached

output_tokens_total
output_tokens_visible
output_tokens_reasoning
```

其中是否能够直接计算，必须由 Provider Adapter 的映射规则决定。

如果无法确定包含关系，应标记 usage 为待核对，而不是自行假设。

## 4.5 费用状态

统一定义：

| 状态 | 含义 |
|---|---|
| PENDING | 待计算或待确认 |
| CALCULATED | 已计算 |
| ESTIMATED | 估算费用 |
| CONFIRMED | 已确认 |
| ADJUSTED | 已调整 |
| DISPUTED | 存在差异 |
| VOIDED | 已作废 |

费用状态和模型请求状态独立。

例如模型请求失败，但已经消耗 Token：

```text
request_status = failed
cost_status = CONFIRMED
```

不能因为模型请求失败就删除已经产生的费用。

---

# 5. API 总体规范

## 5.1 API 基础路径

```text
/api/v1/admin/cost
/api/v1/admin/usage
```

成本管理 API 主要负责：

- 价格管理。
- 成本查询。
- 成本统计。
- 账本核对。
- 本地资源成本配置。
- 成本导出。

Usage 管理 API 主要负责：

- Token 使用记录。
- 模型调用明细。
- Usage 查询。
- Usage 统计。
- 异常记录。

运行时写入由内部服务完成，不允许客户端直接写入正式账本。

## 5.2 权限设计

| 权限标识 | 说明 |
|---|---|
| `cost:read` | 查询成本 |
| `cost:export` | 导出成本 |
| `cost:price:read` | 查看价格 |
| `cost:price:create` | 创建价格 |
| `cost:price:update` | 修改价格 |
| `cost:price:publish` | 发布价格 |
| `cost:adjust` | 调整成本 |
| `cost:reconcile` | 执行成本核对 |
| `cost:resource:manage` | 管理本地资源成本 |
| `usage:read` | 查看 Usage |
| `usage:export` | 导出 Usage |
| `usage:detail:read` | 查看调用详细信息 |
| `usage:metrics:read` | 查看 Usage 统计 |

费用调整、价格发布等操作必须有独立权限。

## 5.3 租户隔离

所有业务费用和 Usage 查询必须带 Tenant Scope。

平台级价格目录可以跨租户共享，但租户私有价格覆盖必须独立隔离。

禁止通过客户端传入任意 Tenant ID 查询其他租户账单。

## 5.4 时间规范

- API 时间统一使用 UTC RFC3339。
- 数据库时间统一使用 UTC。
- 报表允许指定时区。
- 按日汇总时必须明确统计时区。
- 价格生效时间必须使用 UTC 时间戳。

## 5.5 分页

统一使用：

```text
?page=1&page_size=20
```

最大分页数量建议 100。

账本大数据量查询应支持游标分页，避免深分页导致数据库性能下降。

## 5.6 金额格式

API 金额统一使用字符串：

```json
{
  "amount": "0.00012345",
  "currency": "USD"
}
```

禁止将金额返回为 JSON 浮点数。

## 5.7 统一响应

成功：

```json
{
  "code": "OK",
  "message": "success",
  "data": {},
  "request_id": "req_cost_001",
  "timestamp": "2026-11-16T00:00:00Z"
}
```

失败：

```json
{
  "code": "COST_PRICE_NOT_FOUND",
  "message": "Price configuration not found",
  "details": {
    "price_id": "price_001"
  },
  "request_id": "req_cost_001",
  "timestamp": "2026-11-16T00:00:00Z"
}
```

最终响应 Envelope 与 `MF-03-003` 管理 API 统一规范保持一致。

---

# 6. API 接口总览

## 6.1 价格管理 API

> **现行实现**：实际开放的是 `GET|POST /api/v1/models/{model_uuid}/prices`（见 [03-管理后台API接口规范 §13](./03-管理后台API接口规范.md)）。下表 `/cost/prices*` 为设计目标中的平台级价格目录，v1.0 尚未开放。两者共用「每 1K Token」内部口径，并支持录入时按每 1M Token 自动换算；缓存命中输入单价为独立价格项（未配置时回退输入价）。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/cost/prices` | 查询价格列表 |
| POST | `/cost/prices` | 创建价格配置 |
| GET | `/cost/prices/{price_id}` | 查询价格详情 |
| PATCH | `/cost/prices/{price_id}` | 修改价格草稿 |
| POST | `/cost/prices/{price_id}/validate` | 验证价格 |
| POST | `/cost/prices/{price_id}/publish` | 发布价格 |
| POST | `/cost/prices/{price_id}/rollback` | 回滚价格 |
| GET | `/cost/prices/{price_id}/versions` | 查询价格版本 |
| GET | `/cost/prices/current` | 查询当前生效价格 |

## 6.2 成本查询 API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/cost/summary` | 成本概览 |
| GET | `/cost/trends` | 成本趋势 |
| GET | `/cost/breakdown` | 成本构成 |
| GET | `/cost/by-model` | 模型成本排行 |
| GET | `/cost/by-provider` | Provider 成本统计 |
| GET | `/cost/by-purpose` | 按调用用途统计 |
| GET | `/cost/by-tenant` | 平台租户成本统计 |
| GET | `/cost/records` | 成本明细 |
| GET | `/cost/records/{record_id}` | 成本详情 |
| GET | `/cost/savings` | 优化收益统计 |
| GET | `/cost/unit-economics` | 单位有效任务成本 |

## 6.3 Usage API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/usage/records` | 查询 Usage 明细 |
| GET | `/usage/records/{usage_id}` | 查询 Usage 详情 |
| GET | `/usage/summary` | Usage 概览 |
| GET | `/usage/trends` | Token 使用趋势 |
| GET | `/usage/by-model` | 模型 Token 统计 |
| GET | `/usage/by-provider` | Provider Token 统计 |
| GET | `/usage/by-purpose` | 调用用途统计 |
| GET | `/usage/anomalies` | 异常 Usage |
| GET | `/usage/reconciliation` | Usage 核对记录 |

## 6.4 账本管理 API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/cost/ledger` | 查询成本账本 |
| GET | `/cost/ledger/{entry_id}` | 查询账本详情 |
| POST | `/cost/adjustments` | 创建费用调整 |
| GET | `/cost/adjustments` | 查询调整记录 |
| POST | `/cost/reconciliation` | 创建核对任务 |
| GET | `/cost/reconciliation/{id}` | 查询核对结果 |

## 6.5 本地资源成本 API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/cost/resources` | 查询资源成本配置 |
| POST | `/cost/resources` | 创建资源配置 |
| PATCH | `/cost/resources/{resource_id}` | 修改资源配置 |
| POST | `/cost/resources/{resource_id}/publish` | 发布资源价格 |
| GET | `/cost/resources/{resource_id}/versions` | 查询资源价格版本 |

## 6.6 导出 API

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/cost/exports` | 创建成本导出任务 |
| GET | `/cost/exports/{export_id}` | 查询导出状态 |
| POST | `/usage/exports` | 创建 Usage 导出任务 |
| GET | `/usage/exports/{export_id}` | 查询导出状态 |

---

# 7. 价格管理 API

## 7.1 价格模型设计

不同 Provider 可能存在不同计费方式。

第一阶段必须支持：

1. 输入 Token 价格。
2. 输出 Token 价格。
3. 缓存输入 Token 价格。
4. 推理 Token 单独价格（如 Provider 确认独立计费）。
5. 固定请求费用。
6. 本地资源计价。

后续可以扩展：

- 图片输入费用。
- 音频输入费用。
- 音频输出费用。
- 视频费用。
- 批量处理费用。
- 工具调用费用。
- 其他 Provider 特有计价项目。

不能把多模态费用强行转换为普通 Token 费用。

## 7.2 GET /cost/prices

查询价格列表。

请求：

```http
GET /api/v1/admin/cost/prices?provider_id=provider_deepseek&model_id=deepseek_chat
```

支持：

| 参数 | 说明 |
|---|---|
| provider_id | Provider |
| model_id | Model |
| status | draft/published/expired |
| currency | 币种 |
| effective_at | 指定时间点查询 |
| billing_unit | 计价单位 |

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [
      {
        "id": "price_deepseek_chat_v1",
        "provider_id": "provider_deepseek",
        "model_id": "deepseek_chat",
        "currency": "USD",
        "billing_unit": "PER_1M_TOKENS",
        "prices": {
          "input": "0.20",
          "output": "0.80",
          "cached_input": "0.05"
        },
        "status": "published",
        "version": 1,
        "effective_from": "2026-11-01T00:00:00Z",
        "effective_to": null
      }
    ]
  }
}
```

以上价格仅为接口结构示例，不代表任何 Provider 的真实价格。

## 7.3 POST /cost/prices

创建价格配置。

请求：

```json
{
  "provider_id": "provider_deepseek",
  "model_id": "deepseek_chat",
  "currency": "USD",
  "billing_unit": "PER_1M_TOKENS",
  "price_items": [
    {
      "usage_type": "INPUT",
      "unit_price": "0.20",
      "unit": "1M_TOKENS"
    },
    {
      "usage_type": "OUTPUT",
      "unit_price": "0.80",
      "unit": "1M_TOKENS"
    },
    {
      "usage_type": "CACHED_INPUT",
      "unit_price": "0.05",
      "unit": "1M_TOKENS"
    }
  ],
  "effective_from": "2026-11-16T00:00:00Z",
  "source": "ADMIN",
  "source_reference": "provider official pricing page",
  "description": "Initial pricing configuration"
}
```

字段要求：

- `provider_id` 必须存在。
- `model_id` 必须属于对应 Provider。
- 价格不能为负数。
- 币种必须是合法 ISO 4217 代码。
- 单位必须属于支持的计费单位。
- 生效时间必须有效。
- 同一 Provider、Model、计费维度不能存在不允许的重叠价格区间。

创建价格默认状态：

```text
draft
```

## 7.4 PATCH /cost/prices/{price_id}

修改价格草稿。

请求：

```json
{
  "version": 1,
  "price_items": [
    {
      "usage_type": "INPUT",
      "unit_price": "0.18",
      "unit": "1M_TOKENS"
    }
  ],
  "description": "Updated draft pricing"
}
```

已发布价格不得直接覆盖。

如果需要调整价格，应创建新版本。

历史账单继续使用原价格快照。

## 7.5 POST /cost/prices/{price_id}/validate

验证价格配置。

检查：

- Provider 是否存在。
- Model 是否存在。
- 币种是否有效。
- 单位是否受支持。
- 价格是否非负。
- 计费项是否重复。
- 生效时间是否冲突。
- 是否缺少必要价格项。
- 是否存在价格映射歧义。

## 7.6 POST /cost/prices/{price_id}/publish

发布价格。

请求：

```json
{
  "version": 1,
  "effective_from": "2026-11-16T00:00:00Z",
  "reason": "Initial production pricing"
}
```

发布后：

- 生成不可变价格版本。
- 写入价格版本快照。
- 设置生效时间。
- 更新当前价格索引。
- 记录发布人。
- 记录发布原因。
- 写入审计日志。

发布操作必须原子完成。

## 7.7 POST /cost/prices/{price_id}/rollback

回滚到历史价格版本。

回滚时不能直接修改历史账本。

应生成新的价格版本，并明确新的生效时间。

## 7.8 GET /cost/prices/current

查询指定 Provider、Model 在指定时间点适用的价格。

请求：

```http
GET /api/v1/admin/cost/prices/current?provider_id=provider_deepseek&model_id=deepseek_chat&at=2026-11-16T00:00:00Z
```

如果找不到价格：

```text
COST_PRICE_NOT_FOUND
```

不得自动将价格视为零。

---

# 8. Usage 管理 API

## 8.1 Usage 统一数据结构

Usage 是模型调用的原始使用量记录。

推荐统一结构：

```json
{
  "usage_id": "usage_001",
  "request_id": "req_001",
  "invocation_id": "inv_001",
  "tenant_id": "tenant_001",
  "provider_id": "provider_deepseek",
  "model_id": "deepseek_chat",
  "purpose": "USER_REQUEST",
  "token_usage": {
    "input_tokens": 1000,
    "output_tokens": 500,
    "cached_input_tokens": 100,
    "reasoning_tokens": 0,
    "total_tokens": 1500
  },
  "token_source": "PROVIDER",
  "is_estimated": false,
  "status": "CONFIRMED",
  "started_at": "2026-11-16T00:00:00Z",
  "completed_at": "2026-11-16T00:00:01Z"
}
```

注意：

`total_tokens` 必须根据 Provider Adapter 的字段语义确定。

不能直接将输入、输出、缓存和推理 Token 全部相加。

## 8.2 GET /usage/records

查询 Usage 记录。

请求：

```http
GET /api/v1/admin/usage/records?start_time=2026-11-01T00:00:00Z&end_time=2026-11-16T00:00:00Z&page=1&page_size=20
```

支持过滤：

- tenant_id（仅平台级授权用户）。
- request_id。
- invocation_id。
- provider_id。
- model_id。
- purpose。
- token_source。
- status。
- is_estimated。
- start_time。
- end_time。

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "items": [
      {
        "usage_id": "usage_001",
        "request_id": "req_001",
        "invocation_id": "inv_001",
        "provider_id": "provider_deepseek",
        "model_id": "deepseek_chat",
        "purpose": "USER_REQUEST",
        "input_tokens": 1000,
        "output_tokens": 500,
        "cached_input_tokens": 100,
        "token_source": "PROVIDER",
        "is_estimated": false,
        "status": "CONFIRMED",
        "created_at": "2026-11-16T00:00:01Z"
      }
    ],
    "pagination": {
      "page": 1,
      "page_size": 20,
      "total": 1,
      "total_pages": 1
    }
  }
}
```

## 8.3 GET /usage/records/{usage_id}

查询 Usage 详情。

详情可包含：

- 标准化 Token 字段。
- Provider 原始 usage 摘要。
- Token 来源。
- 估算方法。
- 模型调用信息。
- 成本记录关联。
- 价格快照 ID。
- 调用耗时。
- 统计完整性。

Provider 原始响应只保存必要 usage 字段。

不要为了核算成本长期保存完整模型响应。

## 8.4 GET /usage/summary

查询 Token 使用概览。

请求：

```http
GET /api/v1/admin/usage/summary?range=7d
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "total_requests": 10000,
    "input_tokens": 50000000,
    "output_tokens": 12000000,
    "cached_input_tokens": 8000000,
    "reasoning_tokens": 1000000,
    "estimated_records": 300,
    "unknown_records": 20
  }
}
```

## 8.5 GET /usage/trends

查询 Token 趋势。

支持：

```text
interval=hour|day|week|month
group_by=provider|model|purpose
```

返回：

- 时间。
- 请求数。
- 输入 Token。
- 输出 Token。
- 缓存 Token。
- 推理 Token。
- 估算记录数量。
- UNKNOWN 记录数量。

## 8.6 GET /usage/by-model

按模型统计 Usage。

返回：

- Provider。
- Model。
- 请求数。
- 输入 Token。
- 输出 Token。
- 缓存 Token。
- 推理 Token。
- 平均每次请求 Token。
- 估算比例。
- 未知比例。

## 8.7 GET /usage/by-provider

按 Provider 统计 Usage。

用于分析：

- 不同 Provider 的使用量。
- Provider usage 缺失比例。
- Provider Token 估算比例。
- Provider 调用异常。
- 不同 Provider 的模型使用结构。

## 8.8 GET /usage/by-purpose

按调用用途统计。

必须区分：

```text
USER_REQUEST
PROMPT_OPTIMIZER
QUALITY_JUDGE
MODEL_PROBE
HEALTH_CHECK
ADMIN_TEST
BACKGROUND_TASK
```

这项统计对于识别隐藏成本非常重要。

例如：

```text
业务模型费用下降
但 Prompt 优化器费用上涨
AI Judge 费用上涨
```

不能只展示业务调用费用下降，而忽略内部优化成本。

---

# 9. 成本查询 API

## 9.1 GET /cost/summary

查询成本概览。

请求：

```http
GET /api/v1/admin/cost/summary?range=30d&currency=USD
```

响应：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "total_cost": "125.65000000",
    "business_inference_cost": "100.00000000",
    "prompt_optimization_cost": "8.00000000",
    "quality_evaluation_cost": "2.50000000",
    "retry_cost": "5.00000000",
    "local_resource_cost": "10.15000000",
    "other_cost": "0.00000000",
    "currency": "USD",
    "estimated_cost": "3.25000000",
    "pending_cost": "0.50000000",
    "confirmed_cost": "121.90000000"
  }
}
```

注意：

- 各分类应互斥，汇总时不能重复计算。
- 估算费用是总费用中的状态分类，不应再次加到总费用。
- 待核对费用也不应重复累加。

## 9.2 GET /cost/trends

查询成本趋势。

参数：

```text
start_time
end_time
interval
currency
group_by
```

支持按：

- Provider。
- Model。
- Tenant。
- Purpose。
- Category。
- 日期。

返回：

```json
{
  "items": [
    {
      "time": "2026-11-16",
      "total_cost": "10.50000000",
      "inference_cost": "8.00000000",
      "optimization_cost": "1.00000000",
      "quality_cost": "0.50000000",
      "resource_cost": "1.00000000"
    }
  ]
}
```

## 9.3 GET /cost/breakdown

查询成本构成。

支持维度：

```text
provider
model
purpose
category
tenant
```

用于展示：

- 哪个模型最贵。
- 哪个 Provider 最贵。
- 哪类内部调用消耗最多。
- Prompt 优化成本占比。
- AI Judge 成本占比。
- 本地资源成本占比。

## 9.4 GET /cost/by-model

按模型统计成本。

返回：

- Provider ID。
- Model ID。
- 调用次数。
- Token 总量。
- 输入费用。
- 输出费用。
- 缓存费用。
- 总费用。
- 平均单次费用。
- 估算费用占比。

## 9.5 GET /cost/by-provider

按 Provider 统计。

用于对比不同 Provider 的成本结构。

需要注意：Provider 之间可能使用不同币种、不同计价方式和不同 Token 统计方式。

跨 Provider 比较时必须先转换到统一展示币种，并明确汇率来源及汇率时间。

## 9.6 GET /cost/by-purpose

按用途统计。

必须至少区分：

| 用途 | 说明 |
|---|---|
| USER_REQUEST | 用户请求 |
| PROMPT_OPTIMIZER | Prompt 优化 |
| QUALITY_JUDGE | 质量评估 |
| MODEL_PROBE | 模型探测 |
| HEALTH_CHECK | 健康检查 |
| ADMIN_TEST | 管理员测试 |
| BACKGROUND_TASK | 后台任务 |

## 9.7 GET /cost/records

查询成本明细。

支持：

- request_id。
- invocation_id。
- provider_id。
- model_id。
- category。
- purpose。
- status。
- currency。
- is_estimated。
- start_time。
- end_time。

响应：

```json
{
  "items": [
    {
      "record_id": "cost_001",
      "request_id": "req_001",
      "invocation_id": "inv_001",
      "provider_id": "provider_deepseek",
      "model_id": "deepseek_chat",
      "category": "INFERENCE",
      "purpose": "USER_REQUEST",
      "amount": "0.00050000",
      "currency": "USD",
      "price_snapshot_id": "ps_001",
      "status": "CONFIRMED",
      "is_estimated": false,
      "created_at": "2026-11-16T00:00:01Z"
    }
  ]
}
```

## 9.8 GET /cost/records/{record_id}

查询成本详情。

必须能够追溯：

```text
Cost Record
    |
Usage Record
    |
Invocation
    |
Request
    |
Provider
    |
Model
    |
Price Snapshot
```

任何无法追溯的成本记录都应进入异常核对流程。

---

# 10. 成本账本设计

## 10.1 账本基本原则

成本账本是 ModelFlow AI 的费用事实记录。

必须满足：

1. 已确认的账本记录不可直接删除。
2. 不允许修改历史金额来覆盖错误。
3. 错误费用通过冲正或调整记录修复。
4. 每笔费用必须能够追溯到调用或资源事件。
5. 每笔费用必须记录价格快照。
6. 费用调整必须记录原因和操作者。
7. 重复提交不能重复记账。
8. 账本金额与 Budget 结算金额必须能够核对。

## 10.2 Cost Ledger 数据结构

```go
type CostLedgerEntry struct {
    ID          string
    TenantID    string

    RequestID    string
    InvocationID string
    UsageID      string

    Category string
    Purpose  string

    ProviderID string
    ModelID    string

    Amount   string
    Currency string

    PriceSnapshotID string

    Status string

    IsEstimated bool

    SourceType string
    SourceID   string

    IdempotencyKey string

    CreatedAt time.Time
}
```

## 10.3 账本记录类型

建议支持：

```text
CHARGE
CREDIT
ADJUSTMENT
REVERSAL
RESOURCE_CHARGE
```

说明：

- CHARGE：正常费用。
- CREDIT：费用抵扣或返还。
- ADJUSTMENT：差额调整。
- REVERSAL：冲正。
- RESOURCE_CHARGE：本地资源成本。

如果一笔费用计算错误，不允许直接更新原记录金额。

应生成关联的冲正或调整记录。

## 10.4 幂等机制

推荐幂等键：

```text
tenant_id + invocation_id + cost_type + charge_version
```

数据库建立唯一约束。

如果同一调用被重复提交：

- 返回已有账本记录。
- 不重复增加成本。
- 如果金额不一致，生成核对异常。
- 不允许静默覆盖原金额。

## 10.5 Usage 与 Ledger 的关系

建议：

```text
一个 Invocation
    |
    +-- 一个 Usage Record
    |
    +-- 一个或多个 Cost Ledger Entry
```

例如一次多模态调用可能有：

- 输入 Token 费用。
- 输出 Token 费用。
- 图片费用。
- 音频费用。

如果不同计费项需要独立展示，可以形成多个账本明细，但必须属于同一个调用并能汇总。

---

# 11. 成本调整与核对 API

## 11.1 POST /cost/adjustments

创建费用调整。

请求：

```json
{
  "record_id": "cost_001",
  "adjustment_type": "ADJUSTMENT",
  "amount": "0.00010000",
  "currency": "USD",
  "reason": "Provider invoice reconciliation",
  "external_reference": "invoice_2026_11_001"
}
```

权限要求：

```text
cost:adjust
```

必须记录：

- 原账本记录。
- 调整金额。
- 调整原因。
- 调整人。
- 调整时间。
- 外部凭证编号。
- 审批信息（如项目权限流程要求）。

## 11.2 GET /cost/adjustments

查询费用调整记录。

支持：

- record_id。
- adjustment_type。
- 操作人。
- 时间范围。
- 币种。
- 外部凭证编号。

## 11.3 POST /cost/reconciliation

创建核对任务。

请求：

```json
{
  "provider_id": "provider_deepseek",
  "start_time": "2026-11-01T00:00:00Z",
  "end_time": "2026-11-16T00:00:00Z",
  "mode": "INTERNAL_AUDIT",
  "options": {
    "compare_usage": true,
    "compare_cost": true,
    "detect_missing_records": true
  }
}
```

第一阶段支持内部核对：

- Usage 是否存在。
- Cost 是否存在。
- 金额是否可计算。
- 价格快照是否存在。
- 账本是否重复。
- 估算费用是否正确标记。

外部 Provider 账单对账需要在 Provider 支持账单接口或管理员导入账单后实现，不能假设所有 Provider 都有可用的账单查询 API。

## 11.4 GET /cost/reconciliation/{id}

返回：

- 核对状态。
- 核对总量。
- 匹配记录数。
- 差异记录数。
- 缺失记录数。
- 重复记录数。
- 估算记录数。
- 差异金额。
- 需要人工处理的记录。

---

# 12. 本地模型资源成本 API

## 12.1 本地模型成本设计

本地 Ollama 模型调用不能默认记为零成本。

第一阶段采用资源成本估算模型。

基本组成：

```text
GPU 电力成本
+
CPU 电力成本
+
设备折旧成本
+
可选共享资源成本
```

如果无法可靠获取 GPU 实际功耗，可以使用设备额定功率或配置的估算功率，并标记为估算数据。

## 12.2 成本计算示例

电力成本：

\[
C_{power}
=
\frac{P_{watts}\times T_{seconds}}{3600000}
\times P_{kwh}
\]

其中：

- \(P_{watts}\)：估算功率，单位 W。
- \(T_{seconds}\)：运行时间，单位秒。
- \(P_{kwh}\)：每千瓦时电价。

设备折旧：

\[
C_{depreciation}
=
\frac{C_{device}}{H_{lifetime}}
\times T_{hours}
\]

其中：

- \(C_{device}\)：设备采购成本。
- \(H_{lifetime}\)：预计使用小时数。
- \(T_{hours}\)：本次分摊使用小时数。

共享设备上多任务并发时，需要定义资源分摊方法。

第一阶段可以按 GPU 时间占比分摊，不得将整台设备的总电力成本重复分配给每个并发请求。

## 12.3 GET /cost/resources

查询资源配置。

返回：

- 资源 ID。
- 设备名称。
- 资源类型。
- 功率估算值。
- 电价。
- 设备采购成本。
- 折旧周期。
- 分摊策略。
- 当前版本。
- 启用状态。

## 12.4 POST /cost/resources

创建资源成本配置。

请求：

```json
{
  "name": "Local GPU Server",
  "resource_type": "GPU",
  "provider_id": "provider_ollama",
  "power": {
    "estimated_watts": 250,
    "measurement_source": "CONFIGURED"
  },
  "electricity": {
    "price_per_kwh": "0.15",
    "currency": "USD"
  },
  "depreciation": {
    "device_cost": "1200",
    "lifetime_hours": 20000,
    "currency": "USD"
  },
  "allocation": {
    "method": "GPU_TIME_RATIO"
  }
}
```

所有示例参数均为配置演示，不代表实际硬件成本。

## 12.5 PATCH /cost/resources/{resource_id}

修改资源成本配置。

必须进行版本控制。

修改后生成新草稿版本，不得改变历史资源成本记录。

## 12.6 POST /cost/resources/{resource_id}/publish

发布资源价格。

发布后新产生的本地调用使用新版本。

历史记录继续使用旧版本。

## 12.7 本地成本估算来源

建议记录：

```text
ACTUAL_METER
GPU_TELEMETRY
SYSTEM_TELEMETRY
CONFIGURED
ESTIMATED
```

统计时明确展示：

- 实测成本。
- 遥测估算成本。
- 配置估算成本。

---

# 13. 成本收益分析 API

## 13.1 GET /cost/savings

用于分析 Prompt 优化和模型路由是否真正降低成本。

请求：

```http
GET /api/v1/admin/cost/savings?range=30d
```

返回：

```json
{
  "code": "OK",
  "message": "success",
  "data": {
    "baseline_cost": "100.00000000",
    "actual_business_cost": "72.00000000",
    "optimizer_cost": "5.00000000",
    "judge_cost": "2.00000000",
    "retry_cost": "3.00000000",
    "local_resource_cost": "4.00000000",
    "gross_saving": "28.00000000",
    "net_saving": "14.00000000",
    "saving_rate": 0.14,
    "successful_tasks": 1000,
    "baseline_unit_cost": "0.10000000",
    "actual_unit_cost": "0.08600000",
    "confidence": "MEDIUM",
    "currency": "USD"
  }
}
```

上述数字仅为响应结构示例。

## 13.2 毛节省与净节省

毛节省：

\[
GrossSaving =
BaselineBusinessCost - ActualBusinessCost
\]

净节省：

\[
NetSaving =
GrossSaving
-
OptimizerCost
-
JudgeCost
-
AdditionalRetryCost
-
AdditionalResourceCost
\]

注意：

如果本地资源成本已经包含在 ActualBusinessCost 中，不能再次扣除。

必须明确基线和实际成本的组成，避免重复扣减。

## 13.3 基线成本定义

基线应来自可比较的原始方案。

建议优先级：

1. 同一请求在相同模型、相同价格条件下的原始 Prompt 调用记录。
2. 同一任务的历史基线样本。
3. 经验证的历史平均成本。
4. 明确标记的估算基线。

不能随意使用模型标称价格乘以平均 Token 作为真实基线。

## 13.4 可比性要求

只有满足以下条件，才能纳入强可比样本：

- 任务类型一致。
- 用户目标一致。
- 输入条件可比。
- 质量策略一致或经过版本校准。
- 价格换算口径一致。
- 成功标准一致。

不同模型的输出质量明显不同，应单独展示质量差异，不能仅以费用较低判定优化成功。

## 13.5 GET /cost/unit-economics

查询单位有效任务成本。

建议返回：

```json
{
  "currency": "USD",
  "period": "30d",
  "total_related_cost": "86.00000000",
  "successful_effective_tasks": 1000,
  "unit_cost": "0.08600000",
  "quality_pass_rate": 0.92,
  "quality_warn_rate": 0.06,
  "quality_fail_rate": 0.02,
  "unknown_quality_count": 20,
  "confidence": "MEDIUM"
}
```

有效任务必须由 Application 根据业务成功条件确认。

不能由 Cost 根据 HTTP 200 或模型成功返回自行判断任务有效。

## 13.6 收益置信度

建议：

| 等级 | 说明 |
|---|---|
| HIGH | 样本充足、条件可比、费用数据完整 |
| MEDIUM | 存在少量估算或样本差异 |
| LOW | 样本不足、基线不充分或价格不确定 |
| UNAVAILABLE | 缺少可比较数据 |

收益统计必须展示样本数量、估算比例和基线来源。

---

# 14. 预算模块联动

## 14.1 模块边界

Cost 计算实际费用。

Budget 控制预算。

推荐流程：

```text
Application
    |
Budget.Reserve
    |
Provider 执行
    |
Usage 记录
    |
Cost.Calculate
    |
Cost.Ledger
    |
Budget.Commit
```

## 14.2 预算预留

请求执行前，Application 根据模型价格和预估 Token 调用 Budget 预留额度。

预留金额应考虑：

- 输入 Token。
- 最大输出 Token。
- 缓存 Token（如已知）。
- 可能的重试。
- 可能的质量升级。
- 优化器和 Judge 的额外成本。

预留只是额度占用，不是最终费用。

## 14.3 实际结算

模型调用完成后：

1. Provider 返回 usage。
2. Cost 计算费用。
3. 写入 Usage Record。
4. 写入 Cost Ledger。
5. Budget 根据实际费用提交。
6. 释放剩余预留额度。

## 14.4 费用差异

如果：

```text
预留金额 = 0.10 USD
实际费用 = 0.08 USD
```

则：

- 提交 0.08 USD。
- 释放 0.02 USD。

如果：

```text
预留金额 = 0.10 USD
实际费用 = 0.12 USD
```

则需要：

- 检查是否允许超额结算。
- 检查租户是否仍有预算。
- 根据 Budget 规则记录差额。
- 不得静默丢弃 0.02 USD。

## 14.5 多次调用

一次用户请求可能包含：

- Prompt 优化模型调用。
- 第一次业务模型调用。
- 第二次升级模型调用。
- AI Judge 调用。

必须分别记录 Invocation 和费用。

请求级成本为这些调用成本之和。

不能只记录最终模型调用的费用。

## 14.6 结算失败

如果 Cost 账本已经写入，但 Budget 提交失败：

- 保留 Cost 账本。
- 将结算状态标记为待处理。
- 通过可靠异步任务重试。
- 使用幂等键避免重复扣款。
- 超过重试次数后进入人工核对队列。

不能删除 Cost 记录来伪装结算成功。

---

# 15. 核心数据模型与 Go DTO

## 15.1 UsageRecord

```go
type UsageRecord struct {
    ID string

    TenantID string

    RequestID    string
    InvocationID string

    ProviderID string
    ModelID    string

    Purpose string
    Category string

    InputTokens int64
    OutputTokens int64

    CachedInputTokens int64
    ReasoningTokens   int64

    TokenSource string
    IsEstimated bool

    Status string

    StartedAt   time.Time
    CompletedAt *time.Time

    CreatedAt time.Time
}
```

## 15.2 ProviderRawUsage

```go
type ProviderRawUsage struct {
    ProviderID string
    ModelID    string

    RawFields map[string]any

    MappingVersion string

    ReceivedAt time.Time
}
```

RawFields 只保存经过白名单过滤的 usage 字段，禁止保存完整响应内容。

## 15.3 PricePlan

```go
type PricePlan struct {
    ID string

    ProviderID string
    ModelID    string

    Currency string
    BillingUnit string

    Items []PriceItem

    Status string
    Version int

    EffectiveFrom time.Time
    EffectiveTo *time.Time

    CreatedAt time.Time
    UpdatedAt time.Time
}
```

## 15.4 PriceItem

```go
type PriceItem struct {
    UsageType string
    UnitPrice string
    Unit      string
}
```

## 15.5 PriceSnapshot

```go
type PriceSnapshot struct {
    ID string

    ProviderID string
    ModelID string

    Currency string
    Version int

    PriceItems []PriceItem

    Source string
    EffectiveAt time.Time

    CreatedAt time.Time
}
```

价格快照必须不可变。

## 15.6 CostRecord

```go
type CostRecord struct {
    ID string

    TenantID string

    RequestID string
    InvocationID string
    UsageID string

    Category string
    Purpose string

    ProviderID string
    ModelID string

    Amount string
    Currency string

    PriceSnapshotID string

    Status string
    IsEstimated bool

    CreatedAt time.Time
}
```

## 15.7 CostLedgerEntry

```go
type CostLedgerEntry struct {
    ID string

    TenantID string

    RecordID string
    RelatedEntryID string

    EntryType string

    Amount string
    Currency string

    SourceType string
    SourceID string

    IdempotencyKey string

    CreatedAt time.Time
}
```

## 15.8 ResourceCostConfig

```go
type ResourceCostConfig struct {
    ID string

    TenantID string

    Name string
    ResourceType string

    EstimatedWatts string
    ElectricityPrice string

    DeviceCost string
    LifetimeHours int64

    AllocationMethod string

    Currency string

    Version int
    Status string
}
```

## 15.9 CostCalculationInput

```go
type CostCalculationInput struct {
    TenantID string

    RequestID string
    InvocationID string

    ProviderID string
    ModelID string

    Usage UsageRecord

    PriceSnapshot PriceSnapshot

    Category string
    Purpose string
}
```

## 15.10 CostCalculationResult

```go
type CostCalculationResult struct {
    Amount string
    Currency string

    Breakdown []CostBreakdownItem

    IsEstimated bool

    PriceSnapshotID string

    CalculationVersion string
}
```

## 15.11 CostBreakdownItem

```go
type CostBreakdownItem struct {
    UsageType string

    Quantity int64
    Unit string

    UnitPrice string

    Amount string
    Currency string
}
```

---

# 16. 成本计算引擎设计

## 16.1 核心接口

```go
type CostEngine interface {
    Calculate(
        ctx context.Context,
        input CostCalculationInput,
    ) (*CostCalculationResult, error)
}
```

## 16.2 计算流程

```text
接收 Usage
    |
验证 Provider / Model
    |
确定 Token 统计来源
    |
加载价格快照
    |
识别计费项
    |
检查 Token 字段包含关系
    |
逐项计算费用
    |
执行金额精度处理
    |
生成 Cost Breakdown
    |
生成 Cost Record
    |
写入 Ledger
```

## 16.3 精度处理

建议统一金额计算精度。

例如：

- 中间计算保留足够精度。
- 最终入账按照币种和项目规定的精度处理。
- 不允许每个 Token 先单独四舍五入再求和。
- 费用分项合计必须与总费用一致。
- 价格快照保留原始精度。

如果币种精度与 Provider 的计费精度不同，应区分内部计算精度和对外展示精度。

## 16.4 缺少价格

如果没有匹配价格：

```text
status = PENDING
error_code = COST_PRICE_NOT_FOUND
```

不能：

```text
cost = 0
```

调用已经发生时，应保留 Usage，并创建待核算记录。

## 16.5 缺少 Token

如果 Provider 没有返回 usage：

1. 优先使用模型专属 Tokenizer。
2. 如果不可用，使用通用估算器。
3. 记录估算来源。
4. 标记 `is_estimated=true`。
5. 不能伪装成精确数据。

如果输入或输出无法可靠估算：

```text
token_source = UNKNOWN
cost_status = PENDING
```

根据项目政策决定是否允许使用保守估算值结算预算。

---

# 17. Go 后端目录结构

建议：

```text
internal/
├── cost/
│   ├── domain/
│   │   ├── usage.go
│   │   ├── price.go
│   │   ├── cost.go
│   │   ├── ledger.go
│   │   ├── resource.go
│   │   └── errors.go
│   │
│   ├── engine/
│   │   ├── calculator.go
│   │   ├── pricing.go
│   │   ├── rounding.go
│   │   └── breakdown.go
│   │
│   ├── usage/
│   │   ├── service.go
│   │   ├── normalizer.go
│   │   ├── estimator.go
│   │   └── repository.go
│   │
│   ├── pricing/
│   │   ├── service.go
│   │   ├── snapshot.go
│   │   ├── version.go
│   │   └── repository.go
│   │
│   ├── ledger/
│   │   ├── service.go
│   │   ├── adjustment.go
│   │   ├── reconciliation.go
│   │   └── repository.go
│   │
│   ├── resource/
│   │   ├── service.go
│   │   ├── calculator.go
│   │   └── repository.go
│   │
│   ├── metrics/
│   │   ├── service.go
│   │   └── repository.go
│   │
│   ├── savings/
│   │   ├── service.go
│   │   └── baseline.go
│   │
│   └── service/
│       └── cost_service.go
│
└── transport/
    └── http/
        └── admin/
            ├── cost/
            │   ├── handler.go
            │   ├── price_handler.go
            │   ├── record_handler.go
            │   ├── ledger_handler.go
            │   ├── resource_handler.go
            │   ├── metrics_handler.go
            │   └── export_handler.go
            │
            └── usage/
                ├── handler.go
                ├── record_handler.go
                ├── metrics_handler.go
                └── export_handler.go
```

---

# 18. Cost 与其他模块的内部接口

## 18.1 Provider 调用完成后的接口

建议：

```go
type UsageRecorder interface {
    Record(
        ctx context.Context,
        usage NormalizedUsage,
    ) (*UsageRecord, error)
}
```

Provider Adapter 负责将不同 Provider 的 usage 转换成统一结构。

Provider 不直接负责计算最终费用。

## 18.2 Application 内部接口

```go
type CostService interface {
    RecordUsage(
        ctx context.Context,
        input RecordUsageInput,
    ) (*UsageRecord, error)

    CalculateCost(
        ctx context.Context,
        usageID string,
    ) (*CostRecord, error)

    SettleInvocation(
        ctx context.Context,
        invocationID string,
    ) error
}
```

## 18.3 Budget 内部接口

建议由 Budget 暴露：

```go
type BudgetSettlement interface {
    Reserve(
        ctx context.Context,
        input ReserveInput,
    ) (*Reservation, error)

    Commit(
        ctx context.Context,
        input CommitInput,
    ) error

    Release(
        ctx context.Context,
        reservationID string,
    ) error
}
```

Cost 不应直接修改 Budget 表。

## 18.4 Prompt Engine

Prompt Engine 的智能优化调用必须：

1. 创建独立 Invocation。
2. 标记 `purpose=PROMPT_OPTIMIZER`。
3. 记录 Provider usage。
4. 计算费用。
5. 关联原始用户 Request ID。
6. 记录优化成本。

## 18.5 Quality

AI Judge 调用必须：

1. 创建独立 Invocation。
2. 标记 `purpose=QUALITY_JUDGE`。
3. 记录 Token。
4. 计算费用。
5. 关联 Quality Run ID。
6. 记录价格快照。

## 18.6 Router

Router 可以读取：

- 历史平均成本。
- 当前价格。
- 预计调用成本。
- 模型成本统计。

但 Router 不能直接修改账本。

---

# 19. 数据库与事务设计要求

## 19.1 建议核心表

```text
usage_records
usage_raw_details
price_plans
price_plan_versions
price_snapshots
cost_records
cost_record_items
cost_ledger_entries
cost_adjustments
cost_reconciliations
resource_cost_configs
resource_cost_versions
resource_usage_records
cost_daily_aggregates
usage_daily_aggregates
cost_export_jobs
```

实际字段、索引和外键应与 MF-02 系列数据库设计保持一致。

## 19.2 事务边界

### 写入 Usage

```text
BEGIN
  CHECK invocation idempotency
  INSERT usage_records
  INSERT usage_raw_details（必要时）
COMMIT
```

### 计算成本并入账

```text
BEGIN
  LOAD usage
  LOAD immutable price snapshot
  CHECK idempotency
  INSERT cost_records
  INSERT cost_record_items
  INSERT cost_ledger_entries
  INSERT outbox event
COMMIT
```

### Budget 结算

Cost 与 Budget 如果使用同一个 PostgreSQL 数据库，可以通过统一事务协调服务完成。

如果无法共享事务，则使用可靠 Outbox/Saga 流程：

```text
Cost Ledger 写入
    |
Outbox 发送结算事件
    |
Budget Commit
    |
返回结算结果
    |
更新结算状态
```

不能依赖跨模块直接修改对方数据库表。

## 19.3 账本唯一约束

至少建立：

```text
UNIQUE(tenant_id, idempotency_key)
```

以及适合业务模型的调用费用唯一约束。

具体约束需要结合多计费项和冲正记录设计，不能简单地对 `invocation_id` 建立唯一约束，否则可能无法支持一次调用多条 Cost Item。

## 19.4 账本保留

Cost Ledger 属于重要财务类数据。

普通清理任务不得删除。

应保留：

- 原始费用。
- 费用调整。
- 冲正记录。
- 价格快照。
- 结算关联。
- 核对结果。

具体保留期限应根据部署环境、合同和适用法规配置。

---

# 20. 异常处理

## 20.1 Provider 没有返回 Usage

处理：

```text
Provider response
    |
usage missing
    |
Tokenizer
    |
Estimate
    |
标记 ESTIMATED
```

如果无法估算：

```text
status = PENDING
```

## 20.2 Provider 返回异常 Usage

例如：

- Token 为负数。
- 总 Token 小于输入 Token。
- 缓存 Token 大于输入 Token。
- 输出 Token 与推理 Token 包含关系不明确。
- Model ID 与请求不匹配。

处理：

- 保留原始异常字段。
- 标记 `DISPUTED` 或 `PENDING`。
- 不直接生成已确认账单。
- 记录异常原因。
- 进入核对流程。

## 20.3 价格不存在

不能按零费用处理。

应保留 Usage，并生成待核算任务。

## 20.4 账本写入失败

如果 Provider 已经成功返回：

- 不得丢弃 Provider usage。
- 通过可靠队列重试写入。
- 使用 Invocation ID 幂等。
- 记录账本写入异常。
- 不应在无明确策略时把费用直接判定为零。

## 20.5 Budget 结算失败

- Cost 记录保留。
- Budget 结算标记待处理。
- 异步重试。
- 达到最大重试次数进入死信队列。
- 管理后台显示待结算记录。

## 20.6 汇率缺失

跨币种统计时，如果缺少适用汇率：

- 保留原币种金额。
- 不生成虚假的统一币种金额。
- 标记转换失败。
- 等待汇率补齐。

---

# 21. 错误码设计

| 错误码 | HTTP | 说明 |
|---|---:|---|
| COST_PRICE_NOT_FOUND | 404 | 价格不存在 |
| COST_PRICE_INVALID | 400 | 价格配置无效 |
| COST_PRICE_CONFLICT | 409 | 价格生效时间冲突 |
| COST_PRICE_VERSION_CONFLICT | 409 | 价格版本冲突 |
| COST_PRICE_PUBLISH_FAILED | 409 | 价格发布失败 |
| COST_USAGE_NOT_FOUND | 404 | Usage 不存在 |
| COST_USAGE_INVALID | 400 | Usage 数据无效 |
| COST_USAGE_UNCERTAIN | 409 | Usage 数据不确定 |
| COST_RECORD_NOT_FOUND | 404 | 成本记录不存在 |
| COST_LEDGER_CONFLICT | 409 | 账本冲突 |
| COST_IDEMPOTENCY_CONFLICT | 409 | 幂等键冲突 |
| COST_ADJUSTMENT_DENIED | 403 | 无权调整费用 |
| COST_RECONCILIATION_FAILED | 500 | 核对任务失败 |
| COST_CURRENCY_UNSUPPORTED | 400 | 币种不支持 |
| COST_EXCHANGE_RATE_MISSING | 409 | 缺少汇率 |
| COST_RESOURCE_CONFIG_INVALID | 400 | 资源配置无效 |
| COST_EXPORT_TOO_LARGE | 413 | 导出范围过大 |
| COST_PERMISSION_DENIED | 403 | 权限不足 |
| COST_INTERNAL_ERROR | 500 | 内部错误 |

对于已经发生但尚未完成核算的费用，应通过状态和任务记录表达，不应直接丢弃。

---

# 22. 日志、监控与审计

## 22.1 结构化日志

建议：

```json
{
  "event": "cost.calculation.completed",
  "tenant_id": "tenant_001",
  "request_id": "req_001",
  "invocation_id": "inv_001",
  "usage_id": "usage_001",
  "provider_id": "provider_deepseek",
  "model_id": "deepseek_chat",
  "purpose": "USER_REQUEST",
  "amount": "0.00050000",
  "currency": "USD",
  "price_snapshot_id": "ps_001",
  "is_estimated": false
}
```

不得在日志中记录：

- Provider API Key。
- Secret。
- 完整用户 Prompt。
- 完整模型输出。
- 未脱敏敏感信息。

## 22.2 Prometheus 指标

建议：

```text
modelflow_usage_records_total
modelflow_usage_tokens_total
modelflow_usage_estimated_total
modelflow_usage_unknown_total

modelflow_cost_calculations_total
modelflow_cost_calculation_errors_total
modelflow_cost_amount_total
modelflow_cost_pending_total

modelflow_cost_ledger_entries_total
modelflow_cost_ledger_conflicts_total
modelflow_cost_settlement_pending_total

modelflow_cost_reconciliation_total
modelflow_cost_reconciliation_errors_total
```

注意：

Prometheus 不适合存储精确财务账本。

指标用于监控，准确金额必须以 PostgreSQL Cost Ledger 为准。

不要将 request_id、invocation_id 作为高基数 Label。

## 22.3 审计事件

至少记录：

```text
cost.price.created
cost.price.updated
cost.price.published
cost.price.rollback
cost.adjustment.created
cost.reconciliation.created
cost.resource.created
cost.resource.updated
cost.resource.published
cost.export.created
usage.export.created
```

---

# 23. 前端管理界面要求

## 23.1 页面结构

```text
Cost & Usage
├── 成本概览
├── Usage 使用量
│   ├── Usage 明细
│   ├── Token 趋势
│   ├── 模型使用量
│   └── Provider 使用量
├── 成本分析
│   ├── 成本趋势
│   ├── 成本构成
│   ├── 模型成本
│   ├── Provider 成本
│   └── 调用用途成本
├── 价格管理
│   ├── 价格列表
│   ├── 价格编辑
│   ├── 价格版本
│   └── 价格发布
├── 成本账本
│   ├── 账本明细
│   ├── 费用调整
│   └── 费用核对
├── 本地资源成本
│   ├── 资源配置
│   └── 资源成本统计
├── 优化收益
│   ├── 毛节省
│   ├── 净节省
│   └── 单位有效任务成本
└── 数据导出
```

## 23.2 成本概览

展示：

- 总费用。
- 业务推理费用。
- Prompt 优化费用。
- AI Judge 费用。
- 重试费用。
- 本地资源费用。
- 估算费用。
- 待核对费用。
- 待结算费用。

不同币种不能直接求和。

如果展示统一币种金额，必须展示汇率来源及换算时间。

## 23.3 Usage 明细

展示：

- Request ID。
- Invocation ID。
- Provider。
- Model。
- Purpose。
- Input Tokens。
- Output Tokens。
- Cached Tokens。
- Token Source。
- 是否估算。
- 调用耗时。

## 23.4 价格管理

必须展示：

- Provider。
- Model。
- 计费单位。
- 输入价格。
- 输出价格。
- 缓存价格。
- 币种。
- 生效时间。
- 版本。
- 发布状态。
- 价格来源。

发布价格前要求管理员确认。

## 23.5 成本账本

账本页面应突出：

- 费用金额。
- 费用类型。
- 关联调用。
- 价格快照。
- 费用状态。
- 估算标记。
- 调整记录。

不提供直接编辑历史账本金额的普通表单。

## 23.6 优化收益页面

至少展示：

- 基线成本。
- 实际业务成本。
- Prompt 优化成本。
- AI Judge 成本。
- 重试成本。
- 本地资源成本。
- 毛节省。
- 净节省。
- 质量通过率。
- 有效任务数量。
- 单位有效任务成本。
- 收益置信度。

不得把 Token 减少率直接展示为成本节省率。

---

# 24. 测试策略与验收标准

## 24.1 Token 标准化测试

| 编号 | 测试内容 | 预期结果 |
|---|---|---|
| CUT-001 | Provider 返回标准 usage | 正确标准化 |
| CUT-002 | Provider 缺少 usage | Tokenizer 估算 |
| CUT-003 | Tokenizer 不可用 | 使用通用估算或 UNKNOWN |
| CUT-004 | 输入 Token 为负数 | 拒绝或标记异常 |
| CUT-005 | 缓存 Token 大于输入 Token | 标记异常 |
| CUT-006 | 推理 Token 包含关系不明确 | 不重复累计 |
| CUT-007 | 不同 Provider usage 字段 | 正确映射 |
| CUT-008 | 多模态 usage | 保留独立计费项 |
| CUT-009 | Usage 重复提交 | 幂等处理 |
| CUT-010 | Usage 与 Invocation 不匹配 | 核对失败 |

## 24.2 价格管理测试

| 编号 | 测试内容 | 预期结果 |
|---|---|---|
| CPT-001 | 创建价格 | 成功 |
| CPT-002 | 负数价格 | 拒绝 |
| CPT-003 | 非法币种 | 拒绝 |
| CPT-004 | 不存在的模型 | 拒绝 |
| CPT-005 | 重叠生效时间 | 冲突 |
| CPT-006 | 发布价格 | 生成不可变快照 |
| CPT-007 | 修改已发布价格 | 不覆盖历史版本 |
| CPT-008 | 价格回滚 | 生成新版本 |
| CPT-009 | 历史费用查询 | 使用历史快照 |
| CPT-010 | 缺少价格 | 不得记为零成本 |

## 24.3 成本计算测试

| 编号 | 测试内容 | 预期结果 |
|---|---|---|
| CCT-001 | 输入 Token 费用 | 计算正确 |
| CCT-002 | 输出 Token 费用 | 计算正确 |
| CCT-003 | 缓存 Token 费用 | 计算正确 |
| CCT-004 | 多计费项 | 合计正确 |
| CCT-005 | 精度处理 | 无浮点累计误差 |
| CCT-006 | 多币种 | 分币种核算 |
| CCT-007 | 估算 Token | 标记估算 |
| CCT-008 | 本地资源成本 | 按配置计算 |
| CCT-009 | 重复成本写入 | 不重复入账 |
| CCT-010 | 价格版本变化 | 历史金额不变化 |

## 24.4 账本测试

| 编号 | 测试内容 | 预期结果 |
|---|---|---|
| CLT-001 | 正常费用入账 | 成功 |
| CLT-002 | 重复入账 | 幂等 |
| CLT-003 | 历史账本修改 | 拒绝 |
| CLT-004 | 费用冲正 | 生成关联记录 |
| CLT-005 | 费用调整 | 记录原因 |
| CLT-006 | 账本与 Usage 关联 | 可追溯 |
| CLT-007 | 账本与价格快照关联 | 可追溯 |
| CLT-008 | 账本写入失败 | 可重试 |
| CLT-009 | Budget 结算失败 | 保留账本 |
| CLT-010 | 普通清理任务 | 不删除账本 |

## 24.5 收益统计测试

必须验证：

- 毛节省计算正确。
- 净节省计算正确。
- 优化器费用没有遗漏。
- Judge 费用没有遗漏。
- 重试费用没有遗漏。
- 本地资源成本没有遗漏。
- 质量不合格任务不被错误计为有效任务。
- 基线不可比时显示 LOW 或 UNAVAILABLE。
- 估算费用明确标记。
- 单位有效任务成本可复核。

## 24.6 安全测试

必须验证：

- 跨租户账单查询被拒绝。
- 普通用户不能修改价格。
- 普通用户不能调整账本。
- 不能通过 API 伪造 Usage 入账。
- 不能通过重复请求重复扣款。
- 导出接口受权限限制。
- Secret 不进入日志。
- 敏感账单信息按权限展示。

---

# 25. AI 编程工具实施任务拆分

## Phase 1：Usage Domain

优先级：P0

任务：

1. 创建 UsageRecord。
2. 创建 ProviderRawUsage。
3. 定义 TokenSource。
4. 定义 UsageStatus。
5. 实现 Provider usage 标准化。
6. 实现 Token 估算接口。
7. 实现 Usage Repository。
8. 实现 Usage 幂等机制。
9. 实现 Usage 查询 API。

验收：

- 支持至少 Ollama、DeepSeek、OpenAI Compatible 三类适配器的 usage 映射。
- Provider usage 缺失时能够标记估算。
- 不同 Provider 字段映射不混乱。
- 重复调用不会重复记录 Usage。

## Phase 2：Price Registry

优先级：P0

任务：

1. 创建 PricePlan。
2. 创建 PriceItem。
3. 创建 PriceSnapshot。
4. 实现价格 CRUD。
5. 实现价格验证。
6. 实现价格发布。
7. 实现价格版本。
8. 实现价格回滚。
9. 实现价格匹配查询。

验收：

- 能够为 Provider/Model 配置价格。
- 发布后价格快照不可变。
- 历史成本不会受新价格影响。
- 缺少价格时不能按零费用处理。

## Phase 3：Cost Engine

优先级：P0

任务：

1. 实现 CostEngine。
2. 实现 Token 计价。
3. 实现多计费项。
4. 实现金额精度处理。
5. 实现 Cost Breakdown。
6. 实现估算费用状态。
7. 实现 Cost Record。
8. 实现幂等入账。

验收：

- 输入和输出价格计算正确。
- 缓存 Token 不重复计费。
- 估算和精确费用可以区分。
- 账本金额能够复核。

## Phase 4：Cost Ledger

优先级：P0

任务：

1. 创建账本实体。
2. 实现正常费用入账。
3. 实现幂等键。
4. 实现冲正记录。
5. 实现费用调整。
6. 实现费用核对。
7. 实现审计日志。
8. 实现账本查询 API。

验收：

- 已确认账本不可直接修改。
- 费用调整有记录。
- 费用能够追溯到 Invocation。
- 重复提交不会重复收费。

## Phase 5：Budget 联动

优先级：P0

任务：

1. 对接 Budget Reserve。
2. 对接 Budget Commit。
3. 对接 Budget Release。
4. 实现结算状态。
5. 实现结算 Outbox。
6. 实现异步重试。
7. 实现待结算记录。
8. 实现结算核对。

验收：

- 预留、提交和释放金额正确。
- Cost 入账失败能够恢复。
- Budget 结算失败不会删除账本。
- 重复结算不会重复扣款。

## Phase 6：本地资源成本

优先级：P1

任务：

1. 创建资源配置。
2. 实现电力成本计算。
3. 实现折旧成本计算。
4. 实现资源分摊。
5. 实现资源版本。
6. 实现资源成本统计。

验收：

- 本地模型能够记录资源成本。
- 估算值有明确标记。
- 并发任务不会重复分配整机成本。
- 历史资源价格不被覆盖。

## Phase 7：成本统计与收益分析

优先级：P1

任务：

1. 成本概览。
2. 成本趋势。
3. Provider 成本。
4. Model 成本。
5. Purpose 成本。
6. Token 趋势。
7. 毛节省计算。
8. 净节省计算。
9. 单位有效任务成本。
10. 置信度评估。

验收：

- 各类成本统计准确。
- 优化器费用纳入总成本。
- Judge 费用纳入总成本。
- 质量状态与有效任务数关联。
- 收益计算可复核。

## Phase 8：管理后台前端

优先级：P1

任务：

1. 成本概览页面。
2. Usage 明细页面。
3. 价格管理页面。
4. 成本账本页面。
5. 成本趋势页面。
6. 本地资源配置页面。
7. 收益分析页面。
8. 数据导出页面。

验收：

- 金额精度正确。
- 不同币种不会错误求和。
- 估算费用有明显标识。
- 价格发布有确认流程。
- 历史账本不能直接修改。

## Phase 9：生产化

优先级：P2

任务：

1. Prometheus 指标。
2. 成本异常监控。
3. 账本核对任务。
4. 数据导出 Worker。
5. 数据保留任务。
6. 高并发测试。
7. 结算故障恢复。
8. 备份恢复验证。

验收：

- 成本账本可靠。
- Worker 崩溃可恢复。
- 不重复入账。
- 不丢失 Provider usage。
- 账本和 Budget 能够持续核对。

---

# 26. AI 编程工具执行总提示词

以下内容可直接交给 AI 编程工具。

## 26.1 总体任务

你现在负责开发 ModelFlow AI 的 Cost 与 Usage 管理模块。

请先检查现有代码，再按照本文档逐阶段实现。

不要在没有检查现有代码的情况下重新创建一套独立架构。

## 26.2 强制开发约束

1. 所有 Provider Usage 必须统一标准化。
2. 不同 Provider 的 usage 字段映射必须由 Adapter 负责。
3. Token 来源必须记录。
4. 估算 Token 必须标记。
5. 历史费用必须关联不可变价格快照。
6. 金额禁止使用 float64 累计。
7. 正式账本不允许直接删除。
8. 已确认账本不允许直接覆盖。
9. 费用调整必须生成独立记录。
10. 所有入账必须幂等。
11. Prompt Optimizer 调用必须计入成本。
12. AI Judge 调用必须计入成本。
13. 本地模型不能默认按零成本处理。
14. 缺少价格不能自动按零费用处理。
15. Budget 结算失败不能删除 Cost Ledger。
16. 所有查询必须进行 Tenant 隔离。
17. 不能将监控指标作为精确财务账本。
18. 所有管理 API 必须实现 RBAC。
19. 所有重要操作必须记录审计。
20. 所有核心功能必须具备自动化测试。

## 26.3 实施顺序

```text
1. 检查现有代码结构
2. 检查 Provider Adapter
3. 检查 Model Registry
4. 检查 Budget 接口
5. 检查数据库规范
6. 创建 Usage Domain
7. 实现 Usage 标准化
8. 实现 Token 估算
9. 创建 Price Registry
10. 实现价格版本快照
11. 创建 Cost Engine
12. 实现金额精度处理
13. 创建 Cost Ledger
14. 实现费用幂等
15. 实现 Budget 联动
16. 实现本地资源成本
17. 实现统计 API
18. 实现收益分析 API
19. 实现前端页面
20. 执行单元测试
21. 执行集成测试
22. 执行并发与故障测试
23. 输出开发报告
```

## 26.4 交付要求

每个阶段必须交付：

- 新增代码文件。
- 修改代码文件。
- 数据库 Migration。
- API 接口实现。
- 单元测试。
- 集成测试。
- 测试执行结果。
- 未完成事项。
- 已知风险。

不允许用硬编码模拟账单冒充正式功能。

## 26.5 最终验收

必须实现：

- Provider Usage 标准化。
- Token 来源追踪。
- Token 估算。
- 价格管理。
- 价格版本快照。
- 成本计算。
- Cost Breakdown。
- 成本账本。
- 幂等入账。
- 费用调整。
- 账本核对。
- Budget 联动。
- 本地资源成本。
- 成本趋势。
- Usage 趋势。
- 模型成本排行。
- Provider 成本排行。
- Prompt 优化成本统计。
- AI Judge 成本统计。
- 毛节省和净节省。
- 单位有效任务成本。
- 租户隔离。
- 权限控制。
- 审计日志。
- 数据导出。

---

# 27. 第一阶段开发范围与非目标

## 27.1 第一阶段必须实现

| 功能 | 优先级 |
|---|---|
| Usage 标准化 | P0 |
| Token 来源记录 | P0 |
| Token 估算 | P0 |
| Provider/Model 价格配置 | P0 |
| 价格版本快照 | P0 |
| Token 成本计算 | P0 |
| 成本账本 | P0 |
| 幂等入账 | P0 |
| 费用调整 | P0 |
| Budget 结算联动 | P0 |
| 成本查询 | P0 |
| Usage 查询 | P0 |
| 成本统计 | P1 |
| 本地资源成本 | P1 |
| 优化收益分析 | P1 |
| 多币种换算 | P1 |
| 自动外部账单对账 | P2 |

## 27.2 第一阶段暂不实现

- 完整企业财务系统。
- 税务计算。
- 发票开具。
- 自动银行付款。
- 复杂的供应商结算系统。
- 多级财务审批。
- 自动采购和资源调度。
- 多云成本预测模型。
- AI 自动调整价格。
- 自动财务审计。

这些功能不属于第一阶段核心目标。

---

# 28. 最终设计结论

Cost 与 Usage 是 ModelFlow AI 的成本优化基础设施。

如果没有准确的 Usage 数据和历史价格快照，平台无法证明：

- 某个模型是否真的便宜。
- Prompt 优化是否真正节省费用。
- 本地模型是否具有成本优势。
- AI Judge 是否抵消了优化收益。
- 自动路由是否增加了重试成本。
- 整个平台是否降低了单位有效任务成本。

因此必须建立完整的调用核算体系：

```text
Provider
   |
Usage
   |
Price Snapshot
   |
Cost Engine
   |
Cost Record
   |
Cost Ledger
   |
Budget Settlement
   |
Cost Analytics
```

所有内部模型调用必须纳入同一成本体系。

尤其需要防止以下错误：

1. 只统计用户最终看到的模型调用。
2. 忽略 Prompt 优化器的 Token 成本。
3. 忽略 AI Judge 的 Token 成本。
4. 将本地模型成本直接视为零。
5. 使用当前价格重算历史账单。
6. 把估算 Token 伪装成精确数据。
7. 使用浮点数累计金额。
8. 因为模型请求失败就删除已产生的费用。
9. 将预算预留误认为实际消费。
10. 只展示 Token 节省率，不展示净成本收益。

最终以以下指标作为平台优化效果的核心衡量依据：

\[
\boxed{
\text{单位有效任务成本}
=
\frac{
\text{业务推理成本}
+
\text{Prompt 优化成本}
+
\text{质量评估成本}
+
\text{重试成本}
+
\text{本地资源成本}
}{
\text{成功完成的有效任务数}
}
}
\]

只有当质量达到业务要求、成本数据可靠，并且单位有效任务成本持续下降时，才能认定 ModelFlow AI 的优化机制真正产生了价值。

**Cost 模块的最终验收标准不是账单页面能够显示金额，而是任何一笔模型调用和资源消耗都能被追踪、核算、复核，并且不会因为重试、版本变化或系统故障产生重复或遗漏记账。**
