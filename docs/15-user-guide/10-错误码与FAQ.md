# 10 错误码与常见问题

## 错误码速查（管理 API 与 Gateway 共用 code，HTTP 状态另有映射）

| code | HTTP | 含义 | 典型处理 |
|---|---|---|---|
| `INVALID_PARAM` | 400 | 参数非法（含非 UUID 的 id、权重和≠1、granularity 错） | 按 message 修参数 |
| `UNAUTHORIZED` | 401 | 管理 API 未登录/令牌过期；`/v1/*` 缺 Authorization 头 | 重新登录 / 补 Bearer 头 |
| `FORBIDDEN` | 403 | 当前角色的权限码不足（RBAC 已按读/写权限码细分） | 查 `/api/v1/auth/me` 的权限列表，换有权限的账号 |
| `NOT_FOUND` | 404 | 资源不存在 | 核对 id |
| `MODEL_NOT_FOUND` | 404 | 显式模型不在注册表 | 用 `/api/v1/models` 查可用名 |
| `NO_CANDIDATE_MODEL` | 400 | AUTO 无可选模型 | 见下方 FAQ-1 |
| `ROUTING_DISABLED` | 503 | 路由策略被停用 | 策略页重新启用 |
| `BUDGET_EXCEEDED` | 402 | 预算不足，未产生模型调用 | 调限额 / 等周期重置 |
| `PROVIDER_UNAVAILABLE` / `PROVIDER_TIMEOUT` | 503 | Provider 不可达/超时 | AUTO 会自动转移；持续出现查 Provider 测试 |
| `PROVIDER_RATE_LIMITED` | 429 | Provider 限流 | 转移或降并发 |
| `PROVIDER_AUTH_FAILED` | 500 | Provider 密钥错误 | 更新 API Key |
| `QUALITY_VALIDATION_FAILED` | — | 内部标记码（质量失败不阻断请求，走 warnings） | 看 modelflow_warnings |
| `INTERNAL_ERROR` | 500 | 服务端异常 | 查 api 日志的 request_id |

`/v1/*` 的 OpenAI 兼容错误形状为 `{"error":{"message","type","code"}}`；`/api/v1/*` 统一 `{code,message,data}`。

## FAQ

### 路由类

**Q1：`NO_CANDIDATE_MODEL` 怎么排查？**
依次看：① 模型管理里有无 enabled+active 的 chat 模型；② Provider 健康是否 unhealthy（跑一次连接测试）；③ 查决策日志列表——若也没有记录，说明候选在过滤前就空了；④ 有记录则打开详情，看每个候选的 `excluded_reason`（最常见 `context_window_exceeded`：请求太长，换大窗口模型或启用压缩）。

**Q2：为什么我的请求没走最便宜的模型？**
成本只是权重之一（默认 0.3）。能力标签缺失的便宜模型会被 `capability_missing` 过滤；或它质量历史分低被路由淘汰——「模型质量」页可验证。权重微调见 [03](./03-AUTO智能路由使用.md)。

**Q3：`warnings` 里 `attempt 2` / `upgraded to ...` 什么意思？**
attempt N = 第 N 次候选执行（5xx/超时/限流触发转移）；upgraded = 质量引擎判定不合格后的升级重选。一次请求最多 1 次升级。

**Q4：auto 响应里 model 显示的名字是哪里来的？**
实际应答模型的 `external_model_id`（如 `deepseek-chat`）。回查决策用：`GET /api/v1/routing/decisions?request_record_id=<...>`，或按模型过滤看统计。

### 质量类

**Q5：声明了 json_schema 还是收到非 JSON 输出？**
看响应 warnings：显式指定模型时平台不升级重选（只警告）；AUTO 且 `max_candidates=1` 同理。确认返回内容确实违反 Schema（`/api/v1/quality/results?model_id=...&passed=false` 看 details 具体哪条）。

**Q6：代码检查为什么没跑？**
同步编译检查只在输出含围栏代码块且本机有对应工具链时执行；`go` 不存在/片段无 package 声明 → `skipped`（不算失败）。需要真正在隔离环境执行不可信代码时，设 `MOMELFLOW_FEATURE_CODE_SANDBOX=true`，并在请求 `metadata.modelflow_quality` 中声明 `code_language`；作业会异步入队，由 worker 用 Docker 执行，结果在「沙箱作业」页与质量结果详情中查看（执行一次模型调用不阻塞主链路）。未开启沙箱或未声明语言时只做编译检查，属预期。

