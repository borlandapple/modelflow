# Phase 08 - 质量引擎

> 📌 **历史快照**：§6 描述的是 2026-11-19 阶段完成时的设计取舍。其后 LLM Judge、Docker 代码沙箱、多维评分/画像/7 态建议均已补齐（见 §7 与 CHANGELOG [Unreleased]），现行能力以 `docs/HELP.md` 与 `docs/07-quality/` 为准。

**阶段编号：** P08  
**优先级：** P1（依赖 P00；可与 P02-P07 并行早期开发）  
**前置依赖：** P00 项目基础设施  
**目标产出：** Quality Engine 完整实现 + 质量失败升级机制  

---

## 1. 阶段目标

为 ModelFlow AI 提供模型输出质量验证能力：

1. **结构验证**：JSON Schema 合规性、输出格式正确性。
2. **语义质量评估**：任务完成度、内容正确性（规则级 + 可选 LLM 评估）。
3. **质量失败分类**：区分可重试错误 vs 需要模型升级的错误。
4. **质量反馈闭环**：质量结果反馈给 Router，影响后续模型选择。
5. **代码输出测试**：代码类输出可执行验证（V1.0 基础版）。
6. **安全沙箱**（阶段规划为 V1.0 预留、Feature Flag 关闭；**后续已补齐**：`MOMELFLOW_FEATURE_CODE_SANDBOX` + 独立 Worker 执行 Docker 作业，详见 `docs/HELP.md` 与 `docs/15-user-guide/06-质量引擎使用.md`）。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| Quality Engine 总体设计 | `docs/07-quality/01-Quality Engine总体设计.md` |
| 模型输出结构验证规范 | `docs/07-quality/02-模型输出结构验证规范.md` |
| 语义质量评估规范 | `docs/07-quality/03-语义质量评估规范.md` |
| 质量失败与模型升级规范 | `docs/07-quality/04-质量失败与模型升级规范.md` |
| 代码输出测试与安全沙箱设计 | `docs/07-quality/05-代码输出测试与安全沙箱设计.md` |

---

## 3. 模块目录

```
internal/quality/
├── service/
│   ├── quality_service.go             # 主流程编排
│   └── upgrade_coordinator.go          # 质量失败后的升级协调
├── repository/
│   ├── quality_result_repo.go          # 质量结果存储
│   └── model_quality_history_repo.go   # 模型历史质量表现
├── types/
│   ├── quality_result.go               # 评估结果
│   ├── failure_category.go             # 失败分类
│   └── upgrade_decision.go             # 升级决策
├── interface/
│   └── quality.go
├── validator/
│   ├── json_schema_validator.go        # JSON Schema 验证
│   ├── format_validator.go             # 输出格式验证（XML、Markdown 代码块等）
│   └── rule_validator.go               # 规则级语义检查（关键词、格式约束）
├── evaluator/
│   ├── semantic_evaluator.go           # 语义质量评估（可选 LLM）
│   ├── code_evaluator.go              # 代码输出测试（编译/运行）
│   └── task_completion_evaluator.go    # 任务完成度评估
└── module.go
```

---

## 4. 任务清单

### TASK-P08-001 质量评估主流程

```
QualityService.Evaluate(ctx, request, model_output) →

1. 结构验证（快速、必做）
   ├─ JSON Schema 合规性（如果请求指定了 response_format）
   ├─ 输出格式正确性（代码块闭合、标签闭合）
   └─ 空输出检测
   └─ 结构失败 → 标记 STRUCTURE_ERROR

2. 规则级语义检查（快速、必做）
   ├─ 用户指定的关键词是否出现
   ├─ 代码输出是否包含必需的函数名/类名
   └─ 格式约束是否满足
   └─ 规则失败 → 标记 RULE_VIOLATION

3. 代码输出测试（条件触发）
   ├─ 如果输出是代码且语言可编译 → 编译 + 基础测试
   └─ 编译失败 → 标记 CODE_TEST_FAILED

4. LLM 语义评估（可选，V1.0 可延后）
   ├─ 用轻量模型判断输出是否满足用户原始意图
   └─ 耗时较长，默认 Feature Flag 关闭

5. 质量评分（0-100）+ 失败分类
```

