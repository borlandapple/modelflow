# MF-12-003 Windows 安装、初始化配置与生产部署实施手册

**文档编号：** MF-12-003  
**文档名称：** Windows 安装、初始化配置与生产部署实施手册  
**产品名称：** ModelFlow AI  
**版本：** V1.0  
**编制日期：** 2026-11-17  
**适用阶段：** 第一阶段开发、测试、试运行及生产部署  
**适用平台：** Windows 10 / Windows 11 x64  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL + Docker Compose + Ollama  
**文档状态：** 开发实施基线

---

# 1. 文档目的

本文档规定 ModelFlow AI 在 Windows 环境下的安装、初始化、部署、升级、运维和卸载流程，为开发人员、AI 编程工具、测试人员和部署实施人员提供统一依据。

Windows 部署需要兼顾以下使用场景：

1. Windows 单机体验版：用于个人用户快速体验 ModelFlow AI。
2. Windows 开发环境：用于开发、调试、联调和自动化测试。
3. Windows 小型生产环境：用于个人、小团队和企业内部部署。
4. Windows 本地模型环境：通过 Ollama 使用本地大语言模型。
5. Windows Docker 部署环境：通过 Docker Desktop + WSL2 运行完整服务栈。

本文档不假定所有部署组件都已经在项目仓库中实现。实际实施时，必须以最终确认的 Dockerfile、Compose 文件、Go 命令入口、数据库迁移工具、前端构建产物和配置定义为准。

## 1.1 部署目标

Windows 部署必须满足：

- 安装过程可重复执行。
- 支持全新安装和已有数据升级。
- 支持 PostgreSQL 持久化存储。
- 支持 API 和 Worker 独立运行。
- 支持本地 Ollama 和云端 Provider。
- 支持安全保存 Provider API Key。
- 支持数据库初始化、迁移、备份和恢复。
- 支持日志查询和故障诊断。
- 支持服务停止、启动、重启和升级。
- 支持安装目录与用户数据目录分离。
- 卸载程序默认不删除用户业务数据。
- 关键操作必须具有明确的失败处理和回滚策略。

## 1.2 不包含的内容

本文档不负责定义：

- Windows 客户端业务页面的具体设计。
- Go API 内部业务实现。
- PostgreSQL 表结构。
- Provider Adapter 协议细节。
- Ollama 模型训练和微调。
- Windows 域控、Active Directory 和企业终端管理平台集成。

这些内容分别由对应模块设计文档定义。

---

# 2. Windows 部署方案选型

## 2.1 部署方案

ModelFlow AI Windows 部署分为两条主要路线。

| 方案 | 技术实现 | 主要用途 | 推荐程度 |
|---|---|---|---|
| A：Docker Desktop + WSL2 | Docker Compose 运行完整服务栈 | 开发、试运行、小规模生产 | 推荐 |
| B：Windows 原生部署 | Go API/Worker + PostgreSQL + 前端静态资源 | 单机、离线、定制化部署 | 有条件支持 |
| C：Windows + Ollama | 主程序部署方式任选，Ollama 原生运行 | 本地模型推理 | 推荐组合 |
| D：Windows + Linux 服务器 | Windows 仅作为管理客户端 | 企业正式生产 | 推荐 |

推荐优先级：

1. Windows Docker Desktop + WSL2：第一阶段主要 Windows 部署方式。
2. Windows 原生 API/Worker：作为后续兼容目标，必须通过专项测试。
3. Windows 原生 Ollama：支持本地模型推理。
4. Windows 管理客户端 + Linux 服务端：企业生产环境优先考虑。

## 2.2 为什么优先选择 Docker Desktop + WSL2

ModelFlow AI 包含多个独立服务：

- API Server
- Worker
- PostgreSQL
- Web Frontend
- Nginx
- 可选 Ollama

如果全部采用 Windows 原生方式，需要单独处理：

- PostgreSQL Windows 服务管理。
- API 和 Worker 进程管理。
- 日志轮转。
- 服务依赖和启动顺序。
- 进程崩溃自动恢复。
- 环境变量和 Secret 管理。
- 数据库初始化和迁移。
- 多个服务的升级一致性。

Docker Compose 可以统一管理这些服务的生命周期和网络关系，降低安装和维护复杂度。

但 Docker Desktop 本身主要面向开发和桌面使用。对于要求高可用、无人值守、集中运维或严格 SLA 的生产环境，应优先部署在 Linux 服务器，而不是将 Docker Desktop 视为 Windows Server 的生产容器平台替代品。

## 2.3 支持矩阵

| 环境 | 目标支持 | 验证要求 |
|---|---|---|
| Windows 11 x64 + WSL2 | P0 | 完整安装、升级和恢复测试 |
| Windows 10 x64 + WSL2 | P1 | 验证受支持的具体版本 |
| Windows 11 + Docker Desktop | P0 | Compose 完整测试 |
| Windows 10 + Docker Desktop | P1 | 版本和系统要求核验 |
| Windows 11 原生 Go | P1 | API、Worker、路径和服务管理测试 |
| Windows 10 原生 Go | P2 | 专项兼容测试 |
| Windows 原生 Ollama | P0 | CPU/GPU 推理测试 |
| Windows Server | P2 | 单独进行系统服务、容器和许可验证 |

说明：

- Windows 10 的常规支持周期已经结束，部署前应核对具体版本的安全支持状态。
- Windows 10/11 版本、Docker Desktop 版本、WSL2 内核版本均应在发布时锁定兼容矩阵。
- 不得仅因为程序能够启动，就宣称对应操作系统正式支持。

---

# 3. 系统部署架构

## 3.1 Docker Desktop 部署架构

```text
Windows 10 / Windows 11
│
├── Docker Desktop
│   │
│   └── WSL2 Linux Environment
│       │
│       └── Docker Compose
│           │
│           ├── nginx
│           │   └── Web 静态文件 / API 反向代理
│           │
│           ├── api
│           │   └── Go API Server
│           │
│           ├── worker
│           │   └── Go Background Worker
│           │
│           ├── postgres
│           │   └── PostgreSQL
│           │
│           └── ollama (Optional)
│               └── Local Model Runtime
│
├── Windows Ollama (Optional)
│
├── Windows Browser
│   └── ModelFlow AI Management UI
│
└── Windows User Data
    ├── Database Backup
    ├── Logs
    ├── Secrets
    └── Configuration
```

## 3.2 服务职责

| 服务 | 职责 | 是否必需 |
|---|---|---|
| nginx | Web 静态文件、API 反向代理 | 生产推荐 |
| api | 对外统一 OpenAI Compatible API、管理 API | 必需 |
| worker | 异步任务执行 | 依据实际功能，生产推荐 |
| postgres | 业务数据存储 | 必需 |
| ollama | 本地模型推理 | 可选 |

如果前端由 API 服务直接托管，也可以不单独部署 Nginx，但必须保证 SSE 流式响应、静态资源缓存、反向代理和访问控制符合设计要求。

## 3.3 服务网络

建议使用独立 Docker 网络：

```text
frontend_net
    nginx
      │
      ├── api

backend_net
    api
      ├── postgres
      ├── worker
      └── ollama (可选)
```

网络规则：

1. PostgreSQL 不映射公网端口。
2. Worker 不直接暴露外部 HTTP 端口。
3. API 仅通过 Nginx 或明确授权的本地端口对外提供服务。
4. Nginx 是生产环境唯一对外入口。
5. 容器之间使用 Compose 服务名通信。
6. 不使用容器 IP 地址作为固定配置。

## 3.4 Windows 本机访问地址

开发环境示例：

```text
管理后台：
http://localhost:8080

OpenAI Compatible API：
http://localhost:8080/v1

API 健康检查：
以实际项目定义的健康检查路径为准
```

生产环境建议：

```text
https://modelflow.example.com
```

示例域名仅用于说明，实际部署必须替换为用户拥有的域名。

---

# 4. Windows 硬件与软件要求

## 4.1 最低配置

| 项目 | 最低要求 |
|---|---|
| CPU | 4 核 |
| 内存 | 8GB |
| 系统盘 | 50GB 可用空间 |
| 数据盘 | 建议独立 50GB 以上 |
| 系统 | Windows 10/11 x64 |
| 虚拟化 | 支持并启用硬件虚拟化 |
| 网络 | 可访问所需 Provider 和镜像仓库 |

最低配置适合：

- 软件安装测试。
- 少量 API 请求。
- 不运行大型本地模型。
- 小规模个人使用。

## 4.2 推荐配置

| 项目 | 推荐要求 |
|---|---|
| CPU | 8 核或以上 |
| 内存 | 16GB～32GB |
| 系统盘 | 100GB |
| 数据盘 | 100GB～500GB |
| GPU | 可选 |
| 网络 | 稳定宽带 |
| 备份 | 独立磁盘或 NAS |

