# 04 Provider 与模型接入

平台本身不带模型，需要你把推理源接进来。两步：**建 Provider → 注册模型（可同步）**。

## 支持的 Provider 类型

| 类型 | 典型场景 | 需要 API Key | Base URL 示例 |
|---|---|---|---|
| `openai` | OpenAI 官方 | 是 | （内置 api.openai.com） |
| `deepseek` | DeepSeek 官方 | 是 | （内置 api.deepseek.com） |
| `openai_compatible` | 任何 OpenAI 协议网关（vLLM、OneAPI、硅基流动…） | 通常 | `https://xxx/v1` |
| `ollama` | 本地推理 | 否 | `http://localhost:11434` |
| `volc_agent_plan` | 火山方舟 Agent Plan 订阅套餐 | 是（套餐专属 Key） | `https://ark.cn-beijing.volces.com/api/plan/v3`（自动带出） |
| `volc_coding_plan` | 火山方舟 Coding Plan 订阅套餐 | 是（套餐专属 Key） | `https://ark.cn-beijing.volces.com/api/coding/v3`（自动带出） |
| `aliyun_token_plan` | 阿里云百炼 Token Plan 订阅套餐 | 是（`sk-sp-` 专属 Key） | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`（自动带出） |
| `aliyun_coding_plan` | 阿里云百炼 Coding Plan 订阅套餐 | 是（套餐专属 `sk-sp-` Key） | `https://coding.dashscope.aliyuncs.com/v1`（自动带出） |
| `aliyun_payg` | 阿里云百炼按量付费 | 是（百炼 `sk-` Key） | `https://dashscope.aliyuncs.com/compatible-mode/v1`（北京，自动带出；其他地域手填） |
| `glm_payg` | 智谱 GLM 按量付费（标准 API） | 是（开放平台标准 API Key） | `https://open.bigmodel.cn/api/paas/v4`（自动带出） |
| `glm_coding_plan` | 智谱 GLM Coding Plan 订阅套餐 | 是（套餐专属 Key） | `https://open.bigmodel.cn/api/coding/paas/v4`（自动带出） |
| `kimi_payg` | Kimi 开放平台按量付费 | 是（平台标准 Key） | `https://api.moonshot.cn/v1`（国际站手填 `api.moonshot.ai/v1`） |
| `kimi_coding_plan` | Kimi Code 会员订阅 | 是（会员专属 Key） | `https://api.kimi.com/coding/v1`（自动带出） |
| `minimax_payg` | MiniMax 按量付费 | 是（`sk-api-` Key） | `https://api.minimax.cn/v1`（国际站手填 `api.minimax.io/v1`） |
| `minimax_m_plan` | MiniMax M Plan 订阅 | 是（`sk-cp-` Key） | `https://api.minimax.cn/v1`（主机同按量，Key 不同） |
| `baidu_payg` | 百度千帆按量付费 | 是（千帆通用 API Key） | `https://qianfan.baidubce.com/v2`（自动带出） |
| `baidu_token_plan` | 百度千帆 Token Plan 订阅 | 是（订阅专属 Key） | `https://qianfan.baidubce.com/v2/tokenplan/team`（企业版；个人版/福利包手填 `/v2`） |
| `hunyuan_payg` | 腾讯混元按量付费（TokenHub） | 是（TokenHub API Key） | `https://tokenhub.tencentmaas.com/v1`（广州；新加坡站手填 `tokenhub-intl.tencentmaas.com/v1`） |
| `hunyuan_token_plan` | 腾讯混元 Token Plan 订阅 | 是（`sk-tp-` Key） | `https://tokenhub.tencentmaas.com/plan/v3`（自动带出） |
| `anthropic_payg` | Anthropic 官方 API 按量付费 | 是（`sk-ant-` Key） | `https://api.anthropic.com/v1`（自动带出；**原生 Messages 协议**） |
| `volc_payg` | 火山方舟按量付费（标准 OpenAI 兼容） | 是（方舟按量 Key） | `https://ark.cn-beijing.volces.com/api/v3`（自动带出） |
| `siliconflow_payg` | 硅基流动按量付费（国产开源模型聚合） | 是（平台 Key） | `https://api.siliconflow.cn/v1`（自动带出） |
| `gemini_payg` | Google Gemini 按量付费 | 是（Google AI Studio Key） | `https://generativelanguage.googleapis.com/v1beta/openai`（OpenAI 兼容端点） |
| `xai_payg` | xAI Grok 按量付费 | 是（xAI Console Key） | `https://api.x.ai/v1`（自动带出） |
| `openrouter_payg` | OpenRouter 聚合网关按量付费 | 是（OpenRouter Key） | `https://openrouter.ai/api/v1`（自动带出） |
| `xiaomi_mimo_payg` | 小米 MiMo 按量付费 | 是（`sk-` 按量 / `tp-` 订阅 Key） | `https://api.xiaomimimo.com/v1`（Token Plan 手填 `token-plan-cn.xiaomimimo.com/v1`） |

