

# MF-03-002 OpenAI 兼容 API 详细设计说明书

**项目名称：** ModelFlow AI  
**文档编号：** MF-03-002  
**文档版本：** V1.0  
**文档状态：** 第一阶段开发基线  
**所属模块：** Gateway / Application / Provider / Router  
**适用范围：** OpenAI Compatible API  
**技术栈：** Go + Vue 3 + TypeScript  
**基础协议：** HTTP/1.1、HTTP/2、HTTPS、JSON、SSE  

---

# 1. 文档目的

## 1.1 编写目的

本文档详细定义 ModelFlow AI 对外提供的 OpenAI Compatible API，包括：

1. Chat Completions 请求接口。
2. 非流式响应接口。
3. SSE 流式响应接口。
4. Models 模型列表接口。
5. Tool Calling 工具调用兼容。
6. JSON Mode 和 Structured Outputs 兼容。
7. 多模态消息格式的兼容边界。
8. Token Usage 统计。
9. AUTO 模型路由。
10. Prompt 优化与模型适配。
11. Provider 错误转换。
12. 流式中断、超时、重试和故障处理。
13. OpenAI SDK 兼容性测试。
14. Go 后端接口、结构体和开发验收要求。

本文档是第一阶段 Gateway 对外接口实现的直接开发依据。

## 1.2 设计目标

实现以下调用体验：

原始 OpenAI 调用：

```python
from openai import OpenAI

client = OpenAI(
    api_key="OPENAI_API_KEY",
    base_url="https://api.openai.com/v1"
)
```

改为：

```python
from openai import OpenAI

client = OpenAI(
    api_key="MODEL_FLOW_API_KEY",
    base_url="http://localhost:8080/v1"
)
```

调用代码基本不变：

```python
response = client.chat.completions.create(
    model="auto",
    messages=[
        {"role": "user", "content": "解释一下 Go Context"}
    ]
)

print(response.choices[0].message.content)
```

ModelFlow AI 在内部完成：

```text
OpenAI Compatible Request
          |
          v
       Gateway
          |
          v
    Authentication
          |
          v
     Application
          |
          v
    Prompt Engine
          |
          v
       Router
          |
          v
      Provider
          |
          v
       Quality
          |
          v
     Cost / Budget
          |
          v
 OpenAI Compatible Response
```

## 1.3 第一阶段实现边界

| 功能 | 第一阶段 | 优先级 |
|---|---|---|
| Chat Completions | 必须 | P0 |
| 非流式响应 | 必须 | P0 |
| SSE 流式响应 | 必须 | P0 |
| Models | 必须 | P0 |
| AUTO 路由 | 必须 | P0 |
| 指定模型调用 | 必须 | P0 |
| System/User/Assistant 消息 | 必须 | P0 |
| Developer/Tool 消息 | 必须 | P0 |
| Tool Calling | 基础支持 | P0 |
| Tool Choice | 按能力支持 | P1 |
| JSON Object | 支持 | P1 |
| JSON Schema | 按能力支持 | P1 |
| Usage 统计 | 必须 | P0 |
| Prompt 优化 | 可配置 | P0 |
| 上下文压缩 | 可配置 | P1 |
| 图像输入 | 架构预留 | P2 |
| 音频输入输出 | 暂不实现 | P2 |
| Embeddings | 暂不实现 | P2 |
| Responses API | 暂不实现 | P2 |

第一阶段不得为了追求接口数量而实现不完整的兼容接口。

未实现的接口应返回明确错误。

---

# 2. API 基础定义

## 2.1 基础地址

默认开发地址：

```text
http://localhost:8080
```

生产环境示例：

```text
https://ai.example.com
```

API 基础路径：

```text
/v1
```

## 2.2 接口清单

| HTTP | Path | 功能 | 优先级 |
|---|---|---|---|
| POST | `/v1/chat/completions` | 聊天补全 | P0 |
| GET | `/v1/models` | 模型列表 | P0 |
| GET | `/v1/models/{model}` | 模型详情 | P2 |

未来扩展：

| HTTP | Path | 功能 |
|---|---|---|
| POST | `/v1/embeddings` | 向量生成 |
| POST | `/v1/responses` | Responses API |
| POST | `/v1/audio/transcriptions` | 语音转文字 |
| POST | `/v1/audio/speech` | 文字转语音 |
| POST | `/v1/images/generations` | 图像生成 |

## 2.3 认证规范

所有模型调用接口默认要求：

```http
Authorization: Bearer mf_live_xxxxxxxxxxxxxxxxx
```

其他 Header：

```http
Content-Type: application/json
Accept: application/json
X-Request-ID: optional-request-id
X-Idempotency-Key: optional-idempotency-key
```

API Key 由 ModelFlow Auth 模块验证。

认证成功后生成：

```go
type GatewayIdentity struct {
    TenantID string
    UserID   string
    APIKeyID string

    Scopes []string

    RPMLimit       int
    TPMLimit       int
    ConcurrencyLimit int
}
```

客户端不能通过请求体修改上述身份信息。

## 2.4 Model 字段约定

ModelFlow AI 支持三类模型标识。

### AUTO 模型

```json
{
  "model": "auto"
}
```

含义：交由 Router 自动选择模型。

AUTO 不是一个真实 Provider 模型，而是一个逻辑模型入口。

### 指定模型

```json
{
  "model": "deepseek-chat"
}
```

含义：请求指定逻辑模型。

是否允许调用，由 API Key 权限、Model Registry 和租户配置共同决定。

### 模型别名

```json
{
  "model": "coding-best"
}
```

含义：调用预先配置的模型别名。

别名可以映射到一个模型，也可以对应受限的模型候选集合。

别名不允许绕过权限、预算、能力检查和隐私策略。

---

# 3. Chat Completions 请求结构

## 3.1 接口定义

```http
POST /v1/chat/completions
```

Content-Type：

```text
application/json
```