## 4.3 本地模型配置

本地模型对内存和 GPU 显存要求较高。

以下仅为粗略选型参考，实际需求取决于模型参数规模、量化格式、上下文长度、并发数和 Ollama 实现版本。

| 模型规模 | 大致资源需求 | 建议用途 |
|---|---|---|
| 1B～3B | 4GB～8GB 内存 | 简单分类、轻量任务 |
| 7B～8B | 8GB～16GB 内存 | 普通文本任务 |
| 14B | 16GB～32GB 内存 | 中等复杂度任务 |
| 30B 以上 | 32GB 以上，通常需要 GPU 或更大内存 | 较复杂任务 |

注意：

- GPU 显存不是唯一限制。
- 部分模型会使用系统内存和 GPU 混合推理。
- Windows GPU 驱动、CUDA 兼容性和 Ollama 版本必须匹配。
- ModelFlow AI 的路由能力声明应以实际模型能力测试结果为准，不能根据模型名称推断支持工具调用、视觉或结构化输出。

---

# 5. 安装前准备

## 5.1 Windows 系统检查

使用管理员 PowerShell 执行：

```powershell
Get-ComputerInfo |
    Select-Object WindowsProductName,
                  WindowsVersion,
                  OsArchitecture,
                  CsTotalPhysicalMemory
```

检查 CPU：

```powershell
Get-CimInstance Win32_Processor |
    Select-Object Name, NumberOfCores, NumberOfLogicalProcessors
```

检查磁盘：

```powershell
Get-Volume |
    Select-Object DriveLetter, FileSystem, Size, SizeRemaining
```

检查虚拟化：

```powershell
systeminfo
```

检查输出中的 Hyper-V Requirements，确认硬件虚拟化和固件配置满足要求。

## 5.2 目录规划

建议将程序目录和业务数据目录分开。

```text
D:\
│
├── ModelFlow\
│   ├── app\
│   │   ├── compose.yaml
│   │   ├── compose.production.yaml
│   │   ├── .env.example
│   │   └── config\
│   │
│   ├── scripts\
│   │   ├── install.ps1
│   │   ├── start.ps1
│   │   ├── stop.ps1
│   │   ├── restart.ps1
│   │   ├── backup.ps1
│   │   ├── restore.ps1
│   │   ├── upgrade.ps1
│   │   └── uninstall.ps1
│   │
│   └── releases\
│
└── ModelFlowData\
    ├── secrets\
    ├── backups\
    ├── logs\
    ├── config\
    └── exports\
```

建议：

- `D:\ModelFlow`：程序和发布文件。
- `D:\ModelFlowData`：持久化数据和运行配置。
- PostgreSQL 数据优先使用 Docker Named Volume。
- 不要把数据库目录直接映射到 Windows NTFS 目录作为默认生产方案。
- 如果需要将数据放在 Windows 可见路径，应通过明确验证过的挂载方案实现。
- 备份目录不能与数据库唯一存储位置相同。

如果机器只有 C 盘，可以将路径替换为：

```text
C:\ProgramData\ModelFlow
```

或者：

```text
C:\ModelFlow
```

其中 `ProgramData` 更适合保存服务运行数据，用户个人目录不应作为生产数据目录。

## 5.3 端口规划

建议端口：

| 端口 | 用途 | 默认暴露范围 |
|---|---|---|
| 80 | HTTP | 按需开放 |
| 443 | HTTPS | 生产开放 |
| 8080 | 本地开发访问 | 仅本机 |
| 5432 | PostgreSQL | 不对外开放 |
| 11434 | Ollama API | 默认仅本机或内部网络 |

实际端口以最终 Compose 和应用配置为准。

检查端口占用：

```powershell
Get-NetTCPConnection -State Listen |
    Sort-Object LocalPort |
    Format-Table LocalAddress, LocalPort, OwningProcess
```

查询指定端口：

```powershell
Get-NetTCPConnection -LocalPort 8080 -ErrorAction SilentlyContinue
```

## 5.4 Windows 防火墙

生产环境原则：

- 不允许 PostgreSQL 端口对公网开放。
- 不允许 Worker 管理端口对公网开放。
- Ollama 不应无条件监听 `0.0.0.0`。
- 仅允许授权网段访问管理后台。
- 生产 HTTPS 端口按实际访问范围开放。

示例：允许 443 入站。

```powershell
New-NetFirewallRule `
    -DisplayName "ModelFlow HTTPS" `
    -Direction Inbound `
    -Protocol TCP `
    -LocalPort 443 `
    -Action Allow
```

限制管理后台只允许指定网段访问：

```powershell
New-NetFirewallRule `
    -DisplayName "ModelFlow Admin Restricted" `
    -Direction Inbound `
    -Protocol TCP `
    -LocalPort 8080 `
    -RemoteAddress 192.168.1.0/24 `
    -Action Allow
```

注意：

- 上述规则不能自动保证 Docker 发布端口安全。
- Docker Desktop 的端口发布与 Windows 防火墙、WSL2 网络转发之间存在平台差异。
- 必须从另一台机器进行端口连通性验证。
- 不需要开放的端口应保持未发布状态。

---

# 6. 方案 A：Docker Desktop + WSL2 安装

## 6.1 安装 WSL2

以管理员身份启动 PowerShell。

执行：

```powershell
wsl --install
```

根据系统提示重启 Windows。

检查 WSL：

```powershell
wsl --status
wsl --version
wsl -l -v
```

确认默认版本为 WSL2：

```powershell
wsl --set-default-version 2
```

如果已经安装 Ubuntu：

```powershell
wsl --set-version Ubuntu 2
```

具体发行版名称以 `wsl -l -v` 输出为准。

## 6.2 安装 Docker Desktop

从 Docker 官方网站获取适用于 Windows 的 Docker Desktop 安装程序：

https://www.docker.com/products/docker-desktop/

安装时：

- 选择 WSL2 Backend。
- 启用 WSL Integration。
- 不要启用不需要的 Kubernetes 功能。
- 使用稳定版本。
- 记录 Docker Desktop 版本。

安装后检查：

```powershell
docker version
docker compose version
```

检查 Docker 是否正常运行：

```powershell
docker info
```

测试容器：

```powershell
docker run --rm hello-world
```

如果执行失败，先检查 Docker Desktop 是否已经启动，以及 WSL2 集成是否正常。

## 6.3 配置 WSL2 资源限制

可通过 Windows 用户目录中的 `.wslconfig` 限制 WSL2 资源。

路径：

```text
%UserProfile%\.wslconfig
```

示例：

```ini
[wsl2]
memory=8GB
processors=4
swap=4GB
localhostForwarding=true
```

修改后执行：

```powershell
wsl --shutdown
```

然后重新启动 Docker Desktop。

注意：

- 上述配置是示例。
- 不应将 WSL2 可用内存限制得过低。
- 如果运行 Ollama、PostgreSQL 和多个 Worker，需要重新评估资源分配。
- Windows 原生运行的 Ollama 不受 WSL2 内存限制的直接约束，但仍受到整机资源限制。

## 6.4 Docker 镜像准备

有两种方式：

### 方式一：从镜像仓库拉取

```powershell
docker pull <IMAGE_NAME>:<VERSION>
```

示例占位符必须替换为实际镜像地址和固定版本。

禁止生产环境长期使用：

```text
latest
```

建议使用明确的版本号和镜像摘要：

```text
registry.example.com/modelflow/api:1.0.0
registry.example.com/modelflow/api@sha256:<DIGEST>
```

### 方式二：本地构建

进入实际项目仓库：

```powershell
cd D:\ModelFlow\source
```

根据项目 Dockerfile 构建：

```powershell
docker build -t modelflow-api:1.0.0 -f Dockerfile .
```

前端和 Worker 应根据实际构建配置分别构建。

如果 API 和 Worker 使用同一个 Go 二进制入口，应通过不同启动参数或子命令区分，不能未经确认就假定两个独立 Dockerfile 存在。

---

# 7. Docker Compose 配置与启动

## 7.1 配置文件

建议发布包提供：

```text
compose.yaml
compose.production.yaml
compose.ollama.yaml
.env.example
```

其中：

| 文件 | 用途 |
|---|---|
| compose.yaml | 基础服务定义 |
| compose.production.yaml | 生产环境覆盖配置 |
| compose.ollama.yaml | 可选 Ollama 服务扩展 |
| .env.example | 配置变量说明，不保存真实 Secret |

实际文件名应与 MF-12-001 统一。

## 7.2 环境变量配置

复制模板：

```powershell
Copy-Item .env.example .env
```

示例：

```dotenv
APP_ENV=production
APP_LOG_LEVEL=info

APP_HTTP_PORT=8080

POSTGRES_DB=modelflow
POSTGRES_USER=modelflow

POSTGRES_HOST=postgres
POSTGRES_PORT=5432

