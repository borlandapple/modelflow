# Phase 04 - Prompt 分析与规则优化

> 📌 **历史快照**：下方任务清单保留 2026-11 阶段规划时的原始勾选状态，仅作历史记录；相关模块均已实现并验收。现行能力以 `docs/HELP.md`、`docs/03-api/` 与 `docs/13-operations/08-系统调优清单.md` 为准。

**阶段编号：** P04  
**优先级：** P1（可与 P02/P03 并行，但晚于 P00）  
**前置依赖：** P00 项目基础设施  
**目标产出：** Prompt 结构分析 + 保护片段识别 + 规则压缩优化器  

---

## 1. 阶段目标

实现 Prompt Engine 的**基础能力层**（无 AI 模型调用的纯规则处理）：

1. Prompt 结构分析（识别 System / Developer / User / Tool 等片段）。
2. 保护片段识别（代码块、数字、变量名、特殊格式）。
3. 规则压缩优化器（去重、冗余精简、历史对话压缩）。
4. 优化后验证（关键内容未丢失）。
5. 原始 Prompt 与优化版本的快照保存。

> Phase 04 只做**规则优化**，Phase 05 再加入**智能优化**（调用模型改写）。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| Prompt 引擎总体设计 | `docs/05-prompt/01-Prompt引擎总体设计.md` |
| Prompt 分析器设计 | `docs/05-prompt/02-Prompt分析器设计.md` |
| Prompt 规则优化器设计 | `docs/05-prompt/03-Prompt规则优化器设计.md` |
| Prompt 验证器设计 | `docs/05-prompt/07-Prompt验证器设计.md` |

---

## 3. 模块目录

```
internal/prompt/
├── service/
│   └── prompt_engine.go              # 主流程编排
├── repository/
│   ├── optimization_record_repo.go   # 原始/优化快照
│   └── optimization_rule_repo.go     # 优化规则配置
├── types/
│   ├── message.go                    # 标准化 Prompt 片段
│   ├── protected_fragment.go        # 保护片段标记
│   ├── optimization.go               # 优化结果
│   └── rule.go                       # 规则定义
├── interface/
│   └── prompt.go                     # 对外接口
├── analyzer/
│   ├── structure_analyzer.go        # 结构分析（角色/片段识别）
│   ├── protection_detector.go        # 保护片段识别
│   └── duplicate_detector.go         # 重复内容检测
├── optimizer/
│   ├── rule_compressor.go            # 规则压缩主流程
│   ├── system_prompt_trimmer.go      # System Prompt 精简
│   ├── history_compressor.go         # 历史对话压缩（近因保留）
│   └── whitespace_compressor.go      # 空白/换行压缩
├── validator/
│   └── prompt_validator.go           # 优化后验证（关键内容未丢失）
└── module.go
```

---

## 4. 任务清单

### TASK-P04-001 结构分析器

- [ ] 识别消息角色：system / developer / user / assistant / tool
- [ ] 识别 System Prompt 段（来自系统、开发者指令）
- [ ] 识别 Tool Definition / Function Schema
- [ ] 识别 JSON Schema
- [ ] 识别多轮对话中的历史消息
- [ ] 输出标准化的 `AnalyzedPrompt` 结构

### TASK-P04-002 保护片段识别器

**核心原则：以下内容绝不被优化器修改**

