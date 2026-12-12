<template>
  <HelpShell
    title="功能总览与快速开始"
    subtitle="从安装到第一次调用，再到日常运维——按需要展开对应章节"
    icon="reading"
    :sections="sections"
  >
    <section id="start">
      <h3>快速开始</h3>
      <div class="help-grid cols-3">
        <el-card shadow="never" class="mini-card">
          <div class="mini-label">访问地址</div>
          <div class="mini-value">localhost:8080</div>
          <div class="help-muted">开发模式为 :5173</div>
        </el-card>
        <el-card shadow="never" class="mini-card">
          <div class="mini-label">默认账号</div>
          <div class="mini-value">admin@modelflow.local</div>
          <div class="help-muted">生产环境请立即改密</div>
        </el-card>
        <el-card shadow="never" class="mini-card">
          <div class="mini-label">默认密码</div>
          <div class="mini-value">admin123</div>
          <div class="help-muted">头像 → 个人档案修改</div>
        </el-card>
      </div>

      <el-tabs v-model="installTab" class="start-tabs">
        <el-tab-pane name="win">
          <template #label><el-icon><Monitor /></el-icon> Windows 一键包</template>
          <ol>
            <li>安装 Docker Desktop 并保持运行。</li>
            <li>解压 <span class="help-mono">modelflow-win-1.0.0.zip</span>，双击 <span class="help-mono">modelflow-start.exe</span>。</li>
            <li>浏览器自动打开 <span class="help-mono">http://localhost:8080/</span>，用默认账号登录。</li>
          </ol>
          <p class="help-muted">首次启动会下载 PostgreSQL 镜像。公司网络受限时可先导入离线镜像，见「常见问题」。</p>
          <el-alert type="success" :closable="false" show-icon>一键包随启动器同时拉起 api 与 worker：结算补偿、质量画像重算、告警通知、代码沙箱作业均由后台 worker 处理；退出启动器时两者会一并停止。</el-alert>
        </el-tab-pane>
        <el-tab-pane name="docker">
          <template #label><el-icon><Connection /></el-icon> Docker Compose</template>
          <HelpCode lang="bash">git clone &lt;repo-url&gt; modelflow &amp;&amp; cd modelflow
cp deployments/.env.example deployments/.env
# 填写 MOMELFLOW_DATABASE_PASSWORD / MOMELFLOW_CRYPTO_MASTER_KEY
docker compose -f deployments/docker-compose.yml up -d postgres
docker compose --profile tools run --rm migrate
docker compose up -d api worker nginx</HelpCode>
          <p class="help-muted">主密钥必须是 44 字符 Base64（含尾部等号），否则 Provider 密钥解密失败。生成命令：<span class="help-mono">python -c "import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())"</span></p>
        </el-tab-pane>
        <el-tab-pane name="source">
          <template #label><el-icon><Tools /></el-icon> 源码运行</template>
          <HelpCode lang="bash">go run ./cmd/api