ROUTER_DEFAULT_STRATEGY=AUTO
PROMPT_OPTIMIZATION_MODE=ALL

OLLAMA_ENABLED=false
```

上述仅展示非敏感配置示例。

数据库密码、JWT 签名密钥、Provider API Key、加密主密钥等敏感配置不得以明文形式提交到 Git。

如果应用尚未支持 Docker Secrets 或文件型 Secret 配置，必须先在 MF-10-004 相关设计和实际代码中补齐，不能假定设置 `*_FILE` 环境变量就会自动生效。

## 7.3 创建 Secret 目录

```powershell
New-Item -ItemType Directory -Force `
    -Path D:\ModelFlowData\secrets
```

设置目录 ACL：

```powershell
icacls D:\ModelFlowData\secrets `
    /inheritance:r
```

授权当前管理员：

```powershell
icacls D:\ModelFlowData\secrets `
    /grant:r "$($env:USERNAME):(OI)(CI)F"
```

如果采用 Windows 服务账号运行原生程序，还必须为实际服务账号单独授权读取权限。

如果使用 Docker Desktop，容器对 Secret 文件的访问还受 Docker Desktop 文件共享和挂载机制影响，必须验证实际可读性。

不要因为宿主机 ACL 已设置，就假设容器内部权限也已经正确。

## 7.4 Compose 配置检查

启动之前执行：

```powershell
docker compose config
```

如果使用多个配置文件：

```powershell
docker compose `
    -f compose.yaml `
    -f compose.production.yaml `
    config
```

如果启用 Ollama：

```powershell
docker compose `
    -f compose.yaml `
    -f compose.production.yaml `
    -f compose.ollama.yaml `
    config
```

检查：

- 服务名称。
- 镜像版本。
- 端口映射。
- Volume。
- 网络。
- 健康检查。
- Secret 挂载。
- 环境变量。
- 容器启动命令。

注意：`docker compose config` 可能展开环境变量并显示敏感值，不应将包含 Secret 的完整输出直接提交到工单、聊天记录或公开日志。

## 7.5 启动数据库

推荐先启动 PostgreSQL：

```powershell
docker compose up -d postgres
```

检查状态：

```powershell
docker compose ps
```

查看数据库日志：

```powershell
docker compose logs --tail=100 postgres
```

等待健康检查通过：

```powershell
docker compose ps
```

如果 PostgreSQL 没有配置健康检查，应通过 `pg_isready` 或实际数据库连接测试确认状态。

不能仅凭容器状态为 `running` 就认为数据库已经可用。

## 7.6 数据库初始化与迁移

数据库初始化必须使用项目正式实现的 Migration 命令。

执行前确认：

1. Migration 工具和版本。
2. Migration 文件路径。
3. 数据库连接配置。
4. 是否使用 Advisory Lock。
5. 是否存在 Dirty Migration。
6. 是否已经有业务数据。

执行原则：

- 全新数据库：执行完整迁移和必要 Seed。
- 已有数据库：先备份，再执行升级迁移。
- 不得在生产环境无条件重建数据库。
- 不得将 Seed 设计成每次启动覆盖管理员和业务配置。
- Migration 失败时停止后续 API/Worker 启动。
- 不得自动使用 Force 命令修复 Dirty Migration。
- 生产环境不允许无条件执行 Down Migration。

如果项目使用独立迁移容器，推荐通过一次性 Compose 服务执行。

示例：

```powershell
docker compose run --rm migrate
```

只有实际 Compose 中已经定义 `migrate` 服务，并且该服务使用正式迁移命令时，才能使用此命令。

如果项目没有独立迁移服务，应使用真实项目提供的迁移入口。

## 7.7 启动完整服务

数据库和迁移完成后：

```powershell
docker compose up -d
```

检查：

```powershell
docker compose ps
```

查看 API：

```powershell
docker compose logs --tail=200 api
```

查看 Worker：

```powershell
docker compose logs --tail=200 worker
```

查看 Nginx：

```powershell
docker compose logs --tail=100 nginx
```

如果实际服务名称不同，应使用 `docker compose config --services` 查看。

## 7.8 启动状态验收

必须确认：

- PostgreSQL 健康。
- API 健康检查通过。
- Worker 成功连接数据库。
- Nginx 能访问 API。
- 前端静态资源正常。
- 管理后台可以登录。
- Provider 测试连接成功。
- OpenAI Compatible API 能正常响应。
- Usage 账单能够正常写入。
- Budget 预留和结算正常。

---

# 8. 方案 B：Windows 原生部署

## 8.1 适用范围

Windows 原生部署适用于：

- 单机部署。
- 不希望安装 Docker Desktop 的用户。
- 需要将 Go 程序作为 Windows 服务运行的企业。
- 希望独立管理 PostgreSQL 和 Ollama 的环境。

原生部署必须通过专项兼容性测试，不应直接视为与 Linux 部署完全等价。

## 8.2 目录结构

```text
D:\ModelFlow\
│
├── bin\
│   ├── modelflow-api.exe
│   └── modelflow-worker.exe
│
├── web\
│   └── dist\
│
├── config\
│   └── config.yaml
│
└── scripts\
    ├── install-service.ps1
    ├── uninstall-service.ps1
    ├── start.ps1
    ├── stop.ps1
    └── health-check.ps1

D:\ModelFlowData\
├── logs\
├── backups\
├── secrets\
├── exports\
└── runtime\
```

## 8.3 安装 Go Runtime

如果发布的是独立 Go 可执行文件，目标机器不需要单独安装 Go。

开发环境可从 Go 官方网站安装对应版本：

https://go.dev/dl/

检查：

```powershell
go version
```

生产发布时应记录：

- Go 编译器版本。
- GOOS。
- GOARCH。
- 构建 Commit。
- 构建时间。
- 依赖版本。
- 构建产物 SHA-256。

Windows 64 位构建示例：

```powershell
$env:GOOS = "windows"
$env:GOARCH = "amd64"

go build -o modelflow-api.exe ./cmd/api
```

Worker 应根据真实项目入口编译。

如果实际项目采用单个可执行文件和子命令，应按正式 CLI 设计执行，不应重复编译不存在的入口。

## 8.4 PostgreSQL 安装

可以使用 PostgreSQL 官方 Windows 安装包：

https://www.postgresql.org/download/windows/

安装时：

- 选择受支持的 PostgreSQL 主版本。
- 设置数据库管理员密码。
- 限制监听地址。
- 不允许不必要的远程连接。
- 启用必要日志。
- 设置数据目录。
- 配置备份目录。

检查服务：

```powershell
Get-Service |
    Where-Object {
        $_.Name -like "*postgres*"
    }
```

检查端口：

```powershell
Get-NetTCPConnection `
    -LocalPort 5432 `
    -State Listen
```

连接测试：

```powershell
pg_isready -h 127.0.0.1 -p 5432
```

如果安装目录未加入 PATH，需要使用 PostgreSQL `bin` 目录中的完整路径执行命令。

## 8.5 创建数据库

示例：

```sql
CREATE ROLE modelflow
WITH LOGIN PASSWORD 'REPLACE_WITH_SECURE_PASSWORD';

CREATE DATABASE modelflow
WITH OWNER modelflow
ENCODING 'UTF8';
```

注意：

- 示例密码不能用于生产。
- 应通过安全方式输入密码。
- 不应将密码写入公开脚本。
- 不应在命令行参数中明文传递密码。
- 应限制数据库账号权限。
- 应根据项目迁移要求补充必要权限。

生产环境建议数据库连接使用本机回环地址或受限内部网络。

## 8.6 安装 API 和 Worker

将发布文件复制到：

```text
D:\ModelFlow\bin
```

先在前台执行，确认配置和日志正常。

示例：

```powershell
cd D:\ModelFlow

.\bin\modelflow-api.exe
```

上述命令仅在实际构建产物和默认启动参数匹配时使用。

如果应用使用配置参数：

```powershell
.\bin\modelflow-api.exe `
    --config D:\ModelFlow\config\config.yaml
```

实际参数必须以应用 CLI 实现为准。

## 8.7 Windows 服务管理

推荐优先评估：

1. 原生 Windows Service 实现。
2. 使用成熟的 Windows 服务包装器。
3. 开发环境使用 PowerShell 启动脚本。

如果使用 NSSM 等第三方工具，必须评估其版本、许可证、维护状态和安全性。

NSSM 官方项目：

https://nssm.cc/

服务管理应具备：

- 自动启动。
- 进程异常退出后恢复。
- 服务停止时优雅退出。
- 日志输出。
- 工作目录配置。
- 环境变量配置。
- 服务账号权限控制。
- 超时和强制终止策略。

不能只依赖 Windows 任务计划程序长期运行 API 和 Worker 进程。

## 8.8 服务账号

不建议使用 LocalSystem 运行应用。