> 订阅套餐的 Key 与 Base URL 必须配套：火山按量、Agent Plan、Coding Plan 三者互不相通；百炼按量、Token Plan、Coding Plan 三者也互不相通；GLM 标准 API 与 Coding Plan、Kimi 开放平台与 Code 会员、千帆按量与 Token Plan、腾讯混元按量与 Token Plan 也互不相通。MiniMax 按量与 M Plan 端点主机相同，但 `sk-api-` 与 `sk-cp-` Key 的计费身份不同，不可混用。腾讯通用 / Hy Token Plan 共用同一把 `sk-tp-` Key。混用会 401/403 或错误地走按量计费通道。选择类型后前端会自动带出名称和官方端点，留空 `base_url` 调用 API 也会自动补齐。

详细规范：[火山 Agent/Coding Plan](../04-provider/08-火山方舟订阅套餐接入规范.md)、[阿里云百炼 Token Plan](../04-provider/09-阿里云百炼Token Plan接入规范.md)、[阿里云百炼 Coding Plan 与按量付费](../04-provider/10-阿里云百炼Coding Plan与按量付费接入规范.md)、[智谱 GLM 按量与 Coding Plan](../04-provider/11-智谱GLM按量与Coding Plan接入规范.md)、[Kimi 按量与 Code 会员](../04-provider/12-Kimi按量与Code会员接入规范.md)、[MiniMax 按量与 M Plan](../04-provider/13-MiniMax按量与M Plan接入规范.md)、[百度千帆按量与 Token Plan](../04-provider/14-百度千帆按量与Token Plan接入规范.md)、[腾讯混元按量与 Token Plan](../04-provider/15-腾讯混元按量与Token Plan接入规范.md)、[Anthropic 官方 API](../04-provider/16-Anthropic官方API接入规范.md)、[火山方舟按量付费](../04-provider/17-火山方舟按量付费接入规范.md)、[硅基流动按量付费](../04-provider/18-硅基流动按量付费接入规范.md)、[Gemini 按量付费](../04-provider/19-Gemini按量付费接入规范.md)、[xAI 按量付费](../04-provider/20-xAI按量付费接入规范.md)、[OpenRouter 按量付费](../04-provider/21-OpenRouter按量付费接入规范.md)、[小米 MiMo 按量付费](../04-provider/22-小米MiMo按量付费接入规范.md)。

> 长尾服务商（Groq、Mistral、Together、讯飞星火、美团 LongCat、阶跃星辰、商汤、百川、Cohere 等）均提供 OpenAI 兼容端点，直接用 `openai_compatible` 类型填官方 Base URL 与 Key 即可，无需专用适配器。

## 通过管理后台接入（推荐）