go run ./cmd/worker
npm --prefix web run dev   # 前端 :5173</HelpCode>
          <p class="help-muted">需先准备 PostgreSQL，并按顺序执行 migrations 下全部 up.sql 与 seed_admin.sql。</p>
        </el-tab-pane>
      </el-tabs>
    </section>

    <section id="provider">
      <h3>Provider 类型速查</h3>
      <p>平台本身不带模型，需先接入推理源。除本地 Ollama 外均需 API Key；订阅套餐类型选中后会自动带出官方 Base URL，API 创建时留空也会自动补齐。</p>
      <el-table :data="providerTypes" border stripe size="small">
        <el-table-column prop="type" label="类型" width="180" />
        <el-table-column prop="scene" label="典型场景" min-width="180" />
        <el-table-column prop="key" label="API Key" width="170" />
        <el-table-column prop="url" label="默认 / 示例 Base URL" min-width="300" />
      </el-table>
      <el-alert class="help-tip" type="warning" :closable="false" show-icon>
        Key 与端点必须配套：火山、百炼、GLM、Kimi 各计费模式的 Key 与端点互不通用；MiniMax 按量与 M Plan 端点主机相同但 Key 计费身份不同（sk-api- / sk-cp-）。混用会返回 401/403 或错误地走按量计费。
      </el-alert>

      <h4>订阅套餐配置要点</h4>
      <el-collapse v-model="activePlans">
        <el-collapse-item title="火山 Agent Plan / Coding Plan" name="volc">
          <ul>
            <li>类型分别选 <span class="help-mono">volc_agent_plan</span> / <span class="help-mono">volc_coding_plan</span>，端点为 <span class="help-mono">/api/plan/v3</span> / <span class="help-mono">/api/coding/v3</span>。</li>
            <li>使用套餐专属 Key，不是方舟平台按量 Key；未订阅套餐时连接测试会返回鉴权/额度错误。</li>
            <li><strong>模型同步</strong>：套餐网关没有 <span class="help-mono">/models</span> 接口，点「从 Provider 同步」会从内置官方目录一次性注册（含 <span class="help-mono">ark-code-latest</span>、deepseek-v4.1-flash、glm-5.4、kimi-k3.1-pro 等），新模型默认停用，确认后启用。官方上新未收录的可手工新建。</li>
            <li><span class="help-mono">ark-code-latest</span> 由控制台切换实际模型，约 3–5 分钟生效。</li>
            <li>订阅套餐边际成本为 0，模型价格建议设为 0，避免扭曲路由成本分。</li>
            <li>仅支持 OpenAI 兼容端点，不支持 Anthropic 端点（无 <span class="help-mono">/v3</span>）。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="阿里云百炼 Token Plan" name="aliyun">
          <ul>
            <li>类型选 <span class="help-mono">aliyun_token_plan</span>，端点为 <span class="help-mono">token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1</span>。</li>
            <li>使用 Token Plan 专属 Key（团队版 <span class="help-mono">sk-sp-</span> 开头），不能混用百炼按量 Key。</li>
            <li>模型 ID 必须在个人版/团队版支持列表内；若套餐不提供 <span class="help-mono">/models</span> 列表，连接测试可能显示 degraded，以真实 Chat 调用为准。</li>
            <li>适配器自动把推理控制改写为 <span class="help-mono">enable_thinking:false</span>，不使用火山的 thinking 字段。</li>
            <li>个人版禁止生产自动化、批量脚本或后台定时任务；团队版有坐席与并发限制。用作后台网关前请确认订阅条款。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="阿里云百炼 Coding Plan / 按量付费" name="aliyun-others">
          <ul>
            <li>Coding Plan（固定月费）：类型选 <span class="help-mono">aliyun_coding_plan</span>，端点 <span class="help-mono">coding.dashscope.aliyuncs.com/v1</span>，使用套餐专属 Key（<span class="help-mono">sk-sp-</span>），按调用次数抵扣额度。</li>
            <li>按量付费：类型选 <span class="help-mono">aliyun_payg</span>，默认端点 <span class="help-mono">dashscope.aliyuncs.com/compatible-mode/v1</span>（华北2/北京），使用百炼 <span class="help-mono">sk-</span> Key；新加坡/弗吉尼亚地域请在创建时手填对应端点。</li>
            <li>三种百炼计费模式的 Key 与端点互不通用，也不能与火山套餐混用；混用会 401/403 或错误地走按量计费。</li>
            <li>Coding Plan 网关通常没有 <span class="help-mono">/models</span> 接口：连接测试用极小 chat 请求验证鉴权，模型请到「模型管理」手工新建官方支持的 ID（如 <span class="help-mono">qwen3-coder-plus</span>）。</li>
            <li>适配器同样把推理控制改写为 <span class="help-mono">enable_thinking:false</span>，避免思考占用输出预算。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="智谱 GLM Coding Plan / 按量付费" name="glm">
          <ul>
            <li>Coding Plan（订阅）：类型选 <span class="help-mono">glm_coding_plan</span>，端点 <span class="help-mono">open.bigmodel.cn/api/coding/paas/v4</span>，填套餐专属 Key，按套餐额度抵扣。</li>
            <li>按量付费：类型选 <span class="help-mono">glm_payg</span>，默认端点 <span class="help-mono">open.bigmodel.cn/api/paas/v4</span>，填标准 API Key，按 Token 计费，不消耗 Coding Plan 额度。两者 Key/端点不可混用。</li>
            <li><strong>模型同步</strong>：走内置 GLM 目录（Coding Plan 含 <span class="help-mono">glm-5.4</span>，按量目录不含 5.4——标准 API 尚未开放）；连接测试用极小 chat 探测鉴权，不发 <span class="help-mono">/models</span>。</li>
            <li><strong>Anthropic 客户端</strong>（Claude Code 等）请接网关 <span class="help-mono">POST /v1/messages</span>（<span class="help-mono">x-api-key</span>）。出站由所选 Provider 适配：GLM 等服务商仍走 OpenAI 兼容协议；若需直连 Anthropic 官方，请新增 <span class="help-mono">anthropic_payg</span> Provider，走原生 Messages 协议。</li>
            <li>订阅套餐边际成本为 0，模型价格建议设为 0；按量付费按官方单价录入成本。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="Kimi 按量 / Code 会员" name="kimi">
          <ul>
            <li>按量：类型 <span class="help-mono">kimi_payg</span>，端点 <span class="help-mono">api.moonshot.cn/v1</span>（国际站 <span class="help-mono">api.moonshot.ai/v1</span>），模型 ID 带前缀 <span class="help-mono">kimi-k3.1-pro</span>。</li>
            <li>Code 会员：类型 <span class="help-mono">kimi_coding_plan</span>，端点 <span class="help-mono">api.kimi.com/coding/v1</span>，会员专属 Key，模型 ID 无前缀 <span class="help-mono">k3.1-pro</span>。</li>
            <li>两套体系 Key/端点/模型前缀均不同，不可混用；K3 系列固定参数与 thinking 由系统自动移除。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="MiniMax 按量 / M Plan" name="minimax">
          <ul>
            <li>按量：类型 <span class="help-mono">minimax_payg</span>，端点 <span class="help-mono">api.minimax.cn/v1</span>（国际站 <span class="help-mono">api.minimax.io/v1</span>），用 <span class="help-mono">sk-api-</span> Key。</li>
            <li>M Plan：类型 <span class="help-mono">minimax_m_plan</span>，端点主机相同，用 <span class="help-mono">sk-cp-</span> 订阅 Key；两者计费身份不同，不可混用。</li>
            <li>思考按模型区分：M3.1-Flash 强制思考，系统把 <span class="help-mono">thinking:disabled</span> 改为 <span class="help-mono">adaptive</span>（<span class="help-mono">reasoning_effort:none</span> 改为 low）；M3/M2.x 保留 disabled 以跳过思考、避免空输出。</li>
            <li>已弃用的 <span class="help-mono">max_tokens</span> 统一改名为 <span class="help-mono">max_completion_tokens</span>，数据面与健康探测请求均生效。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="百度千帆按量 / Token Plan" name="baidu">
          <ul>
            <li>按量：类型 <span class="help-mono">baidu_payg</span>，端点 <span class="help-mono">qianfan.baidubce.com/v2</span>，用千帆通用 API Key，按 Token 后付费（部分模型有高峰/空闲价与缓存命中价）。</li>
            <li>Token Plan：类型 <span class="help-mono">baidu_token_plan</span>，企业版端点 <span class="help-mono">qianfan.baidubce.com/v2/tokenplan/team</span>；个人版 / Token 福利包请把 Base URL 改为 <span class="help-mono">qianfan.baidubce.com/v2</span>，并使用订阅专属 Key。</li>
            <li>ERNIE 旗舰与 GLM 5.3 系列仅支持开启思考，系统自动移除 <span class="help-mono">thinking:disabled</span>；ERNIE 旗舰 / Light DT 未指定时补 <span class="help-mono">reasoning_effort:low</span>，保留小预算下的正文输出。</li>
            <li>订阅 Key 仅限条款允许的 AI 工具交互式使用，作为应用后端调用前请确认合规性。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="腾讯混元按量 / Token Plan" name="hunyuan">
          <ul>
            <li>按量：类型 <span class="help-mono">hunyuan_payg</span>，广州站端点 <span class="help-mono">tokenhub.tencentmaas.com/v1</span>（新加坡站手填 <span class="help-mono">tokenhub-intl.tencentmaas.com/v1</span>），用 TokenHub API Key；首次使用需在控制台启用模型。</li>
            <li>Token Plan：类型 <span class="help-mono">hunyuan_token_plan</span>，端点 <span class="help-mono">tokenhub.tencentmaas.com/plan/v3</span>，用 <span class="help-mono">sk-tp-</span> Key；通用与 Hy 套餐共用同一把 Key。</li>
            <li>内置目录含 <span class="help-mono">hy4-flash</span> / <span class="help-mono">hy4</span> / <span class="help-mono">hy3</span> / <span class="help-mono">tc-code-latest</span>；混元模型支持 <span class="help-mono">thinking:disabled</span>，可避免小预算空输出。</li>
            <li>Token Plan 条款禁止自动化脚本或应用后端批量调用，接入前请确认合规性。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="Anthropic 官方 API（按量）" name="anthropic">
          <ul>
            <li>类型选 <span class="help-mono">anthropic_payg</span>，默认端点 <span class="help-mono">api.anthropic.com/v1</span>，用 Console 的 <span class="help-mono">sk-ant-</span> Key，按 Token 后付费。</li>
            <li>出站走 Anthropic 原生 Messages 协议：<span class="help-mono">POST /v1/messages</span> + <span class="help-mono">x-api-key</span> + <span class="help-mono">anthropic-version: 2023-06-01</span>，不是 OpenAI 兼容端点。</li>
            <li>模型同步优先走 <span class="help-mono">GET /v1/models</span>，失败时回退内置 Claude 目录（<span class="help-mono">claude-sonnet-5-5</span> / <span class="help-mono">claude-opus-5-5</span> / <span class="help-mono">claude-haiku-5-5</span> 等）。</li>
            <li>系统消息自动提升到顶层 <span class="help-mono">system</span> 字段；工具定义转为 <span class="help-mono">input_schema</span>。缓存命中的输入 Token 单独计费，页面价格可用每 1M 单位录入。</li>
            <li>Anthropic 官方以美元计价，模型价格请按控制台单价折算人民币后录入。 Mythos 系列需通过 Anthropic 验证计划才能调用。</li>
          </ul>
        </el-collapse-item>
        <el-collapse-item title="火山按量 / 硅基流动 / Gemini / xAI / OpenRouter / 小米 MiMo（按量）" name="new-payg">
          <ul>
            <li><strong>火山方舟按量</strong>：类型 <span class="help-mono">volc_payg</span>，端点 <span class="help-mono">ark.cn-beijing.volces.com/api/v3</span>，用方舟按量 Key（与 Agent/Coding Plan 订阅 Key 不通用）。模型 ID 如 <span class="help-mono">doubao-seed-2-1-pro-260915</span>。</li>
            <li><strong>硅基流动</strong>：类型 <span class="help-mono">siliconflow_payg</span>，端点 <span class="help-mono">api.siliconflow.cn/v1</span>，国产开源模型聚合。模型 ID 带厂商前缀，如 <span class="help-mono">Qwen/Qwen3-32B</span> / <span class="help-mono">deepseek-ai/DeepSeek-R1</span>。</li>
            <li><strong>Google Gemini</strong>：类型 <span class="help-mono">gemini_payg</span>，端点 <span class="help-mono">generativelanguage.googleapis.com/v1beta/openai</span>（OpenAI 兼容端点，不是原生 generateContent）。模型如 <span class="help-mono">gemini-2.5-pro</span> / <span class="help-mono">gemini-2.5-flash</span>。</li>
            <li><strong>xAI Grok</strong>：类型 <span class="help-mono">xai_payg</span>，端点 <span class="help-mono">api.x.ai/v1</span>，模型如 <span class="help-mono">grok-4</span> / <span class="help-mono">grok-3-mini</span>。</li>
            <li><strong>OpenRouter</strong>：类型 <span class="help-mono">openrouter_payg</span>，端点 <span class="help-mono">openrouter.ai/api/v1</span>，一个 Key 调用数百款模型，模型 ID 带厂商前缀（如 <span class="help-mono">openai/gpt-5</span>）。</li>
            <li><strong>小米 MiMo</strong>：类型 <span class="help-mono">xiaomi_mimo_payg</span>，按量端点 <span class="help-mono">api.xiaomimimo.com/v1</span>（<span class="help-mono">sk-</span> Key）；Token Plan 订阅手填 <span class="help-mono">token-plan-cn.xiaomimimo.com/v1</span> 并用 <span class="help-mono">tp-</span>/<span class="help-mono">ttp-</span> Key，额度互不通用。模型如 <span class="help-mono">mimo-v2.5-pro</span> / <span class="help-mono">mimo-v2-flash</span>。</li>
            <li>这 6 类均为 OpenAI 兼容协议，模型同步优先走线上 <span class="help-mono">GET /v1/models</span>，失败时回退内置目录；连接测试用极小 chat 探测鉴权。Groq / Mistral / Together / 讯飞星火 / 美团 LongCat / 阶跃星辰 / 商汤 / 百川等长尾服务商可直接用 <span class="help-mono">openai_compatible</span> 填官方端点与 Key，无需专用类型。海外厂商按美元计价，价格请折算后录入（可用每 1M 单位）。</li>
          </ul>
        </el-collapse-item>
      </el-collapse>
      <p class="help-muted">完整规范见仓库 docs/04-provider/08 / 09 / 10 / 11 / 12 / 13 / 14 / 15 / 16 / 17 / 18 / 19 / 20 / 21 / 22 十五份接入规范。</p>
    </section>

    <section id="map">
      <h3>站点功能地图</h3>
      <p>共 {{ pageCount }} 个页面，按侧边栏分组。点击路由路径可直接跳转；隐藏页面（决策详情、个人档案）也列在其中。</p>
      <div class="help-grid cols-2">
        <el-card v-for="g in mapGroups" :key="g.title" shadow="never" class="map-card">
          <template #header>
            <div class="map-card-head">
              <el-icon :size="15"><component :is="g.icon" /></el-icon>
              <span>{{ g.title }}</span>
              <el-tag size="small" type="info" effect="plain">{{ g.pages.length }}</el-tag>
            </div>
          </template>
          <ul class="page-list">
            <li v-for="p in g.pages" :key="p.path">
              <div class="page-title">
                <RouterLink :to="p.path">{{ p.name }}</RouterLink>
                <span class="help-mono">{{ p.path }}</span>
              </div>
              <div class="help-muted">{{ p.desc }}</div>
            </li>
          </ul>
        </el-card>
      </div>
      <el-alert class="help-tip" type="info" :closable="false" show-icon>
        路由守卫校验读权限，部分写按钮另有写权限门禁；遇到 403 请联系管理员在「角色管理」勾选权限。
      </el-alert>
    </section>

    <section id="concepts">
      <h3>核心概念</h3>
      <p>理解这几件事，配置和排错都会快很多。默认展开最常用的两项。</p>
      <el-collapse v-model="activeConcepts">
        <el-collapse-item v-for="c in concepts" :key="c.id" :title="c.title" :name="c.id">
          <ul>
            <li v-for="(line, i) in c.lines" :key="i">{{ line }}</li>
          </ul>
        </el-collapse-item>
      </el-collapse>
    </section>

    <section id="fields">
      <h3>字段速查</h3>
      <p>按页面列出最常配置的字段。需要完整参数时以页面表单为准。</p>
      <el-input v-model="fieldQuery" placeholder="搜索字段名称、取值或说明…" clearable :prefix-icon="Search" style="margin-bottom: 12px" />
      <el-collapse v-model="activeFields" accordion>
        <el-collapse-item v-for="sec in filteredFields" :key="sec.name" :name="sec.name">
          <template #title>
            <span class="field-title">{{ sec.title }}</span>
            <el-tag size="small" type="info" effect="plain" class="field-count">{{ sec.rows.length }}</el-tag>
          </template>
          <el-table :data="sec.rows" border stripe size="small" style="width: 100%">
            <el-table-column prop="field" label="字段" width="180" />
            <el-table-column prop="format" label="取值" width="220" />
            <el-table-column prop="hint" label="说明与注意事项" min-width="320" />
          </el-table>
          <el-alert v-if="sec.tip" :title="sec.tip" type="info" :closable="false" show-icon class="help-tip" />
        </el-collapse-item>
      </el-collapse>
      <div v-if="!filteredFields.length" class="empty-fields">没有匹配的字段</div>
    </section>

    <section id="flow">
      <h3>典型工作流</h3>
      <el-steps direction="vertical" :active="0">
        <el-step title="接入服务商" description="Provider 管理新增 Provider，按类型填 base_url 与 API Key（订阅套餐用专属 Key 与端点），点连接测试确认可用。" />
        <el-step title="注册模型" description="从 Provider 同步或手工新增，核对上下文窗口、能力标签与价格，再启用。" />
        <el-step title="配置路由" description="调整四维权重与预期 Token，保存后必须「发布」才生效；按需配置路由隐私。" />
        <el-step title="创建 API Key" description="系统管理 → API Key 创建数据面凭据，明文只显示一次。" />
        <el-step title="发起调用" description="POST /v1/chat/completions，model 传 auto 或具体 external_model_id。" />
        <el-step title="观察与调优" description="Dashboard 看大盘，路由决策看选择理由，质量与成本页看效果和费用。" />
      </el-steps>

      <h4>一次最小可用请求</h4>
      <HelpCode lang="bash">curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer mf_你的APIKey" \
  -H "Content-Type: application/json" \
  -d '{"model":"auto","messages":[{"role":"user","content":"用 Go 写一个令牌桶限流器"}],"max_tokens":200}'</HelpCode>
      <p>响应中的 <span class="help-mono">modelflow_warnings</span> 会提示实际命中的模型、复杂度与改写信息。完整参数见「API 调用指南」。</p>
      <p class="help-muted">可靠性：429 / 超时 / 5xx 在 Provider 出站层按指数退避 + 抖动重试（尊重 Retry-After），认证与预算错误不重试；可选开启响应缓存（命中不计费）与全局并发闸门（超限 503 + Retry-After）。路由在线学习默认关闭，开启后以 UCB 探索-利用动态调权，锁定模型可直通；决策可上报人工纠正并统计误判率。可选开启 OTLP 链路追踪（HTTP → chat → provider → quality，Worker 与 PostgreSQL 暂不插桩）与成本/质量阈值告警（Webhook 经 Worker 异步投递）。详见「API 调用指南 → 可靠性与缓存行为」。</p>
    </section>

    <section id="dictionary">
      <h3>状态字典</h3>
      <el-collapse v-model="activeDict" accordion>
        <el-collapse-item v-for="d in dictSections" :key="d.name" :title="d.title" :name="d.name">
          <div class="dict-grid">
            <div v-for="r in d.rows" :key="r.value" class="dict-row">
              <span class="dict-key">{{ r.value }}</span>
              <span>{{ r.meaning }}</span>
            </div>
          </div>
        </el-collapse-item>
      </el-collapse>
    </section>
  </HelpShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Search, Monitor, Connection, Tools, Grid, Setting, MagicStick, DataLine, Coin, User, Reading } from '@element-plus/icons-vue'
