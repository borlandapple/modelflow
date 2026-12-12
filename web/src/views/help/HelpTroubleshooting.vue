<template>
  <HelpShell
    title="常见问题与排错"
    subtitle="按症状定位问题：先看速查卡片，再看对应章节的定位步骤"
    icon="question"
    :sections="sections"
  >
    <section id="quick">
      <h3>症状速查</h3>
      <div class="symptom-grid">
        <button v-for="s in symptoms" :key="s.target" class="symptom-card" type="button" @click="go(s.target)">
          <el-icon :size="18"><component :is="iconMap[s.icon as keyof typeof iconMap]" /></el-icon>
          <span class="symptom-text">
            <strong>{{ s.title }}</strong>
            <small>{{ s.hint }}</small>
          </span>
          <el-icon class="symptom-arrow"><ArrowRight /></el-icon>
        </button>
      </div>
      <el-alert class="help-tip" type="success" :closable="false" show-icon>
        提交问题前请准备好：请求时间、request_id、model 参数、错误码或 modelflow_warnings、决策详情与相关日志。
      </el-alert>
    </section>

    <section id="credentials">
      <h3>凭据与连接失败</h3>
      <el-collapse v-model="activeCredentials">
        <el-collapse-item title="Provider 反复报 401 / 解密失败" name="volcano">
          <p><strong>现象</strong>：连接测试返回 degraded，错误为 credential unavailable 或 auth failed。</p>
          <p><strong>根因</strong>：<span class="help-mono">MOMELFLOW_CRYPTO_MASTER_KEY</span> 与保存密钥时使用的不一致（换 .env、换机器、重装包都会触发）。</p>
          <ol>
            <li>查 launcher.log 是否有 <span class="help-mono">failed to decrypt provider credential</span>。</li>
            <li>有 → 确认主密钥为 44 字符 Base64（含尾部等号）。</li>
            <li>重新生成写入 .env → 重启服务 → <strong>重新保存一次 Provider API Key</strong>（旧密文用旧主密钥加密，新密钥解不开）。</li>
          </ol>
          <p>若日志明确是 auth failed 而非解密失败，说明凭据已解开，是服务商侧 Key 无效，请到控制台重新复制。</p>
          <HelpCode lang="bash">python -c "import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())"</HelpCode>
        </el-collapse-item>
        <el-collapse-item title="订阅套餐报 401 / 403 或 degraded" name="plan">
          <p><strong>现象</strong>：火山 Agent/Coding Plan、百炼 Token Plan、千帆 Token Plan 或腾讯混元 Token Plan 连接测试返回 401/403、<span class="help-mono">InvalidApiKey</span>、<span class="help-mono">Incorrect API key provided</span>，或模型报 <span class="help-mono">model_not_found</span>。</p>
          <ul class="check-list">
            <li><strong>Key 类型</strong>：火山 Plan 用套餐专属 Key（不是方舟按量 Key）；百炼 Token Plan 用 <span class="help-mono">sk-sp-</span> 专属 Key；千帆 Token Plan 用订阅专属 Key；腾讯混元 Token Plan 用 <span class="help-mono">sk-tp-</span> Key（通用 / Hy 套餐共用），均不能与按量 Key 混用。</li>
            <li><strong>端点配套</strong>：Agent Plan <span class="help-mono">/api/plan/v3</span>、Coding Plan <span class="help-mono">/api/coding/v3</span>、百炼 Token Plan <span class="help-mono">compatible-mode/v1</span>、千帆 Token Plan 企业版 <span class="help-mono">/v2/tokenplan/team</span>（个人版/福利包为 <span class="help-mono">/v2</span>）、腾讯 Token Plan <span class="help-mono">/plan/v3</span>。选错类型请删除重建，编辑不会自动换默认端点。</li>
            <li><strong>套餐状态</strong>：确认已订阅且未过期；百炼 Credits 用尽返回 429，不会自动转按量。</li>
            <li><strong>模型 ID</strong>：百炼需在个人版/团队版支持列表内；火山 <span class="help-mono">ark-code-latest</span> 由控制台切换实际模型（约 3–5 分钟生效）。</li>
            <li><strong>auth failed: Required authenticated query context is missing</strong>：火山 Plan 不实现 <span class="help-mono">GET /models</span>，旧版连接测试探测该路径会误报 401。新版（及 base_url 含 <span class="help-mono">/api/plan/v3</span> / <span class="help-mono">/api/coding/v3</span> 的 Provider）已改用极小 Chat 请求验证鉴权，升级后重测即可；仍报 401 才是 Key 或套餐状态问题。</li>
            <li><strong>degraded 但调用成功</strong>：连接测试通过只代表鉴权有效，模型 ID 是否可用请以真实 Chat 调用为准。</li>
            <li><strong>从 Provider 同步拉不到模型</strong>：火山套餐网关没有 <span class="help-mono">/models</span>。新版对 Plan 类型及套餐 URL 返回内置官方模型目录（无需上游请求），同步后在「模型管理」启用并设价格即可；若官方上新未收录，用「新建模型」手工添加。旧包需升级后重测。</li>
          </ul>
          <p class="help-muted">订阅套餐的上游网关均为 OpenAI 兼容（如火山需带 <span class="help-mono">/v3</span>）。如需直连 Anthropic 官方原生 Messages 协议，请新增 <span class="help-mono">anthropic_payg</span> Provider 并使用 <span class="help-mono">sk-ant-</span> Key；该类型健康检查用极小 <span class="help-mono">/messages</span> 请求，4xx 视为鉴权有效。</p>
        </el-collapse-item>
        <el-collapse-item title="连接测试超时" name="timeout">
          <p>连接测试（后台健康探测）超时 30 秒；后台每 60 秒探测一次。境外端点先在服务器上用 curl 直连 base_url 确认网络，再查代理与防火墙。</p>
        </el-collapse-item>
      </el-collapse>
    </section>

    <section id="apikey">
      <h3>API Key 调用 /v1 返回 401</h3>
      <p>逐项检查：</p>
      <ul class="check-list">
        <li>Key 状态为 active（disabled 与 revoked 都不可用，revoked 不可恢复）。</li>
        <li>Owner 用户仍为 active；被禁用或删除后 Key 立即失效。</li>
        <li>Owner 角色具备 chat:execute 权限（viewer 没有）。</li>
        <li>Authorization 头用 <span class="help-mono">Bearer mf_…</span>，不要传管理后台 JWT。</li>
        <li>路径是 <span class="help-mono">/v1/chat/completions</span>，不是 /api/v1/…。</li>
        <li>明文只在创建时显示一次，重建后的旧明文不再有效。</li>
      </ul>
      <p class="help-muted">管理后台 JWT 过期也返回 401 并自动跳登录页，与数据面是两条独立链路。</p>
    </section>

    <section id="modelnotfound">
      <h3>model_not_found</h3>
      <ol>
        <li>确认请求 model 是 auto 还是具体模型名。指定具体模型时跳过 AUTO 评分，直接把 ID 发给上游。</li>
        <li>本地模型：<span class="help-mono">ollama list</span> 以实际可拉取为准。当前实测可用的是 qwen3.5:9b；qwen2.5:7b 与 llama3.1:8b 已从种子和示例中移除并归档。</li>
        <li>云模型：external_model_id 与服务商控制台完全一致，含版本号与连字符。火山用 deepseek-v4-1-flash-economy-261017，不是 deepseek-chat。</li>
        <li>确认模型启用且未归档；模型管理勾选「显示已归档」可查看归档项。</li>
        <li>model=auto 单候选失败时检查决策详情是否 failover 成功；全部失败会记录原因。</li>
      </ol>
    </section>

    <section id="emptyoutput">
      <h3>空输出或思考吃满 Token 预算</h3>
      <p>推理模型未关闭思考时，常把 max_tokens 全消耗在内部思考上，表现为 content 为空、耗时几十秒以上。</p>
      <ul class="check-list">
        <li>本地推理模型已发送 <span class="help-mono">think=false</span>；仍为空时先把 max_tokens 提到 512 验证。</li>
        <li>云推理模型已发送 <span class="help-mono">thinking.type=disabled</span> 并加 token 预算下限保护；确认用的是最新版启动包。</li>
        <li>看 modelflow_warnings 与决策详情，确认实际命中的是不是推理模型、是否触发质量升级兜底。</li>
        <li>耗时异常但成功时查 call_records.latency_ms；慢样本会影响后续延迟评分（已裁剪超中位数 3 倍且大于 5 秒的样本）。</li>
      </ul>
      <p>某模型持续空输出可在模型管理中停用，或关闭其 supports_reasoning 标签改变路由行为。</p>
    </section>

    <section id="routing">
      <h3>路由结果不符合预期</h3>
      <p>不要凭感觉判断，按顺序看决策日志：</p>
      <ol>
        <li>「路由决策」按请求 ID 或时间找到记录，先看 decision_reason：复杂度、信号数、8 维评分、置信度、代码分类、是否升云。</li>
        <li>进详情比较各候选 total。本地分更高却没选中，通常是 complex 触发事前升云，云候选整体前移。</li>
        <li>云模型缺席看 excluded_reason：capability_missing / privacy / context_window_exceeded / budget_exceeded。</li>
        <li>质量分异常看「质量画像」：样本达标后覆盖策略里的静态 quality_scores。</li>
        <li>成本分异常看价格版本：本地应为 0；云取最新生效版本，未定价按中性满分处理。</li>
        <li>延迟分异常看历史调用：偶发超长调用会拉高 EWMA，系统已做裁剪。</li>
      </ol>
      <el-alert class="help-tip" type="info" :closable="false" show-icon>
        真实例子：复杂 Go 限流器请求中，qwen3.5:9b 总分 86.67 高于 deepseek-economy 的 69.97，但因 complex 与复杂代码分类触发升云，云候选前移；云组内 economy 凭质量历史 93.33 与更低价格胜过 doubao-pro。
      </el-alert>
    </section>

    <section id="budget">
      <h3>预算 402 或未拦截</h3>
      <div class="issue-grid">
        <el-card shadow="never">
          <template #header><strong>402 但看起来还有余额</strong></template>
          <p>预算基于预估成本拦截：<span class="help-mono">est = input×input_price/1000 + est_output×output_price/1000</span>。未传 max_tokens 时 est_output 默认 512，单次就可能超限。显式传值或调高月度限额。</p>
        </el-card>
        <el-card shadow="never">
          <template #header><strong>并发测试全部 200</strong></template>
          <p>先确认特性开关 auto_budget 已开启（系统设置页可查看），再确认预算账户存在。账户不存在时按「不阻断」降级，不会返回 402。</p>
        </el-card>
        <el-card shadow="never">
          <template #header><strong>余额显示不一致</strong></template>
          <p>「可用余额」取 available，「进行中预留」取 reserved_amount。第四张卡标注为「已结算支出」但取 current_balance，其后端语义是剩余可用额度；判断余额以 available 与 monthly_limit 为准。</p>
        </el-card>
      </div>
    </section>

    <section id="startup">
      <h3>启动失败：种子或重复主键</h3>
      <el-collapse v-model="activeStartup">
        <el-collapse-item title="seed.sql 报 more than one row returned by a subquery" name="subquery">
          <p>旧版种子用标量子查询按 external_model_id 取 ID 写质量分；库里同一模型有归档行与活跃行时返回多行，启动器 ON_ERROR_STOP 中断。</p>
          <p>当前包已改为只聚合活跃行的 jsonb_object_agg，并新增 0035 迁移归档不可用的本地模型。升级到最新包重启即可自动补跑。</p>
        </el-collapse-item>
        <el-collapse-item title="seed duplicate key provider_configs_pkey" name="duplicate">
          <p>重复执行种子时固定 UUID 记录已存在会报主键冲突。当前种子对所有固定记录使用 ON CONFLICT DO NOTHING，重放安全。</p>
        </el-collapse-item>
        <el-collapse-item title="旧库手工处理（暂不能升级时）" name="manual">
          <HelpCode lang="sql">UPDATE model_registry
