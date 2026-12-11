# MF-11-005 兼容性测试、跨平台测试与部署环境验收详细设计说明书

**文件编号：** MF-11-005  
**文件名称：** 兼容性测试、跨平台测试与部署环境验收详细设计说明书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**文档分类：** 测试设计与部署验收规范  
**适用阶段：** 第一阶段及后续迭代  
**技术栈：** Go、Vue 3、TypeScript、PostgreSQL、Docker Compose、Ollama  
**部署环境：** Linux Docker、Windows 原生运行、Windows Docker  
**文档状态：** 开发实施基线

---

# 1. 文档目的

## 1.1 编写目的

本文档用于规范 ModelFlow AI 在不同操作系统、部署方式、数据库版本、浏览器、Provider 和本地模型环境下的兼容性测试与部署验收工作。

ModelFlow AI 第一阶段需要支持：

1. Linux Docker Compose 部署。
2. Windows 10/11 原生运行。
3. Windows Docker Desktop 部署。
4. PostgreSQL 数据库。
5. Ollama 本地模型服务。
6. OpenAI Provider。
7. DeepSeek Provider。
8. OpenAI Compatible Provider。
9. Vue 3 Web 管理界面。
10. OpenAI Compatible API 客户端接入。

不同环境之间可能存在以下差异：

- 文件路径和路径分隔符不同。
- 文件系统大小写敏感性不同。
- 进程信号和优雅退出行为不同。
- 环境变量解析方式不同。
- 时区和系统时间配置不同。
- TLS 证书和系统信任库不同。
- Docker 网络和宿主机访问方式不同。
- PostgreSQL 版本和排序规则不同。
- Ollama 服务地址和模型存储目录不同。
- 浏览器 SSE、Cookie 和跨域行为不同。
- 可执行文件和动态链接依赖不同。

必须通过系统化测试验证这些差异不会影响核心业务。

## 1.2 测试目标

| 目标 | 说明 |
|---|---|
| 操作系统兼容 | 验证 Linux、Windows 环境 |
| 部署方式兼容 | 验证 Docker 与原生运行 |
| 数据库兼容 | 验证 PostgreSQL 目标版本 |
| Provider 兼容 | 验证不同上游协议 |
| 模型兼容 | 验证本地和云端模型 |
| 浏览器兼容 | 验证管理界面和 SSE |
| API 兼容 | 验证 OpenAI Compatible API |
| 配置兼容 | 验证不同环境变量和配置文件 |
| 数据兼容 | 验证不同平台数据读写一致性 |
| 升级兼容 | 验证跨版本升级和回滚 |
| 安装兼容 | 验证首次部署和重新部署 |
| 恢复兼容 | 验证备份恢复和故障恢复 |

## 1.3 非目标

本文档不负责：

- 所有 Linux 发行版的完整认证。
- 所有 Windows 历史版本支持。
- 所有 PostgreSQL 历史版本支持。
- 所有 OpenAI Compatible 服务商的协议认证。
- 所有浏览器和硬件组合的穷举测试。
- 对第三方 Provider 内部服务质量作保证。
- 对用户自行修改的 Docker 镜像和系统环境作无限兼容承诺。

兼容性范围应通过正式发布的支持矩阵管理。

---

# 2. 兼容性测试总体原则

## 2.1 核心原则

### 原则一：统一业务行为

相同配置、相同请求、相同数据和相同 Provider 行为，在不同平台上应具有一致的业务结果。

例如：

- 相同 API Key 的认证结果一致。
- 相同 Tenant 的资源隔离结果一致。
- 相同 Budget 操作的账本结果一致。
- 相同 Prompt 保护规则的处理结果一致。
- 相同模型路由策略的硬过滤结果一致。
- 相同 Provider 错误的分类结果一致。

### 原则二：平台差异必须封装

业务模块不能直接依赖操作系统特有实现。

需要封装：

- 文件路径处理。
- 文件权限。
- 进程启动和退出。
- 系统服务管理。
- 临时目录。
- 文件锁。
- 网络监听。
- 信号处理。
- 配置目录。
- 日志目录。

### 原则三：环境差异必须显式配置

不能通过猜测操作系统自动生成危险配置。

例如：

- Windows Docker 容器访问宿主机 Ollama 的地址。
- Linux Docker 容器访问宿主机 Ollama 的地址。
- 自定义 Provider Base URL。
- 数据库连接地址。
- 文件存储目录。
- TLS 证书路径。

### 原则四：数据一致性优先

不能因为跨平台文件系统或数据库差异，造成：

- Usage Ledger 重复记录。
- Budget 重复扣款。
- Prompt 版本丢失。
- Tenant 数据串读。
- Provider Secret 损坏。
- 迁移执行状态不一致。
- Worker 任务重复执行。

### 原则五：不支持的环境明确拒绝

当运行环境不满足要求时，应输出明确错误，而不是静默降级到不可预测状态。

例如：

- PostgreSQL 版本低于最低支持版本。
- 数据库编码不符合要求。
- 必要配置缺失。
- 加密主密钥不可用。
- 数据库迁移版本不兼容。
- Provider TLS 验证失败。

---

# 3. 产品支持平台矩阵

## 3.1 操作系统支持矩阵

第一阶段建议支持：

| 平台 | 部署方式 | 优先级 | 验收要求 |
|---|---|---|---|
| Ubuntu LTS x86_64 | Docker Compose | P0 | 完整验收 |
| Debian Stable x86_64 | Docker Compose | P1 | 核心功能验收 |
| Windows 11 x86_64 | 原生运行 | P0 | 完整验收 |
| Windows 11 x86_64 | Docker Desktop | P0 | 完整验收 |
| Windows 10 x86_64 | 原生运行 | P1 | 核心功能验收 |
| Windows 10 x86_64 | Docker Desktop | P1 | 核心功能验收 |
| 其他 Linux x86_64 | Docker Compose | P2 | 兼容性验证 |
| Linux ARM64 | Docker Compose | P2 | 架构兼容验证 |

说明：

1. Ubuntu LTS 和 Windows 11 作为第一阶段主要验收平台。
2. 其他 Linux 发行版的兼容性以 Docker Engine、内核、架构和依赖满足要求为前提。
3. Windows 10 的支持范围应结合微软系统生命周期和实际用户环境确定。
4. ARM64 作为后续扩展平台，不能在未完成原生镜像构建和测试前宣称完整支持。
5. 不同操作系统版本应在发布时更新支持矩阵。

## 3.2 CPU 架构矩阵

| 架构 | 优先级 | 说明 |
|---|---|---|
| amd64 / x86_64 | P0 | 第一阶段主要目标 |
| arm64 / aarch64 | P2 | 后续适配 |
| 其他架构 | 暂不承诺 | 未经测试不纳入正式支持 |