应创建专用低权限账号，例如：

```text
ModelFlowSvc
```

授权范围：

| 目录 | 权限 |
|---|---|
| D:\ModelFlow\bin | 读取、执行 |
| D:\ModelFlow\config | 读取 |
| D:\ModelFlowData\logs | 修改 |
| D:\ModelFlowData\backups | 按需访问 |
| D:\ModelFlowData\secrets | 仅读取授权 Secret |
| PostgreSQL 数据目录 | 不直接访问 |

API 和 Worker 如果没有特殊权限需求，应使用独立服务账号或至少采用受限服务身份。

---

# 9. Windows 文件路径和配置兼容性

## 9.1 路径规范

Go 程序必须使用跨平台路径 API。

推荐：

```go
filepath.Join(baseDir, "config", "config.yaml")
```

不推荐：

```go
baseDir + "/config/config.yaml"
```

应特别注意：

- Windows 盘符。
- 空格。
- 中文目录名。
- 反斜杠转义。
- UNC 网络路径。
- 相对路径。
- 当前工作目录变化。
- 路径长度限制。

配置中应优先使用绝对路径，避免依赖服务启动时的当前工作目录。

## 9.2 路径安全

所有用户可配置路径都应执行：

- 规范化。
- 绝对路径解析。
- 目录存在性检查。
- 文件类型检查。
- 访问权限检查。
- 路径穿越防护。
- 符号链接和重解析点风险评估。

不得允许通过路径参数任意读取系统敏感文件。

## 9.3 换行和编码

要求：

- 配置文件统一使用 UTF-8。
- JSON 输出统一 UTF-8。
- 不依赖 CRLF 或 LF 的固定形式。
- Git 仓库设置合理的 `.gitattributes`。
- PowerShell 脚本使用明确编码。
- 日志不得因为中文路径和中文内容产生乱码。

## 9.4 环境变量

PowerShell 临时设置：

```powershell
$env:APP_ENV = "production"
```

当前用户持久设置：

```powershell
[Environment]::SetEnvironmentVariable(
    "APP_ENV",
    "production",
    "User"
)
```

机器级持久设置：

```powershell
[Environment]::SetEnvironmentVariable(
    "APP_ENV",
    "production",
    "Machine"
)
```

机器级设置需要管理员权限。

注意：服务进程可能不会自动获得已经修改的环境变量，修改后应重新启动服务。

生产环境不建议将高敏感 Secret 直接写入用户级或机器级环境变量。应优先使用受 ACL 保护的 Secret 文件或安全密钥存储方案。

---

# 10. HTTPS、反向代理和 SSE

## 10.1 HTTPS

生产环境必须启用 HTTPS。

推荐架构：

```text
Browser
   │
   ▼
HTTPS :443
   │
   ▼
Nginx
   │
   ├── Web
   │
   └── API
```

证书可以来自：

- 公有 CA。
- 企业内部 CA。
- 已有企业证书系统。

如果使用 Windows 原生部署，Nginx 可以运行在 Docker 容器中，也可以选择经过实际验证的 Windows 原生反向代理实现。

不能未经验证就把 Windows 原生 Nginx 作为长期生产方案承诺。

## 10.2 证书文件权限

证书私钥应：

- 仅授权服务账号读取。
- 不放入 Git 仓库。
- 不打包到普通安装包。
- 不写入日志。
- 不允许普通用户修改。

证书续期后应执行配置检查和安全重载。

## 10.3 SSE 流式响应

ModelFlow AI 提供 OpenAI Compatible API，必须验证 SSE。

Nginx 反向代理需要根据实际接口配置：

```nginx
location /v1/ {
    proxy_pass http://api:8080;

    proxy_http_version 1.1;

    proxy_buffering off;
    proxy_cache off;

    proxy_read_timeout 3600s;
    proxy_send_timeout 3600s;

    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

说明：

- 示例为 Linux Nginx 配置片段。
- 如果 Nginx 在 Windows 原生环境运行，应单独验证配置和服务行为。
- 实际上游地址、超时和路径需要与部署架构匹配。
- 不得对所有 API 无条件设置过长超时。

必须测试：

1. SSE 首个 Token 返回时间。
2. 长时间流式输出。
3. 客户端断开。
4. 上游 Provider 断开。
5. 反向代理超时。
6. 流式输出期间服务停止。

流式响应已经向用户输出可见内容后，不能将另一个模型的完整响应直接拼接到原响应中。

---

# 11. Ollama Windows 安装与配置

## 11.1 安装 Ollama

从官方渠道下载 Windows 安装程序：

https://ollama.com/download

安装完成后检查：

```powershell
ollama --version
```

检查服务接口：

```powershell
Invoke-RestMethod `
    -Uri http://127.0.0.1:11434/api/tags
```

如果接口无法访问，检查 Ollama 是否已经启动。

## 11.2 下载模型

示例：

```powershell
ollama pull qwen3.5:9b
```

模型名称仅为示例，应根据实际可用模型、许可证、硬件和任务质量进行选择。

检查：

```powershell
ollama list
```

运行测试：

```powershell
ollama run qwen3.5:9b
```

## 11.3 模型存储目录

默认模型目录可能位于用户配置目录下。

如果希望迁移到数据盘，可以通过 `OLLAMA_MODELS` 指定模型存储位置。

示例：

```powershell
New-Item -ItemType Directory -Force `
    -Path D:\ModelFlowData\ollama\models

[Environment]::SetEnvironmentVariable(
    "OLLAMA_MODELS",
    "D:\ModelFlowData\ollama\models",
    "User"
)
```

如果 Ollama 以 Windows 服务或独立后台身份运行，应将变量配置到实际运行身份的环境中。

重启 Ollama 后检查模型是否能够正常读取。

不要直接删除旧模型目录。迁移完成并验证模型可运行后，再按备份策略清理。

## 11.4 Ollama 地址

如果 ModelFlow API 在 Windows 原生运行：

```text
http://127.0.0.1:11434
```

如果 API 在 Docker 容器中运行，`127.0.0.1` 指向容器自身，不是 Windows 宿主机。

Docker Desktop 环境可根据实际网络配置使用：

```text
http://host.docker.internal:11434
```

必须验证容器到宿主机的连通性。

如果 Ollama 仅监听本机回环地址，容器可能无法访问。此时需要谨慎调整监听地址，并通过防火墙限制访问范围。

不得为了容器访问方便，直接将 Ollama 无认证 API 暴露到公网。

## 11.5 GPU 配置

验证 GPU：

```powershell
nvidia-smi
```

如果使用 NVIDIA GPU：

- 安装适配系统的驱动。
- 核验 Ollama 支持的 GPU 运行环境。
- 确认模型是否实际使用 GPU。
- 记录显存和系统内存占用。
- 测试 CPU fallback。
- 验证并发情况下的资源稳定性。

不能仅根据安装了 NVIDIA 驱动就判断 Ollama 已经使用 GPU。

## 11.6 ModelFlow 模型注册

在 ModelFlow AI 管理后台配置：

| 字段 | 示例 |
|---|---|
| Provider Type | Ollama |
| Provider Name | Local Ollama |
| Base URL | `http://host.docker.internal:11434` 或 `http://127.0.0.1:11434` |
| Model Name | 实际 Ollama 模型名 |
| Enabled | true |
| Health Check | enabled |

能力声明必须通过实际测试确认：

- Chat Completion。
- Streaming。
- Tool Calling。
- JSON/Structured Output。
- Vision。
- Context Window。

不支持或未经验证的能力不得标记为已支持。

---

# 12. 首次初始化与管理员创建

## 12.1 初始化顺序

推荐初始化流程：

```text
安装程序
   │
   ▼
检查系统环境
   │
   ▼
检查数据库连接
   │
   ▼
执行数据库 Migration
   │
   ▼
执行幂等 Seed
   │
   ▼
初始化系统配置
   │
   ▼
创建首个管理员
   │
   ▼
启动 API 和 Worker
   │
   ▼
访问管理后台
```

## 12.2 管理员初始化

要求：

- 首次安装必须创建管理员。
- 不允许使用固定默认密码。
- 初始化凭据不能写入日志。
- 初始化操作必须具有一次性或幂等保护。
- 创建管理员后应强制修改初始密码。
- 初始化接口不能长期对外开放。
- 初始化完成后关闭初始化入口。

密码存储必须符合 MF-10-002：

- 使用 Argon2id。
- 不存储明文密码。
- 不使用可逆加密代替密码哈希。
- 登录失败执行限流和审计。

## 12.3 初始化完成检查

必须确认：

- 管理员登录成功。
- 默认角色和权限正常。
- 默认模型注册逻辑正常。
- Provider 配置页面可用。
- API Key 创建和撤销正常。
- 系统时间和时区正确。
- 数据库连接正常。
- 日志正常写入。

---

