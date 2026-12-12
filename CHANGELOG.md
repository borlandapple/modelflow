# Changelog

本项目的所有重要变更都记录在此文件。
格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### 许可证变更为 MIT（2026-12-12）

- 项目许可证由专有（Proprietary）变更为 [MIT License](./LICENSE)，允许自由使用、修改、分发与商用。
- 同步更新 `README.md`（头部信息 + 许可证章节）、`docs/14-ai-development/tasks/phase-10-部署交付/README.md` 中的许可表述。
- `scripts/package-win.sh` 打包时将 `LICENSE` 一并放入一键包，使分发产物自带许可声明（下次打包生效）。

### 安全修复：低危漏洞批量加固（2026-12-11）

- **[低危 L-1] 移除空转的 PasswordPepper 配置项**：该配置自定义起从未参与 Argon2id 哈希，属"声明未落实"的误导项。从 `SecurityConfig` 与 env 绑定移除（保留日志脱敏关键词），不改动哈希链路以免存量口令失效。同步 `.env.example` 与配置规范标注已废弃。
- **[低危 L-2] JWT 开发兜底密钥仅 DevMode 可用**：`auth.New` 新增 `validateAuthSecret`，非 DevMode 且 `auth.jwt_secret` 为空时拒绝启动，杜绝静默使用硬编码 `devJWTSecret` 被任意伪造 admin JWT；一键包/dev compose 仍显式允许。新增 `internal/auth/module_test.go`。
- **[低危 L-3] 生产强制 /metrics Bearer token**：`config.validate` 的生产分支要求启用 metrics 时必须设置 `observability.metrics_token`（否则拒绝启动）；`docker-compose.yml` 为 api 服务补齐 `MOMELFLOW_METRICS_TOKEN`/`METRICS_PATH` 透传（worker 已有）。新增 config 校验用例。
- **[低危 L-4] API Key 禁止访问控制面**：`NewAuth` 对 `PrincipalType=="api_key"` 的 `/api/v1/**` 请求一律 403（公开路径 `/api/v1/config/public` 与数据面 `/v1/**` 不受影响），避免 API Key 继承 owner 全权限后泄露等同 admin 凭据。新增 `apikey_scope_test.go`。
- **[低危 L-5] 登录按账号失败计数与指数退避**：新增 `loginGuard`（按 email 计数、5 次后锁定、30s 起指数翻倍至 30min、成功清零、容量上限+惰性清理），`LoginService` 接入后对锁定请求返回 429 `LOGIN_THROTTLED`，handler 补 `Retry-After: 30`。错误文案保持中立避免账号枚举。新增 `login_guard_test.go`。
- **[低危 F-9] init-linux.sh 移除 eval 注入面**：`run()` 改为接收命令数组直接执行，`MF_APP_USER`/`MF_APP_HOME` 等外部变量仅作独立参数传入，含引号/分号不再被 shell 解析。已用 PATH 探针验证恶意变量只作单参数、不执行命令。
- **[低危 F-11] CI workflow 最小权限**：`ci.yml` 与 `ci-frontend.yml` 顶层声明 `permissions: contents: read`，避免 fork PR 触发的测试代码继承仓库 token 默认写权限。
- 验证：全量 `go build`/`go test`、前端 `vue-tsc`/`npm test`、4 个 compose/workflow YAML 语法校验通过。**未打包**（按约定，仅在明确要求时打包）。

### 安全修复：中危漏洞批量加固（2026-12-11）

- **[中危 M-3] 控制面错误响应回显内部细节**：`pkg/response.Fail` 对 5xx 与未知错误统一输出 `internal server error`，仅保留稳定的 4xx AppError 消息；真实错误只写服务端日志。对齐数据面 `safePublicMessage` 口径，杜绝 SQL 片段/文件路径/上游响应体经管理 API 泄漏。新增 `TestFailHidesInternalDetail`。
- **[中危 M-4] 日志脱敏对 error 类型失效**：`internal/logging/redact.go` 的内容级正则脱敏此前仅覆盖 `KindString`，而全项目 `slog.Error(..., "error", err)` 的 err 是 `KindAny`，导致上游错误体里的 `Bearer`/`sk-`/`api_key=` 明文落盘。改为对 `KindAny`/`KindLogValuer` 解析后按字符串脱敏，并递归进入 group。新增 `TestRedactErrorAttrs`/`TestRedactErrorGroupAndPlainError`。
- **[中危 M-5] 请求体大小限制全局生效**：网关中间件链最外层新增 `gwmw.WithBodyLimit`，`Content-Length` 预检超限直接 413（OpenAI/Anthropic 兼容错误体），未知长度 body 由 `http.MaxBytesReader` 硬上限兜底；`DecodeJSON` 将超限映射为 `ErrRequestBodyTooLarge`（413）。覆盖 `/v1/**` 与 `/api/v1/**`。新增 `bodylimit_test.go`。
- **[中危 M-6] 代码质量编译检查加固**：`internal/quality/evaluator/checkGo` 不再继承完整宿主环境（新增 `sanitizedEnv`，只保留 PATH/HOME/TMPDIR 等），阻断 JWT/主密钥/DB 口令外泄给不可信代码的编译子进程；`GOPROXY=off`、`GOMAXPROCS=1`；三语言检查的 stderr 改用带 256 KiB 硬上限的 `limitedBuffer`，防止诱导生成的超长编译错误打爆内存。新增 `TestLimitedBufferCapsOutput`/`TestSanitizedEnvDropsSecrets`。
- **[中危 M-7] 流式 chunkCh 裸发送 goroutine 泄漏**：新增 `types.SendStreamChunk`（`select` + `ctx.Done()`），替换 openai_compatible/anthropicpayg/ollama 三个 adapter 中全部裸 `chunkCh <-`，客户端断开且缓冲区满时生产者不再永久阻塞。新增 `internal/provider/types/stream_test.go`。
- **[中危 F-7] CORS 通配符收紧**：`pkg/middleware.WithCORS` 改为对逗号分隔 origin 列表做精确匹配、命中才回显并加 `Vary: Origin`，始终不设 `Access-Control-Allow-Credentials`；`config.validate` 在生产环境拒绝 `cors_allow_origins=*`。`.env.example` 默认改为具体的 localhost origin。新增 `middleware_test.go` 与生产 CORS 校验用例。
- **[中危 F-8] 可观测性部署加固**：`compose.observability.yml` 移除 Prometheus `--web.enable-lifecycle`、Grafana 口令取消 `:-admin` 回退、9090/3000 端口仅绑定 `127.0.0.1`。
- 验证：全量 `go build`/`go test`、前端 `vue-tsc`/`npm test` 通过。**未打包**（按约定，仅在明确要求时打包）。

### 安全修复：指标基数无界增长与出站 SSRF（2026-12-11）

- **[高危] 指标基数无界增长（内存耗尽）**：`internal/observability/metrics` 的 CounterVec/GaugeVec/HistogramVec 新增 series 上限（`DefaultMaxSeries=10000`），超出后新 label 组合归入固定 `:overflow` 序列，从根本上阻止调用方可控 label（任意 URL 路径段、model 名等）撑爆内存。`normalisePath` 增加长不透明 token（≥20 位 URL-safe 字符，含 base64 填充）折叠为 `:id`，同时保留 `qwen3.5:9b` 等业务段。新增 `TestVecSeriesCap`/`TestNormalisePathOpaqueSegments`。
- **[高危] 出站 SSRF**：新增 `pkg/netguard`，提供 `ValidateOutboundURL`（scheme 白名单、禁 userinfo、IP 字面量私网/回环/链路本地拦截）与 `GuardedDialContext`/`GuardedTransport`（连接时校验 DNS 解析出的 IP，防 DNS rebinding 与跨主机重定向）。云元数据地址（169.254.169.254、fd00:ec2::254、100.100.100.200、169.254.170.2）无条件拦截。`Local` 策略保留 Ollama/内网 Alertmanager 能力但依旧封禁元数据。
  - 告警 Webhook（`internal/alert/service/notifier.go`、`internal/worker/handler/webhook.go`）写入与投递双重校验 + 守卫 transport；Provider base_url（`internal/provider/handler/handlers.go`）创建/更新时校验；三个直连 adapter、`platform.NewHTTPClient` 与 OTLP exporter 统一使用守卫 transport。
  - 测试：`pkg/netguard` 全分支、`TestWebhookNotifierRejectsUnsafeURL`；provider/adapter 与 alert/worker 全量测试通过。
- 只读审计同步：本轮仍确认中低危未修复项（数据面请求体无上限、流式 chunkCh 裸发送、内部错误回显、一键包默认口令），本次仅处理两个高危项。仅代码+测试+文档变更，未打包。

### README 新增「如何使用」章节（2026-12-11）

- 在「快速开始」之后新增「如何使用」：接入 Provider 并同步模型（按量/订阅 Key 区分、Ollama 本地端点）→ 创建数据面 API Key（`mf_` 前缀、仅存哈希、立即复制）→ 首个 `curl` 请求（`model` 三种写法、`/v1/models` 查询、流式 `include_usage`）→ OpenAI SDK（Python/JS，`base_url` 以 `/v1` 结尾）→ Claude Code / Anthropic `POST /v1/messages`（`ANTHROPIC_BASE_URL` 接入）。全部口径取自 HELP.md §4 与 02/12 用户指南，保持纯 Markdown。
- 目录同步新增 5 个子锚点；校验 35 个相对链接 0 失效、17 个锚点全匹配、代码块外无 HTML 标签。仅文档更新，未打包。

### README 头部改为全兼容纯 Markdown（2026-12-11）

- 移除 `<div align="center">` 居中标签（部分 Markdown 预览器会显示为字面文本），改用标准一级标题。
- 六个外链徽章图片（CI/CI Frontend/Version/Go/Vue/License）改为纯文字 + 链接形式，避免离线或受限预览环境出现「图片加载失败」。信息量不变：CI 状态链接指向本仓库 Actions workflow，版本/技术栈/许可证以文本与本地相对链接呈现。
- 校验：代码块外无 HTML 标签、26 个相对链接 0 失效、目录锚点全匹配。仅文档展示层调整，无功能变更，未打包。

### macOS 一键启动包（.dmg / universal，2026-12-11）

- **新增 `scripts/package-mac.sh`**：交叉编译 `darwin/arm64` + `darwin/amd64` 四个二进制（launcher/api/migrate/worker），`lipo` 合成 universal，组装 `ModelFlow.app`（`Contents/MacOS` 放二进制 + `web/dist` + `migrations`，`Info.plist` 声明 `CFBundleExecutable`），`hdiutil create -format UDZO` 生成可拖进 Applications 的 `release/mac-launcher/ModelFlow-<VER>.dmg`。DMG 内附「停止 ModelFlow.command」与 Applications 快捷方式。需在 macOS 上运行（`lipo`/`hdiutil`）。
- **launcher 跨平台**：`cmd/launcher/main.go` 新增 `binName()`（Windows 带 `.exe`、macOS/Linux 无后缀），替换完整性检查与 migrate/api/worker 启动路径中所有硬编码 `.exe`；新增 `inAppBundle()` 从路径自动识别 `.app` 形态，避免 Finder 启动时 stdin 立即 EOF 导致误杀 api/worker——应用形态下 `waitForExit` 只等 SIGTERM，停止由 `.command` 脚本触发。新增 `stateDir()`：macOS 把 `.env`/`launcher.log` 写到 `~/Library/Application Support/ModelFlow`（不进 bundle，升级覆盖不丢密钥），其余平台保持同目录行为，`MOMELFLOW_STATE_DIR` 可覆盖；相应调整配置读取与日志路径并补建目录。
- **测试**：新增 `TestBinNameFor`（windows/darwin/linux）、`TestHasArg`、`TestInAppBundle`、`TestStateDirOverride`；`go build` 三平台（windows/amd64、darwin/arm64/amd64）与 launcher 全量测试通过；`bash -n scripts/package-mac.sh` 通过。
- **文档**：README 顶部定位语改「Windows 与 macOS 通用二进制一键包」并新增 macOS `.app` 快速开始段；HELP.md §1.1 新增「方式 A2：macOS 双击启动包」；`01-快速开始.md` 构建说明补 `package-mac.sh`。**未打包**（按约定），`.dmg` 需在用户 Mac 上运行脚本生成。
- 新增 `scripts/launcher-README-mac.txt`（包内说明模板：安装放行、状态文件位置、停止方式、端口/离线镜像/路由验证）。

### README 快速开始按平台拆分（2026-12-11）

- 快速开始原「开发者方式」未标注适用平台，改为三段式：Windows 一键启动 → **Linux 与 macOS（Docker Compose 全栈）** → 源码开发模式（可选），与 `01-快速开始.md` 的 Compose 口径对齐。
- Linux/macOS 段补全前端构建、迁移、种子数据、全栈启动与 `/health` 验收，并给出三个必填环境变量的随机值生成方式；补充 Compose v2 与旧版 `docker-compose` 的差异提示、一键包与 Compose 二选一说明。
- 修正原种子数据命令路径错误（`cd deployments` 后误用 `migrations/seed_admin.sql`），改用根目录 `make seed`。仅文档更新，无功能变更，未打包。

### 最新功能清单梳理与帮助文档同步（2026-12-11）

