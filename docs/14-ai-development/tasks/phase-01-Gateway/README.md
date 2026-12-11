# Phase 01 - Gateway

> 📌 **历史快照**：下方任务清单保留 2026-11 阶段规划时的原始勾选状态，仅作历史记录；相关模块均已实现并验收。现行能力以 `docs/HELP.md`、`docs/03-api/` 与 `docs/13-operations/08-系统调优清单.md` 为准。

**阶段编号：** P01  
**优先级：** P0  
**前置依赖：** P00 项目基础设施  
**目标产出：** 完整的 HTTP Gateway，能够接收 OpenAI Compatible API 请求并路由到 Application  

---

## 1. 阶段目标

实现 ModelFlow AI 的统一 HTTP 入口 Gateway，包括：

1. OpenAI Compatible API 端点（`/v1/chat/completions`、`/v1/models`）。
2. 管理后台 API 基础端点（健康检查、配置公开信息）。
3. 请求认证（API Key + JWT）。
4. Request ID / TraceID 注入与传播。
5. 统一响应格式和错误响应。
6. 非流式和流式（SSE）响应框架。

---

## 2. 关联设计文档

| 文档 | 路径 |
|---|---|
| 核心业务流程与时序设计 | `docs/01-architecture/03-核心业务流程与时序设计.md` |
| 模块边界与职责说明 - M01 Gateway | `docs/01-architecture/02-系统模块边界与职责说明.md` |
| API 总体规范 | `docs/03-api/01-API总体规范.md` |
| OpenAI 兼容接口规范 | `docs/03-api/02-OpenAI兼容接口规范.md` |
| 统一错误码规范 | `docs/03-api/08-统一错误码规范.md` |
| API 安全与鉴权规范 | `docs/03-api/09-API安全与鉴权规范.md` |

---

## 3. 模块目录

```
internal/gateway/
├── handler/
│   ├── chat_completions_handler.go   # POST /v1/chat/completions
│   ├── models_handler.go             # GET /v1/models
│   ├── health_handler.go             # GET /health, /ready
│   ├── config_handler.go             # GET /api/v1/config/public
│   └── auth_handler.go               # POST /api/v1/auth/login
├── middleware/
│   ├── request_id.go
│   ├── trace_id.go
│   ├── cors.go
│   ├── recovery.go
│   ├── rate_limit.go
│   └── auth.go                       # API Key + JWT 验证
├── service/
│   └── request_service.go            # 调用 Application Interface
├── types/
│   ├── chat_request.go
│   ├── chat_response.go
│   ├── sse.go
│   └── errors.go                     # Handler 层特有的错误
├── interface/
│   └── application.go                # Gateway 定义的 Application 接口
└── module.go
```

---

## 4. 任务清单

### TASK-P01-001 HTTP Server 基础框架

- [ ] 选用 HTTP 框架（推荐 `gin` 或 `chi`）并在 `go.mod` 中添加
- [ ] 实现 `NewServer(cfg, deps)` 构造函数
- [ ] 实现 `Server.Run(ctx)` 优雅启动 + 信号捕获优雅关闭
- [ ] 实现 `module.go` 统一装配所有 handler 和 middleware

### TASK-P01-002 核心中间件

- [ ] **RequestID 中间件**：从 header 读取或生成 UUID，注入 context
- [ ] **TraceID 中间件**：生成或透传 trace_id，注入 context
- [ ] **Recovery 中间件**：捕获 panic，返回 500 + error log
- [ ] **CORS 中间件**：从 `Config.Security.CORSAllowOrigins` 读取允许来源
- [ ] **RateLimit 中间件**：全局限流 + 单 API Key 限流
- [ ] **Auth 中间件**（基础框架，JWT/API Key 解析逻辑调用 Auth 模块 Interface）

### TASK-P01-003 Chat Completions Handler

