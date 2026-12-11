# 智谱 GLM 按量付费与 Coding Plan 接入规范

## 1. 适用范围

ModelFlow 新增两个 Provider 类型，覆盖智谱 GLM 的两种计费模式：

| 类型 | 计费模式 | API Key | 官方 OpenAI 兼容 Base URL |
|---|---|---|---|
| `glm_payg` | 按量付费（标准 API），后付费按实际 Token 计费 | 开放平台标准 API Key | `https://open.bigmodel.cn/api/paas/v4` |
| `glm_coding_plan` | GLM Coding Plan 订阅套餐，按套餐额度抵扣 | 套餐专属 API Key | `https://open.bigmodel.cn/api/coding/paas/v4` |

两种类型的 `base_url` 留空时自动带出上表端点。GLM Coding Plan 官方还提供 Anthropic Messages 端点 `https://open.bigmodel.cn/api/anthropic`，ModelFlow 的 Anthropic 兼容由**网关入站** `POST /v1/messages` 统一承接，出站仍走上述 OpenAI 兼容端点，无需在 Provider 里配置 Anthropic URL。

> 端点与 Key 以智谱开放平台官方文档为准（检索于 2026-11-30）。

## 2. Key / Base URL 隔离（重要）

GLM 标准 API 与 Coding Plan 的 **Key 与 Base URL 互不通用**，且与火山方舟、阿里云百炼的套餐/按量也不可混用。

- `glm_payg` → 标准 API Key + `/api/paas/v4`，消耗账户余额/资源包，**不消耗** Coding Plan 套餐额度。
- `glm_coding_plan` → 套餐专属 Key + `/api/coding/paas/v4`，消耗 Coding Plan 套餐额度。
- 历史「兼容 Key」在调用套餐端点且账号曾拥有套餐时消耗套餐额度，未拥有则走按量；为避免口径漂移，ModelFlow 始终按类型配套使用，不做自动回退。

混用会返回 401/403，或错误地走按量计费通道产生扣费。

## 3. 在界面配置

### GLM Coding Plan

1. 「Provider 管理」→「新增 Provider」，类型选「GLM Coding Plan（订阅套餐）」；名称与 Base URL 自动带出。
2. API Key 填 Coding Plan 套餐专属 Key，不要填标准 API Key。
3. 保存后点「连接测试」。套餐网关不保证实现 `GET /models`，适配器用 `POST /chat/completions` 发极小请求验证鉴权：401 判 degraded，其他 4xx（如探测模型不在套餐内）视为凭据有效、判健康。
4. 模型同步走内置目录（`glm-5.4` / `glm-5.3` / `glm-5.3-flash`），无需上游 `/models`。如需其他模型可在「模型管理」手工新建。
5. 订阅套餐边际成本为 0，建议把该 Provider 下模型价格设为 0，避免扭曲 AUTO 路由成本分。

### GLM 按量付费

1. 类型选「GLM 按量付费」，默认带出 `/api/paas/v4` 端点。
2. API Key 填开放平台标准 API Key。
3. 连接测试与模型同步同样走 chat 探测 + 内置目录。
4. 内置目录：`glm-5.3`、`glm-5.3-flash`、`glm-5.2`、`glm-5.1`、`glm-5`、`glm-5-turbo`、`glm-4.7`、`glm-4.7-flash`、`glm-4.6`、`glm-4.5-air`、`glm-4.5`、`glm-4.5-flash`、`glm-4-long`。
5. **GLM-5.4 暂不在按量目录**：官方文档说明其标准 API 将在安全评估后开放，目前已向 Coding Plan 用户全量开放。
6. 模型同步后按官方价格录入输入/输出单价，价格直接影响 AUTO 路由与预算统计。

## 4. 直接调用 API

```bash
# GLM Coding Plan
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "GLM Coding Plan",
    "provider_type": "glm_coding_plan",
    "api_key": "<套餐专属 Key>",
    "enabled": true
  }'

# GLM 按量付费
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "GLM 按量付费",
    "provider_type": "glm_payg",
    "api_key": "<标准 API Key>",
    "enabled": true
  }'
```

`base_url` 留空即使用官方默认端点。

## 5. 双协议调用说明

ModelFlow 入站提供两套端点，二者都能路由到 GLM Provider，且复用同一套 ChatService（路由、配额、审计、降级逻辑不重复）：

| 入站协议 | 端点 | 认证 |
|---|---|---|
| OpenAI Chat Completions | `POST /v1/chat/completions` | `Authorization: Bearer <ModelFlow API Key>` |
| Anthropic Messages | `POST /v1/messages` | `x-api-key: <ModelFlow API Key>` |

出站统一由 `glmplan` 适配器以 OpenAI 兼容协议调用智谱上游。GLM 的 `thinking.type` 思考开关与通用适配器的 `thinking:{"type":"disabled"}` 一致，推理模型会被关闭思考以避免思考阶段吃满 `max_tokens` 导致正文为空。

## 6. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 InvalidApiKey` | Key 与端点不属于同一计费模式 | 按第 2 节配套检查 |
| `403` | 套餐未订阅/Key 权限不足 | 到控制台开通或换 Key |
| `404 model_not_found` | 模型 ID 不在当前套餐/标准 API 支持列表 | 以控制台列表填写；注意 GLM-5.4 标准 API 尚未开放 |
| `429` | 按量余额不足 / Coding Plan 额度用尽 | 充值或等待额度重置；不会自动切换计费模式 |
| 模型同步列表不全 | 使用内置静态目录快照 | 以控制台最新列表手工新建模型 |

## 7. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeGlmPayg` / `ProviderTypeGlmCodingPlan`、默认端点、`DefaultBaseURL()`
- `internal/provider/types/plan_catalog.go`：`GlmPaygModels()` / `GlmCodingPlanModels()` 内置模型目录
- `internal/provider/adapter/glmplan/adapter.go`：两种类型共用 OpenAI 兼容适配器与 chat 健康探测
- `internal/provider/module.go`：注册适配器包（init 工厂）
- `internal/provider/handler/handlers.go`：创建时空 `base_url` 自动补齐
- `migrations/0041_glm_provider_types.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue`：类型下拉与预设
- `web/src/components/common/ProviderTag.vue`：类型标签