import HelpShell from './HelpShell.vue'
import HelpCode from './HelpCode.vue'

const sections = [
  { id: 'start', title: '快速开始', icon: 'magic', keywords: '安装 部署 登录 账号 密码' },
  { id: 'provider', title: 'Provider 类型速查', icon: 'connection', keywords: '火山 阿里云 百炼 智谱 GLM Kimi MiniMax 百度千帆 腾讯混元 Anthropic Claude Hy4 Agent Coding Token Plan M Plan 订阅套餐 API Key Base URL' },
  { id: 'map', title: '站点功能地图', icon: 'grid', keywords: '页面 路由 菜单 功能' },
  { id: 'concepts', title: '核心概念', icon: 'reading', keywords: '租户 权限 路由 能力 质量 预算 告警 审计 Webhook 沙箱 画像' },
  { id: 'fields', title: '字段速查', icon: 'setting', keywords: '参数 配置 表单 权重 标签 告警 审计 画像 沙箱' },
  { id: 'flow', title: '典型工作流', icon: 'link', keywords: '步骤 接入 调用 发布' },
  { id: 'dictionary', title: '状态字典', icon: 'doc', keywords: '状态 枚举 错误码' }
]

const pageCount = computed(() => mapGroups.reduce((n, g) => n + g.pages.length, 0))

