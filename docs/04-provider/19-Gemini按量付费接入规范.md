# Google Gemini 按量付费接入规范

## 1. 适用范围

| 类型 | 计费模式 | API Key | 官方 Base URL | 出站协议 |
|---|---|---|---|---|
| `gemini_payg` | 按量付费 | Google AI Studio API Key | `https://generativelanguage.googleapis.com/v1beta/openai` | OpenAI 兼容（官方兼容层） |

**必须走 `/v1beta/openai` OpenAI 兼容端点**，不要填 `generativelanguage.googleapis.com/v1beta` 原生端点（那是 Gemini 自有协议，本项目适配器无法解析）。`base_url` 留空自动带出上述默认端点。

来源：Gemini API 文档 OpenAI Compatibility 页，检索于 2026-11-30。

## 2. 鉴权与请求头

```http
POST {base_url}/chat/completions
Authorization: Bearer <GEMINI_API_KEY>
Content-Type: application/json
```

Key 加密存储、不回显。

## 3. 模型同步与健康检查

- **模型同步**：`GET /v1/models` 优先；端点不可达时回退内置目录。
- **健康探测**：内置目录首个模型极小 chat 请求。
- **内置目录**（2026-11-30 快照）：

  | 模型 ID | 名称 | 上下文 | 能力 |
  |---|---|---|---|
  | `gemini-2.5-pro` | Gemini 2.5 Pro | 1M | chat/code/tool_call/json_output/vision/reasoning |
  | `gemini-2.5-flash` | Gemini 2.5 Flash | 1M | chat/code/tool_call/json_output/vision/reasoning |
  | `gemini-2.5-flash-lite` | Gemini 2.5 Flash Lite | 1M | chat/code/json_output/vision |

## 4. 请求与响应适配

标准 OpenAI Chat Completions 协议（经 Gemini 官方兼容层转换），无请求体改写；推理模型默认关闭思考。流式与 usage 帧按通用逻辑处理。注意 Gemini 兼容层对部分 OpenAI 特有字段（如 `logprobs`）支持有限，网关不发送这类字段。

## 5. 配置示例

```bash
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"Google Gemini 按量","provider_type":"gemini_payg","api_key":"<GEMINI_KEY>","enabled":true}'
```

## 6. 验收口径

1. 连接测试 healthy；确认端点含 `/v1beta/openai`。
2. 模型同步返回 Gemini 在线目录；失败回退内置三款。
3. 非流式/流式正文正常，vision 能力标签可见。
4. 用量正确入账，美元计价按控制台换算为人民币后录入（可用每 1M 价格单位）。
