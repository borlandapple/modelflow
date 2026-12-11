# Prompt 模板管理设计

> 版本：v1.0（2026-12-01 补做，对应 P06-005）
> 依赖：`docs/05-prompt/01-Prompt引擎总体设计.md` §16.5、§18；`docs/05-prompt/09-Prompt优化收益计算规范.md`（体例参考）；`docs/HELP.md` §3.5.1；`docs/15-user-guide/05-Prompt优化使用.md`
> 状态：**已落地**。实现见 `internal/prompt/types/template.go`、`service/template_service.go`、`handler/template_handler.go`、`repository/template_repo.go`、`internal/prompt/module.go`、`migrations/0007_prompt_templates.up.sql`、`web/src/views/prompt/TemplatesView.vue`

---

## 1. 目的与范围

本文规定 Prompt 模板的对象模型、内置模板、版本机制、CRUD 与渲染端点、变量提取规则及前端交互，作为 P06-005「预设可复用 Prompt 模板」的落地说明。

模板是**可复用的 Prompt 文本片段**：用户自定义模板经变量占位符渲染后用于 Prompt 优化工具链；系统内置两个只读模板供参考与直接使用。本文不重复 `docs/05-prompt/01` 的引擎总体设计，也不重复收益计算（`09`）。

## 2. 模板对象与内置模板

`internal/prompt/types/template.go:24-49` 定义 `Template`（当前版本）与 `TemplateDetail`（当前版本 + 版本列表）。`Template` 字段：id、tenant_id、name、type、description、content、variables、version、status、builtin、created_at、updated_at。

类型合法值：`system_refine` / `history_compress` / `custom`；状态：`active` / `archived`。

两个内置模板（`types/template.go:65-102`），**不落库、由代码提供、只读**：

| ID | 名称 | 类型 | 变量 |
|---|---|---|---|
| `builtin-system-refine` | System Prompt 精炼 | `system_refine` | `task_description`、`protected_list`、`system_prompt` |
| `builtin-history-compress` | 历史对话压缩 | `history_compress` | `task_description`、`protected_list`、`history` |

内置模板 `Version=1`、`Status=active`、`Builtin=true`。`TemplateService.List` 把内置模板与租户自定义模板合并返回；`Get` / `Render` 放行内置 ID；`Update` 在 Service 层拒绝（`builtin template is read-only`），Repository 层再兜底（`template_repo.go:191-193`）。

## 3. 数据模型与版本机制

迁移 `0007_prompt_templates.up.sql`：

- `prompt_templates`：`version INT NOT NULL DEFAULT 1`，`UNIQUE(tenant_id, name)`。
- `prompt_template_versions`：`UNIQUE(template_id, version)`，级联删除，保存每次变更的 content 与 variables 快照。

版本递增流程（`internal/prompt/repository/template_repo.go:110-218`）：

1. `Create` 在同一事务写模板行与 v1 版本快照。
2. `Update` 用 `SELECT ... FOR UPDATE` 取当前版本与 `builtin`，`newVersion = currentVersion + 1`，同事务写新快照。
3. `Get` 详情按 version 升序列出全部版本（`template_repo.go:58-108`）；内置模板的版本是代码合成的单条快照（`template_service.go:48-68`）。

V1 **没有删除端点，也没有按历史版本渲染**的端点：`Render` 总是用 `Get` 返回的当前 content（`template_service.go:100-107`）。前端因此不提供删除按钮，避免无后端支撑的假 UI。

## 4. 端点与权限

`internal/prompt/module.go:96-100` 注册：

| 方法 | 路径 | 行为 |
|---|---|---|
| GET | `/api/v1/prompts/templates` | 列出内置 + 租户自定义 |
| POST | `/api/v1/prompts/templates` | 创建自定义模板 |
| GET | `/api/v1/prompts/templates/{id}` | 详情（含版本列表） |
| PUT | `/api/v1/prompts/templates/{id}` | 更新并生成新版本 |
| POST | `/api/v1/prompts/templates/{id}/render` | 用变量渲染，返回 `{"content": rendered}` |

请求体 `templateRequest`：`name` / `type` / `description` / `content` / `variables`；渲染体 `{variables: map[string]string}`。

权限（`internal/gateway/middleware/middleware.go:277-279`）：`/api/v1/prompts` 前缀 GET → `prompt:read`，POST/PUT → `prompt:write`。**渲染是 POST，因此后端要求 `prompt:write`**，尽管操作语义只读——这是当前口径，调用方需注意。

租户：`TemplateHandler.resolveTenant` 经 `gwmw.ResolveTenant` 解析，跨租户需 `tenant:switch`；仓储所有查询/写入带 `tenant_id`（`template_repo.go:25-36,59-68,180-205`）。

