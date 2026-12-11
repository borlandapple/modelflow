# Anthropic 官方 API 接入规范

## 1. 适用范围

ModelFlow 新增 `anthropic_payg` Provider 类型，用于直连 Anthropic 官方 Messages API（按量付费）。这是本项目**第一个出站不走 OpenAI 兼容协议**的云 Provider：

| 类型 | 计费模式 | API Key | 官方 Base URL | 出站协议 |
|---|---|---|---|---|
| `anthropic_payg` | 按量付费（账户余额，美元计价） | Console API Key（`sk-ant-` 开头） | `https://api.anthropic.com/v1` | Anthropic 原生 `POST /v1/messages` |

> **与网关入站端点的区别**：ModelFlow 对外提供的 `POST /v1/messages`（`x-api-key`）是**入站兼容层**，让 Claude Code / Anthropic SDK 客户端接入 ModelFlow；本规范描述的是**出站 Provider**，即 ModelFlow 调用 Anthropic 官方。两者互不冲突：入站兼容层可把请求路由到任何 Provider（包括 GLM、火山等），而 `anthropic_payg` 只在路由选中该 Provider 时才使用原生协议。

> 来源：platform.claude.com 模型总览 / 定价 / 模型退役页，以及 Anthropic Messages API 文档，检索于 2026-11-30。

## 2. 鉴权与请求头

出站请求由 `anthropicpayg` 适配器统一设置：

```http
POST {base_url}/messages
x-api-key: sk-ant-xxxxxx
anthropic-version: 2023-06-01
content-type: application/json
```

- Key 从管理页录入，仅加密存储、不回显；调用时按 Provider 解密注入 `x-api-key`。
- 不使用 `Authorization: Bearer`（这是网关入站对客户端的可选兼容方式，不是上游鉴权方式）。
- 自定义 Base URL（代理/网关）时，`x-api-key` 与 `anthropic-version` 仍会带上。

## 3. 请求转换

统一 `ProviderRequest` 转成 Anthropic Messages 请求时遵循以下规则：

| 统一字段 | Anthropic 字段 | 处理方式 |
|---|---|---|
| `messages[role=system|developer]` | 顶层 `system` | 多条以 `\n\n` 拼接 |
| `messages[role=user|assistant]` | `messages[].content` | 纯文本；连续同角色消息合并 |
| `messages[role=tool|function]` | `messages[role=user]` | 渲染为 `[tool_result content=...]` 文本标记 |
| `max_tokens` | `max_tokens` | 必填；未指定时默认 4096 |
| `temperature` / `top_p` | 同名字段 | 两者同时出现时丢弃 `top_p`，避免 Anthropic 400 |
| `tools` | `tools[].input_schema` | OpenAI function 参数 JSON 直接作为 `input_schema` |
| `tool_choice` | `tool_choice` | `required`→`any`；`{"type":"function","function":{"name":"x"}}`→`{"type":"tool","name":"x"}` |
| `response_format` | — | Anthropic 无对应字段，忽略（Schema 校验由 ModelFlow 侧完成） |
| `Reasoning` | — | 不发送 `thinking`。Anthropic 只接受 `thinking:{"type":"enabled","budget_tokens":N}`，默认关闭可避免小预算空输出 |

**系统消息必须提升到顶层**：Anthropic Messages API 没有 `role=system` 的消息，放在 `messages` 中会返回 400。

## 4. 响应与计费

- `content` 中的 `text` 块按顺序拼接为统一的 `Content`；`thinking` 块不进入正文；`tool_use` 块以 `[tool_use id=... name=... input=...]` 文本标记表达（网关同样没有端到端 tool_calls 管线）。
- `stop_reason` 映射：`end_turn`→`stop`、`max_tokens`→`length`、`tool_use`→`tool_calls`、`stop_sequence`→`stop`。
- 用量：Anthropic 的 `input_tokens` **不含**缓存流量。适配器把 `cache_creation_input_tokens` 与 `cache_read_input_tokens` 一并计入 `input_tokens`，并把 `cache_read_input_tokens` 单独记为 `cached_tokens`，使成本公式 `(input-cached)×输入价 + cached×缓存价 + output×输出价` 正确成立。
- 流式：解析 `message_start` / `content_block_delta(text_delta)` / `message_delta` / `message_stop` 事件，最终 chunk 携带累计输入与输出 Token；`ping`、`input_json_delta` 等事件忽略。

## 5. 模型同步与健康检查

