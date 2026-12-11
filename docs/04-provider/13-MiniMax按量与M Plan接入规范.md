# MiniMax 按量付费与 M Plan 接入规范

## 1. 适用范围

ModelFlow 新增两个 Provider 类型，覆盖 MiniMax 两套计费体系：

| 类型 | 计费模式 | API Key | 官方 OpenAI 兼容 Base URL |
|---|---|---|---|
| `minimax_payg` | 按量付费（账户余额） | 标准 Key（`sk-api-` 开头） | `https://api.minimax.cn/v1` |
| `minimax_m_plan` | M Plan 订阅（旧 Coding Plan / Token Plan） | 订阅 Key（`sk-cp-` 开头） | `https://api.minimax.cn/v1` |

> **端点相同、Key 不同**：M Plan 与按量使用同一主机，但 Key 的计费身份独立——订阅 Key 走 M Plan 额度（5 小时 + 周窗口）与积分包，按量 Key 走账户余额。两者不可混用，混用会 401/403 或错误地扣费。前缀仅作识别线索，最终以账号与 Key 的实际资源为准。国际站主机为 `api.minimax.io`，Key 与站点必须匹配。

> 来源：platform.minimax.cn 对话补全文档、M Plan 文档与公开调研，检索于 2026-11-30。

## 2. 模型 ID

内置文本模型目录：

- 按量：`MiniMax-M3.1-Flash`（1M，推荐主力，强制思考）、`MiniMax-M3`（1M）、`MiniMax-M2.7` / `M2.7-highspeed` / `M2.5` / `M2.5-highspeed`（约 200K）。
- M Plan：`MiniMax-M3.1-Flash`、`MiniMax-M3`（M Plan 全档位可用；其他多模态模型不在 Chat 网关范围）。

M3.1-Flash-Preview 等仅订阅可用的模型未纳入按量目录，以账号后台为准，可手工新建。

## 3. 参数适配（重要）

**思考行为因模型而异**（依据官方 OpenAI 兼容 chat-completions 文档）：

- `MiniMax-M3.1-Flash` **强制开启思考**：传 `thinking:{"type":"disabled"}` 或 `reasoning_effort:"none"` 都会返回 HTTP 400。思考深度用 `reasoning_effort`（`low`/`medium`/`high`/`xhigh`/`max`，默认 `max`）调节。
- `MiniMax-M3` 及 M2.x **接受 `thinking:disabled` 跳过思考**直接回答——这正是小 token 预算下避免空输出的关键手段。

`minimaxplan` 适配器的请求体改写**按模型区分**：

- 仅对 `M3.1-Flash`：把 `thinking.type = disabled` 改写为 `adaptive`、`reasoning_effort = none` 改写为 `low`；对其他模型保留 `disabled`，不误伤关思考能力。
- 把已弃用的 `max_tokens` 改名为 `max_completion_tokens`（数据面请求与健康探测请求均生效，避免探测误判）。
- 若调用方已显式提供 `max_completion_tokens` 则不覆盖。

temperature/top_p 上游固定（1 / 0.95），传值不生效，可不设置。

## 4. 在界面配置

### MiniMax 按量付费

1. 类型选「MiniMax 按量付费」，默认带出 `api.minimax.cn/v1`；国际站 Key 手填 `api.minimax.io/v1`。
2. 填 `sk-api-` 开头的标准 API Key。
3. 连接测试用极小 chat 请求验证鉴权；模型同步走内置目录，不发 `/models`。
4. 按官方单价录入成本：M3.1-Flash 输入 $0.15/M、输出 $0.60/M、缓存输入 $0.015/M（以官网定价页为准）。

### MiniMax M Plan

1. 类型选「MiniMax M Plan（订阅）」，端点主机与按量相同。
2. 填 `sk-cp-` 开头的订阅 Key，不要填按量 Key。
3. 订阅额度边际成本为 0，建议模型价格设为 0，避免扭曲 AUTO 路由成本分。
4. 订阅额度用完后上游可能继续扣积分包，不会自动转为按量余额；ModelFlow 不做 Key 自动切换。

## 5. 直接调用 API

```bash
# MiniMax 按量付费
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"MiniMax 按量付费","provider_type":"minimax_payg","api_key":"sk-api-xxxxxx","enabled":true}'

# MiniMax M Plan
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"MiniMax M Plan","provider_type":"minimax_m_plan","api_key":"sk-cp-xxxxxx","enabled":true}'
```

## 6. 双协议调用说明

ModelFlow 入站 `POST /v1/chat/completions`（OpenAI，Bearer）与 `POST /v1/messages`（Anthropic，`x-api-key`）都能调用 MiniMax Provider，复用同一 ChatService。出站统一由 `minimaxplan` 适配器以 OpenAI 兼容协议调用，无需在 Provider 侧配置 `/anthropic` URL。

## 7. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 / 403` | 按量 Key 与订阅 Key 混用，或国内/国际站点错配 | 按第 1 节配套检查 |
| `400` thinking 相关 | M3.1-Flash 传了 `disabled` 或 `none`（强制思考不接受） | 适配器仅对 M3.1-Flash 改为 adaptive / low；其他模型保留 disabled 以跳过思考 |
| `404 model_not_found` | 模型 ID 不在当前 Key 的可用列表 | 以账号后台列表填写 |
| `429` | 按量余额不足 / M Plan 额度与积分包用尽 | 充值或等待额度窗口重置 |

## 8. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeMinimaxPayg` / `ProviderTypeMinimaxMPlan`、默认端点、`DefaultBaseURL()`
- `internal/provider/types/plan_catalog.go`：`MinimaxPaygModels()` / `MinimaxMPlanModels()`
- `internal/provider/adapter/minimaxplan/adapter.go`：请求体改写（按模型区分的 thinking、reasoning_effort 兜底、max_tokens 改名）与 chat 健康探测
- `internal/provider/adapter/openai_compatible/adapter.go`：健康探测请求同样经过 mutator 改写
- `migrations/0042_kimi_minimax_provider_types.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue` / `web/src/components/common/ProviderTag.vue`：类型下拉与标签