# 13. PowerShell 部署脚本规范

## 13.1 脚本要求

所有部署脚本必须：

- 使用 PowerShell 5.1 或明确声明 PowerShell 7+ 要求。
- 支持中文路径。
- 使用严格错误处理。
- 避免硬编码密码。
- 记录执行日志。
- 检查前置条件。
- 支持重复执行。
- 对破坏性操作要求显式确认。
- 对失败操作给出清晰错误信息。
- 不自动删除业务数据。

建议脚本统一使用：

```powershell
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
```

## 13.2 环境检查脚本

文件：

```text
scripts/check-environment.ps1
```

示例：

```powershell
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

Write-Host "检查 Windows 环境..."

$os = Get-CimInstance Win32_OperatingSystem

Write-Host "OS: $($os.Caption)"
Write-Host "Version: $($os.Version)"

if ($os.OSArchitecture -ne "64-bit") {
    throw "当前版本不满足 x64 部署要求"
}

$docker = Get-Command docker -ErrorAction SilentlyContinue

if (-not $docker) {
    Write-Warning "未检测到 Docker CLI"
}
else {
    docker version
    docker compose version
}

Write-Host "环境检查完成"
```

注意：如果项目计划支持 ARM64，应单独设计架构判断，不能把 x64 限制写死在公共安装逻辑中。

## 13.3 启动脚本

文件：

```text
scripts/start.ps1
```

Docker 方案示例：

```powershell
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$AppDir = "D:\ModelFlow\app"

if (-not (Test-Path $AppDir)) {
    throw "应用目录不存在：$AppDir"
}

Set-Location $AppDir

docker compose up -d

if ($LASTEXITCODE -ne 0) {
    throw "ModelFlow AI 启动失败"
}

docker compose ps
```

## 13.4 停止脚本

文件：

```text
scripts/stop.ps1
```

```powershell
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$AppDir = "D:\ModelFlow\app"

Set-Location $AppDir

docker compose stop

if ($LASTEXITCODE -ne 0) {
    throw "停止服务失败"
}
```

注意：

- `stop` 不删除容器和 Volume。
- 不得在日常停止脚本中执行 `docker compose down -v`。
- 停止服务前应考虑正在执行的请求和后台任务。

## 13.5 重启脚本

文件：

```text
scripts/restart.ps1
```

```powershell
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$AppDir = "D:\ModelFlow\app"

Set-Location $AppDir

docker compose restart

if ($LASTEXITCODE -ne 0) {
    throw "重启服务失败"
}

docker compose ps
```

如果修改了 Compose 配置、镜像版本或环境变量，应使用重新创建容器的部署流程，而不是简单 restart。

## 13.6 健康检查脚本

文件：

```text
scripts/health-check.ps1
```

```powershell
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$HealthUrl = "http://127.0.0.1:8080/health"

try {
    $response = Invoke-RestMethod `
        -Uri $HealthUrl `
        -Method Get `
        -TimeoutSec 10

    Write-Host "健康检查成功"
    $response | ConvertTo-Json -Depth 10
}
catch {
    Write-Error "健康检查失败：$($_.Exception.Message)"
    exit 1
}
```

`/health` 仅为示例。实际路径应以 MF-03-001 和项目路由实现为准。

生产环境应区分：

- Liveness：进程是否存活。
- Readiness：是否可以接收请求。
- Dependency Health：数据库等依赖是否可用。

不能因为某个可选 Provider 不可用，就让整个 API 永久被判定为不可启动。

---

# 14. 数据库备份与恢复

## 14.1 备份原则

必须区分：

- 程序文件。
- 数据库业务数据。
- 配置文件。
- Secret。
- Ollama 模型文件。
- 用户上传文件。

至少保证以下数据可以恢复：

1. PostgreSQL 数据。
2. 系统配置。
3. Secret 加密所需密钥材料。
4. Provider 配置和价格版本。
5. 预算、Usage Ledger 和账单。
6. Prompt 模板和策略。
7. 必要的审计记录。

尤其注意：如果备份了加密后的 Provider Secret，却没有备份对应加密主密钥，恢复后可能无法解密。

加密密钥备份必须独立保护，不能与数据库备份使用相同的访问权限。

## 14.2 Docker 数据库备份

建议使用 PostgreSQL 官方 `pg_dump`。

示例：

```powershell
$BackupDir = "D:\ModelFlowData\backups"

New-Item -ItemType Directory -Force `
    -Path $BackupDir | Out-Null

$Timestamp = Get-Date -Format "yyyyMMdd-HHmmss"

$BackupFile = Join-Path `
    $BackupDir `
    "modelflow-$Timestamp.dump"

docker compose exec -T postgres `
    pg_dump `
    -U modelflow `
    -d modelflow `
    -Fc `
    -f /tmp/modelflow.dump

docker compose cp `
    postgres:/tmp/modelflow.dump `
    $BackupFile

if (-not (Test-Path $BackupFile)) {
    throw "数据库备份文件不存在"
}

Write-Host "备份完成：$BackupFile"
```

说明：

- 此示例假设容器内 PostgreSQL 用户和数据库名称均为 `modelflow`。
- 生产环境应从受保护的 Secret 配置中读取密码。
- 应清理容器临时目录中的备份文件。
- 生产脚本应使用唯一临时文件名，并在失败时执行清理。
- 备份完成后应验证文件大小、退出码和可恢复性。
- 对于高并发写入环境，应制定一致性备份策略。

如果 PostgreSQL 容器内没有 `pg_dump` 或实际容器名称不同，应根据实际镜像调整。

## 14.3 原生 PostgreSQL 备份

```powershell
pg_dump `
    -h 127.0.0.1 `
    -p 5432 `
    -U modelflow `
    -d modelflow `
    -Fc `
    -f D:\ModelFlowData\backups\modelflow.dump
```

密码应通过安全交互或受保护的凭据机制提供，不能硬编码到脚本。

## 14.4 恢复

恢复前：

1. 停止 API 和 Worker。
2. 备份当前数据库。
3. 确认目标数据库。
4. 检查备份文件。
5. 确认 PostgreSQL 主版本兼容性。
6. 明确恢复是否覆盖已有数据。

示例：

```powershell
pg_restore `
    -h 127.0.0.1 `
    -p 5432 `
    -U modelflow `
    -d modelflow `
    --no-owner `
    D:\ModelFlowData\backups\modelflow.dump
```

此命令不是通用覆盖恢复命令。如果目标库已有对象，可能出现冲突。

生产环境应根据恢复目标选择：

- 恢复到新数据库。
- 恢复到空数据库。
- 通过受控流程替换现有数据库。

禁止在未备份的情况下直接执行破坏性恢复。

## 14.5 备份策略

建议：

| 数据 | 建议策略 |
|---|---|
| PostgreSQL | 每日全量备份 |
| 关键账本 | 长期保留并定期校验 |
| 配置 | 每次变更后备份 |
| Secret 密钥材料 | 独立加密备份 |
| 审计记录 | 按合规策略保留 |
| Ollama 模型 | 可重新下载的情况下按需备份 |

RPO/RTO 应由实际部署规模和业务要求确定。

初始目标可参考：

- RPO：24 小时。
- RTO：4 小时。

这两个数字是待验证的初始目标，不是默认能够保证的服务承诺。

---

# 15. 系统升级与版本管理

## 15.1 升级原则

升级必须具备：

- 升级前检查。
- 备份。
- 版本兼容性验证。
- 数据库迁移。
- 服务更新。
- 健康检查。
- 失败停止。
- 明确回滚路径。

不能只更新 Docker 镜像而不检查数据库 Schema 和配置兼容性。

## 15.2 Docker 版本升级流程

### 第一步：确认当前版本

```powershell
docker compose ps
docker compose images
```

记录：

- 当前应用版本。
- API 镜像。
- Worker 镜像。
- 数据库版本。
- 配置版本。
- Migration 版本。

### 第二步：备份

执行完整数据库备份。

同时备份：

- 配置。
- Secret 加密密钥。
- 必要业务文件。

### 第三步：准备新版本

获取正式发布包。

验证：

- 镜像版本。
- 镜像摘要。
- 发布签名（如果发布流程支持）。
- Migration 文件。
- 配置变更。
- 兼容性说明。

### 第四步：更新镜像

```powershell
docker compose pull
```

如果使用本地构建，则使用正式构建流程。

### 第五步：执行数据库迁移

使用当前版本正式定义的 Migration 入口。

执行前必须检查：

- 是否支持当前数据库版本。
- 是否存在破坏性变更。
- 是否需要停机。
- 是否需要数据转换。
- 是否支持旧版本程序兼容。

### 第六步：重新创建服务

```powershell
docker compose up -d
```

### 第七步：验收

检查：

```powershell
docker compose ps
docker compose logs --tail=200 api
docker compose logs --tail=200 worker
```

同时验证：

- 登录。
- 模型列表。
- Provider 连接。
- OpenAI API。
- SSE。
- Prompt 优化。
- AUTO 路由。
- Quality。
- Usage Ledger。
- Budget 结算。

## 15.3 回滚策略

应用程序回滚与数据库回滚必须分开设计。

如果数据库迁移采用 Expand-Migrate-Contract：

- Expand 阶段优先保证旧版本兼容。
- Migrate 阶段完成数据迁移。
- Contract 阶段才删除旧字段或旧结构。

生产环境不得默认自动执行 Down Migration。

如果迁移包含不可逆的数据转换，应优先通过恢复备份回滚。

回滚流程：

```text
停止新版本
    │
    ▼