所有镜像必须明确架构。

禁止出现：

- ARM64 主机拉取 amd64 镜像后无法运行。
- 发布脚本默认假定 x86_64。
- 交叉编译产物架构错误。
- Windows ARM64 被误认为 Windows x86_64 兼容。

## 3.3 部署方式矩阵

| 部署方式 | API 服务 | Web 前端 | PostgreSQL | Worker | 验收 |
|---|---|---|---|---|---|
| Linux Docker Compose | 容器 | 容器/Nginx | 容器或外部 | 容器 | 完整 |
| Windows 原生 | 原生进程 | 静态文件/Nginx | 外部或容器 | 原生进程 | 完整 |
| Windows Docker Desktop | 容器 | 容器/Nginx | 容器或外部 | 容器 | 完整 |
| Linux 原生 | 原生进程 | 静态文件/Nginx | 外部或本机 | 原生进程 | 可选 |

第一阶段必须确保 Linux Docker 与 Windows 两条主要部署路径都能独立完成安装、配置、启动、升级、备份和恢复。

---

# 4. 版本兼容性管理

## 4.1 版本管理原则

所有运行依赖必须有明确版本范围。

不得使用未经验证的浮动版本作为正式生产部署基线。

重点管理：

- Go。
- Node.js。
- Vue。
- TypeScript。
- PostgreSQL。
- Docker Engine。
- Docker Compose。
- Nginx。
- Ollama。
- 浏览器。
- k6。
- Prometheus。
- Grafana。

具体版本号在发布前通过 CI 验证后锁定。

## 4.2 PostgreSQL 兼容性

建议第一阶段：

- 最低支持版本：PostgreSQL 15。
- 优先验收版本：PostgreSQL 16。
- 扩展验收版本：PostgreSQL 17。

以上为建议的项目支持范围，最终以实际 SQL、驱动和迁移工具测试结果为准。

必须验证：

1. Schema 初始化。
2. Migration 执行。
3. Index 创建。
4. Foreign Key。
5. Unique Constraint。
6. JSONB 查询。
7. 事务隔离。
8. `FOR UPDATE SKIP LOCKED`。
9. `SET LOCAL` Tenant Context。
10. Row Level Security。
11. Advisory Lock。
12. 时间戳处理。
13. Decimal 金额计算。
14. 大数据量分页。
15. 备份恢复。

不得依赖某个 PostgreSQL 版本未保证的行为。

## 4.3 Go 运行时兼容性

要求：

- 使用项目锁定的 Go 工具链版本。
- 第三方依赖必须固定版本。
- 通过 `go.mod` 管理依赖。
- 不使用仅在单一操作系统可用的系统调用。
- Windows 和 Linux 都必须执行 `go test ./...`。
- 对关键模块执行 race 检查。
- 对发布二进制进行架构和动态依赖检查。

## 4.4 Node.js 与前端构建兼容性

要求：

- 使用固定 Node.js LTS 版本。
- 使用 `package-lock.json`、`pnpm-lock.yaml` 或等效锁文件。
- CI 必须执行锁文件一致性检查。
- 不允许依赖本机全局安装的构建工具。
- 构建结果必须可在 Linux 和 Windows 环境复现。

## 4.5 Ollama 版本兼容性

Ollama 采用独立服务形式。

必须测试：

- Ollama API 版本和响应结构。
- 模型列表查询。
- 模型拉取。
- 模型不存在。
- 模型加载。
- Chat API。
- Streaming。
- Usage 或 Token 统计可用性。
- 请求超时。
- 服务不可用。
- 模型卸载。
- 并发请求。

不能因为 Ollama 模型名称相同，就认为其所有模型版本和运行参数完全兼容。

Model Registry 应保存实际检测到的模型能力，并记录能力来源和检测时间。

---

# 5. Linux 跨平台测试设计

## 5.1 Linux 测试环境

第一阶段至少准备：

- Ubuntu LTS x86_64。
- Docker Engine。
- Docker Compose Plugin。
- PostgreSQL。
- Nginx。
- Ollama（可选独立服务）。

建议分别测试：

1. 全部组件部署在 Docker Compose。
2. API 和 Worker 容器化，PostgreSQL 使用外部数据库。
3. API 与数据库分离主机。
4. 单机部署和重启恢复。

## 5.2 文件系统兼容性

Linux 文件系统通常区分文件名大小写。

必须检查：

- 文件名大小写。
- 目录权限。
- 运行用户。
- 文件创建权限。
- 临时文件权限。
- 数据目录权限。
- 日志目录权限。
- 配置文件读取权限。

例如：

```text
Config.yaml
config.yaml
```

在某些 Linux 文件系统中属于不同文件。

代码中不能依赖 Windows 不区分大小写的路径行为。

## 5.3 文件权限

Docker 容器不应默认使用 root 运行。

需要验证：

- 配置目录只读。
- 数据目录可写。
- 日志目录可写。
- Secret 文件不可被普通用户读取。
- 临时目录权限正确。
- 容器用户 UID/GID 与挂载目录权限匹配。

## 5.4 进程管理

必须验证：

- SIGTERM 优雅退出。
- 容器停止超时。
- HTTP Server Shutdown。
- SSE 连接关闭。
- Worker 停止领取新任务。
- 正在执行任务的状态处理。
- 数据库连接释放。
- 进程异常退出后的恢复。

不能在进程收到停止信号后直接杀死所有任务而不记录执行状态。

## 5.5 Linux 网络

测试：

- IPv4。
- IPv6（如目标环境支持）。
- DNS 解析。
- Docker Bridge 网络。
- 自定义 Docker Network。
- 宿主机服务访问。
- 端口冲突。
- 防火墙。
- TLS。
- 代理环境变量。

对于自定义 Provider URL，必须保留 SSRF 防护，不能因为 Linux 容器网络环境不同而跳过地址检查。

---

# 6. Windows 跨平台测试设计

## 6.1 Windows 测试环境

至少准备：

- Windows 11 x86_64。
- Windows 10 x86_64（如仍在支持范围）。
- PowerShell 7。
- 固定版本 Go。
- 固定版本 Node.js。
- PostgreSQL（原生或 Docker）。
- Ollama（可选）。

## 6.2 Windows 原生运行

必须验证：

1. API 可执行文件启动。
2. Web 静态资源正常访问。
3. Worker 启动。
4. 配置文件读取。
5. 数据目录创建。
6. 日志目录创建。
7. 进程退出。
8. 端口监听。
9. 数据库连接。
10. TLS 请求。
11. SSE 流式响应。
12. Windows 重启后重新启动。

## 6.3 路径处理

Windows 路径可能包含：