**ID 校验分层**：Handler 刻意不做 UUID 前置校验（`template_handler.go:72-75,114-115,135` 注释说明），否则内置 `builtin-*` ID 必然 400；Service 的 `validateTemplateID` 放行内置 ID、对自定义用严格 UUID 正则（`template_service.go:148-163`）。这一分层由 `internal/prompt/handler/template_handler_test.go` 的三个用例固化。

## 5. 变量自动提取规则

正则：`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`（`template_service.go:31`）。

- 占位符名允许 `A-Za-z0-9_.-`；`{{` 与 `}}` 内允许空白，提取时 Trim。
- `ExtractTemplateVariables` 按出现顺序去重返回（`:132-146`）。
- `normalizeTemplateInput`（`:165-200`）：`name` / `content` 必填；`type` 为空默认 `custom`，非法类型返回 `ErrInvalidParam`；**`variables` 留空时自动从 content 提取**，非空时仅 trim + 去重，不校验是否真的出现在内容中。
- 前端变量输入用 `[,\n]` 分隔（`TemplatesView.vue:73-76`），留空即交给后端提取。

## 6. 渲染语义与失败处理

`RenderTemplate`（`template_service.go:109-130`）：

- 按占位符首次出现顺序收集缺失变量，返回 `ErrInvalidParam`：`missing template variables: a, b`。
- **不做部分替换、不静默留空**：任一变量缺失即返回空字符串与错误。
- 内置模板能通过 `Get` 后正常渲染；非法自定义 ID 返回 `ErrInvalidParam`（400）；不存在的模板返回 `ErrNotFound`（404）。

## 7. 后端服务与仓储边界

- `TemplateService` 编排内置模板与自定义模板，持有 `TemplateStore` 端口（`service/template_service.go:14-29`）。
- `TemplateRepo` 实现租户过滤、事务与版本递增；内置模板无 store 时（`NewTemplateService(nil)`）仍可 List/Get/Render，便于测试与降级。
- Handler 只做请求解析、租户解析与响应封装，所有 ID 与业务校验下沉 Service（见 §4）。

## 8. 前端交互

- 管理页 `web/src/views/prompt/TemplatesView.vue`：列表（名称/类型/说明/变量/版本/来源/状态）、新建与编辑弹窗、详情抽屉展示版本时间线；`canWrite = auth.can('prompt:write')`，内置模板不显示编辑入口，点击编辑提示只读。
- 工具箱 `web/src/views/prompt/ToolsView.vue` 的「模板渲染」Tab：选择模板 + 变量 JSON，`JSON.parse` 失败提示「变量必须是 JSON 对象」，渲染失败展示后端错误，并有跳转管理页创建模板的提示。
- 路由 `/prompt/templates`（`web/src/router/index.ts`）、菜单项与 active 高亮映射（`web/src/layouts/MainLayout.vue`），守卫要求 `prompt:read`。
- API 封装 `web/src/api/modules/prompts.ts`：`listTemplates` / `getTemplate` / `createTemplate` / `updateTemplate` / `renderTemplate`。

## 9. 验收口径与交叉引用

- [x] `List` 返回 2 个内置模板 + 租户自定义模板
- [x] 内置模板详情与渲染返回 200，非法 ID 返回 400（`template_handler_test.go`）
- [x] 内置模板更新被 Service 与 Repository 双重拒绝
- [x] 变量留空时按 `{{var}}` 自动提取、顺序去重（`template_service_test.go`）
- [x] 缺变量时报错且不部分替换（`template_service_test.go`）
- [x] 编辑生成新版本，详情列出全部版本（`template_repo.go`）
- [x] 无删除端点，前端无删除按钮
- [x] 前端三个 CRUD API 均被页面实际调用（`prompts.ts` / `TemplatesView.vue`）

| 文档 | 关系 |
|---|---|
| `docs/05-prompt/01-Prompt引擎总体设计.md` §16.5/§18 | 表设计与 API 规划，本文展开到迁移 0007 实际 DDL |
| `docs/05-prompt/09-Prompt优化收益计算规范.md` | 体例参考；模板渲染的收益归属不在本文 |
| `docs/HELP.md` §3.5.1、端点清单 | 用户操作口径 |
| `docs/15-user-guide/05-Prompt优化使用.md:64-70` | curl 示例 |
| `docs/15-user-guide/11-认证与权限管理.md:61-62` | 权限码清单 |
| `docs/14-ai-development/tasks/phase-06-上下文压缩与验证/README.md:75-80` | 阶段任务背景 |