const installTab = ref('win')
const activePlans = ref<string[]>([])
const activeConcepts = ref(['tenant', 'routing'])
const activeFields = ref('provider')
const activeDict = ref('apikey')
const fieldQuery = ref('')

const providerTypes = [
  { type: 'ollama', scene: '本地推理', key: '不需要', url: 'http://localhost:11434' },
  { type: 'openai', scene: 'OpenAI 官方', key: '官方 Key', url: '内置 api.openai.com' },
  { type: 'deepseek', scene: 'DeepSeek 官方', key: '官方 Key', url: '内置 api.deepseek.com' },
  { type: 'openai_compatible', scene: '任意 OpenAI 协议网关（vLLM、OneAPI 等）', key: '通常要', url: 'https://xxx/v1' },
  { type: 'volc_agent_plan', scene: '火山方舟 Agent Plan 订阅套餐', key: '套餐专属 Key', url: 'https://ark.cn-beijing.volces.com/api/plan/v3' },
  { type: 'volc_coding_plan', scene: '火山方舟 Coding Plan 订阅套餐', key: '套餐专属 Key', url: 'https://ark.cn-beijing.volces.com/api/coding/v3' },
  { type: 'aliyun_token_plan', scene: '阿里云百炼 Token Plan 订阅套餐', key: 'sk-sp- 专属 Key', url: 'https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1' },
  { type: 'aliyun_coding_plan', scene: '阿里云百炼 Coding Plan 订阅套餐', key: 'Coding Plan 专属 Key（sk-sp-）', url: 'https://coding.dashscope.aliyuncs.com/v1' },
  { type: 'aliyun_payg', scene: '阿里云百炼按量付费', key: '百炼 API Key（sk-）', url: 'https://dashscope.aliyuncs.com/compatible-mode/v1' },
  { type: 'glm_payg', scene: '智谱 GLM 按量付费（标准 API）', key: '开放平台标准 API Key', url: 'https://open.bigmodel.cn/api/paas/v4' },
  { type: 'glm_coding_plan', scene: '智谱 GLM Coding Plan 订阅套餐', key: '套餐专属 Key', url: 'https://open.bigmodel.cn/api/coding/paas/v4' },
  { type: 'kimi_payg', scene: 'Kimi 开放平台按量付费', key: '平台标准 Key', url: 'https://api.moonshot.cn/v1' },
  { type: 'kimi_coding_plan', scene: 'Kimi Code 会员订阅', key: '会员专属 Key', url: 'https://api.kimi.com/coding/v1' },
  { type: 'minimax_payg', scene: 'MiniMax 按量付费', key: 'sk-api- 标准 Key', url: 'https://api.minimax.cn/v1' },
  { type: 'minimax_m_plan', scene: 'MiniMax M Plan 订阅', key: 'sk-cp- 订阅 Key', url: 'https://api.minimax.cn/v1（主机同按量）' },
  { type: 'baidu_payg', scene: '百度千帆按量付费', key: '千帆通用 API Key', url: 'https://qianfan.baidubce.com/v2' },
  { type: 'baidu_token_plan', scene: '百度千帆 Token Plan 订阅', key: '订阅专属 Key', url: 'https://qianfan.baidubce.com/v2/tokenplan/team（企业版；个人版手填 /v2）' },
  { type: 'hunyuan_payg', scene: '腾讯混元按量付费（TokenHub）', key: 'TokenHub API Key', url: 'https://tokenhub.tencentmaas.com/v1（新加坡手填 tokenhub-intl）' },
  { type: 'hunyuan_token_plan', scene: '腾讯混元 Token Plan 订阅', key: 'sk-tp- 订阅 Key', url: 'https://tokenhub.tencentmaas.com/plan/v3' },
  { type: 'anthropic_payg', scene: 'Anthropic 官方 API 按量付费（原生 Messages 协议）', key: 'sk-ant- 官方 Key', url: 'https://api.anthropic.com/v1' },
  { type: 'volc_payg', scene: '火山方舟按量付费（标准 OpenAI 兼容）', key: '方舟按量 Key', url: 'https://ark.cn-beijing.volces.com/api/v3' },
  { type: 'siliconflow_payg', scene: '硅基流动按量付费（国产开源模型聚合）', key: '平台 API Key', url: 'https://api.siliconflow.cn/v1' },
  { type: 'gemini_payg', scene: 'Google Gemini 按量付费（OpenAI 兼容端点）', key: 'Google AI Studio Key', url: 'https://generativelanguage.googleapis.com/v1beta/openai' },
  { type: 'xai_payg', scene: 'xAI Grok 按量付费', key: 'xAI Console Key', url: 'https://api.x.ai/v1' },
  { type: 'openrouter_payg', scene: 'OpenRouter 聚合网关按量付费', key: 'OpenRouter Key', url: 'https://openrouter.ai/api/v1' },
  { type: 'xiaomi_mimo_payg', scene: '小米 MiMo 按量付费（Token Plan 手填端点）', key: 'sk- 按量 Key / tp- 订阅 Key', url: 'https://api.xiaomimimo.com/v1' }
]

