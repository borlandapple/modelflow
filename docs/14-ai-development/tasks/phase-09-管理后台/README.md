# Phase 09 - 管理后台（前端）

**阶段编号：** P09  
**优先级：** P2（后端核心接口稳定后启动）  
**前置依赖：** P00 +（至少 P01 Gateway + 后端各模块 Interface 可用）  
**目标产出：** 完整的 Vue 3 管理后台，覆盖所有管理功能  

---

## 1. 阶段目标

实现 ModelFlow AI 的管理后台 Web UI：

1. 用户登录 / 权限控制。
2. Dashboard 系统概览。
3. Provider 管理（CRUD + 连接测试）。
4. 模型管理（注册、能力配置、价格关联）。
5. 路由策略管理（权重、阈值调整）。
6. Prompt 优化管理（策略配置、优化记录查看）。
7. Quality 质量查看。
8. Cost / Usage / Budget 查看。
9. 路由决策日志查询。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| 前端总体架构设计 | `docs/09-frontend/01-前端总体架构设计.md` |
| 前端路由规划 | `docs/09-frontend/02-管理后台页面与路由规划.md` |
| 前端组件开发规范 | `docs/09-frontend/03-前端组件开发规范.md` |
| 前后端交互规范 | `docs/09-frontend/04-前后端交互规范.md` |
| Dashboard 数据展示规范 | `docs/09-frontend/05-Dashboard数据展示规范.md` |
| 前端状态管理与实时更新 | `docs/09-frontend/06-前端状态管理与实时更新设计.md` |
| 管理后台 API 接口规范 | `docs/03-api/03-管理后台API接口规范.md` |

---

## 3. 技术栈

| 项 | 选择 |
|---|---|
| 框架 | Vue 3 `<script setup>` |
| 语言 | TypeScript strict 模式 |
| 构建 | Vite |
| 状态管理 | Pinia |
| 路由 | Vue Router 4 |
| UI 组件库 | Element Plus |
| 图表 | ECharts |
| HTTP | axios + 统一封装 |
| 表单 | Element Plus Form（简单表单）+ 自定义（复杂场景） |

---

## 4. 页面路由规划

```
/login                        → 登录页
/403                          → 无权限
/404                          → 未找到

/dashboard                    → Dashboard 概览
  ├── 调用量统计
  ├── 费用统计
  ├── Provider 健康状态
  ├── 最近路由决策
  └── 系统状态

/providers                    → Provider 列表
  ├── /providers/new          → 新增 Provider
  └── /providers/:id/edit     → 编辑 Provider

/models                       → 模型列表
  ├── /models/new             → 注册新模型
  └── /models/:id/edit        → 编辑模型能力/价格

/routing                      → 路由策略管理
  └── /routing/strategies     → 权重配置

/prompt                       → Prompt 优化
  ├── /prompt/rules           → 规则配置
  └── /prompt/records         → 优化记录查看

/quality                      → Quality 质量
  ├── /quality/results        → 质量评估记录
  └── /quality/models         → 模型质量表现

/usage                        → Token 使用量
/cost                         → 费用统计
/budget                       → 预算管理

/decisions                    → 路由决策日志
  └── /decisions/:requestId   → 单条详情

/settings                     → 系统设置
  ├── /settings/users         → 用户管理
  └── /settings/system        → 系统配置
```

---

## 5. 任务清单

### TASK-P09-001 工程骨架

- [x] Vue 3 + TS + Vite + Pinia + Vue Router 工程创建（Phase 00 已完成部分）
- [x] Element Plus 引入 + 主题配置
- [x] axios 封装（统一错误处理、401 拦截自动跳转登录、Token 自动注入）
- [x] ESLint + Prettier 配置

### TASK-P09-002 布局骨架

- [x] 侧边栏菜单（根据权限动态渲染）
- [x] 顶部导航栏（用户信息、退出、系统状态）
- [x] 主内容区（router-view + transition）
- [x] 403 / 404 / Loading / Empty 通用状态组件

