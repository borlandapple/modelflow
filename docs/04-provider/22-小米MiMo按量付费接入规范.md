# 小米 MiMo 按量付费接入规范

## 1. 适用范围

| 类型 | 计费模式 | API Key | 官方 Base URL | 出站协议 |
|---|---|---|---|---|
| `xiaomi_mimo_payg` | 按量付费 | MiMo 开放平台 API Key | `https://api.xiaomimimo.com/v1` | OpenAI 兼容 |

`base_url` 留空自动带出默认端点。**Token Plan 专属端点与 Key（`tp-` / `ttp-` 开头）需手填**，额度账户与按量账户不通用。

来源：小米 MiMo 开放平台 API Guide，检索于 2026-11-30。

## 2. 鉴权与请求头

```http
POST {base_url}/chat/completions
Authorization: Bearer <MIMO_API_KEY>
Content-Type: application/json
```

Key 加密存储、不回显。按量 Key 与 Token Plan Key 不可混用：混用会 401（连接测试会明确报鉴权失败）。

## 3. 模型同步与健康检查

- **模型同步**：`GET /v1/models` 优先；失败回退内置目录。
- **健康探测**：内置目录首个模型极小 chat 请求。
- **内置目录**（2026-11-30 快照）：

  | 模型 ID | 名称 | 上下文 | 能力 |
  |---|---|---|---|
  | `mimo-v2.5-pro` | MiMo V2.5 Pro | 1M | chat/code/tool_call/json_output/reasoning |
  | `mimo-v2-flash` | MiMo V2 Flash | 64K | chat/code/tool_call/json_output |
  | `mimo-7b-instruct` | MiMo 7B Instruct | 32K | chat/json_output |

## 4. 请求与响应适配

标准 OpenAI Chat Completions 协议，无请求体改写；推理模型默认关闭思考。流式 SSE 与 usage 帧按通用逻辑处理。Token Plan 使用相同模型 ID，仅 base_url 与 Key 不同。

## 5. 配置示例

```bash
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"小米 MiMo 按量付费","provider_type":"xiaomi_mimo_payg","api_key":"<MIMO_KEY>","enabled":true}'
```

Token Plan 场景把 `base_url` 改为专属端点、Key 换成 `tp-`/`ttp-` 开头的套餐 Key，`provider_type` 不变。

## 6. 验收口径

1. 连接测试 healthy；按量 Key 与 Token Plan Key 分别验证，混用应报鉴权失败。
2. 模型同步返回在线目录；失败回退内置三款。
3. 非流式/流式正文正常，推理模型无空输出。
4. 用量正确入账，价格按「元/百万 Token」录入后自动换算。