确认失败原因
    │
    ▼
判断数据库是否发生破坏性变更
    │
    ├── 否：恢复旧版本应用
    │
    └── 是：制定数据库恢复方案
    │
    ▼
恢复服务
    │
    ▼
执行完整验收
```

---

# 16. 日志、监控与故障排查

## 16.1 日志目录

建议：

```text
D:\ModelFlowData\logs\
├── api\
├── worker\
├── nginx\
├── migration\
└── installer\
```

日志要求：

- 使用结构化 JSON。
- 记录时间戳。
- 记录 Request ID。
- 记录 Trace ID（如果实现）。
- 记录模型和 Provider 标识。
- 记录错误分类。
- 记录耗时。
- 记录 Token 和费用统计状态。

禁止记录：

- API Key。
- JWT。
- Refresh Token。
- 用户密码。
- 数据库密码。
- 加密主密钥。
- 完整敏感 Prompt。
- 不必要的个人信息。

## 16.2 Docker 日志查看

```powershell
docker compose logs -f api
```

查看 Worker：

```powershell
docker compose logs -f worker
```

查看最近日志：

```powershell
docker compose logs --tail=200 api
```

查看全部服务：

```powershell
docker compose logs --tail=100
```

## 16.3 常见故障

| 故障 | 可能原因 | 处理 |
|---|---|---|
| Docker 无法启动 | WSL2 异常、虚拟化关闭 | 检查 BIOS 和 WSL2 |
| Docker 镜像拉取失败 | 网络、DNS、仓库认证 | 检查镜像源和认证 |
| API 无法连接数据库 | 连接串错误、数据库未就绪 | 检查服务和连接配置 |
| API 容器反复重启 | 配置错误、迁移失败 | 查看 API 日志 |
| Worker 无任务 | 队列异常、任务状态错误 | 检查数据库和 Worker 日志 |
| Ollama 无法访问 | 地址错误、监听地址受限 | 检查本机及容器网络 |
| 模型推理缓慢 | 内存不足、CPU fallback | 检查资源和 GPU |
| SSE 中途断开 | 代理缓冲、超时 | 检查代理配置 |
| 数据库磁盘满 | 日志、账单和数据持续增长 | 检查保留策略和磁盘 |
| Provider 连接失败 | Key 错误、DNS、TLS、限流 | 执行连接测试 |
| Windows 服务启动失败 | 账号权限、工作目录、配置 | 检查服务配置和事件日志 |

## 16.4 Windows 事件日志

查询系统错误：

```powershell
Get-WinEvent -LogName System -MaxEvents 100 |
    Select-Object TimeCreated, Id, LevelDisplayName, Message
```

查询应用日志：

```powershell
Get-WinEvent -LogName Application -MaxEvents 100 |
    Select-Object TimeCreated, Id, LevelDisplayName, Message
```

## 16.5 磁盘空间监控

```powershell
Get-Volume |
    Select-Object DriveLetter,
                  Size,
                  SizeRemaining
```

Docker 磁盘使用情况：

```powershell
docker system df
```

注意：

- 不要直接执行 `docker system prune -a --volumes`。
- 不要清理正在使用的 Volume。
- 不要将 Docker 缓存清理当作数据库空间不足的解决办法。
- 应区分镜像、容器、日志、Volume 和模型文件占用。

---

# 17. 安全配置要求

## 17.1 Windows 主机安全

生产环境要求：

- 启用系统安全更新。
- 启用 Windows Defender 或企业端点防护。
- 禁止不必要的远程访问。
- 限制管理员账号使用。
- 关闭不必要端口。
- 启用磁盘加密（适用时）。
- 对安装目录和数据目录配置 ACL。
- 定期检查服务账号权限。

## 17.2 Docker 安全

要求：

- 使用可信镜像。
- 固定版本和摘要。
- 容器非 root 运行。
- 尽可能使用只读文件系统。
- 删除不必要 Linux Capabilities。
- 启用 `no-new-privileges`。
- 不挂载 Docker Socket 到业务容器。
- 不使用 privileged 模式，除非有经过批准的必要性。
- 不将 PostgreSQL 端口发布到公网。
- 限制容器资源。
- 对镜像执行漏洞扫描。

Docker Desktop 本身具有较高宿主机权限，应限制其使用账号和访问范围。

## 17.3 Secret 安全

必须区分：

1. ModelFlow 用户 API Key。
2. Provider API Key。
3. JWT 签名密钥。
4. Provider Secret 加密主密钥。
5. PostgreSQL 密码。
6. TLS 私钥。

要求：

- 用户 API Key 只存摘要。
- Provider API Key 使用可恢复加密存储。
- 加密主密钥不能与数据库内容一同明文保存。
- Secret 创建后按安全策略展示。
- 日志必须脱敏。
- 支持轮换和撤销。
- 配置备份必须保护密钥材料。

## 17.4 Prompt 和模型调用安全

Windows 部署不改变 ModelFlow AI 的安全边界：

- Prompt Injection 输入视为不可信数据。
- 工具调用权限由应用授权控制。
- Provider 自定义 Base URL 必须执行 SSRF 防护。
- 禁止访问云元数据和未经授权的内网地址。
- 限制重定向和 DNS Rebinding 风险。
- 对工具调用实施幂等控制。
- 对模型调用实施预算和限流。
- 流式响应断开后取消上游请求。

---

# 18. 卸载与数据保留

## 18.1 卸载原则

卸载程序不得默认删除业务数据。

卸载时必须区分：

- 删除程序文件。
- 删除 Docker 容器。
- 删除 Docker 网络。
- 删除镜像。
- 删除数据库 Volume。
- 删除 Secret。
- 删除备份。
- 删除 Ollama 模型。

其中数据库 Volume、Secret 和备份均属于高风险数据。

## 18.2 Docker 卸载

停止服务：

```powershell
docker compose stop
```

删除容器和网络：

```powershell
docker compose down
```

注意：不要默认使用：

```powershell
docker compose down -v
```

该命令可能删除数据库持久化 Volume。

只有在用户明确选择永久删除数据，并确认备份已完成后，才能执行 Volume 删除操作。

## 18.3 原生服务卸载

卸载流程：

1. 停止 API。
2. 停止 Worker。
3. 确认数据库备份。
4. 注销 Windows 服务。
5. 删除程序文件。
6. 保留数据目录。
7. 保留 Secret 备份。
8. 输出卸载报告。

## 18.4 数据删除确认

如果用户选择彻底删除数据，必须二次确认：

```text
此操作将删除 ModelFlow AI 的业务数据、配置和本地备份。

删除后无法通过普通卸载操作恢复。