```text
C:\ProgramData\ModelFlowAI
C:\Users\User\AppData\Local\ModelFlowAI
```

Linux 路径可能为：

```text
/opt/modelflow
/var/lib/modelflow
/var/log/modelflow
```

业务代码禁止手动拼接路径字符串。

Go 统一使用：

```go
filepath.Join(...)
filepath.Clean(...)
filepath.Abs(...)
```

URL 路径必须使用 URL 规则处理，不得将 `filepath.Join` 用于 URL 拼接。

## 6.4 文件锁

Linux 和 Windows 的文件锁行为不同。

如果项目需要使用文件锁：

- 必须封装平台实现。
- 必须测试进程崩溃后的锁释放。
- 必须测试多进程竞争。
- 必须测试锁超时。
- 不允许将文件锁用于跨主机分布式锁。

跨实例的关键互斥仍应使用 PostgreSQL Advisory Lock 或其他明确支持的分布式协调方式。

## 6.5 Windows 进程退出

Windows 没有与 Linux 完全相同的 Unix Signal 语义。

必须验证：

- 控制台关闭。
- 服务停止。
- 系统关机。
- 进程异常终止。
- HTTP 请求取消。
- Worker 正在执行任务时退出。

建议将服务停止流程统一封装为：

```go
type ShutdownManager interface {
    Shutdown(ctx context.Context) error
}
```

实际实现由平台层管理，不应在业务模块中散布平台特有退出逻辑。

## 6.6 Windows 文件权限和 Secret

必须验证：

- Provider Secret 加密文件权限。
- Master Key 文件权限。
- 数据目录访问权限。
- 日志文件权限。
- 用户目录权限。
- 多 Windows 用户之间的访问隔离。

如果使用 Windows 原生文件保护机制，应独立设计其密钥恢复和服务账户迁移策略，不得将其与通用数据库字段加密混为一谈。

## 6.7 Windows 服务部署

如果提供 Windows Service 模式，应验证：

- 服务安装。
- 服务启动。
- 服务停止。
- 自动启动。
- 服务账户。
- 服务依赖。
- 日志。
- 服务异常恢复。
- 配置更新后重启。

如果第一阶段不提供 Windows Service 安装程序，应明确支持范围为手动进程启动或由用户自行配置的服务管理工具，不得宣称原生服务安装能力已经完成。

---

# 7. Docker 部署兼容性测试

## 7.1 Docker 版本

必须验证：

- Docker Engine。
- Docker Desktop。
- Docker Compose Plugin。
- Compose 文件版本和特性兼容。

Docker Compose 应使用当前支持的 Compose Specification，不依赖已经废弃的配置语法。

## 7.2 容器生命周期

测试：

1. 首次启动。
2. 正常停止。
3. 强制停止。
4. 容器重启。
5. 宿主机重启。
6. 单个容器更新。
7. 数据库容器重建。
8. 应用容器重建。
9. 多实例启动。
10. 网络重新创建。

## 7.3 数据持久化

验证：

- PostgreSQL 数据 Volume。
- 应用配置 Volume。
- Master Key 持久化。
- 日志持久化策略。
- 用户上传数据。
- 备份目录。
- Prompt 和 Usage 数据。

容器重建不得丢失必须持久化的数据。

## 7.4 Docker 网络

必须验证：

- 容器访问 PostgreSQL。
- 容器访问 Ollama。
- 容器访问云端 Provider。
- 容器访问 DNS。
- 容器之间的服务发现。
- 外部反向代理访问 Gateway。
- 自定义网络隔离。

注意：

Linux Docker 容器和 Windows Docker Desktop 容器访问宿主机服务的方式可能不同。

建议在配置文件中明确：

```yaml
provider:
  ollama:
    base_url: "http://ollama:11434"
```

上述地址适用于 Ollama 与应用位于同一 Docker Network 的情况。

如果 Ollama 运行在宿主机，应使用经过测试的宿主机访问地址，并通过配置项提供，不得将单一地址写死在业务代码中。

## 7.5 Docker 资源限制

必须测试：

- CPU 限制。
- Memory 限制。
- PID 限制。
- 文件描述符。
- 容器重启策略。
- OOM。
- 磁盘空间不足。

验证服务在资源受限时能否正常返回错误，而不是持续占用资源直至宿主机不可用。

## 7.6 Docker 安全兼容

必须检查：

- 非 root 用户。
- 只读根文件系统（适用时）。
- 最小权限。
- Secret 挂载。
- 不使用特权容器。
- 不暴露无必要端口。
- 固定镜像版本。
- 健康检查。
- 日志轮转。

---

# 8. 数据库兼容性测试

## 8.1 PostgreSQL 测试矩阵

建议：

| PostgreSQL | 测试范围 |
|---|---|
| 15 | 最低版本兼容 |
| 16 | 主验收版本 |
| 17 | 扩展兼容验证 |

版本支持矩阵必须在发布时更新，不能将测试计划当作已经完成的兼容认证。

## 8.2 数据库初始化

必须验证：

- 空数据库初始化。
- 重复初始化。
- 迁移中断。
- 迁移恢复。
- 多实例并发迁移。
- Dirty Migration。
- Seed 幂等。
- 默认 Tenant 创建。
- 数据库权限不足。
- 数据库连接失败。

## 8.3 SQL 兼容

重点检查：

- JSONB。
- UUID。
- NUMERIC。
- TIMESTAMPTZ。
- CTE。
- Window Function。
- UPSERT。
- `SKIP LOCKED`。
- Advisory Lock。
- RLS。
- `SET LOCAL`。
- Partial Index。

## 8.4 时区兼容

所有数据库时间字段必须采用统一时间语义。

建议：

- 数据库存储 UTC。
- Go 内部统一使用 `time.Time`。
- API 时间采用 ISO 8601。
- 前端按照用户设置的时区展示。

必须测试：

- UTC。
- UTC+8。
- UTC-8。
- 夏令时切换。
- 月末。
- 年末。
- 闰年。

不能使用本地系统时区直接推算账单周期。

## 8.5 金额兼容

金额和价格计算不能依赖浮点数精度。

应采用 NUMERIC 或可靠的定点 Decimal 方案。

必须测试：

- 小数金额。
- 极小价格。
- 大额费用。
- 不同货币。
- 价格版本快照。
- 舍入规则。
- 多次结算。
- 跨平台计算一致性。

同一组输入在 Windows 和 Linux 下必须得到相同的费用结果。

---

# 9. Provider 与模型兼容性测试

## 9.1 Provider 测试矩阵

| Provider | 主要测试 |
|---|---|
| Ollama | 本地 API、模型列表、Chat、SSE |
| OpenAI | 官方协议、Usage、Tool Calling、SSE |
| DeepSeek | 协议兼容、模型能力、Usage |
| OpenAI Compatible | 自定义 Base URL、协议差异、错误映射 |

