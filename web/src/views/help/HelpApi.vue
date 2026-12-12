<template>
  <HelpShell
    title="API 调用指南"
    subtitle="数据面 OpenAI 兼容接口 + 控制面管理接口，含认证、参数、错误码与可复制示例"
    icon="connection"
    :sections="sections"
  >
    <section id="auth">
      <h3>认证与通用约定</h3>
      <el-alert type="info" :closable="false" show-icon class="help-tip">
        <strong>两类接口，凭据不可混用</strong>：数据面 /v1/* 用 API Key（OpenAI 兼容）；控制面 /api/v1/* 用 JWT（管理后台自身也用它）。
      </el-alert>

      <div class="help-grid cols-2 auth-cards">
        <el-card shadow="never">
          <template #header><span class="card-head"><el-icon><Key /></el-icon> 数据面 · API Key</span></template>
          <p class="help-muted">在「系统管理 → API Key」创建，明文只显示一次，库中只存 SHA-256。权限实时继承 owner 用户角色。</p>
          <HelpCode lang="bash">curl http://&lt;host&gt;/v1/chat/completions \
  -H "Authorization: Bearer mf_你的APIKey" \
  -H "Content-Type: application/json" \
  -d '{"model":"auto","messages":[{"role":"user","content":"hi"}]}'</HelpCode>
        </el-card>
        <el-card shadow="never">
          <template #header><span class="card-head"><el-icon><User /></el-icon> 控制面 · JWT</span></template>
          <p class="help-muted">登录获取 access_token（24h），refresh_token 写入 HttpOnly Cookie。前端已自动续期，无需手动处理。</p>
          <HelpCode lang="bash"># 登录
curl -c cookies.txt -X POST http://&lt;host&gt;/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@modelflow.local","password":"admin123"}'

# 带 JWT 请求
curl http://&lt;host&gt;/api/v1/users \
  -H "Authorization: Bearer &lt;access_token&gt;"

# 续期（Cookie 自动带上）
curl -b cookies.txt -c cookies.txt -X POST http://&lt;host&gt;/api/v1/auth/refresh</HelpCode>
        </el-card>
      </div>

      <h4>响应格式与分页</h4>
      <ul class="compact-list">
        <li>管理接口返回 <span class="help-mono">{"code":"OK","data":...}</span>；失败时 code 为错误码并带 message。OpenAI 兼容接口直接返回 OpenAI 风格 JSON。</li>
        <li>列表接口普遍支持 <span class="help-mono">limit</span> / <span class="help-mono">offset</span>，结果为 <span class="help-mono">items</span> + <span class="help-mono">total</span>。</li>
        <li>平台管理员可用 <span class="help-mono">?tenant_id=</span> 跨租户查询；普通用户传其他租户 ID 会被拒绝。</li>
        <li><span class="help-mono">/health</span> 与 <span class="help-mono">/ready</span> 是裸端点，无需认证。</li>
      </ul>
    </section>

    <section id="openai">
      <h3>OpenAI 兼容接口</h3>
      <div class="endpoint-head">
        <el-tag type="primary" effect="dark" size="small">POST</el-tag>
        <span class="help-mono">/v1/chat/completions</span>
      </div>
      <el-table :data="chatParams" border stripe size="small">
        <el-table-column prop="field" label="参数" width="180" />
        <el-table-column prop="required" label="必填" width="60" align="center" />
        <el-table-column prop="desc" label="说明" min-width="430" />
      </el-table>

      <el-tabs v-model="exampleTab" class="example-tabs">
        <el-tab-pane name="request">
          <template #label>请求体</template>
          <HelpCode lang="json">{
  "model": "auto",
  "messages": [{"role": "user", "content": "用 Go 写一个令牌桶限流器"}],
  "max_tokens": 200,
  "temperature": 0.7,
  "stream": false,
  "stream_options": {"include_usage": true},
  "response_format": {"type": "json_object"},
  "metadata": {
    "modelflow_quality": {"required_keywords": ["令牌桶"], "code_language": "go"},
    "sandbox": false
  }
}</HelpCode>
        </el-tab-pane>
        <el-tab-pane name="response">
          <template #label>响应</template>
          <HelpCode lang="json">{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "model": "qwen3.5:9b",
  "choices": [{"index": 0, "message": {"role": "assistant", "content": "..."}, "finish_reason": "stop"}],
  "usage": {"prompt_tokens": 120, "completion_tokens": 350, "total_tokens": 470},
  "modelflow_warnings": ["routed to qwen3.5:9b (complex, attempt 1)"]
}</HelpCode>
        </el-tab-pane>
      </el-tabs>
      <p><span class="help-mono">modelflow_warnings</span> 记录路由、Prompt 改写、质量评估与升级信息，是排查一次请求的重要依据。</p>
      <p>流式时请求加 <span class="help-mono">"stream_options":{"include_usage":true}</span>，网关会在 <span class="help-mono">data: [DONE]</span> 之前追加一个 <span class="help-mono">"choices":[]</span> 的 usage 帧，含输入/输出/总 Token（与账本同口径，上游不报用量时按估算填充）。Anthropic 端点 <span class="help-mono">POST /v1/messages</span> 的 <span class="help-mono">message_delta.usage</span> 始终带真实计数，无需此参数。</p>
      <el-alert type="info" :closable="false" show-icon class="help-tip">
        <strong>缓存、重试、并发、路由学习与可观测</strong>
        <p><b>响应缓存</b>：默认关闭。开启后相同请求（归一化 prompt + 模型 + 采样参数）直接回放，按租户隔离，命中<b>不写账本、不扣预算</b>；工具调用不缓存。单次跳过可加 <span class="help-mono">"metadata":{"modelflow_cache":false}</span>。</p>
        <p><b>出站重试</b>：429 / 超时 / 5xx 按指数退避 + full jitter 重试（默认额外 2 次），尊重 <span class="help-mono">Retry-After</span>；401 / 404 / 402 不重试，直接走 AUTO 故障转移或返回错误。流式仅在握手阶段重试，不会重复已输出内容。</p>
        <p><b>并发闸门</b>：配置上限后，超出并发数的请求排队等待，超时返回 503 + <span class="help-mono">Retry-After</span>，错误体兼容 OpenAI / Anthropic 格式；<span class="help-mono">/health</span> 等运维端点不受限。</p>
        <p><b>请求体上限</b>：<span class="help-mono">MOMELFLOW_SERVER_MAX_REQUEST_BODY</span>（默认 10485760 字节即 10MB）对 <span class="help-mono">/v1/**</span> 与 <span class="help-mono">/api/v1/**</span> 全部生效，超限返回 413（兼容 OpenAI / Anthropic 错误体）。合法的大 prompt 超限请调高该配置。</p>
        <p><b>登录爆破防护</b>：登录按账号累计失败，连续 5 次错误后临时锁定并返回 429 + <span class="help-mono">Retry-After</span>，锁定时长指数递增（最长 30 分钟），该账号登录成功后清零；文案不区分「账号不存在」与「口令错误」。</p>
        <p><b>凭据作用域</b>：<span class="help-mono">mf_</span> 前缀 API Key 仅可用于数据面 <span class="help-mono">/v1/**</span>，调用管理接口 <span class="help-mono">/api/v1/**</span> 一律 403（即使继承 owner 全权限）；生产环境启用 <span class="help-mono">/metrics</span> 必须配置 <span class="help-mono">MOMELFLOW_METRICS_TOKEN</span>。</p>
        <p><b>路由在线学习</b>：默认关闭。开启后 AUTO 用 UCB 探索-利用，静态质量分作冷启动先验，样本达标才按「质量+成本+延迟」调权；探索加分有上限，<span class="help-mono">locked_models</span> 可锁定关键模型直通。决策详情的 <span class="help-mono">bandit_mode</span>（explore/exploit/locked）可解释、可回滚。</p>
        <p><b>误判反馈</b>：决策日志结构化记录任务评分、置信度与复杂度信号；切换模型或重提请求可上报纠正，按时间/租户/复杂度查询误判率（仅「切换模型/重提请求」计入）。</p>
        <p><b>链路追踪</b>：<span class="help-mono">MOMELFLOW_OTEL_ENABLED=true</span> 后按 <span class="help-mono">MOMELFLOW_OTEL_ENDPOINT</span> 上报 OTLP/HTTP 到 Tempo（默认 <span class="help-mono">http://localhost:4318/v1/traces</span>，可覆盖）。一次请求可在追踪系统看到 HTTP → chat → provider → quality 调用链（<span class="help-mono">quality.evaluate</span> 含 <span class="help-mono">quality.engine</span> / <span class="help-mono">quality.judge</span> 子 span；Worker 与 PostgreSQL 暂不插桩）；支持 W3C <span class="help-mono">traceparent</span> 透传，采样率可配，关闭时零开销。</p>
        <p><b>告警中心</b>：<span class="help-mono">MOMELFLOW_ALERT_ENABLED=true</span> 后按规则监控预算阈值、成本突增、Provider 健康、缓存命中率与路由误判率；「成本与预算 → 告警中心」配置阈值与 Webhook，通知经 Outbox 由 Worker 异步投递并自动重试。</p>
      </el-alert>

      <h4>GET /v1/models</h4>
      <p>返回当前租户已启用的真实模型（独立网关或单测无注册表时才用演示数据兜底）。<span class="help-mono">id</span> 可直接作为 <span class="help-mono">model</span> 使用；<span class="help-mono">modelflow_*</span> 为扩展字段，标准 SDK 会忽略。该接口需要认证。</p>
      <HelpCode lang="json">{
  "object": "list",
  "data": [{
    "id": "qwen3.5:9b", "object": "model", "created": 1794652200, "owned_by": "modelflow",
    "name": "Qwen 3.5 (9B)", "context_window": 262144, "capabilities": ["chat"],
    "modelflow_model_id": "6f4dc096-7d1d-4d59-b1c5-8b4e339e27ba", "modelflow_provider": "Ollama Local"
  }]
}</HelpCode>
    </section>

    <section id="admin">
      <h3>管理接口清单</h3>
      <p>路径均相对 <span class="help-mono">/api/v1</span>，需要 JWT 与对应权限。输入关键字可筛选。</p>
      <p class="help-muted">权限按方法与路径判定：读端点要求 <span class="help-mono">*:read</span>，新增/编辑/删除/发布要求 <span class="help-mono">*:write</span>（删除 Provider/模型另需 <span class="help-mono">*:delete</span>）。无写权限时管理页会隐藏写按钮，直接调用返回 403。少数纯计算端点用 POST 但只需读权限：<span class="help-mono">POST /prompts/validate</span>、<span class="help-mono">POST /prompts/templates/{id}/render</span>（不落库）；<span class="help-mono">optimize</span>、<span class="help-mono">context/compress</span>、<span class="help-mono">alerts/evaluate</span> 有落库/通知副作用，仍需写权限。</p>
      <p class="help-muted">租户隔离在服务端强制：普通用户传其他租户 ID（query 或 body）返回 403，仅持 <span class="help-mono">tenant:switch</span> 的平台管理员可跨租户；按 ID 查看沙箱作业不属于当前租户时返回 404。系统级告警规则仅由 seed/迁移管理，无 API 创建入口。</p>
      <el-alert class="help-tip" type="info" :closable="false" show-icon>
        <template #title>Provider 类型</template>
        <span class="help-mono">provider_type</span> 支持 <span class="help-mono">ollama</span> / <span class="help-mono">openai</span> / <span class="help-mono">deepseek</span> / <span class="help-mono">openai_compatible</span> / <span class="help-mono">volc_agent_plan</span> / <span class="help-mono">volc_coding_plan</span> / <span class="help-mono">aliyun_token_plan</span> / <span class="help-mono">aliyun_coding_plan</span> / <span class="help-mono">aliyun_payg</span> / <span class="help-mono">glm_payg</span> / <span class="help-mono">glm_coding_plan</span> / <span class="help-mono">kimi_payg</span> / <span class="help-mono">kimi_coding_plan</span> / <span class="help-mono">minimax_payg</span> / <span class="help-mono">minimax_m_plan</span> / <span class="help-mono">baidu_payg</span> / <span class="help-mono">baidu_token_plan</span> / <span class="help-mono">hunyuan_payg</span> / <span class="help-mono">hunyuan_token_plan</span> / <span class="help-mono">anthropic_payg</span> / <span class="help-mono">volc_payg</span> / <span class="help-mono">siliconflow_payg</span> / <span class="help-mono">gemini_payg</span> / <span class="help-mono">xai_payg</span> / <span class="help-mono">openrouter_payg</span> / <span class="help-mono">xiaomi_mimo_payg</span>。订阅套餐与按量付费类型留空 <span class="help-mono">base_url</span> 会自动补齐官方端点，但同平台各计费模式的 API Key 与端点互不通用（MiniMax 按量与 M Plan 主机相同但 Key 计费身份不同；腾讯通用 / Hy Token Plan 共用 <span class="help-mono">sk-tp-</span> Key）。Anthropic 客户端可接网关 <span class="help-mono">POST /v1/messages</span>；出站默认由所选 Provider 以 OpenAI 兼容协议调用，若配置 <span class="help-mono">anthropic_payg</span> 则直连 Anthropic 官方原生 Messages 协议（<span class="help-mono">x-api-key</span> + <span class="help-mono">anthropic-version</span>）。订阅 Key 的使用范围受厂商条款限制。
      </el-alert>
      <el-alert class="help-tip" type="info" :closable="false" show-icon>
        <template #title>模型价格录入</template>
        <span class="help-mono">POST /models/{id}/prices</span> 内部按每 1K Token 存储，但可直接提交 <span class="help-mono">price_unit:"1m"</span> + <span class="help-mono">input_price_per_1k/output_price_per_1k</span>（数值按每 1M 报价解释，自动 ÷1000），或用 <span class="help-mono">input_price_per_1m/output_price_per_1m</span> 字段。另可提交 <span class="help-mono">cached_price_per_1k/per_1m</span> 设置缓存命中价：省略表示按输入价计费，显式 0 表示缓存免费。只做数量级换算，不做币种换算。
      </el-alert>
      <el-input v-model="apiQuery" placeholder="搜索路径或说明，如 api-keys / 决策 / 预算…" clearable :prefix-icon="Search" style="margin-bottom: 12px" />
      <el-collapse v-model="activeApis">
        <el-collapse-item v-for="g in filteredGroups" :key="g.name" :name="g.name">
          <template #title>
            <span class="group-title">{{ g.title }}</span>
            <el-tag size="small" type="info" effect="plain" class="group-count">{{ g.rows.length }}</el-tag>
          </template>
          <el-table :data="g.rows" border stripe size="small">
            <el-table-column prop="method" label="方法" width="80">
              <template #default="{ row }">
                <el-tag :type="methodType(row.method)" size="small" effect="plain">{{ row.method }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="path" label="路径" width="290" />
            <el-table-column prop="desc" label="说明" min-width="320" />
          </el-table>
        </el-collapse-item>
      </el-collapse>
      <div v-if="!filteredGroups.length" class="empty-groups">没有匹配的接口</div>
    </section>

    <section id="errors">
      <h3>错误码与处理</h3>
      <el-table :data="errorRows" border stripe size="small">
        <el-table-column prop="code" label="HTTP / code" width="150" />
        <el-table-column prop="scene" label="典型场景" min-width="270" />
        <el-table-column prop="action" label="处理建议" min-width="330" />
      </el-table>
      <el-alert class="help-tip" type="info" :closable="false" show-icon>
        排查顺序：响应 code 与 message → <span class="help-mono">modelflow_warnings</span> → 「路由决策」详情的候选排除原因。凭据问题看 launcher.log，路由问题看 decision_reason。
      </el-alert>
    </section>

    <section id="examples">
      <h3>完整示例</h3>
      <el-tabs v-model="scriptTab">
        <el-tab-pane name="curl">
          <template #label><el-icon><Connection /></el-icon> curl</template>
          <p>查看最近决策与某次决策的候选得分：</p>
          <HelpCode lang="bash">curl -s http://localhost:8080/api/v1/routing/decisions?limit=10 \
  -H "Authorization: Bearer &lt;JWT&gt;"

curl -s http://localhost:8080/api/v1/routing/decisions/&lt;decision_id&gt; \
  -H "Authorization: Bearer &lt;JWT&gt;"</HelpCode>
          <p>创建订阅套餐 Provider（<span class="help-mono">base_url</span> 留空用官方默认端点）：</p>
          <HelpCode lang="bash">curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"火山 Agent Plan","provider_type":"volc_agent_plan","api_key":"&lt;套餐专属Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"百炼 Token Plan","provider_type":"aliyun_token_plan","api_key":"sk-sp-xxxxxx","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"百炼 Coding Plan","provider_type":"aliyun_coding_plan","api_key":"&lt;Coding Plan 专属Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"百炼按量付费","provider_type":"aliyun_payg","api_key":"sk-xxxxxx","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"百度千帆 Token Plan","provider_type":"baidu_token_plan","api_key":"&lt;订阅专属Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"腾讯混元 Token Plan","provider_type":"hunyuan_token_plan","api_key":"sk-tp-xxxxxx","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Anthropic 官方 API","provider_type":"anthropic_payg","api_key":"sk-ant-xxxxxx","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"火山方舟按量付费","provider_type":"volc_payg","api_key":"&lt;方舟按量Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"硅基流动按量付费","provider_type":"siliconflow_payg","api_key":"sk-xxxxxx","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Google Gemini 按量付费","provider_type":"gemini_payg","api_key":"&lt;Google AI Studio Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"xAI Grok 按量付费","provider_type":"xai_payg","api_key":"&lt;xAI Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"OpenRouter 按量付费","provider_type":"openrouter_payg","api_key":"&lt;OpenRouter Key&gt;","enabled":true}'

curl -X POST http://localhost:8080/api/v1/providers \
  -H "Authorization: Bearer &lt;JWT&gt;" \
  -H 'Content-Type: application/json' \
  -d '{"name":"小米 MiMo 按量付费","provider_type":"xiaomi_mimo_payg","api_key":"sk-xxxxxx","enabled":true}'</HelpCode>
        </el-tab-pane>
        <el-tab-pane name="ps">
          <template #label><el-icon><Monitor /></el-icon> PowerShell</template>
          <HelpCode lang="powershell">$LOGIN = curl -s -X POST http://localhost:8080/api/v1/auth/login `
  -H 'Content-Type: application/json' `
  -d '{"email":"admin@modelflow.local","password":"admin123"}'
$JWT = ($LOGIN | ConvertFrom-Json).data.access_token
curl -s http://localhost:8080/api/v1/api-keys -H @{ Authorization = "Bearer $JWT" } | ConvertFrom-Json</HelpCode>
        </el-tab-pane>
        <el-tab-pane name="python">
          <template #label><el-icon><MagicStick /></el-icon> Python</template>
          <HelpCode lang="python">import json, urllib.request

req = urllib.request.Request(
    "http://localhost:8080/v1/chat/completions",
    data=json.dumps({
        "model": "auto",
        "messages": [{"role": "user", "content": "解释令牌桶与滑动窗口的区别"}],
        "max_tokens": 300
    }).encode(),
    headers={"Authorization": "Bearer mf_你的APIKey",
             "Content-Type": "application/json"})
with urllib.request.urlopen(req) as resp:
    print(json.loads(resp.read())["modelflow_warnings"])</HelpCode>
        </el-tab-pane>
      </el-tabs>
      <p class="help-muted">更多针对具体故障的验证脚本见「常见问题」。</p>
    </section>
  </HelpShell>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Search, Key, User, Connection, Monitor, MagicStick } from '@element-plus/icons-vue'
import HelpShell from './HelpShell.vue'
import HelpCode from './HelpCode.vue'

const sections = [
  { id: 'auth', title: '认证与通用约定', icon: 'user', keywords: 'jwt api key 登录 分页 包络' },
  { id: 'openai', title: 'OpenAI 兼容接口', icon: 'connection', keywords: 'chat completions models 参数 流式' },
  { id: 'admin', title: '管理接口清单', icon: 'setting', keywords: '端点 provider 模型 路由 prompt 模板 告警 alert 质量 预算 审计' },
  { id: 'errors', title: '错误码与处理', icon: 'warning', keywords: '400 401 402 403 503 model_not_found' },
  { id: 'examples', title: '完整示例', icon: 'doc', keywords: 'curl powershell python 脚本' }
]

const exampleTab = ref('request')
const scriptTab = ref('curl')
const apiQuery = ref('')
const activeApis = ref(['routing'])

const chatParams = [
  { field: 'model', required: '是', desc: 'auto 走智能路由；也可指定注册表中的 external_model_id' },
  { field: 'messages', required: '是', desc: 'OpenAI 风格消息数组，role 为 system/user/assistant；当前不支持图片输入，image_url / image 块会被降级为说明文本' },
  { field: 'max_tokens', required: '否', desc: '最大输出 Token，影响预算预估；不传时预估输出按 512 计' },
  { field: 'temperature', required: '否', desc: '采样温度，默认由请求或模型决定' },
  { field: 'stream', required: '否', desc: '流式返回，按 OpenAI SSE 格式，以 data: [DONE] 结束' },
  { field: 'stream_options', required: '否', desc: '如 {"include_usage":true}；流式末尾追加 choices 为空、含 prompt_tokens/completion_tokens/total_tokens 的 usage 帧（在 [DONE] 之前），数值与账本一致' },
  { field: 'response_format', required: '否', desc: '如 {"type":"json_object"}；要求模型具备 json_output 能力' },
  { field: 'tools / tool_choice', required: '否', desc: '工具调用；要求模型具备 tools 能力' },
  { field: 'metadata.modelflow_quality', required: '否', desc: '质量评估提示：required_keywords、code_language 等' },
  { field: 'metadata.sandbox', required: '否', desc: '设为 false 可跳过该请求的代码沙箱作业' },
  { field: 'metadata.modelflow_cache', required: '否', desc: '设为 false 可单次跳过响应缓存（缓存总开关开启时生效）' }
]

const apiGroups = [
  {
    name: 'auth',
    title: '认证与个人档案',
    rows: [
      { method: 'POST', path: '/auth/login', desc: '登录，返回 access_token；refresh token 写入 HttpOnly Cookie' },
      { method: 'GET', path: '/auth/me', desc: '当前用户、角色、权限与租户' },
      { method: 'POST', path: '/auth/refresh', desc: '用 Cookie（或 body）中的 refresh token 续期' },
      { method: 'POST', path: '/auth/logout', desc: '登出' },
      { method: 'POST', path: '/auth/change-password', desc: '修改本人密码，成功后全部 JWT 失效' }
    ]
  },
  {
    name: 'system',
    title: '系统与健康检查',
    rows: [
      { method: 'GET', path: '/config/public', desc: '公开配置：应用名、版本、特性开关' },
      { method: 'GET', path: '/health', desc: '裸端点，进程健康状态' },
      { method: 'GET', path: '/ready', desc: '裸端点，依赖就绪检查明细' }
    ]
  },
  {
    name: 'providers',
    title: 'Provider 管理',
    rows: [
      { method: 'GET', path: '/providers', desc: '列表，含健康状态与最近检查时间' },
      { method: 'POST', path: '/providers', desc: '新增，API Key 加密入库；provider_type 支持 volc/aliyun/glm/kimi/minimax/baidu/hunyuan 各套餐与按量类型、anthropic_payg（原生 Messages 协议），以及 volc_payg/siliconflow_payg/gemini_payg/xai_payg/openrouter_payg/xiaomi_mimo_payg（OpenAI 兼容），base_url 留空自动用官方默认端点' },
      { method: 'PUT', path: '/providers/{id}', desc: '编辑，API Key 留空表示不修改' },
      { method: 'DELETE', path: '/providers/{id}', desc: '删除' },
      { method: 'POST', path: '/providers/{id}/toggle', desc: '启用 / 停用' },
      { method: 'POST', path: '/providers/{id}/test', desc: '连接测试，返回延迟、错误与可用模型（最多 20 个）' }
    ]
  },
  {
    name: 'models',
    title: '模型管理',
    rows: [
      { method: 'GET', path: '/models', desc: '分页列表，支持 provider_id、name、include_deleted、limit、offset' },
      { method: 'POST', path: '/models', desc: '创建' },
      { method: 'PUT', path: '/models/{id}', desc: '更新展示名、上下文、能力标签、启停等' },
      { method: 'DELETE', path: '/models/{id}', desc: '删除或自动归档' },
      { method: 'POST', path: '/models/{id}/restore', desc: '恢复归档模型' },
      { method: 'POST', path: '/models/batch-delete', desc: '批量删除，返回 {deleted, archived, failed[]}' },
      { method: 'POST', path: '/models/sync', desc: '从 Provider 同步模型清单，默认停用' },
      { method: 'GET', path: '/models/{id}/prices', desc: '价格版本列表' },
      { method: 'POST', path: '/models/{id}/prices', desc: '新增价格版本；支持 price_unit=1m 自动换算，可配置缓存命中价' },
      { method: 'GET', path: '/models/{id}/capabilities', desc: '解析 14 项结构化能力，只读' }
    ]
  },
  {
    name: 'routing',
    title: '智能路由',
    rows: [
      { method: 'GET', path: '/routing/strategies', desc: '策略列表（当前生效的为第一项）' },
      { method: 'PUT', path: '/routing/strategies/{id}', desc: '更新并生成 draft' },
      { method: 'GET', path: '/routing/strategies/{id}/versions', desc: '版本历史与状态' },
      { method: 'POST', path: '/routing/strategies/{id}/publish', desc: '发布草稿或回滚历史版本' },
      { method: 'GET', path: '/routing/decisions', desc: '决策列表，支持 request_id、complexity、model_id、request_record_id、时间范围、分页' },
      { method: 'GET', path: '/routing/decisions/{id}', desc: '决策详情，含候选分项得分、任务评分/置信度/信号明细与 bandit 标记' },
      { method: 'POST', path: '/routing/decisions/{id}/correction', desc: '上报纠正信号：correction_type 取 model_switch/request_retry/prompt_change/manual_review；仅前两者计入误判率' },
      { method: 'GET', path: '/routing/decisions/corrections', desc: '按复杂度分桶返回误判率与汇总（?from=&to=）' },
      { method: 'GET', path: '/routing/privacy', desc: '读取租户云端允许策略' },
      { method: 'PUT', path: '/routing/privacy', desc: '更新 allow_cloud' }
    ]
  },
  {
    name: 'prompts',
    title: 'Prompt 工程',
    rows: [
      { method: 'GET', path: '/prompts/rules', desc: '读取当前租户优化规则' },
      { method: 'PUT', path: '/prompts/rules', desc: '更新规则，带 version 做并发控制' },
      { method: 'POST', path: '/prompts/optimize', desc: '执行优化并落库为运行记录' },
      { method: 'GET', path: '/prompts/optimizations', desc: '优化记录列表' },
      { method: 'GET', path: '/prompts/optimizations/{id}', desc: '优化记录详情' },
      { method: 'POST', path: '/prompts/validate', desc: '校验原文与优化后文本，只读不落库' },
      { method: 'POST', path: '/prompts/context/compress', desc: '上下文压缩，落库为压缩记录' },
      { method: 'GET', path: '/prompts/context/compressions/{id}', desc: '压缩记录详情' },
      { method: 'GET', path: '/prompts/templates', desc: '模板列表（含内置模板）；V1 不提供删除端点，内置模板只读、自定义模板保留版本历史' },
      { method: 'POST', path: '/prompts/templates', desc: '新建自定义模板，需 prompt:write' },
      { method: 'GET', path: '/prompts/templates/{id}', desc: '模板详情与版本历史，内置模板 ID 为 builtin-*' },
      { method: 'PUT', path: '/prompts/templates/{id}', desc: '更新自定义模板，每次生成新版本；内置模板只读' },
      { method: 'POST', path: '/prompts/templates/{id}/render', desc: '按变量渲染模板，只读' }
    ]
  },
  {
    name: 'alerts',
    title: '告警中心',
    rows: [
      { method: 'GET', path: '/alerts/rules', desc: '告警规则列表' },
      { method: 'POST', path: '/alerts/rules', desc: '新建或更新规则，需 alert:write' },
      { method: 'DELETE', path: '/alerts/rules/{id}', desc: '删除规则，需 alert:write' },
      { method: 'GET', path: '/alerts/events', desc: '告警事件列表' },
      { method: 'POST', path: '/alerts/evaluate', desc: '立即触发一次评估，写入事件需 alert:write' }
    ]
  },
  {
    name: 'quality',
    title: '质量与验证',
    rows: [
      { method: 'GET', path: '/quality/results', desc: '质量结果列表，支持模型、请求、是否通过筛选' },
      { method: 'GET', path: '/quality/history', desc: '单模型最近 50 条历史' },
      { method: 'GET', path: '/quality/stats', desc: '按模型聚合的通过率与均分' },
      { method: 'GET', path: '/quality/profiles', desc: '质量画像列表' },
      { method: 'POST', path: '/quality/profiles/refresh', desc: '异步重算画像（Outbox + Worker）' },
      { method: 'PUT', path: '/quality/profiles/weights', desc: '更新维度权重，需 quality:write' }
    ]
  },
  {
    name: 'sandbox',
    title: '代码沙箱',
    rows: [
      { method: 'GET', path: '/sandbox/jobs', desc: '作业列表，可按状态与租户筛选' },
      { method: 'GET', path: '/sandbox/jobs/{id}', desc: '作业详情；源码字段不对外展示' }
    ]
  },
  {
    name: 'cost',
    title: '成本与预算',
    rows: [
      { method: 'GET', path: '/usage', desc: '账本明细，支持时间、模型与分页' },
      { method: 'GET', path: '/costs', desc: '成本汇总' },
      { method: 'GET', path: '/costs/trend', desc: '成本趋势，支持小时/天粒度' },
      { method: 'GET', path: '/budget', desc: '预算账户：限额、余额、预留与状态' },
      { method: 'PUT', path: '/budget', desc: '更新 monthly_limit' }
    ]
  },
  {
    name: 'admin',
    title: '用户、角色与租户',
    rows: [
      { method: 'GET', path: '/users', desc: '用户列表' },
      { method: 'POST', path: '/users', desc: '创建用户' },
      { method: 'PUT', path: '/users/{id}', desc: '更新姓名' },
      { method: 'POST', path: '/users/{id}/role', desc: '分配角色' },
      { method: 'POST', path: '/users/{id}/status', desc: '启用 / 禁用' },
      { method: 'POST', path: '/users/{id}/reset-password', desc: '重置密码' },
      { method: 'DELETE', path: '/users/{id}', desc: '删除用户' },
      { method: 'GET', path: '/roles', desc: '角色列表' },
      { method: 'POST', path: '/roles', desc: '创建角色' },
      { method: 'PUT', path: '/roles/{id}', desc: '更新描述与权限' },
      { method: 'DELETE', path: '/roles/{id}', desc: '删除角色' },
      { method: 'GET', path: '/permissions', desc: '权限目录，用于角色勾选' },
      { method: 'GET', path: '/tenants', desc: '租户列表，需 tenant:switch' },
      { method: 'POST', path: '/tenants', desc: '创建租户' }
    ]
  },
  {
    name: 'apikey',
    title: 'API Key 生命周期',
    rows: [
      { method: 'GET', path: '/api-keys', desc: '列表' },
      { method: 'POST', path: '/api-keys', desc: '创建，返回明文一次' },
      { method: 'POST', path: '/api-keys/{id}/status', desc: '启用 / 禁用' },
      { method: 'DELETE', path: '/api-keys/{id}', desc: '吊销，终态' },
      { method: 'DELETE', path: '/api-keys/{id}/permanent', desc: '永久删除，仅 revoked 可用；历史请求日志保留' }
    ]
  },
  {
    name: 'audit',
    title: '审计日志',
    rows: [
      { method: 'GET', path: '/audit/logs', desc: '事件列表，支持事件码、分类、严重度、结果、关键字与时间筛选' },
      { method: 'GET', path: '/audit/stats', desc: '近 24 小时事件分布' },
      { method: 'GET', path: '/audit/logs/{id}', desc: '详情，含 before_data/after_data 与完整性校验' },
      { method: 'POST', path: '/audit/export', desc: '导出 CSV，最多 2000 行' }
    ]
  }
]

const filteredGroups = computed(() => {
  const q = apiQuery.value.trim().toLowerCase()
  if (!q) return apiGroups
  return apiGroups
    .map((g) => ({ ...g, rows: g.rows.filter((r) => `${r.path} ${r.desc} ${r.method}`.toLowerCase().includes(q)) }))
    .filter((g) => g.rows.length > 0)
})

const errorRows = [
  { code: '400', scene: '权重和不为 1、API Key 配额已满、参数格式错误', action: '检查请求体；配额满时先吊销一把旧 Key；权重四项之和精确为 1' },
  { code: '401', scene: 'JWT 过期、API Key 无效或已吊销、owner 被禁用', action: '重新登录或换用 active 状态的 API Key；确认 owner 仍启用' },
  { code: '402', scene: '预算预估不足', action: '显式传 max_tokens 降低预估，或调高月度限额' },
  { code: '403', scene: '角色权限不足、隐私策略禁止云端', action: '联系管理员分配角色；检查「路由隐私」的 allow_cloud' },
  { code: '404', scene: '决策 ID、模型 ID 或资源不存在', action: '核对 ID；模型被归档时勾选「显示已归档」' },
  { code: '503', scene: '无可用候选、Provider 不可用、路由被禁用', action: '检查 Provider 健康、模型启用状态与能力标签、策略 enabled' },
  { code: 'model_not_found', scene: '上游服务商不认识请求的模型名', action: '核对 external_model_id；AUTO 会自动 failover，直调需修正名称' }
]

function methodType(method: string) {
  if (method === 'GET') return 'info'
  if (method === 'POST') return 'success'
  if (method === 'PUT') return 'warning'
  return 'danger'
}
</script>

<style scoped>
.auth-cards {
  margin-top: 14px;
}

.auth-cards :deep(.el-card__body) {
  padding-top: 6px;
}

.card-head {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: #1f2d3d;
}

.compact-list {
  margin: 6px 0 0;
}

.endpoint-head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 10px;
}

.example-tabs {
  margin-top: 16px;
}

.group-title {
  font-size: 13px;
  font-weight: 600;
}

.group-count {
  margin-left: 8px;
}

.empty-groups {
  padding: 24px;
  text-align: center;
  color: #909399;
  font-size: 13px;
}
</style>