## 3.2 完整请求示例

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "system",
      "content": "你是一个专业的 Go 语言开发助手。"
    },
    {
      "role": "user",
      "content": "解释一下 Go Context，并给出一个示例。"
    }
  ],
  "temperature": 0.7,
  "top_p": 1,
  "max_tokens": 2048,
  "stream": false,
  "presence_penalty": 0,
  "frequency_penalty": 0,
  "stop": null,
  "user": "demo-user"
}
```

## 3.3 请求字段定义

| 字段 | 类型 | 必需 | 默认值 | 说明 |
|---|---|---|---|---|
| model | string | 是 | 无 | 模型名称或 auto |
| messages | array | 是 | 无 | 消息列表 |
| temperature | number | 否 | Provider 默认值 | 采样温度 |
| top_p | number | 否 | Provider 默认值 | 核采样参数 |
| n | integer | 否 | 1 | 返回候选数量 |
| stream | boolean | 否 | false | 是否流式 |
| stop | string/array | 否 | null | 停止序列 |
| max_tokens | integer | 否 | Provider 默认值 | 最大生成 Token |
| max_completion_tokens | integer | 否 | 无 | 最大生成 Token 的新字段 |
| presence_penalty | number | 否 | 0 | 存在惩罚 |
| frequency_penalty | number | 否 | 0 | 频率惩罚 |
| logit_bias | object | 否 | 无 | Token 偏置 |
| user | string | 否 | 无 | 客户端业务标识 |
| seed | integer | 否 | 无 | 随机种子 |
| tools | array | 否 | 无 | 工具定义 |
| tool_choice | string/object | 否 | auto | 工具选择策略 |
| parallel_tool_calls | boolean | 否 | Provider 默认值 | 并行工具调用 |
| response_format | object | 否 | 无 | 响应格式要求 |
| stream_options | object | 否 | 无 | 流式选项 |
| metadata | object | 否 | 无 | 客户端扩展元数据 |

字段支持情况必须与实际实现和 Provider 能力保持一致。

## 3.4 参数校验

### model

- 必须非空。
- 最大长度建议 128 字符。
- 只能引用已注册逻辑模型或 `auto`。
- 不允许使用任意 URL 作为模型名称。
- 不允许通过模型名称访问任意 Provider。

### messages

- 必须是非空数组。
- 默认最多 1000 条消息。
- role 必须合法。
- 每条消息必须符合对应 role 的结构。
- 所有消息合计不能超过请求体限制。
- 不得静默删除消息。
- 不得改变消息顺序。

### temperature

建议范围：

```text
0 <= temperature <= 2
```

如果目标模型不支持该参数，按照参数兼容策略返回错误或执行明确记录的安全降级。

不能静默宣称参数已经生效。

### top_p

建议范围：

```text
0 <= top_p <= 1
```

### n

第一阶段建议只支持：

```text
n = 1
```

如果请求 `n > 1`，应返回明确的参数不支持错误，避免错误地只返回一个结果却声称支持多个候选。

后续实现多候选时，必须定义多候选路由、成本和 Usage 统计方式。

### max_tokens

必须大于 0。

当同时出现：

```json
{
  "max_tokens": 1024,
  "max_completion_tokens": 2048
}
```

第一阶段应采用以下策略：

1. 两者均出现且数值相同：接受。
2. 两者均出现但数值不同：返回参数冲突错误。
3. 只有 `max_completion_tokens`：使用该值。
4. 只有 `max_tokens`：使用该值。
5. 均未出现：使用模型默认值或 Provider 默认值。

---

# 4. Messages 消息结构

## 4.1 支持的 Role

| Role | 支持 | 说明 |
|---|---|---|
| system | 是 | 系统消息 |
| developer | 是 | 开发者消息 |
| user | 是 | 用户消息 |
| assistant | 是 | 助手消息 |
| tool | 是 | 工具返回消息 |

## 4.2 System 消息

示例：

```json
{
  "role": "system",
  "content": "你是一个专业的技术助手。"
}
```

处理要求：

- 默认不可优化。
- 默认不可压缩。
- 不可与 User 消息合并。
- 必须保留原始内容。
- 只有用户显式启用对应策略，并且策略允许时，才能对受保护范围以外的内容进行处理。

系统安全策略不能由普通 Prompt 优化器修改。

## 4.3 Developer 消息

示例：

```json
{
  "role": "developer",
  "content": "回答时必须使用中文。"
}
```

处理要求与 System 消息一致，默认保护。

## 4.4 User 消息

示例：

```json
{
  "role": "user",
  "content": "解释一下 Go Context。"
}
```

用户消息是 Prompt 优化的主要候选对象。

允许：

- 冗余语句压缩。
- 自然语言结构整理。
- 任务要求提取。
- 上下文压缩。
- 表达清晰化。

必须保护：

- 用户明确指定的原文。
- 代码块。
- API 路径。
- 文件名。
- 变量名。
- 数字。
- 金额。
- 日期。
- 业务标识符。
- 用户明确要求保留的内容。

任何优化都必须经过验证。

## 4.5 Assistant 消息

示例：

```json
{
  "role": "assistant",
  "content": "之前模型生成的回答。"
}
```

通常作为历史上下文保留。

默认不对历史 Assistant 消息进行语义改写。

## 4.6 Tool 消息

示例：

```json
{
  "role": "tool",
  "tool_call_id": "call_123",
  "content": "{\"status\":\"ok\"}"
}
```

必须保留：

- tool_call_id。
- 工具返回内容。
- 消息顺序。
- 工具执行状态。

原始工具输出必须保存。

允许将工具输出压缩为后续模型使用的上下文版本，但不能覆盖原始输出。

## 4.7 多模态 Content

OpenAI Compatible API 的消息内容不一定是字符串，也可能是数组。

例如：

```json
{
  "role": "user",
  "content": [
    {
      "type": "text",
      "text": "描述这张图片。"
    },
    {
      "type": "image_url",
      "image_url": {
        "url": "https://example.com/image.png"
      }
    }
  ]
}
```

第一阶段：

- 必须支持纯文本 Content。
- 必须正确识别多模态 Content。
- 不支持的模态必须明确拒绝。
- 不得将图片对象转换为普通字符串。
- 不得在不支持图像输入的情况下丢弃图片信息后继续调用模型。

图像输入作为 P2 扩展，但消息数据结构应从一开始支持多态 Content。

建议内部结构：

```go
type MessageContent interface {
    IsMessageContent()
}

type TextContent struct {
    Type string
    Text string
}

type ImageURLContent struct {
    Type     string
    ImageURL ImageURL
}

type ImageURL struct {
    URL    string
    Detail string
}
```

具体反序列化可采用自定义 JSON Unmarshal。

---

# 5. Prompt 优化与请求保护

## 5.1 总体流程

```mermaid
flowchart TD
    A[接收原始请求] --> B[保存原始请求快照]
    B --> C[解析消息结构]
    C --> D[识别受保护字段]
    D --> E[执行规则压缩]
    E --> F[判断是否需要智能优化]
    F --> G[执行智能优化]
    G --> H[上下文压缩]
    H --> I[模型参数适配]
    I --> J[优化结果验证]
    J --> K{验证通过?}
    K -->|是| L[生成最终请求]
    K -->|否| M[恢复原始请求]
    L --> N[交给 Router]
    M --> N
```

## 5.2 优化策略

支持四种优化能力：

| 优化能力 | 说明 | 默认状态 |
|---|---|---|
| RULE_COMPRESS | 基于规则压缩 | 开启 |
| SMART_OPTIMIZE | 智能语义优化 | 按策略开启 |
| CONTEXT_COMPRESS | 历史上下文压缩 | 按策略开启 |
| MODEL_ADAPT | 模型适配 | 按需开启 |

整体优化范围：

```text
ALL
```

但是 ALL 不是无条件修改所有内容。

必须遵循消息角色保护规则和内容保护规则。

## 5.3 默认保护字段

以下内容默认不可修改：

```text
System Prompt
Developer Prompt
Tool Definition
Function Schema
JSON Schema
Tool Call ID
API Path
代码块
变量名
文件名
金额
日期
数字
业务标识符
```

## 5.4 原始请求快照

必须保存以下信息：

```go
type OriginalRequestSnapshot struct {
    RequestID string
    TenantID  string

    OriginalBody []byte
    BodyHash     string

    CreatedAt time.Time
}
```

原始请求保存策略应遵守租户隐私配置和数据保留策略。

如果租户关闭正文持久化，则只保留必要的结构化元数据和不可逆摘要，并确保后续处理不依赖已被丢弃的正文。

## 5.5 优化失败

如果出现：

- 优化器超时。
- 优化器异常。
- 保护片段丢失。
- 消息顺序改变。
- JSON Schema 被修改。
- 工具定义被修改。
- 优化结果无法解析。

必须恢复原始请求。

优化失败不能阻断原始请求，除非租户配置了强制优化模式且策略明确要求失败即拒绝。

## 5.6 优化收益计算

记录：

```text
原始 Prompt Token
优化后 Prompt Token
优化器输入 Token
优化器输出 Token
优化器自身费用
优化耗时
实际调用模型 Token
质量验证结果
```

不能仅使用：

```text
原始 Token - 优化后 Token
```

计算收益。

应考虑优化器本身消耗的 Token 和费用。

---

# 6. Tool Calling 详细设计

## 6.1 请求示例

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "user",
      "content": "查询北京今天的天气。"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "查询指定城市天气",
        "parameters": {
          "type": "object",
          "properties": {
            "city": {
              "type": "string",
              "description": "城市名称"
            }
          },
          "required": [
            "city"
          ],
          "additionalProperties": false
        }
      }
    }
  ],
  "tool_choice": "auto"
}
```

## 6.2 Tool 定义结构

```go
type Tool struct {
    Type     string         `json:"type"`
    Function FunctionSchema `json:"function"`
}

type FunctionSchema struct {
    Name        string          `json:"name"`
    Description string          `json:"description,omitempty"`
    Parameters  json.RawMessage `json:"parameters"`
    Strict      *bool           `json:"strict,omitempty"`
}
```

## 6.3 Tool Choice

支持：

| 值 | 说明 | 优先级 |
|---|---|---|
| auto | 模型自行判断 | P0 |
| none | 不调用工具 | P0 |
| required | 必须调用工具 | P1 |
| 指定 Function | 强制使用指定工具 | P1 |

