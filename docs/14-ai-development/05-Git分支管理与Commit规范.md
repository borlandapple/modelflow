# ModelFlow AI Git 分支管理与 Commit 规范

**文档编号：** MF-DEV-GIT  
**版本：** V1.0  
**适用阶段：** 全项目生命周期  
**目标：** 统一多人 / 多 AI 工具协作时的 Git 使用方式  

---

# 1. 文档目的

ModelFlow AI 采用 AI 编程工具 + 开发者协作模式。2+ 个 AI 工具可能同时开发不同模块，必须有统一的 Git 规范才能避免冲突、保证可追溯、支持代码评审和自动化发布。

---

# 2. 分支策略

## 2.1 分支模型

采用简化的 **Git Flow** 变体：

```text
main ──────────────────────────────────────────────── (生产)
  │  
  └── release/v1.0.0 ──────── (发布分支)
  │      │
  │      └── hotfix/xxx  ──── (紧急修复)
  │
  └── develop ─────────────── (开发集成分支)
         │
         ├── feat/provider-ollama
         ├── feat/router-algorithm
         ├── feat/prompt-engine
         └── fix/budget-race-condition
```

## 2.2 分支定义

| 分支 | 命名模式 | 来源 | 合并目标 | 说明 |
|---|---|---|---|---|
| `main` | 固定 | — | — | 生产稳定版本，保护分支，直接 push 禁止 |
| `develop` | 固定 | — | — | 开发集成分支，所有 feature 最终合入此处 |
| `release/vX.Y.Z` | `release/v*` | `develop` | `main` + `develop` | 发布准备分支，在此做最后测试 |
| `feat/<模块>-<功能>` | `feat/*` | `develop` | `develop` | 新功能开发 |
| `fix/<问题>-<简述>` | `fix/*` | `develop` | `develop` | 普通 Bug 修复 |
| `hotfix/<问题>-<简述>` | `hotfix/*` | `main` | `main` + `develop` | 生产紧急修复 |
| `refactor/<模块>-<简述>` | `refactor/*` | `develop` | `develop` | 重构，不改行为 |
| `docs/<主题>` | `docs/*` | `develop` | `develop` | 文档更新 |
| `test/<模块>-<场景>` | `test/*` | `develop` | `develop` | 测试补充 |

## 2.3 模块前缀速查

| 前缀 | 对应模块目录 |
|---|---|
| `provider` | internal/provider |
| `router` | internal/router |
| `prompt` | internal/prompt |
| `quality` | internal/quality |
| `cost` | internal/cost |
| `budget` | internal/budget |
| `gateway` | internal/gateway |
| `auth` | internal/auth |
| `model` | internal/model |
| `worker` | internal/worker |
| `frontend` | web/ |
| `deploy` | deployments/ |

## 2.4 分支生命周期

```
创建 → 开发 → PR → Code Review → CI 通过 → 合并 → 删除
```

- 单个分支建议存活不超过 **3 天**，大任务拆小。
- 分支合并后立即删除（远程和本地）。
- 禁止在 `main` 和 `develop` 上直接开发。

---

# 3. Commit 规范

## 3.1 Conventional Commits 格式

```text
<type>(<scope>): <subject>

[可选 body]

[可选 footer]
```

## 3.2 Type 定义

| Type | 说明 | 示例 |
|---|---|---|
| `feat` | 新功能 | `feat(provider): add Ollama adapter` |
| `fix` | Bug 修复 | `fix(budget): resolve race condition in reservation` |
| `refactor` | 重构（不改行为） | `refactor(router): extract scoring into separate file` |
| `perf` | 性能优化 | `perf(database): add index on request_logs.created_at` |
| `docs` | 文档变更 | `docs(api): update error code table` |
| `style` | 格式调整（不影响逻辑） | `style(go): run gofmt` |
| `test` | 测试补充/修改 | `test(cost): add unit tests for token calculator` |
| `chore` | 构建/工具/依赖 | `chore(deps): bump golangci-lint to v1.60` |
| `ci` | CI/CD 变更 | `ci: add github actions for lint` |
| `build` | 构建系统变更 | `build: optimize Dockerfile layer caching` |
| `revert` | 回滚 | `revert: revert feat(prompt): intelligent optimizer` |