### TASK-P09-003 登录 + Auth

- [x] 登录页（邮箱 + 密码）
- [x] Token 存储（内存 + sessionStorage 存 access token；refresh token 走后端 HttpOnly Cookie，P0-4）
- [x] axios 请求拦截器自动注入 Auth Header
- [x] 401 响应自动清理 + 跳转登录
- [x] Pinia auth store

### TASK-P09-004 Dashboard

- [x] 调用量趋势图（折线，按小时/天）
- [x] 费用趋势图（柱状）
- [x] Provider 健康状态卡片
- [x] 最近路由决策列表 Top 10
- [x] 系统健康状态（DB、Worker、Ollama）

### TASK-P09-005 Provider 管理

- [x] Provider 列表页（启停状态、连接测试、操作按钮）
- [x] 新增/编辑 Provider 表单（类型选择 → 动态表单字段）
- [x] 连接测试按钮（调用 `/test` API）
- [x] 启停切换开关
- [x] 删除确认弹窗

### TASK-P09-006 模型管理

- [x] 模型列表（Provider、能力标签、上下文窗口、价格、状态）
- [x] 新增/编辑模型（关联 Provider、能力标签多选、价格版本化）
- [x] 从 Provider 自动拉取模型列表（触发 ListModels API）

### TASK-P09-007 路由策略管理

- [x] 当前策略权重展示
- [x] 权重调整滑块/数字输入
- [x] 策略版本历史（只读列表，P1-5）
- [x] 保存 + 版本号自增（P1-5，draft → publish，回滚即重发历史版本）

### TASK-P09-008 Prompt 优化

- [x] 规则优化开关（全局 + 各规则独立开关）
- [x] 智能优化开关 + 阈值配置
- [x] 优化记录列表（request_id、原始 Token、优化后 Token、节省率）
- [x] 原始 vs 优化对比视图（Diff）

### TASK-P09-009 Quality 查看

- [x] 质量评估记录列表
- [x] 按模型查看历史质量表现（成功率、平均分、各失败类型次数）
- [x] 单条质量详情（结构验证结果、规则检查结果、失败分类）

### TASK-P09-010 Cost / Usage / Budget

- [x] Usage 统计页（时间范围 + 模型维度）
- [x] 费用统计页（时间范围 + Provider + 模型维度 + 图表，P2-2）
- [x] Budget 状态页（当前余额、已预留、已结算、历史趋势）

### TASK-P09-011 路由决策日志

- [x] 决策日志列表（按时间、模型、Provider、筛选）
- [x] 单条决策详情页：
  - 候选模型列表
  - 每个候选的过滤原因（如果被排除）
  - 每个通过筛选的候选的评分明细（成本分、延迟分、质量分）
  - 最终选择
  - 决策耗时

### TASK-P09-012 系统设置

- [x] 用户管理（列表、新建、角色分配，完整 CRUD + RBAC）
- [x] 系统配置（特性开关）

### TASK-P09-013 通用组件

- [x] `ProviderTag`：Provider 类型标签
- [x] `ModelTag`：模型标签（含能力 Badge）
- [x] `TokenUsage`：Token 用量展示
- [x] `CostAmount`：费用金额展示（格式化为 $0.00）
- [x] `StatusBadge`：状态徽章（健康/不健康/警告）
- [x] `RequestLink`：request_id 链接（点击跳转到路由决策详情）
- [x] `JsonViewer`：JSON 格式化查看

---

## 6. 验收标准

| # | 标准 | 验证 |
|---|---|---|
| 1 | 登录完整 | 登录 → 进入 Dashboard → 退出 → 回到登录页 |
| 2 | Provider CRUD | 完整增删改查流程 |
| 3 | 路由决策可追溯 | 从 Dashboard 点一条决策 → 看到完整候选+评分+过滤原因 |
| 4 | 无敏感信息 | 前端代码中 grep 不到 Provider Secret 明文 |
| 5 | 错误状态完整 | API 错误 → 友好提示 + 不白屏 |
| 6 | 响应式 | 1440 宽度桌面浏览器正常；侧边栏可收起 |