请求：

```json
{
  "tool_choice": "auto"
}
```

指定工具：

```json
{
  "tool_choice": {
    "type": "function",
    "function": {
      "name": "get_weather"
    }
  }
}
```

如果 Provider 不支持对应 Tool Choice 模式，必须通过能力判断决定是否可以安全降级。

不能将 `required` 静默改成 `auto`。

## 6.4 Tool Calling 响应

```json
{
  "id": "chatcmpl-mf-123",
  "object": "chat.completion",
  "created": 1794652200,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": null,
        "tool_calls": [
          {
            "id": "call_123",
            "type": "function",
            "function": {
              "name": "get_weather",
              "arguments": "{\"city\":\"北京\"}"
            }
          }
        ]
      },
      "finish_reason": "tool_calls"
    }
  ],
  "usage": {
    "prompt_tokens": 500,
    "completion_tokens": 100,
    "total_tokens": 600
  }
}
```

## 6.5 工具调用责任边界

ModelFlow AI 只负责模型生成的工具调用请求格式。

除非明确实现独立的工具执行模块，否则不得自动执行客户端定义的工具。

第一阶段建议：

- 接收工具定义。
- 将工具定义传递给支持工具调用的 Provider。
- 解析模型返回的 tool_calls。
- 将 tool_calls 原样返回客户端。
- 客户端执行工具。
- 客户端将工具结果作为 tool 消息再次提交。

工具执行必须由客户端或明确授权的 Tool Runtime 负责。

## 6.6 Tool Schema 保护

工具定义必须作为受保护数据。

Prompt Engine 不得：

- 修改 Function Name。
- 删除 Parameters。
- 修改 Required。
- 修改 JSON Schema。
- 修改 Tool Call ID。
- 将工具说明与用户文本合并。

如果 Provider 对 JSON Schema 有额外限制，必须由适配层明确转换，并记录兼容转换结果。

## 6.7 工具调用历史

完整流程：

```text
User Message
    |
    v
ModelFlow
    |
    v
Provider Model
    |
    v
Tool Calls
    |
    v
Client Executes Tool
    |
    v
Tool Result
    |
    v
ModelFlow
    |
    v
Final Answer
```

Tool Call 和 Tool Result 必须保持关联。

不能在 Prompt 压缩时丢失 `tool_call_id`。

## 6.8 副作用与重试

如果工具调用可能产生副作用，例如：

- 转账。
- 创建订单。
- 删除文件。
- 发送邮件。
- 修改数据库。

不能无条件重试整个工具调用流程。

必须根据调用状态、幂等键和工具执行记录判断。

---

# 7. JSON Mode 与 Structured Outputs

## 7.1 JSON Object

请求：

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "user",
      "content": "返回一个包含姓名和年龄的 JSON 对象。"
    }
  ],
  "response_format": {
    "type": "json_object"
  }
}
```

目标行为：

- 模型输出合法 JSON 对象。
- 尽可能使用 Provider 原生 JSON Mode。
- 不支持时，只有在明确允许且经过验证的情况下才能降级。
- 不得直接返回未经验证的非法 JSON 并声称 JSON Mode 成功。

## 7.2 JSON Schema

请求：

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "user",
      "content": "提取人员信息。"
    }
  ],
  "response_format": {
    "type": "json_schema",
    "json_schema": {
      "name": "person",
      "strict": true,
      "schema": {
        "type": "object",
        "properties": {
          "name": {
            "type": "string"
          },
          "age": {
            "type": "integer"
          }
        },
        "required": [
          "name",
          "age"
        ],
        "additionalProperties": false
      }
    }
  }
}
```

## 7.3 JSON Schema 验证

ModelFlow 应具备独立的结构验证能力。

建议流程：

```text
Request
   |
   v
Parse JSON Schema
   |
   v
Check Provider Capability
   |
   v
Route Model
   |
   v
Call Provider
   |
   v
Parse Output JSON
   |
   v
Validate Schema
   |
   v
Pass / Fail
```

验证失败时：

1. 记录错误类型。
2. 记录验证失败位置。
3. 不得修改原始 Schema。
4. 根据 Application 策略决定是否进行有限修复或升级。
5. 记录额外模型调用成本。
6. 不得无限重试。

第一阶段至少支持常见 JSON Schema 结构：

- type。
- properties。
- required。
- additionalProperties。
- enum。
- items。
- minimum。
- maximum。
- minLength。
- maxLength。
- pattern。

完整 JSON Schema 规范的支持范围需要明确标记，不能宣称全部兼容。

---

# 8. SSE 流式接口详细设计

## 8.1 请求

```json
{
  "model": "auto",
  "messages": [
    {
      "role": "user",
      "content": "请介绍一下 Go 语言。"
    }
  ],
  "stream": true
}
```

## 8.2 HTTP 响应 Header

```http
HTTP/1.1 200 OK
Content-Type: text/event-stream
Cache-Control: no-cache
Connection: keep-alive
X-Accel-Buffering: no
X-Request-ID: req_123456
```

`Connection` Header 在 HTTP/2 中不应发送，实际响应应由 HTTP 协议版本决定。

## 8.3 SSE 数据格式

每个事件：

```text
data: {JSON}

```

结束：

```text
data: [DONE]

```

## 8.4 首个 Chunk

```json
{
  "id": "chatcmpl-mf-123",
  "object": "chat.completion.chunk",
  "created": 1794652200,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "delta": {
        "role": "assistant"
      },
      "finish_reason": null
    }
  ]
}
```

## 8.5 内容 Chunk

```json
{
  "id": "chatcmpl-mf-123",
  "object": "chat.completion.chunk",
  "created": 1794652200,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "delta": {
        "content": "Go 是一种编程语言。"
      },
      "finish_reason": null
    }
  ]
}
```

## 8.6 最终 Chunk

```json
{
  "id": "chatcmpl-mf-123",
  "object": "chat.completion.chunk",
  "created": 1794652200,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "delta": {},
      "finish_reason": "stop"
    }
  ]
}
```

随后：

```text
data: [DONE]

```

## 8.7 流式 Tool Calling

Tool Calling 必须正确处理：

- tool_calls.index。
- tool_calls.id。
- function.name。
- function.arguments。

Provider 可能将 Function Name 和 Arguments 拆分为多个 Chunk。

ModelFlow 必须保持增量输出，不得要求每个 Chunk 都是完整 JSON。

示例：

```text
data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_123","type":"function","function":{"name":"get_weather","arguments":""}}]}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":"}}]}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"北京\"}"}}]}}]}

```

客户端负责累积和解析最终工具参数。

## 8.8 Stream Options

请求：

```json
{
  "stream": true,
  "stream_options": {
    "include_usage": true
  }
}
```

`include_usage=true` 时，ModelFlow 在正文帧全部输出后、`[DONE]` 之前追加一个**独立 Usage Chunk**。该帧 `choices` 为空数组（不是 `null`），`usage` 携带本次请求的输入/输出/总 Token。未设置或为 `false` 时流中不会出现 `usage` 字段，行为与旧版一致。

示例：

```json
{
  "id": "chatcmpl-mf-123",
  "object": "chat.completion.chunk",
  "model": "deepseek-chat",
  "choices": [],
  "usage": {
    "prompt_tokens": 1200,
    "completion_tokens": 350,
    "total_tokens": 1550
  }
}
```

Usage Chunk 出现在 `[DONE]` 之前，顺序为：正文帧（含 `finish_reason`）→ Usage Chunk → `data: [DONE]`。AUTO（`model:"auto"`）与非 AUTO 路径均支持；`model` 字段与正文帧保持一致（AUTO 为实际选中的模型）。

Usage 数值与 `usage_ledger` 账本口径一致：

1. Provider 返回 token 统计时直接使用（含流式最后一帧的 usage、Anthropic `message_delta` 的 usage）。
2. Provider 未提供时，用通用估算补齐输入/输出 Token。
3. 估算来源在账本中标记 `is_estimated=true`，SSE 帧不区分精度。
4. 缓存命中 Token 属输入子集，不额外加总到 `prompt_tokens`。

### 8.8.1 响应缓存与可靠性（实现状态）