## 9.2 OpenAI Compatible API 兼容测试

必须验证：

- `/v1/models`。
- `/v1/chat/completions`。
- Messages。
- Role。
- Tool Calling。
- JSON Mode。
- Structured Outputs（如果支持）。
- Stream。
- Usage。
- Error。
- Model Alias。

不同 Provider 可能只实现 OpenAI API 的部分子集。

不能将所有 OpenAI Compatible Provider 视为完全等价。

Model Registry 必须明确记录：

```text
supports_chat
supports_stream
supports_tools
supports_json_mode
supports_structured_outputs
supports_vision
supports_reasoning
supports_usage
```

能力状态应区分：

- supported。
- unsupported。
- unknown。

unknown 不能作为 supported 使用。

## 9.3 Provider 协议差异

测试以下情况：

1. Provider 返回未知字段。
2. Provider 缺少可选字段。
3. Provider 返回空 Usage。
4. Provider 返回非标准错误。
5. Provider 返回无效 JSON。
6. Provider SSE 缺少结束事件。
7. Provider SSE 发送未知事件。
8. Provider Tool Call 参数不完整。
9. Provider 模型名称与注册名称不同。
10. Provider 返回的 Usage 与预期不一致。

Adapter 必须在允许范围内解析和映射，不得因为遇到未知字段就无条件失败。

## 9.4 Provider Secret 兼容

必须验证：

- Linux 加密和解密。
- Windows 加密和解密。
- Docker 容器加密和解密。
- Secret 轮换。
- Secret 版本升级。
- AAD 绑定。
- Master Key 变更。
- 旧密钥恢复。
- 错误密钥拒绝解密。

不能因为平台不同导致相同 Secret 无法解密。

---

# 10. Ollama 本地模型兼容性测试

## 10.1 环境矩阵

测试：

- Linux + Ollama。
- Windows + Ollama。
- Linux Docker + 宿主机 Ollama。
- Windows Docker + 宿主机 Ollama。
- 应用和 Ollama 位于同一 Docker Network。

## 10.2 模型测试

至少准备：

- 一个小型文本模型。
- 一个中等规模文本模型。
- 一个支持 Tool Calling 的模型（如目标模型具备该能力）。
- 一个多模态模型（可选）。

实际测试模型应记录：

- Model ID。
- 模型版本或摘要。
- 量化方式。
- 上下文长度。
- 模型能力。
- 硬件环境。

## 10.3 连接测试

验证：

- 服务启动前访问。
- 服务启动后访问。
- 模型不存在。
- 模型正在加载。
- 模型加载失败。
- 模型卸载。
- 请求超时。
- 模型并发受限。
- GPU 不可用。
- GPU 显存不足。

## 10.4 GPU 兼容性

如果产品要宣称支持 GPU 加速，应单独进行硬件验收。

至少验证：

- NVIDIA 驱动。
- CUDA 环境（适用时）。
- Docker GPU 访问。
- Ollama GPU 识别。
- GPU 显存统计。
- 模型推理。

Windows Docker Desktop 与 Linux Docker 的 GPU 访问机制可能不同，必须分别测试。

不支持 GPU 的环境仍应能在其硬件能力允许的情况下运行 CPU 模型。

---

# 11. 前端浏览器兼容性测试

## 11.1 浏览器矩阵

建议：

| 浏览器 | 优先级 | 测试要求 |
|---|---|---|
| Chrome 最新稳定版 | P0 | 完整验收 |
| Edge 最新稳定版 | P0 | 完整验收 |
| Firefox 最新稳定版 | P1 | 核心功能 |
| Safari 最新稳定版 | P2 | 扩展验证 |

具体版本应在每次正式测试时记录，不应仅写“最新版本”。

## 11.2 页面兼容性

测试：

- 登录页面。
- Dashboard。
- Provider 管理。
- Model Registry。
- Prompt 策略管理。
- Router 策略管理。
- Usage。
- Cost。
- Budget。
- 系统设置。
- 审计日志。

验证：

- 页面布局。
- 表格滚动。
- 表单校验。
- 弹窗。
- 下拉框。
- 时间展示。
- 数字精度。
- 错误提示。
- 深色主题。
- 国际化。
- 页面刷新恢复。

## 11.3 浏览器 API 兼容

重点检查：

- Fetch。
- ReadableStream。
- EventSource（如采用）。
- WebSocket（如采用）。
- AbortController。
- Cookie。
- LocalStorage。
- SessionStorage。
- Clipboard API。

不支持的浏览器能力必须有明确降级提示。

## 11.4 SSE 浏览器兼容

测试：

1. Chrome SSE。
2. Edge SSE。
3. Firefox SSE。
4. Safari SSE（扩展）。

验证：

- 首包到达。
- Chunk 渲染。
- 中文字符。
- Emoji。
- 长输出。
- 网络断开。
- 页面关闭。
- 用户主动取消。
- 请求超时。
- 代理缓冲。
- 浏览器后台标签页。

## 11.5 Cookie 与认证兼容

验证：

- HttpOnly。
- Secure。
- SameSite。
- CSRF Token。
- Refresh Token。
- 跨域部署。
- HTTPS。
- 本地开发 HTTP。

不能因为某个浏览器 Cookie 策略不同而关闭 CSRF 防护。

---

# 12. OpenAI Compatible API 客户端兼容性

## 12.1 测试目标

ModelFlow AI 对外提供 OpenAI Compatible API，必须验证常见 OpenAI SDK 和客户端能够接入。

建议测试：

- OpenAI Go SDK。
- OpenAI Python SDK。
- OpenAI JavaScript SDK。
- curl。
- 常见支持 OpenAI Base URL 的桌面客户端。

具体 SDK 版本必须固定并记录。

## 12.2 基础兼容测试

测试：

```text
GET /v1/models

POST /v1/chat/completions
```

请求示例：

```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer mf_test_key" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "auto",
    "messages": [
      {
        "role": "user",
        "content": "Hello"
      }
    ],
    "stream": false
  }'
```

以上为测试示例，`mf_test_key` 必须使用专门的测试密钥，不得使用真实生产 Secret。

## 12.3 SDK 兼容检查

至少检查：

- Base URL 设置。
- API Key 设置。
- 模型别名。
- 非流式响应。
- 流式响应。
- 超时。
- 取消。
- 错误解析。
- Tool Calling。
- JSON 输出。
- Usage 字段。

## 12.4 兼容性判定

兼容性报告应明确：

- 完全支持。
- 部分支持。
- 不支持。
- 未验证。