- [ ] `POST /v1/chat/completions` 请求结构定义（参考 MF-03-002）
- [ ] 参数校验（model 必填、messages 至少 1 条、max_tokens 范围等）
- [ ] 调用 `Application.Interface.ChatCompletion(ctx, req)`
- [ ] 非流式响应组装（完全遵循 OpenAI 格式）
- [ ] 错误响应转换（AppError → HTTP status + JSON body）

### TASK-P01-004 流式（SSE）响应

- [ ] SSE 格式封装（`data: {...}\n\n`）
- [ ] 错误事件格式：`event: error\ndata: {...}`
- [ ] 客户端断开检测（`ctx.Done()`）
- [ ] 流式进度中每个 chunk 都携带 request_id
- [ ] 首字节延迟和总耗时日志

### TASK-P01-005 Models Handler

- [ ] `GET /v1/models`：返回所有已注册且 enabled 的模型列表
- [ ] `GET /v1/models/{id}`：返回单个模型详情
- [ ] 调用 `ModelRegistry.Interface` 查询

### TASK-P01-006 健康检查

- [ ] `GET /health`：存活检查，返回 `{"status":"ok","version":"..."}`
- [ ] `GET /ready`：就绪检查，探测 DB 连接、必要依赖
- [ ] 管理端点：`GET /metrics`（Prometheus）

### TASK-P01-007 Auth Handler（依赖 Auth 模块）

- [ ] `POST /api/v1/auth/login`：邮箱密码登录，返回 JWT
- [ ] `POST /api/v1/auth/refresh`：Refresh Token 换 Access Token

### TASK-P01-008 Config 公开端点

- [ ] `GET /api/v1/config/public`：返回前端需要的公开配置（版本、特性开关等）
- [ ] 确保不返回任何敏感信息

---

## 5. Application Interface 定义

Gateway 通过以下 interface 与业务层解耦：

```go
// internal/gateway/interface/application.go

package iface

// ChatService 由 Gateway 定义，Application 实现
type ChatService interface {
    ChatCompletion(ctx context.Context, req ChatRequest) (*ChatResponse, error)
    ChatCompletionStream(ctx context.Context, req ChatRequest, chunkCh chan<- *ChatChunk) error
}

type ChatRequest struct {
    Model       string          `json:"model"`
    Messages    []Message       `json:"messages"`
    Temperature *float64        `json:"temperature,omitempty"`
    TopP        *float64        `json:"top_p,omitempty"`
    MaxTokens   *int            `json:"max_tokens,omitempty"`
    Stream      bool            `json:"stream,omitempty"`
    Tools       []Tool          `json:"tools,omitempty"`
    ToolChoice  any             `json:"tool_choice,omitempty"`
    Metadata    map[string]any  `json:"metadata,omitempty"`
}

// ... 其余类型
```

---

## 6. 验收标准

| # | 标准 | 验证方式 |
|---|---|---|
| 1 | 非流式 Chat API 可调用 | `curl` POST 返回合法 OpenAI 格式响应 |
| 2 | 流式 SSE 可调用 | `curl -N` 实时接收 chunk |
| 3 | 非法参数返回 400 | 请求缺少 model 字段 → 400 + 错误码 |
| 4 | 未认证返回 401 | 无 Authorization header → 401 |
| 5 | Request ID 贯穿全链路 | 响应 header `X-Request-ID` = 日志中的 request_id |
| 6 | Panic 不崩进程 | 人为注入 panic → 返回 500，进程存活 |
| 7 | 优雅关闭 | `SIGTERM` 后正在处理的请求完成后退出 |

---

## 7. 与并行阶段的协作

Gateway 是调用方，以下模块需要**先完成 Interface 定义**（Phase 00 或 Phase 01 早期），然后各模块可并行开发实现：

| 模块 | Interface 定义位置 |
|---|---|
| Auth | `internal/auth/interface/` |
| Application | `internal/app/interface/` （Gateway 定义 ChatService，App 实现） |
| Model Registry | `internal/model/interface/` |

> **注意：** Gateway 的 handler 只调用 interface，不依赖实现。所以即使 Auth / Provider / App 的实现还没写完，Gateway 也可以通过 Mock 进行单元测试。