**响应缓存**（默认关闭，`MOMELFLOW_RESPONSE_CACHE_ENABLED=true` 开启，需迁移 `0046`）：缓存 key 由归一化 prompt、实际选中模型、采样参数（temperature / top_p / max_tokens / response_format）与流式选项计算得出。命中时直接回放完整响应（非流式 JSON 或流式帧序列，含 Usage Chunk），**不写 `request_records` / `call_records` / `usage_ledger`，也不走预算预留与结算**，因此响应中的 token 统计来自首次调用。缓存按租户严格隔离，工具调用请求与空消息不缓存；客户端可用 `metadata.modelflow_cache=false`（或 `{"enabled":false}`）单次跳过。默认 TTL 10 分钟，由 `MOMELFLOW_RESPONSE_CACHE_TTL` 调整。缓存查询/写回失败一律降级为未命中，不改变接口语义。

**出站重试**：Provider 返回 429、超时或 5xx（连接错误）时，在拿到 200 响应头之前按指数退避 + full jitter 重试，最多额外 `MOMELFLOW_PROVIDER_RETRY_MAX_ATTEMPTS` 次（默认 2，可通过 `MOMELFLOW_PROVIDER_RETRY_MAX_DELAY` / `BASE_DELAY` 调整）。尊重上游 `Retry-After`（delta-seconds 与 HTTP-date），等待时间不超过请求剩余 deadline。401/403/404/402、参数错误与预算错误不重试；流式一旦开始转发 chunk 即不再重试，避免重复输出。重试与 AUTO failover 协同：先对同一 Provider 退避重试，仍失败才切换候选。

**并发闸门**：`MOMELFLOW_SERVER_MAX_CONCURRENT_REQUESTS > 0` 时，数据面同时最多放行 N 个请求，超出部分排队等待 `MOMELFLOW_SERVER_CONCURRENCY_QUEUE_TIMEOUT`（默认 2s），超时返回 `503` + `Retry-After: 1`：

```json
{
  "error": {
    "message": "server overloaded: maximum concurrent requests reached",
    "type": "server_error",
    "param": null,
    "code": "server_error"
  }
}
```

`POST /v1/messages` 的同场景返回 Anthropic 错误信封 `{"type":"error","error":{"type":"api_error","message":"..."}}`。`/health`、`/ready`、`/metrics` 与 `/api/v1/config/public` 不受闸门影响。

## 8.9 SSE 心跳

建议心跳：

```text
: ping

```

默认间隔：

```text
15 秒
```

心跳不能被当成模型内容返回给客户端。

## 8.10 客户端断开

客户端断开时：

- 取消 Provider 请求 Context。
- 停止继续读取上游流。
- 释放并发资源。
- 记录请求中断状态。
- 根据实际已产生的 Token 结算费用。
- 不得将未完成请求错误标记为正常成功。

## 8.11 流式错误处理

必须区分：

### 尚未提交响应头

可以返回标准 HTTP 错误响应。

### 已提交 SSE 响应头，但尚未输出可见内容

可以按内部协议发送错误事件，但不能再返回普通 JSON HTTP 错误响应。

### 已输出可见内容

不能切换模型后拼接输出。

应发送受控的 SSE 错误事件，随后关闭流。

示例：

```text
data: {"error":{"message":"Upstream provider connection failed","type":"server_error","code":"provider_stream_failed"}}

```

如果已经无法可靠写入错误事件，应直接关闭连接，并在服务端记录完整错误。

## 8.12 SSE 重试与模型升级

严格规则：

| 阶段 | 是否允许跨模型重试 |
|---|---|
| Provider 请求前 | 允许 |
| Provider 已连接但未输出内容 | 满足安全条件时允许 |
| 已收到上游内容但尚未对客户端输出 | 需要判断请求状态和副作用 |
| 已向客户端输出内容 | 禁止直接拼接其他模型结果 |
| 已产生工具调用副作用 | 禁止无条件重试 |

第一阶段建议：

**流式请求在首个可见内容输出后不进行自动模型升级。**

---

# 9. 非流式响应详细设计

## 9.1 正常响应

```json
{
  "id": "chatcmpl-mf-123456",
  "object": "chat.completion",
  "created": 1794652200,
  "model": "deepseek-chat",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "Go Context 是 Go 标准库提供的上下文管理机制。"
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 1200,
    "completion_tokens": 350,
    "total_tokens": 1550
  }
}
```

## 9.2 model 字段

响应中的 `model` 默认返回实际使用的模型标识。

如果请求：

```json
{
  "model": "auto"
}
```

响应：

```json
{
  "model": "deepseek-chat"
}
```

ModelFlow 内部另外保存：

- requested_model。
- selected_model。
- provider_model。
- provider_id。
- route_strategy。

不能把 AUTO 直接写入实际 Provider 模型字段。

## 9.3 ModelFlow 扩展字段

允许在响应根节点附加：

```json
{
  "model_flow": {
    "request_id": "req_123456",
    "requested_model": "auto",
    "selected_model": "deepseek-chat",
    "provider": "deepseek",
    "route_strategy": "AUTO",
    "prompt_optimized": true
  }
}
```

规则：

- 扩展字段不能影响标准 OpenAI 字段。
- 可以通过配置关闭。
- 不得包含 Provider Secret。
- 不得泄露内部 IP、内部错误堆栈。
- 不得暴露其他租户的信息。

如果请求的客户端不兼容扩展字段，可以关闭扩展信息输出。

---

# 10. Models API

## 10.1 接口

```http
GET /v1/models
```

## 10.2 响应示例

```json
{
  "object": "list",
  "data": [
    {
      "id": "auto",
      "object": "model",
      "created": 1794652200,
      "owned_by": "modelflow"
    },
    {
      "id": "deepseek-chat",
      "object": "model",
      "created": 1794652200,
      "owned_by": "modelflow"
    },
    {
      "id": "qwen-local",
      "object": "model",
      "created": 1794652200,
      "owned_by": "modelflow"
    }
  ]
}
```

## 10.3 模型过滤规则

返回模型必须满足：

- 已启用。
- 所属租户可访问。
- API Key 有权限访问。
- Provider 已配置。
- 模型没有被管理员禁用。

AUTO 是否返回由租户策略决定。

## 10.4 模型信息来源

Models API 从 Model Registry 获取数据。

不得直接读取 Provider 接口拼接模型列表。

Provider 发现模型后，必须先进入 Registry，经管理员确认或符合自动注册策略后，才能对外开放。

---

# 11. AUTO 路由详细设计

## 11.1 路由输入

Application 将以下信息提交给 Router：

```go
type RouteRequest struct {
    RequestID string
    TenantID  string

    RequestedModel string

    Messages       []Message
    EstimatedInputTokens int
    MaxOutputTokens      int

    Stream bool

    RequiredCapabilities []string

    PrivacyLevel string
    BudgetLimit  Money

    TaskType       string
    Complexity     float64
    QualityTarget  float64
}
```

## 11.2 硬过滤

Router 首先执行硬过滤：

```text
模型是否启用
    |
    v
Provider 是否健康
    |
    v
能力是否满足
    |
    v
上下文窗口是否足够
    |
    v
权限是否允许
    |
    v
隐私策略是否允许
    |
    v
预算是否允许
    |
    v
并发是否可用
    |
    v
进入评分
```

不满足任何硬条件的模型不得进入评分。

## 11.3 评分

默认评分权重：

| 维度 | 权重 |
|---|---:|
| Capability | 0.35 |
| Quality | 0.25 |
| Cost | 0.20 |
| Latency | 0.10 |
| Reliability | 0.10 |

总分：

\[
Score = 0.35C + 0.25Q + 0.20K + 0.10L + 0.10R
\]

其中：

- C：能力匹配度。
- Q：历史质量得分。
- K：成本得分。
- L：延迟得分。
- R：可靠性得分。

权重可由管理后台配置。

各维度必须归一化，评分策略需要记录版本。

## 11.4 成本评价

不能简单使用输入 Token 单价作为成本评分。

至少考虑：

```text
预计输入 Token
预计输出 Token
输入 Token 单价
输出 Token 单价
缓存 Token 价格
历史实际调用成本
本地模型资源成本
```