### TASK-P08-002 JSON Schema 验证器

- [x] 使用 `github.com/xeipuuv/gojsonschema` 或等效库
- [x] 模型输出能被解析为 JSON → 用请求中的 response_format 验证
- [x] 验证错误信息转化为 QualityFailure 结构

### TASK-P08-003 规则级语义评估

- [x] **关键词检查**：用户 Prompt 中的关键名词/动词是否出现在输出中
- [x] **格式约束检查**：
  - 是否要求输出 Markdown 表格
  - 是否要求输出 JSON
  - 是否要求输出特定语言
- [x] **代码检查**：
  - 是否包含必需的函数名
  - 是否包含必需的 import
  - 代码块是否正确闭合

### TASK-P08-004 代码输出测试（基础版）

V1.0 只做安全的编译检查，**不运行**（沙箱 Feature Flag 默认关闭）：

- [x] **Go 代码**：`go vet` + `go build`（用临时目录）
- [x] **Python 代码**：`python -c "import ast; ast.parse(code)"`
- [x] **TypeScript/JS**：`tsc --noEmit`
- [x] 编译/语法错误 → 标记 CODE_TEST_FAILED

### TASK-P08-005 质量失败分类

| 分类 | 含义 | 触发模型升级？ |
|---|---|---|
| `STRUCTURE_ERROR` | JSON 解析失败、Schema 不合规 | ✅ 是 |
| `RULE_VIOLATION` | 缺少必需关键词/格式 | ✅ 是 |
| `CODE_TEST_FAILED` | 代码编译/语法失败 | ✅ 是 |
| `SEMANTIC_POOR` | 语义质量差（可选 LLM 评估） | ✅ 是 |
| `PARTIAL_OK` | 部分通过、部分缺失 | ❌ 默认不升级，记录 Warning |
| `UNKNOWN` | 无法判断 | ❌ 不升级 |

### TASK-P08-006 质量升级协调

```
Quality 评估完成 → 返回 QualityResult 给 Application

Application 根据 result.upgrade_decision 判断：
  - UPGRADE_NEEDED → 调用 Router 重新选择（更高能力等级候选）
  - CONTINUE → 使用当前结果
  - ACCEPT_WITH_WARNING → 使用当前结果 + 在 metadata 中加 warning
```

### TASK-P08-007 质量历史反馈

- [x] 每次质量结果入库
- [x] 按模型 ID 聚合：成功率、平均质量分、各类失败次数
- [x] Router 调用 `GetModelQualityHistory(ctx, modelID)` 获取历史质量
- [x] 新模型（无历史数据）使用保守默认值

### TASK-P08-008 Quality Interface

```go
type QualityEvaluator interface {
    Evaluate(ctx context.Context, req QualityRequest) (*QualityResult, error)
}

type QualityRequest struct {
    RequestID    string
    OriginalPrompt string
    ModelOutput   string
    ModelID       string
    OutputFormat  string   // json / markdown / code / text
    RequiredKeywords []string
    CodeLanguage  string   // go / python / typescript / ...
}

type QualityResult struct {
    Score           float64  // 0-100
    Passed          bool
    FailureCategory FailureCategory
    UpgradeDecision UpgradeDecision  // UPGRADE_NEEDED / CONTINUE / ACCEPT_WITH_WARNING
    Details         []string
}
```

### TASK-P08-009 管理后台 API

- [x] `GET /api/v1/quality/results?request_id=xxx`
- [x] `GET /api/v1/quality/history?model_id=xxx` — 模型历史质量表现
- [x] `GET /api/v1/quality/stats` — 全局质量统计

### TASK-P08-010 单元测试