- 以站点帮助页「功能地图」（27 个页面）与前端实际菜单为权威，复核并补全帮助文档，消除功能清单与实现不一致。
- **HELP.md**：`§1.3 界面总览` 按 7 个分组重写为完整 27 页清单，补齐此前缺失的模型能力、路由隐私、质量引擎、质量画像、沙箱作业、告警中心、审计日志；`§3` 新增告警中心（3.8）与审计日志（3.9）操作小节并把质量节扩展为「引擎/模型质量/画像/沙箱」（3.6），后续小节顺延；页首「最后更新」改为 2026-12-11；`§6.1` 环境变量表补入限流/并发/自动迁移/OTel/metrics/Worker 指标/特性开关等 13 项运维变量。所有变量名与默认值经 `config.go` 与 `.env.example` 核对。
- **08-管理后台操作指南**：页面速查补齐模型能力、路由隐私、质量画像、沙箱作业、告警中心、审计日志；修正路由策略「保存即生效」为「保存 draft → 发布生效」。
- **15-user-guide/README.md**：「我该读哪篇」新增告警/沙箱/审计入口；平台一句话补 27 页清单并指向 HELP.md §1.3。
- **站点帮助页（Vue）**：`HelpIndex` 核心概念修正「质量记录」→「质量引擎」并补入沙箱/画像说明、新增「告警与审计」概念条目、字段速查新增「告警中心」分组（指标/阈值/Webhook/事件），侧栏搜索关键词补入告警/审计/画像/沙箱；`HelpTroubleshooting` 质量章节更名为「质量、沙箱与告警」，新增告警不触发/Webhook 收不到的排错条目与症状速查卡，修正「质量记录」→「质量引擎」。`HelpApi` 端点清单经复核已完整（告警 5 端点、模板 5 端点、审计 4 端点、API Key 永久删除均在），无需改动；页面出现的全部 `MOMELFLOW_*` 变量经 `config.go` 核对真实存在。
- 校验：HELP.md 与管理后台指南的全部相对链接有效、章节编号连续、目录锚点匹配；前端 `vue-tsc --noEmit` 通过。仅文档更新，无功能变更，未打包。

### 安全修复：管理端点跨租户越权（2026-12-01）

- **根因**：应用 DB 账号为 SUPERUSER + BYPASSRLS，RLS 不生效，租户隔离完全依赖 handler 层解析。此前 5 处 handler 直接取请求方传入的 `tenant_id`，低权角色可跨租户读写。
- **修复**：`internal/sandbox/module.go`（作业列表/详情）、`internal/quality/handler/handlers.go`（画像列表/重算/权重）、`internal/alert/handler/handlers.go`（规则保存/删除/事件列表）统一改用 `gwmw.ResolveTenant(r)`：普通主体仅限自身租户，显式指定他人租户须持 `tenant:switch`，否则 403；body/query 的裸 `tenant_id` 不再作为授权依据。
- **加固**：沙箱作业详情按 ID 读取增加归属校验（不符返回 404，不泄露资源存在性）；告警规则更新前用 `RuleOwner` 校验归属，防止凭他租户规则 ID 覆盖 Webhook/阈值（`ON CONFLICT DO UPDATE` 不更新 tenant_id 的缺口）；`AlertRepo.DeleteRule` 增加 tenant_id 条件。
- **行为变化**：系统级告警规则（tenant_id 为 NULL，影响所有租户）不再能通过 API 创建/修改，仅由 seed/migration 管理。
- **测试**：新增 `internal/gateway/middleware/tenant_test.go`（ResolveTenant 6 分支）、三个模块的跨租户回归测试；`ResolveTenant` 此前零单测。
- **说明**：未认证 dev 冒烟（`AdminAuthEnforced=false`）场景保留 DevTenantID 兜底，认证主体租户恒非空，不影响隔离。

### 全局复查 C/D/E 组收口（2026-12-01）

- **C 组**：`README.md` 区分「发布包内容」（2026-11-30 zip、迁移至 0044）与「源码 HEAD 新增」（迁移 0045–0048、Prompt 模板 CRUD、Worker metrics、CI/测试门禁等尚未打 zip），避免版本口径误导。
- **D 组**：① `internal/quality/service` 注入 OTel tracer，新增 `quality.engine` 主 span（带 `quality.score`/`quality.passed`/`quality.failure_category`/`quality.judge_used` 属性）与 `quality.judge` 子 span（带 `judge.result`/`judge.model`/`judge.tokens`），`internal/quality/module.go` 暴露 `SetTracer`，`cmd/api/main.go` 接线；新增 tracer 单测（OTLP sink 捕获 + nil tracer 安全）。② `.github/workflows/release.yml` web job 补 `npm test`，tag 发布与 PR 门禁一致。③ 把上一轮「quality 暂未插桩」的 7 处文档口径改回真实链路（HTTP → chat → provider → quality），Worker/PostgreSQL 未插桩部分保留。
- **E 组**：① `config.go` 给 `MOMELFLOW_OTEL_ENDPOINT` 加默认值 `http://localhost:4318/v1/traces`，帮助页恢复默认口径；② 删除零引用死配置 `Security.AllowAnonymousRead`；③ 修正 `max_entries` 文档（响应缓存按 TTL 过期无上限配置；API Key 缓存为 V1 未落地设计建议）；④ 模板管理文档标注「V1 有意不提供 DELETE，自定义模板保留版本历史」；⑤ 合并 CHANGELOG 双 `[Unreleased]`，把 11-30 的 P0–P2 增量归入 `[1.0.0]` 章节；⑥ `web/tsconfig.json` 纳入 `tests/**/*.ts`、`Makefile` 新增 `test-web`；⑦ 修正 4 处 TS 类型与后端偏差（`RoutingDecision.request_id`→`tenant_id`、`QualityRecord.dimensions` 移除、`OptimizedPrompt.validation` 补全并新增 `ProtectedFragment`/`IntelligentOptimizationStats` 类型、`OptimizationRun` 补 `tenant_id`/`metadata`）；⑧ 新增 `web/tests/api/modules-contract.spec.ts` 覆盖 12 个 API 模块的路径契约（前端测试 83→93）。

### 帮助文档全量同步（2026-12-01）

- 按用户要求把全部功能实现与 A/B 组改动同步到帮助文档。**站点帮助页**：`HelpIndex` 功能地图补「告警中心」`/alerts` 并把页面数改为动态计算（27 个）；`HelpApi` 补 3 个模板 CRUD 端点与 5 个告警端点，说明 `OTEL_ENDPOINT` 无内置默认值；两页的链路表述从「含 quality」改为「HTTP → chat → provider，quality 暂未插桩」。**HELP.md**：源码运行补 `go run ./cmd/worker`、目录树补 `cmd/worker/`、span 层级去掉未插桩的 `quality.evaluate`。**API 规范**：`docs/03-api/01` §5.5 写明按方法/路径的读/写权限判定与两个只读 POST 例外；`03` 补告警 5 端点与 Worker `:9091/metrics` 契约；`06` 在头部加「实现现状」表，标明设计稿 `/admin/prompt/*` 未落地、列出实际 13 个 `/api/v1/prompts/*` 端点及权限（含 validate/render 为 `prompt:read`）。**其他文档**：`docs/01-architecture/05`、`docs/13-operations/02` 的「quality span 已接线」改为如实口径，`08` 调优清单改为「部分具备」，`05` 链路设计文档标注其 span 树为目标设计基线。未打包。

### 全局复查 A/B 组收口（2026-12-01）

- **A 组：rollback 文档口径纠正**：`internal/database/migrate.go:82-95` 实际按逆序读取并执行 `.down.sql` 真实回滚 DDL，再删除 `schema_migrations` 记录（CHANGELOG 已有「全量迁移→回滚 31 步→再迁移」实测）。此前 HELP.md / CHANGELOG / `docs/14-ai-development/06` 写成「只回退迁移记录、不回滚 DDL / 为有意设计」，与代码相反且可能误导 DBA，三处一并改为真实语义，并强调执行前必须备份演练。`rollback.sh` 版本切换脚本不回滚 schema 的表述保持不动。
- **B 组：写权限门控与只读 POST 语义修正**：后端 `authzTable` 新增 `suffix` 匹配字段，为只读语义的 `POST /prompts/validate`、`POST /prompts/templates/{id}/render` 单独登记 `prompt:read`，置于通用 `POST /prompts` 之前；`optimize`、`context/compress`、`alerts/evaluate` 因有落库/通知副作用仍要求写权限。前端 10 个管理页面（Provider、Model、Strategy、Privacy、DecisionDetail、Quality Profile、Alerts、Budget、Playground、Tools）的写按钮按 `can('*:write')` / `can('*:delete')` 门控，只读用户不再看到必 403 的按钮。新增 `web/tests/views/write-permission-guard.spec.ts` 13 个静态契约用例；后端 `authz_test.go` 补只读/写端点权限断言。文档同步 HELP.md、HelpApi.vue 与 `docs/03-api/01`。按用户偏好未打包。

### 断链文档与工程能力补齐（2026-12-01）

- **补两篇被引用的缺失文档**：新建 `docs/08-accounting/03-本地模型资源成本计算规范.md`（V1 本地 0 价口径、显式 0 价与无价的路由语义差异、账本落库、GPU 折算不实现理由）与 `docs/05-prompt/08-Prompt模板管理设计.md`（内置模板、版本机制、5 个端点与权限、变量提取、渲染失败语义、前端交互），消除 phase-03:29 / phase-06:29 的引用断链。另把 `docs/implementation/alerting-current-state.md` 与 `docs/01-architecture/技术依赖清单.md` 两处「建议产出」路径标注为计划产出。
- **Provider 多 Key 轮换：V1 范围结论**——不实现多 Key 并发池 / 401-429 自动换 Key。现状是「一个 Provider = 一条 `provider_credentials.api_key` = 一个 `iface.Credentials.APIKey` = 一个 Provider 级熔断器」，`0009` 唯一约束从数据模型锁死单 Key；`retry.Do` 无 Key 维度、`ErrAuthFailed` 明确不重试且有单测固化。真正实现需 15–20 个文件 + 新迁移/RLS + 25 种 Provider 配套回归 + 流式 chunk 边界 + Key 级熔断/成本归因，风险大于收益。V1 替代路径：429 同 Key 退避、多账号建多个 Provider 走 AUTO failover、单 Key 替换由 Provider PUT 提供。结论写入 `docs/14-ai-development/06` F3-2，phase-02 TASK-P02-003 该项勾选关闭；HELP、Provider 架构、API 规范、密钥管理规范同步标注 V1 口径。
- **前端自动化测试从零建立**：新增 `vitest@2.1.9` + `@vue/test-utils@2.4.6` + `jsdom@25.0.1`（与 Vite 5 同代，精确锁版本），`package.json` 加 `test` / `test:watch` 脚本，`vite.config.ts` 加 `test` 块（默认 node 环境、maxThreads 2）。首批 3 个测试文件共 69 个用例：prompts 模板 CRUD API 路径与内置 ID 透传（5）、ProviderTag 全 26 类标签/颜色与未知回退（57）、路由权限码映射含 sandbox:read 防回归（7）。`ci-frontend.yml` 在 Type-check 与 Build 之间加 `npm test` 强制门禁。测试文件置于 `web/tests/`（src 之外），不进入 type-check 与构建产物。

### 复查残留修复（2026-12-01）

- **内置模板详情/渲染 400**：`template_handler.go` 的 Get/Render/Update 强制 UUID 前置校验，而内置模板 ID 为 `builtin-system-refine` / `builtin-history-compress`，Service 层本已放行内置模板（Get/Render）或给出只读错误（Update）。移除 handler 层重复校验，统一由 Service 做权威判定；新增 handler 测试覆盖内置模板详情、渲染与非法 ID 400。
- **智能优化全局开关被请求级参数反转（真 bug）**：`prompt_engine.go` 规则优化成功后，若请求带 `IntelligentOptimize: true`，会把此前由全局开关强制置为 `false` 的 `cfg.IntelligentOptimize` 又覆盖回 `true`，导致 `MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER=false` 在请求显式开启时完全失效。现加 `!e.intelligentGloballyDisabled` 守卫。原单测用 nil executor + 仅断言 Skipped，删掉接线也会通过；改为注入计数 stub executor 并断言 `SkippedReason == disabled`，另补全局开启时 executor 必被调用的反向用例。
- **Prompt 模块启动日志误导**：`intelligent_optimizer_enabled` 此前记录 executor 是否注入，全局关闭时仍打印 `true`；改为记录实际生效的开关值。
- **ProviderTag 中文标签补齐**：`ProviderTag.vue` 的 `labelMap` 补 `ollama` / `openai` / `deepseek` / `openai_compatible` 四项，与完整 `colorMap` 对齐，页面不再显示英文 type 码。
- **文档过期回写**：OTel 从「未接线」改为「已接线」共 6 处（`docs/13-operations/06`、`13-operations/02`、`14-ai-development/06`）；HELP.md 修正 rollback 口径为「执行 down.sql 真实回滚 DDL 并删除迁移记录」、迁移号更新至 0048、补齐链路追踪与告警中心说明、「并发保护」统一为「全局并发闸门」；phase-01~06 加历史快照标注，phase-08 沙箱/Judge「不实现」改为历史取舍、phase-10 已完成项回写勾选。

### 配置与工程缺口治理（2026-12-01）