本地 Ollama 模型的成本不能默认为零。

## 11.5 质量评价

质量数据可以来自：

- 历史任务成功率。
- 用户反馈。
- 结构化输出通过率。
- 工具调用成功率。
- 质量验证结果。
- 特定任务类型表现。

不能仅依据模型参数量或名称推断质量。

## 11.6 路由结果

```go
type RouteDecision struct {
    RequestID string

    RequestedModel string
    SelectedModel  string
    ProviderID     string

    Strategy string

    CandidateModels []RouteCandidate

    Score float64

    DecisionReason []string

    PolicyVersion string
}
```

每次 AUTO 路由必须保存决策记录。

---

# 12. 指定模型与自动模型升级

## 12.1 指定模型

当用户请求：

```json
{
  "model": "deepseek-chat"
}
```

系统必须优先执行指定模型调用。

如果该模型不可用：

- 默认返回模型不可用错误。
- 如果租户启用了安全故障转移，可以选择经过授权的替代模型。
- 替代模型必须满足能力、隐私、预算和权限要求。
- 响应中必须返回实际模型名称。
- 必须记录原模型与替代模型。

不能静默切换模型。

## 12.2 AUTO 模式

AUTO 模式允许 Router 选择最适合当前任务的模型。

可考虑：

- 任务复杂度。
- 任务类型。
- 能力匹配。
- 历史质量。
- 成本。
- 延迟。
- Provider 可靠性。
- 租户隐私策略。
- 预算剩余。
- 模型并发。

## 12.3 质量升级

Quality 只负责输出评估结果。

Application 根据评估结果决定：

- 接受结果。
- 重新生成。
- 切换更高能力模型。
- 返回失败。
- 请求用户调整要求。

升级必须有最大次数限制。

第一阶段建议默认最多进行一次质量升级，具体可配置。

## 12.4 升级成本

每次升级都必须独立记录：

- 原始调用费用。
- 升级调用费用。
- Prompt 优化费用。
- Token Usage。
- 最终有效任务成本。

不能只统计最后一个模型的成本。

---

# 13. Token Usage 详细设计

## 13.1 Usage 结构

标准响应：

```json
{
  "usage": {
    "prompt_tokens": 1200,
    "completion_tokens": 350,
    "total_tokens": 1550
  }
}
```

内部扩展：

```go
type UsageResult struct {
    PromptTokens     int64
    CompletionTokens int64
    TotalTokens      int64

    CachedTokens     int64
    ReasoningTokens  int64

    Source string

    IsEstimated bool
    Confidence  float64
}
```

## 13.2 统计优先级

Token 统计顺序：

1. Provider 返回的实际 Usage。
2. 模型专属 Tokenizer。
3. 通用 Token 估算。

所有统计必须记录来源。

建议来源：

```text
provider_usage
model_tokenizer
generic_estimation
```

## 13.3 估算规则

当 Provider 没有返回 Usage 时：

- 使用对应模型 Tokenizer。
- 无法确定模型 Tokenizer 时，使用通用估算。
- 估算结果标记为 estimated。
- 不能把估算结果当作 Provider 账单。
- 结算策略必须考虑估算误差。

## 13.4 Usage 和成本的区别

Token Usage 是使用量。

Cost 是金额。

两者必须分开存储。

同一个 Token 数量在不同模型、不同 Provider 和不同价格周期下，成本可能完全不同。

## 13.5 内部 Usage 记录

每次模型调用至少记录：

```go
type ModelUsageRecord struct {
    RequestID string
    TenantID  string

    ProviderID string
    ModelID    string

    PromptTokens     int64
    CompletionTokens int64
    TotalTokens      int64

    UsageSource string
    IsEstimated bool

    InputCost  Money
    OutputCost Money
    TotalCost  Money

    CreatedAt time.Time
}
```

同一个外部请求如果发生多次模型调用，必须分别记录每一次调用，最终再按请求汇总。

---

# 14. Cost 与 Budget 处理

## 14.1 预算预留

模型调用前，Application 根据预计成本执行预算预留。

```text
收到请求
    |
    v
估算成本
    |
    v
Budget Reserve
    |
    v
Prompt 优化
    |
    v
Router
    |
    v
Provider 调用
    |
    v
实际成本计算
    |
    v
Budget Commit
```

如果调用失败且没有产生费用：

```text
Budget Release
```

如果调用失败但 Provider 已产生费用：

必须根据实际 Usage 结算，不能直接全部释放。

## 14.2 Prompt 优化成本

智能 Prompt 优化本身可能调用模型。

因此必须统计：

- 优化模型。
- 优化 Provider。
- 优化 Token。
- 优化费用。
- 优化耗时。

规则压缩没有模型调用费用，但仍应记录计算耗时和资源消耗。

## 14.3 有效任务成本

核心指标：

\[
单位有效任务成本 =
\frac{全部模型调用成本}{成功完成的有效任务数量}
\]

不能只统计最终模型费用。

必须考虑：

- Prompt 优化成本。
- 模型升级成本。
- 失败重试成本。
- 本地模型资源成本。
- Provider 实际计费。

---

# 15. Provider 适配规范

## 15.1 统一 Provider 接口

```go
type Provider interface {
    Complete(
        ctx context.Context,
        req ProviderRequest,
    ) (*ProviderResponse, error)

    Stream(
        ctx context.Context,
        req ProviderRequest,
        writer ProviderStreamWriter,
    ) error

    HealthCheck(
        ctx context.Context,
    ) (*HealthResult, error)
}
```

## 15.2 Provider Adapter

第一阶段建议：

```text
internal/provider/
├── provider.go
├── registry.go
├── errors.go
├── capability.go
├── openai/
│   ├── client.go
│   ├── request.go
│   ├── response.go
│   └── stream.go
├── deepseek/
│   ├── client.go
│   ├── request.go
│   ├── response.go
│   └── stream.go
├── ollama/
│   ├── client.go
│   ├── request.go
│   ├── response.go
│   └── stream.go
└── compatible/
    ├── client.go
    ├── request.go
    ├── response.go
    └── stream.go
```

对于 OpenAI Compatible Provider，可以复用通用适配器，但必须允许配置其 API 差异。

## 15.3 统一请求

```go
type ProviderRequest struct {
    Model string

    Messages []Message

    Temperature *float64
    TopP        *float64

    MaxTokens *int64

    Stream bool

    Tools     []Tool
    ToolChoice json.RawMessage

    ResponseFormat json.RawMessage

    Metadata map[string]string
}
```

## 15.4 统一响应

```go
type ProviderResponse struct {
    ID    string
    Model string

    Choices []ProviderChoice

    Usage UsageResult

    FinishReason string
}
```

## 15.5 错误统一

Provider 错误分为：

```go
type ProviderErrorType string

const (
    ProviderErrorAuth       ProviderErrorType = "auth_error"
    ProviderErrorRateLimit  ProviderErrorType = "rate_limit"
    ProviderErrorTimeout    ProviderErrorType = "timeout"
    ProviderErrorUnavailable ProviderErrorType = "unavailable"
    ProviderErrorBadRequest ProviderErrorType = "bad_request"
    ProviderErrorCapability ProviderErrorType = "unsupported_capability"
    ProviderErrorInternal   ProviderErrorType = "internal"
)
```

Provider Adapter 负责将各自错误转换为统一类型。

Application 负责判断是否重试或升级。

---

# 16. 错误响应详细设计

## 16.1 OpenAI 错误格式

```json
{
  "error": {
    "message": "The selected model is unavailable",
    "type": "server_error",
    "param": null,
    "code": "model_unavailable"
  }
}
```

## 16.2 错误码

| 错误码 | HTTP | 含义 |
|---|---:|---|
| invalid_request_error | 400 | 请求格式错误 |
| invalid_model | 404 | 模型不存在 |
| model_unavailable | 503 | 模型不可用 |
| authentication_error | 401 | 认证失败 |
| permission_denied | 403 | 权限不足 |
| rate_limit_exceeded | 429 | 限流 |
| budget_exceeded | 429 | 预算不足 |
| context_length_exceeded | 400 | 上下文超限 |
| unsupported_parameter | 400 | 参数不支持 |
| unsupported_capability | 400 | 模型能力不支持 |
| provider_error | 502 | Provider 异常 |
| provider_timeout | 504 | Provider 超时 |
| prompt_optimization_error | 500 | Prompt 优化异常 |
| quality_validation_failed | 500 | 质量验证失败 |
| internal_error | 500 | 内部异常 |