不能只因 curl 调用成功，就宣称所有 SDK 兼容。

---

# 13. 配置与环境变量兼容性测试

## 13.1 配置来源

需要明确配置优先级。

建议：

1. 默认配置。
2. 配置文件。
3. 环境变量。
4. 命令行参数。

实际优先级必须与配置模块实现一致，并通过测试固定。

## 13.2 配置兼容性

测试：

- 配置文件缺失。
- 配置文件为空。
- 配置格式错误。
- 环境变量缺失。
- 环境变量覆盖配置文件。
- 路径包含空格。
- 路径包含中文。
- Windows 路径。
- Linux 路径。
- 环境变量包含特殊字符。
- Secret 包含特殊字符。
- 配置版本升级。

## 13.3 示例配置

```yaml
server:
  host: "0.0.0.0"
  port: 8080

database:
  host: "postgres"
  port: 5432
  database: "modelflow"
  username: "modelflow"

storage:
  data_dir: "./data"
  log_dir: "./logs"

provider:
  ollama:
    base_url: "http://ollama:11434"

security:
  secret_encryption:
    enabled: true
```

实际配置不得将生产数据库密码和 Provider API Key 直接写入仓库。

## 13.4 配置验证

启动时必须检查：

- 必填项。
- 端口合法性。
- 路径合法性。
- URL 格式。
- TLS 配置。
- 数据库连接。
- 加密密钥可用性。
- 版本兼容性。

配置错误应明确指出配置项名称，但不能在错误信息中输出 Secret 值。

---

# 14. 文件系统与数据迁移兼容性

## 14.1 数据目录

建议统一定义：

```text
ModelFlowAI/
├── config/
├── data/
├── logs/
├── backups/
├── tmp/
└── certs/
```

Linux 和 Windows 可以使用不同根目录，但目录结构语义必须一致。

## 14.2 路径安全

必须测试：

- 空格。
- 中文。
- 特殊字符。
- 长路径。
- 只读目录。
- 不存在目录。
- 符号链接。
- 路径穿越。
- 相对路径。
- 绝对路径。

## 14.3 文件名大小写

代码仓库应避免只通过大小写区分文件名。

必须在 Linux CI 中检查：

- Import 路径大小写。
- 文件引用大小写。
- 资源路径大小写。
- 构建产物路径大小写。

## 14.4 跨平台数据迁移

必须验证：

1. Linux 备份在 Windows 恢复。
2. Windows 备份在 Linux 恢复。
3. Linux 导出的配置在 Windows 导入。
4. Windows 导出的配置在 Linux 导入。
5. Provider Secret 在授权条件下正确解密。
6. Prompt 版本和账本记录完整。
7. Tenant 隔离关系保持一致。

数据库备份与平台文件目录备份必须一起考虑。

如果加密密钥没有同步备份，数据库恢复后可能无法解密 Provider Secret。

---

# 15. 安装、升级与部署验收

## 15.1 首次安装

必须分别验证：

### Linux Docker

- Docker 检查。
- 目录创建。
- 配置生成。
- Secret 初始化。
- PostgreSQL 初始化。
- Migration。
- Seed。
- API 启动。
- Worker 启动。
- Web 访问。
- Health Check。

### Windows 原生

- 运行环境检查。
- 目录创建。
- 配置生成。
- Secret 初始化。
- 数据库连接。
- Migration。
- API 启动。
- Worker 启动。
- Web 访问。
- 进程退出。

### Windows Docker

- Docker Desktop 检查。
- Compose 启动。
- Volume 创建。
- 网络检查。
- 数据库初始化。
- 服务健康。
- Web 访问。

## 15.2 升级兼容

必须测试：

- 当前版本升级到下一版本。
- 跳过中间版本（仅当明确支持）。
- 数据库 Migration。
- 配置文件迁移。
- Secret 兼容。
- Provider 配置兼容。
- Model Registry 数据兼容。
- Usage Ledger 数据完整。
- 失败恢复。

## 15.3 回滚

必须区分：

- 应用程序回滚。
- 配置回滚。
- 数据库 Schema 回滚。
- 数据库备份恢复。

生产环境禁止将数据库 Down Migration 当作默认回滚方案。

推荐流程：

1. 升级前备份。
2. 校验备份可读。
3. 执行应用升级。
4. 执行兼容性迁移。
5. 验证服务健康。
6. 验证核心业务。
7. 失败时回滚应用版本。
8. 如果数据结构已发生不可逆变化，按恢复预案处理数据库。

## 15.4 部署验收

必须验证：

- 服务能够启动。
- Health Check 通过。
- 数据库迁移正确。
- 管理员初始化流程安全。
- Provider 可配置。
- 模型可注册。
- OpenAI Compatible API 可调用。
- SSE 正常。
- Budget 正常。
- Usage Ledger 正常。
- 审计正常。
- 日志正常。
- 备份正常。
- 重启恢复正常。

---

# 16. 跨平台安全兼容测试

## 16.1 密钥管理

必须验证：

- 不同平台加密一致。
- Secret 不明文存储。
- Master Key 不写入普通日志。
- 密钥权限正确。
- 密钥轮换正常。
- 备份恢复后密钥可用。
- 错误密钥能够安全拒绝。

## 16.2 TLS 兼容

测试：

- HTTPS。
- 自签名证书。
- 过期证书。
- 不受信任证书。
- 证书链不完整。
- TLS 版本限制。
- DNS 名称不匹配。
- 证书轮换。

生产环境不能为了兼容自签名证书而默认关闭 TLS 验证。

## 16.3 SSRF

在 Linux Docker 和 Windows 原生环境分别测试：

- localhost。
- 127.0.0.1。
- 私有 IPv4。
- IPv6 Loopback。
- Link-local。
- 云元数据地址。
- DNS Rebinding。
- HTTP 重定向。
- 非 HTTP 协议。
- 端口扫描式 URL。

不同平台的网络解析结果可能不同，安全过滤必须基于解析后的地址和实际连接目标。

## 16.4 权限隔离

测试：

- Tenant 隔离。
- RBAC。
- API Key Scope。
- Provider Secret。
- 文件访问。
- 数据库 RLS。
- Worker Tenant Context。

所有平台必须得到一致的授权结果。

---

# 17. 自动化测试工程设计

## 17.1 目录结构

建议：

```text
tests/
├── compatibility/
│   ├── platform/
│   │   ├── linux/
│   │   ├── windows/
│   │   └── docker/
│   ├── database/
│   │   ├── postgres15/
│   │   ├── postgres16/
│   │   └── postgres17/
│   ├── provider/
│   │   ├── ollama/
│   │   ├── openai/
│   │   ├── deepseek/
│   │   └── openai-compatible/
│   ├── browser/
│   ├── sdk/
│   ├── config/
│   ├── migration/
│   └── deployment/
├── fixtures/
├── scripts/
├── reports/
└── README.md
```