- [ ] Markdown 代码块（`` ``` `` 包裹内容）
- [ ] 内联代码（`` `...` ``）
- [ ] 数字、金额、日期、版本号、ID（匹配正则）
- [ ] API 路径（`/api/v1/...`）
- [ ] 变量名 / 函数名（驼峰 / 下划线）
- [ ] 文件名（`config.yaml`、`main.go`）
- [ ] URL
- [ ] 用户明确标记 `<!-- PROTECTED -->` 的段
- [ ] 输出格式化为 `ProtectedFragment{Start, End, Type, Original}`

### TASK-P04-003 重复内容检测

- [ ] 历史消息中的重复语句/段落检测（基于 SimHash 或 MinHash）
- [ ] 完全相同的历史 assistant/user 对 → 标记为可压缩
- [ ] System Prompt 与 User 消息中重复的指令 → 标记 System 优先

### TASK-P04-004 System Prompt 精简器

- [ ] 移除 System Prompt 中与任务无关的冗长描述
- [ ] 移除 System Prompt 中的示例代码（只保留核心规则）
- [ ] 移除重复规则
- [ ] 保留所有标记为 Protected 的内容
- [ ] 支持白名单/黑名单关键词

### TASK-P04-005 历史对话压缩器

- [ ] 保留最近 N 轮（可配置，默认 6 轮）完整对话
- [ ] 更早的对话只保留摘要（提取用户意图 + assistant 关键输出）
- [ ] 历史中的大段日志/代码 → 只保留关键行
- [ ] Protected 片段在历史压缩中**始终保留完整**

### TASK-P04-006 空白压缩器

- [ ] 连续空行压缩为 1 行
- [ ] 行首行尾空白裁剪
- [ ] 连续空格压缩为 1 个（代码块内除外）

### TASK-P04-007 优化后验证器

- [ ] **关键语义检查**：Protected 片段在优化后必须完整存在
- [ ] **角色完整性**：system 段不允许被删除
- [ ] **Tool 完整性**：所有 Tool Definition 必须保留
- [ ] **Token 减少检查**：优化后 Token 应低于优化前；反而增加则自动回滚
- [ ] **长度检查**：优化后内容长度不低于原长度的 60%（过度压缩风险）
- [ ] 任何一项验证失败 → 自动回滚到原始 Prompt + 记录日志

### TASK-P04-008 Optimization 记录存储

- [ ] 原始 Prompt 快照入库
- [ ] 优化后 Prompt 快照入库
- [ ] 优化元数据（哪些规则被触发、Token 减少量）
- [ ] 可追溯：request_id → optimization_id → 原始 + 优化版本

### TASK-P04-009 Prompt Interface

```go
// 由 Application 定义，Prompt 模块实现

type PromptOptimizer interface {
    // 执行规则优化
    Optimize(ctx context.Context, req *PromptRequest) (*OptimizedPrompt, error)
    // 验证优化结果（单独调用，用于测试/管理）
    Validate(ctx context.Context, optimized *OptimizedPrompt, original *PromptRequest) (*ValidationResult, error)
}

type PromptRequest struct {
    RequestID   string
    Messages    []Message
    ModelID     string
    OptimizeAll bool  // 是否同时开启智能优化（Phase 05 实现）
}
```

### TASK-P04-010 单元测试

- [ ] 保护片段识别测试（每个类型至少 3 个用例）
- [ ] 规则压缩后 Protected 内容必须完整保留
- [ ] Token 计数减少验证
- [ ] 优化后反而增加 → 自动回滚测试
- [ ] 边界条件：空 Prompt、仅 System Prompt、超长历史对话

---

## 5. 验收标准

| # | 标准 | 验证方式 |
|---|---|---|
| 1 | Protected 片段零丢失 | 100 个含代码/数字/URL 的 Prompt，优化后 grep 检查 |
| 2 | Token 减少 | 规则优化平均减少 10-20% Token |
| 3 | 自动回滚 | 规则优化后 Token 反而增加时，自动回退到原始 Prompt |
| 4 | 快照可追溯 | 任意一次优化可查到原始和优化版本 |
| 5 | 不调用模型 | Phase 04 全程无 Provider 调用，纯规则处理 |

---

## 6. 与 Phase 05 / 06 的边界

```
Phase 04（当前）          Phase 05              Phase 06
─────────────          ──────────            ──────────
结构分析                  智能改写（LLM）       上下文压缩引擎
保护识别                  Prompt 改写器         模型适配引擎
规则压缩                  Prompt 翻译器         Prompt 验证器（高级）
验证器（基础）                                  优化收益计算
快照存储
```

Phase 04 完成后，Prompt Engine 具备基础优化能力，可独立用于生产。Phase 05/06 在其之上叠加更强能力。