SET deleted_at = NOW()
WHERE external_model_id IN ('qwen2.5:7b', 'llama3.1:8b')
  AND deleted_at IS NULL;</HelpCode>
          <p>归档后重放种子不会让它们复活。本地模型目前以实测可拉取的 qwen3.5:9b 为准。</p>
        </el-collapse-item>
      </el-collapse>
    </section>

    <section id="frontend">
      <h3>前端空白、403 与菜单异常</h3>
      <el-collapse v-model="activeFrontend">
        <el-collapse-item title="页面空白或组件加载失败" name="blank">
          <p>多半是浏览器缓存旧版 JS chunk。Ctrl+F5 强刷或关闭标签页重开；仍不行则检查部署目录 web/dist 是否为最新包解压内容。</p>
        </el-collapse-item>
        <el-collapse-item title="403 没有访问权限" name="permission">
          <p>路由守卫按 meta.permission 校验读权限，权限来自 /auth/me。持续 403 说明角色确实缺权限，请管理员在「角色管理」勾选。</p>
        </el-collapse-item>
        <el-collapse-item title="侧边栏白底、折叠文字突然消失" name="sidebar">
          <p>侧边栏应为深色背景白字。出现白底浅字或折叠动画卡顿说明旧版 CSS 未更新；重新解压最新启动包并强刷浏览器。</p>
        </el-collapse-item>
        <el-collapse-item title="决策详情页无法返回列表" name="detailback">
          <p>决策详情是隐藏路由，页头右侧有「返回决策列表」按钮，优先用浏览器历史回退以保留筛选状态；该按钮在任何加载状态下都可见。</p>
        </el-collapse-item>
      </el-collapse>
    </section>

    <section id="data">
      <h3>模型删除、归档与恢复</h3>
      <ul class="check-list">
        <li>无历史引用的模型直接删除；被 usage_ledger 或 router_decisions 引用的自动归档（软删除），停止参与路由但保留历史。</li>
        <li>「模型管理」勾选「显示已归档」可看到 deleted_at 非空的记录并点「恢复」。</li>
        <li>批量删除返回 deleted、archived、failed 三个计数，不要再把「外键错误」当唯一结果。</li>
        <li>只是暂时不用某个模型时，取消启用更稳妥；删除 Provider 前需先处理其下的模型。</li>
      </ul>
    </section>

    <section id="quality">
      <h3>质量、沙箱与告警</h3>
      <el-collapse v-model="activeQuality">
        <el-collapse-item title="质量引擎无记录" name="noquality">
          <p>质量引擎由 MOMELFLOW_FEATURE_QUALITY_ENGINE 控制，在「系统设置」确认。记录只在真实请求完成后生成，优化演练不产生质量结果。</p>
        </el-collapse-item>
        <el-collapse-item title="质量画像没有更新" name="profile">
          <p>重算是异步任务，由 Worker 消费 Outbox 消息。点「重算」后确认 Worker 在运行，稍后刷新。样本不足阈值的画像不会覆盖路由评分。</p>
        </el-collapse-item>
        <el-collapse-item title="沙箱一直 pending 或没有作业" name="sandbox">
          <p>沙箱由 MOMELFLOW_FEATURE_CODE_SANDBOX 控制，且只有 Worker 执行作业；只跑 api 进程会一直等待。metadata.sandbox=false 可跳过入队。</p>
        </el-collapse-item>
        <el-collapse-item title="告警没有触发 / Webhook 收不到" name="alert">
          <p>告警由 <span class="help-mono">MOMELFLOW_ALERT_ENABLED=true</span> 开启；规则需处于启用状态，并确认指标阈值与比较方式正确。</p>
          <p>通知经 Outbox 由 Worker 异步投递并自动重试；收不到时先确认 Worker 在运行，再查 Worker 日志中的投递错误与 Webhook URL 是否可达。可点「立即评估」或调用 <span class="help-mono">POST /api/v1/alerts/evaluate</span> 手动跑一轮（需 alert:write）。</p>
          <p>系统级规则（对所有租户生效）仅由 seed/迁移管理，页面看不到属正常；普通用户只能管理本租户规则，跨租户操作返回 403。</p>
        </el-collapse-item>
      </el-collapse>
    </section>

    <section id="chain">
      <h3>日志与链路自检</h3>
      <h4>日志位置</h4>
      <ul class="compact-list">
        <li>Windows 启动包：解压目录下的 <span class="help-mono">launcher.log</span></li>
        <li>Docker Compose：<span class="help-mono">docker logs modelflow-api / modelflow-worker / modelflow-postgres</span></li>
        <li>源码运行：项目根目录 <span class="help-mono">api.log</span> 与 <span class="help-mono">api.err.log</span></li>
      </ul>

      <h4>按 request_id 串起一次请求</h4>
      <HelpCode lang="sql">-- 1. 请求总览