## 17.2 Go 跨平台测试

Linux：

```bash
go test ./...
go test -race ./...
```

Windows PowerShell：

```powershell
go test ./...
go test -race ./...
```

交叉编译：

```bash
GOOS=windows GOARCH=amd64 go build ./...
GOOS=linux GOARCH=amd64 go build ./...
```

交叉编译成功不等于运行兼容，必须在目标系统执行实际测试。

## 17.3 前端构建测试

```bash
npm ci
npm run typecheck
npm run lint
npm run test
npm run build
```

必须在 Linux CI 和 Windows CI 至少各执行一次。

## 17.4 Playwright 浏览器测试

建议使用 Playwright 验证：

- 登录。
- Dashboard。
- Provider 管理。
- 模型管理。
- Prompt 配置。
- Router 策略。
- Usage。
- Budget。
- SSE 页面交互。

浏览器测试应固定版本，避免浏览器自动升级引入非预期差异。

## 17.5 Docker Compose 测试

```bash
docker compose config
docker compose pull
docker compose up -d
docker compose ps
docker compose logs
```

验收时还必须执行：

- 服务停止。
- 服务重启。
- 容器重建。
- 数据持久化检查。
- 数据库备份恢复。

---

# 18. CI/CD 跨平台测试设计

## 18.1 CI 平台矩阵

建议：

| CI Runner | 测试范围 |
|---|---|
| Ubuntu Linux | Go、前端、数据库、Docker |
| Windows Runner | Go、前端、原生运行 |
| Docker Runner | Compose、镜像、容器测试 |

## 18.2 GitLab CI 示例

```yaml
stages:
  - lint
  - test
  - build
  - compatibility

variables:
  GOPROXY: "https://proxy.golang.org,direct"

go-linux:
  stage: test
  image: golang:1.24
  script:
    - go test ./...
    - go vet ./...
    - go build ./...

frontend-linux:
  stage: test
  image: node:22
  script:
    - npm ci
    - npm run typecheck
    - npm run test
    - npm run build

go-windows:
  stage: compatibility
  tags:
    - windows
  script:
    - go test ./...
    - go build ./...

frontend-windows:
  stage: compatibility
  tags:
    - windows
  script:
    - npm ci
    - npm run typecheck
    - npm run test
    - npm run build

docker-compose-check:
  stage: compatibility
  image: docker:cli
  script:
    - docker compose config
```

说明：

1. 示例 Go、Node 镜像版本需要与项目锁定版本一致。
2. Windows Runner 必须使用实际支持的 Windows Shell。
3. Docker Compose 测试应在具有 Docker Engine 的 Runner 中执行。
4. CI 中不能将测试 Secret 写入明文日志。
5. 正式发布应使用固定版本或 Digest 的镜像。

## 18.3 CI 测试分层

| 阶段 | 内容 | 执行频率 |
|---|---|---|
| Lint | 静态检查 | 每次提交 |
| Unit | 单元测试 | 每次提交 |
| Build | Linux/Windows 构建 | 每次提交 |
| Integration | 数据库和 Provider Mock | 每次合并 |
| Compatibility | 跨平台兼容 | 每次合并或每日 |
| Deployment | 部署验收 | 发布前 |
| Full Matrix | 完整环境矩阵 | 正式版本发布 |

---

# 19. 兼容性测试用例

## 19.1 平台测试用例

| 编号 | 测试项 | 预期结果 | 优先级 |
|---|---|---|---|
| COMP-001 | Linux 启动 | 正常启动 | P0 |
| COMP-002 | Windows 原生启动 | 正常启动 | P0 |
| COMP-003 | Windows Docker 启动 | 正常启动 | P0 |
| COMP-004 | Linux 路径处理 | 正确 | P0 |
| COMP-005 | Windows 路径处理 | 正确 | P0 |
| COMP-006 | 文件名大小写 | 不产生错误 | P0 |
| COMP-007 | 中文路径 | 正常读取 | P1 |
| COMP-008 | 路径包含空格 | 正常读取 | P1 |
| COMP-009 | Linux 优雅退出 | 正常释放资源 | P0 |
| COMP-010 | Windows 进程退出 | 正常释放资源 | P0 |
| COMP-011 | 服务重启 | 数据完整 | P0 |
| COMP-012 | 配置文件覆盖 | 结果一致 | P0 |
| COMP-013 | 环境变量覆盖 | 结果一致 | P0 |
| COMP-014 | Secret 权限 | 无未授权访问 | P0 |
| COMP-015 | 跨平台备份恢复 | 数据完整 | P1 |

## 19.2 数据库测试用例

| 编号 | 测试项 | 预期结果 | 优先级 |
|---|---|---|---|
| COMP-DB-001 | PostgreSQL 15 初始化 | 成功 | P1 |
| COMP-DB-002 | PostgreSQL 16 初始化 | 成功 | P0 |
| COMP-DB-003 | PostgreSQL 17 初始化 | 成功 | P1 |
| COMP-DB-004 | RLS | 租户隔离有效 | P0 |
| COMP-DB-005 | Decimal 计算 | 结果一致 | P0 |
| COMP-DB-006 | TIMESTAMPTZ | 时间正确 | P0 |
| COMP-DB-007 | SKIP LOCKED | 任务无重复领取 | P0 |
| COMP-DB-008 | Advisory Lock | 并发迁移安全 | P0 |
| COMP-DB-009 | Migration 中断 | 可恢复 | P0 |
| COMP-DB-010 | 跨平台恢复 | 数据一致 | P1 |

## 19.3 Provider 测试用例

| 编号 | 测试项 | 预期结果 | 优先级 |
|---|---|---|---|
| COMP-PV-001 | Ollama Linux | 连接正常 | P0 |
| COMP-PV-002 | Ollama Windows | 连接正常 | P0 |
| COMP-PV-003 | Ollama Docker | 地址配置正确 | P0 |
| COMP-PV-004 | OpenAI API | 协议正确 | P0 |
| COMP-PV-005 | DeepSeek API | 协议正确 | P0 |
| COMP-PV-006 | Compatible Provider | 基础调用正确 | P0 |
| COMP-PV-007 | SSE | 流式正确 | P0 |
| COMP-PV-008 | Tool Calling | 转换正确 | P1 |
| COMP-PV-009 | Usage 缺失 | 标记未知或估算 | P0 |
| COMP-PV-010 | 未知字段 | 安全处理 | P1 |

## 19.4 浏览器测试用例

