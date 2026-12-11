# 阿里云百炼 Coding Plan 与按量付费接入规范

## 1. 适用范围

ModelFlow 新增两个 Provider 类型，覆盖百炼另外两种计费模式：

| 类型 | 计费模式 | API Key | 官方 OpenAI 兼容 Base URL |
|---|---|---|---|
| `aliyun_coding_plan` | Coding Plan，固定月费、按调用次数抵扣额度 | 套餐专属 Key（`sk-sp-`） | `https://coding.dashscope.aliyuncs.com/v1` |
| `aliyun_payg` | 按量付费，后付费按实际 Token 消耗计费 | 百炼 API Key（`sk-`） | `https://dashscope.aliyuncs.com/compatible-mode/v1`（华北2/北京，默认带出） |

两种类型的 `base_url` 留空时自动带出上表官方端点；按量付费在其他地域需手动填写：

| 地域 | Base URL |
|---|---|
| 华北2（北京） | `https://dashscope.aliyuncs.com/compatible-mode/v1` |
| 新加坡 | `https://dashscope-intl.aliyuncs.com/compatible-mode/v1` |
| 美国（弗吉尼亚） | `https://dashscope-us.aliyuncs.com/compatible-mode/v1` |
| 其他（工作空间维度） | `https://{WorkspaceId}.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` |

> 端点与 Key 以阿里云官方文档为准，地域之间不通用。

## 2. Key / Base URL 隔离（重要）

百炼 **Token Plan / Coding Plan / 按量付费** 三者的 API Key 与 Base URL **互不通用**，且与火山方舟的按量、Agent Plan、Coding Plan 也不可混用。混用会返回 401/403，或更隐蔽地**错误地走按量计费通道产生扣费**。

- `aliyun_coding_plan` → Coding Plan 专属 Key（`sk-sp-`）+ `coding.dashscope.aliyuncs.com/v1`
- `aliyun_token_plan` → Token Plan 专属 Key（`sk-sp-`）+ `token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`
- `aliyun_payg` → 百炼 Key（`sk-`）+ 对应地域的 `compatible-mode/v1`

同是 `sk-sp-` 的 Token Plan 与 Coding Plan Key 也**不能互换**。

## 3. 在界面配置

### Coding Plan

1. 「Provider 管理」→「新增 Provider」，类型选「阿里云百炼 Coding Plan（订阅套餐）」；名称与 Base URL 自动带出。
2. API Key 填 Coding Plan 套餐专属 Key，不要填 Token Plan 或按量 Key。
3. 保存后点「连接测试」。Coding Plan 网关通常不实现 `GET /models`，适配器改用 `POST /chat/completions` 发 `max_tokens:1` 的极小请求验证鉴权：401 判 degraded，其他 4xx（如探测模型不在套餐内）视为凭据有效、判健康。
4. 到「模型管理」手工新建官方支持的模型 ID，例如 `qwen3-coder-plus`，以控制台当前支持列表为准。套餐网关未提供模型列表接口时「从 Provider 同步」拉不到模型，属正常现象。
5. 订阅套餐边际成本为 0，建议把该 Provider 下模型价格设为 0，避免扭曲 AUTO 路由成本分。

### 按量付费

1. 类型选「阿里云百炼按量付费」，默认带出华北2（北京）端点；若 Key 属于新加坡/弗吉尼亚，手动把 Base URL 改为对应地域端点。
2. API Key 填 `sk-` 开头的百炼 API Key，需与端点地域一致。
3. 连接测试走标准 `GET {base_url}/models`，可正常拉取模型列表。
4. 模型管理页同步模型后，按官方价格录入输入/输出单价；价格直接影响 AUTO 路由成本维度与预算统计。

## 4. 直接调用 API

```bash
# Coding Plan
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "百炼 Coding Plan",
    "provider_type": "aliyun_coding_plan",
    "api_key": "<Coding Plan 专属 Key>",
    "enabled": true
  }'

# 按量付费（华北2/北京）
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "百炼按量付费",
    "provider_type": "aliyun_payg",
    "api_key": "sk-xxxxxx",
    "enabled": true
  }'
```

`base_url` 留空即使用官方默认端点。

## 5. 思考参数适配

与 Token Plan 一致，`aliyunplan` 适配器会把通用 `thinking:{"type":"disabled"}` 改写为百炼顶层 `enable_thinking: false`，避免思考占用输出预算。仅思考模式模型无法关闭思考；混合思考模型才支持该开关。

## 6. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 Incorrect API key provided` | Key 与端点不属于同一计费模式或地域 | 按第 2 节配套检查 |
| `403 AccessDenied.Unpurchased` | 套餐未订阅，或 Key 权限不足 | 到控制台开通/换 Key |
| `404 model_not_found` | 模型 ID 不在当前套餐支持列表 | 以控制台列表填写 |
| `429 insufficient_quota` | 按量账户余额不足 / Coding Plan 额度用尽 | 充值或等待额度重置；不会自动切其他计费模式 |
| 模型同步列表为空 | Coding Plan 网关无 `/models` 接口 | 手工新建模型；连接测试已用 chat 探测验证鉴权 |

## 7. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeAliyunCodingPlan` / `ProviderTypeAliyunPayg`、默认端点、`DefaultBaseURL()`
- `internal/provider/adapter/aliyunplan/adapter.go`：三个百炼计费类型共用适配器与 `enable_thinking` 改写；Coding Plan 使用 chat 健康探测
- `internal/provider/adapter/openai_compatible/adapter.go`：可插拔请求体改写与健康探测钩子
- `internal/provider/handler/handlers.go`：创建时空 `base_url` 自动补齐
- `migrations/0039_aliyun_coding_plan_payg.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue`：类型下拉与预设
- `web/src/components/common/ProviderTag.vue`：类型标签
- `web/src/views/help/HelpIndex.vue` / `HelpApi.vue`：帮助文案