- **智能优化全局开关接线（F1-4 残留）**：`MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER=false` 此前只在 `/config/public` 展示，FAQ 却承诺可关闭智能改写。现由 `cmd/api` 经 `AuxPorts.IntelligentOptimizerEnabled` 注入 `PromptEngine.SetIntelligentOptimizerEnabled`，设 false 时无视租户规则与请求级开关强制跳过 LLM 智能改写；新增 2 个用例。FAQ 承诺生效。
- **死配置口径澄清**：`.env.example` 与 `docs/01-architecture/05` 明确标注 `CRYPTO_ENABLE_AT_REST`（加密由 MasterKey 决定、恒定开启）、`OLLAMA_*`（端点以 Provider 管理页落库配置为准）、`PASSWORD_PEPPER`（Argon2id 未叠加 pepper）、`STREAM_UPGRADE`（流中升格未实现）为 V1 预留无消费点，避免运维误判。OTel 在配置规范中由「未接线」改为「已接线」。
- **隐藏配置补全**：把代码/Compose 读取却未进模板的 `MOMELFLOW_WEB_DIST`、`GO_ENV`、`MODELFLOW_REGISTRY`、`GRAFANA_ADMIN_PASSWORD`、`MF_WAL_KEEP_DAYS`、`MOMELFLOW_BUDGET_REAP_INTERVAL` 补入 `.env.example` 与配置规范 §12.4。
- **集成测试不再静默跳过种子故障**：7 处「连上库却查不到种子就 Skip」改为 `t.Fatalf`（auth 内置角色、provider seed、路由策略等）；无 Postgres 时仍由 `openTestDB` 先行 Skip。CI 增加 Postgres 16 service + 迁移 + 幂等 seed_admin.sql，使 20+ 处 DB 集成测试在 CI 真正执行。
- **Worker 指标端点**：新增 `MOMELFLOW_WORKER_METRICS_ADDR`（默认 `:9091`，留空禁用），复用 `MOMELFLOW_METRICS_ENABLED` / `METRICS_TOKEN` 开关与 Bearer 鉴权；`cmd/worker` 暴露 `/metrics` 与 `/health`，Prometheus `modelflow-worker` target 启用，compose/Dockerfile 同步暴露 9091。新增 4 个端点/鉴权用例。

### 功能补全（2026-12-01）

- **Prompt 模板管理前端补齐**：后端已有模板 CRUD 与渲染端点，但前端仅有 `listTemplates` / `renderTemplate`，创建、详情、更新三个端点无调用入口。新增 `web/src/api/modules/prompts.ts` 的 `createTemplate` / `getTemplate` / `updateTemplate` 与 `web/src/types/api.ts` 的 `TemplateDetail` / `TemplateVersion` / `TemplateInput` 类型；新增「Prompt 工程 → Prompt 模板」管理页（列表、新建/编辑弹窗、详情抽屉展示版本历史），内置模板只读、写操作需 `prompt:write`，variables 留空时由后端从 `{{var}}` 自动提取。路由 `/prompt/templates`、菜单高亮、工具箱跳转提示、HELP.md 3.5.1/功能表/端点清单、前端帮助页功能清单同步。模板无后端删除端点，页面不提供删除按钮。

### 缺陷修复（2026-12-01）

- **沙箱作业权限码错配**：`web/src/router/index.ts` 与 `web/src/layouts/MainLayout.vue` 中「沙箱作业」页此前用 `quality:read` 做路由守卫与菜单显示，而后端 `authzTable` 对 `/api/v1/sandbox/jobs` 要求 `sandbox:read`。内置 operator 角色同时持有两码故未暴露，但自定义角色若只授 `quality:read`，会出现「菜单可见、进入后接口 403」。已统一为后端权威码 `sandbox:read`，与 `docs/09-frontend/02` 权限矩阵一致。前端构建与类型检查通过。

### 文档补全（2026-12-01）

- 补齐 `docs/04-provider/17`–`22` 六份新 Provider 接入规范（火山按量、硅基流动、Gemini、xAI、OpenRouter、小米 MiMo），消除 `docs/03-api/04` 与 `docs/15-user-guide/04` 的引用断链；CHANGELOG/README 同步记录 6 个新 Provider。

### 中低梯队调优（2026-12-01，按 `docs/13-operations/08-系统调优清单.md` 执行）

- **OTel 链路追踪接线**：vendor 无 OTel SDK 且需保持 `-mod=vendor` 离线构建，新增零依赖手写 `internal/observability/tracing`（W3C `traceparent` 解析/注入、头部稳定采样、批量 OTLP/HTTP JSON exporter 对接 Tempo 4318）。`MOMELFLOW_OTEL_ENABLED` 由预留配置变为真实生效：网关中间件开 root span，chat 主链路、Provider 执行层与统一质量评估点埋子 span，高基数 request_id 只做 span attribute 不进指标标签；tracer 为 nil 时全链路零开销。校验采样率 ∈ [0,1]、启用时端点必填；新增 7 个测试（端点归一化、traceparent、采样边界、nil 零开销、OTLP 输出与父子传播、中间件开关）。
- **成本 / 质量告警**：新增迁移 `0048_alerting`（`alert_rules` / `alert_events` 两表 + 租户 RLS + operator/viewer 权限播种）与 `internal/alert` 模块。5 类规则（预算阈值、成本突增、Provider 健康、缓存命中率异常、路由误判率）由 API 进程后台 ticker 评估（数据源窄接口注入：预算/成本查 DB、Provider 快照来自 Manager、命中率与误判率读进程内 metrics），带冷却期去重；Webhook 通知经 Outbox + 新增 `TaskNotifyWebhook` 由 Worker 异步投递（5 次退避后进死信）。管理端点 `GET/POST/DELETE /api/v1/alerts/rules`、`GET /api/v1/alerts/events`、`POST /api/v1/alerts/evaluate`，前端新增「成本与预算 → 告警中心」页（规则 CRUD + 事件列表 + 立即评估）。`MOMELFLOW_ALERT_*` 默认关闭，启用时幂等播种 3 条保守默认规则。新增评估器/Webhook/Worker handler 测试。
- **Worker 进 Windows 一键包**：`scripts/package-win.sh` 增编第 4 个 exe `modelflow-worker.exe`；`cmd/launcher` 随 API 一并拉起 Worker（复用 DB/密钥环境变量、日志汇入 `launcher.log`，旧包缺失 worker 时降级为警告），保留子进程句柄并在回车/Ctrl+C 退出时 `Kill()+Wait()` 一并停止。新增子进程生命周期测试。README/HELP/包内 README/FAQ/前端帮助页全部从「不含 worker」改为「随启动器启动」。
- 文档同步：`docs/01-architecture/05`（OTel 与告警配置）、`docs/HELP.md`、`docs/15-user-guide/10`（FAQ Q14/Q20）、前端 HelpApi/HelpIndex、`deployments/.env.example`、`docs/13-operations/08`（三项标记已具备）、包内 README、本条。

### 高梯队调优（2026-12-01，按 `docs/13-operations/08-系统调优清单.md` 执行）

- **精确响应缓存**：新增迁移 `0046_response_cache_entries`，网关 `ChatService` 在 `ChatCompletion` / `ChatCompletionStream` 入口做归一化请求（prompt + 实际模型 + 采样参数 + 流式选项）的 sha256 key 查询，命中直接回放非流式响应或完整 SSE 帧序列（含 usage 帧），**跳过预算预留 / 调用记录 / 账本写入**（缓存命中零 token 成本）。按租户显式隔离，工具调用与空消息不缓存，`metadata.modelflow_cache=false` 可单次跳过；`MOMELFLOW_RESPONSE_CACHE_ENABLED`（默认 false）与 `MOMELFLOW_RESPONSE_CACHE_TTL`（默认 10m）控制。缓存查询/写回异常一律降级为未命中，不影响主链路。新增 `modelflow_response_cache_hits_total` / `misses_total` 指标与 5 个应用层用例（命中短路、租户隔离、metadata 跳过、流式回放、key 稳定性）。
- **Provider 出站重试退避 + jitter**：新增 `internal/provider/retry` 统一执行器（指数退避 + full jitter、`Retry-After` delta-seconds/HTTP-date 解析、按剩余 ctx deadline 截断、可取消 timer）。OpenAI 兼容与 Anthropic 原生适配器在拿到 200 响应前重试；401/403/404/402/预算错误不重试，429/超时/连接错误重试；流式只在 HTTP 握手阶段重试，不重复已输出 chunk。配置 `MOMELFLOW_PROVIDER_RETRY_MAX_ATTEMPTS`（默认 2）、`BASE_DELAY`（200ms）、`MAX_DELAY`（5s）。`AppError.Retryable` 未直接复用（`ErrProviderUnavailable` 默认值与设计冲突）。新增执行器单测与真实适配器 + mock 429 用例。
- **全局并发闸门**：网关在认证/审计之后、令牌桶之前插入 `WithConcurrencyGate`；`MOMELFLOW_SERVER_MAX_CONCURRENT_REQUESTS`（默认 0=禁用）与 `QUEUE_TIMEOUT`（默认 2s）控制。超限返回 503 + `Retry-After: 1`，错误体按 OpenAI / Anthropic 协议输出；`/health`、`/ready`、`/metrics`、公开配置端点直通。新增 `modelflow_concurrency_gate_inflight` / `rejected_total` 指标与 5 个中间件用例。
- 文档同步：`docs/HELP.md`（4.2.2 可靠性与缓存行为）、`docs/01-architecture/05`、前端 HelpApi/HelpIndex、`deployments/.env.example`、`docs/13-operations/08`（细批次与状态）、CHANGELOG 本条。

### 中梯队调优（2026-12-01，按 `docs/13-operations/08-系统调优清单.md` 执行，依赖高梯队）

- **路由误判可观测闭环**：新增迁移 `0047_route_decision_observability`——`router_decisions` 增加 `task_score` / `task_confidence` / `confidence_level` / `signal_count` / `signals JSONB` 与 M2 预留的 `bandit_mode` / `bandit_score`，新建 `route_decision_feedback`（带租户 RLS 与索引）。此前复杂度评分/置信度只拼在 `decision_reason` 文本和 slog 里，现结构化落库，可按时间/租户/复杂度聚合。新增 `POST /api/v1/routing/decisions/{id}/correction`（上报纠正：`model_switch` / `request_retry` / `prompt_change` / `manual_review`）与 `GET /api/v1/routing/decisions/corrections`（仅前两者计入误判率），决策列表新增 `request_id`（业务 ID 双形态匹配）与 `complexity` 过滤。新增 `modelflow_routing_decision_task_score`、`..._confidence` 直方图与 `modelflow_routing_corrections_total` 计数器（低基标签，request_id 只进 DB/日志）。管理后台「路由决策日志」页新增误判率概览与任务评分/置信度列，详情页展示信号明细并可标记纠正。含结构化落库、request_id 追溯条件、指标注册用例。
- **路由在线学习（UCB 探索-利用）**：新增 `MOMELFLOW_ROUTER_LEARNING_*` 配置段（默认关闭），`algorithm/bandit.go` 提供联合奖励（质量/成本/延迟归一化）与 UCB 纯函数，`service.RoutingService.applyLearning` 在确定性评分与硬升云之后按探索概率重排——静态质量分仍是冷启动先验，样本量达标后才允许偏离；未达标的新模型给满额探索加分以获得试探流量，探索加分上限 `min(explore_ratio*100, 25)` 防止成本失控；`locked_models` 命中即直通（`bandit_mode=locked`），硬升云任务跳过探索。统计量复用既有 `stats_repo`（成功率/延迟/样本数）与质量回灌，不引入进程内累积状态。每次决策的 `bandit_mode` / `bandit_score` 写入 `router_decisions` 并进入结构化日志，可解释、可回滚；关闭开关后按原确定性排序。新增 `modelflow_routing_bandit_explorations_total` 指标与冷启动试探、锁定直通、加分上界、探索比例、服务层开关/标记用例。
- 文档同步：`docs/HELP.md`（4.2.2 + 管理接口「路由决策与反馈」）、`docs/03-api/05`、`docs/01-architecture/05`（10.3）、`deployments/.env.example`、前端 HelpApi/HelpIndex、`docs/13-operations/08`（两项标记已具备 + 细批次）、本条。

### 变更
- **站点功能与帮助文档全量一致性校对（2026-11-30）**：以代码为事实源逐层比对前端路由/页面、后端 90+ 端点、20 种 Provider、配置项与帮助文档，修正以下不一致：①一键包不含 worker（结算补偿/画像重算/沙箱依赖 worker）在 README、HELP 快速开始、前端 HelpIndex、包内 README.txt 补齐提示；②OTel/PasswordPepper/AllowAnonymousRead/StreamUpgrade 等"绑定但无消费点"配置在 `docs/01-architecture/05`、`docs/13-operations/06` 标注为 V1 预留，删除"开启即可上报 Tempo"的过期表述；③`PRECISE_TOKENIZER` 为设计枚举、当前不产出，在 HELP/HelpIndex/成本指南/CHANGELOG 历史条目加注；④质量评估自动执行补 `MOMELFLOW_FEATURE_QUALITY_ENGINE=false` 开关与 `/v1/messages` 同链路说明；⑤图片输入实际不支持，能力标签 `supports_images` 明确仅用于路由过滤、图片块降级为文本；⑥HelpApi `/v1/models` 示例对齐真实字段（`name`/`modelflow_*`，原误用 `display_name`）；⑦连接测试超时 30s（原写 60s，实为探测间隔）；⑧HelpIndex features 5→10 个开关；⑨HELP 4.3 管理接口补全路由/质量/审计/沙箱/预算/成本等分组；⑩`docs/03-api/04`、`05` 设计文档补"实际路径无 `/admin` 中间段"的实现状态说明。另修正 `internal/router/types/types.go` 三处"Score/Confidence 暂不参与路由"的过期注释。Go build/test 与前端 type-check/build 通过。按用户偏好未打包。