| 编号 | 测试项 | 预期结果 | 优先级 |
|---|---|---|---|
| COMP-WEB-001 | Chrome 登录 | 正常 | P0 |
| COMP-WEB-002 | Edge 登录 | 正常 | P0 |
| COMP-WEB-003 | Firefox 页面 | 核心功能正常 | P1 |
| COMP-WEB-004 | SSE 中文输出 | 不乱码 | P0 |
| COMP-WEB-005 | SSE 主动取消 | 资源释放 | P0 |
| COMP-WEB-006 | Cookie 刷新 | 正常 | P0 |
| COMP-WEB-007 | 跨域部署 | 安全可用 | P0 |
| COMP-WEB-008 | 深色主题 | 正常 | P1 |
| COMP-WEB-009 | 国际化 | 文本正确 | P1 |

## 19.5 部署测试用例

| 编号 | 测试项 | 预期结果 | 优先级 |
|---|---|---|---|
| COMP-DP-001 | Linux 首次部署 | 成功 | P0 |
| COMP-DP-002 | Windows 首次部署 | 成功 | P0 |
| COMP-DP-003 | Docker 首次部署 | 成功 | P0 |
| COMP-DP-004 | 服务重启 | 正常 | P0 |
| COMP-DP-005 | 数据持久化 | 数据不丢失 | P0 |
| COMP-DP-006 | 版本升级 | 数据兼容 | P0 |
| COMP-DP-007 | 失败升级恢复 | 可恢复 | P0 |
| COMP-DP-008 | 数据库备份恢复 | 数据完整 | P0 |
| COMP-DP-009 | 端口冲突 | 错误明确 | P1 |
| COMP-DP-010 | 磁盘空间不足 | 安全失败 | P1 |

---

# 20. 测试数据与结果一致性

## 20.1 测试数据

不同平台必须使用同一份测试数据集。

测试数据至少包含：

- Tenant。
- User。
- API Key。
- Provider。
- Model。
- Prompt。
- Usage。
- Budget。
- Audit。
- Worker Task。

## 20.2 结果对比

对于确定性业务，应执行跨平台结果比对。

例如：

- Token 估算逻辑相同。
- 费用计算结果相同。
- Prompt 保护片段相同。
- 路由硬过滤结果相同。
- 权限判定结果相同。
- 数据库迁移版本相同。

对于非确定性模型输出，不能直接要求文本逐字相同。

应比较：

- API 结构。
- Role。
- Tool Call Schema。
- Usage 字段。
- 错误类型。
- 任务约束满足情况。
- Quality 评估结果。

## 20.3 测试结果存档

建议结构：

```text
reports/
└── compatibility/
    └── v1.0.0/
        ├── linux-ubuntu/
        ├── windows-native/
        ├── windows-docker/
        ├── postgres/
        ├── provider/
        ├── browser/
        ├── deployment/
        └── summary.md
```

每份报告必须包含：

- 产品版本。
- Git Commit。
- 系统版本。
- CPU 架构。
- 依赖版本。
- 测试时间。
- 测试结果。
- 失败原因。
- 复测结果。
- 验收人员。

---

# 21. 缺陷分类与兼容性处理

## 21.1 缺陷分类

| 等级 | 定义 | 发布要求 |
|---|---|---|
| Critical | 数据丢失、密钥泄露、严重跨租户访问 | 必须阻断 |
| High | 核心业务在受支持平台无法运行 | 必须修复 |
| Medium | 非核心功能兼容异常 | 评估后处理 |
| Low | UI、文案或非关键显示问题 | 可纳入后续版本 |

## 21.2 兼容性问题处理流程

```text
发现问题
   ↓
确认平台和版本
   ↓
复现问题
   ↓
判断是否平台差异
   ↓
定位业务代码或环境配置
   ↓
修复或明确限制
   ↓
跨平台回归测试
   ↓
更新兼容性矩阵
   ↓
归档测试报告
```

## 21.3 不支持环境处理

当用户环境不在支持矩阵中：

- 不得直接宣称兼容。
- 不得自动修改系统关键配置。
- 应给出具体不兼容原因。
- 应说明推荐环境。
- 应允许用户查看诊断报告。

---

# 22. AI 编程工具开发任务拆分

## 22.1 任务清单

| 任务编号 | 任务名称 | 主要交付物 | 优先级 |
|---|---|---|---|
| CT-001 | 兼容性测试目录 | tests/compatibility | P0 |
| CT-002 | Linux CI | Linux 构建与测试 | P0 |
| CT-003 | Windows CI | Windows 构建与测试 | P0 |
| CT-004 | Go 跨平台适配检查 | 平台差异封装 | P0 |
| CT-005 | 文件路径兼容测试 | 路径测试集 | P0 |
| CT-006 | Windows 进程退出测试 | Shutdown 测试 | P0 |
| CT-007 | Linux Docker 测试 | Compose 验收 | P0 |
| CT-008 | Windows Docker 测试 | Docker Desktop 验收 | P0 |
| CT-009 | PostgreSQL 版本矩阵 | DB 兼容报告 | P0 |
| CT-010 | Provider 兼容测试 | Adapter 测试 | P0 |
| CT-011 | Ollama 跨平台测试 | 本地模型报告 | P0 |
| CT-012 | 浏览器兼容测试 | Playwright 测试 | P1 |
| CT-013 | SDK 兼容测试 | SDK 测试集 | P1 |
| CT-014 | 配置兼容测试 | Config 测试集 | P0 |
| CT-015 | 跨平台备份恢复 | 恢复报告 | P1 |
| CT-016 | 升级兼容测试 | Upgrade 测试集 | P0 |
| CT-017 | Secret 跨平台测试 | 加密兼容报告 | P0 |
| CT-018 | TLS 和 SSRF 测试 | 安全兼容报告 | P0 |
| CT-019 | 部署验收脚本 | 自动化检查脚本 | P1 |
| CT-020 | 兼容性报告生成 | Markdown 报告 | P1 |
| CT-021 | 发布兼容性矩阵 | 支持矩阵 | P0 |
| CT-022 | ARM64 扩展测试 | ARM64 验收报告 | P2 |

## 22.2 推荐开发顺序

### Phase A：跨平台构建

CT-001、CT-002、CT-003、CT-004、CT-005。

### Phase B：部署兼容

CT-006、CT-007、CT-008、CT-014、CT-019。

### Phase C：核心依赖兼容

CT-009、CT-010、CT-011、CT-017。

### Phase D：前端与外部生态

CT-012、CT-013、CT-018。

### Phase E：发布验收

CT-015、CT-016、CT-020、CT-021。

---

# 23. AI 编程工具执行提示词

## 23.1 跨平台基础适配

