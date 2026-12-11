# OpenRouter 按量付费接入规范

## 1. 适用范围

| 类型 | 计费模式 | API Key | 官方 Base URL | 出站协议 |
|---|---|---|---|---|
| `openrouter_payg` | 按量付费（余额或按模型结算） | OpenRouter API Key（`sk-or-` 开头） | `https://openrouter.ai/api/v1` | OpenAI 兼容 |

OpenRouter 是海外常用聚合网关，数百款模型统一接口、自带多上游故障路由。`base_url` 留空自动带出默认端点。

来源：OpenRouter API 文档，检索于 2026-11-30。

## 2. 鉴权与请求头

```http
POST {base_url}/chat/completions
Authorization: Bearer <OPENROUTER_API_KEY>
Content-Type: application/json
```

Key 加密存储、不回显。OpenRouter 支持可选的 `HTTP-Referer` / `X-Title` 头用于排行榜展示，本项目不发送（不影响调用）。

## 3. 模型同步与健康检查

- **模型同步**：`GET /v1/models` 优先——**OpenRouter 的在线列表是权威来源**（模型数量数百，内置目录只是最小回退）。
- **健康探测**：内置目录首个模型极小 chat 请求；探测失败时会尝试目录中其它模型，避免单一模型下线误判 Provider 不健康。
- **内置目录**（2026-11-30 快照，仅用于离线探测）：

  | 模型 ID | 名称 | 上下文 | 能力 |
  |---|---|---|---|
  | `openai/gpt-5` | GPT-5（OpenRouter） | 400K | chat/code/tool_call/json_output/vision/reasoning |
  | `anthropic/claude-sonnet-5` | Claude Sonnet 5（OpenRouter） | 200K | chat/code/tool_call/json_output/vision |
  | `deepseek/deepseek-chat` | DeepSeek Chat（OpenRouter） | 128K | chat/code/tool_call/json_output |
  | `google/gemini-2.5-flash` | Gemini 2.5 Flash（OpenRouter） | 1M | chat/code/tool_call/json_output/vision |

## 4. 请求与响应适配

标准 OpenAI Chat Completions 协议，无请求体改写；模型 ID 形如 `厂商/模型`，`GET /v1/models/{id...}` 路由允许斜杠。推理模型默认关闭思考；流式与 usage 帧按通用逻辑处理。成本按 OpenRouter 实际结算的模型计价——同一 Provider 下不同模型单价可能差异很大，请逐个在模型管理页录入准确价格。

## 5. 配置示例

```bash
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"OpenRouter 按量","provider_type":"openrouter_payg","api_key":"sk-or-xxxxxx","enabled":true}'
```

## 6. 验收口径

1. 连接测试 healthy；模型同步返回 OpenRouter 全量在线目录。
2. 带 `/` 的模型 ID 可正确查询与调用。
3. 非流式/流式正文正常；usage 帧的 Token 数与 OpenRouter 控制台一致。
4. 各模型价格单独录入，成本入账口径正确。
