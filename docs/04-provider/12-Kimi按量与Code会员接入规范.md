# Kimi 按量付费与 Code 会员接入规范

## 1. 适用范围

ModelFlow 新增两个 Provider 类型，覆盖月之暗面 Kimi 的两套计费体系：

| 类型 | 计费模式 | API Key | 官方 OpenAI 兼容 Base URL |
|---|---|---|---|
| `kimi_payg` | API 开放平台按量付费（预付费余额） | 开放平台标准 API Key | `https://api.moonshot.cn/v1` |
| `kimi_coding_plan` | Kimi Code 会员订阅（订阅额度） | 会员后台发放的专属 Key | `https://api.kimi.com/coding/v1` |

两套体系的 **Key 与 Base URL 互不通用，计费彼此独立**：Kimi Code 会员内接口与 API 开放平台是两套独立服务，会员订阅**不包含**开放平台的 API Key。国际站按量端点是 `https://api.moonshot.ai/v1`，Key 与站点必须匹配。

> 来源：platform.kimi.com 官方文档、Kimi CLI 配置文档与公开报道，检索于 2026-11-30。

## 2. 模型 ID 差异（重要）

- **按量开放平台**：模型 ID 带 `kimi-` 前缀，如 `kimi-k3.1-pro`、`kimi-k3.1-pro-highspeed`、`kimi-k3`、`kimi-k2.7-code`、`kimi-k2.6`。
- **Kimi Code 会员**：模型 ID **无** `kimi-` 前缀，如 `k3.1-pro`、`k3.1-pro-highspeed`。

内置目录已按上述口径同步；会员实际可用模型以账号后台为准，可手工新建。

## 3. 参数适配

K3 系列（`kimi-k3` / `kimi-k3.1-pro` / `kimi-k3.1-pro-highspeed`）与 K2.7 Code 的参数是**固定值**，传其他值会报错：

- `temperature` 固定 1.0，`top_p` 固定 0.95，`n` 固定 1。
- K3 系列不支持 `thinking` 字段（始终推理，保留式思考），思考强度用顶层 `reasoning_effort`（`low`/`high`/`max`，默认 `max`）。

`kimiplan` 适配器的请求体改写会**删除** `temperature`/`top_p`/`n`/`thinking`，让上游使用默认值；对旧模型（如 `kimi-k2.6` 支持 `thinking:disabled`）同样安全。若需设置 `reasoning_effort`，请通过配置透传。

## 4. 在界面配置

### Kimi 按量付费

1. 类型选「Kimi 按量付费」，默认带出 `api.moonshot.cn/v1`；国际站 Key 手填 `api.moonshot.ai/v1`。
2. 填开放平台标准 API Key。
3. 连接测试用极小 chat 请求验证鉴权；模型同步走内置目录，不发 `/models`。
4. 按官方单价录入成本：K3.1 Pro 输入 $2/M、输出 $10/M、缓存命中 $0.20/M（以官网定价页为准）。

### Kimi Code 会员

1. 类型选「Kimi Code 会员（订阅）」，默认带出 `api.kimi.com/coding/v1`。
2. 填会员后台发放的专属 Key，不要填开放平台按量 Key。
3. 模型 ID 用无前缀的 `k3.1-pro` 等。
4. 订阅额度边际成本为 0，建议模型价格设为 0，避免扭曲 AUTO 路由成本分。

## 5. 直接调用 API

```bash
# Kimi 按量付费
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"Kimi 按量付费","provider_type":"kimi_payg","api_key":"<平台 Key>","enabled":true}'

# Kimi Code 会员
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"Kimi Code 会员","provider_type":"kimi_coding_plan","api_key":"<会员专属 Key>","enabled":true}'
```

`base_url` 留空即使用官方默认端点。

## 6. 双协议调用说明

ModelFlow 入站 `POST /v1/chat/completions`（OpenAI，Bearer）与 `POST /v1/messages`（Anthropic，`x-api-key`）都能调用 Kimi Provider，复用同一 ChatService。出站统一由 `kimiplan` 适配器以 OpenAI 兼容协议调用，无需在 Provider 侧配置 Anthropic URL。

## 7. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 incorrect_api_key_error` | 会员 Key 与开放平台 Key 混用，或国际/国内站点 Key 错配 | 按第 1 节配套检查 |
| `invalid_request_error` | K3 系列传了 temperature/top_p/thinking/n 等非固定值 | 适配器已自动移除；手工调用请遵守固定值 |
| `404 model_not_found` | 模型 ID 前缀用错（会员端点填了 `kimi-` 前缀） | 会员用 `k3.1-pro`，按量用 `kimi-k3.1-pro` |
| `429 exceeded_current_quota_error` | 按量余额不足 / 会员额度用尽 | 充值或等待额度重置 |

## 8. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeKimiPayg` / `ProviderTypeKimiCodingPlan`、默认端点、`DefaultBaseURL()`
- `internal/provider/types/plan_catalog.go`：`KimiPaygModels()` / `KimiCodingPlanModels()`
- `internal/provider/adapter/kimiplan/adapter.go`：请求体改写（移除固定参数）与 chat 健康探测
- `migrations/0042_kimi_minimax_provider_types.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue` / `web/src/components/common/ProviderTag.vue`：类型下拉与标签