const mapGroups = [
  {
    title: '总览',
    icon: DataLine,
    pages: [{ name: 'Dashboard', path: '/dashboard', desc: '调用量/成本/Token 趋势、Provider 健康与最近决策' }]
  },
  {
    title: '模型与供应商',
    icon: Connection,
    pages: [
      { name: 'Provider 管理', path: '/providers', desc: '新增/编辑、启停、连接测试与可用模型清单' },
      { name: '模型管理', path: '/models', desc: '同步、能力标签、价格、启停、归档恢复与批量删除' },
      { name: '模型能力', path: '/models/capabilities', desc: '只读解析 14 项结构化能力与 Token 上限' }
    ]
  },
  {
    title: '智能路由',
    icon: Setting,
    pages: [
      { name: '路由策略', path: '/routing/strategies', desc: '四维权重与预期 Token，保存后需发布生效' },
      { name: '路由隐私', path: '/routing/privacy', desc: '租户是否允许云端候选，敏感请求硬过滤' },
      { name: '路由决策', path: '/decisions', desc: '按模型、请求 ID、时间筛选决策日志' },
      { name: '决策详情', path: '/decisions/:id', desc: '候选排除原因、分项得分；页头可返回列表' }
    ]
  },
  {
    title: 'Prompt 工程',
    icon: MagicStick,
    pages: [
      { name: 'Prompt 优化', path: '/prompt/rules', desc: '全局规则、保护词、历史压缩与智能改写' },
      { name: '优化演练', path: '/prompt/playground', desc: '手动执行优化，查看 Diff 与净收益' },
      { name: '优化记录', path: '/prompt/records', desc: '最近 100 条运行结果与回滚原因' },
      { name: 'Prompt 工具箱', path: '/prompt/tools', desc: '校验、上下文压缩、模板渲染三个独立工具' },
      { name: 'Prompt 模板', path: '/prompt/templates', desc: '新建/编辑自定义模板，查看版本历史；内置模板只读' }
    ]
  },
  {
    title: '质量与验证',
    icon: Grid,
    pages: [
      { name: '质量引擎', path: '/quality/results', desc: '单条质量结果、失败类别与升级决策' },
      { name: '模型质量', path: '/quality/models', desc: '按模型聚合通过率与均分，可钻取历史' },
      { name: '质量画像', path: '/quality/profiles', desc: '按任务/复杂度聚合，异步重算与权重编辑' },
      { name: '沙箱作业', path: '/sandbox/jobs', desc: '只读查看代码沙箱状态与重试次数' }
    ]
  },
  {
    title: '成本与预算',
    icon: Coin,
    pages: [
      { name: 'Usage 统计', path: '/usage', desc: '逐条计费账本与 Token 精度标记' },
      { name: '成本中心', path: '/cost', desc: '成本卡片、趋势图与 Provider/模型分摊' },
      { name: '预算管理', path: '/budget', desc: '月度限额、可用余额与在途预留' },
      { name: '告警中心', path: '/alerts', desc: '预算/成本/健康/缓存/误判率规则、事件与 Webhook（需 alert:write 才能改）' }
    ]
  },
  {
    title: '系统管理',
    icon: User,
    pages: [
      { name: '用户管理', path: '/settings/users', desc: '建号、改角色、启停、重置密码与删除' },
      { name: '角色管理', path: '/settings/roles', desc: '自定义角色与权限勾选' },
      { name: 'API Key', path: '/settings/api-keys', desc: '创建/启停/吊销/永久删除数据面凭据' },
      { name: '审计日志', path: '/settings/audit-logs', desc: '事件筛选、完整性校验与 CSV 导出' },
      { name: '系统设置', path: '/settings/system', desc: '只读查看版本、特性开关与健康检查' },
      { name: '个人档案', path: '/profile', desc: '顶栏头像进入，查看权限并修改本人密码' }
    ]
  }
]