### 新增
- **流式 `stream_options.include_usage`**：`POST /v1/chat/completions` 请求加 `"stream_options":{"include_usage":true}` 时，网关在正文帧之后、`data: [DONE]` 之前追加一个 `choices:[]` 的独立 usage 帧（`prompt_tokens`/`completion_tokens`/`total_tokens`），数值与 `usage_ledger` 账本同口径；上游不报用量时回退估算。未开启时行为不变。`ChatRequest` 新增 `StreamOptions`、`ChatChunk` 新增 `Usage *Usage`（omitempty，普通帧不输出 usage 字段）；AUTO 与非 AUTO 两条流式路径均已覆盖，DEV 模拟服务同步。同时修正 Anthropic 兼容端点：`POST /v1/messages` 强制开启内部 include_usage，`message_delta.usage` 从独立 usage 帧采集真实计数，不再恒为 0。`iface.go`、`app/chat_service.go`、`gateway/handler/anthropic_handler.go`、`gateway/service/chat_service.go` 已改；新增应用层 3 个用例（含开关、真实与估算计数）与网关层 3 个用例（帧顺序/choices 为空、默认无 usage、Anthropic usage 传递）。文档同步 `docs/03-api/02`、`docs/03-api/10`、HELP.md 与前端 HelpApi.vue。按用户偏好未打包。
- **Windows 一键包**（2026-11-30，含 0041–0044 全部 Provider）：`release/win-launcher/modelflow-win-1.0.0.zip`，SHA-256 `1a56fdd2383625a6c6260e96c080f8816e61028c268045ae5c49c86a7d7cfc8a`，8.7M。包内 89 个 SQL（至 0044，含 Anthropic/千帆/混元迁移），`modelflow-api.exe` / `modelflow-migrate.exe` / `modelflow-start.exe` 均为有效 PE（`4d 5a`），api.exe 含 `anthropic_payg` / `baidu_payg` / `baidu_token_plan` / `hunyuan_payg` / `hunyuan_token_plan` 关键标记。
- **Provider 支持 Anthropic 官方 API 按量付费**：新增 `anthropic_payg`（`sk-ant-` Key，默认端点 `https://api.anthropic.com/v1`），是首个**出站不走 OpenAI 兼容协议**的云 Provider。`internal/provider/adapter/anthropicpayg` 独立实现 `iface.Provider` 四方法：原生 `POST /v1/messages` + `x-api-key` + `anthropic-version: 2023-06-01`；系统消息提升顶层 `system`、连续同角色合并、工具转 `input_schema`、`tool_choice` 映射、`required`→`any`、不发送 `thinking`；响应 `content.text` 拼接、`tool_use` 文本化降级、`stop_reason` 映射 OpenAI 风格 finish reason；`cache_read_input_tokens` 记入 `cached_tokens` 且写入/读取均计入 `input_tokens` 以适配成本公式；SSE 解析 `message_start`/`text_delta`/`message_delta`/`message_stop` 并输出累计 Token。模型同步优先 `GET /v1/models`（分页），失败回退内置 17 款 Claude 目录（`claude-sonnet-5-5`/`claude-opus-5-5`/`claude-haiku-5-5` 等，已剔除 2026-11-30 退役的 `claude-sonnet-4-5-20250929`）；健康检查用极小 `/messages`，4xx 视为鉴权有效。迁移 0044 扩展 CHECK 约束；管理页/ProviderTag/前端类型/帮助页同步。新建 `docs/04-provider/16-Anthropic官方API接入规范.md`，同步 HELP、03-api/03/04/10、04-provider/01、09-frontend/01、15-user-guide/04/10、01-architecture/02、README 与前端帮助页；澄清“出站统一 OpenAI 兼容”的过期表述——入站 `POST /v1/messages` 兼容层与出站 `anthropic_payg` 是两个方向。含请求转换/工具映射/Execute/SSE/健康探测/模型同步回退单测；`go build ./...`、相关包 `go test`、前端类型检查与构建通过。已打包（见本文件顶部 Windows 一键包条目）。
- **Provider 支持百度千帆与腾讯混元各两种计费方式**：新增 `baidu_payg`（千帆通用 Key，`https://qianfan.baidubce.com/v2`）、`baidu_token_plan`（订阅专属 Key，企业版 `https://qianfan.baidubce.com/v2/tokenplan/team`；个人版/福利包手填 `/v2`）、`hunyuan_payg`（TokenHub Key，`https://tokenhub.tencentmaas.com/v1`，新加坡站手填 `tokenhub-intl`）、`hunyuan_token_plan`（`sk-tp-` Key，`https://tokenhub.tencentmaas.com/plan/v3`）四种类型，均走 OpenAI 兼容出站，Anthropic 客户端继续使用网关 `POST /v1/messages`。内置目录：千帆按量 15 款 / Token Plan 12 款（`ernie-5.5-flash-preview`、`deepseek-v4.1-flash-1017`、`glm-5.3` 等），混元按量 8 款（Hy4 Flash/Hy4/Hy3/角色/翻译）/ Token Plan 4 款（含 `tc-code-latest` Auto）。`baiduplan` 对仅支持开启思考的模型删除不兼容的 `thinking:disabled`，并为 ERNIE 旗舰/Light DT 补 `reasoning_effort:low`；`hunyuanplan` 复用通用 `thinking:disabled` 控制。两者均用极小 chat 探测 + 内置目录同步。迁移 0043 扩展 CHECK 约束，管理页自动带出端点、Key 提示与订阅条款提醒。文档新建 `docs/04-provider/14`、`15`，同步 HELP、03-api/03/04、04-provider/01、09-frontend/01、15-user-guide/04、01-architecture/02、README 与前端帮助页。含默认端点/工厂注册/chat 探测/内置目录/请求体改写单测；全量 `go build ./...` 通过，`go test ./...` 除 Worker 队列 3 个本地测试库残留任务导致的集成用例（`TestClaimSkipLocked` / `TestFailRescheduleAndDead` / `TestCompensationEndToEnd`，与本次改动无关）外全部通过；前端类型检查/构建通过。按用户偏好未打包。
- **Provider 支持 Kimi 与 MiniMax 各两种计费方式**：新增 `kimi_payg`（开放平台按量，`api.moonshot.cn/v1`，模型带 `kimi-` 前缀）、`kimi_coding_plan`（Code 会员订阅，`api.kimi.com/coding/v1`，模型无前缀）、`minimax_payg`（按量，`sk-api-` Key）、`minimax_m_plan`（M Plan 订阅，`sk-cp-` Key，端点主机同按量但计费身份不同）四种类型，共用 OpenAI 兼容协议，Anthropic 客户端走网关 `POST /v1/messages`。内置模型目录：Kimi 按量 6 款（`kimi-k3.1-pro` 等）/ Code 会员 2 款（`k3.1-pro` 等），MiniMax 按量 6 款（`MiniMax-M3.1-Flash` 等）/ M Plan 2 款。`kimiplan` 适配器移除 K3 系列固定参数（temperature/top_p/n）与不支持的 `thinking`；`minimaxplan` 把 `thinking:disabled` 改写为 `adaptive`（M3.1-Flash 传 disabled 会 400）、`max_tokens` 改名为 `max_completion_tokens`。四类型均用 chat 探测 + 内置目录同步。迁移 0042 放宽 CHECK 约束，管理页自动带出端点与 Key 提示。文档新建 `docs/04-provider/12`、`13`，同步 HELP、03-api/03/04、04-provider/01、09-frontend/01、15-user-guide/04/10、01-architecture/02、README、前端帮助页。含默认端点/工厂注册/chat 探测/内置目录/请求体改写单测；全量 Go build/test、前端类型检查/构建通过。按用户偏好未打包。
- **Provider 支持智谱 GLM 按量付费与 Coding Plan**：新增 `glm_payg`（开放平台标准 API，按 Token 后付费，端点 `https://open.bigmodel.cn/api/paas/v4`）与 `glm_coding_plan`（订阅套餐，套餐专属 Key，端点 `https://open.bigmodel.cn/api/coding/paas/v4`）两种类型，共用 `glmplan` 适配器与 OpenAI 兼容协议；两者 Key/端点互不通用，也不与火山/百炼混用。出站统一走 OpenAI 兼容端点，Anthropic 客户端通过既有网关 `POST /v1/messages`（`x-api-key`）接入，无需在 Provider 侧配置 `/api/anthropic`。内置 GLM 模型目录：按量目录含 `glm-5.3/5.2/5.1/5/4.7/4.6/4.5` 等文本模型（GLM-5.4 标准 API 未开放故不含），Coding Plan 目录含 `glm-5.4/5.3/5.3-flash`；连接测试用极小 chat 探测鉴权，模型同步不发 `/models` 请求。迁移 0041 放宽 `provider_configs.provider_type` CHECK 约束，`base_url` 留空自动带出端点。管理页/ProviderTag/前端类型/帮助页同步；文档 `docs/04-provider/11-智谱GLM按量与Coding Plan接入规范.md`、`docs/HELP.md`、`docs/03-api/03`、`docs/03-api/04`、`docs/04-provider/01`、`docs/15-user-guide/04/10`、`README.md` 同步。含默认端点/工厂注册/chat 探测/内置目录/推理模型关闭思考单测；全量 Go build/test、前端类型检查/构建通过。按用户偏好未打包。
- **模型价格兼容每 1M 报价与缓存命中价**：内部价格口径保持「每 1K Token」不变，管理页「价格」抽屉新增「每 1M / 每 1K」单位切换（默认每 1M），厂商官网报多少填多少，提交时自动换算；API 侧 `POST /api/v1/models/{id}/prices` 接受 `price_unit:"1m"`（作用于 `*_per_1k` 字段）与 `input_price_per_1m` / `output_price_per_1m` / `cached_price_per_1m` 专用字段，响应仍返回内部每 1K 口径。只做数量级换算，不做币种换算。
- **缓存命中独立计费**：`model_price_versions` 新增可空 `cached_price_per_1k`（NULL=未配置，计费回退输入价；显式 0=缓存免费），`usage_ledger` 新增 `cached_tokens`（上游 `prompt_tokens_details.cached_tokens` / 顶层 `cached_tokens` / Anthropic 风格 `cache_read_input_tokens`，非流式与 SSE 均采集，为 `input_tokens` 子集）。`ComputeWithCache` 按「普通输入 + 缓存输入 + 输出」核算，缓存费用并入 `input_cost`，预算汇总/账本口径不变；迁移 0040。UI 历史价格、Usage 明细与帮助页同步；单测覆盖单位换算、缓存计费与上游 usage 解析。全量 Go build/test（除既有 Worker 队列集成用例受本地测试库任务数据干扰外）与前端类型检查/构建通过。按用户偏好未打包。
- **Provider 支持阿里云百炼 Coding Plan 与按量付费**：新增 `aliyun_coding_plan`（固定月费、套餐专属 `sk-sp-` Key、端点 `https://coding.dashscope.aliyuncs.com/v1`）与 `aliyun_payg`（后付费、`sk-` Key、默认端点 `https://dashscope.aliyuncs.com/compatible-mode/v1`，其他地域手填）两种类型，与既有 `aliyun_token_plan` 共用 `aliyunplan` 适配器与百炼 `enable_thinking:false` 改写；Coding Plan 网关通常无 `/models`，健康探测改用极小 chat 请求避免误报 401，模型需手工注册。迁移 0039 放宽 `provider_configs.provider_type` CHECK 约束，创建时 `base_url` 留空自动带出默认端点。管理页/ProviderTag/帮助页新增选项与提示；文档 `docs/04-provider/10-阿里云百炼Coding Plan与按量付费接入规范.md`、`docs/HELP.md`、`docs/03-api/03`、`docs/03-api/04`、`docs/04-provider/01`、`docs/09-frontend/01`、`docs/15-user-guide/04`、`docs/15-user-guide/10`、`docs/01-architecture/02` 同步。含默认端点/三类型工厂注册/请求体改写/Coding Plan chat 探测单测。按用户偏好未打包。
- **Anthropic Messages API 兼容端点 `POST /v1/messages`**：Claude Code / Anthropic SDK 可直接接入。网关层新增 `internal/gateway/anthropic` 协议转换包（system 顶层、content 文本块数组、tools/input_schema→OpenAI function、tool_choice 映射、tool_use/tool_result 文本化降级、Anthropic 错误信封），新增 `AnthropicHandler` 支持非流式与 Anthropic SSE 事件序列（message_start/content_block_*/message_delta/message_stop），复用同一 ChatService（AUTO 路由/预算/审计/failover 不变，`/v1/chat/completions` 不受影响）。认证新增 `x-api-key` 头支持（Bearer 优先，审计识别 mf_ 前缀）。文档：`docs/03-api/10-Anthropic兼容接口规范.md`、`docs/03-api/01`、`HELP.md`。已实测：非流式/流式/tools/错误格式/x-api-key 与 Bearer 均正常。按用户偏好未打包。