1. 侧栏「Provider 管理」→ 新增 Provider：选类型 → 填名称/Base URL/API Key（Ollama 无需 Key）。
2. 保存后点「连接测试」：返回 healthy + available_models 即接入成功；`degraded/unhealthy` 先查网络与 Key。
3. 侧栏「模型管理」→ 右上「从 Provider 同步」：自动拉取该 Provider 的模型列表注册（同步进来默认**停用**，确认能力与价格后再启用）。
4. 或手动「新增模型」，需填：

| 字段 | 说明 |
|---|---|
| 外部模型 ID | Provider 侧真实模型名（如 `deepseek-chat`），创建后不可改 |
| 能力标签 | 见下表，AUTO 路由硬过滤依据 |
| 上下文窗口 | 影响窗口约束过滤，保守填写 |
| 类型 | chat / embedding / image（路由只消费 chat） |

### 能力标签约定（与路由过滤器对齐）

| 标签 | 含义 / 请求侧触发条件 |
|---|---|
| `supports_code` | 代码类请求保留资格 |
| `supports_json_output` | `response_format: json*` 请求必需 |
| `supports_tools` | 携带 `tools` 的请求必需 |
| `supports_images` | 视觉输入需求 |
| `supports_reasoning` | 声明推理能力（展示用，暂不参与过滤） |

**不填能力 = 未知，软通过**（不会被能力过滤排除）——想精细控制路由就给每个模型打全标签。

5. 模型行「价格」抽屉：录入 `$输入/1k`、`$输出/1k`（成本预估与预算都依赖它；本地模型可留空 = 免费口径 0 成本参与评分）。

## 订阅套餐接入（火山 Plan / 百炼 Token Plan / Coding Plan / 按量付费）

### 火山 Agent Plan / Coding Plan

1. 「Provider 管理」→「新增 Provider」，类型选 `volc_agent_plan` 或 `volc_coding_plan`：名称与 Base URL 自动带出。
2. API Key 填**套餐专属 Key**，不是方舟按量 Key。未订阅套餐会返回鉴权/额度错误，先到控制台开通。
3. 保存后点「连接测试」；到「模型管理」注册模型：
   - `ark-code-latest`：控制台「开通管理」切换实际模型，切换后约 3–5 分钟生效；
   - 或套餐支持的具体模型名（如 `doubao-seed-evolving`、`deepseek-v4.1-flash-economy`，以控制台当前列表为准）。
4. 价格建议设为 0：订阅套餐边际成本为 0，虚构价格会扭曲路由成本分。
5. 只用 OpenAI 兼容端点（`/api/plan/v3`、`/api/coding/v3`）；Anthropic 端点（无 `/v3`）不支持。

### 阿里云百炼 Token Plan

1. 类型选 `aliyun_token_plan`，API Key 填 Token Plan 专属 Key（团队版 `sk-sp-` 开头），不要填百炼按量 Key 或 Coding Plan Key。
2. 连接测试走 `GET {base_url}/models`；若套餐不提供该端点会显示 degraded，以真实 Chat 调用结果为准。
3. 到「模型管理」手工注册支持列表内的模型 ID（如 `qwen3.8-max`、`auto`、`deepseek-v4.1-flash`），价格同样建议设为 0。
4. 适配器会把推理控制改写为顶层 `enable_thinking:false`（而非火山的 `thinking` 字段）；`auto` 模型不支持 thinking budget，系统不发送该字段。
5. **合规**：Token Plan 个人版仅供个人通过官方指定工具交互式开发，禁止生产自动化、批量脚本或后台定时任务；团队版有坐席与并发限制。用作后台网关前请确认订阅条款。

### 阿里云百炼 Coding Plan / 按量付费