**Q7：质量分数一直是 60？**
该模型样本 <5 或没开质量引擎时走默认分。跑一批真实流量后自动接管，或短期用策略 `quality_scores` 人工预分。

### 成本类

**Q8：预算明明有余额却 402？**
预留按**预估**（max_tokens 或复杂度默认输出）冻结；在途请求多时 `reserved_amount` 会临时吃掉额度。带真实 max_tokens、或适当加大限额。

**Q9：账本 `token_precision=ESTIMATED` 可信吗？**
Provider 没回 usage（部分兼容网关如此），平台按 tokenizer 估算，云端模型误差通常 ±5% 内；对账时以 Provider 账单为准。

**Q10：Prompt 优化省了多少钱怎么算？**
毛节省 = `tokens_saved / 1000 × 目标模型输入价`；净收益 = 毛节省 − 优化成本（优化那次小模型调用的开销）。三个数（毛节省 / 优化成本 / 净收益）已在「Prompt 优化 → 优化记录」列表与演练页结果中展示，口径见 [05-prompt/09-Prompt优化收益计算规范](../05-prompt/09-Prompt优化收益计算规范.md)。**未做周期性自动收益报表**（按周/月汇总推送），需要周报时导出优化记录自行聚合。

### 运维类

**Q11：compose 起不来，postgres 容器名冲突？**
历史 `docker run` 起的旧容器占用 `modelflow-postgres` 名称与匿名卷。按 `UPGRADE.md §5` 备份旧库 → 删旧容器 → compose 命名卷流程恢复。**先备份再删**。若冲突来自双击启动包的容器，见下方 Q15。

**Q12：管理 API 401 / /v1 401？**
两面都是真实鉴权：`/api/v1/*` 需登录签发的 JWT（`POST /api/v1/auth/login`，access 过期用 refresh 自动续期）；`/v1/*` 需有效 API Key（后台「API Key」页签发 `mf_...`，须含 chat 能力）。`ADMIN_AUTH_ENFORCED=false` 仅放宽控制面（开发用），数据面 API Key 校验始终生效。禁用用户/改密/重置口令会即时吊销该用户全部 JWT。

**Q13：怎么关掉某一层？**
质量引擎 `MOMELFLOW_FEATURE_QUALITY_ENGINE=false`；智能优化 `MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER=false`；路由总开关是策略页 `enabled`（只影响 auto）；预算拦截删除/不配 budget account 即降级放行。

**Q14：worker 容器是干嘛的？**
worker 是后台任务消费者，不是占位进程：它认领 Outbox 事件执行 Saga 补偿（结算失败时回滚预算预留）、重算模型质量画像、投递告警 Webhook 通知，并运行代码沙箱作业。它不参与同步推理主链路；**Windows 一键包已随启动器自动拉起 worker**，无需单独启动（旧版包缺失 `modelflow-worker.exe` 时会降级为警告）。Docker Compose 部署则用独立的 `worker` 服务。

### 双击包（启动器）类

**Q15：之前用过 Docker Compose，现在双击启动器会怎样？**
正常情况下启动器会**复用**那个 `modelflow-postgres` 容器（运行中直连；已停止先 `docker start`），数据在原卷里继续用，不丢也不重建。仅当该容器处于异常状态（created/paused）导致创建失败时才需处理：旧数据不要就 `docker rm -f modelflow-postgres` 再双击；**要保留先备份**（`docker exec modelflow-postgres pg_dump -U modelflow -Fc modelflow > backup.dump`）。提醒：compose 与启动器默认数据卷名不同（`deployments_postgres_data` vs `modelflow_pgdata`），如果某次"数据像是消失了"，多半是两种方式各起了各的卷——用 `docker volume ls` 和容器状态判断当前连的是哪份数据。

**Q16：双击后提示 Docker 未运行 / 未找到 docker？**
安装并启动 Docker Desktop，等托盘鲸鱼变绿再双击。公司管控机装不了 Docker 的，只能走方案讨论中的"内嵌数据库单机版"（v1.0 未提供）。

**Q17：首次双击卡在"正在拉取镜像"或报拉取失败？**
Docker Hub 网络不通。按包内 README.txt：在有网机器 `docker save -o postgres16.tar postgres:16-alpine`，拷到目标机 `docker load -i postgres16.tar`，再双击。