```text
你现在负责 ModelFlow AI 跨平台兼容性开发。

目标平台：
1. Ubuntu LTS x86_64。
2. Windows 11 x86_64 原生运行。
3. Windows Docker Desktop。
4. Linux Docker Compose。

请先检查整个项目的跨平台问题：

1. 文件路径处理。
2. 文件权限。
3. 文件名大小写。
4. 环境变量。
5. 临时目录。
6. 文件锁。
7. 进程启动和退出。
8. 网络监听。
9. TLS 证书。
10. 数据库连接。
11. 日志目录。
12. 配置目录。

开发要求：

- Go 使用 filepath 处理文件路径。
- URL 使用 URL 规则处理。
- 平台差异集中在 platform 层。
- 业务模块不得直接依赖平台专属 API。
- 不得通过关闭安全机制解决兼容问题。
- Linux 和 Windows 都必须通过实际构建与测试。
- 交叉编译不能代替目标系统运行测试。

请输出：
1. 问题清单。
2. 修改文件清单。
3. 完整代码修改。
4. 新增测试。
5. Linux 测试结果。
6. Windows 测试结果。
7. 未解决问题。
```

## 23.2 Docker 部署兼容性

```text
请为 ModelFlow AI 实施 Linux Docker Compose 和 Windows Docker Desktop 兼容性测试。

要求：

1. 检查 Dockerfile。
2. 检查 Docker Compose。
3. 检查容器运行用户。
4. 检查数据 Volume。
5. 检查数据库持久化。
6. 检查 Master Key 持久化。
7. 检查服务发现。
8. 检查 Ollama 访问地址。
9. 检查健康检查。
10. 检查重启策略。
11. 检查优雅退出。
12. 检查容器升级。
13. 检查备份恢复。

必须分别测试：
- Linux Docker Engine。
- Windows Docker Desktop。

不得把 Windows Docker Desktop 的网络行为直接等同于 Linux Docker。

完成后输出可复现部署验收报告。
```

## 23.3 Provider 兼容性

```text
请为 ModelFlow AI 实施 Provider 兼容性测试。

测试对象：
- Ollama。
- OpenAI。
- DeepSeek。
- OpenAI Compatible Provider。

检查：
1. 模型列表。
2. Chat Completion。
3. SSE。
4. Tool Calling。
5. JSON 输出。
6. Usage。
7. 错误映射。
8. 超时。
9. 取消。
10. Secret。
11. TLS。
12. 能力声明。

特别要求：

- 不得假设所有 OpenAI Compatible Provider 完全兼容。
- 未知模型能力不得自动判定支持。
- Usage 缺失不能默认为零。
- Provider Adapter 不执行 Tool。
- Adapter 不自行无限重试。
- 流式输出后不能跨模型拼接。
- 不得输出真实 API Key。

最终输出 Provider 兼容性矩阵和测试报告。
```

## 23.4 部署验收

```text
请依据 MF-11-005 对 ModelFlow AI 执行部署环境验收。

至少完成：

1. Linux Docker 首次安装。
2. Windows 原生首次安装。
3. Windows Docker 首次安装。
4. PostgreSQL 初始化。
5. 数据库 Migration。
6. Provider 配置。
7. 模型注册。
8. OpenAI Compatible API 调用。
9. SSE 流式调用。
10. Budget 和 Usage 验证。
11. 服务停止和重启。
12. 备份和恢复。
13. 版本升级。
14. 失败恢复。
15. Secret 解密验证。

所有验收必须有实际执行记录。

不能将构建成功视为部署成功。
不能将服务启动成功视为业务验收通过。
不能将单个平台测试结果推断为所有平台兼容。

最终输出：
- 环境信息。
- 软件版本。
- 测试记录。
- 失败清单。
- 兼容性矩阵。
- 发布建议。
```

---

# 24. 完成定义（Definition of Done）

本文件对应的开发和测试任务完成，必须满足：

## 24.1 平台兼容

- [ ] Linux Docker Compose 可以完整部署。
- [ ] Windows 11 原生环境可以运行。
- [ ] Windows Docker Desktop 可以完整部署。
- [ ] Windows 和 Linux 路径处理正确。
- [ ] Linux 和 Windows 文件名大小写问题已检查。
- [ ] Windows 和 Linux 进程退出行为通过测试。
- [ ] 跨平台配置行为一致。

## 24.2 依赖兼容

- [ ] PostgreSQL 主验收版本通过。
- [ ] PostgreSQL 最低支持版本通过。
- [ ] Provider Adapter 兼容测试通过。
- [ ] Ollama 跨平台连接测试通过。
- [ ] 浏览器核心兼容测试通过。
- [ ] OpenAI Compatible SDK 基础测试通过。

## 24.3 数据和安全

- [ ] Budget 数据一致。
- [ ] Usage Ledger 数据一致。
- [ ] Tenant 隔离有效。
- [ ] Provider Secret 跨平台可解密。
- [ ] TLS 验证有效。
- [ ] SSRF 防护有效。
- [ ] 跨平台备份恢复通过。

## 24.4 部署和发布

- [ ] 首次部署通过。
- [ ] 服务重启通过。
- [ ] 数据库迁移通过。
- [ ] 应用升级通过。
- [ ] 失败恢复方案验证通过。
- [ ] CI Linux 测试通过。
- [ ] CI Windows 测试通过。
- [ ] 兼容性矩阵已经生成。
- [ ] 部署验收报告已经归档。

**最终验收原则：** ModelFlow AI 的跨平台兼容性必须以实际环境中的构建、运行、业务调用、数据一致性、安全性、升级和恢复测试为依据。不得仅凭 Go 代码可以交叉编译、Docker 镜像可以启动或页面能够打开，就认定某个平台已经完整兼容。

---

# 25. 关联文档

| 文档编号 | 文档名称 | 关联关系 |
|---|---|---|
| MF-01-001 | 系统总体架构设计说明书 | 系统部署架构 |
| MF-01-004 | 技术选型与工程规范设计说明书 | 依赖版本 |
| MF-02 系列 | 数据库设计文档 | 数据库兼容 |
| MF-04 系列 | Provider 适配器设计文档 | Provider 兼容 |
| MF-09 系列 | 前端设计文档 | 浏览器兼容 |
| MF-10 系列 | 安全设计文档 | 跨平台安全 |
| MF-11-001 | 系统测试策略与质量验收总体设计说明书 | 测试总纲 |
| MF-11-002 | 单元测试与模块测试详细设计说明书 | 模块测试 |
| MF-11-003 | 集成测试、契约测试与端到端测试详细设计说明书 | 完整业务链路 |
| MF-11-004 | 性能测试、压力测试与容量规划详细设计说明书 | 性能验收 |
| MF-12 系列 | 部署设计与运维文档 | 部署实施 |

**文档结束。**