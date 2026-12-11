# Phase 02 - Provider

> 📌 **历史快照**：下方任务清单保留 2026-11 阶段规划时的原始勾选状态，仅作历史记录；相关模块均已实现并验收。现行能力以 `docs/HELP.md`、`docs/03-api/` 与 `docs/13-operations/08-系统调优清单.md` 为准。

**阶段编号：** P02  
**优先级：** P0  
**前置依赖：** P00 项目基础设施  
**目标产出：** Provider 插件架构 + 4 个适配器（Ollama、OpenAI、DeepSeek、OpenAI Compatible）  

---

## 1. 阶段目标

实现完整的 Provider 插件架构，支持：

1. 统一 Provider Interface（所有适配器必须实现）。
2. Provider 注册、启停、健康检查。
3. 4 个 V1.0 必需适配器：Ollama、OpenAI、DeepSeek、OpenAI Compatible。
4. 统一的 Token Usage 解析。
5. Provider 故障处理（重试、熔断、降级）。
6. Provider Secret 加密存储。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| Provider 插件架构设计 | `docs/04-provider/01-Provider插件架构设计.md` |
| Ollama 适配器开发规范 | `docs/04-provider/02-Ollama适配器开发规范.md` |
| OpenAI 兼容适配器开发规范 | `docs/04-provider/03-OpenAI兼容适配器开发规范.md` |
| DeepSeek 适配器开发规范 | `docs/04-provider/04-DeepSeek适配器开发规范.md` |
| OpenAI 适配器开发规范 | `docs/04-provider/05-OpenAI适配器开发规范.md` |
| 模型能力与健康检查规范 | `docs/04-provider/06-模型能力与健康检查规范.md` |
| Provider 故障处理规范 | `docs/04-provider/07-Provider故障处理规范.md` |

---

## 3. 模块目录

```
internal/provider/
├── handler/                          # 管理后台 API（CRUD Provider）
├── service/
│   ├── provider_manager.go           # Provider 生命周期管理
│   ├── health_check.go               # 健康检查调度
│   └── secret_manager.go             # Secret 加密/解密
├── repository/
│   ├── provider_repo.go              # Provider 配置 CRUD
│   └── provider_call_log_repo.go     # Provider 调用日志
├── types/
│   ├── provider.go                   # Provider 配置结构
│   ├── provider_status.go
│   └── provider_result.go            # 统一返回结构
├── interface/
│   └── provider.go                   # Provider 统一 Interface
├── adapter/
│   ├── ollama/
│   │   └── adapter.go
│   ├── openai/
│   │   └── adapter.go
│   ├── deepseek/
│   │   └── adapter.go
│   └── openai_compatible/
│       └── adapter.go
└── module.go
```

---

## 4. 任务清单

### TASK-P02-001 Provider 统一 Interface

- [ ] 定义 `interface.Provider` 接口，所有适配器必须实现：
  - `Execute(ctx context.Context, req ProviderRequest) (*ProviderResult, error)` — 非流式
  - `ExecuteStream(ctx context.Context, req ProviderRequest, chunkCh chan<- *StreamChunk) error` — 流式
  - `HealthCheck(ctx context.Context) (*HealthStatus, error)` — 健康检查
  - `ListModels(ctx context.Context) ([]ModelInfo, error)` — 模型列表
  - `Name() string` — Provider 名称（如 "ollama"、"openai"）
- [ ] 定义 `ProviderRequest`：model、messages、temperature、tools 等
- [ ] 定义 `ProviderResult`：content、usage、finish_reason、provider_response_raw
- [ ] 定义 `StreamChunk`：delta、usage_delta、is_final

### TASK-P02-002 Provider Repository

- [ ] Provider 配置表 CRUD（参考 MF-02-002 的 providers 表）
- [ ] Provider 启用/禁用切换
- [ ] Provider Secret 加密存储（调用 `pkg/crypto`）
- [ ] Provider 调用日志表写入

### TASK-P02-003 Secret Manager

- [ ] 调用时解密 Provider Secret（不在 DB 中存明文）
- [ ] 解密后的 Secret 只在函数栈上存在，不写入日志
- [x] 支持多 Key 轮换（V1.0 可先不实现轮换逻辑）——**V1 范围结论：不实现多 Key 并发池/自动换 Key**。V1 的「轮换」语义是单 Key 替换，已由 `PUT /api/v1/providers/{id}` 提供（Key 留空表示不修改）。多账号/多 Key 可建多个 Provider 记录走现有 AUTO failover。理由与后续立项条件见 `docs/14-ai-development/06-未实现项与后续实现计划.md` F3-2。

### TASK-P02-004 Ollama Adapter

**参考：** `docs/04-provider/02-Ollama适配器开发规范.md`

