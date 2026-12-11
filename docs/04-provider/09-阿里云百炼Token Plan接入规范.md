# 阿里云百炼 Token Plan 接入规范

## 1. 适用范围

ModelFlow 新增 `aliyun_token_plan` Provider 类型，用于接入阿里云百炼 Token Plan 个人版/团队版的 OpenAI 兼容端点。

> **使用前请确认订阅条款**：百炼官方说明 Token Plan 个人版仅供个人通过官方指定工具（如 Cursor、Claude Code 等）交互式开发，**禁止用于生产环境自动化服务、批量脚本或后台定时任务**。团队版有坐席与并发限制。若把 ModelFlow 作为后台 API 网关使用，请先确认你的套餐与用途符合阿里云条款。

## 2. 官方接入参数

| 项 | 值 |
|---|---|
| OpenAI 兼容 Base URL | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` |
| API Key | Token Plan 专属 Key，团队版以 `sk-sp-` 开头 |
| 协议 | OpenAI Chat Completions，即 `{base_url}/chat/completions` |
| 模型 ID | 必须属于 Token Plan 个人版或团队版支持的文本生成模型 |

**Key / Base URL 隔离**：Token Plan、Coding Plan、百炼按量付费三者的 API Key 与 Base URL 不可混用。混用会返回 401/403，或错误地走按量计费通道。

个人版与团队版 Key 也不能混用；系统按 Key 自动识别套餐。模型列表以百炼控制台当前支持列表为准，个人版与团队版范围不同。

## 3. 在界面配置

1. 「Provider 管理」→「新增 Provider」。
2. 类型选「阿里云百炼 Token Plan（订阅套餐）」，Base URL 与名称会自动带出。
3. API Key 填 Token Plan 专属 Key（团队版 `sk-sp-` 开头），不要填百炼按量 Key 或 Coding Plan Key。
4. 保存后点「连接测试」。健康检查走 `GET {base_url}/models`；若该端点在套餐下不可用，会显示为 degraded，此时以真实 Chat 调用结果为准。
5. 到「模型管理」手工注册 Token Plan 支持的模型 ID，例如 `qwen3.8-max`、`auto`、`deepseek-v4.1-flash` 等，以控制台列表为准。
6. 建议把该 Provider 下模型价格设为 0：Token Plan 按 Credits 抵扣，不是按美元 token 单价计费，虚构价格会扭曲 AUTO 路由的成本维度。

## 4. 直接调用 API

```bash
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "百炼 Token Plan",
    "provider_type": "aliyun_token_plan",
    "api_key": "sk-sp-xxxxxx",
    "enabled": true
  }'
```

`base_url` 留空即使用官方默认端点。

## 5. 思考参数适配

百炼 OpenAI 兼容接口关闭思考使用顶层 `enable_thinking: false`，不是火山方舟风格的 `thinking:{"type":"disabled"}`。

`aliyunplan` 适配器在模型标记 `supports_reasoning` 或请求要求 `DisableThinking` 时：

- 删除通用 `thinking` 字段；
- 写入 `enable_thinking: false`。

仅思考模式模型无法关闭思考；混合思考模型才支持该开关。`auto` 模型不支持 `thinking_budget`，ModelFlow 不发送该字段。

## 6. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 InvalidApiKey: Invalid API-key provided.` | 用了百炼按量 Key / Coding Plan Key，或订阅过期 | 换 `sk-sp-` Token Plan Key |
| `401 Incorrect API key provided` | 使用通用 Base URL | 改用 Token Plan Base URL |
| `404 model_not_found: Model not exist.` | 模型 ID 不在套餐支持列表，或拼写/大小写错误 | 按控制台列表填写 |
| `403 AccessDenied.Unpurchased` | 个人版调用仅团队版支持的模型 | 换模型或升级团队版 |
| `429 insufficient_quota` | Credits 用尽 | 购买用量包/升级套餐/等待重置；不会自动转按量计费 |
| `429 Requests rate limit exceeded` | 触发限流/并发限制 | 降并发、缩短上下文，等待约 1 分钟后重试 |

## 7. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeAliyunTokenPlan`、`AliyunTokenPlanBaseURL`、`DefaultBaseURL()`
- `internal/provider/adapter/aliyunplan/adapter.go`：适配器与工厂注册
- `internal/provider/adapter/openai_compatible/adapter.go`：可插拔请求体改写钩子
- `internal/provider/handler/handlers.go`：创建时空 `base_url` 自动补齐
- `migrations/0038_aliyun_token_plan_provider_type.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue`：类型下拉与预设
- `web/src/components/common/ProviderTag.vue`：类型标签
- `web/src/views/help/HelpIndex.vue` / `HelpApi.vue`：帮助文案