## 3.3 Scope 定义

Scope 对应受影响的模块或目录：

| Scope | 说明 |
|---|---|
| `provider` | Provider 模块 |
| `router` | Router 模块 |
| `prompt` | Prompt Engine |
| `quality` | Quality Engine |
| `cost` | Cost & Accounting |
| `budget` | Budget 管理 |
| `gateway` | Gateway / API |
| `auth` | 认证授权 |
| `model` | Model Registry |
| `worker` | Worker |
| `frontend` | Vue 3 前端 |
| `deploy` | Docker / 部署 |
| `db` | 数据库 schema / 迁移 |
| `api` | API 规范 / 接口 |
| `infra` | pkg/ 基础设施 |
| `config` | 配置 / 环境变量 |
| `security` | 安全相关 |
| `docs` | 项目文档 |
| `ai-dev` | AI 编程任务 / 模板 |

## 3.4 Subject 规则

| 规则 | 正确示例 | 禁止示例 |
|---|---|---|
| 祈使句，现在时 | `add Ollama adapter` | `added Ollama adapter` / `adds Ollama adapter` |
| 不超过 50 字符 | `fix budget race condition` | `fix the race condition that occurs when multiple concurrent requests try to reserve budget for the same API key and causes inconsistency` |
| 末尾不加句号 | `update config loading order` | `update config loading order.` |
| 小写开头（除非是专有名词） | `refactor Provider interface` | `Refactor provider interface` |

## 3.5 Body 规则（可选）

当变更较大或需要解释"为什么"时写 body：

```text
feat(router): add latency predictor

- Use historical Provider response times to build per-model latency profiles
- EWMA smoothing with alpha=0.3 for recent data emphasis
- Fallback to static defaults when insufficient history exists
- Related: MF-06-005 成本与延迟预测算法设计
```

## 3.6 Footer 规则

```text
# 关联 Issue / 任务
Refs: TASK-PHASE02-003

# Breaking Change
BREAKING CHANGE: Provider.Execute signature now returns (*ProviderResult, error)
  instead of (ProviderResult, error). All adapters must be updated.
  Migration: add pointer return to Execute method.

# 关联文档
See: docs/04-provider/01-Provider插件架构设计.md
```

## 3.7 完整示例

```text
feat(provider): add Ollama adapter with health check

- Implement Ollama-specific chat completion parsing
- Add /api/tags health probe
- Handle Ollama's native token counting
- Support model pull on first use

Closes: TASK-PHASE02-001
Refs: docs/04-provider/02-Ollama适配器开发规范.md
```

---

# 4. AI 编程工具协作规范

## 4.1 分支所有权

每个 AI 工具开发**独立模块**时：

```text
AI-Tool-A → feat/provider-ollama         # Ollama 适配器
AI-Tool-B → feat/router-complexity       # 复杂度识别
AI-Tool-C → feat/prompt-rule-compressor  # 规则压缩
```

**禁止**两个 AI 工具同时写同一个文件。如果接口定义在公共文件，由**先完成的一方**负责写入，另一方通过 rebase 获取。

## 4.2 公共接口变更

当两个模块依赖同一个 interface 时：

1. **需求阶段**：在架构文档中定义好 interface（本文档集已完成）。
2. **开发阶段**：如果需要变更，先在 PR 中说明并由人评审。
3. **禁止** AI 工具擅自修改其他模块已经依赖的 interface。

## 4.3 Commit 频率

AI 工具完成一个**逻辑单元**后立即 commit + push：

```text
❌ 坏：写了 50 个文件才 commit，冲突时难以解决
✅ 好：每完成一个文件/一个函数组 → commit → push
```

建议 AI 工具 commit 粒度：

```text
- 完成一个 Go interface 定义 → commit
- 完成一个 Adapter 的 Execute 方法 → commit  
- 完成一个单元测试文件 → commit
- 修复一个 bug → commit
```

## 4.4 冲突处理