### 修复
- **MiniMax 强制思考适配缺陷**：上一版 `minimaxplan` 对所有模型一律把 `thinking:disabled` 改写为 `adaptive`，虽避免了 M3.1-Flash 的 400，却误伤了 `MiniMax-M3`/M2.x——官方这些模型接受 `disabled` 跳过思考，正是小 token 预算下避免空输出的手段，统一改 `adaptive` 会重新引入空内容。现按模型区分：仅 `M3.1-Flash`（强制思考）把 `disabled`→`adaptive`、`reasoning_effort:none`→`low`；其他模型保留 `disabled`。另外让通用 `openai_compatible` 的健康探测请求也经过请求体 mutator，使 MiniMax 已弃用的 `max_tokens` 在探测请求里同样改名为 `max_completion_tokens`，避免探测误判；`max_completion_tokens` 若由调用方显式提供则不覆盖。回归测试覆盖 Flash 改写 / M3 保留 disabled / none 兜底 / 探测请求改名；`go build ./...` 与核心包 `go test` 全绿。文档 `docs/04-provider/13`、`docs/03-api/04` 同步。按用户偏好未打包。
- **复杂度等级被结构化 Prompt 改写误抬（trivial→simple）**：AUTO 请求开启五段式改写后，改写器注入的"代码块/代码实现/必须/不得"等模板词命中 `codeSignals`/`constraintSignals`，把"你是谁""用 Go 写令牌桶限流器"等从 `trivial(signals=0)` 误抬为 `simple(signals=1)` 并拉高置信度，决策详情显示失真。现让复杂度分析（`AnalyzeComplexity`、`ClassifyCodeTask`、输入 Token 估算）改用**改写前原文**：入口在改写前经 context 注入原始消息，`RoutingInput` 新增 `AnalysisMessages` 字段，为空时自动回退到 `Messages`（显式模型/未开启改写/直接调用均兼容）；改写后文本仍用于真实模型调用与成本预估，二者口径分离。路由结论本就未变（simple 仍走本地、complex 仍经 `code_task` 升云），本次只修正标签与置信度显示。回归测试：`routing_service` 断言有原文时按原文判 trivial、无原文时回退按改写文本判 simple；`structured_prompt_rewriter` 断言 `AnalysisMessages` 为原文且入参不被篡改。文档 `docs/06-router/02`、`docs/HELP.md` 同步。未打包。
- **火山 Agent/Coding Plan「从 Provider 同步」拉不到模型**：同一套餐网关不实现 `GET /models`，同步因此返回空列表。在 `internal/provider/types/plan_catalog.go` 内置官方文档的文本生成模型目录（`VolcPlanModels()`，含 `ark-code-latest`、deepseek-v4.1-flash/economy、glm-5.4、kimi-k3.1-pro 等 15 个模型，能力标签按保守口径），`openai_compatible.Adapter.ListModels()` 对配置了静态目录的 Plan 适配器、以及 base_url 命中 `/api/plan/v3`/`/api/coding/v3` 的 `openai_compatible` 记录（含已创建、类型不可改的记录）直接返回目录副本、不发上游请求；普通 OpenAI 兼容服务仍走 `GET /models`。官方上新未收录的模型可手工注册。回归测试：Plan 列举走内置目录、通用 URL 兜底返回目录、不发 `/models` 请求。`docs/04-provider/08`、`HELP.md`、HelpIndex/HelpTroubleshooting 同步。按用户偏好未打包。
- **火山 Agent/Coding Plan 连接测试误报 401（`Required authenticated query context is missing`）**：根因是通用 OpenAI 兼容适配器的健康检查固定打 `GET /models`，而火山订阅套餐网关不实现该路径（宝塔面板等工具踩过同一坑），返回误导性的 401。给 `openai_compatible.Adapter` 增加可选 `HealthProbeConfig`：Plan 适配器改用 `POST /chat/completions` 发 `max_tokens:1` 极小请求验证鉴权；非 401 的 4xx（如探测模型 `ark-code-latest` 在该套餐不可用）视为凭据有效、判健康，5xx 才降级，401 仍是真正的鉴权失败。增加 URL 兜底：base_url 含 `/api/plan/v3` 或 `/api/coding/v3` 的 `openai_compatible` Provider（含已创建、类型不可改的记录）同样自动走 chat 探测，升级重启后生效。含回归测试：Plan 探测走 chat、真 401 仍判 degraded、通用适配器仍走 `/models`。`go test ./internal/provider/...` 与 `go build ./...` 通过；文档 `docs/04-provider/08`、`HELP.md` 与帮助页排错同步。已打包进 v1.0.0 累积更新包。

### 文档
- **README 写明版本与本次改动**：根 `README.md` 顶部标注当前版本 1.0.0（以 `VERSION` 为准）、最新构建 2026-11-28 与本次包 SHA-256，并新增「本次更新」小节按新增 Provider / 路由 Prompt / 界面质量 / 运维安全四组列出本次累积改动；一键包 `scripts/launcher-README.txt` 模板同步版本与改动摘要。已重新打包，包内 README 含版本与改动摘要。
- **Windows 一键包**（2026-11-28 09:23，含连接测试修复）：`release/win-launcher/modelflow-win-1.0.0.zip`（v1.0.0 累积更新），SHA-256 `b6f5145940a5f3428da5393f498d6e20f713681f9d7ba987bcc848d018b005bc`。153 个条目、77 个 SQL（至 0038）、3 个 exe 均为有效 PE（`4d 5a`），api.exe 含本次修复标记 `ark-code-latest` / `/api/plan/v3` / `chat/completions` 及 `volc_agent_plan` / `volc_coding_plan` / `aliyun_token_plan` / `APIKEY_DELETED`，web/dist 含订阅套餐帮助文案与排错说明。包内 README 含版本与改动摘要。
- **文档审计中/轻微项补齐**：继续按实现现状清理剩余过期表述。① 旧模型名统一：`03-api/04/05`、`04-provider/02`、`phase-02-Provider/README`、`15-user-guide/01`、`external-verification-guide` 的 `qwen2.5:7b`/`llama3.1:8b`/`qwen2.5:14b`/`mock-chat` 改为 `qwen3.5:9b` 等真实口径（保留三处解释旧模型已归档的历史说明）；② 后续项残留：`15-user-guide/10` 的 sandbox / 净收益 / RBAC 说法按实现改正，`14-ai-development/06` 新增 5.7 节记录 0035–0038 追加交付；③ 口径修正：`HELP.md` 迁移改为 0001-0038，`10-security/06` RLS 表数改为合计 26 张（0021 的 16 + 0022/23/24 各 1 + 0031 的 7）；④ `phase-09/README` 补当前 29 路由说明，09-frontend/01/02 与 06-router/07 的权限码统一为 `router:read`/`audit:read`/`dashboard:read` 等真实清单，路由名 `DecisionList`/`DecisionDetail`，两处不存在的 `known-issues.md` 引用改指向实际文档；⑤ 适配器目录树补 `volcplan`/`aliyunplan`，`02-database/01` 与 `11-testing/07` 示例更新为四级复杂度。仅改 Markdown，未打包。
- **文档审计高优先级 1–6 项补齐**：按实现现状修正技术规范与用户指南的过期表述。① Provider 类型清单补 `volc_agent_plan` / `volc_coding_plan` / `aliyun_token_plan`（`03-api/04`、`03-api/03`、`04-provider/01`、`09-frontend/01`），含默认端点与套餐 Key 不可混用；② `15-user-guide/10` Q14/Q20 把 worker "占位心跳"改为真实任务消费者（Outbox/Saga 补偿、质量画像重算、沙箱作业）并说明一键包未含 worker 的原因；③ 复杂度统一为 `trivial/simple/medium/complex`（80/200/500/1500），策略 PUT 只生成 draft、须 publish 才生效（`15-user-guide/03/07`、`06-router/01/02`、`03-api/05`）；④ API Key 永久删除 `DELETE /api/v1/api-keys/{id}/permanent` 与 `APIKEY_DELETED` 写入 6 处文档；⑤ 质量引擎改为六维加权评分 + Judge 默认关可开启 + 三页/沙箱作业页（`15-user-guide/06`、`07-quality/01`）；⑥ `15-user-guide/05` 主链路结构化五段式改写（仅 AUTO、失败降级、显式模型不动）。仅改 Markdown，未打包。
- **订阅套餐 Provider 文档补全**：`HELP.md`、`15-user-guide/04-Provider与模型接入.md`、`15-user-guide/10-错误码与FAQ.md` 与站内帮助页同步补充 `volc_agent_plan` / `volc_coding_plan` / `aliyun_token_plan` 三种类型：默认端点、套餐专属 Key 与按量 Key 不可混用、订阅前置条件、模型注册（火山 `ark-code-latest` / 百炼支持列表）、订阅套餐价格按 0、推理控制差异、合规提醒、连接测试 degraded 与 401/403/429 排错；站点帮助新增 Provider 类型速查与套餐配置示例。按用户要求未打包。
- **站点帮助文档按实际实现重写补全**：三个帮助页从源码逐页核对后重写。`HelpIndex` 新增 25 个功能路由的完整地图（含隐藏的决策详情与个人档案）、21 组页面字段说明、AUTO 路由/能力标签/质量回灌/成本预算等核心数据流、6 步典型工作流与 6 组状态字典；`HelpApi` 补齐 Provider/模型/路由/Prompt/质量/沙箱/成本/预算/审计/系统/权限租户等 12 组管理端点、错误码表、OpenAI 兼容参数与请求链路示例；`HelpTroubleshooting` 补上 model_not_found、空输出、路由判断、启动种子、质量与沙箱无数据、日志与 request_id 链路自检等真实故障定位步骤。同步修正过时描述：模型删除自动归档/恢复、四级复杂度与策略版本发布、Provider API Key 非 ollama 才必填、演练参数以页面为准、API Key 无过期时间、预算字段语义、/v1/models 生产返回真实注册表。类型检查与构建通过；按用户要求未打包。

### 界面
- **质量页模型 ID 改为可读名称**：质量评估记录 / 模型质量表现 / 模型质量画像三个页面此前直接展示注册表 UUID，无法辨认是哪个模型。新增共用 `useModelNames`（一次加载全量含归档模型并缓存）与 `ModelRef` 组件（展示名为主、外部模型 ID + 短 UUID 为辅，悬浮提示含完整信息）；三个页面的表格、详情抽屉与筛选框统一改为按名称 / 外部 ID / UUID 搜索，未命中映射时回退短 UUID。类型检查与构建通过；按用户要求未打包。
- **Windows 一键包**（2026-11-27 10:46）：`release/win-launcher/modelflow-win-1.0.0.zip`，SHA-256 `54914ad533a54c3c78903554d86f1d9c167de8a0d376ef5cb1e418a9d7a07bec`。73 个 SQL（36 对迁移 + seed），3 个 exe 均为有效 PE（`4d 5a`），校验到新帮助界面文案、`api-keys/{id}/permanent` 路由、`APIKEY_DELETED` 事件与既有代码标记。
- **帮助文档简洁化与界面美化**：新增共用外壳 `HelpShell.vue`（渐变头图 + 三页标签导航、吸顶可搜索目录、滚动自动高亮、回到顶部、统一标题/表格/代码块样式）与 `HelpCode.vue`（深色代码块、语言标签、一键复制，远程 HTTP 下降级到 `execCommand`）。三个帮助页改为渐进式呈现：`HelpIndex` 用卡片式功能地图替代 25 行大表，概念折叠、字段速查支持全文搜索，状态字典改为键值卡片；`HelpApi` 把认证与示例拆成标签页，管理接口清单可搜索，错误码与参数表压缩；`HelpTroubleshooting` 新增 9 张症状速查卡片可点击跳转，仅保留定位步骤与可复制 SQL。保留全部关键信息但默认折叠，减少首屏信息量；`vue-tsc --noEmit` 与 `npm run build` 通过，按用户要求未打包。

### 安全性
- 口令哈希切换为 Argon2id（默认 64MiB/t=3/p=2，PHC 自带盐与参数）；历史 bcrypt 哈希登录兼容并静默升级，新增 `scripts/gen-password-hash` 与三个 `MOMELFLOW_AUTH_PASSWORD_ARGON2_*` 配置项。

### 修复
- **侧边菜单折叠动画不顺畅**：Element Plus 折叠时把 title 的 `<span>` 直接设为 `width:0 / visibility:hidden`（瞬间生效），而侧栏宽度有 0.2s 过渡，导致文字一直显示到最后一刻才突然消失。改为用 `max-width + opacity` 过渡并与侧栏 0.2s 同步：展开态 `max-width:200px/opacity:1`，折叠态 `max-width:0/opacity:0`，覆盖 EP 的瞬间隐藏规则。品牌名由 `v-if` 瞬间切换改为 full/mini 两态交叉淡入淡出。类型检查与构建通过。
- **决策详情页无法返回列表**：详情页是 `meta.hidden` 路由，侧边栏不高亮「路由决策」，此前页面也没有返回入口，看完详情只能靠浏览器后退。在 PageHeader 增加「返回决策列表」按钮：上一跳为列表时 `router.back()` 保留筛选/分页状态，否则回退到 `DecisionList`；按钮放在 `v-if="decision"` 外，加载失败时也能退出。
- **Windows 启动器种子写入失败与不存在的本地模型**：`seed_admin.sql` 用标量子查询 `(SELECT id FROM model_registry WHERE external_model_id='deepseek-v4-1-flash-261017')` 设置质量分，存量库同时存在归档行与活跃行时会返回多行，触发 `more than one row returned by a subquery used as an expression` 并使 `-v ON_ERROR_STOP=1` 的 seed 中断。改为按活跃行 `jsonb_object_agg` 聚合，空集写 `{}`，任意重复量均幂等。同时从种子删除实测不存在的 `qwen2.5:7b` / `Llama 3.1 (8B, local)`，新增迁移 0035 把存量活跃行归档（保留历史外键），本地模型清单只以实测可拉取并成功调用的 `qwen3.5:9b` 为基准；网关 demoModels、前端示例文案与相关文档同步更正。已在真实库重放 seed（退出码 0）并验证两个模型不再活跃。
- **云推理模型思考吃满预算导致空输出**：此前 `max_tokens=8000` 的复杂请求被云推理模型（deepseek-v4-1-flash-economy 等）思考阶段吃满全部 token，`content` 为空、耗时 92s 后才由质量引擎降级到本地（此前实测该请求最终由 qwen3.5:9b 兜底）。本次把推理识别从路由链路透传到 Provider 层：`ModelTarget`/`route` 携带 `reasoning` 标记（来自 `model_registry.capabilities` 的 `supports_reasoning`），`ProviderRequest` 新增 `Reasoning`，`openai_compatible` 适配器据此请求体发送 `thinking:{"type":"disabled"}`（火山方舟/DeepSeek V3.1+ 官方支持的开关），让全部预算用于正文。非推理模型不发送该字段，完全兼容既有 OpenAI 兼容服务；本地 Ollama 行为不变。含请求体构造单测、能力解析单测与真实复验：同一 Go 分布式限流器请求从「云空输出→降级本地」变为云 economy 一次返回 17107 字符、质量判定通过、无 upgrade（耗时 50.7s）。