- [ ] Ollama HTTP API 对接（`/api/chat`、`/api/tags`、`/api/pull`）
- [ ] 非流式：等待完整 JSON 返回
- [ ] 流式：SSE 格式（Ollama 是 `data: {...}` 逐行）
- [ ] 健康检查：`GET /api/tags` 是否可用
- [ ] Token 统计：Ollama 返回的 `prompt_eval_count` + `eval_count`
- [ ] 错误映射：Ollama 错误 → 统一 ErrorCode

### TASK-P02-005 OpenAI Adapter

**参考：** `docs/04-provider/05-OpenAI适配器开发规范.md`

- [ ] OpenAI API v1 `/chat/completions` 对接
- [ ] Bearer Token 鉴权
- [ ] 流式：SSE `data: {...}` 格式
- [ ] Token 统计：`usage.prompt_tokens` + `usage.completion_tokens`
- [ ] 错误映射：OpenAI `error.type` → 统一 ErrorCode（`rate_limit_exceeded` → PROVIDER_RATE_LIMITED 等）

### TASK-P02-006 DeepSeek Adapter

**参考：** `docs/04-provider/04-DeepSeek适配器开发规范.md`

- [ ] DeepSeek API `/chat/completions` 对接（API 路径和鉴权与 OpenAI 兼容，但 Base URL 不同）
- [ ] 流式/非流式
- [ ] 错误映射

### TASK-P02-007 OpenAI Compatible Adapter

**参考：** `docs/04-provider/03-OpenAI兼容适配器开发规范.md`

- [ ] 可配置 Base URL
- [ ] 通用 Bearer Token
- [ ] 通用错误处理
- [ ] 适用于任何 OpenAI 协议兼容的服务（Anthropic 桥接、本地兼容服务等）

### TASK-P02-008 Provider Manager

- [ ] 根据 DB 中配置动态加载 Provider 实例
- [ ] Provider 启停状态管理
- [ ] 健康检查定时调度（默认每 60 秒）
- [ ] 熔断状态管理（连续失败 → Open → 探测 → HalfOpen → Closed）

### TASK-P02-009 管理后台 API（Handler）

- [ ] `GET /api/v1/providers` — 列出所有 Provider 配置
- [ ] `GET /api/v1/providers/{id}` — Provider 详情
- [ ] `POST /api/v1/providers` — 新增 Provider
- [ ] `PUT /api/v1/providers/{id}` — 更新 Provider
- [ ] `DELETE /api/v1/providers/{id}` — 删除 Provider
- [ ] `POST /api/v1/providers/{id}/test` — 测试连接
- [ ] `POST /api/v1/providers/{id}/toggle` — 启停切换
- [ ] `GET /api/v1/providers/{id}/health` — 最新健康状态

### TASK-P02-010 单元测试

- [ ] 每个 Adapter 的 Mock HTTP 测试（使用 `httptest.NewServer`）
- [ ] 流式 chunk 解析测试
- [ ] 错误码映射测试
- [ ] 熔断逻辑测试
- [ ] Secret 加解密测试

---

## 5. 验收标准

| # | 标准 | 验证方式 |
|---|---|---|
| 1 | Ollama 可调用 | `curl` 或编写集成测试，调用 `ollama run qwen3.5:9b` |
| 2 | OpenAI 可调用 | 配置真实 API Key，调用 `gpt-4o-mini` |
| 3 | DeepSeek 可调用 | 配置真实 API Key，调用 `deepseek-chat` |
| 4 | 4 个适配器都通过 Provider Interface 接口测试 | 单元测试覆盖 |
| 5 | 流式返回正确解析 | 检查 chunk 顺序、delta 拼接完整性 |
| 6 | 熔断触发 | Mock 连续 5 次失败 → 第 6 次直接返回 Open 状态 |
| 7 | Secret 不在日志中 | 搜索所有日志文件，无 Provider API Key 明文 |
| 8 | 健康检查定时运行 | 观察日志中有周期性 health check 记录 |

---

## 6. 与并行阶段的协作

Provider 模块提供以下接口供其他模块使用：

| 消费方 | 接口 | 用途 |
|---|---|---|
| Application | `ProviderManager.Execute(ctx, providerName, req)` | 执行模型调用 |
| Router | `ProviderManager.GetHealth(providerName)` | 查询 Provider 健康状态 |
| Model Registry | `Provider.ListModels(ctx)` | 从 Provider 拉取可用模型 |

**Provider Manager 的 Interface 必须在本阶段早期定义好**，让 Application 和 Router 可以并行开发。

```go
// 由消费方（Application）定义，Provider 模块实现
type ProviderExecutor interface {
    Execute(ctx context.Context, providerName string, req ProviderRequest) (*ProviderResult, error)
    ExecuteStream(ctx context.Context, providerName string, req ProviderRequest, ch chan<- *StreamChunk) error
}

type ProviderHealthQuerier interface {
    GetHealth(ctx context.Context, providerName string) (*HealthStatus, error)
    ListHealthy(ctx context.Context) ([]string, error)  // 返回所有健康 Provider 名称
}
```