const concepts = [
  {
    id: 'tenant',
    title: '租户与权限',
    lines: [
      '租户是数据隔离单位，各自拥有用户、Provider、模型、账本、预算与审计数据；系统预置 Default 租户。',
      '每个用户有一个角色，角色决定权限；权限分读（router:read）与写（prompt:write）。在「角色管理」中维护。',
      '内置角色：admin（全部权限）、operator（业务读写）、viewer（仅 Dashboard 只读）。'
    ]
  },
  {
    id: 'auth',
    title: 'JWT 与 API Key',
    lines: [
      'JWT 用于管理后台 /api/v1/*，24 小时有效；access token 存 sessionStorage，refresh token 存 HttpOnly Cookie。',
      'API Key 用于数据面 /v1/*，格式 mf_ 前缀 + 32 位十六进制；创建时明文只显示一次，库中只存 SHA-256。',
      'Key 权限实时继承 owner 用户；owner 被禁用/删除立即失效。状态 active/disabled 可互切，revoked 为终态且可永久删除。',
      '每人最多 2 把可用 Key（active + disabled 计入配额），无过期时间。'
    ]
  },
  {
    id: 'provider',
    title: 'Provider 与模型生命周期',
    lines: [
      'Provider 是外部服务商；除 Ollama 外都需要 API Key，密钥加密存储且不回显。订阅套餐（火山 Agent/Coding Plan、百炼 Token Plan）必须用套餐专属 Key 与配套端点。',
      '「从 Provider 同步」拉取的模型默认停用，需核对能力标签与价格后再启用。',
      '无历史引用的模型直接删除；被账本或决策引用的自动归档，可在「模型管理」勾选「显示已归档」后恢复。',
      '本地模型价格统一按 0 计，云模型取最新生效价格版本；价格直接影响路由成本分与预算预估。'
    ]
  },
  {
    id: 'routing',
    title: 'AUTO 路由链路',
    lines: [
      '读取已发布的策略（四维权重、四级预期 Token、冷启动延迟、最大候选数）。',
      '按开关做结构化 Prompt 改写，把最后一条用户消息整理为五段式（仅用于发给模型与成本预估）。',
      '基于改写前的原始问题做复杂度分析（长 Prompt、代码、多步骤、JSON、工具调用各 1 分）并计算 8 维评分与置信度，避免五段式模板词污染判定。',
      '硬过滤：能力缺失、上下文超限、Provider 不健康、预算不足、隐私禁止云端。',
      '软评分：质量、成本、延迟、可靠性加权求和；质量历史样本足够时覆盖静态分。',
      '复杂任务或复杂代码触发事前升云，云候选整体前移；输出 Top-N 逐个尝试，失败自动 failover。',
      '单个 Provider 的 429 / 超时 / 5xx 先做出站退避重试（尊重 Retry-After），仍失败才切换到下一候选；流式已输出内容后不再切换。'
    ]
  },
  {
    id: 'capability',
    title: '能力标签',
    lines: [
      '标签包括 supports_code / json_output / tools / images / reasoning；任务需要而模型声明中缺失时直接排除。',
      'supports_images 仅供路由过滤：网关当前不转发图片，image_url / image 块会被降级为说明文本，见 API 页「能力边界」。',
      '完全不填表示「未知」，按软通过处理，但可能在实际调用时失败；生产环境建议如实填写。',
      '「模型能力」页展示由标签推导的 14 项结构化能力，是推导结果而非实测。'
    ]
  },
  {
    id: 'complexity',
    title: '复杂度、代码分类与升云',
    lines: [
      '复杂度四级：trivial / simple / medium / complex，分别对应五信号 0 / 1 / 2 / 3+。',
      '始终基于你发送的原始问题判定，不受结构化改写（五段式）注入的「代码块/必须/不得」等模板词影响。',
      '代码任务独立分类：系统级/工程级/分析推理信号命中为 complex，简单函数类为 simple。',
      '简单代码留在本地；complex 等级且评分/置信度达标、且代码不是 simple 时升云。'
    ]
  },
  {
    id: 'prompt',
    title: '结构化 Prompt 改写',
    lines: [
      '由 MOMELFLOW_FEATURE_STRUCTURED_PROMPT_REWRITE 控制，调用本地模型把最后一条用户消息改写为：角色设定 / 任务目标 / 上下文信息 / 约束条件 / 输出格式。',
      '代码块等占位内容会被保护，改写失败自动回退原文，不阻断主请求。',
      '日志中的 modelflow_warnings 会标注是否发生改写。'
    ]
  },
  {
    id: 'quality',
    title: '质量画像回灌',
    lines: [
      '每次真实请求（/v1/chat/completions 与 /v1/messages）成功后质量引擎打分落库，可用 MOMELFLOW_FEATURE_QUALITY_ENGINE=false 关闭；「质量引擎」看明细，「模型质量」看聚合，「质量画像」看分维度，「沙箱作业」看代码测试状态。',
      '画像由 Worker 异步重算；样本达阈值后，平均分覆盖路由策略中的静态 quality_scores。',
      '因此修改静态质量分后可能不会立刻体现在路由结果上。'
    ]
  },
  {
    id: 'alert',
    title: '告警与审计',
    lines: [
      '告警中心按预算/成本/Provider 健康/缓存命中率/路由误判率配置阈值规则，触发后由 Worker 经 Outbox 异步推送 Webhook 并自动重试。',
      '规则新增/编辑/删除需 alert:write；系统级规则（对所有租户生效）仅由 seed/迁移管理，页面不可创建。',
      '审计日志记录所有管理操作事件，可按事件码/分类/时间筛选、做完整性校验并导出 CSV；API Key 永久删除后历史与审计事件仍保留。'
    ]
  },
  {
    id: 'cost',
    title: '成本与预算',
    lines: [
      '链路：价格 + 预期 Token → 预估成本 → 预算预留 → 调用 → 写账本 → 结算或释放。',
      '未传 max_tokens 时预估输出按 512 计，可能让单次预估偏高触发 402；显式传值更准确。',
      'token_precision 标明 Token 来源：PRECISE_PROVIDER（上游真实 usage）/ ESTIMATED（估算）；PRECISE_TOKENIZER 是设计枚举，当前版本不产出。'
    ]
  }
]