1. Coding Plan：类型选 `aliyun_coding_plan`，端点 `coding.dashscope.aliyuncs.com/v1`，填套餐专属 Key（`sk-sp-`，与 Token Plan Key 不通用），固定月费按调用次数抵扣额度。
2. 按量付费：类型选 `aliyun_payg`，默认端点 `dashscope.aliyuncs.com/compatible-mode/v1`（北京），填 `sk-` 百炼 Key；新加坡/弗吉尼亚地域需手填对应端点，并按实际用量计费。
3. Coding Plan 网关通常没有 `/models` 接口：连接测试用极小 chat 请求验证鉴权；模型需在「模型管理」手工新建官方支持的 ID（如 `qwen3-coder-plus`），「从 Provider 同步」拉不到模型属正常现象。
4. 适配器统一把推理控制改写为顶层 `enable_thinking:false`（而非火山的 `thinking` 字段）。
5. 订阅套餐（Coding Plan）建议模型价格设为 0，避免扭曲路由成本分；按量付费则按官方单价录入成本。详见 [Coding Plan 与按量付费接入规范](../04-provider/10-阿里云百炼Coding Plan与按量付费接入规范.md)。

### 智谱 GLM Coding Plan / 按量付费

1. Coding Plan：类型选 `glm_coding_plan`，端点 `open.bigmodel.cn/api/coding/paas/v4`，填套餐专属 Key，固定月费按套餐额度抵扣。
2. 按量付费：类型选 `glm_payg`，默认端点 `open.bigmodel.cn/api/paas/v4`，填开放平台标准 API Key，按 Token 计费，**不消耗** Coding Plan 额度。
3. 两者 Key 与端点互不通用，也不能与火山/百炼套餐 Key 混用。
4. 连接测试用极小 chat 探测鉴权；模型同步走内置目录（`glm-5.4` / `glm-5.3` / `glm-5.3-flash` 等），按量目录不含 GLM-5.4（标准 API 尚未开放）。
5. Anthropic 客户端（Claude Code 等）请接 ModelFlow 的 `POST /v1/messages`，出站仍由 GLM 适配器以 OpenAI 兼容协议调用智谱；无需在 Provider 里填 `api/anthropic` 端点。
6. 订阅套餐建议模型价格设为 0；按量付费按官方单价录入成本。详见 [智谱 GLM 按量与 Coding Plan 接入规范](../04-provider/11-智谱GLM按量与Coding Plan接入规范.md)。

### Kimi 按量付费 / Code 会员

1. 按量付费：类型选 `kimi_payg`，默认端点 `api.moonshot.cn/v1`，填开放平台标准 Key；国际站 Key 手填 `api.moonshot.ai/v1`。模型 ID 带 `kimi-` 前缀（如 `kimi-k3.1-pro`）。
2. Code 会员：类型选 `kimi_coding_plan`，端点 `api.kimi.com/coding/v1`，填会员专属 Key，走订阅额度。模型 ID **无** `kimi-` 前缀（如 `k3.1-pro`）。
3. 两套体系 Key/端点/模型 ID 规则均不同，不可混用；会员订阅不包含开放平台 API Key。
4. K3 系列 temperature/top_p/n 固定，且不支持 `thinking` 字段——适配器自动移除这些参数；思考强度用 `reasoning_effort`。
5. 订阅建议模型价格设为 0。详见 [Kimi 按量与 Code 会员接入规范](../04-provider/12-Kimi按量与Code会员接入规范.md)。

### MiniMax 按量付费 / M Plan

1. 按量付费：类型选 `minimax_payg`，默认端点 `api.minimax.cn/v1`，填 `sk-api-` 标准 Key；国际站手填 `api.minimax.io/v1`。
2. M Plan：类型选 `minimax_m_plan`，端点主机与按量相同，填 `sk-cp-` 订阅 Key，走订阅额度与积分包。
3. 两类 Key 计费身份不同，不可混用；订阅额度用完后上游可能扣积分包，不会自动转按量余额。
4. M3.1-Flash 强制思考，适配器把 `thinking:disabled` 改写为 `adaptive`，并把 `max_tokens` 改名为 `max_completion_tokens`；思考深度用 `reasoning_effort`。
5. 订阅建议模型价格设为 0。详见 [MiniMax 按量与 M Plan 接入规范](../04-provider/13-MiniMax按量与M Plan接入规范.md)。