```bash
# 1. 同步最新 develop
git fetch origin
git rebase origin/develop

# 2. 如果有冲突
# 人类开发者处理冲突（AI 工具不要自己解决冲突）
# 冲突标记两侧写好注释，说明两边意图

# 3. rebase 完成后
git push --force-with-lease
# 注意：只 force 自己的 feature 分支，禁止 force main/develop
```

---

# 5. Pull Request 规范

## 5.1 PR 标题

```text
[type](scope): <brief description>
```

与 commit 格式相同，便于从 PR 标题直接理解变更。

## 5.2 PR 模板

```markdown
## 变更类型
- [ ] feat (新功能)
- [ ] fix (Bug 修复)
- [ ] refactor (重构)
- [ ] test (测试)
- [ ] docs (文档)
- [ ] perf (性能)
- [ ] chore (构建/工具)

## 变更说明
<!-- 简要说明做了什么，为什么 -->

## 关联文档
<!-- 列出对应的设计文档 -->
- docs/xx/xx.md

## 关联任务
<!-- refs: TASK-xxx -->

## 测试验证
- [ ] `go test ./...` 通过
- [ ] `golangci-lint run ./...` 通过
- [ ] 手动测试通过（如有）

## 截图/录屏（前端变更）
<!-- 如有 -->

## 风险说明
<!-- 是否影响现有功能？是否有 breaking change？ -->
```

## 5.3 PR 大小限制

| 变更规模 | 建议 |
|---|---|
| ≤ 10 文件 / ≤ 300 行 | 直接提 |
| 10-30 文件 / 300-800 行 | 考虑拆成多个 PR |
| > 30 文件 / > 800 行 | **必须拆分**，否则难以评审 |

## 5.4 Code Review 要点

评审者重点关注：

| 维度 | 检查项 |
|---|---|
| 架构合规 | 是否遵守模块边界？是否直接依赖了不该依赖的实现？ |
| 错误处理 | 每个 error 是否都被处理？是否有吞错？是否有 panic？ |
| 安全 | 是否硬编码密钥？SQL 是否参数化？是否有 SSRF 风险？ |
| 测试 | 是否有单元测试覆盖核心逻辑？ |
| 规范 | 命名、格式、lint 是否通过？ |
| 性能 | 是否有明显的 N+1 查询？goroutine 泄漏？ |

---

# 6. 禁止事项（强规则）

| # | 禁止 | 原因 |
|---|---|---|
| 1 | 直接 push 到 `main` 或 `develop` | 绕过 CI/CD 和 Code Review |
| 2 | `git push --force` 到公共分支 | 覆盖他人提交 |
| 3 | commit 消息用中文（主体） | 团队协作语言统一英文；scope 可用中文模块名的英文缩写 |
| 4 | commit 包含密钥、密码、`.env` 文件 | 安全风险，立即泄露 |
| 5 | `git add .` 不加选择 | 可能提交临时文件 |
| 6 | 在 feature 分支上 merge main 解决冲突 | 应该 rebase |
| 7 | 长时间不 push（>1 天） | 增加冲突概率 |
| 8 | AI 工具在没有人审的情况下自行合并 PR | AI 生成代码必须有人类把关 |

---

# 7. Git Hooks 建议

项目根目录 `.githooks/pre-commit`：

```bash
#!/bin/bash
# 运行 gofmt 和 goimports
gofmt -l . | grep -v vendor | xargs -r gofmt -w
goimports -l . | grep -v vendor | xargs -r goimports -w

# 运行 golangci-lint（staged files）
golangci-lint run --new-from-rev HEAD

# 前端 lint（如果 web/ 有变更）
if git diff --cached --name-only | grep -q "^web/"; then
    cd web && npx eslint . --max-warnings=0
fi
```

启用：

```bash
git config core.hooksPath .githooks
chmod +x .githooks/pre-commit
```

---

# 8. 验收标准

1. 所有分支命名符合本文档的 `<type>/<scope>-<desc>` 模式。
2. 所有 commit 消息符合 Conventional Commits 格式。
3. PR 有标题、有描述、有关联文档。
4. PR 合入前至少 1 人 Review + CI 全绿。
5. 仓库 `.gitignore` 正确排除 `.env`、临时文件、IDE 文件。
6. 无硬编码密钥提交到仓库历史中。