请输入 DELETE-MODELFLOW 确认。
```

实际卸载程序应使用明确的二次确认机制，而不是仅依赖一个默认勾选框。

---

# 19. Windows 部署测试矩阵

## 19.1 安装测试

| 编号 | 测试项 | 验收标准 |
|---|---|---|
| WIN-001 | Windows 11 全新安装 | 成功 |
| WIN-002 | Windows 10 兼容安装 | 在声明支持的版本成功 |
| WIN-003 | WSL2 初始化 | 成功 |
| WIN-004 | Docker Desktop 安装 | 正常运行 |
| WIN-005 | Docker Compose 启动 | 所有必需服务健康 |
| WIN-006 | 原生 PostgreSQL 安装 | 正常连接 |
| WIN-007 | 原生 API 启动 | 正常响应 |
| WIN-008 | 原生 Worker 启动 | 能处理任务 |
| WIN-009 | 中文路径 | 无异常 |
| WIN-010 | 空格路径 | 无异常 |

## 19.2 功能测试

| 编号 | 测试项 | 验收标准 |
|---|---|---|
| WIN-011 | 管理员初始化 | 成功 |
| WIN-012 | 用户登录 | 成功 |
| WIN-013 | API Key 创建 | 成功 |
| WIN-014 | Provider 添加 | 成功 |
| WIN-015 | 模型注册 | 成功 |
| WIN-016 | Ollama 连接 | 成功 |
| WIN-017 | 云端 Provider 连接 | 成功 |
| WIN-018 | OpenAI 兼容调用 | 成功 |
| WIN-019 | SSE 流式响应 | 正常 |
| WIN-020 | Worker 异步任务 | 正常 |
| WIN-021 | Prompt 优化 | 通过保护规则验证 |
| WIN-022 | AUTO 路由 | 决策符合硬过滤和评分策略 |
| WIN-023 | Usage 统计 | 正常 |
| WIN-024 | Budget 结算 | 账务一致 |

## 19.3 稳定性测试

| 编号 | 测试项 | 验收标准 |
|---|---|---|
| WIN-025 | API 进程异常退出 | 按部署方案恢复 |
| WIN-026 | Worker 异常退出 | 无任务丢失或重复结算 |
| WIN-027 | PostgreSQL 重启 | 数据完整 |
| WIN-028 | Windows 重启 | 服务按策略恢复 |
| WIN-029 | Docker Desktop 重启 | 容器按策略恢复 |
| WIN-030 | 网络中断 | 错误分类和恢复正常 |
| WIN-031 | 磁盘空间不足 | 有明确错误和告警 |
| WIN-032 | 客户端中断 SSE | 上游请求正确取消 |
| WIN-033 | Ollama 退出 | 本地模型故障被正确识别 |
| WIN-034 | Provider 限流 | 重试策略正常 |

## 19.4 数据安全测试

| 编号 | 测试项 | 验收标准 |
|---|---|---|
| WIN-035 | 数据库备份 | 成功 |
| WIN-036 | 数据库恢复 | 数据一致 |
| WIN-037 | Secret 权限 | 未授权账号不能读取 |
| WIN-038 | 日志脱敏 | 不出现密钥 |
| WIN-039 | 卸载保留数据 | 数据不被删除 |
| WIN-040 | 升级回滚 | 按兼容策略成功 |
| WIN-041 | 数据库端口检查 | 不对公网暴露 |
| WIN-042 | Ollama 访问控制 | 未授权网络无法访问 |

---

# 20. AI 编程工具实施任务分解

本章节用于将 Windows 部署能力转化为具体开发任务。

## WIN-DEV-001：Windows 环境兼容性检查

**目标：** 实现 Windows 部署环境检查。

任务：

- 检查 Windows 版本。
- 检查架构。
- 检查 Docker CLI。
- 检查 Docker Compose。
- 检查 WSL2。
- 检查磁盘空间。
- 检查端口占用。
- 检查数据目录权限。
- 输出结构化检查结果。

验收：

- 能区分警告和阻断错误。
- 不修改用户系统配置。
- 失败时给出明确处理建议。

## WIN-DEV-002：Windows 安装目录管理

**目标：** 统一安装路径和数据路径。

任务：

- 实现安装目录配置。
- 实现数据目录配置。
- 检查路径合法性。
- 支持中文路径。
- 支持带空格路径。
- 检查目录访问权限。
- 防止路径穿越。

验收：

- 路径配置可重复使用。
- 程序不依赖当前工作目录。
- 数据目录与程序目录分离。

## WIN-DEV-003：PowerShell 部署脚本

任务：

- `check-environment.ps1`
- `install.ps1`
- `start.ps1`
- `stop.ps1`
- `restart.ps1`
- `health-check.ps1`
- `backup.ps1`
- `restore.ps1`
- `upgrade.ps1`
- `uninstall.ps1`

验收：

- 脚本具备严格错误处理。
- 支持重复执行。
- 失败后不破坏已有数据。
- 破坏性操作要求显式确认。
- 日志不泄露 Secret。

## WIN-DEV-004：Docker Compose Windows 部署适配

任务：

- 核对 Compose 文件。
- 验证 Windows 路径挂载。
- 验证 Named Volume。
- 验证 Secret 挂载。
- 验证网络通信。
- 验证健康检查。
- 验证容器自动恢复。
- 验证 Docker Desktop 重启后的状态。

验收：

- 所有必需服务正常运行。
- 数据库数据持久化。
- 不暴露数据库公网端口。
- 不依赖固定容器 IP。

## WIN-DEV-005：Windows 原生服务支持

任务：

- 验证 Go API 在 Windows 运行。
- 验证 Worker 在 Windows 运行。
- 实现优雅关闭。
- 实现日志输出。
- 实现 Windows 服务安装和卸载。
- 实现服务账号权限检查。
- 实现异常恢复策略。

验收：

- API 能以服务方式运行。
- Worker 能以服务方式运行。
- 系统重启后按策略启动。
- 服务停止时不产生账务重复结算。

## WIN-DEV-006：Windows 数据库部署适配

任务：

- PostgreSQL 连接配置。
- 数据库初始化。
- Migration。
- Seed。
- 数据库备份。
- 数据库恢复。
- 连接故障检测。

验收：

- 全新安装成功。
- 升级迁移成功。
- 备份恢复成功。
- 账本和预算数据一致。

## WIN-DEV-007：Ollama Windows 适配

任务：

- Ollama 地址配置。
- Ollama 连接测试。
- 模型列表发现。
- 模型注册。
- 模型能力检测。
- GPU 使用状态检查。
- 模型不可用状态识别。

验收：

- 支持本机 Ollama。
- 支持 Docker 容器访问 Windows Ollama。
- 不将 Ollama 无认证接口暴露到公网。
- 不虚报模型能力。

## WIN-DEV-008：升级和卸载

任务：

- 版本检查。
- 数据库兼容性检查。
- 升级前备份。
- 镜像和程序更新。
- Migration。
- 健康检查。
- 应用回滚。
- 数据保留。
- 卸载确认。

验收：

- 升级失败不会自动删除业务数据。
- 不兼容迁移能够阻止升级。
- 卸载默认保留数据。
- 版本信息可追踪。

## WIN-DEV-009：Windows 安全加固

任务：

- Secret 文件 ACL。
- 服务账号权限。
- Docker 端口检查。
- Ollama 网络限制。
- 日志脱敏。
- 数据库访问限制。
- TLS 配置检查。

验收：

- 敏感信息不会写入日志。
- 数据库不对公网开放。
- 未授权账号不能访问 Secret。
- 安全检查结果可导出。

---

# 21. 发布包结构

建议正式 Windows 发布包采用：

```text
ModelFlow-AI-Windows-x64-1.0.0\
│
├── README-WINDOWS.md
│
├── installer\
│   └── ModelFlow-Installer.exe
│
├── app\
│   ├── compose.yaml
│   ├── compose.production.yaml
│   ├── compose.ollama.yaml
│   ├── .env.example
│   └── config\
│
├── scripts\
│   ├── check-environment.ps1
│   ├── install.ps1
│   ├── start.ps1
│   ├── stop.ps1
│   ├── restart.ps1
│   ├── health-check.ps1
│   ├── backup.ps1
│   ├── restore.ps1
│   ├── upgrade.ps1
│   └── uninstall.ps1
│
├── docs\
│   ├── INSTALL.md
│   ├── UPGRADE.md
│   ├── BACKUP.md
│   └── TROUBLESHOOTING.md
│
└── checksums\
    └── SHA256SUMS