const fieldSections = [
  {
    name: 'provider',
    title: 'Provider 管理',
    rows: [
      { field: '名称 / 类型', format: '文本 / 协议枚举', hint: '按协议选 openai / deepseek / openai_compatible / ollama / anthropic_payg（官方 Messages 协议）；订阅套餐可选火山 Agent/Coding Plan 或阿里云百炼 Token Plan；按量可用 volc_payg / siliconflow_payg / gemini_payg / xai_payg / openrouter_payg / xiaomi_mimo_payg，其余长尾走 openai_compatible' },
      { field: 'Base URL', format: '完整端点 URL', hint: 'Ollama 填 http://localhost:11434；火山按量填 .../api/v3；火山 Plan 自动带出 /api/plan/v3 或 /api/coding/v3；百炼 Token Plan 自动带出 token-plan.../compatible-mode/v1' },
      { field: 'API Key', format: '明文输入，加密入库', hint: '仅非 ollama 必填；火山/百炼/GLM 套餐用各自专属 Key，不能与同平台按量 Key 混用；编辑留空表示不修改' },
      { field: 'enabled', format: '开关', hint: '停用后该 Provider 下模型不参与路由' }
    ],
    tip: '订阅套餐需先开通；火山 Plan 模型名可用 ark-code-latest 或套餐支持模型。百炼 Token Plan 模型 ID 必须在个人版/团队版支持列表内，且个人版禁止生产自动化/批量/后台调用；连接测试失败先看 launcher.log 是否出现 failed to decrypt provider credential。'
  },
  {
    name: 'model',
    title: '模型管理',
    rows: [
      { field: 'Provider / 外部模型 ID', format: '下拉 / 服务商模型名', hint: '创建后不可修改。本地以 Ollama 实际可拉取为准，当前为 qwen3.5:9b' },
      { field: '上下文窗口', format: '512 ~ 4000000', hint: '按服务商文档填写；超限候选会被硬过滤' },
      { field: '能力标签', format: 'supports_code / json_output / tools / images / reasoning', hint: '路由硬过滤依据；不填表示未知并软通过；images 仅过滤，网关不转发图片' },
      { field: 'model_type', format: 'chat / embedding / image', hint: 'AUTO 路由只消费 chat 类型' },
      { field: '价格版本', format: '每 1K / 每 1M Token 切换录入', hint: '内部按每 1K 存储，选择每 1M 后直接填官网报价自动换算；本地模型统一为 0' },
      { field: '缓存命中价', format: '可选，0 表示缓存免费', hint: '不开启则缓存 Token 按输入价计费；上游回报 cached_tokens 时按此价计入 input_cost' }
    ],
    tip: '被账本或决策引用的模型删除时自动归档，勾选「显示已归档」可恢复。价格每次新增生成不可变版本，不影响历史账本；只换算数量级，不做币种换算。'
  },
  {
    name: 'strategy',
    title: '路由策略',
    rows: [
      { field: 'quality / cost / latency / reliability', format: '0 ~ 1，默认 0.4/0.3/0.2/0.1', hint: '四项之和必须精确为 1；任务评分会临时微调权重' },
      { field: 'trivial / simple / medium / complex Token', format: '整数，默认 80/200/500/1500', hint: '预估输出 Token，影响成本分与预算拦截' },
      { field: '冷启动延迟 ms', format: '整数，默认 2000', hint: '无调用历史时的延迟估计' },
      { field: '最大候选数', format: '1 ~ 10，默认 3', hint: 'AUTO 保留的候选数，失败按序 failover' },
      { field: '版本 / 状态', format: 'draft / published / archived', hint: '保存生成草稿，必须发布才生效；历史版本可发布回滚' }
    ],
    tip: '静态 quality_scores 会被达阈值的质量画像平均分覆盖，且策略缓存 60 秒。'
  },
  {
    name: 'privacy',
    title: '路由隐私',
    rows: [
      { field: 'allow_cloud', format: '开关，默认 true', hint: '关闭后，被标记为敏感的请求硬过滤全部云候选' },
      { field: '生效条件', format: '特性开关', hint: '还需 MOMELFLOW_FEATURE_PRIVACY_ENFORCED=true 且请求标记敏感' }
    ]
  },
  {
    name: 'decisions',
    title: '路由决策',
    rows: [
      { field: 'complexity / final_score', format: '四级 / 数值', hint: '五信号等级与四维加权总分；点决策 ID 进详情' },
      { field: 'candidates', format: 'JSON 数组', hint: '每个候选的排除原因、分项得分、预估成本与延迟' },
      { field: 'decision_reason', format: '文本', hint: '复杂度信号、8 维评分、置信度、代码分类与升云说明' },
      { field: 'prompt_summary', format: '约 200 字', hint: '只存摘要，不保存完整 Prompt' }
    ],
    tip: '本地总分更高却没被选中，通常是复杂任务升云把云候选整体前移。'
  },
  {
    name: 'prompt',
    title: 'Prompt 优化规则',
    rows: [
      { field: '内置规则', format: '空白压缩 / 去重 / System 裁剪 / 历史压缩', hint: '全选或不选都表示全开；取消勾选即禁用' },
      { field: '保护词 / 白名单 / 黑名单', format: '字符串数组', hint: '命中保护词绝不改写；白名单行不删；黑名单行优先删' },
      { field: 'min_size_ratio', format: '0.2 ~ 1，默认 0.6', hint: '压缩后低于该比例会回滚' },
      { field: 'intelligent_optimize', format: '开关，默认 false', hint: '调用模型改写，额外计费；失败回退规则结果' },
      { field: 'intelligent_trigger_tokens', format: '整数，默认 500', hint: '超过该 Token 数才触发智能优化' }
    ],
    tip: '配置按租户隔离，保存立即生效，无需重启。'
  },
  {
    name: 'playground',
    title: '优化演练与记录',
    rows: [
      { field: '长文本 / 目标模型', format: '多行文本 / 下拉', hint: '模型用于适配 Token 窗口与价格来源' },
      { field: 'Token 与净收益', format: '原始/优化/节省 + 净收益', hint: 'price_source=unpriced 时净收益仅供参考' },
      { field: '变更明细', format: '规则 ID + 前后字符数', hint: 'validation.passed=false 时给出回滚原因' },
      { field: '优化记录', format: '最近 100 条', hint: '演练也会落库，可按 request_id 追溯' }
    ]
  },
  {
    name: 'quality',
    title: '质量与沙箱',
    rows: [
      { field: 'score / passed', format: '数值 / 布尔', hint: '单条输出的质量得分与通过状态' },
      { field: 'failure_category', format: '枚举', hint: 'PARTIAL_OK/UNKNOWN 为警告；SEMANTIC_POOR 等为失败' },
      { field: 'upgrade_decision', format: 'CONTINUE / UPGRADE_NEEDED / ACCEPT_WITH_WARNING', hint: '是否触发事后质量升级' },
      { field: 'samples / pass_rate', format: '整数 / 百分比', hint: '模型质量页按近 30 天聚合' },
      { field: '沙箱 status / attempts', format: '枚举 / 整数', hint: 'succeeded/completed 成功，failed/dead 失败；源码不展示' }
    ],
    tip: '画像重算与沙箱执行都是 Worker 异步任务；只有 api 进程运行时会一直等待。'
  },
  {
    name: 'cost',
    title: 'Usage、成本与预算',
    rows: [
      { field: 'token_precision', format: 'PRECISE_PROVIDER / ESTIMATED', hint: 'Token 数据来源，估算值可能导致成本偏差；PRECISE_TOKENIZER 为设计枚举，当前不产出' },
      { field: 'cached_tokens', format: '整数，为 input_tokens 的子集', hint: '上游回报的缓存命中 Token，按模型缓存价计入 input_cost，不重复计入 total_tokens' },
      { field: '成本分摊', format: '按 Provider / 模型', hint: '前端取最近 500 条账本聚合，超出部分不计入这两张表' },
      { field: 'monthly_limit', format: 'USD，大于 0', hint: '预算页唯一可编辑字段' },
      { field: 'available / reserved_amount', format: 'USD', hint: '可用 = 剩余额度 − 在途预留；判断余额以这两项为准' },
      { field: 'current_balance', format: 'USD', hint: '后端语义为剩余可用额度，页面第四张卡标注为「已结算支出」，以 available 判断更可靠' }
    ],
    tip: '402 基于预估成本拦截：est = input×input_price/1000 + est_output×output_price/1000，未传 max_tokens 时 est_output=512。'
  },
  {
    name: 'alert',
    title: '告警中心',
    rows: [
      { field: 'metric / 阈值', format: '指标枚举 / 数值', hint: '预算、成本突增、Provider 健康、缓存命中率、路由误判率五类指标；比较方式可选大于/小于' },
      { field: 'Webhook URL', format: '完整 URL', hint: '触发后由 Worker 经 Outbox 异步投递并重试；投递失败查 Worker 日志' },
      { field: 'enabled', format: '开关', hint: '停用规则不再评估；增删改需 alert:write' },
      { field: '事件状态', format: '列表只读', hint: '已触发告警与通知投递结果；系统级规则仅由 seed/迁移管理，页面不可创建' }
    ],
    tip: '可 POST /api/v1/alerts/evaluate 手动跑一轮规则（有通知副作用，需 alert:write）；普通用户仅限本租户规则，跨租户被拒 403。'
  },
  {
    name: 'users',
    title: '用户、角色与 API Key',

    rows: [
      { field: 'email / full_name', format: '邮箱 / 文本', hint: '邮箱全系统唯一；编辑用户时只能改姓名' },
      { field: 'role_id', format: 'UUID 下拉', hint: '改角色立即使旧会话失效' },
      { field: 'password', format: '至少 8 字符', hint: '重置密码使全部 JWT 失效；最后一个管理员受保护' },
      { field: 'permissions', format: '权限字符串数组', hint: '在角色弹窗中从权限目录勾选；内置角色不可编辑删除' },
      { field: 'API Key status', format: 'active / disabled / revoked', hint: 'revoked 终态，可永久删除；删除后历史请求日志保留' }
    ]
  },
  {
    name: 'audit',
    title: '审计与系统设置',
    rows: [
      { field: 'event_code / category', format: '事件码 + 12 类', hint: '可按事件码、分类、严重度、结果、关键字与时间筛选' },
      { field: 'integrity_valid', format: '布尔', hint: '详情弹窗展示完整性校验结果' },
      { field: 'CSV 导出', format: '按钮', hint: '最多 2000 行' },
      { field: 'features', format: '10 个开关', hint: 'prompt_optimization / structured_prompt_rewrite / intelligent_optimizer / quality_engine / code_sandbox / auto_budget / stream_upgrade / judge_enabled / privacy_enforced / complexity_cloud' },
      { field: 'health / ready', format: '状态 / 检查列表', hint: '进程健康与依赖就绪检查，只读' }
    ]
  }
]