### 百度千帆按量付费 / Token Plan

1. 按量付费：类型选 `baidu_payg`，默认端点 `qianfan.baidubce.com/v2`，填千帆通用 API Key；按官方单价录入成本（注意高峰/空闲时段价与缓存命中价）。
2. Token Plan：类型选 `baidu_token_plan`，企业版默认端点 `qianfan.baidubce.com/v2/tokenplan/team`，填订阅专属 Key；个人版/ Token 福利包请把 Base URL 改为 `https://qianfan.baidubce.com/v2`。
3. 两套 Key 与端点互不通用；订阅建议模型价格设为 0。千帆 Token Plan 条款限制订阅 Key 仅用于允许的 AI 工具交互式使用，作为应用后端调用前请确认合规性。
4. 内置目录覆盖 12 款订阅可用文本模型与 15 款按量文本模型，包括 `ernie-5.5-flash-preview` / `deepseek-v4.1-flash-1017` / `glm-5.3` 等；连接测试用极小 chat 探测，不依赖 `/models`。
5. ERNIE 旗舰与 GLM 5.3 系列仅支持开启思考，系统会自动移除不兼容的 `thinking:disabled`，并为 ERNIE 旗舰 / Light DT 补 `reasoning_effort:low`。详见 [百度千帆按量与 Token Plan 接入规范](../04-provider/14-百度千帆按量与Token Plan接入规范.md)。

### 腾讯混元按量付费 / Token Plan

1. 按量付费：类型选 `hunyuan_payg`，默认端点 `tokenhub.tencentmaas.com/v1`，填 TokenHub API Key；新加坡站 Key 手填 `tokenhub-intl.tencentmaas.com/v1`。首次使用需在控制台启用对应模型服务，否则返回 402。
2. Token Plan：类型选 `hunyuan_token_plan`，端点 `tokenhub.tencentmaas.com/plan/v3`，填 `sk-tp-` 订阅 Key；通用与 Hy 套餐共用同一把 Key。
3. 两套 Key 与额度互不通用；订阅建议模型价格设为 0。Token Plan 条款禁止用于自动化脚本或应用后端批量调用，接入前请确认合规性。
4. 内置目录包含 `hy4-flash` / `hy4` / `hy3` 与 Token Plan Auto 路由 `tc-code-latest`；混元模型接受 `thinking:disabled`，可直接复用小预算关思考逻辑。
5. 广州站刊例价示例：Hy4 输入 ¥6/M、输出 ¥18/M、缓存命中 ¥0.3/M；Hy4 flash 输入 ¥0.5/M、输出 ¥2/M、缓存命中 ¥0.02/M，发布期有限时折扣，以控制台账单为准。详见 [腾讯混元按量与 Token Plan 接入规范](../04-provider/15-腾讯混元按量与Token Plan接入规范.md)。

### Anthropic 官方 API（按量付费）

1. 类型选 `anthropic_payg`，默认端点 `api.anthropic.com/v1`，填 Console 的 `sk-ant-` Key。
2. 出站使用 Anthropic **原生 Messages 协议**（`POST /v1/messages` + `x-api-key` + `anthropic-version: 2023-06-01`），不是 OpenAI 兼容协议；这与 Claude Code 等客户端接入 ModelFlow 的入站 `/v1/messages` 是两个方向。
3. 模型同步优先走 `GET /v1/models`，失败时回退内置 Claude 目录（`claude-sonnet-5-5` / `claude-opus-5-5` / `claude-haiku-5-5` 等）；`claude-sonnet-4-5-20250929` 已于 2026-11-30 退役。
4. 按美元计价，ModelFlow 不做币种换算：请在「模型管理 → 价格」用每 1M 报价单位折算人民币录入，并按需填写缓存命中价（约为输入价的 10%）。
5. Mythos 系列需通过 Anthropic 验证计划才能调用，普通账号会返回 403。详见 [Anthropic 官方 API 接入规范](../04-provider/16-Anthropic官方API接入规范.md)。