错误码需要稳定，具体 message 可以优化。

## 16.3 HTTP 状态码映射

认证失败必须使用 401。

权限不足使用 403。

模型不存在使用 404。

上游服务不可用使用 502 或 503，具体取决于错误性质。

上游超时使用 504。

限流和预算限制使用 429，但内部必须保留不同错误码。

## 16.4 错误安全

返回客户端的信息必须脱敏。

例如不能返回：

```text
Provider API Key invalid: sk-xxxxxxxx
```

应返回：

```text
Provider authentication failed
```

内部日志保存错误上下文，但必须脱敏。

---

# 17. 请求超时与重试规范

## 17.1 超时配置

建议默认值：

| 参数 | 默认值 |
|---|---:|
| Gateway 请求接收超时 | 30 秒 |
| 普通模型调用超时 | 120 秒 |
| Prompt 优化超时 | 30 秒 |
| Router 决策超时 | 2 秒 |
| Provider 连接超时 | 10 秒 |
| Provider 读取超时 | 120 秒 |
| SSE 空闲超时 | 60 秒 |

以上是初始建议，实际应可配置。

## 17.2 重试责任

重试只能由 Application 统一协调。

Provider 不能在内部无限重试。

Gateway 不能再次重复执行 Application 的整个流程。

## 17.3 重试条件

可以考虑重试：

- 网络暂时不可达。
- DNS 临时错误。
- Provider 限流。
- Provider 暂时不可用。
- 尚未产生副作用的连接失败。

不能重试：

- 参数错误。
- 认证错误。
- 权限错误。
- 预算不足。
- 不支持的模型能力。
- 已发生副作用且没有幂等保障的工具调用。

## 17.4 重试参数

```yaml
retry:
  enabled: true
  max_attempts: 2
  initial_backoff_ms: 500
  max_backoff_ms: 5000
  multiplier: 2
  jitter: true
```

所有重试必须受总请求超时约束。

---

# 18. API 限流规范

支持：

- Tenant RPM。
- API Key RPM。
- API Key TPM。
- Model 并发数。
- Provider 并发数。
- Tenant 并发数。
- IP 限流。

建议响应 Header：

```http
Retry-After: 5
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 80
X-RateLimit-Reset: 1794652200
```

Header 仅在相应限流算法能够提供可靠值时返回。

---

# 19. Go 实现目录与接口

## 19.1 目录结构

```text
internal/
├── gateway/
│   ├── handler/
│   │   ├── chat_completion.go
│   │   ├── models.go
│   │   └── stream.go
│   ├── middleware/
│   │   ├── auth.go
│   │   ├── request_id.go
│   │   ├── tenant.go
│   │   ├── ratelimit.go
│   │   └── recovery.go
│   ├── dto/
│   │   ├── chat_request.go
│   │   ├── chat_response.go
│   │   ├── message.go
│   │   └── usage.go
│   ├── mapper/
│   │   ├── request_mapper.go
│   │   └── response_mapper.go
│   └── router.go
│
├── application/
│   ├── chat_service.go
│   ├── chat_stream_service.go
│   ├── request_context.go
│   └── errors.go
│
├── provider/
├── registry/
├── router/
├── prompt/
├── quality/
├── cost/
└── budget/
```

## 19.2 Chat Request DTO