### 新增
- **Provider 支持阿里云百炼 Token Plan**：新增 `aliyun_token_plan` Provider 类型，默认 OpenAI 兼容端点 `https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`，创建时 `base_url` 留空自动补齐。独立 `aliyunplan` 适配器复用 `openai_compatible`，并针对百炼的非标准参数做请求体改写：推理模型发送 `enable_thinking:false` 而非火山风格的 `thinking:{"type":"disabled"}`；`openai_compatible` 新增可插拔请求体改写钩子，既有适配器行为不变。迁移 0038 放宽 `provider_configs.provider_type` CHECK 约束；管理页新增类型选项、默认端点/名称、专属 Key（`sk-sp-`）提示与订阅条款提醒；ProviderTag、帮助中心、接入文档同步更新。含默认端点、工厂注册、鉴权、请求路径与思考参数单测；Go 编译与 Provider 全量测试、前端类型检查与构建均通过。按用户要求未打包。
- **Provider 支持火山 Agent Plan / Coding Plan 订阅套餐**：新增 `volc_agent_plan` / `volc_coding_plan` 两种 Provider 类型，复用 `openai_compatible` 适配器并固定官方 OpenAI 兼容端点 `/api/plan/v3` / `/api/coding/v3`；两类套餐必须使用套餐专属 API Key，不能混用方舟平台 Key。迁移 0037 放宽 `provider_configs.provider_type` CHECK 约束；创建 Provider 时 `base_url` 留空自动补齐默认端点，适配器工厂侧也有同样回退。管理页新增两个类型选项，选中后自动带出端点与名称并提示专属 Key；Provider 标签、帮助中心与 `docs/04-provider/08-火山方舟订阅套餐接入规范.md` 同步更新。含默认端点、工厂注册、请求路径/鉴权/请求体复用单测；Go 编译与 Provider 测试、前端类型检查与构建均通过。按用户要求未打包。
- **已吊销 API Key 允许永久删除**：新增 `DELETE /api/v1/api-keys/{id}/permanent`，仅 `status='revoked'` 的 key 可删（活跃/禁用须先吊销，服务层守卫并返回 400 提示），与原有 `DELETE /{id}`（吊销终态）分开避免误删在用凭据。迁移 0036 把 `request_records.api_key_id` 外键改为 `ON DELETE SET NULL`，删除 key 后历史请求记录保留。审计新增 `APIKEY_DELETED` 事件，前端 API Key 管理页在已吊销行显示「删除」按钮。含 service 集成测试（活跃/禁用拒绝、吊销后可删、删除后不可读）与审计事件推断单测。
- **代码任务复杂度分类，简单代码留本地、复杂代码升云**：新增 `algorithm.ClassifyCodeTask`，用可解释的信号词表（系统级：架构/并发/分布式/限流/竞态；工程级：重构/多模块/代码审查；分析推理：分析代码/比较实现；长 Prompt；多步骤）判定代码任务为 simple/complex，输出带命中理由的 `CodeTaskVerdict` 供决策日志审计。事前升云逻辑改造：简单代码即使 scorePath/complexLevel 达标也不升云（本地实测胜任单函数/小算法，避免无谓云费用）；复杂代码作为独立升云触发条件（解决五段式改写稀释信号词导致 Score 偏低漏升云的问题）；非代码任务与事后质量升级链路不受影响。含分类器单测、服务层升云/留本地回归测试与真实请求复验（斐波那契/URL 解析留 qwen3.5:9b，秒杀架构/并发审查升 economy 云）。
- 模型适配能力维度扩展：多模态/推理/Prompt Cache/参数白名单、能力状态与来源元数据，注册表能力优先、Provider 默认配置兜底；新增 `GET /api/v1/models/{id}/capabilities`。
- 补齐 `docs/05-prompt/09-Prompt优化收益计算规范.md`（P2-9）。
- 复杂度 8 维评分与置信度（docs/06-router/02 §7.2/§7.3/§11/§12）：`ComplexityDimensions`/`ConfidenceEvidence`/`ComplexityResult`，纯规则计算（无额外模型调用），记录命中规则便于审计；Score/置信度按任务复杂度微调路由权重（复杂偏质量、简单偏成本、低置信回退默认）。
- 任务事前升云：`MOMELFLOW_FEATURE_COMPLEXITY_CLOUD`（默认开启）+ 阈值配置；满足任一条件即把云候选排到 Top1、本地作为质量升级备选：(1) 五信号复杂度等级 `complex`（不受置信度限制）；(2) 8 维 Score ≥ 阈值且置信度 ≥ 门槛。无云候选时自动保持本地排序。事后质量升级链路（`UPGRADE_NEEDED`）在云候选存在时可接力切云；决策日志记录 `escalated=complexity_cloud`。
- 升云阈值按实测分布校准为 Score≥20 / 置信度≥0.10（原 40/0.65）：语义类任务（纯推理 23分/0.144、医疗分析 26分/0.192、多步骤 29分/0.544）的规则置信度天然偏低，旧门槛使其无法升云；短问答 9分/0.096 仍保持本地。
- seed 启用 `deepseek-chat` 云候选并配参考价格与质量分 75（Provider 默认停用，配好凭据并启用后生效）。
- **AUTO 主链路结构化 Prompt 改写**：`model:"auto"` 请求在路由决策前先由本地 AI（严格限定 ollama 注册模型）把用户输入改写为 `(角色设定)/(任务目标)/(上下文信息)/(约束条件)/(输出格式)` 五段式 Prompt，改写结果同时进入复杂度评分与真实模型调用；显式模型请求不受影响。新增 `internal/prompt/rewriter`（五段解析、Markdown/JSON 兼容、代码块占位符保真、缺失块原样追加）、`OptimizationParams.PreferLocal` 与 ChatService 注入点；失败/超时/无本地模型一律降级原文并记日志，不阻断请求。开关 `MOMELFLOW_FEATURE_STRUCTURED_PROMPT_REWRITE`（默认 true，受 `MOMELFLOW_FEATURE_PROMPT_OPTIMIZATION` 总开关约束）与 `MOMELFLOW_STRUCTURED_PROMPT_TIMEOUT_MS`（默认 15000；本地辅助改写关闭 `<think>` 阶段，避免思考吃满 token 预算与 60 秒级延迟）；`/api/v1/config/public` 暴露 `structured_prompt_rewrite`，成功改写附 `modelflow_warnings`。System Prompt 明确区分"内部执行规则"与"写入输出段落的内容"，避免模型把保真/格式元规则照抄进「约束条件」（真实 qwen3.5:9b 复验后修正）；含 12 组单测与真实本地模型端到端验证。

### 修复
- **本地模型成本统一初始化为 0**：本地 ollama 推理免费，但此前只有 seed/0033 配价时启用的本地模型有 0 价，停用的、手动新建的、同步进来的本地模型都没有价格记录（成本维记中性满分，无法与云端区分）。三处统一：迁移 0034 给所有本地 chat 模型（含停用）补齐/归零价格；`ModelRegistryRepo.Create` 改为单事务，创建本地 ollama chat 模型时自动写入 version=1 的 0 价（覆盖手动新建与 `/models/sync` 两条路径，云模型仍由管理员显式配价）；`seed_admin.sql` 去掉 `enabled=true` 限制。含本地/云模型建价回归测试。
- **AUTO 路由简单任务误选云模型修正（用户反馈"俄罗斯方块规划"路由结论）**：三项协同改动——(1) 迁移 0033 为本地 ollama 模型补 0 价、云模型补参考价（`deepseek-v4-1-flash` 每 1k 输入 0.00027 / 输出 0.00110），修复成本维因无价格被记中性满分而失效；(2) `StatsRepo` 延迟样本按中位数 Winsor 化裁剪超过 `max(中位数×3, 5s)` 的离群值，避免旧 `<think>` 的 48.9s 样本把本地模型延迟预测抬到云之上（含 `TestClipLatencyOutliers`）；(3) `AdjustWeightsForComplexity` 对 `trivial` 施加固定成本/延迟偏置（不受 8 维低置信度折扣），低置信度简单任务稳定本地优先。真实复验："开发一个俄罗斯方块，帮我规划一下" 首选由云模型变为 `qwen3.5:9b`（`routed to qwen3.5:9b (trivial/simple, attempt 1)`），正文正常；复杂任务仍由质量历史决定首选（E2E 验证 77.25 分 → 好模型登顶）。质量历史回灌 E2E 测试改用 complex 输入以适配新的 trivial 行为。
- AUTO 路由不再因云候选 `model_not_found` 直接 500：模型名配错、账号未开通该模型或模型下架时视为候选级可恢复错误，自动切换下一候选（本地模型兜底），非流式/流式链路一致；含 `TestChatAutoFailoverOnModelNotFound` 回归测试。
- 默认云候选从火山方舟上不存在的 `deepseek-chat` 改为账号实测存在的 `deepseek-v4-1-flash-261017`（迁移 0032 + seed 同步，补齐 `supports_code` 能力标签、参考价格与质量分）；实测上游若返回 `ModelNotOpen`（账号未开通模型服务），由上述容错链路切本地完成请求。
- 侧边栏菜单按功能合并分组：原 24 个平铺项收拢为「模型与供应商 / 智能路由 / Prompt 工程 / 质量与验证 / 成本与预算 / 系统管理」6 个可折叠分组，Dashboard 与帮助文档保留为顶级项；权限过滤后组内无可见项时整组隐藏，进入分组内页面自动展开对应组，折叠态与原有权限控制行为不变。
- 侧边栏菜单滚动后下半段变白底浅字：`el-menu` 固定 `height:100%` 使超出视口的菜单项溢出到 `el-aside` 默认白底上；改为 `min-height:100%`，并给侧边栏统一深蓝背景与内部滚动，所有菜单项颜色一致。
- Provider 连接测试不再用空凭据探测：`MOMELFLOW_CRYPTO_MASTER_KEY` 与存库密文不匹配时直接返回 `credential unavailable` 及修复指引，不再把根因伪装成火山 "API key missing or invalid"（含回归测试）。
- Windows 启动器把加密主密钥按数据库身份备份到 `%APPDATA%\ModelFlow\master-*.key`；重新解压/覆盖启动包丢失 `.env` 时自动恢复，避免已保存的 Provider 密钥全部失效（含回归测试）。
- 删除模型不再因 `router_decisions` / `call_records` / `usage_ledger` 外键报 500：无引用硬删除，有引用自动归档（停用并隐藏，历史保留），新增 `POST /api/v1/models/{id}/restore` 与「显示已归档」筛选（迁移 0028）。
- 推理模型小预算不再返回空内容：`max_tokens <= 256` 时自动关闭思考阶段（Ollama `think:false`），16 token 即可正常回答；响应附 `thinking disabled` 提示。Ollama 适配器解析 `message.thinking` 到 `provider_raw`，`done_reason=length` 正确映射为 `finish_reason=length`（此前误报 `stop`）。
- 修复代码/JSON 类请求报 `no_candidate_model`：能力匹配层兼容种子短标签（`code`/`json_output`/`tool_call`/`vision`/`reasoning` 与 `supports_*` 等价），qwen3.5:9b 等健康模型不再被能力硬过滤误杀。
- P0 复验修复：审计 CSV 导出此前被仓储层 200 上限压成最多 50 行（宣称 2000 行），现按导出场景放宽到 2000，普通查询仍受 200 保护（含回归测试）。
- P0-4 Cookie：`SameSite=None` 未开 Secure 时强制 Secure（浏览器规范，否则 Cookie 被拒）；帮助页 curl 示例改为 HttpOnly Cookie + cookie jar 口径，不再误导从响应体取 refresh token。
- P0 复验补测：`/v1/models` 无认证 401、模型名含 `/` 的完整捕获、GetModel 注册表故障 503（此前仅 ListModels 覆盖）。
- **P0 复验发现并修复一组跨租户越权（IDOR）**：Provider 管理端点 Get/Update/Delete/Toggle/TestConnection/Health/Create 原仅按 id 操作、无租户归属校验，持 `provider:write` 的租户用户可凭他人 UUID 读取/篡改配置或借他人密钥探测；ModelsAdmin 的 Get/Update 同样缺校验（`Capabilities`/`Delete`/`Restore` 已有）；Router 决策日志 List/Count/Get 与 Privacy 读写无租户边界（决策含 `prompt_summary`）；Prompt 优化/上下文压缩详情端点无归属校验（快照含原始 prompt 全文）。统一改为按认证主体租户收口，平台管理员经 `tenant:switch` 可跨租户；`DecisionFilter` 增 `TenantID`、`DecisionRepo.Get` 增租户参数、记录类型暴露 `TenantID` 供校验。含纯函数单测与真实 DB 端到端验证。
- 修正 `docs/02-database/02` 中 `provider_credentials` 的 DDL 表述：标注为设计目标而非现状（实际无 `tenant_id`、密钥字段为 `encrypted_value TEXT`），避免与实际迁移不一致误导开发。