- [x] JSON Schema 验证测试
- [x] 规则级关键词检查测试
- [x] 代码编译检查测试（Go / Python / TS / JS；golden 正反例 + 工具链缺失 skipped 路径，2026-11-25 P1-8 补齐）
- [x] 质量失败 → 升级触发路径测试
- [x] 部分通过 → 不升级测试

---

## 5. 验收标准

| # | 标准 | 验证 |
|---|---|---|
| 1 | JSON Schema 零容忍 | 输出不合法时标记 STRUCTURE_ERROR |
| 2 | 代码可编译 | Go/Python/TS 代码能通过语法/编译检查 |
| 3 | 升级自动触发 | 质量评估失败 → 自动调用下一候选模型 |
| 4 | 历史反馈生效 | 某模型质量差 → Router 评分降低 → 减少被选中 |
| 5 | 不阻塞主请求 | Quality Engine 耗时不超过 Provider 调用耗时的 20% |

---

## 6. 设计注意事项

| 项 | 说明 |
|---|---|
| LLM 语义评估 | 历史规划：默认关闭避免额外延迟与成本；**现已补齐** LLM Judge（`MOMELFLOW_FEATURE_JUDGE_ENABLED`，默认关闭） |
| 代码沙箱 | 历史规划：只做编译/语法检查；**现已补齐** Docker 隔离执行（`MOMELFLOW_FEATURE_CODE_SANDBOX`） |
| 流式 Quality | 仍不支持流中升级，流完成后统一评估（现行设计如此） |

---

## 7. 实现说明（2026-11-19）

已实现并验证（迁移 0010；单测 + PG 集成测试 + 端到端 json_schema 升级链全部通过）：

- 结构验证（手写 stdlib JSON Schema 子集校验器：type/properties/required/items/enum/const/pattern/长度/范围/additionalProperties/本地 $ref，重复键与多顶层值走查，UseNumber 大整数安全）→ STRUCTURE_ERROR。
- 规则级语义（关键词/章节，经 `metadata.modelflow_quality` hint 或 response_format 推导）→ RULE_VIOLATION / PARTIAL_OK。
- 代码编译检查（go vet+build、python ast、tsc）→ CODE_TEST_FAILED；工具链缺失或片段无 package 记 skipped 不失败。
- 评分：structure 50 / semantic 30 / code 20 按适用段归一化，结构硬失败一票否决 0 分，阈值 75。
- 升级编排：Application（ChatService）沿用路由候选序列，call_type='upgrade' + parent_call_id 血缘，最多 1 次；流式完成后评估不升级。
- 质量历史回灌路由：RoutingService.SetQualityReader（样本 ≥5 覆盖静态 quality_scores，60s 缓存）。
- response_format 已端到端透传（gateway → provider 请求；openai/deepseek 复用兼容适配器；ollama 映射 format=json）。
- 管理 API：/api/v1/quality/results、/history、/stats。
- 代码编译检查测试（P1-8 补齐）：`internal/quality/evaluator/code_evaluator_test.go` + `testdata/` golden 样例，Python 3 例（含 async）、TS 2 例、JS 2 例正反，另有强制清空 PATH 的 skipped 路径 4 例（CI 必然执行）；修复 JS 检查缺 `--allowJs --checkJs` 导致合法片段误报的问题。
- 本期不做（2026-11-19 阶段快照，按 README §6 与裁决）：LLM Judge（Flag 预留）、Docker 沙箱、多维评分体系/独立 profile 表（docs/07-quality 详细设计）、SuggestedAction 7 态（用 README 三态，与 quality_results CHECK 一致）。
- 上述"本期不做"项已在后续版本全部补齐（见 CHANGELOG [Unreleased]）：LLM Judge 语义评估（P1-1，`MOMELFLOW_FEATURE_JUDGE_ENABLED`）、Docker 代码沙箱（P1-2，`MOMELFLOW_FEATURE_CODE_SANDBOX`）、质量多维评分/画像/7 态建议（P1-3）。验收清单各项均已勾选。