```go
type ChatCompletionRequest struct {
    Model    string          `json:"model"`
    Messages []Message       `json:"messages"`

    Temperature *float64 `json:"temperature,omitempty"`
    TopP        *float64 `json:"top_p,omitempty"`

    N                   *int    `json:"n,omitempty"`
    Stream              bool    `json:"stream,omitempty"`
    MaxTokens           *int64  `json:"max_tokens,omitempty"`
    MaxCompletionTokens *int64  `json:"max_completion_tokens,omitempty"`

    Stop json.RawMessage `json:"stop,omitempty"`

    PresencePenalty  *float64 `json:"presence_penalty,omitempty"`
    FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`

    Seed *int64 `json:"seed,omitempty"`

    Tools             []Tool          `json:"tools,omitempty"`
    ToolChoice        json.RawMessage `json:"tool_choice,omitempty"`
    ParallelToolCalls *bool           `json:"parallel_tool_calls,omitempty"`

    ResponseFormat json.RawMessage `json:"response_format,omitempty"`
    StreamOptions  json.RawMessage `json:"stream_options,omitempty"`

    User     string         `json:"user,omitempty"`
    Metadata map[string]any `json:"metadata,omitempty"`
}
```

注意：

- `omitempty` 不能用于需要区分未提供和零值的字段之外的场景。
- 需要区分参数未提供与显式设置为 0 时，使用指针。
- 未识别字段应根据兼容模式决定是否接受。
- 对重要的受保护字段必须进行完整解析和校验。

## 19.3 Message DTO

```go
type Message struct {
    Role       string          `json:"role"`
    Content    json.RawMessage `json:"content,omitempty"`
    Name       string          `json:"name,omitempty"`
    ToolCallID string          `json:"tool_call_id,omitempty"`
    ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`
}
```

## 19.4 Tool Call DTO

```go
type ToolCall struct {
    ID       string       `json:"id"`
    Type     string       `json:"type"`
    Function FunctionCall `json:"function"`
}

type FunctionCall struct {
    Name      string `json:"name"`
    Arguments string `json:"arguments"`
}
```

## 19.5 Chat Response DTO

```go
type ChatCompletionResponse struct {
    ID      string `json:"id"`
    Object  string `json:"object"`
    Created int64  `json:"created"`
    Model   string `json:"model"`

    Choices []ChatChoice `json:"choices"`

    Usage Usage `json:"usage"`

    ModelFlow *ModelFlowMetadata `json:"model_flow,omitempty"`
}

type ChatChoice struct {
    Index        int             `json:"index"`
    Message      ResponseMessage `json:"message"`
    FinishReason *string         `json:"finish_reason"`
}

type ResponseMessage struct {
    Role      string     `json:"role"`
    Content   *string    `json:"content"`
    ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}

type Usage struct {
    PromptTokens     int64 `json:"prompt_tokens"`
    CompletionTokens int64 `json:"completion_tokens"`
    TotalTokens      int64 `json:"total_tokens"`
}
```

注意：当 Provider 不返回准确 Usage 时，响应中的标准 Usage 可以使用估算值，但必须在内部 Usage 记录中明确标记估算来源。

## 19.6 Application 接口

```go
type ChatApplication interface {
    Complete(
        ctx context.Context,
        req ChatCompletionRequest,
    ) (*ChatCompletionResponse, error)

    Stream(
        ctx context.Context,
        req ChatCompletionRequest,
        writer StreamWriter,
    ) error
}
```

## 19.7 Stream Writer

```go
type StreamWriter interface {
    WriteChunk(chunk ChatCompletionChunk) error
    WriteError(err error) error
    Flush() error
    Closed() bool
}
```

实际实现应确保：

- 写入错误可检测。
- 客户端断开可以取消 Context。
- 已写入响应头后不再尝试写普通 JSON 错误。
- 并发写入受到控制。
- 流式数据按顺序输出。

---

# 20. Gateway Handler 实现示例

## 20.1 路由注册

```go
func RegisterGatewayRoutes(
    router *gin.Engine,
    handler *ChatCompletionHandler,
    modelHandler *ModelHandler,
    middleware *GatewayMiddleware,
) {
    v1 := router.Group("/v1")

    v1.Use(middleware.RequestID())
    v1.Use(middleware.Authentication())
    v1.Use(middleware.TenantContext())
    v1.Use(middleware.RateLimit())

    v1.POST(
        "/chat/completions",
        handler.Handle,
    )

    v1.GET(
        "/models",
        modelHandler.List,
    )
}
```

认证中间件必须正确区分公开接口与受保护接口。

`/v1/models` 默认需要 API Key 认证，除非租户管理员明确配置公开模型列表。

## 20.2 非流式 Handler

```go
func (h *ChatCompletionHandler) Handle(
    c *gin.Context,
) {
    var req ChatCompletionRequest

    if err := c.ShouldBindJSON(&req); err != nil {
        writeOpenAIError(
            c,
            http.StatusBadRequest,
            "invalid_request_error",
            "invalid_request_error",
            "Invalid request body",
        )
        return
    }

    if err := validateChatRequest(req); err != nil {
        writeOpenAIAppError(c, err)
        return
    }

    ctx := c.Request.Context()

    if req.Stream {
        h.handleStream(c, req)
        return
    }

    result, err := h.app.Complete(ctx, req)

    if err != nil {
        writeOpenAIAppError(c, err)
        return
    }

    c.JSON(http.StatusOK, result)
}
```

生产实现中，Handler 应使用统一 DTO 校验器和错误映射器。

## 20.3 流式 Handler

流式处理必须独立实现：

```go
func (h *ChatCompletionHandler) handleStream(
    c *gin.Context,
    req ChatCompletionRequest,
) {
    c.Header(
        "Content-Type",
        "text/event-stream",
    )

    c.Header(
        "Cache-Control",
        "no-cache",
    )

    c.Header(
        "X-Accel-Buffering",
        "no",
    )

    writer := NewSSEWriter(c)

    err := h.app.Stream(
        c.Request.Context(),
        req,
        writer,
    )

    if err != nil {
        writer.WriteError(err)
        return
    }

    writer.WriteDone()
}
```

该代码仅为结构示例。

正式实现必须处理：

- Flush。
- Context 取消。
- HTTP/2。
- 客户端断开。
- 已提交响应头。
- 上游流式错误。
- SSE 结束标记。
- 资源释放。

---

# 21. 兼容模式设计

## 21.1 兼容模式

建议配置：

```yaml
gateway:
  openai_compatible:
    enabled: true

    strict_mode: false

    expose_model_flow_metadata: false

    allow_unknown_fields: true

    support_stream: true

    support_tools: true

    support_json_mode: true

    support_json_schema: true
```

上述配置仅是结构示例，具体能力必须与实际实现一致。

## 21.2 Strict Mode

关闭严格模式时：

- 对明确无害的未知扩展字段可以忽略。
- 对未知关键参数仍然进行校验。
- 不支持的功能不能假装执行成功。
- 参数转换必须记录。

开启严格模式时：

- 未知字段可以返回错误。
- 不支持参数必须返回错误。
- 不支持能力必须返回错误。
- 不允许静默降级。

## 21.3 Provider 能力兼容

不能认为所有 OpenAI Compatible Provider 都完全一致。

至少需要记录：

```go
type ModelCapabilities struct {
    ChatCompletion bool

    Streaming bool

    Tools bool
    ParallelToolCalls bool

    JSONMode bool
    JSONSchema bool

    ImageInput bool
    AudioInput bool
    AudioOutput bool

    MaxContextTokens int64
    MaxOutputTokens  int64
}
```

Router 根据能力进行模型筛选。

Provider Adapter 根据能力执行参数转换。

---

# 22. API 安全与隐私要求

## 22.1 API Key 安全

- 只保存 Hash。
- 创建时只展示一次。
- 支持撤销。
- 支持过期。
- 支持权限范围。
- 支持预算和限额。
- 支持最后使用时间。
- 日志不记录明文。

## 22.2 请求正文保护

默认不将完整 Prompt 写入普通访问日志。

如果需要保存请求正文用于调试或历史查询：

- 必须遵循租户授权。
- 必须支持关闭。
- 必须配置保留时间。
- 必须限制管理人员访问。
- 必须支持敏感信息保护。
- 必须支持删除策略。

## 22.3 模型请求数据传输

Prompt 优化可能涉及云端模型。

因此必须支持隐私策略：

```text
LOCAL_ONLY
CLOUD_ALLOWED
CLOUD_RESTRICTED
```

具体含义：

| 策略 | 说明 |
|---|---|
| LOCAL_ONLY | 只允许本地模型处理 |
| CLOUD_ALLOWED | 允许云端 Provider |
| CLOUD_RESTRICTED | 根据模型、数据等级和租户授权限制 |

不得因为 AUTO 路由就自动将敏感数据发送给云端模型。

## 22.4 SSRF

Provider Base URL 必须由管理员配置并经过校验。

模型请求不能接受客户端提供的任意 Provider URL。

---

# 23. API 性能要求

第一阶段建议目标：

| 指标 | 目标 |
|---|---|
| Gateway 本地处理开销 | P95 小于 100ms，不含模型调用 |
| Router 决策耗时 | P95 小于 100ms，复杂评估可单独配置 |
| Models 查询 | P95 小于 200ms |
| 管理 API | P95 小于 500ms |
| SSE 首个 Chunk | 受上游首 Token 延迟影响 |
| 并发请求 | 支持配置 |
| 大请求体 | 有大小限制 |
| 慢 Provider | 不得阻塞其他 Provider |

以上为第一阶段性能目标，需要通过实际压测验证，不作为未经测试的性能承诺。

---

# 24. 自动化测试规范

## 24.1 请求参数测试

| 测试项 | 预期结果 |
|---|---|
| 缺少 model | 400 |
| 缺少 messages | 400 |
| messages 为空 | 400 |
| 不合法 role | 400 |
| temperature 超范围 | 400 |
| top_p 超范围 | 400 |
| max_tokens 为负数 | 400 |
| n 大于 1 | 当前阶段返回明确不支持 |
| 模型不存在 | 404 |
| API Key 无效 | 401 |
| API Key 撤销 | 401 |
| API Key 无权限 | 403 |
| 请求体超限 | 413 |

## 24.2 非流式测试

- [ ] 普通文本请求成功。
- [ ] System 消息保留。
- [ ] Developer 消息保留。
- [ ] User 消息优化符合保护规则。
- [ ] Assistant 历史消息正确处理。
- [ ] Tool 消息关联正确。
- [ ] 指定模型调用成功。
- [ ] AUTO 路由成功。
- [ ] 模型不存在时返回正确错误。
- [ ] Provider 超时正确处理。
- [ ] Usage 正确记录。
- [ ] Cost 正确结算。
- [ ] Budget 正确提交或释放。
- [ ] 模型升级次数受控。

## 24.3 SSE 测试

- [ ] 首个 Chunk 格式正确。
- [ ] 内容 Chunk 顺序正确。
- [ ] 最终 Chunk 正确。
- [ ] 正常结束包含 `[DONE]`。
- [ ] 支持心跳。
- [ ] 支持客户端断开。
- [ ] 客户端断开后取消上游请求。
- [ ] 上游超时正确处理。
- [ ] 上游连接断开正确处理。
- [ ] 已输出内容后不切换模型拼接。
- [ ] Tool Calling Chunk 正确。
- [ ] Usage Chunk 正确。
- [ ] 不会将内部心跳暴露为模型内容。

## 24.4 Tool Calling 测试

- [ ] Tool Schema 正确转发。
- [ ] Tool Name 不被修改。
- [ ] Tool Parameters 不被修改。
- [ ] Tool Call ID 保留。
- [ ] 多个 Tool Call 正确返回。
- [ ] Tool Arguments 分片正确处理。
- [ ] Tool Result 正确关联。
- [ ] 工具调用历史不会被错误压缩。
- [ ] 副作用工具调用不发生无条件重试。

## 24.5 JSON Schema 测试

- [ ] JSON Object 请求成功。
- [ ] JSON Schema 请求成功。
- [ ] 非法 Schema 返回错误。
- [ ] 输出 JSON 解析正确。
- [ ] Required 校验正确。
- [ ] AdditionalProperties 校验正确。
- [ ] Schema 不被 Prompt 优化器修改。
- [ ] 不支持 Schema 特性时明确返回错误。

## 24.6 SDK 兼容测试

至少验证：

- OpenAI Python SDK。
- OpenAI 官方 Go SDK。
- 常见 OpenAI Compatible 客户端。

测试：

```python
from openai import OpenAI

client = OpenAI(
    api_key="mf_test_xxxxx",
    base_url="http://localhost:8080/v1"
)

response = client.chat.completions.create(
    model="auto",
    messages=[
        {
            "role": "user",
            "content": "请用一句话介绍 Go。"
        }
    ]
)

print(response.choices[0].message.content)
```

流式：

```python
stream = client.chat.completions.create(
    model="auto",
    messages=[
        {
            "role": "user",
            "content": "请逐步解释 Go Context。"
        }
    ],
    stream=True
)

for chunk in stream:
    if not chunk.choices:
        continue

    content = chunk.choices[0].delta.content

    if content:
        print(content, end="", flush=True)
```

工具调用：

必须通过 SDK 的 Tool Calling 数据结构进行测试，不能只使用 curl 验证。

---

# 25. 第一阶段开发任务拆分

## Task 1：Gateway 基础框架

**目标：** 建立 OpenAI API HTTP 服务。

开发内容：

- 路由注册。
- 认证中间件。
- Request ID。
- Tenant Context。
- Body Size Limit。
- 统一错误响应。
- Recovery。
- 日志。

验收：

- 服务可以启动。
- API Key 可以认证。
- 未认证请求被拒绝。
- Request ID 能够贯穿请求。

## Task 2：Chat Completions DTO

**目标：** 实现标准请求解析。

开发内容：

- ChatCompletionRequest。
- Message。
- Tool。
- ToolCall。
- ResponseFormat。
- StreamOptions。
- 参数校验。
- 多态 Content 解析。

验收：

- 标准 JSON 请求可以正确解析。
- 不合法参数能够返回标准错误。
- 未知字段按照兼容策略处理。

## Task 3：非流式调用

**目标：** 完成端到端模型调用。

开发内容：

- Gateway Handler。
- Application Chat Service。
- Prompt Engine 调用。
- Router 调用。
- Provider 调用。
- Quality 评估。
- Cost 统计。
- Budget 结算。
- Response Mapper。

验收：

- AUTO 调用成功。
- 指定模型调用成功。
- OpenAI SDK 能正常使用。

## Task 4：SSE 流式调用

**目标：** 实现完整流式能力。

开发内容：

- SSE Writer。
- Provider Stream。
- Chunk Mapper。
- 心跳。
- 客户端断开处理。
- 流式 Usage。
- 错误处理。
- 资源释放。

验收：

- SDK stream=True 成功。
- `[DONE]` 正确。
- 客户端断开后上游取消。
- 已输出内容后不发生无条件模型切换。

## Task 5：Tool Calling

**目标：** 完成基础工具调用兼容。

开发内容：

- Tool Schema 解析。
- Tool Choice。
- Provider 参数映射。
- Tool Calls 响应。
- Tool Calling SSE。
- Tool Call ID 关联。

验收：

- 工具定义完整保留。
- 模型可以返回工具调用。
- SDK 能正确读取 Tool Calls。

## Task 6：JSON Mode

**目标：** 完成结构化输出。

开发内容：

- JSON Object。
- JSON Schema。
- Provider 能力检测。
- JSON 输出验证。
- 验证失败处理。

验收：

- 合法 JSON 输出。
- Schema 验证有效。
- 不支持的 Schema 特性能够明确报错。

## Task 7：Models API

**目标：** 实现统一模型列表。

开发内容：

- Registry 查询。
- Tenant 过滤。
- API Key 权限过滤。
- AUTO 模型入口。
- OpenAI Models Response Mapper。

验收：

- SDK 能正常获取模型列表。
- 未授权模型不暴露。

## Task 8：兼容性测试

**目标：** 确保真实客户端可用。

开发内容：

- Python SDK 测试。
- Go SDK 测试。
- SSE 测试。
- Tool Calling 测试。
- 错误格式测试。
- 多租户测试。

验收：

- P0 测试全部通过。
- OpenAPI 文档与实现一致。
- 自动化测试进入 CI。

---

# 26. 第一阶段最终验收清单

## 基础能力

- [ ] `/v1/chat/completions` 正常工作。
- [ ] `/v1/models` 正常工作。
- [ ] API Key 认证正常。
- [ ] Tenant 隔离正常。
- [ ] AUTO 路由正常。
- [ ] 指定模型调用正常。
- [ ] Ollama Provider 正常。
- [ ] DeepSeek Provider 正常。
- [ ] OpenAI Compatible Provider 正常。

## Prompt 与路由

- [ ] 原始请求快照可追溯。
- [ ] System Prompt 默认保护。
- [ ] Developer Prompt 默认保护。
- [ ] Tool Schema 默认保护。
- [ ] JSON Schema 默认保护。
- [ ] 优化失败能够回滚。
- [ ] 优化器成本单独记录。
- [ ] Router 执行硬过滤。
- [ ] Router 保存决策日志。
- [ ] Quality 不直接执行升级。

## 流式

- [ ] SSE 格式正确。
- [ ] `[DONE]` 正确。
- [ ] 心跳正确。
- [ ] 客户端断开取消上游请求。
- [ ] 流式 Usage 正确处理。
- [ ] 流式故障不错误拼接模型输出。

## 兼容性

- [ ] OpenAI Python SDK 非流式调用成功。
- [ ] OpenAI Python SDK 流式调用成功。
- [ ] Tool Calling 正常。
- [ ] JSON Mode 正常。
- [ ] 错误格式兼容。
- [ ] Usage 格式兼容。

## 成本与预算

- [ ] Provider Usage 优先。
- [ ] Token 估算有明确标识。
- [ ] 优化器成本单独记录。
- [ ] 多次模型调用成本全部统计。
- [ ] 本地模型资源成本可以核算。
- [ ] Budget 预留和结算幂等。
- [ ] 失败调用按实际费用结算。

---

# 27. 最终开发约束

本接口是 ModelFlow AI 的核心对外产品能力，必须特别注意以下约束：

1. OpenAI Compatible 不等于所有 Provider 能力完全一致。
2. 模型能力必须通过 Registry 和 Provider Metadata 判断。
3. Prompt 优化不能改变系统安全策略。
4. 工具定义、JSON Schema 和 Tool Call ID 必须保护。
5. 原始请求必须能够追溯。
6. 优化失败必须能够回滚。
7. Router 不执行 Provider 请求。
8. Provider 不负责模型路由。
9. Quality 不直接决定并执行升级。
10. SSE 已输出可见内容后不得直接切换模型拼接。
11. 有副作用的工具调用不得无条件重试。
12. Token 估算不能伪装成 Provider 实际 Usage。
13. 本地模型成本不能默认为零。
14. 每一次模型调用都必须记录实际成本。
15. AUTO 路由必须同时考虑能力、质量、成本、延迟、可靠性、隐私和预算。
16. 不能为了减少 Token 而明显损害有效任务质量。

**第一阶段最终目标不是简单实现一个 OpenAI API 转发代理，而是实现一个具备智能模型路由、Prompt 优化、质量控制和成本管理能力的统一模型 Gateway。**

---

# 28. 后续关联文档

| 文档编号 | 文档名称 | 作用 |
|---|---|---|
| MF-03-001 | 统一API接口总体设计说明书 | API 总体规范 |
| MF-03-002 | OpenAI兼容API详细设计说明书 | 本文档 |
| MF-03-003 | 管理后台API详细设计说明书 | 管理端 API |
| MF-03-004 | Provider管理API与配置接口设计说明书 | Provider 管理接口 |
| MF-03-005 | Router管理API与路由决策接口设计说明书 | 路由管理接口 |
| MF-03-006 | Prompt Engine管理API详细设计说明书 | Prompt 管理接口 |
| MF-03-007 | Cost、Usage与Budget API详细设计说明书 | 成本和预算接口 |
| MF-03-008 | 统一错误码与异常响应规范 | 全局错误体系 |
| MF-03-009 | API认证、权限与安全接口设计说明书 | 认证与安全 |
| MF-03-010 | API限流、幂等、分页与请求上下文规范 | 通用 API 机制 |
| MF-03-011 | OpenAPI规范与SDK生成实施说明书 | 接口契约和 SDK |

**文档结束。**