### E1 / F0 安全修复（第三轮复验）
- **越权修复**：补 `quality:write` / `sandbox:read` 权限码并授予 operator（迁移 0029）；`PUT /api/v1/quality/profiles/weights` 与 `POST .../profiles/refresh` 不再只要求"已登录"，低权账号/仅 `chat:execute` 的 API Key 无法篡改画像权重影响生产路由；沙箱作业查询同样受限。未登记的控制面写端点改为默认拒绝（公开路径与数据面不受影响）。
- **请求体截断修复**：审计中间件此前把 >64KB 的写请求体截断后交给 handler，导致长模板/批量规则返回 400；现全量读取并原样还原，快照仍只取前 64KB（另受脱敏总量上限保护）。
- **开发凭据入生产修复**：seed 的 `mf_dev_key` 默认禁用，仅 `MOMELFLOW_SECURITY_DEV_MODE=true` 时可用（Windows 一键包/基础 compose 自动开启）；生产 compose 显式设 `GO_ENV=production`、`dev_mode=false`、`admin_auth_enforced=true`；`validate()` 增加 JWT ≥32 字节、主密钥 Base64 32 字节、生产禁止关鉴权/启用开发模式校验。
- **软删除回流修复**：路由候选、主调用模型解析、辅助模型解析三条查询补 `deleted_at IS NULL`；归档模型不可再通过 Update 重新启用，必须走 `POST /api/v1/models/{id}/restore`。

### E2 / F1 能力可达与运维（第三轮复验）
- **真实健康/配置**：新增 `pkg/version`（构建期 `-ldflags -X` 注入，打包脚本已接入），`/health`、`/ready`、`/api/v1/config/public` 返回真实版本；`/ready` 对 DB 做真实 Ping；features 反映 9 个真实 Feature flag 而非恒 true。
- **权限码统一**：系统设置路由守卫由不存在的 `system:config:read` 改为 `dashboard:read`，与菜单和后端种子一致。
- **5 组前端入口**：补齐路由隐私、质量画像（含六维权重编辑）、沙箱作业、模型能力、Prompt 校验/上下文压缩/模板渲染的 API 封装与视图，并注册路由/菜单/高亮。
- **配置开关接线**：`MOMELFLOW_FEATURE_AUTO_BUDGET=false` 现在真正跳过预算预留；`MaxRequestBody` 统一从配置注入 Prompt handler；其余 V1 预留开关在 `.env.example` 明确标注。
- **Compose 透传**：api/worker 显式透传 Feature flag、GO_ENV、复杂度阈值、Sandbox 与预算清理配置；生产 compose 设 `GO_ENV=production`；worker 启动过期预留清理定时任务（默认 2 分钟）。
- **SSE 断流释放**：预算释放与 Outbox 补偿改用 `context.WithoutCancel` + 独立 5 秒超时，客户端断开时不再因 ctx 取消导致预留占用 15 分钟；新增过期预留兜底清理。
- **上游错误脱敏**：OpenAI 兼容适配器对上游错误体做凭据正则脱敏与 256 字节截断；日志脱敏器对自由文本值按凭据模式清洗；对外错误按状态码泛化，5xx 不回显内部细节。

### E3 / F2 质量、文档与纵深防御（第三轮复验）
- **回滚链修复**：`0001_init.down.sql` 只 DROP 该迁移真正创建的表，不再删除 `schema_migrations` 自身；`0021`/`0024` 的 `CREATE POLICY` 改幂等；`0021` 的 `DROP ROLE mf_app` 改 best-effort（多库共享角色场景不阻断回滚）。实测「全量迁移 → 回滚 31 步 → 再迁移」闭环通过。
- **软删除唯一键**：新增部分唯一索引 `uq_model_registry_provider_external_active ... WHERE deleted_at IS NULL`（迁移 0030），归档模型不再占用唯一键；`Create`/`ExistsForProvider` 排除归档行，同 ID 可重建（实测通过）。
- **RLS 纵深与索引**：迁移 0031 为 7 张无 tenant_id 的敏感表（凭据/刷新令牌/调用记录/预算预留/两类快照/模板版本/策略版本）启用基于父表归属的 RLS；`router_decisions` 禁止空租户落库并由 repo 从父记录推导租户；补 9 组 tenant_id 前导索引与外部模型 ID 索引；RLS 集成测试覆盖新增表。
- **审计与指标安全**：审计快照脱敏词表加入 prompt/messages/content/code/output 等，Prompt 正文不再落审计；`/metrics` 支持 `MOMELFLOW_METRICS_TOKEN` Bearer 保护（未配置保持公开）；chat model label 做字符白名单归一，防止 label 注入与基数爆炸。
- **API Key 与计量**：过期 API Key（含 status=active 但 expires_at 已过）不再占用 `MaxKeysPerUser` 配额；无有效价格的云端模型记 warning，避免静默免费漏配价。
- **权限精匹配**：鉴权表删除裸 `HasPrefix` 匹配，`POST /models/batch-delete` 正确要求 `model:delete`（具体规则优先）；JWT 新增 `aud` 签发与校验（兼容无 aud 历史令牌），claim 租户与 DB 不一致记安全告警。
- **文档与运维校准**：CHANGELOG 旧限制标注为历史、HELP.md 改四级复杂度与 Cookie jar 口径、docs/03 与配置规范标注未实现端点/预留项；restore.sh 加 `--exit-on-error` 与 0020+ 新表抽查、backup.sh 清理配套 globals、launcher seed 失败显式报错、init-linux 输出后续部署指引；seed 同步刷新 0025 的 v1 策略快照质量分。

### E4 / F3 清理与远期评估
- **占位与过期注释清理**：三个 placeholder.go 的 "later phases" 改为准确的包职责说明；Gateway demo 回退实现显式标注 DEV-ONLY（生产不可达）；`gateway/module.go` 与 `semantic_evaluator.go` 中「管理 API 占位」「LLM Judge 不在 V1」等过期注释更新为现状。
- **远期承诺评估结论**：Token 校准器（需标注数据集）、GPU 并发延迟（需 GPU 指标源）暂不实现；细粒度健康接口（`/health`+`/ready` 已满足）不实现；负收益识别已由 P1-7 完成，自动关闭属产品策略单独立项。详见计划文档 F3-2。
- **前端错误提示补全**：`/config/public` 等裸 JSON 端点失败不再静默（统一拦截器提示 + reject）；CSV 导出按 content-type 区分 JSON 错误与真实文件，不再下载损坏的 .csv；重置密码 catch 注释与实际一致；策略保存/回滚补行内错误态。
- **死代码 API 清理**：删除 9 组全前端零调用的包装函数（旧 `/count` 口径、未用的 Provider/Prompt 查询、重复 `listUsers` 等），保留仍在用的 `listTemplates`/`renderTemplate`；清理未用 import。

## [1.0.0] - 2026-11-19

首个生产就绪版本。按阶段（P00–P10）交付。

### 新增

#### 平台骨架（P00）
- Go 1.22 模块化单体（cmd/api、cmd/worker、cmd/migrate），vendor 锁定依赖，离线可复现构建
- PostgreSQL 16 迁移体系（编号 up/down + schema_migrations 追踪）
- Docker Compose 开发栈（postgres/api/worker/nginx/ollama profile）

#### Gateway（P01）
- OpenAI 兼容端点：`POST /v1/chat/completions`（非流式 + SSE 流式）、`GET /v1/models`
- 中间件链：RequestID/TraceID/Recovery/AccessLog/CORS/Auth(占位)/RateLimit
- 统一错误码与响应封装（pkg/errors、pkg/response）

#### Provider（P02）
- 插件化适配器架构 + 4 个适配器：Ollama、OpenAI、DeepSeek、OpenAI Compatible
- Provider 管理 API（CRUD / toggle / 连接测试 / 健康）、熔断器、后台健康调度
- API Key AES-256-GCM 加密存储（crypto master key）

#### Cost & Budget（P03）
- Usage Ledger 原子记账（幂等键）、模型价格版本化（per-1k）
- 两阶段预算（Reserve → Settle/Release），402 预算不足阻断
- Token 计量精度分级（PRECISE_PROVIDER / PRECISE_TOKENIZER / ESTIMATED；注：PRECISE_TOKENIZER 为设计枚举，当前版本不产出）

#### Prompt 引擎（P04–P06）
- 结构分析 + 保护片段识别 + 规则压缩（去重/空白/历史）
- LLM 智能优化（失败自动回退规则结果）
- 上下文压缩引擎（预算分段 + 摘要）、模型适配（风格/字段变换）、Prompt 验证器（回滚保障）
- Prompt 模板管理（版本 + 渲染）

#### AUTO 智能路由（P07）
- 8 步决策管道：策略 → 候选 → 复杂度 → 能力过滤 → 健康/熔断/预算/窗口硬约束 → 四维评分 → 排序 → 决策日志
- 故障转移：Provider 可恢复错误自动切换下一候选；流式首 chunk 后禁止切换
- 决策全量可追溯（候选、过滤原因、评分明细、耗时）+ 管理 API（decisions/strategies）
- `model="auto"` 主链路接入，响应回显实际模型 + 路由警告

#### 质量引擎（P08）
- 结构验证：手写 JSON Schema 子集校验器（重复键走查、大整数保精度、本地 $ref）
- 规则级语义（关键词/章节 hint）+ 代码编译检查（Go vet+build / python ast / tsc，工具链缺失记 skipped）
- 分段加权评分（structure 50 / semantic 30 / code 20），阈值 75，六类失败分类
- 质量升级编排：失败自动取下一候选（call_type=upgrade + parent_call_id 血缘，最多 1 次）
- 质量历史回灌路由评分（SetQualityReader，样本 ≥5 覆盖静态分）
- `response_format`（json_object/json_schema）端到端透传
- 管理 API（results/history/stats）

#### 管理后台（P09）
- Vue 3 + TypeScript strict + Vite + Pinia + Element Plus + ECharts，18 页面
- Dashboard（趋势图 hour/day 切换、Provider 健康、决策 Top10）、Provider/模型 CRUD、路由策略权重编辑、决策候选评分详情、Prompt 演练 Diff、质量记录与模型历史、Usage/Cost/Budget、Settings
- 最小 Auth：bcrypt 口令 + HS256 JWT、`/api/v1/*` 强制鉴权（可开关）、权限动态菜单
- 配套后端：`/api/v1/costs/trend`、模型注册表 CRUD+sync、优化记录列表、用户列表

#### 生产级认证授权（P10 后强化，消灭仿真）
- **真实鉴权全面落地**：`/api/v1/*` 控制面 JWT + RBAC，`/v1/*` 数据面 API Key（sha256 存储、吊销即时生效）；删除 `mf_dev_key_` 前缀特判与"任意 Bearer 即过"的占位校验
- **用户管理 API（完整）**：创建用户、查看详情、改姓名、分配角色、启用/禁用、重置口令、删除账号；自助改密与个人档案页；邮箱格式校验 + 密码强度（≥8）。安全护栏：跨租户越权读写被拒（非平台管理员锁定本租户）、角色必须属目标用户租户、禁止自删/自禁、**最后一个可用管理员不可被降级/禁用/删除（锁死保护）**；敏感变更经 `tokens_valid_after` 即时吊销该用户全部 JWT
- **Prompt 规则可编辑**：后端 `PUT /api/v1/prompts/rules`（tenant 隔离、版本自动递增、字段校验）；前端重写为完整表单（规则开关、System 裁剪、历史压缩、保护关键词、黑白名单、智能优化参数），保存即生效；`GET /api/v1/prompts/rules` 返回含 `version`/`updated_at`
- **RBAC**：`iam_roles`/`iam_role_permissions` 表 + 权限目录 + 内置 admin/operator/viewer + 自定义角色（权限勾选）；gateway 集中 authz 表按端点强制权限
- **刷新令牌**：`iam_refresh_tokens`，access+refresh 双令牌、旋转、重用检测触发整族吊销 + 全局下线
- **API Key 管理**：签发（明文仅一次性返回）/列表/吊销
- **多租户**：数据/账本/配置按认证主体租户隔离；`tenant:switch`（admin 通配）支持跨租户操作；各 handler 的 `defaultTenantID` 兜底改为 context 解析
- 迁移 0012–0016；前端新增用户/角色/API Key 管理页与 401 静默续期；`docs/15-user-guide/11-认证与权限管理.md`

#### 部署交付（P10）
- **Windows 一键启动包**：`cmd/launcher`（modelflow-start.exe 双击即用：自动检查 Docker → 建库 → 迁移 → 种子 → 起服务 → 开浏览器，加密密钥首启自动生成并持久化）；Gateway 内建 web/dist 静态托管免 nginx；`scripts/package-win.sh` 产出 `release/win-launcher/modelflow-win-<ver>.zip`
- vendor 模式构建全面统一（去 replace 自引用），Dockerfile 多阶段修复 + HEALTHCHECK + 非 root
- compose 生产化：镜像命名版本化、独立 one-shot migrate 服务、postgres 网络隔离、资源限额
- nginx 补 `/v1/` 代理（修复 OpenAI 面掉入 SPA fallback）、静态资源缓存策略
- 运维脚本：backup.sh（pg_dump -Fc + sha256 + 保留 14 份）、restore.sh（完整性校验 + 生产库护栏）、rollback.sh（版本 tag 切换 + 健康轮滚）、package.sh（V1.0 交付 tar.gz）
- CI/CD：GitHub Actions（ci.yml vendor 化、ci-frontend.yml paths 过滤、release.yml tag 触发 build/push/package/Release）
- V1.0 验收测试用例文档与本机实跑记录（release/v1.0.0/）

### 1.0.0 版本内增量（P0–P2，2026-11-30；同版本内累积，未单独发版）