SELECT id, status, error_code, error_message, total_duration_ms, started_at
FROM request_records WHERE request_record_id = '&lt;request_id&gt;';

-- 2. 路由决策：为什么选了这个模型
SELECT complexity_level, final_score, decision_reason, candidates, decided_at
FROM router_decisions WHERE request_record_id = '&lt;上面的 id&gt;';

-- 3. 实际调用：命中模型、重试与延迟
SELECT model_id, call_type, attempt_number, status, latency_ms
FROM call_records WHERE request_record_id = '&lt;上面的 id&gt;' ORDER BY started_at;

-- 4. 质量结果
SELECT model_id, score, passed, failure_category, upgrade_decision, suggested_action
FROM quality_results WHERE request_record_id = '&lt;上面的 id&gt;';

-- 5. 账本与成本
SELECT model_id, total_tokens, token_precision, total_cost, optimization_cost
FROM usage_ledger WHERE request_record_id = '&lt;上面的 id&gt;';</HelpCode>
    </section>
  </HelpShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ArrowRight, Key, Connection, Document, Coin, Monitor, Setting, DataLine, Grid, Search, MagicStick } from '@element-plus/icons-vue'
import HelpShell from './HelpShell.vue'
import HelpCode from './HelpCode.vue'

const iconMap = { key: Key, connection: Connection, doc: Document, coin: Coin, monitor: Monitor, setting: Setting, data: DataLine, grid: Grid, magic: MagicStick }

