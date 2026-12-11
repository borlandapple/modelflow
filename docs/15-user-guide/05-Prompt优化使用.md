# 05 Prompt 优化使用

平台内置三层 Prompt 优化：规则压缩（免费）→ LLM 智能优化（可选）→ 上下文压缩（长历史），通过独立 API + 后台演练页使用。此外，**AUTO 主链路已默认接入结构化 Prompt 改写**：`model=auto` 时在路由决策前用本地小模型把最后一条 user 消息改写为五段式（角色设定 / 任务目标 / 上下文信息 / 约束条件 / 输出格式），改写后的消息同时参与复杂度评分与实际模型调用；显式模型请求保持原文不动。开关 `MOMELFLOW_FEATURE_STRUCTURED_PROMPT_REWRITE`（默认 true），超时 `MOMELFLOW_STRUCTURED_PROMPT_TIMEOUT_MS`（默认 15000ms）；改写失败或超时自动降级为原文，不阻断请求。

## 能力速览

| 层 | 做什么 | 开销 |
|---|---|---|
| 规则优化 | System 去空白/去重复句、历史消息压缩、保留最近 N 轮 | 纯 CPU，毫秒级 |
| 智能优化 | 小模型改写冗长 System / 生成历史摘要，失败自动回退规则结果 | 1 次模型调用 |
| 上下文压缩 | 逼近目标模型窗口时按重要性分段压缩 + 摘要 | 可能 1 次模型调用 |
| 验证与回滚 | 每层优化后校验（角色/工具/Schema/保护片段完整），不过就回滚原文 | 免费 |
| 模板 | 内置模板 + 自定义变量模板（`{{var}}` 渲染、版本化） | 免费 |

## API 用法

### 规则 + 智能优化

```bash
curl -X POST http://<host>/api/v1/prompts/optimize -H "Authorization: Bearer <JWT>" \
  -H 'Content-Type: application/json' -d '{
  "request_id": "demo-001",
  "model_id": "<目标模型 uuid，可选>",
  "messages": [
    {"role": "system", "content": "很长的系统提示词……"},
    {"role": "user", "content": "原始用户问题"}
  ],
  "options": {
    "optimize_system": true,
    "compress_history": true,
    "keep_recent_messages": 6,
    "intelligent_optimize": false,
    "min_size_ratio": 0.6
  }
}'
```

关键 options：

| 键 | 默认 | 说明 |
|---|---|---|
| `optimize_system` | true | 对 System 消息做规则压缩 |
| `compress_history` / `keep_recent_messages` | — / 6 | 多轮历史压缩，保留最近 N 条 |
| `disable_whitespace` / `disable_deduplicate` | false | 单独关掉某类规则 |
| `protect_keywords` | — | 追加必须原样保留的关键词 |
| `min_size_ratio` | 0.6 | 压缩后不得低于原文 60%；**压得太狠会被判验证失败并整体回滚**（status=`rolled_back` + rollback_reason）。激进场景可调低至 0.2 |
| `intelligent_optimize` | false | 打开 LLM 改写（走平台路由选廉价模型，成本入账本） |

响应重点字段：`status`、`original/optimized_messages`、`changes[]`（哪条规则改了哪段）、`stats.savings_ratio`（节省率）、`validation.passed`、`rollback_reason`。

### 上下文压缩

```bash
curl -X POST http://<host>/api/v1/prompts/context/compress ... -d '{
  "request_id": "ctx-001", "model_id": "<uuid>",
  "context_window": 32000, "max_output_tokens": 2000,
  "system_prompt": "...", "history": [{"role":"user","content":"..."}],
  "current_user_input": "最新问题"
}'
```

返回 `saved_tokens / saving_ratio / summarized / summary`；被压掉的段落在 `snapshots` 里可查（`GET /api/v1/prompts/context/compressions/{id}`）。

### 模板

```bash
GET  /api/v1/prompts/templates          # 列表（含 2 个内置）
POST /api/v1/prompts/templates          # {name,type,content,variables:["order_id"]}
POST /api/v1/prompts/templates/{id}/render   # {"variables":{"order_id":"A1"}} → {"content":"..."}
```

## 后台演练页（最省事的入口）

侧栏「Prompt 优化 → 优化演练」：贴入 Prompt → 开关选项 → 执行 → 双栏对比原文/优化结果 + 节省统计 + 逐条变更表。「优化记录」页可翻历史运行（按 request_id 追溯）。

## 使用建议

1. 先用演练页试 `min_size_ratio` 与保护片段，确认压缩不误伤业务词再进 API。
2. 含代码块、JSON 示例、编号条款的 System 通常能省 20–40%；纯散文收益有限。
3. `rolled_back` 不代表失败——是保护机制生效；降低 `min_size_ratio` 或加 `protect_keywords` 再试。
4. 智能优化会真实花钱（一次廉价模型调用 + 账本记录），高 QPS 场景先灰度。
5. 收益追踪：优化记录列表的节省 Token × 目标模型价格 ≈ 月度可省成本（后台 Dashboard 成本图可对照）。