#### 新增
- **异步 Worker / Outbox / Saga 补偿（P0-1）**：迁移 0019 新增 `outbox_events` 与 `worker_tasks`（SKIP LOCKED 认领、指数退避、僵死锁回收、死信）；`chat_service` 在结算/记账/释放失败时写幂等 Outbox 事件；`cmd/worker` 从心跳占位改为真实消费者，三种补偿处理器复用幂等的 Settle/Release/Record；新增 `MOMELFLOW_QUEUE_POLL_INTERVAL`、`MOMELFLOW_QUEUE_CONCURRENCY` 配置。实测端到端补偿与幂等复验通过，详见 `docs/08-accounting/04`。
- **审计日志（P0-2）**：迁移 0020 补齐 `audit_logs`（数据库级 append-only 触发器、事件码/严重度/哈希字段、8 个索引）；`internal/audit` 全量落地——网关中间件记录全部控制面请求、认证中间件记录 401/403 拒绝、事件码规则表覆盖现有路由、快照脱敏器掩码密码/密钥/Token、登录成功后回填租户与主体；新增 `audit:read` 权限与 `GET /api/v1/audit/logs`、`GET /api/v1/audit/logs/{id}`（含完整性校验）、`GET /api/v1/audit/stats`、`POST /api/v1/audit/export` 四个只读 API。系统级事件（租户为空）对租户管理员可见，平台管理员可用 `?all=true` 全局查询。实测权限隔离、只追加、脱敏与篡改检测通过，详见 `docs/10-security/07` 附录 A。
- **租户隔离 RLS（P0-3）**：迁移 0021 为 16 张含 `tenant_id` 的表启用 PostgreSQL 行级安全，`current_tenant_id()` 读取事务级 GUC（默认拒绝）、`app_platform_scope()` 提供受控的跨租户开关、`rls_row_visible()` 允许系统级 `NULL` 租户行；新增无 BYPASSRLS 的 `mf_app` 角色供直连验证；`internal/database` 新增 `WithTenant` / `WithPlatformScope` / `BeginTenantTx`（SET LOCAL 事务级上下文，自动清除防泄漏），网关认证中间件自动注入租户上下文。实测：非特权账号无上下文 0 行、跨租户写入被拒、平台开关见全部；注意当前应用账号仍为 SUPERUSER（天然绕过 RLS），需切换为 `mf_app` 后数据库层兜底才对应用层生效。详见 `docs/10-security/06`。
- **HttpOnly Cookie Token（P0-4）**：新增 `internal/auth/handler/cookie.go`，refresh token 通过 `mf_refresh_token` Cookie（HttpOnly + Secure + SameSite=Strict + Path=/api/v1/auth）下发，登录/续期响应体不再返回明文（XSS 不可读）；refresh/logout 改为 Cookie 优先、JSON body 兼容，logout 加入公开路径（access token 过期仍可登出并清 Cookie）；CSRF 采用 SameSite + Origin  hostname 校验纵深防御。前端 `api/client.ts` 统一 `withCredentials`、auth store 不再落盘 refresh token 并保留 401 单飞静默续期。新增 `MOMELFLOW_AUTH_COOKIE_SECURE/SAME_SITE/DOMAIN` 配置。实测 Cookie 属性、响应体脱敏、跨站 403、续期轮换与登出失效通过，详见 `docs/10-security/02`。
- **LLM Judge 语义评估（P1-1）**：Quality 模块新增可注入的 Judge 端口与 `evaluator/judge.go`（严格 JSON 提示词、围栏/解释文本容错解析、三态 `pass/fail/inconclusive`、缺证据回退）；默认关闭，通过 `MOMELFLOW_FEATURE_JUDGE_ENABLED` / `MOMELFLOW_FEATURE_JUDGE_MODEL` 开启，并支持 `metadata.modelflow_quality.judge=false` 单次关闭。App 层 `QualityJudge` 复用 `AuxModelService` 的统一 Provider 链路，Token/费用进入 `call_records` 与 `usage_ledger`；规则优先（结构/代码确定性失败不调用 Judge），失败或 inconclusive 回退规则分；`RuleScore` / `JudgeScore` / 理由证据 / 成本延迟均可在质量结果与告警中对比。实测账本集成 + 单测全绿，详见 `docs/07-quality/03` 附录 A。
- **质量多维评分 / 画像 / 7 态建议（P1-3）**：迁移 0022 新增 `model_quality_profiles`（租户/模型/任务类型/复杂度维度，样本统计、六维权重、版本、RLS）与 `quality_results.suggested_action`（7 态 CHECK；原 `upgrade_decision` 三态保持兼容）。质量结果新增六维 `DimensionScore` 与按任务类型默认权重（general 15/25/25/20/10/5，代码生成强化可执行验证）；画像样本≥5 或请求显式权重覆盖静态分，且在通过/失败分类前生效；模型历史质量信号在画像样本≥5 时切换为画像平均分。画像刷新写 P0-1 Outbox 由 Worker 异步执行，新增 `GET /api/v1/quality/profiles`、`POST /api/v1/quality/profiles/refresh`、`PUT /api/v1/quality/profiles/weights`。实测画像刷新/隔离/权重保留/路由覆盖与三个管理接口通过，详见 `docs/07-quality/03` 附录 B。
- **Docker 代码沙箱（P1-2）**：迁移 0023 新增 `sandbox_jobs`（RLS、状态机、不可信源码摘要与结果 JSON）；`internal/sandbox` 实现一次性 Docker 执行器——无网络、只读根、非 root、丢弃全部 capabilities、禁止提权、pids/内存/CPU/输出限额、超时强制删容器、环境白名单、禁止挂载 Docker Socket，且所有参数分开传递不拼接 shell。质量评估仅在显式 `code_language` 时通过 P0-1 Outbox 入队 `code_sandbox_run`，只追加 `sandbox:queued` 跳过检查，绝不把 queued 当作执行通过；Docker 执行器只注册在 `cmd/worker`，API 不接触 Docker。新增 `GET /api/v1/sandbox/jobs` 与详情 API（不回显源码），`MOMELFLOW_FEATURE_CODE_SANDBOX` 默认 false。真实 Docker 用例验证恶意代码隔离与死循环超时，端到端验证入队→执行→通过，详见 `docs/07-quality/05` 附录 A。
- **`/v1/models` 真实模型（P0-5）**：Gateway 定义租户感知的 `ModelQuerier` 端口，Provider 模块以 `provider.Catalog` 从 `model_registry` 读取当前租户 `enabled + active + chat + Provider 启用` 的模型，无缓存、启停即时生效；`id` 为可直接调用的 `external_model_id`，附 `modelflow_model_id` / `modelflow_provider` 扩展字段；无租户返回 401、注册表故障 503、空列表 `[]`、`/v1/models/{id...}` 支持含 `/` 的模型名。管理 API 同步支持 `?enabled=` / `?available=true`（后者与数据面同口径）。实测两租户视图与 `/api/v1/models?enabled=true&available=true` 逐项一致，详见 `docs/15-user-guide/02`。
- **AUTO 路由隐私硬约束（P1-4）**：迁移 0024 新建租户级 `routing_privacy_settings.allow_cloud`（RLS，默认 true 不破坏既有行为）；请求 metadata 敏感度标记（`metadata.modelflow_privacy.sensitive` / `metadata.sensitivity` / `metadata.sensitive`）经 `buildRoutingInput` 解析为 `RoutingInput.Sensitive`。敏感 + 租户禁云端时，云端候选（按 provider_type 推导：ollama 本地、其余云端/未知保守视为云端）在硬约束阶段被排除，原因 `filtered_by=privacy:cloud_provider:<pid>`，决策日志 `candidates[].excluded_reason` 与 `decision_reason` 双留痕。新增 Flag `MOMELFLOW_FEATURE_PRIVACY_ENFORCED`（默认 false）与管理 API `GET/PUT /api/v1/routing/privacy?tenant_id=`。算法/服务层单测全绿，实测 API 读写生效。
- **路由策略版本化（P1-5）**：迁移 0025 `routing_strategy_versions`（draft/published/archived，完整策略快照）；`PUT /api/v1/routing/strategies/{id}` 生成 draft 不立即生效，`POST .../publish`（`{version?}`）生效并归档旧版本，发布历史版本即回滚；`GET .../{id}/versions` 列历史。发布后路由缓存失效；真实 DB 集成测试覆盖 draft→publish→回滚与历史版本复现决策。前端策略页新增版本历史/发布/回滚。
- **复杂度四级制（P1-6）**：`trivial/simple/medium/complex`（0/1/2/3+ 信号），`trivial` 预期输出 80 Token；迁移 0026 放宽 `router_decisions.complexity_level` CHECK；策略 token 表与前端策略页四级输入同步。
- **优化净收益计算（P1-7）**：补 `docs/05-prompt/09-Prompt优化收益计算规范.md`；新建 `internal/prompt/evaluator.ComputeBenefit` 纯函数（毛节省 = tokens_saved/1000×输入单价，净收益 = 毛节省 − 优化成本，无价格按 unpriced 降级）；`OptimizationStats` 增三元组字段，装配层以 `CostMeter.Predict(...,1000,0).InputCost` 注入单价；迁移 0027 `usage_ledger.optimization_cost`，仅 optimization 用途的辅助调用费用入账（judge/摘要保持 0 避免重复扣减），`prompt_optimization_runs.optimization_cost` 与 `metadata.benefit` 落库；Playground 去掉演示成本硬编码、优化记录列表展示三元组。evaluator 8 组单测 + 真实 DB 落库集成通过。
- **代码编译检查测试补齐（P1-8）**：`internal/quality/evaluator/code_evaluator_test.go` + `testdata/` golden 样例（Python 3 例含 async、TS/JS 各 2 例正反），清空 PATH 的 skipped 路径 4 例在 CI 必然执行；修复 JS 检查缺 `--allowJs --checkJs` 导致合法片段被 TS6504 误判的问题。phase-08 README 测试清单已勾选。
- **可观测性平台（P2-1）**：`internal/logging` 从占位改为配置驱动的结构化 slog 聚合（json/console + debug/info/warn/error + stdout/stderr/file + 敏感字段 `[REDACTED]` 脱敏），API/Worker 统一接入；新增 `internal/observability/metrics` 零第三方依赖的 Prometheus 0.0.4 文本端点 `GET /metrics`（Go runtime + `modelflow_http_requests_total` / `..._duration_seconds` / `..._chat_requests_total` / `..._routing_decisions_total` / `..._worker_tasks_total`，UUID/数字路径段折叠为 `:id` 控基数）；`deployments/compose.observability.yml` 提供可选 `--profile observability`（Prometheus/Grafana/Loki/Promtail/Tempo/Alertmanager + 告警规则与面板），默认部署不受影响。新增 `MOMELFLOW_METRICS_ENABLED/PATH`、`MOMELFLOW_LOG_FILE_PATH` 配置。实测 /metrics 200 与真实指标、日志脱敏；详见 `docs/13-operations/06` 附录 A。
- **列表响应 total（P2-3）**：`response.SuccessList` 返回 `data:{items,total}`；models/usage/routing-decisions/quality-results 四个列表一次返回总数，List 与 Count 共用 filter 解析（顺带修复 decisions count 漏 from/to 的口径问题）；前端新增 `getPage`/`listXxxPaged`，四个分页视图去掉 `/count` 二次请求，旧 `/count` 端点保留兼容。实测 limit=1 时 items=1、total=69。
- **费用 Provider 维度（P2-2）**：CostView 增加 Provider 筛选下拉与按 Provider 费用分摊表，筛选同步作用于 trend/summary/usage；`UsageSummary` 前端补 `optimization_cost` 展示。
- **审计日志前端页（P2-4）**：新增 `/settings/audit-logs`（AuditLogsView + `api/modules/audit.ts`），支持筛选查询、详情与完整性校验展示、近 24h 事件统计、CSV 导出；路由与菜单接入，权限 `audit:read`。
- **Compose 演练与文档对齐（P2-5）**：全部 compose 组合（default/ollama/observability/prod 叠加/wal-archive）`config` 校验通过；vendor 离线构建镜像成功（不依赖 Docker Hub）；API+DB 容器实测 `/health`、`/metrics`、分页结构通过；文件名对照勘误写入 `docs/12-deployment/01`、`03`，phase-09/10 README 同步更新。
- **灾备增强（P2-6）**：新增 WAL 归档（`deployments/compose.wal-archive.yml` + `scripts/wal-archive.sh`）、在线基础备份（`scripts/make-basebackup.sh`）、时间点恢复（`scripts/pitr-restore.sh`，独立端口不覆盖生产）、幂等 Linux 初始化脚本（`scripts/init-linux.sh`，支持 `--dry-run`/`--step`）；详见 `docs/12-deployment/02` 附录 A。对象存储备份仍属可选项未纳入。
- **测试稳定性**：修复 `TestJWTTampered` 签名篡改用例 1/64 概率的 flaky 误报（替换字符与原文相同时视为未篡改）。

#### 已知限制（初版 v1.0.0）

> 以下为 2026-11-19 初版的历史限制，均已在上方「1.0.0 版本内增量」中解决。

- `cmd/worker` 为心跳占位，队列消费者属后续版本（已在 Unreleased 中修复）
- LLM 语义评估（Judge）、Docker 代码沙箱、策略版本化、HttpOnly Cookie token、用户创建 API 未在本版实现
- 管理 API 权限为角色粗粒度映射（细粒度 RBAC 待 auth 完善）

## [0.0.0] - 2026-11-17
- 项目立项，文档体系（docs/00–14）与任务分解（phase-00 至 phase-10）建立