- **模型同步**：优先 `GET /v1/models`（Anthropic 官方已 GA，支持分页 `after_id` / `has_more` / `last_id`）；若 Key 无权限或端点不可达，自动回退到内置 Claude 目录。
- **内置目录**（2026-11-30 快照，按官方定价页核对）：

  | 系列 | 模型 ID | 上下文 | 输入/输出（美元/1M） |
  |---|---|---|---|
  | Haiku | `claude-haiku-5-5` | 1M | $0.10 / $0.50 |
  | Sonnet | `claude-sonnet-5-5`、`claude-sonnet-5` | 1M | $2 / $10 |
  | Opus | `claude-opus-5-5` | 1M | $4 / $20 |
  | Opus | `claude-opus-5`、`claude-opus-4-8`、`claude-opus-4-7`、`claude-opus-4-6` | 1M | $5 / $25 |
  | Fable / Mythos | `claude-fable-5-2`、`claude-mythos-5-2` | 1M | $8 / $40 |
  | Fable / Mythos | `claude-fable-5-1`、`claude-mythos-5-1`、`claude-fable-5`、`claude-mythos-5` | 1M | $10 / $50 |
  | Opus | `claude-opus-4-5-20251101` | 200K | $5 / $25 |
  | Haiku | `claude-haiku-4-5-20251001` | 200K | $1 / $5 |

  `claude-sonnet-4-5-20250929` 退役日为 2026-11-30，已从内置目录剔除。Mythos 系列仅面向通过 Anthropic 验证计划的组织，普通账号调用会 403。内置目录只是离线兜底，实际可用模型以 `GET /v1/models` 为准。

- **价格录入**：Anthropic 按美元计价，ModelFlow 不做币种换算。请在「模型管理 → 价格」中按控制台美元单价折算人民币后录入，可使用**每 1M Token** 报价单位避免手工换算；缓存命中价单独填写（约为输入价的 10%，5 分钟写入约 1.25 倍输入价）。
- **连接测试**：用 `claude-haiku-4-5-20251001` 发一个 `max_tokens:1` 的极小 `/messages` 请求。2xx 为 healthy；401/403 为 degraded（鉴权失败）；其他 4xx 视为 healthy（请求已到业务层，凭据有效，仅探测模型或参数不可用）；5xx 为 degraded。

## 6. 在界面配置

1. 「Provider 管理 → 新增 Provider」，类型选「Anthropic 官方 API（按量）」。
2. Base URL 自动带出 `https://api.anthropic.com/v1`，可按需改成代理地址。
3. 填 `sk-ant-` API Key，保存后点「连接测试」。
4. 「模型管理 → 从 Provider 同步」，启用需要的 Claude 模型并录入人民币价格。
5. 使用 `model: "auto"` 时，AUTO 路由会按成本/能力决定是否选中 Anthropic 模型；也可在请求中直接指定已启用的外部模型 ID（如 `claude-sonnet-5-5`）。

## 7. 直接调用 API

```bash
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"Anthropic 官方 API","provider_type":"anthropic_payg","api_key":"sk-ant-xxxxxx","enabled":true}'
```

调用网关（两种入站协议均可，与出站 Provider 类型无关）：

```bash
# OpenAI 兼容
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer mf_dev_key_..." -H 'Content-Type: application/json' \
  -d '{"model":"claude-sonnet-5-5","messages":[{"role":"user","content":"你好"}]}'

# Anthropic 兼容
curl http://localhost:8080/v1/messages \
  -H "x-api-key: mf_dev_key_..." -H 'Content-Type: application/json' \
  -d '{"model":"claude-sonnet-5-5","max_tokens":200,"messages":[{"role":"user","content":"你好"}]}'
```

## 8. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 authentication_error` | Key 无效或账户额度不足 | 到 Console 重新创建 Key / 充值 |
| `403 permission_error` | 模型需要验证资格（Mythos 系列）或无权限 | 换用 Sonnet/Opus/Haiku，或申请官方验证计划 |
| `404 not_found_error` | 模型 ID 已退役或拼写错误 | 用 `GET /v1/models` 查实际 ID；内置目录为快照 |
| `429 rate_limit_error` | 触发速率/额度限制 | 退避重试或降低并发 |
| `400 invalid_request_error` | 温度与 top_p 同时设置、system 放在 messages 中、max_tokens 过小 | 适配器已自动处理前两项；确认输出预算充足 |
| 同步不到模型 | Key 无法调用 `GET /v1/models` | 使用内置目录回退，或在模型管理页手工新建 |

## 9. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeAnthropicPayg`、默认端点、`DefaultBaseURL()` 分支
- `internal/provider/types/plan_catalog.go`：`AnthropicPaygModels()` 内置目录
- `internal/provider/adapter/anthropicpayg/adapter.go`：原生 Messages 协议的 `Execute` / `ExecuteStream` / `HealthCheck` / `ListModels`
- `internal/provider/module.go`：适配器空导入注册
- `migrations/0044_anthropic_payg_provider_type.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue` / `web/src/components/common/ProviderTag.vue`：类型下拉与标签