---

## 8. 实现说明（2026-11-19）

交付（2026-11-19 当期）：web/ 前端工程（Vue3+TS+Vite+Pinia+Element Plus+ECharts，18 页面）+ 配套后端补齐（迁移 0011）。type-check / vite build / 全仓 go test 零错误；vite 代理联调冒烟：登录 JWT、8 模块端点、/health//ready 全通。

> 当前规模（2026-11-27）：经 P0–P2、E1–E4 及后续增量，`web/src/router/index.ts` 已注册主布局下 29 个功能路由（含隐藏的决策详情、个人档案与 3 个帮助页），另加登录与 403/404 状态页；完整页面地图见 `docs/15-user-guide/08-管理后台操作指南.md` 与站点「帮助文档」。原「18 页面」是 phase-09 当期数字，非现状。

后端补齐（README 页面依赖但原 API 缺失）：
- P09-003 顺带实现最小 Auth：`internal/auth` 模块（bcrypt 口令校验 + 手写 HS256 JWT），`POST /api/v1/auth/login`、`GET /api/v1/auth/me`（含角色权限映射）、`GET /api/v1/users`；`/api/v1/*` 强制鉴权中间件（skip-list：login/config/public；`MOMELFLOW_SECURITY_ADMIN_AUTH_ENFORCED=false` 可关，`/v1/*` OpenAI 流不受影响）。
- `GET /api/v1/costs/trend`（hour/day 分桶，Dashboard/Cost/Budget 图表数据源）。
- 模型注册表管理 API（`/api/v1/models` CRUD + `/models/sync` 从 Provider 同步）。
- `GET /api/v1/prompts/optimizations` 优化记录列表。
- 迁移 0011：修复 seed 占位 bcrypt hash（dev 口令 admin123），seed_admin.sql 同步。

未勾选项说明（以下均已实现，见 CHANGELOG [Unreleased]）：
- #003 Token 存储：已改为后端 HttpOnly Cookie 下发 refresh token（P0-4，内存 + sessionStorage 存 access token，refresh token 不落盘），Cookie 化已完成。
- #007 策略版本历史/版本号自增：已实现策略版本化（P1-5，draft → publish，历史版本可回滚）。
- #008 规则开关可写：已实现 `PUT /api/v1/prompts/rules`（版本自增），前端为完整表单（规则开关、智能优化参数等）。
- #010 费用页 Provider 维度筛选：已实现（P2-2），`/costs/trend` 支持 provider_id，UI 接入 Provider 筛选与分摊表。
- #012 用户新建/角色分配：已实现完整用户管理 API（创建/角色分配/启停/重置口令/删除）与前端页面。

其他已知限制（2026-11-25 更新）：
- **列表 total 字段已补齐（P2-3）**：`models/usage/routing decisions/quality results` 四个列表端点改为 `data:{items,total}` 一次返回，前端去掉 `/count` 二次请求；旧的 `/count` 端点保留兼容。
- **审计日志前端页已补齐（P2-4）**：`/settings/audit-logs`，对接查询/详情/统计/CSV 导出与完整性校验展示。
- **Docker compose 验证（P2-5）**：vendor 离线构建不依赖 Docker Hub，已构建镜像并做 API+DB 容器实测；全部 compose 配置组合校验通过。完整五服务浏览器级演练仍建议在有完整镜像的环境人工执行。
- 浏览器交互级 UI 验证建议人工打开 http://localhost:5173（vite dev）或经 nginx :80 确认。
- 2026-11-20 更新：模型管理/路由决策/质量记录/Usage 四页已改为服务端分页（新增 `GET .../count` 计数端点 + limit/offset，known-issues #5 关闭）。