const sections = [
  { id: 'quick', title: '症状速查', icon: 'search', keywords: '常见问题 索引' },
  { id: 'credentials', title: '凭据与连接失败', icon: 'key', keywords: '401 解密 主密钥 master key 火山 订阅套餐 Agent Coding Token Plan 百炼 千帆 腾讯混元 Anthropic Claude sk-ant 超时 degraded' },
  { id: 'apikey', title: 'API Key 调用 401', icon: 'key', keywords: '认证 bearer owner 权限' },
  { id: 'modelnotfound', title: 'model_not_found', icon: 'connection', keywords: '模型名 ollama 火山 归档' },
  { id: 'emptyoutput', title: '空输出', icon: 'doc', keywords: 'think reasoning max_tokens 思考' },
  { id: 'routing', title: '路由结果不符合预期', icon: 'setting', keywords: '升云 分数 排除原因 质量画像 延迟' },
  { id: 'budget', title: '预算 402', icon: 'coin', keywords: '余额 预留 拦截 auto_budget' },
  { id: 'startup', title: '启动与种子失败', icon: 'data', keywords: 'seed 主键 conflict 迁移 0035' },
  { id: 'frontend', title: '前端与菜单异常', icon: 'monitor', keywords: '空白 403 白底 折叠 返回列表' },
  { id: 'data', title: '模型删除与归档', icon: 'grid', keywords: '软删除 恢复 外键' },
  { id: 'quality', title: '质量、沙箱与告警', icon: 'data', keywords: 'worker outbox 特性开关 告警 webhook 通知 alert 投递' },
  { id: 'chain', title: '日志与链路自检', icon: 'doc', keywords: 'request_id SQL 日志' }
]