**Q18：换了台机器/重新解压了包，出各种问题？**
包内 `.env` 存有首启自动生成的两个密钥，迁移部署时**必须把旧包 `.env` 拷进新包**：
- `MOMELFLOW_CRYPTO_MASTER_KEY` 丢了 → 数据库里已加密的 Provider API Key 全部无法解密，只能在后台逐个重录；
- `MOMELFLOW_AUTH_JWT_SECRET` 丢了 → 仅旧登录令牌失效，重新登录即可，无数据损失。
数据库本身在 Docker 卷里，跟包目录无关，换机器只需迁移卷或备份恢复。

**Q19：双击包要开机自启？**
把 `modelflow-start.exe` 快捷方式放进 `shell:startup`（Docker Desktop 需先自启，其设置里勾选开机启动即可）。启动器会复用已存在的数据库容器，重复双击无副作用。

**Q20：双击包里为什么没有 nginx？worker 又在哪？**
一键包形态下 api 进程自带前端页面托管（无需 nginx）。程序共四个：`modelflow-start.exe`（启动器）、`modelflow-api.exe`、`modelflow-worker.exe`、`modelflow-migrate.exe`；启动器会同时拉起 api 与 worker，退出时一并停止。worker 负责后台任务（Outbox/Saga 补偿、质量画像重算、告警 Webhook、代码沙箱作业）。需要 nginx TLS、多实例部署时请用 Docker Compose。

### Provider 订阅套餐类

**Q21：火山 Plan / 百炼订阅套餐连接测试报 401/403 或 `model_not_found`？**
先确认 Key 与端点配套：火山 Agent/Coding Plan 用套餐专属 Key 与 `/api/plan/v3`、`/api/coding/v3`；百炼 Token Plan 用 `sk-sp-` Key 与 `token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`；百炼 Coding Plan 用套餐专属 Key 与 `coding.dashscope.aliyuncs.com/v1`；百炼按量用 `sk-` Key 与对应地域的 `compatible-mode/v1`。百炼三种计费模式的 Key 与端点互不通用，也不能与火山套餐混用——混用会 401/403 或错误地走按量计费。GLM 按量用标准 API Key 与 `/api/paas/v4`，GLM Coding Plan 用套餐 Key 与 `/api/coding/paas/v4`，两者不可混用。Kimi 开放平台按量 Key 配 `api.moonshot.cn/v1`、Kimi Code 会员专属 Key 配 `api.kimi.com/coding/v1`；MiniMax 按量 `sk-api-` Key 与 M Plan `sk-cp-` Key 端点主机相同但计费身份不同，均不可混用。再确认套餐已订阅、模型 ID 在支持列表内；百炼 Credits 耗尽会返回 429，不会自动转按量。Coding Plan 网关通常没有 `/models` 接口，连接测试已改用极小 chat 请求验证鉴权；模型同步拉不到列表时请手工新建官方支持的 ID（如 `qwen3-coder-plus`）。配置步骤见 [04-Provider与模型接入](./04-Provider与模型接入.md) 与 [Coding Plan 与按量付费接入规范](../04-provider/10-阿里云百炼Coding Plan与按量付费接入规范.md)。

**Q22：Anthropic 官方 Provider 连接失败或同步不到模型？**
`anthropic_payg` 出站走原生 Messages 协议，必须用 `sk-ant-` Key 配 `api.anthropic.com/v1`，不能把 Anthropic Key 填到火山/百炼等 OpenAI 兼容类型。401/403 检查 Key 与账户额度（Mythos 系列需验证资格），404 用 `GET /v1/models` 核对实际模型 ID（内置目录是 2026-11-30 快照，退役模型已剔除），429 为限流。连接测试用极小 `/messages` 请求，其他 4xx 视为鉴权有效；若 `GET /v1/models` 无权限，会自动回退内置 Claude 目录。详见 [Anthropic 官方 API 接入规范](../04-provider/16-Anthropic官方API接入规范.md)。

## 求助路径

1. 带上 `request_id`（响应头/日志）查 `router_decisions` + `quality_results` + `call_records` 三张表可还原全链路。
2. 设计细节 → `docs/03`（API 契约）、`docs/06/07`（路由/质量算法）。
3. 已知限制与已解决项 → `docs/14-ai-development/06-未实现项与后续实现计划.md`（含 5.7 节 0035–0038 追加交付）；设计细节另见 `docs/00–13`。