### 套餐常见问题

| 现象 | 原因 | 处理 |
|---|---|---|
| 401 / 403 | Key 与套餐不匹配，或套餐未订阅/已过期 | 换对应套餐 Key，确认订阅状态 |
| `Incorrect API key provided` | Base URL 用错 | 使用自动带出的官方端点 |
| `404 model_not_found` | 模型 ID 不在套餐支持列表 | 按控制台列表重新注册 |
| `429 insufficient_quota` | 百炼 Credits 用尽 | 购买用量包/等待重置；不会自动转按量计费 |
| 连接测试 degraded 但调用成功 | 套餐不支持 `/models` 列表接口 | 以真实 Chat 调用为准 |

## 通过 API 接入

```bash
JWT=<登录令牌>
# 1) Provider（api_key 只写不回显，AES-256-GCM 加密存储）
curl -X POST http://<host>/api/v1/providers -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"name":"生产网关","provider_type":"openai_compatible","base_url":"https://gw.internal/v1","api_key":"sk-...","enabled":true}'

# 订阅套餐：base_url 留空即使用官方默认端点
curl -X POST http://<host>/api/v1/providers -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"name":"火山 Agent Plan","provider_type":"volc_agent_plan","api_key":"<套餐专属Key>","enabled":true}'
curl -X POST http://<host>/api/v1/providers -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"name":"百炼 Token Plan","provider_type":"aliyun_token_plan","api_key":"sk-sp-xxxxxx","enabled":true}'

# 2) 同步模型
curl -X POST http://<host>/api/v1/models/sync -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"provider_id":"<uuid>"}'
# → {"created":12,"existed":0}
# 订阅套餐若无 /models 接口则跳过同步，改用 POST /api/v1/models 手工注册

# 3) 启用 + 补能力标签
curl -X PUT http://<host>/api/v1/models/<uuid> -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"enabled":true,"capabilities":["supports_code","supports_json_output"],"context_window":64000}'

# 4) 价格（官网按每 1M 报价时，直接指定 price_unit=1m，无需手工除以 1000）
curl -X POST http://<host>/api/v1/models/<uuid>/prices -H "Authorization: Bearer $JWT" -H 'Content-Type: application/json' \
  -d '{"price_unit":"1m","input_price_per_1k":2.8,"output_price_per_1k":4.2,"cached_price_per_1k":0.28}'
# 等价的内部口径：{"input_price_per_1k":0.0028,"output_price_per_1k":0.0042,"cached_price_per_1k":0.00028}
# cached_price_per_1k 省略时缓存命中按输入价计费；显式 0 表示缓存命中免费
```

其余端点：`GET /api/v1/providers[/{id}]`、`POST /api/v1/providers/{id}/toggle|test`、`GET /{id}/health`、`GET/PUT/DELETE /api/v1/models/{id}`。

## 健康与熔断（理解路由行为需要知道的）

- 后台健康调度周期探测各 Provider；`unhealthy` 的 Provider 下所有模型不参与路由，恢复后自动回归。
- 运行时熔断：连续失败 5 次 → OPEN（30s 内直接快速失败并转移下一候选）→ half-open 试探恢复。
- 连接测试端点即健康探测：可用 `POST /api/v1/providers/{id}/test` 做上线前验证（超时 60s）。

## 本地 Ollama 完整接入示例

```bash
cd deployments && docker compose --profile ollama up -d ollama
docker exec -it modelflow-ollama ollama pull qwen3.5:9b
# 后台：新增 Provider 类型 ollama，base_url http://ollama:11434（容器视角）
#       或宿主机跑 api 时用 http://localhost:11434
# 模型同步/注册：qwen3.5:9b（以 Ollama 实际可拉取为准），能力 supports_code + 窗口按模型实际，无需价格
```