const symptoms = [
  { title: '连接测试报 401', hint: '主密钥与密文不匹配', target: 'credentials', icon: 'key' },
  { title: '订阅套餐鉴权失败', hint: 'Key 与套餐端点不配套', target: 'credentials', icon: 'connection' },
  { title: '套餐同步不到模型', hint: '内置目录替代 /models', target: 'credentials', icon: 'connection' },
  { title: '调用 /v1 返回 401', hint: 'Key 状态、owner 或令牌类型', target: 'apikey', icon: 'key' },
  { title: 'model_not_found', hint: '模型名与上游不一致', target: 'modelnotfound', icon: 'connection' },
  { title: '输出为空 / 很慢', hint: '推理模型思考吃满预算', target: 'emptyoutput', icon: 'doc' },
  { title: '路由选错模型', hint: '看决策详情与升云条件', target: 'routing', icon: 'setting' },
  { title: '预算 402', hint: '预估成本超过限额', target: 'budget', icon: 'coin' },
  { title: '启动报种子 SQL 错', hint: '重复行与重复主键', target: 'startup', icon: 'data' },
  { title: '页面空白 / 403', hint: '缓存或角色权限', target: 'frontend', icon: 'monitor' },
  { title: '质量或沙箱无数据', hint: '开关与 Worker 是否运行', target: 'quality', icon: 'grid' },
  { title: '告警/Webhook 收不到', hint: '开关、Worker 投递与规则状态', target: 'quality', icon: 'monitor' }
]

