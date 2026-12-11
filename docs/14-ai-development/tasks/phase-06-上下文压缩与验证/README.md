# Phase 06 - 上下文压缩与验证

> 📌 **历史快照**：下方任务清单保留 2026-11 阶段规划时的原始勾选状态，仅作历史记录；相关模块均已实现并验收。现行能力以 `docs/HELP.md`、`docs/03-api/` 与 `docs/13-operations/08-系统调优清单.md` 为准。

**阶段编号：** P06  
**优先级：** P2（依赖 P04）  
**前置依赖：** P00 + P04  
**目标产出：** 上下文压缩引擎 + 模型适配引擎 + 优化收益计算  

---

## 1. 阶段目标

在 Prompt Engine 基础上补充：

1. **上下文压缩引擎**：当 Token 接近模型上下文窗口限制时自动压缩。
2. **模型适配引擎**：根据目标模型能力调整 Prompt 格式（如 Claude 的 XML 风格、OpenAI 的 Tool Call 格式）。
3. **高级验证器**：多维度验证优化后 Prompt 的质量。
4. **优化收益计算**：量化 Prompt 优化节省了多少成本。
5. **Prompt 模板管理**：预设可复用的 Prompt 模板。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| 上下文压缩引擎设计 | `docs/05-prompt/05-上下文压缩引擎设计.md` |
| 模型适配引擎设计 | `docs/05-prompt/06-模型适配引擎设计.md` |
| Prompt 验证器设计 | `docs/05-prompt/07-Prompt验证器设计.md` |
| Prompt 模板管理设计 | `docs/05-prompt/08-Prompt模板管理设计.md` |
| Prompt 优化收益计算规范 | `docs/05-prompt/09-Prompt优化收益计算规范.md` |

---

## 3. 任务清单

### TASK-P06-001 上下文压缩引擎

- [ ] 检测 Prompt Token 是否接近目标模型的上下文窗口限制（阈值：窗口的 80%）
- [ ] 超过阈值时触发压缩
- [ ] 压缩策略：
  1. 最近 N 轮完整保留（N 可配置）
  2. 历史对话用 LLM 生成摘要（或用 Phase 04 规则压缩历史）
  3. System Prompt 中冗长示例移除
  4. Tool Definition 中移除当前任务未使用的工具
- [ ] 压缩后验证：Token < 窗口 80% + Protected 完整

### TASK-P06-002 模型适配引擎

- [x] **OpenAI 风格**：System 消息独立、`tools` / `tool_choice` 格式
- [x] **Claude 风格**：`\n\nHuman:` / `\n\nAssistant:` 分隔、XML 风格 system prompt
- [x] **Ollama 风格**：支持各种 template（llama3、qwen2、chatml）
- [x] **DeepSeek 风格**：与 OpenAI 兼容，额外支持 `reasoning_content`
- [x] Adapter 根据目标模型自动选择转换逻辑
- [x] P2-8 能力维度扩展：多模态/推理/Prompt Cache/参数白名单 + 能力状态与来源元数据；Model Registry 能力优先、Provider 默认配置兜底（`GET /api/v1/models/{id}/capabilities`）

### TASK-P06-003 高级验证器

在 Phase 04 基础上增加：

- [x] **JSON Schema 完整性**：Tool Definition 中的 JSON Schema 不被破坏
- [x] **角色切换合法性**：user → assistant → user 的交替不被破坏
- [x] **Token 窗口适配**：适配后 Token 不超过目标模型窗口
- [x] **模型特有字段**：适配后符合目标模型 API 要求

### TASK-P06-004 优化收益计算

- [ ] 记录每次优化：原始 Token、优化后 Token、优化模型成本
- [ ] 节省率 = (原始 Token - 优化后 Token) / 原始 Token
- [ ] 净收益 = 节省费用 - 优化费用
- [ ] 按 Provider / 模型 / 时间维度聚合统计
- [ ] 提供管理后台查询接口

### TASK-P06-005 Prompt 模板管理

- [x] 内置优化模板（System Prompt 精炼、历史压缩等）
- [x] 管理后台可自定义模板
- [x] 模板支持变量占位（`{{task_description}}`、`{{protected_list}}`）
- [x] 模板版本化

### TASK-P06-006 单元测试

- [ ] 上下文压缩触发条件测试
- [x] 各模型风格转换测试（OpenAI / Claude / Ollama / DeepSeek）
- [x] JSON Schema 完整性验证测试
- [ ] 收益计算准确性测试

---

## 4. 验收标准

| # | 标准 | 验证 |
|---|---|---|
| 1 | 上下文不溢出 | 长对话接近窗口限制时自动压缩后能成功调用 |
| 2 | 模型适配正确 | 同一 Prompt 经适配后在不同模型上都能正确响应 |
| 3 | 收益可计算 | 任意一次优化可算出节省率和净收益 |
