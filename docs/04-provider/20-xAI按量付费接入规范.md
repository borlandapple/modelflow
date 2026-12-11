# xAI（Grok）按量付费接入规范

## 1. 适用范围

| 类型 | 计费模式 | API Key | 官方 Base URL | 出站协议 |
|---|---|---|---|---|
| `xai_payg` | 按量付费 | xAI API Key | `https://api.x.ai/v1` | OpenAI 兼容 |

`base_url` 留空自动带出默认端点。

来源：xAI API 文档，检索于 2026-11-30。

## 2. 鉴权与请求头

```http
POST {base_url}/chat/completions
Authorization: Bearer <XAI_API_KEY>
Content-Type: application/json
```

Key 加密存储、不回显。

## 3. 模型同步与健康检查

- **模型同步**：`GET /v1/models` 优先；失败回退内置目录。
- **健康探测**：内置目录首个模型极小 chat 请求。
- **内置目录**（2026-11-30 快照）：

  | 模型 ID | 名称 | 上下文 | 能力 |
  |---|---|---|---|
  | `grok-4` | Grok 4 | 128K | chat/code/tool_call/json_output/reasoning |
  | `grok-4-fast-reasoning` | Grok 4 Fast Reasoning | 128K | chat/code/tool_call/json_output/reasoning |
  | `grok-3` | Grok 3 | 128K | chat/code/tool_call/json_output |
  | `grok-3-mini` | Grok 3 Mini | 128K | chat/code/json_output/reasoning |

## 4. 请求与响应适配

标准 OpenAI Chat Completions 协议，无请求体改写；推理模型默认关闭思考。流式 SSE 与 usage 帧按通用逻辑处理。

## 5. 配置示例

```bash
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"xAI Grok 按量","provider_type":"xai_payg","api_key":"<XAI_KEY>","enabled":true}'
```

## 6. 验收口径

1. 连接测试 healthy；模型同步非空。
2. 非流式/流式正文正常，推理模型无空输出。
3. 用量正确入账，美元计价按控制台换算后录入（可用每 1M 价格单位）。