const activeCredentials = ref(['volcano'])
const activeStartup = ref(['subquery'])
const activeFrontend = ref(['blank'])
const activeQuality = ref(['noquality'])

function go(id: string) {
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
</script>

<style scoped>
.symptom-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 10px;
}

.symptom-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  text-align: left;
  border: 1px solid #ebeef5;
  border-radius: 9px;
  background: #fff;
  color: #1d65b8;
  cursor: pointer;
  transition: transform 0.16s, box-shadow 0.16s, border-color 0.16s;
}

.symptom-card:hover {
  transform: translateY(-2px);
  border-color: #b9d6f5;
  box-shadow: 0 4px 14px rgba(29, 101, 184, 0.1);
}

.symptom-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.symptom-text strong {
  font-size: 13px;
  color: #1f2d3d;
}

.symptom-text small {
  font-size: 11px;
  color: #909399;
}

.symptom-arrow {
  margin-left: auto;
  color: #c0c4cc;
}

.check-list {
  list-style: none;
  margin: 8px 0;
  padding: 0;
}

.check-list li {
  position: relative;
  padding: 8px 0 8px 24px;
  border-bottom: 1px dashed #ebeef5;
}

.check-list li::before {
  content: '';
  position: absolute;
  left: 2px;
  top: 14px;
  width: 11px;
  height: 11px;
  border: 1.5px solid #409eff;
  border-radius: 3px;
}

.issue-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 12px;
}

.issue-grid :deep(.el-card__header) {
  padding: 10px 14px;
  font-size: 13px;
  color: #1f2d3d;
  background: #f7f9fc;
}

.issue-grid :deep(.el-card__body) {
  padding: 12px 14px;
}

.compact-list {
  margin: 6px 0;
}
</style>