const filteredFields = computed(() => {
  const q = fieldQuery.value.trim().toLowerCase()
  if (!q) return fieldSections
  return fieldSections
    .map((s) => ({ ...s, rows: s.rows.filter((r) => `${r.field} ${r.format} ${r.hint}`.toLowerCase().includes(q)) }))
    .filter((s) => s.rows.length > 0)
})

const dictSections = [
  {
    name: 'status',
    title: '关键状态',
    rows: [
      { value: 'active / disabled / revoked', meaning: 'API Key：可用 / 暂停（可恢复，仍占配额）/ 已吊销（终态，可永久删除）' },
      { value: 'enabled=false', meaning: 'Provider 或模型停用，不进入路由候选池' },
      { value: 'deleted_at 非空', meaning: '模型已归档，保留历史引用但不再调用，可在模型管理恢复' },
      { value: 'draft / published / archived', meaning: '路由策略版本：草稿 / 已发布（生效）/ 归档' }
    ]
  },
  {
    name: 'complexity',
    title: '复杂度与路由',
    rows: [
      { value: 'trivial / simple / medium / complex', meaning: '五信号 0 / 1 / 2 / 3+ 分，依次对应四级复杂度' },
      { value: 'code_task=simple / complex', meaning: '简单代码留本地；复杂代码主动升云' },
      { value: 'capability_missing:*', meaning: '模型声明了标签但缺少任务必需能力，被硬过滤' },
      { value: 'filtered_by=privacy', meaning: '敏感请求在禁止云端时被过滤掉云候选' }
    ]
  },
  {
    name: 'quality',
    title: '质量与沙箱',
    rows: [
      { value: 'pass / PARTIAL_OK / UNKNOWN', meaning: '通过 / 部分通过 / 无法判定（按警告展示）' },
      { value: 'SEMANTIC_POOR / STRUCTURE_ERROR', meaning: '语义质量差 / 结构错误' },
      { value: 'CODE_TEST_FAILED', meaning: '代码测试未通过，可结合沙箱作业查看' },
      { value: 'succeeded / completed / failed / dead', meaning: '沙箱成功 / 成功 / 失败 / 重试耗尽' }
    ]
  },
  {
    name: 'token',
    title: 'Token 精度与 HTTP 状态码',
    rows: [
      { value: 'PRECISE_PROVIDER / ESTIMATED', meaning: '服务商精确值 / 估算值（PRECISE_TOKENIZER 为设计枚举，当前不产出）' },
      { value: '400 / 401 / 402', meaning: '参数错误 / 认证失败 / 预算不足' },
      { value: '403 / 404 / 503', meaning: '权限不足或隐私禁止 / 资源不存在 / 无可用候选' }
    ]
  }
]
</script>

<style scoped>
.mini-card :deep(.el-card__body) {
  padding: 14px 16px;
}

.mini-label {
  font-size: 12px;
  color: #909399;
}

.mini-value {
  margin: 4px 0 2px;
  font-size: 15px;
  font-weight: 600;
  color: #1f2d3d;
  word-break: break-all;
}

.start-tabs {
  margin-top: 12px;
}

.map-card :deep(.el-card__header) {
  padding: 12px 16px;
}

.map-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 600;
  color: #1f2d3d;
}

.map-card-head .el-tag {
  margin-left: auto;
}

.page-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.page-list li {
  padding: 7px 0;
  border-bottom: 1px dashed #ebeef5;
}

.page-list li:last-child {
  border-bottom: none;
}

.page-title {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
}

.page-title a {
  color: #1d65b8;
  text-decoration: none;
  font-weight: 600;
}

.page-title a:hover {
  text-decoration: underline;
}

.field-title {
  font-size: 13px;
  font-weight: 600;
}

.field-count {
  margin-left: 8px;
}

.empty-fields {
  padding: 24px;
  text-align: center;
  color: #909399;
  font-size: 13px;
}

.dict-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 8px 20px;
}

.dict-row {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  font-size: 12px;
  line-height: 1.6;
  color: #606266;
}

.dict-key {
  flex: 0 0 auto;
  max-width: 46%;
  color: #1d65b8;
  font-family: 'JetBrains Mono', Consolas, Monaco, monospace;
  font-size: 11px;
  background: #eaf3ff;
  border-radius: 4px;
  padding: 1px 6px;
}

@media (max-width: 900px) {
  .dict-grid {
    grid-template-columns: 1fr;
  }
}
</style>
