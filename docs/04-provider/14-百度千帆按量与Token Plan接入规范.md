# 百度千帆按量付费与 Token Plan 接入规范

## 1. 适用范围

ModelFlow 新增两个 Provider 类型，覆盖百度千帆两套计费体系：

| 类型 | 计费模式 | API Key | 官方 OpenAI 兼容 Base URL |
|---|---|---|---|
| `baidu_payg` | 按量付费（账户余额） | 千帆通用 API Key | `https://qianfan.baidubce.com/v2` |
| `baidu_token_plan` | Token Plan 订阅 | 订阅专属 Key | `https://qianfan.baidubce.com/v2/tokenplan/team` |

> **端点与 Key 必须配套**：Token Plan 企业版有专属 Key 和专属 `/v2/tokenplan/team` 端点，与千帆按量账户不互通；个人版 / Token 福利包使用订阅专属 Key 但走通用 `/v2` 端点，需在界面里把 Base URL 改掉。混用会出现 401 或错误扣费。

> 来源：cloud.baidu.com 千帆《OpenAI SDK兼容介绍》《模型列表》《Token Plan 企业版》《深度思考》《模型服务计费》，检索于 2026-11-30。

## 2. 模型 ID 与内置目录

- 按量目录（15 款文本/对话模型）：`ernie-5.5-flash-preview`（1M）、`ernie-light-dt-1.0`（1M）、`deepseek-v4.1-flash-1017`、`deepseek-v4-pro-0813`、`deepseek-v4-pro`、`deepseek-v4-flash-0731`、`deepseek-v4-flash`（均 1M）、`deepseek-v3.2`（128K）、`glm-5.3`、`glm-5.3-flash`（1M）、`glm-5.2`（500K）、`glm-5.1` / `glm-5`（198K）、`kimi-k2.6`（256K）、`mimo-v2.5`（1M）。
- Token Plan 目录（企业版文档列出的 12 款文本模型）：`ernie-5.5-flash-preview`、`ernie-light-dt-1.0`、`deepseek-v4.1-flash-1017`、`deepseek-v4.1-flash`、`deepseek-v4-pro`、`deepseek-v4-pro-0813`、`deepseek-v4-flash-0731`、`deepseek-v3.2`、`glm-5.3`、`glm-5.3-flash`、`glm-5.2`、`glm-5.1`。

OCR、图像、视频、语音与 Embedding 模型不在 Chat 网关范围内；目录是快照，平台新增模型可在模型管理页手工新建。

## 3. 参数适配（思考控制）

千帆《深度思考》文档列出的模型分三类：

- `ernie-5.5-flash-preview`、`glm-5.3`、`glm-5.3-flash` **仅支持开启思考**，`thinking:{"type":"disabled"}` 会返回 400。
- `ernie-light-dt-1.0` 与 DeepSeek 系列接受 `disabled`，可跳过思考阶段。
- ERNIE 旗舰与 Light DT 不支持 `thinking_budget`，但支持 `reasoning_effort`：ERNIE 旗舰可用 `low`/`medium`/`high`（默认 high），Light DT 可用 `low`/`high`/`max`（默认 max）。

`baiduplan` 适配器的请求体改写规则：

1. 仅对“仅支持开启思考”的模型删除不兼容的 `thinking` 字段。
2. 对 `ernie-5.5-flash-preview` / `ernie-light-dt-1.0`，未显式指定时补 `reasoning_effort: "low"`，缩短思考阶段，避免小 `max_tokens` 预算下正文为空；调用方显式传入的值不覆盖。
3. 健康探测同样经过 mutator，避免探测请求被 400 误判为不健康。

> ERNIE 系列思考与正文共享 `max_tokens` 额度，建议在模型管理里给推理档位留足输出预算。

## 4. 在界面配置

### 千帆按量付费

1. 类型选「百度千帆按量付费」，默认带出 `https://qianfan.baidubce.com/v2`。
2. 填千帆通用 API Key（按量账户余额计费）。
3. 连接测试用极小 chat 请求验证鉴权；模型同步走内置目录，不依赖 `/models`。
4. 按官网计费页录入成本，注意部分模型有高峰/空闲时段价与缓存命中价。示例（刊例价，高峰 8:00–22:00）：ERNIE-5.5-Flash 输入 ¥1/M、输出 ¥4/M、缓存命中 ¥0.1/M；DeepSeek-V4.1-Flash 输入 ¥2/M、输出 ¥8/M、缓存命中 ¥0.04/M；GLM-5.3 输入 ¥8/M、输出 ¥28/M。最终以控制台账单口径为准。

### 千帆 Token Plan

1. 类型选「百度千帆 Token Plan（订阅）」，默认带出企业版 `/v2/tokenplan/team` 端点。
2. 填订阅专属 Key；个人版 / Token 福利包请把 Base URL 改为 `https://qianfan.baidubce.com/v2`。
3. 订阅额度边际成本为 0，建议模型价格设为 0，避免扭曲 AUTO 路由成本分。
4. 千帆 Token Plan 条款限制订阅 Key 仅可用于兼容的 AI 编程/智能体工具交互式使用，**不可用于自动化脚本或应用后端**。将 Key 接入 ModelFlow 网关前，请确认用途符合订阅条款；不符合时请改用按量 Key。

## 5. 直接调用 API

```bash
# 千帆按量付费
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"百度千帆按量付费","provider_type":"baidu_payg","api_key":"bce-v3/xxxx","enabled":true}'

# 千帆 Token Plan 企业版
curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"百度千帆 Token Plan","provider_type":"baidu_token_plan","api_key":"<订阅专属Key>","enabled":true}'
```

## 6. 双协议调用说明

ModelFlow 入站 `POST /v1/chat/completions`（OpenAI，Bearer）与 `POST /v1/messages`（Anthropic，`x-api-key`）都能调用千帆 Provider，复用同一 ChatService。出站统一由 `baiduplan` 适配器以 OpenAI 兼容协议调用；千帆自身虽提供 Anthropic 协议入口，本网关不需要在 Provider 侧配置 `/anthropic` URL。

## 7. 常见错误

| 错误 | 原因 | 处理 |
|---|---|---|
| `401 / 403` | 按量 Key 与订阅 Key 混用，或个人版用错企业版端点 | 按第 1、4 节配套检查 |
| `400` thinking 相关 | 仅支持开启思考的模型收到 `disabled` | 适配器已删除该字段；若仍报错请检查模型是否在官方支持列表 |
| `404 model_not_found` | 模型 ID 不在当前 Key 的可用列表 | 以账号后台模型列表填写 |
| `429` | 触发频率限制或额度用尽 | 退避重试；订阅额度用尽需等待重置或升级 |

## 8. 相关代码

- `internal/provider/types/types.go`：`ProviderTypeBaiduPayg` / `ProviderTypeBaiduTokenPlan`、默认端点、`DefaultBaseURL()`
- `internal/provider/types/plan_catalog.go`：`BaiduPaygModels()` / `BaiduTokenPlanModels()`
- `internal/provider/adapter/baiduplan/adapter.go`：思考参数改写 + chat 健康探测
- `migrations/0043_baidu_hunyuan_provider_types.up.sql` / `.down.sql`：CHECK 约束扩展
- `web/src/views/providers/ProviderListView.vue` / `web/src/components/common/ProviderTag.vue`：类型下拉与标签
