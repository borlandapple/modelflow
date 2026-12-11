# 腾讯混元按量付费与 Token Plan 接入规范

## 1. 适用范围

ModelFlow 新增两个 Provider 类型，覆盖腾讯云 TokenHub 上的混元自研模型：

| 类型 | 计费模式 | API Key | 官方 OpenAI 兼容 Base URL |
|---|---|---|---|
| `hunyuan_payg` | 按量付费（账户余额） | TokenHub API Key | `https://tokenhub.tencentmaas.com/v1` |
| `hunyuan_token_plan` | Token Plan 订阅（通用 / Hy 套餐） | 订阅 Key（`sk-tp-` 开头） | `https://tokenhub.tencentmaas.com/plan/v3` |

> **端点与 Key 必须配套**：按量 Key 在 TokenHub 控制台创建，走账户余额；Token Plan 的通用与 Hy 套餐共用同一个 `sk-tp-` Key，走订阅额度。两者不可混用。广州站与新加坡站 Key 不互通，新加坡站按量为 `https://tokenhub-intl.tencentmaas.com/v1`。

> 来源：腾讯云 TokenHub《API 使用说明》《模型列表》《语言模型调用概览》《深度思考》《Token Plan 个人版快速入门 / 套餐概览》与混元计费概述，检索于 2026-11-30。

## 2. 模型 ID 与内置目录

- 按量目录：`hy4-flash`、`hy4`（均 1M，支持图片理解与 Function Calling）、`hy3`（256K）、`hunyuan-role-latest` / `hy-role`（32K）、`hy-mt3-pro` / `hy-mt3-plus` / `hy-mt3-lite`（8K，混元翻译）。旧别名 `hy-mt2-*` 可用，但建议在模型管理里用新 ID。
- Token Plan 目录：`hy4-flash`、`hy4`、`hy3`、`tc-code-latest`（通用 Token Plan 的 Auto 智能路由）。Hy Token Plan 也支持 `hy3-preview` / `hy3-202608`，平台会自动路由到 Hy3；如需使用可在模型管理页手工新建。

TokenHub 同一把 Key 还可调用 DeepSeek、GLM、Kimi、MiniMax 等第三方模型。它们各有自己的参数限制，**不建议混进混元 Provider 目录**；如确需使用，请用 `openai_compatible` 类型单独建 Provider 并按厂商文档配置。

## 3. 参数适配（思考控制）

`hy4-flash` / `hy4` / `hy3` 默认开启深度思考，接受标准 `thinking:{"type":"enabled"|"disabled"}`。ModelFlow 对声明 reasoning 能力的模型默认发送 `disabled`，让小 token 预算全部用于正文，避免空输出；`hunyuanplan` 适配器无需改写即可使用这一行为。

注意思考与正文共享 `max_tokens` 额度，推理档位建议留足输出预算。若要保留完整推理链，可在模型管理中把该模型标记为 reasoning 并在请求侧显式调整预算。

## 4. 在界面配置

### 混元按量付费

1. 类型选「腾讯混元按量付费」，默认带出广州站 `https://tokenhub.tencentmaas.com/v1`。
2. 填 TokenHub API Key；若 Key 属于新加坡站，请把 Base URL 改为 `https://tokenhub-intl.tencentmaas.com/v1`。
3. 第一次使用前需在控制台启用对应模型服务，否则会返回 402（未开通）而不是鉴权错误。
4. 参考刊例价（每百万 Token）：Hy4 输入 ¥6、输出 ¥18、缓存命中 ¥0.3（发布期有限时 5 折）；Hy4 flash 输入 ¥0.5、输出 ¥2、缓存命中 ¥0.02；Hunyuan-a13b 输入 ¥0.5、输出 ¥2；Hy-Role-Latest 输入 ¥2.4、输出 ¥9.6。最终以控制台账单口径为准。

### 混元 Token Plan

1. 类型选「腾讯混元 Token Plan（订阅）」，默认带出 `https://tokenhub.tencentmaas.com/plan/v3`。
2. 填 `sk-tp-` 订阅 Key；通用与 Hy 套餐共用同一把 Key。
3. 订阅额度边际成本为 0，建议模型价格设为 0，避免扭曲 AUTO 路由成本分。
4. Token Plan 条款明确**仅限在 AI 工具中交互式使用，禁止用于自动化脚本、自定义应用后端或批量调用**。接入 ModelFlow 网关前请确认用途符合订阅条款；不符合时请改用按量 Key。

## 5. 直接调用 API

```bash
# 混元按量付费
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"腾讯混元按量付费","provider_type":"hunyuan_payg","api_key":"<TokenHub Key>","enabled":true}'

# 混元 Token Plan
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"腾讯混元 Token Plan","provider_type":"hunyuan_token_plan","api_key":"sk-tp-xxxxxx","enabled":true}'
```

## 6. 双协议调用说明

ModelFlow 入站 `POST /v1/chat/completions`（OpenAI，Bearer）与 `POST /v1/messages`（Anthropic，`x-api-key`）都能调用混元 Provider，复用同一 ChatService。出站统一由 `hunyuanplan` 适配器以 OpenAI 兼容协议调用；TokenHub 虽然也提供原生 `/v1/messages`，本网关不需要在 Provider 侧切换协议。

## 7. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401` / `401002` | 按量 Key 与订阅 Key 混用，或 Key 与站点地域不匹配 | 按第 1、4 节配套检查 |
| `402xxx` | 模型服务未开通或额度不足 | 在 TokenHub 控制台启用模型 / 充值 |
| `20033 invalid model` | 模型 ID 不在当前套餐支持列表 | 对照通用 / Hy Token Plan 模型列表填写 |
| `20097` | 订阅月额度已用完 | 等待订阅周期重置或升级套餐 |
| `429` | 触发限流，响应可能带 `Retry-After` | 退避重试或切换模型 |

## 8. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeHunyuanPayg` / `ProviderTypeHunyuanTokenPlan`、默认端点、`DefaultBaseURL()`
- `internal/provider/types/plan_catalog.go`：`HunyuanPaygModels()` / `HunyuanTokenPlanModels()`
- `internal/provider/adapter/hunyuanplan/adapter.go`：复用通用 OpenAI 适配器的 thinking 控制与 chat 健康探测
- `migrations/0043_baidu_hunyuan_provider_types.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue` / `web/src/components/common/ProviderTag.vue`：类型下拉与标签
