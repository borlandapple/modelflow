# ModelFlow AI 完整帮助文档

> 版本：v1.0.0+  
> 最后更新：2026-12-11  
> 适用对象：平台管理员、开发者、运维人员

---

## 目录

- [1. 快速开始](#1-快速开始)
- [2. 核心概念](#2-核心概念)
- [3. 管理后台操作指南](#3-管理后台操作指南)
- [4. API 调用指南](#4-api-调用指南)
- [5. 常见问题与排错](#5-常见问题与排错)
- [6. 附录](#6-附录)

---

## 1. 快速开始

### 1.1 安装部署

#### 方式 A：Windows 双击启动包（推荐非技术用户）

1. 安装 [Docker Desktop](https://www.docker.com/products/docker-desktop/)
2. 解压 `modelflow-win-1.0.0.zip` 到任意目录（如 `D:\ModelFlow`）
3. 双击 **`modelflow-start.exe`**
4. 等待浏览器自动打开 `http://localhost:8080/`

💡 **提示**：首次启动需联网下载 PostgreSQL 镜像（约 100MB）。若公司网络受限，见 [1.1 离线镜像导入](#11-离线镜像导入)。

✅ **一键包随启动器同时拉起 api + worker**：结算补偿、质量画像重算、告警 Webhook 通知、代码沙箱作业均由后台 Worker 处理，无需额外配置。退出启动器（回车或 Ctrl+C）会一并停止两个子进程；需要多实例或 TLS 等生产部署请用方式 B。

#### 方式 A2：macOS 双击启动包（`.app`，推荐 Mac 非技术用户）

在 macOS 上用 `bash scripts/package-mac.sh` 构建的 `ModelFlow-<版本>.dmg` 是 **universal 二进制**（Apple Silicon + Intel 通用）：

1. 打开 DMG，把 `ModelFlow.app` 拖进 Applications（DMG 内已附 Applications 快捷方式）
2. 首次运行：在 Applications 里**右键 ModelFlow → 打开**（应用未做 Apple 签名，需手动放行一次），之后双击即可
3. 安装并启动 [Docker Desktop for Mac](https://www.docker.com/products/docker-desktop/)
4. 双击 `ModelFlow.app`，等待浏览器自动打开 `http://localhost:8080/`

💡 **macOS 差异**：`.env` 与 `launcher.log` 不写进 app bundle，而是放在 `~/Library/Application Support/ModelFlow/`——升级时用新版 app 覆盖旧版，密钥与日志自动沿用，不会因替换应用导致 Provider 密钥失效。停止服务双击 DMG 内的「停止 ModelFlow.command」，或在活动监视器结束 `modelflow-start` 进程（它会一并停掉 api/worker）。

⚠️ Windows 一键包、macOS `.app`、方式 B Compose 三者**二选一**：都创建同名容器 `modelflow-postgres` 但数据卷不同，混用会冲突或"数据像是没了"。

#### 方式 B：Docker Compose（生产推荐）

```bash
git clone <repo-url>
cd modelflow
cp deployments/.env.example deployments/.env
# 编辑 .env：填写 MOMELFLOW_DATABASE_PASSWORD / MOMELFLOW_CRYPTO_MASTER_KEY
docker compose -f deployments/docker-compose.yml up -d postgres
docker compose --profile tools run --rm migrate
docker compose up -d api worker nginx
```

🔑 **密钥生成**：
```bash
# Linux/macOS
openssl rand -base64 32

# Windows PowerShell
[Convert]::ToBase64String((1..32 | %{Get-Random -Max 256}) -as [byte[]])

# Python（跨平台）
python -c "import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())"
```

⚠️ **注意**：`MOMELFLOW_CRYPTO_MASTER_KEY` 必须是 **44 字符**（含尾部 `=`），否则 AES-256 解密失败会导致所有 Provider 密钥无法读取。

#### 方式 C：源码运行（开发者）

```bash
go run ./cmd/api
go run ./cmd/worker         # 后台任务：结算补偿、画像重算、沙箱作业、告警通知
npm --prefix web run dev   # 前端开发服务器 :5173
```

### 1.2 首次登录

- **URL**: `http://localhost:8080/`（部署包）或 `http://localhost:5173/`（开发模式）
- **账号**: `admin@modelflow.local`
- **密码**: `admin123`（生产环境请立即修改！）

🔑 **修改密码**：登录后点击右上角头像 → 「个人档案」→「修改密码」。改密后所有设备需重新登录。

### 1.3 界面总览

登录后左侧菜单按 7 个功能分组，共 27 个页面（含 2 个隐藏页）：

| 分组 | 页面 | 功能 |
|------|------|------|
| **总览** | Dashboard | 运营概览（调用量/成本/Token 趋势、Provider 健康、最近决策） |
| **模型与供应商** | Provider 管理 | 接入外部模型服务商（OpenAI/DeepSeek/Ollama，以及火山、阿里云百炼、GLM、Kimi、MiniMax、百度千帆、腾讯混元、硅基流动/Gemini/xAI/OpenRouter/小米 MiMo 的按量与订阅套餐；配置见 `docs/04-provider/` 各厂商接入规范） |
| | 模型管理 | 注册/同步模型，设置能力标签与价格，启停/归档恢复/批量删除 |
| | 模型能力 | 只读解析模型的 14 项结构化能力与 Token 上限 |
| **智能路由** | 路由策略 | 调整 AUTO 路由的四维权重（质量/成本/延迟/可靠性），保存后需「发布」生效 |
| | 路由隐私 | 配置租户是否允许云端候选，敏感请求硬过滤 |
| | 路由决策 | 按模型/请求 ID/时间筛选每次 AUTO 路由的候选评分与选择理由 |
| | _决策详情_（隐藏页） | 候选排除原因与分项得分，页头可返回列表 |
| **Prompt 工程** | Prompt 优化 | 配置优化引擎的全局规则、保护词、历史压缩与智能改写 |
| | 优化演练 | 手动测试 Prompt 优化效果（对比原文/优化后）与净收益 |
| | 优化记录 | 历史优化运行列表与回滚原因 |
| | Prompt 工具箱 | 校验 / 上下文压缩 / 模板渲染三种演练工具 |
| | Prompt 模板 | 管理优化模板（新建/编辑自定义模板、查看版本历史；内置模板只读） |
| **质量与验证** | 质量引擎 | 单条质量评估明细、失败类别与升级决策 |
| | 模型质量 | 按模型维度查看通过率/均分，可钻取历史 |
| | 质量画像 | 按任务/复杂度聚合，异步重算与权重编辑 |
| | 沙箱作业 | 只读查看代码沙箱作业状态与重试次数 |
| **成本与预算** | Usage 统计 | Token 用量账本（逐条计费与精度标记） |
| | 成本中心 | 费用趋势与按模型/Provider 分摊 |
| | 预算管理 | 月度限额、可用余额与在途预留，超限返回 402 |
| | 告警中心 | 预算/成本/健康/缓存/误判率规则、事件与 Webhook（需 `alert:write` 才能改） |
| **系统管理** | 用户管理 | 创建/编辑/禁用用户，分配角色 |
| | 角色管理 | 自定义角色与权限勾选 |
| | API Key | 数据面调用凭证管理（创建/启停/吊销/永久删除） |
| | 审计日志 | 事件筛选、完整性校验与 CSV 导出 |
| | 系统设置 | 版本/特性开关/健康检查（只读） |
| | _个人档案_（隐藏页） | 顶栏头像进入，查看权限并修改本人密码 |

💡 **提示**：进入页面只需对应 `*:read` 权限，新增/编辑/删除/发布等写操作还需 `*:write`；无权限时按钮自动隐藏。完整页面清单见站点「帮助文档 → 站点功能地图」。

---

## 2. 核心概念

### 2.1 租户（Tenant）

- **定义**：数据隔离的基本单位。每个租户有独立的用户、Provider、模型、账本。
- **默认租户**：系统预置 `Default` 租户（ID `00000000-...-001`），种子数据都在此。
- **多租户场景**：平台管理员可创建新租户，并为每个租户分配独立用户。

💡 **提示**：普通用户登录后只能看到自己租户的数据。平台管理员（admin 角色）可通过 `?tenant_id=` 参数跨租户管理（前端暂不暴露，需通过 API）。

🔒 **租户隔离口径**：所有管理端点在服务端强制校验目标租户——普通用户传其他租户 ID（无论在 query 还是 body）一律 403；仅持 `tenant:switch` 的平台管理员可跨租户。沙箱作业按 ID 查看时若不属于当前租户返回 404。告警规则的系统级规则（`tenant_id` 为空、对所有租户生效）仅由 seed/迁移管理，不提供 API 创建入口。

### 2.2 用户与角色（RBAC）

#### 内置角色

| 角色 | 权限 | 说明 |
|------|------|------|
| `admin` | `*`（通配） | 平台管理员，可跨租户操作 |
| `operator` | 各模块读 + 写（不含系统管理） | 日常运维，可管理 Provider/模型/Prompt 等 |
| `viewer` | 仅 `dashboard:read` | 只读查看 Dashboard |

#### 自定义角色

- 在「角色管理」页创建，勾选权限目录中的权限项
- 权限实时生效：修改角色后，该角色下所有用户的下一次请求立即按新权限判定
- 内置角色不可删除，权限不可修改（仅可改描述）

🛡️ **写操作门控**：进入模块页面只需对应 `*:read` 权限，但新增/编辑/删除/发布等操作还要求 `*:write`（删除 Provider/模型另需 `*:delete`）。无写权限时页面会隐藏这些按钮，直接调用 API 会返回 403。少数纯计算端点即使用 POST 也只需读权限：`POST /prompts/validate`、`POST /prompts/templates/{id}/render`（不落库）；`optimize`、`context/compress`、`alerts/evaluate` 有落库或通知副作用，仍需写权限。

🔑 **权限继承**：API Key 的权限 = Owner 用户的角色权限。给 Owner 换角色，Key 权限即时跟着变。

### 2.3 API Key vs JWT

| 特性 | API Key | JWT |
|------|---------|-----|
| **用途** | 数据面（`/v1/*` OpenAI 兼容接口） | 控制面（`/api/v1/*` 管理后台） |
| **格式** | `mf_<32 位 hex>` | `eyJhbG...`（三段式） |
| **生命周期** | 手动创建/吊销，无过期（除非设 `expires_at`） | 24h 有效期，可刷新续期 |
| **存储** | 库中仅存 SHA-256 哈希，明文仅创建时显示一次 | 客户端 sessionStorage |
| **权限** | 继承 Owner 用户角色 | 携带用户角色与权限列表 |
| **吊销** | 即时生效（状态改 `revoked`） | 改密/禁用用户/角色变更 → `tokens_valid_after` 时间戳后的旧 JWT 全部失效 |

💡 **提示**：API Key 创建后**立即复制保存**，关闭弹窗无法再次查看明文。

### 2.4 Provider 与模型

- **Provider**：外部模型服务商（如 OpenAI、DeepSeek、本地 Ollama，以及火山订阅套餐、阿里云百炼 Token Plan）。需配置 `base_url` + `api_key`（加密存储）；Plan 类型留空 `base_url` 会自动使用官方默认端点。
- **模型**：Provider 下的具体模型（如 `gpt-4o`、`deepseek-chat`、`ark-code-latest`）。需注册到 `model_registry` 才能被 AUTO 路由使用。
- **同步**：点击「从 Provider 同步」可批量拉取 Provider 的模型列表（默认停用，需手动启用并配价格）。火山订阅套餐的网关不提供 `/models`，同步会用内置官方模型目录注册（无需手工逐个添加），官方上新未收录的模型仍可手工注册；订阅套餐模型建议价格设为 0。

⚠️ **注意**：模型被 `usage_ledger`（账本）或 `router_decisions`（决策记录）引用后无法删除，只能停用（`enabled=false`）。

---

## 3. 管理后台操作指南

### 3.1 Dashboard

**功能**：运营概览，展示近 3 天/14 天的调用量、成本、Token 消耗趋势，以及 Provider 健康状态和最近路由决策。

**操作**：
- 右上角切换「按小时」/「按天」粒度
- 点击「刷新」重新加载数据

💡 **提示**：若图表为空，说明时间窗内无账本记录（正常，刚部署时如此）。

### 3.2 Provider 管理

**功能**：接入外部模型服务商。

**操作步骤**：
1. 点击「新增 Provider」
2. 填写表单：
   - **名称**：自定义（如 "火山方舟"）
   - **类型**：选择 `openai_compatible` / `openai` / `deepseek` / `ollama` / `volc_agent_plan` / `volc_coding_plan` / `aliyun_token_plan` / `aliyun_coding_plan` / `aliyun_payg` / `glm_payg` / `glm_coding_plan` / `kimi_payg` / `kimi_coding_plan` / `minimax_payg` / `minimax_m_plan` / `baidu_payg` / `baidu_token_plan` / `hunyuan_payg` / `hunyuan_token_plan` / `anthropic_payg`（Anthropic 官方，原生 Messages 协议）/ `volc_payg` / `siliconflow_payg` / `gemini_payg` / `xai_payg` / `openrouter_payg` / `xiaomi_mimo_payg`（后 6 类均为 OpenAI 兼容按量付费）。Groq / Mistral / Together / 讯飞星火 / 美团 LongCat / 阶跃星辰 / 商汤 / 百川等长尾服务商直接用 `openai_compatible` 填官方端点与 Key 即可
   - **Base URL**：服务商的 API 端点；选择订阅套餐类型后会自动带出官方端点，可按需修改（如走代理）
   - **API Key**：服务商提供的密钥（仅写入，不回显）；订阅套餐必须使用对应套餐的专属 Key
3. 点击「保存」
4. 点击「连接测试」验证连通性

💡 **Base URL 示例**：
| 类型 | 默认 / 示例 Base URL | 说明 |
|------|----------------------|------|
| `openai` | （内置 `https://api.openai.com/v1`） | OpenAI 官方 |
| `deepseek` | （内置 `https://api.deepseek.com/v1`） | DeepSeek 官方 |
| `openai_compatible` | `https://xxx/v1` | 任意 OpenAI 协议网关（vLLM、OneAPI、硅基流动…） |
| `ollama` | `http://localhost:11434` | 本地推理，无需 API Key |
| `volc_agent_plan` | `https://ark.cn-beijing.volces.com/api/plan/v3` | 火山 Agent Plan 订阅套餐，自动带出 |
| `volc_coding_plan` | `https://ark.cn-beijing.volces.com/api/coding/v3` | 火山 Coding Plan 订阅套餐，自动带出 |
| `aliyun_token_plan` | `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1` | 阿里云百炼 Token Plan，自动带出 |
| `aliyun_coding_plan` | `https://coding.dashscope.aliyuncs.com/v1` | 阿里云百炼 Coding Plan，自动带出 |
| `aliyun_payg` | `https://dashscope.aliyuncs.com/compatible-mode/v1` | 百炼按量付费（北京），其他地域手填 |
| `glm_payg` | `https://open.bigmodel.cn/api/paas/v4` | 智谱 GLM 按量付费（标准 API），自动带出 |
| `glm_coding_plan` | `https://open.bigmodel.cn/api/coding/paas/v4` | GLM Coding Plan 订阅套餐，自动带出 |
| `kimi_payg` | `https://api.moonshot.cn/v1` | Kimi 开放平台按量付费（国际站手填 api.moonshot.ai/v1） |
| `kimi_coding_plan` | `https://api.kimi.com/coding/v1` | Kimi Code 会员订阅，自动带出 |
| `minimax_payg` | `https://api.minimax.cn/v1` | MiniMax 按量付费（国际站手填 api.minimax.io/v1） |
| `minimax_m_plan` | `https://api.minimax.cn/v1` | MiniMax M Plan 订阅，端点主机同按量但 Key 不同 |
| `baidu_payg` | `https://qianfan.baidubce.com/v2` | 百度千帆按量付费，自动带出 |
| `baidu_token_plan` | `https://qianfan.baidubce.com/v2/tokenplan/team` | 千帆 Token Plan 企业版；个人版/福利包手填通用 `/v2` |
| `hunyuan_payg` | `https://tokenhub.tencentmaas.com/v1` | 腾讯混元按量付费（广州）；新加坡站手填 `tokenhub-intl.tencentmaas.com/v1` |
| `hunyuan_token_plan` | `https://tokenhub.tencentmaas.com/plan/v3` | 腾讯混元 Token Plan 订阅，自动带出 |
| `anthropic_payg` | `https://api.anthropic.com/v1` | Anthropic 官方 Messages API（**非** OpenAI 兼容端点），自动带出 |
| `volc_payg` | `https://ark.cn-beijing.volces.com/api/v3` | 火山方舟按量付费（标准 OpenAI 兼容），与订阅套餐 Key 不通用 |
| `siliconflow_payg` | `https://api.siliconflow.cn/v1` | 硅基流动按量付费，国产开源模型聚合 |
| `gemini_payg` | `https://generativelanguage.googleapis.com/v1beta/openai` | Google Gemini OpenAI 兼容端点（非原生 generateContent） |
| `xai_payg` | `https://api.x.ai/v1` | xAI Grok 按量付费 |
| `openrouter_payg` | `https://openrouter.ai/api/v1` | OpenRouter 聚合网关按量付费 |
| `xiaomi_mimo_payg` | `https://api.xiaomimimo.com/v1` | 小米 MiMo 按量付费；Token Plan 手填 `token-plan-cn.xiaomimimo.com/v1` + `tp-`/`ttp-` Key |

🔑 **API Key 获取**：
- OpenAI：[Platform API Keys](https://platform.openai.com/api-keys)
- DeepSeek：[Open Platform](https://platform.deepseek.com/api_keys)
- 火山方舟按量：[控制台 → API Key 管理](https://console.volcengine.com/ark)
- 火山 Agent/Coding Plan：对应套餐控制台的**套餐专属 Key**，不能与方舟按量 Key 混用
- 阿里云百炼 Token Plan：Token Plan 专属 Key（团队版以 `sk-sp-` 开头），不能与百炼按量 Key 或 Coding Plan Key 混用
- 阿里云百炼 Coding Plan：套餐专属 Key（`sk-sp-`），与 Token Plan Key、百炼按量 Key 均不可混用
- 阿里云百炼按量付费：百炼 API Key（`sk-`），需与 Base URL 地域一致
- 智谱 GLM 按量付费：开放平台标准 API Key，配 `/api/paas/v4`，不消耗 Coding Plan 额度
- 智谱 GLM Coding Plan：套餐专属 Key，配 `/api/coding/paas/v4`，与标准 API Key 不可混用
- Kimi 按量付费：开放平台标准 Key，配 `api.moonshot.cn/v1`（国际站 `api.moonshot.ai/v1`）；Kimi Code 会员用会员专属 Key 配 `api.kimi.com/coding/v1`，两者互不通用
- MiniMax 按量付费：`sk-api-` 标准 Key；M Plan 订阅用 `sk-cp-` Key，端点主机相同但计费身份不同，不可混用
- 百度千帆按量付费：千帆通用 API Key，配 `/v2`；Token Plan 企业版用订阅专属 Key 配 `/v2/tokenplan/team`，个人版/福利包用订阅 Key 配 `/v2`，不可与按量 Key 混用
- 腾讯混元按量付费：TokenHub 控制台 API Key，配 `/v1`；Token Plan 用 `sk-tp-` 订阅 Key 配 `/plan/v3`，通用与 Hy 套餐共用同一把 Key，与按量 Key 不可混用
- Anthropic 官方 API：[Console → API Keys](https://platform.claude.com/settings/keys) 创建的 `sk-ant-` Key，配 `/v1`，按 Token 后付费（美元计价）

#### 3.2.1 订阅套餐接入要点

1. **先订阅再配置**：未开通套餐时连接测试会返回鉴权/额度错误。
2. **Key 与端点必须配套**：火山 Plan Key 只在 `/api/plan/v3` 或 `/api/coding/v3` 有效；百炼 Token Plan 必须用其专属端点与 Key。混用会返回 401/403。
3. **模型注册**：火山 Plan 点「从 Provider 同步」即可从内置官方目录一次性注册（`ark-code-latest` 由控制台切换实际模型，约 3–5 分钟生效；目录含 deepseek-v4.1-flash / glm-5.4 / kimi-k3.1-pro 等文本模型），新模型默认停用，确认后启用；官方上新未收录的可手工注册。百炼 Token Plan 需从个人版/团队版支持列表中手工注册模型 ID。套餐网关不提供 `/models`，连接测试与模型同步均已内置兼容（不再打 `/models`），通过后仍以真实 Chat 调用确认模型 ID 可用。
4. **价格设为 0**：订阅套餐按套餐计费，不是美元 token 单价，把价格设为 0 可避免扭曲路由成本分；本地 Ollama 模型同样按 0 计。
5. **推理控制**：火山 Plan 对声明 `supports_reasoning` 的模型发送 `thinking:{"type":"disabled"}`；百炼 Token Plan 使用顶层 `enable_thinking:false`；千帆仅支持开启思考的模型（ERNIE 旗舰 / GLM 5.3 系列）自动移除不兼容的 `disabled` 并补 `reasoning_effort:low`；TokenHub 混元直接接受 `disabled`。适配器已自动改写，无需手工设置。
6. **合规提醒**：百炼 Token Plan 个人版、千帆 Token Plan、腾讯云 Token Plan 均限制订阅 Key 仅可在官方允许的 AI 工具中交互式使用，禁止用于生产自动化、批量脚本或后台定时任务；团队版有坐席与并发限制。作为后台网关使用前请确认订阅条款，不符合时改用按量 Key。

详细接入规范见：
- [`docs/04-provider/08-火山方舟订阅套餐接入规范.md`](./04-provider/08-火山方舟订阅套餐接入规范.md)
- [`docs/04-provider/09-阿里云百炼Token Plan接入规范.md`](./04-provider/09-阿里云百炼Token Plan接入规范.md)
- [`docs/04-provider/11-智谱GLM按量与Coding Plan接入规范.md`](./04-provider/11-智谱GLM按量与Coding Plan接入规范.md)
- [`docs/04-provider/12-Kimi按量与Code会员接入规范.md`](./04-provider/12-Kimi按量与Code会员接入规范.md)
- [`docs/04-provider/13-MiniMax按量与M Plan接入规范.md`](./04-provider/13-MiniMax按量与M Plan接入规范.md)
- [`docs/04-provider/14-百度千帆按量与Token Plan接入规范.md`](./04-provider/14-百度千帆按量与Token Plan接入规范.md)
- [`docs/04-provider/15-腾讯混元按量与Token Plan接入规范.md`](./04-provider/15-腾讯混元按量与Token Plan接入规范.md)

⚠️ **火山 auth failed 排查**：见 [5.1 火山 Provider 反复报 401](#51-火山-provider-反复报-401)；订阅套餐 Key/端点混用见 [5.6 订阅套餐鉴权失败](#56-订阅套餐鉴权失败)。

### 3.3 模型管理

**功能**：注册/同步模型，设置能力标签与价格，支持筛选与批量删除。

**操作**：
- **新增模型**：手动填写 Provider、外部模型 ID、展示名、上下文窗口、能力标签
- **从 Provider 同步**：自动拉取 Provider 的模型列表（新模型默认停用）
- **价格**：点模型行「价格」打开抽屉，按「每 1M tokens」或「每 1K tokens」录入输入/输出单价，系统自动换算为内部每 1K 口径；可单独开启「缓存命中价」（不开启则缓存 Token 按输入价计费，显式填 0 表示缓存命中免费）。每次新增都生成不可变价格版本，历史账本不受影响。系统只做 token 数量级换算，不做币种换算，请按供应商结算币种（默认 USD）填写
- **筛选**：顶部「Provider」下拉 + 「名称」搜索框（支持展示名/外部 ID 模糊匹配）
- **批量删除**：勾选表格左侧复选框 → 点击顶部「批量删除（N）」

💡 **能力标签说明**：
- `supports_code`：代码生成能力
- `supports_json_output`：JSON 输出能力（配合 `response_format` 使用）
- `supports_tools`：工具调用能力
- `supports_images`：视觉输入能力（仅供路由过滤；网关当前不转发图片，含 `image_url` 的请求会以说明文本替代，见 4.2.1）
- `supports_reasoning`：推理能力

⚠️ **注意**：被账本/决策引用的模型无法删除，会提示"已被用量账本/决策记录引用，无法删除（可改为停用）"。此时点击「编辑」→ 取消勾选「启用」即可。

### 3.4 路由策略

**功能**：调整 AUTO 路由的四维权重与参数。

**操作**：
- **权重滑块**：质量/成本/延迟/可靠性，四项之和必须 = 1.0
- **复杂度→预期输出 Token**：`trivial`/`simple`/`medium`/`complex` 四级（按 0/1/2/3+ 个任务信号判定：长 Prompt、代码请求、多步骤、JSON 输出、工具调用各计 1 分；`trivial` 为无任何信号的简单问答，预期输出 80 Token；`simple` 单信号、`medium` 双信号、`complex` 三信号及以上）。复杂度只看**你发送的原始问题**，不受结构化 Prompt 改写（五段式）注入的模板词影响；决策详情里的"复杂度/置信度"因此始终反映真实提问。
- **冷启动延迟**：新模型首次调用的预估延迟（ms）
- **最大候选数**：AUTO 路由时最多尝试几个模型（1-10）

💡 **提示**：保存后立即生效，无需重启。权重调整会影响后续所有 `model=auto` 的请求。

### 3.5 Prompt 优化（原「规则」）

**功能**：配置 Prompt 优化引擎的全局规则，按租户隔离。

**操作**：
1. 切换到「规则」Tab
2. 调整各项参数：
   - **规则开关**：启用/禁用 4 个内置规则（空白压缩、去重、System 裁剪、历史压缩）
   - **System 裁剪**：是否允许裁剪 System Prompt
   - **历史压缩**：保留最近 N 条消息，单条/单行最大字符数
   - **保护关键词**：命中则绝不删除或改写（如代码块、JSON Schema）
   - **最小保留比例**：低于此比例视为过度压缩，触发回滚（0.2-1.0）
   - **智能优化**：启用后会在规则优化后调用 LLM 进一步改写
3. 点击「保存规则」

💡 **提示**：保存后版本号自动递增，可在页面顶部看到"当前版本：rule-v-xxx"。

🔍 **验证生效**：切换到「优化演练」Tab，输入一段 Prompt 点「执行优化」，查看「节省率」是否变化。

#### 3.5.1 Prompt 模板（可编辑）

**功能**：管理「System 精炼 / 历史压缩 / 自定义」三类优化模板。内置模板只读；自定义模板可新建、编辑，每次编辑生成新版本。

**操作**：
1. 进入「Prompt 工程 → Prompt 模板」
2. 点「新建模板」填写名称、类型、说明与内容；内容中用 `{{变量名}}` 声明占位符
3. 「变量」一栏可留空，后端会自动从内容中提取所有 `{{var}}`；也可手动填写逗号分隔的变量名
4. 点「详情」查看当前内容与完整版本历史（含每次修改的变量与内容）
5. 渲染模板：在「Prompt 工具箱 → 模板渲染」选择模板并填入变量 JSON 即可预览

💡 **提示**：模板类型合法值为 `system_refine`（System 精炼）、`history_compress`（历史压缩）、`custom`（自定义）；编辑内置模板会被引擎拒绝。写操作需要 `prompt:write` 权限。

### 3.6 质量引擎 / 模型质量 / 质量画像 / 沙箱作业

**质量引擎**：查看模型输出的质量评估明细。
- **筛选**：按模型/请求/通过与否过滤
- **详情**：点击行展开抽屉，查看逐项检查结果（结构/语义/代码编译）与失败类别

**模型质量**：按模型维度聚合通过率/均分/失败分类，可钻取历史明细。

**质量画像**：按「任务类型 × 复杂度」维度聚合评分，样本 ≥5 时回灌路由。
- **异步重算**：点击刷新触发后台 Worker 重算，需稍后刷新查看
- **权重编辑**：调整各维度权重（需 `quality:write`）

**沙箱作业**：只读查看代码沙箱作业状态与重试次数（`succeeded`/`completed` 为成功，`failed`/`dead` 为失败）。沙箱执行与画像重算同为 Worker 异步任务；仅运行 api 进程时作业会一直等待。

💡 **提示**：质量评估在每次 `/v1/chat/completions` 或 `/v1/messages` 成功后自动执行，无需手动触发；可通过 `MOMELFLOW_FEATURE_QUALITY_ENGINE=false` 全局关闭。

### 3.7 Usage / 成本 / 预算

**Usage 统计**：
- 时间范围 + 模型维度过滤
- 服务端分页（每页 20/50/100 条）

**成本中心**：
- 费用趋势图（按小时/天）
- 按模型分摊表

**预算管理**：
- 编辑月度限额
- 查看当前余额/已用/预留
- 超限时自动返回 402

💡 **提示**：预算拦截基于**预估成本**（输入 Token × 输入单价 + 预期输出 Token × 输出单价），非实际消耗。若预估偏大，可在请求中显式传 `max_tokens` 让估算更准。实际计费会识别上游返回的缓存命中 Token（`prompt_tokens_details.cached_tokens` 等），按模型价格版本中的缓存命中价核算；Usage 明细中的 `cached_tokens` 是 `input_tokens` 的子集，不会重复计入总 Token。

### 3.8 告警中心

**功能**：基于预算/成本/Provider 健康/缓存命中率/路由误判率配置阈值规则，触发后由 Worker 异步推送 Webhook。

**操作**：
- **规则**：新增/编辑规则，选择指标类型、阈值、比较方式与通知渠道（需 `alert:write`；删除规则需更高权限）
- **事件**：查看已触发的告警事件与通知投递结果
- **手动评估**：`POST /api/v1/alerts/evaluate` 立即跑一轮规则（有通知副作用，需写权限）

💡 **提示**：系统级规则（`tenant_id` 为空、对所有租户生效）仅由 seed/迁移管理，不提供 API 创建入口；普通用户只能管理自己租户的规则，跨租户操作会被拒绝（403）。Webhook 经 Worker 异步投递，查看 `launcher.log` 或 Worker 日志排查投递失败。

### 3.9 审计日志

**功能**：查询平台操作审计事件，做完整性校验并导出 CSV。

**操作**：
- **筛选**：按事件类型/操作者/时间范围过滤
- **完整性校验**：校验审计链是否被篡改
- **导出**：`POST /api/v1/audit/export` 导出为 CSV

💡 **提示**：API Key 永久删除（`DELETE /api/v1/api-keys/{id}/permanent`）后历史请求与审计事件仍保留，仅移除凭证本体；对应事件类型为 `APIKEY_DELETED`。

### 3.10 用户管理

**功能**：创建/编辑/禁用用户，分配角色。

**操作**：
- **新建用户**：填写邮箱/姓名/角色/初始密码
- **切换角色**：下拉选择目标角色（即时生效，旧 JWT 失效）
- **禁用/启用**：禁用后该用户所有 JWT/API Key 立即失效
- **重置密码**：强制该用户所有设备下线

⚠️ **锁死保护**：租户内最后一个可用 admin 不可被降级/禁用/删除。

### 3.11 角色管理

**功能**：创建自定义角色，勾选权限。

**操作**：
1. 点击「新建角色」
2. 填写角色名、描述
3. 勾选权限（支持多选）
4. 保存

💡 **提示**：内置角色（admin/operator/viewer）不可删除，权限不可修改（仅可改描述）。

### 3.12 API Key 管理

**功能**：创建/启用/禁用/吊销数据面调用凭证。

**操作**：
- **新建**：填写名称，选择归属用户（默认当前登录用户），平台管理员可代他人签发
- **复制明文**：创建后立即复制（仅显示一次）
- **禁用/启用**：切换状态，禁用后该 Key 调 `/v1` 立即 401
- **吊销**：终态操作，不可恢复

💡 **配额**：每个用户最多 2 把可用 Key（active + disabled；revoked 不计）。

🔍 **权限继承**：Key 的权限 = Owner 用户的角色权限。Owner 换角色，Key 权限即时跟着变。

### 3.13 个人档案

**功能**：查看当前身份，修改密码。

**操作**：
- 点击右上角头像 → 「个人档案」
- 查看邮箱/姓名/角色/租户/权限列表
- 修改密码（改后所有设备需重新登录）

---

## 4. API 调用指南

### 4.1 认证

#### 控制面（`/api/v1/*`）：JWT

1. 登录获取 JWT（`-c` 把 HttpOnly Cookie 存入 `cookies.txt`）：
```bash
curl -c cookies.txt -X POST http://<host>/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@modelflow.local","password":"admin123"}'
# 返回: {"code":"OK","data":{"access_token":"eyJ...","refresh_token":"","expires_in":86400}}
# refresh_token 只写入 HttpOnly Cookie（响应体恒为空），-c 保存到 cookies.txt
```

2. 后续请求带 JWT：
```bash
curl http://<host>/api/v1/users \
  -H "Authorization: Bearer <access_token>"
```

3. Token 过期后续期（`-b` 读取 Cookie，`-c` 保存轮换后的新 Cookie）：
```bash
curl -b cookies.txt -c cookies.txt -X POST http://<host>/api/v1/auth/refresh \
  -H 'Content-Type: application/json'
```

🔑 **提示**：refresh token 从 HttpOnly Cookie 读取（响应体无该字段，XSS 无法窃取）；非浏览器客户端也可在 body 传 `refresh_token`。前端已实现自动续期（单飞锁），无需手动处理。

#### 数据面（`/v1/*`）：API Key

```bash
curl http://<host>/v1/chat/completions \
  -H "Authorization: Bearer mf_xxxxxxxx..." \
  -H 'Content-Type: application/json' \
  -d '{"model":"auto","messages":[{"role":"user","content":"hi"}]}'
```

🔑 **API Key 获取**：在管理后台「API Key」页创建，或在部署包 `.env` 中找到 `MOMELFLOW_CRYPTO_MASTER_KEY` 对应的 dev key（仅限开发环境）。

### 4.2 OpenAI 兼容接口

#### `/v1/chat/completions`（POST）

**请求体**：
```json
{
  "model": "auto" | "<external_model_id>",
  "messages": [{"role": "user", "content": "..."}],
  "max_tokens": 100,
  "temperature": 0.7,
  "stream": false,
  "stream_options": {"include_usage": true},
  "response_format": {"type": "json_object"},
  "metadata": {
    "modelflow_quality": {
      "required_keywords": ["退款"],
      "code_language": "go"
    }
  }
}
```

**响应**：
```json
{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "created": 1234567890,
  "model": "deepseek-chat",
  "choices": [{"index": 0, "message": {"role": "assistant", "content": "..."}, "finish_reason": "stop"}],
  "usage": {"prompt_tokens": 10, "completion_tokens": 50, "total_tokens": 60},
  "modelflow_warnings": ["routed to deepseek-chat (simple, attempt 1)"]
}
```

💡 **提示**：`modelflow_warnings` 数组记录路由/质量/升级的详细信息，便于调试。

💡 **流式用量**：`stream:true` 时默认只输出正文帧和 `data: [DONE]`；如需在流中拿到 token 用量，请求中加 `"stream_options":{"include_usage":true}`，网关会在 `[DONE]` 之前追加一个 `"choices":[]` 的 usage 帧（`prompt_tokens`/`completion_tokens`/`total_tokens`），数值与账本一致。上游不报用量时按估算值填充。AUTO 与非 AUTO 均支持。Anthropic 端点（`POST /v1/messages`）的 `message_delta.usage` 始终带真实计数，无需额外参数。

#### `/v1/models`（GET）

返回当前 API Key 所属租户**真实可用**的模型（`model_registry` 中 `enabled=true`、`status=active`、chat 类型且 Provider 启用），无缓存，启停即时生效。

**响应**：
```json
{
  "object": "list",
  "data": [{
    "id": "qwen3.5:9b",
    "object": "model",
    "created": 1794652200,
    "owned_by": "modelflow",
    "name": "qwen3.5:9b",
    "context_window": 262144,
    "capabilities": ["chat"],
    "modelflow_model_id": "6f4dc096-7d1d-4d59-b1c5-8b4e339e27ba",
    "modelflow_provider": "Ollama Local"
  }]
}
```

`id` 可直接作为 `/v1/chat/completions` 的 `model` 使用；`modelflow_*` 是扩展字段，标准 OpenAI SDK 会忽略。详情端点 `GET /v1/models/{id}` 支持含 `/` 的模型名；停用或跨租户的模型返回 404。

### 4.2.1 Anthropic 兼容接口（`POST /v1/messages`）

Claude Code、Anthropic SDK 等客户端可直接接入。认证用 `x-api-key: <API Key>`（或沿用 `Authorization: Bearer`）。请求为 Anthropic Messages 格式（`system` 顶层、`max_tokens` 必填、`content` 可为文本块数组），响应为 Anthropic Message 对象；`stream:true` 输出 Anthropic SSE 事件序列。与 OpenAI 端点共用同一路由/AUTO/预算/审计链路。

```bash
curl http://<host>/v1/messages -H "x-api-key: mf_dev_key_..." -H "content-type: application/json" \
  -d '{"model":"auto","max_tokens":200,"messages":[{"role":"user","content":"你是谁"}]}'
```

工具定义（`tools` / `tool_choice`）会转换为 OpenAI function 形态；但当前**不支持**模型主动返回结构化 `tool_use`（无端到端 tool_calls 管线），工具交互以带前缀的文本降级表达，图片输入以说明文本替代。完整规范见 [`docs/03-api/10-Anthropic兼容接口规范.md`](./03-api/10-Anthropic兼容接口规范.md)。

**出站到 Anthropic 官方**：新增 `anthropic_payg` Provider 后，被路由到该 Provider 的模型会使用 Anthropic **原生** Messages 协议直连 `api.anthropic.com`（`x-api-key` + `anthropic-version`），而不是把请求改写为 OpenAI 兼容协议。这与上面的入站兼容端点互不冲突：入站负责让 Anthropic 客户端接入 ModelFlow，出站负责 ModelFlow 调用 Anthropic。详见 [`docs/04-provider/16-Anthropic官方API接入规范.md`](./04-provider/16-Anthropic官方API接入规范.md)。

### 4.2.2 可靠性与缓存行为

**响应缓存（默认关闭）**：设置 `MOMELFLOW_RESPONSE_CACHE_ENABLED=true` 并应用迁移 `0046` 后，相同请求（归一化 prompt + 实际模型 + 采样参数 + 流式选项）直接回放缓存响应。缓存按租户隔离，命中**不写账本、不扣预算**；工具调用与空消息不缓存。需单次跳过缓存时在请求体加 `"metadata":{"modelflow_cache":false}`。可用 `MOMELFLOW_RESPONSE_CACHE_TTL`（默认 `10m`）调整有效期。

**出站重试**：Provider 返回 429 / 超时 / 5xx（连接错误）时，在拿到 200 响应前按「指数退避 + full jitter」重试，最多 `MOMELFLOW_PROVIDER_RETRY_MAX_ATTEMPTS` 次（默认 2），尊重上游 `Retry-After` 且不超出请求剩余超时。401/403/404/402 与预算错误**不重试**，直接交给 AUTO 故障转移或返回错误。流式只在 HTTP 握手阶段重试，已开始输出的内容不会重复发送。

**全局并发闸门**：设置 `MOMELFLOW_SERVER_MAX_CONCURRENT_REQUESTS=N`（默认 0 即关闭）后，数据面同时最多放行 N 个请求，超出的排队等待 `MOMELFLOW_SERVER_CONCURRENCY_QUEUE_TIMEOUT`（默认 2s），超时返回 503 + `Retry-After: 1`，错误体按 OpenAI / Anthropic 协议输出便于 SDK 解析。`/health`、`/ready`、`/metrics` 与公开配置端点不受闸门影响。

**请求体大小上限**：网关对所有 `/v1/**` 与 `/api/v1/**` 请求施加 `MOMELFLOW_SERVER_MAX_REQUEST_BODY`（默认 10485760 字节即 10MB）上限。`Content-Length` 超限直接返回 413，未知长度的流式 body 由读取层硬上限兜底；错误体按 OpenAI / Anthropic 协议输出。合法的大 prompt / 模板若超过该值，请调高此配置。

**CORS 与生产环境**：`MOMELFLOW_SECURITY_CORS_ALLOW_ORIGINS` 接受逗号分隔的精确 origin 列表，仅命中时回显并附带 `Vary: Origin`，不会对未知来源放行，也从不设置 `Access-Control-Allow-Credentials`（refresh token 始终在 SameSite=Strict Cookie 中）。生产环境（`GO_ENV=production`）禁止使用 `*`，须显式列出来源；留空表示不发送 CORS 头（同源部署推荐）。

**登录爆破防护**：除全局 IP 限流外，登录还按账号（email）累计失败次数——连续失败 5 次后临时锁定，返回 `429 LOGIN_THROTTLED` 并附 `Retry-After`，锁定时长从 30 秒起指数翻倍（最长 30 分钟）；该账号下次登录成功后计数清零。错误文案统一为「invalid email or password」，不会暴露账号是否存在。

**API Key 仅用于数据面**：`mf_` 前缀 API Key 只能调用 `/v1/**`（OpenAI/Anthropic 兼容接口），访问管理接口 `/api/v1/**` 会被拒绝（403）——即使该 Key 继承了创建者的全部角色权限。管理后台请使用登录后的 JWT Cookie，勿用 API Key 调管理接口。

**路由在线学习（默认关闭）**：设置 `MOMELFLOW_ROUTER_LEARNING_ENABLED=true` 并应用迁移 `0047` 后，AUTO 路由从确定性评分升级为 UCB 探索-利用——静态质量分仍是冷启动先验，样本量达标后才按「质量 + 成本 + 延迟」联合奖励调权；`MOMELFLOW_ROUTER_LEARNING_EXPLORE_RATIO`（默认 0.10）控制试探流量，探索加分上限为 `min(ratio*100, 25)` 分，避免探索让成本失控。`MOMELFLOW_ROUTER_LEARNING_LOCKED_MODELS` 可锁定关键模型直通（不参与扰动），硬升云任务也会跳过探索。每次决策的 `bandit_mode`（explore / exploit / locked）与 `bandit_score` 写入 `router_decisions`，可解释、可回滚；关闭开关即回到完全确定的排序。配置细节见 [`docs/01-architecture/05-系统配置与环境变量规范.md`](./01-architecture/05-系统配置与环境变量规范.md)。

**误判可观测**：决策日志现在结构化记录任务评分、置信度、置信档位与复杂度信号明细（此前只拼在 `decision_reason` 文本里）。用户切换模型或重提请求时可通过 `POST /api/v1/routing/decisions/{id}/correction` 上报纠正信号；`GET /api/v1/routing/decisions/corrections` 按时间 / 租户 / 复杂度返回误判率（仅「切换模型 / 重提请求」计入）。管理后台「路由决策日志」页可直接查看误判率概览，详情页可标记纠正。

**链路追踪（默认关闭）**：设置 `MOMELFLOW_OTEL_ENABLED=true` 后启用。实现为零依赖手写 W3C `traceparent`（请求头透传、响应头回写）与 OTLP/HTTP JSON exporter，上报至 `MOMELFLOW_OTEL_ENDPOINT`（默认 `http://localhost:4318/v1/traces`）。采样率由 `MOMELFLOW_OTEL_SAMPLE_RATE`（0–1）控制，按 trace ID 低位稳定采样。Span 层级为 HTTP root → `chat.completion` → `provider.execute` / `provider.execute_stream` → `quality.evaluate`（质量模块内部含 `quality.engine` / `quality.judge` 子 span）；关闭时中间件直接透传，无额外开销。Worker 与 PostgreSQL 暂不插桩。配置细节见 [`docs/01-architecture/05-系统配置与环境变量规范.md`](./01-architecture/05-系统配置与环境变量规范.md)。

**成本与质量告警**：设置 `MOMELFLOW_ALERT_ENABLED=true` 并应用迁移 `0048` 后，API 进程按 `MOMELFLOW_ALERT_EVAL_INTERVAL`（默认 1m）周期评估预算阈值、成本突增、Provider 健康、缓存命中异常与路由误判率五类规则。命中事件写入 `alert_events` 并按冷却期去重，Webhook 通过 Outbox 交给 Worker 异步投递（失败重试）。管理后台「成本与预算 → 告警中心」可配置规则、查看事件与手动触发一次评估；写操作需 `alert:write`。

相关指标：`modelflow_response_cache_hits_total`、`modelflow_response_cache_misses_total`、`modelflow_concurrency_gate_inflight`、`modelflow_concurrency_gate_rejected_total`、`modelflow_routing_decision_task_score`、`modelflow_routing_decision_confidence`、`modelflow_routing_corrections_total`、`modelflow_routing_bandit_explorations_total`。

### 4.3 管理接口

#### 用户管理

- `GET /api/v1/users`：列表（支持 `?tenant_id=` 过滤）
- `POST /api/v1/users`：创建
- `PUT /api/v1/users/{id}`：更新姓名/状态
- `POST /api/v1/users/{id}/role`：分配角色
- `POST /api/v1/users/{id}/status`：启用/禁用
- `POST /api/v1/users/{id}/reset-password`：重置口令
- `DELETE /api/v1/users/{id}`：删除

#### 角色管理

- `GET /api/v1/roles`：列表（内置 + 自定义）
- `POST /api/v1/roles`：创建自定义角色
- `PUT /api/v1/roles/{id}`：修改描述/权限
- `DELETE /api/v1/roles/{id}`：删除（内置角色拒绝）

#### Provider

- `GET /api/v1/providers`：列表（含健康状态）
- `POST /api/v1/providers`：创建；`provider_type` 支持 `ollama` / `openai` / `deepseek` / `openai_compatible` / `volc_agent_plan` / `volc_coding_plan` / `aliyun_token_plan` / `aliyun_coding_plan` / `aliyun_payg` / `glm_payg` / `glm_coding_plan` / `kimi_payg` / `kimi_coding_plan` / `minimax_payg` / `minimax_m_plan` / `baidu_payg` / `baidu_token_plan` / `hunyuan_payg` / `hunyuan_token_plan` / `anthropic_payg` / `volc_payg` / `siliconflow_payg` / `gemini_payg` / `xai_payg` / `openrouter_payg` / `xiaomi_mimo_payg`
- `PUT /api/v1/providers/{id}`：编辑（API Key 留空表示不修改）。**每个 Provider 只有一个生效 Key**，V1 不支持多 Key 池；401 不重试、不换 Key，429 只做同 Key 退避。需要多账号时请建多个 Provider 记录，由 AUTO 故障转移在 Provider 级切换。详见 `docs/14-ai-development/06-未实现项与后续实现计划.md` F3-2
- `POST /api/v1/providers/{id}/toggle`：启用/停用
- `POST /api/v1/providers/{id}/test`：连接测试

订阅套餐创建示例（`base_url` 留空使用官方默认端点）：

```bash
curl -X POST http://<host>/api/v1/providers \
  -H "Authorization: Bearer <JWT>" \
  -H 'Content-Type: application/json' \
  -d '{"name":"火山 Agent Plan","provider_type":"volc_agent_plan","api_key":"<套餐专属Key>","enabled":true}'
```

#### API Key

- `GET /api/v1/api-keys`：列表
- `POST /api/v1/api-keys`：创建（返回明文 + record）
- `POST /api/v1/api-keys/{id}/status`：启用/禁用
- `DELETE /api/v1/api-keys/{id}`：吊销（终态，不可再启用）
- `DELETE /api/v1/api-keys/{id}/permanent`：永久删除（仅 `status=revoked` 的 Key 可删；历史请求记录保留，仅置空 key 关联）

#### 路由决策与反馈

- `GET /api/v1/routing/decisions`：决策列表（支持 `?request_id=&complexity=&model_id=&request_record_id=&from=&to=&limit=&offset=`；`request_id` 同时匹配业务请求 ID 与记录 UUID）
- `GET /api/v1/routing/decisions/count`：同过滤条件的总数
- `GET /api/v1/routing/decisions/{id}`：单条详情（含结构化任务评分、置信度、置信档位与信号明细）
- `POST /api/v1/routing/decisions/{id}/correction`：上报纠正信号；body 含 `correction_type`（`model_switch` / `request_retry` / `prompt_change` / `manual_review`），可选 `corrected_model_id`、`note`、`source`
- `GET /api/v1/routing/decisions/corrections`：误判率（按复杂度分桶，支持 `?from=&to=`；仅「切换模型 / 重提请求」计入）

#### Prompt 规则

- `GET /api/v1/prompts/rules`：读取当前配置
- `PUT /api/v1/prompts/rules`：更新配置（版本自动递增）

#### 模型管理

- `GET /api/v1/models`：列表（支持 `?provider_id=&name=&enabled=&available=&limit=&offset=`；`available=true` 与 `/v1/models` 同口径）
- `GET /api/v1/models/count`：计数（同上过滤）
- `POST /api/v1/models`：创建
- `PUT /api/v1/models/{id}`：更新
- `DELETE /api/v1/models/{id}`：删除
- `POST /api/v1/models/batch-delete`：批量删除（返回 `{deleted, failed}`）

#### 其他管理接口（按模块分组）

管理后台页面调用的其余接口按模块分组如下，参数与响应字段详见 [`docs/03-api/03-管理后台API接口规范.md`](./03-api/03-管理后台API接口规范.md)：

- **认证与系统**：`/auth/login` `/auth/me` `/auth/refresh` `/auth/logout` `/auth/change-password` `/permissions` `/config/public`（免鉴权）
- **智能路由**：`/routing/strategies`（GET/PUT）、`/routing/strategies/{id}/versions`（GET）、`/routing/strategies/{id}/publish`（POST）、`/routing/decisions`（GET）、`/routing/decisions/{id}`（GET）、`/routing/privacy`（GET/PUT）
- **质量与沙箱**：`/quality/results`、`/quality/history`、`/quality/stats`、`/quality/profiles`、`/quality/profiles/refresh`（POST）、`/quality/profiles/weights`（PUT）、`/sandbox/jobs`、`/sandbox/jobs/{id}`
- **成本与预算**：`/usage`、`/costs`、`/costs/trend`、`/budget`（GET/PUT）、`/models/{id}/prices`（GET/POST）
- **告警中心**：`/alerts/rules`（GET/POST）、`/alerts/rules/{id}`（DELETE）、`/alerts/events`（GET）、`/alerts/evaluate`（POST）；写操作需 `alert:write`
- **审计**：`/audit/logs`、`/audit/logs/{id}`、`/audit/stats`、`/audit/export`（POST）
- **Prompt 工具箱**：`/prompts/optimize`、`/prompts/validate`、`/prompts/context/compress`、`/prompts/templates`（GET/POST）、`/prompts/templates/{id}`（GET/PUT）、`/prompts/templates/{id}/render`（POST）、`/prompts/optimizations`（GET）、`/prompts/optimizations/{id}`（GET）、`/prompts/context/compressions/{id}`（GET）
- **租户**：`/tenants`（GET/POST）

> 公共端点：`GET /health`（存活）、`GET /ready`（就绪，真实 DB Ping）、`GET /metrics`（Prometheus，`MOMELFLOW_METRICS_TOKEN` 非空时需 Bearer）。
>
> Worker 另在 `MOMELFLOW_WORKER_METRICS_ADDR`（默认 `:9091`）暴露 `/metrics` 与 `/health`，复用同一 `MOMELFLOW_METRICS_ENABLED` / `MOMELFLOW_METRICS_TOKEN` 开关与鉴权；Prometheus 抓取 target 为 `worker:9091`，留空地址则禁用。

---

## 5. 常见问题与排错

### 5.1 火山 Provider 反复报 401

**现象**：连接测试返回 `{"status":"degraded","error":"auth failed: ..."}`

**根因**：99% 是 `MOMELFLOW_CRYPTO_MASTER_KEY` 长度不对（应为 44 字符，末尾含 `=`），导致解密失败 → 空凭据发出 → 火山报 "missing"。

**三步定位法**：
1. 查 `launcher.log` 里有没有 `failed to decrypt provider credential`
2. 有 → 检查 `.env` 的 `MOMELFLOW_CRYPTO_MASTER_KEY` 长度
3. 非法 → 重新生成（Python：`python -c "import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())"`）→ 写入 `.env` → **重启服务** → **重新保存火山 API Key**（旧密文用旧 master key 加密，新 key 解不开）

⚠️ **注意**：修改 master key 后必须重启服务 + 重存所有 Provider 密钥。

### 5.2 前端页面空白或 403

**可能原因**：
- JWT 过期（默认 24h）→ 重新登录
- 浏览器缓存了旧 JS chunk → Ctrl+F5 强制刷新
- 角色权限不足 → 联系管理员分配 `system:*:read` 权限

### 5.3 批量删除模型报外键错误

**原因**：模型被 `usage_ledger`（账本）或 `router_decisions`（决策记录）引用。

**解决**：改为停用（`enabled=false`），不删除。

### 5.4 API Key 创建后调 `/v1` 仍 401

**检查项**：
1. Owner 用户是否 active？（禁用用户 → Key 即刻失效）
2. Owner 角色是否有 `chat:execute` 权限？（viewer 没有）
3. Key 状态是否 active？（disabled/revoked 均不可用）

### 5.5 预算并发测试全部 200（未被拦截）

**原因**：请求未带 `max_tokens` → 预估输出 512 tokens → 单请求成本约 0.3 美元。若限额设为 0.01，第一笔就会 402。

**解决**：在请求中显式传 `"max_tokens": 8` 让预估更准，或提高限额到 1.5 测试。

### 5.6 订阅套餐鉴权失败

**现象**：火山 Agent/Coding Plan、百炼 Token Plan、千帆 Token Plan 或腾讯混元 Token Plan 连接测试返回 401/403，或提示 `model_not_found` / `InvalidApiKey` / `Incorrect API key provided`。

**按顺序检查**：
1. **Key 类型**：火山 Plan 用套餐专属 Key，不是方舟按量 Key；百炼 Token Plan 用 `sk-sp-` 专属 Key，不能混用百炼按量 Key 或 Coding Plan Key；GLM Coding Plan 用套餐专属 Key；千帆 Token Plan 用订阅专属 Key；腾讯混元 Token Plan 用 `sk-tp-` Key（通用与 Hy 套餐共用），均不能与按量 Key 混用。
2. **端点配套**：火山 Agent Plan 为 `/api/plan/v3`，Coding Plan 为 `/api/coding/v3`；百炼 Token Plan 为 `token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`；千帆 Token Plan 企业版为 `/v2/tokenplan/team`（个人版/福利包为 `/v2`）；腾讯混元 Token Plan 为 `/plan/v3`。选错类型时请删除后重建，编辑只会改字段不会自动切换默认端点。
3. **套餐状态**：确认套餐已订阅且未过期；百炼 Credits 用尽会返回 429，不会自动转按量计费；腾讯 Token Plan 订阅月额度用尽返回 `20097`，需等待重置或升级。
4. **模型 ID**：百炼 Token Plan 必须使用个人版/团队版支持列表内的模型；火山 Plan 的 `ark-code-latest` 由控制台「开通管理」切换实际模型，切换后 3–5 分钟生效；腾讯混元按量需先在 TokenHub 控制台启用模型，否则返回 `402xxx`。
5. **协议匹配**：火山、百炼、千帆、腾讯混元等订阅套餐的上游网关**只走 OpenAI 协议**（`.../v3`、`.../compatible-mode/v1`、`/v2`、`/plan/v3` 等）。若要直连 Anthropic 官方原生 Messages 协议，请单独新增 `anthropic_payg` Provider（用 `sk-ant-` Key），不要把 Anthropic 的 Key 填到上述类型。注意这与本项目**对外提供的接口**不同——对外同时提供 OpenAI `/v1/chat/completions` 与 Anthropic `/v1/messages`（见 4.2.1）。

---

## 6. 附录

### 6.1 环境变量说明

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `MOMELFLOW_DATABASE_HOST` | `localhost` | PostgreSQL 地址 |
| `MOMELFLOW_DATABASE_PORT` | `5432` | PostgreSQL 端口 |
| `MOMELFLOW_DATABASE_NAME` | `modelflow` | 数据库名 |
| `MOMELFLOW_DATABASE_USER` | `modelflow` | 用户名 |
| `MOMELFLOW_DATABASE_PASSWORD` | _(无)_ | 密码（必填） |
| `MOMELFLOW_CRYPTO_MASTER_KEY` | _(自动生成)_ | AES-256 密钥（44 字符 base64） |
| `MOMELFLOW_AUTH_JWT_SECRET` | _(自动生成)_ | JWT 签名密钥（≥32 字符）；非 DevMode 时必填，留空会拒绝启动（仅本地 DevMode 允许开发兜底密钥） |
| `MOMELFLOW_SERVER_ADDR` | `:8080` | API 监听地址 |
| `MOMELFLOW_SECURITY_ADMIN_AUTH_ENFORCED` | `true` | 管理 API 强制鉴权（开发可设 false） |
| `MOMELFLOW_SERVER_RATE_LIMIT_GLOBAL` | — | 全局请求速率上限（超限 429） |
| `MOMELFLOW_SERVER_RATE_LIMIT_PER_KEY` | — | 单 API Key 速率上限 |
| `MOMELFLOW_SERVER_MAX_CONCURRENT_REQUESTS` | — | 全局并发闸门上限（超限 503 + Retry-After） |
| `MOMELFLOW_SERVER_MAX_REQUEST_BODY` | `10485760`（10MB） | 单请求体字节上限（超限 413，覆盖 `/v1/**` 与 `/api/v1/**`） |
| `MOMELFLOW_SECURITY_CORS_ALLOW_ORIGINS` | `*` | CORS 允许的 origin（逗号分隔精确匹配；生产环境禁止 `*`） |
| `MOMELFLOW_DATABASE_AUTO_MIGRATE` | `false` | 启动时自动迁移（生产保持 false，独立执行 migrate） |
| `MOMELFLOW_AUTH_ACCESS_TTL` | `24h` | JWT 有效期 |
| `MOMELFLOW_OTEL_ENABLED` | `false` | 链路追踪开关（HTTP → chat → provider → quality） |
| `MOMELFLOW_OTEL_ENDPOINT` | `http://localhost:4318/v1/traces` | OTLP/HTTP JSON 上报地址 |
| `MOMELFLOW_METRICS_ENABLED` | `true` | Prometheus 指标开关 |
| `MOMELFLOW_METRICS_TOKEN` | _(空)_ | `/metrics` Bearer 鉴权令牌；生产启用 metrics 时必填，否则拒绝启动（不暴露指标可设 `MOMELFLOW_METRICS_ENABLED=false`） |
| `MOMELFLOW_WORKER_METRICS_ADDR` | `:9091` | Worker 指标/健康端点地址（留空禁用） |
| `MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER` | `true` | 智能改写全局开关（false 时强制跳过 LLM 改写） |
| `MOMELFLOW_FEATURE_QUALITY_ENGINE` | `true` | 质量引擎全局开关 |

### 6.2 数据库迁移

```bash
# 查看状态
go run ./cmd/migrate --action=status

# 向上迁移
go run ./cmd/migrate --action=migrate

# 回滚最近 N 步
go run ./cmd/migrate --action=rollback --steps=1
```

⚠️ **注意**：`rollback` 会按逆序读取并执行对应的 `.down.sql`，**真实回滚表结构（DDL）**，随后删除 `schema_migrations` 中的迁移记录。执行前必须先备份并在演练环境验证；`.down.sql` 成对存在即为回滚脚本，涉及数据删除不可逆，生产库请勿直接试跑。

### 6.3 日志位置

- **部署包**：`<部署目录>/launcher.log`
- **Docker Compose**：`docker compose logs -f api`
- **源码运行**：stdout/stderr

### 6.4 文件结构

```
modelflow/
├── cmd/
│   ├── api/          # 主服务入口
│   ├── worker/       # 后台任务消费者（结算补偿/画像重算/沙箱/告警通知，含 :9091 /metrics）
│   ├── launcher/     # Windows 双击启动器
│   └── migrate/      # 数据库迁移工具
├── internal/
│   ├── auth/         # 认证授权模块
│   ├── budget/       # 预算模块
│   ├── cost/         # 成本模块
│   ├── gateway/      # HTTP 网关（路由/中间件）
│   ├── provider/     # Provider 管理
│   ├── prompt/       # Prompt 优化引擎
│   ├── quality/      # 质量引擎
│   └── router/       # AUTO 路由
├── migrations/       # SQL 迁移文件（0001-0048，含增量 up 与手工 down 脚本）
├── web/              # 前端源码
│   └── dist/         # 构建产物
├── docs/             # 文档
│   ├── 15-user-guide/   # 使用指南
│   └── external-verification-guide.md  # 外部验证脚本
└── release/
    └── win-launcher/    # Windows 一键包
        └── modelflow-win-1.0.0.zip
```

---

**文档维护**：功能变更后请同步更新对应章节，并在文件顶部更新"最后更新"日期。

**反馈渠道**：遇到问题请提 Issue 或联系开发团队。
