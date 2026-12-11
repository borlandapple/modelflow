# 02 OpenAI 兼容 API 使用

Gateway 暴露标准 OpenAI 协议，任何 OpenAI SDK/HTTP 客户端改两个参数即可接入：`base_url` 与 `api_key`。

```python
from openai import OpenAI
client = OpenAI(base_url="http://<host>/v1", api_key="sk-xxx")
```

> 鉴权（生产）：`/v1/*` 数据面用 **API Key** 鉴权——在管理后台「API Key」页签发 `mf_...` 密钥（库中仅存哈希），请求头 `Authorization: Bearer mf_xxx`，密钥须具备 `chat` 能力。无效/吊销的 key 一律 401。`/api/v1/*` 管理面用登录签发的 JWT（含 refresh 续期与吊销）。开发种子内置一把 dev key（见 README）。

## 端点一览

| 端点 | 方法 | 说明 |
|---|---|---|
| `/v1/chat/completions` | POST | 对话补全（支持流式） |
| `/v1/models` | GET | 当前租户真实可用模型列表（来自 `model_registry`，无缓存） |
| `/v1/models/{id}` | GET | 单个模型详情（支持含 `/` 的模型名） |
| `/health` `/ready` | GET | 存活/就绪探针 |

## 模型列表 `/v1/models`

```bash
curl -H "Authorization: Bearer mf_xxx" http://<host>/v1/models
```

```python
models = client.models.list()
for m in models.data:
    print(m.id)   # 如 qwen3.5:9b，可直接用于 chat.completions.create(model=m.id, ...)
```

- 只返回当前 API Key 所属租户中 `enabled=true`、`status=active`、chat 类型且 Provider 启用的模型；停用模型与管理端停用的 Provider 不会出现在列表里。
- `id` 是外部模型 ID（可直接回传 `/v1/chat/completions`）；扩展字段 `modelflow_model_id`（注册表 UUID）与 `modelflow_provider` 供排障使用，标准 SDK 会忽略。
- 列表无缓存：管理员在 `/api/v1/models` 启停后，下一次请求立即生效；管理端可用 `/api/v1/models?enabled=true&available=true` 按同一口径逐项核对（该接口还需 JWT；单用 `enabled=true` 会包含 Provider 已停用的模型）。
- 平台管理员可用 `?tenant_id=<uuid>` 查看指定租户（需 `tenant:switch` 权限）；无租户上下文返回 401，注册表故障返回 OpenAI 兼容 503。
- `"auto"` 是路由取值而非注册模型，不出现在列表中，但仍可直接用于 `model` 字段。

## 基础调用

```bash
curl http://<host>/v1/chat/completions \
  -H "Authorization: Bearer mf_xxx" -H "Content-Type: application/json" \
  -d '{
    "model": "auto",
    "messages": [{"role": "user", "content": "解释一下幂等"}],
    "temperature": 0.2,
    "max_tokens": 300
  }'
```

`model` 三种写法：

| 写法 | 行为 |
|---|---|
| `"auto"`（不分大小写） | 进入 AUTO 路由：自动选模型，响应 `model` 回显实际模型，`modelflow_warnings` 附路由说明 |
| `"gpt-4o-mini"` 等外部模型 ID | 在 model_registry 按 `external_model_id` 精确解析到对应 Provider |
| 注册表 UUID | 同上，按模型 ID 解析 |

解析失败依次报 `MODEL_NOT_FOUND`；若恰好只有一个启用的健康 Provider，会兜底透传（dev 便利行为，会打 WARN 日志）。

## 流式（SSE）

```python
stream = client.chat.completions.create(model="auto", messages=[...], stream=True)
for chunk in stream:
    print(chunk.choices[0].delta.content or "", end="")
```

- chunk 遵循 OpenAI 标准 `delta` 字段，最后一帧含 `finish_reason` 与 `usage`，以 `data: [DONE]` 结束。
- 流式进行中不会切换模型（首块已发出即锁定本次输出，质量评估在流结束后进行，见 [06-质量引擎](./06-质量引擎使用.md)）。

## 强制 JSON 输出（response_format）

请求体加 OpenAI 标准 `response_format`，网关透传给 Provider，并由质量引擎按 Schema 校验：

```json
{
  "model": "auto",
  "messages": [{ "role": "user", "content": "从下面文本抽取订单信息" }],
  "response_format": {
    "type": "json_schema",
    "json_schema": {
      "name": "order",
      "strict": true,
      "schema": {
        "type": "object",
        "properties": {
          "order_id": { "type": "string" },
          "amount":   { "type": "number" },
          "items":    { "type": "array", "items": { "type": "string" } }
        },
        "required": ["order_id", "amount"]
      }
    }
  }
}
```

- `type: json_object` 仅要求合法 JSON；`json_schema` 逐字段校验。
- 校验支持的 Schema 关键字子集：`type / properties / required / items / enum / const / pattern / minLength / maxLength / minimum / maximum / additionalProperties / $ref(仅本地 #/$defs/)`；其余关键字跳过。
- 违反 Schema 的输出会被判 `STRUCTURE_ERROR`，AUTO 模式下自动升级下一个候选模型；显式指定模型时以 warning 返回（响应不失败，仍交付模型原文）。
- Ollama 系模型仅映射为 `format:"json"`，严格合规由质量层兜底。

## metadata 质量提示（可选）

在标准字段之外，`metadata.modelflow_quality` 可向质量引擎声明验收规则：

```json
{
  "model": "auto",
  "messages": [...],
  "metadata": {
    "modelflow_quality": {
      "required_keywords": ["退款政策", "30天"],
      "required_sections": ["总结"],
      "code_language": "go",
      "output_format": "markdown"
    }
  }
}
```

| 键 | 作用 |
|---|---|
| `required_keywords[]` | 输出必须包含的关键词（大小写不敏感），缺失记 RULE_VIOLATION |
| `required_sections[]` | 必须出现的章节标题（Markdown 标题，正文兜底匹配） |
| `code_language` | 声明期望代码语言，触发编译级检查（go vet+build / python ast / tsc） |
| `output_format` | `json|markdown|code|text`，`json` 时做严格 JSON 解析检查 |
| `json_schema` | 未用 response_format 时的替代 Schema 声明 |

## 你会在响应里看到的扩展字段

- `modelflow_warnings[]`：路由/质量说明，例如：
  - `routed to deepseek-chat (medium, attempt 1)`
  - `quality STRUCTURE_ERROR (score 0): structure.json_schema: $.amount: type mismatch`
  - `upgraded to gpt-4o-mini (attempt 2, quality retry)`
- `model` 永远回显实际应答模型；`usage` 为 Provider 真实值（缺失时按 tokenizer 估算，账本标记 `ESTIMATED`）。

## 错误返回

错误同时兼容两种形状：`/v1/*` 返回 OpenAI 风格 `{"error":{...}}`，`code` 字段为平台错误码（见 [10-错误码与FAQ](./10-错误码与FAQ.md)）。
