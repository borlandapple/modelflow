# MF-03-010 Anthropic Messages API 兼容接口规范

**项目名称：** ModelFlow AI
**文档版本：** V1.0
**适用范围：** 对外数据面 API（Gateway）
**对应实现：** `internal/gateway/anthropic/`、`internal/gateway/handler/anthropic_handler.go`

---

## 1. 概述

ModelFlow AI 在 OpenAI 兼容接口之外，提供 **Anthropic Messages API** 兼容端点 `POST /v1/messages`，使 Claude Code、Anthropic SDK 等客户端可以直接把 ModelFlow 当作 Anthropic 端点接入。

设计原则：

- **复用同一数据面**：`/v1/messages` 与 `/v1/chat/completions` 共用同一个 `ChatService`，路由（AUTO）、Prompt 改写、预算、审计、熔断、failover、质量引擎完全复用，不重复实现。
- **不改现有接口**：`/v1/chat/completions`、`/v1/models` 行为不变。
- **协议转换在网关层完成**：Anthropic 请求/响应转换为内部 OpenAI 形态后再进入业务链路。

## 2. 端点

```
POST /v1/messages
```

### 2.1 认证

两种方式（Bearer 优先）：

```
Authorization: Bearer <API Key>      # 现有客户端
x-api-key: <API Key>                 # Anthropic 客户端常用
```

`anthropic-version` 头可选，服务端不校验。

### 2.2 请求体

```json
{
  "model": "auto",
  "messages": [
    { "role": "user", "content": "用 Go 写一个令牌桶限流器" }
  ],
  "system": "You are a helpful assistant.",
  "max_tokens": 2000,
  "temperature": 0.7,
  "top_p": 0.9,
  "stop_sequences": ["END"],
  "stream": false,
  "tools": [
    {
      "name": "get_weather",
      "description": "查询天气",
      "input_schema": {
        "type": "object",
        "properties": { "city": { "type": "string" } },
        "required": ["city"]
      }
    }
  ],
  "tool_choice": "auto"
}
```

字段说明：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `model` | string | 是 | 模型名或 `auto` |
| `messages` | array | 是 | `role` 仅 `user` / `assistant`；`content` 可为字符串或内容块数组 |
| `system` | string \| array | 否 | 系统提示；数组时为text块列表 |
| `max_tokens` | int | 是 | 必须为正整数 |
| `temperature` / `top_p` | number | 否 | 采样参数 |
| `top_k` / `stop_sequences` | — | 否 | `top_k` 当前不参与路由，接收但不透传 |
| `stream` | bool | 否 | 流式开关 |
| `tools` | array | 否 | Anthropic 工具定义，`input_schema` 转 OpenAI `function.parameters` |
| `tool_choice` | string \| object | 否 | `auto` / `any` / `none` 或 `{"type":"tool","name":"x"}` |
| `metadata.user_id` | string | 否 | 透传到内部 metadata |

### 2.3 Content 块

`content` 支持字符串或块数组，块 `type` 包括：

- `text`：`{"type":"text","text":"..."}`
- `image`：`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"..."}}`
- `tool_use`：`{"type":"tool_use","id":"tu1","name":"get_weather","input":{...}}`
- `tool_result`：`{"type":"tool_result","tool_use_id":"tu1","content":"sunny","is_error":false}`

**能力边界**：内部协议与所有 Provider 适配器的消息内容目前都是纯字符串，尚无端到端的结构化 `tool_calls` 管线。因此：

- `text` 原样保留；
- `image` 渲染为"已省略多模态输入"的说明文本（不会静默丢弃）；
- `tool_use` / `tool_result` 渲染为带稳定前缀的可解析文本（保留工具名、JSON 参数、结果、错误标记），供模型理解工具交互上下文。

工具**定义**（`tools`）与 `tool_choice` 是完整转换为 OpenAI function 形态的；工具**结果回传**以上述文本方式表达。

## 3. 响应

### 3.1 非流式

```json
{
  "id": "chatcmpl-xxx",
  "type": "message",
  "role": "assistant",
  "model": "qwen3.5:9b",
  "content": [{ "type": "text", "text": "..." }],
  "stop_reason": "end_turn",
  "stop_sequence": null,
  "usage": { "input_tokens": 5, "output_tokens": 134 }
}
```

`stop_reason` 映射：`stop/end_turn → end_turn`、`length → max_tokens`、`tool_calls → tool_use`。

### 3.2 流式（SSE）

`stream:true` 时返回 Anthropic 事件序列：

```
event: message_start
event: content_block_start
event: content_block_delta      (delta.type = text_delta)
event: content_block_stop
event: message_delta            (delta.stop_reason, usage)
event: message_stop
```

`message_delta.usage` 的计数由网关在正文帧结束后采集：入站端点会强制开启内部 `include_usage`，把 OpenAI 风格的独立 usage 帧转换为 Anthropic 的 `usage` 字段；即使上游不返回 token 统计，也会用估算值填充，不会输出 0。

错误以 `event: error` 输出。

## 4. 错误格式

Anthropic 错误信封：

```json
{
  "type": "error",
  "error": { "type": "invalid_request_error", "message": "..." }
}
```

`error.type` 映射：401→`authentication_error`、403/429→`permission_error`、其他 4xx→`invalid_request_error`、5xx→`api_error`。HTTP 状态码与 OpenAI 端点一致。

## 5. 已知限制

1. 结构化 `tool_use` 响应（模型主动发起工具调用）依赖端到端 `tool_calls` 管线，当前未实现；工具交互以文本方式降级表达。
2. 多模态图片输入当前以说明文本替代。
3. `top_k` 接收但不透传。
4. `usage` 在非流式响应中来自内部统计；流式 `message_delta` 的 `input_tokens`/`output_tokens` 始终携带真实计数——入站端点强制让应用层输出 usage 帧并在此采集，Provider 未提供时回退为估算值（与账本同口径），不再恒为 0。
5. 本规范描述的是**入站兼容层**（客户端→ModelFlow）。若要把 ModelFlow 的出站请求直连 Anthropic 官方原生 Messages API，请配置 `anthropic_payg` Provider（见 [`../04-provider/16-Anthropic官方API接入规范.md`](../04-provider/16-Anthropic官方API接入规范.md)）。入站兼容层仍可把请求路由到任意 Provider，与出站协议无关。

## 6. 调用示例

```bash
curl http://localhost:8080/v1/messages \
  -H "x-api-key: mf_dev_key_..." \
  -H "content-type: application/json" \
  -d '{"model":"auto","max_tokens":200,"messages":[{"role":"user","content":"你是谁"}]}'
```