```

注意：

- 如果正式版本依赖远程拉取镜像，安装包不一定包含所有镜像。
- 如果发布离线安装包，需要明确包含哪些镜像、数据库版本和依赖。
- 发布包不能包含真实 Provider API Key。
- 发布包不能包含生产数据库密码。
- 发布包不能包含生产 JWT 密钥。
- 发布包必须提供 SHA-256 校验值。
- 安装程序签名能力应纳入正式发布流程。

---

# 22. Windows 生产部署验收标准

## 22.1 基础验收

- [ ] 操作系统版本符合支持矩阵。
- [ ] Docker Desktop 和 WSL2 正常（Docker 方案）。
- [ ] PostgreSQL 正常。
- [ ] API 正常。
- [ ] Worker 正常。
- [ ] 前端正常。
- [ ] Nginx 正常（如使用）。
- [ ] 健康检查正常。

## 22.2 业务验收

- [ ] 管理员能够登录。
- [ ] 用户 API Key 能正常创建和撤销。
- [ ] Provider 能正常添加。
- [ ] 模型能够注册。
- [ ] OpenAI Compatible API 正常。
- [ ] SSE 正常。
- [ ] Prompt 优化正常。
- [ ] AUTO 路由正常。
- [ ] Quality 验证正常。
- [ ] Usage 统计正常。
- [ ] Budget 预留和结算一致。

## 22.3 安全验收

- [ ] HTTPS 已启用。
- [ ] 数据库不暴露公网。
- [ ] Ollama 不暴露公网。
- [ ] Secret 已受保护。
- [ ] 日志不包含敏感信息。
- [ ] 服务使用受限账号。
- [ ] Docker 镜像来源可信。
- [ ] 安全更新已执行。

## 22.4 运维验收

- [ ] 系统重启后服务能恢复。
- [ ] 日志能够查询。
- [ ] 备份任务已配置。
- [ ] 数据库恢复已演练。
- [ ] 升级流程已验证。
- [ ] 回滚方案已验证。
- [ ] 卸载不会默认删除数据。
- [ ] 故障处理手册已交付。

---

# 23. 实施顺序与里程碑

| 阶段 | 工作内容 | 交付结果 |
|---|---|---|
| P0 | Windows 环境检查 | 环境检查脚本 |
| P0 | Docker Desktop + WSL2 | 完成基础运行环境 |
| P0 | Compose 部署 | API、Worker、PostgreSQL 正常 |
| P0 | 数据库初始化 | Migration、Seed 完成 |
| P0 | 管理员初始化 | 可以登录 |
| P0 | Ollama 接入 | 本地模型可调用 |
| P0 | Provider 接入 | 云端模型可调用 |
| P1 | PowerShell 管理脚本 | 启停、检查、备份 |
| P1 | HTTPS 与 SSE | 生产访问能力 |
| P1 | 升级与回滚 | 版本升级流程 |
| P1 | 安全加固 | Secret、ACL、端口控制 |
| P2 | Windows 原生部署 | API/Worker 服务化 |
| P2 | Windows 安装程序 | 可重复安装和卸载 |

## 23.1 第一阶段交付标准

第一阶段至少必须完成：

1. Windows 11 + WSL2 + Docker Desktop 部署。
2. PostgreSQL 数据持久化。
3. API 和 Worker 正常运行。
4. 前端管理后台正常访问。
5. Provider 管理和模型注册。
6. Ollama 本地模型连接。
7. OpenAI Compatible API 调用。
8. Prompt 优化与 AUTO 路由。
9. Usage 和 Budget 结算。
10. 数据库备份和恢复。
11. 升级和卸载数据保护。

Windows 原生服务部署可以作为后续增强能力，不应阻塞第一阶段 Docker 部署。

---

# 24. 给 AI 编程工具的总执行提示词

```text
你现在负责 ModelFlow AI 项目的 Windows 部署工程实施。

项目技术栈：
- Go
- Vue 3
- TypeScript
- PostgreSQL
- Docker Compose
- Ollama

请严格遵守以下要求：

一、开始前检查
1. 阅读项目目录结构。
2. 检查现有 Dockerfile。
3. 检查 Compose 文件。
4. 检查 Go API 和 Worker 启动入口。
5. 检查数据库 Migration。
6. 检查环境变量定义。
7. 检查健康检查接口。
8. 检查前端构建和静态资源部署方式。
9. 不允许假设不存在的文件、命令或配置已经实现。

二、实施范围
1. Windows 10/11 x64 环境检查。
2. Docker Desktop + WSL2 部署。
3. PostgreSQL 持久化。
4. API 和 Worker 启停。
5. PowerShell 部署脚本。
6. 数据库初始化和迁移。
7. 数据库备份和恢复。
8. Ollama Windows 接入。
9. Secret 和目录 ACL。
10. 升级、回滚和卸载。

三、开发约束
1. 不得硬编码生产密码。
2. 不得将 Secret 提交 Git。
3. 不得在卸载时默认删除数据库 Volume。
4. 不得自动执行破坏性数据库迁移。
5. 不得使用 latest 作为生产镜像唯一版本标识。
6. 不得将 PostgreSQL 端口暴露到公网。
7. 不得无条件开放 Ollama API。
8. 不得将 Docker 容器中的 localhost 当作 Windows 宿主机地址。
9. 所有 PowerShell 脚本必须具备错误处理。
10. 所有脚本必须支持中文路径和带空格路径。
11. 所有关键操作必须有日志和验收结果。

四、实施步骤
Step 1：分析当前项目结构。
Step 2：列出现有部署能力和缺失项。
Step 3：制定 Windows 部署文件变更清单。
Step 4：实现环境检查脚本。
Step 5：实现安装、启动、停止和健康检查脚本。
Step 6：实现备份和恢复脚本。
Step 7：验证 Docker Compose 部署。
Step 8：验证 Ollama 连接。
Step 9：验证数据库迁移和管理员初始化。
Step 10：验证升级和回滚。
Step 11：执行 Windows 部署测试矩阵。
Step 12：输出实施报告。

五、交付要求
1. 每个新增文件必须说明用途。
2. 每个修改文件必须说明修改内容。
3. 提供可执行 PowerShell 命令。
4. 提供测试代码和测试结果。
5. 提供实际运行截图或日志（如执行环境允许）。
6. 对未完成的项目明确标记。
7. 不得把未经执行的测试描述为测试通过。
8. 不得把示例命令描述为项目已经支持的正式命令。

请优先完成可运行的 Docker Desktop + WSL2 部署能力，
Windows 原生服务化作为第二阶段实施。
```

---

# 25. 文档关联与实施约束

本手册需要与以下文档共同执行：

| 文档 | 关联内容 |
|---|---|
| MF-01-001 | 系统总体架构 |
| MF-01-002 | 模块职责和边界 |
| MF-02-001 | 数据库总体设计 |
| MF-02-004 | 数据库迁移和数据保留 |
| MF-03-001 | API 总体设计 |
| MF-04-001 | Provider 插件架构 |
| MF-05-001 | Prompt Engine 总体设计 |
| MF-06-001 | AUTO 路由设计 |
| MF-08-003 | Usage Ledger 和成本账本 |
| MF-10-004 | Provider Secret 加密存储 |
| MF-10-008 | 系统安全基线 |
| MF-11-005 | 跨平台兼容性测试 |
| MF-12-001 | Docker Compose 部署架构 |
| MF-12-002 | Linux 部署实施手册 |

**最终约束：**

Windows 部署不能改变 ModelFlow AI 的业务架构和安全规则。Windows 只是运行平台差异，所有模型调用、Prompt 优化、质量评估、路由决策、预算控制、成本结算和安全审计必须继续遵循统一模块边界。

任何为了适配 Windows 而绕过 Application、Router、Quality、Cost、Budget 或 Secret Manager 的实现，都不符合项目设计要求。

---

## 勘误与演练记录（2026-11-25，P2-5，以实现为准）

> 本文前述命令示例中的 Compose 文件名为早期设计命名。下表为仓库实际文件名，部署时以本表为准（与 `docs/12-deployment/01` 的勘误口径一致）。

### 文件名对照

| 本文示例 | 仓库实际文件 | 说明 |
|---|---|---|
| `compose.yaml` | `deployments/docker-compose.yml` | 基础/开发/单机 compose |
| `compose.production.yaml` / `compose.prod.yaml` | `deployments/compose.prod.yml` | 生产镜像覆盖 |
| `compose.dev.yaml` | 无单独文件 | 开发态直接用基础文件；Ollama 用 `--profile ollama` |
| `deploy/compose/*` 目录 | `deployments/` 目录 | 目录名统一为 `deployments/` |
| —（新增） | `deployments/compose.observability.yml` | P2-1 可观测性 profile，`--profile observability` 启用 |

### 实际启动命令

```powershell
# 开发/单机
docker compose -f deployments\docker-compose.yml up -d

# 生产（需 MODELFLOW_VERSION）
$env:MODELFLOW_VERSION="1.0.0"
docker compose -f deployments\docker-compose.yml -f deployments\compose.prod.yml up -d

# 可观测性（P2-1，可选）
docker compose -f deployments\docker-compose.yml -f deployments\compose.observability.yml --profile observability up -d
```

### 全栈 Compose 演练结果（2026-11-25）

- 配置校验：`docker compose config` 对 default / `ollama` / `observability` / `compose.prod.yml` 叠加四种组合全部通过。
- 镜像构建：`deployments/api.Dockerfile` 以 vendor 离线模式构建成功，不依赖 Docker Hub（此前 phase-09 记录的 "Docker Hub 不可达" 阻塞对 vendor 链路不适用）。
- 容器实测：以 `modelflow-api:dev` 同构镜像启动 API 容器连接 PostgreSQL，验证 `/health` 返回 ok、`/metrics`（P2-1）返回 Prometheus 指标、`/api/v1/models?limit=1`（P2-3）返回 `{items,total}` 分页结构；验证通过后容器与临时镜像已清理。
- **Windows/Docker Desktop 注意**：使用 `--network host` 时，容器内 `127.0.0.1` 指向容器自身而非 Windows 宿主，从 Windows 侧 `curl localhost:<port>` 可能不通；请改用 compose 默认桥接网络 + `ports` 映射（如基础文件已配置的 `8080:8080`），或在容器内 `docker exec ... wget` 验证。这不是应用缺陷。
- 五服务完整栈（含 nginx 静态页、Ollama 推理）的端到端浏览器级演练仍建议在有完整镜像的环境人工执行；本轮验证覆盖 API+DB 核心链路与全部 compose 配置组合。

---

**文档结束**