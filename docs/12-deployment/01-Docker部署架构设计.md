# MF-12-001-Docker Compose 部署架构、服务编排与生产部署详细设计说明书

**文档编号：** MF-12-001  
**文档名称：** Docker Compose 部署架构、服务编排与生产部署详细设计说明书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**文档类型：** 技术详细设计 / 部署实施规范  
**适用阶段：** 第一阶段 MVP、测试环境、生产环境  
**目标平台：** Linux Docker、Windows Docker Desktop  
**技术栈：** Go、Vue 3、TypeScript、PostgreSQL、Docker Compose

---

# 1. 文档目标

本文档定义 ModelFlow AI 基于 Docker Compose 的部署架构、容器划分、服务编排、网络拓扑、持久化存储、配置管理、生产部署、安全基线、健康检查、升级和故障恢复规范。

目标是让 AI 编程工具能够依据本文档完成：

1. 项目 Docker 化。
2. Docker Compose 服务编排。
3. PostgreSQL 持久化部署。
4. Go 后端 API 服务容器化。
5. Vue 前端构建和 Nginx 静态资源部署。
6. Worker 异步任务执行服务部署。
7. Ollama 本地模型服务可选集成。
8. Linux Docker 生产部署。
9. Windows Docker Desktop 开发和测试部署。
10. 环境变量、Secret、数据卷、网络和健康检查配置。
11. 生产环境升级、回滚、备份与恢复。
12. 部署状态检查和自动化验收。

本文档不将 Docker Compose 定义为 Kubernetes 的替代品。第一阶段采用 Docker Compose，是为了降低部署复杂度和资源开销，满足单机、轻量服务器和中小规模部署需求。

---

# 2. 部署总体设计

## 2.1 部署目标

ModelFlow AI 采用 Gateway 统一接入架构。

所有外部模型请求首先进入 ModelFlow AI Gateway，再由 Application、Prompt Engine、Router、Provider 等模块完成请求处理。

部署架构必须保证：

- 外部客户端只访问 Gateway。
- PostgreSQL 不直接暴露到公网。
- Provider Secret 不出现在镜像、日志和前端。
- API 与 Worker 可以独立运行和扩展。
- 数据库数据独立持久化。
- Ollama 可以按需启用。
- Docker 容器重建不能导致业务数据丢失。
- 单个 Provider 故障不应导致整个系统无法启动。
- 云端模型不可用时，系统仍能正常管理 Provider 和模型配置。
- Docker 部署与非 Docker 部署的应用配置保持一致。

## 2.2 部署架构

<escape>```text
                       外部客户端
                           |
                           |
                    HTTPS / HTTP
                           |
                           v
                 +-------------------+
                 |    Nginx Proxy    |
                 |  TLS / Static UI  |
                 +-------------------+
                           |
                    /api  |  /
                           |
                           v
                 +-------------------+
                 |   ModelFlow API   |
                 |       Go          |
                 |                   |
                 | Gateway           |
                 | Application       |
                 | Router            |
                 | Prompt Engine     |
                 | Quality           |
                 | Provider Manager  |
                 +-------------------+
                      |         |
                      |         |
                      v         v
              +-------------+  +-------------+
              | PostgreSQL  |  |  Ollama     |
              |             |  |  Optional   |
              | Config      |  | Local Model |
              | Usage       |  +-------------+
              | Budget      |
              | Audit       |
              +-------------+
                      ^
                      |
                      |
              +-------------------+
              | ModelFlow Worker  |
              |                   |
              | Async Jobs        |
              | Cleanup            |
              | Health Tasks      |
              +-------------------+

                 外部云端 Provider
                         ^
                         |
                  HTTPS API Calls
                         |
                  ModelFlow API
```
</escape>

## 2.3 服务组成

第一阶段建议采用以下服务：

| 服务 | 容器名称 | 是否必需 | 说明 |
|---|---|---:|---|
| Nginx | modelflow-nginx | 是 | 前端静态资源、反向代理 |
| API | modelflow-api | 是 | Go API、Gateway、业务编排 |
| Worker | modelflow-worker | 是 | 异步任务处理 |
| PostgreSQL | modelflow-postgres | 是 | 业务数据库 |
| Ollama | modelflow-ollama | 否 | 本地模型推理 |
| Redis | 暂不部署 | 否 | 第一阶段不强制依赖 |

### 2.3.1 为什么第一阶段不强制引入 Redis

第一阶段使用 PostgreSQL 实现持久化异步任务队列。

主要原因：

- 减少服务数量。
- 减少部署资源消耗。
- 降低运维复杂度。
- 避免引入额外的数据一致性问题。
- 方便备份和恢复。
- 满足初期异步任务吞吐需求。

异步任务表使用：

- `FOR UPDATE SKIP LOCKED`
- 租约机制。
- 任务状态机。
- 幂等键。
- 最大重试次数。
- 死信状态。

当任务吞吐量和并发规模达到 PostgreSQL 队列的实际瓶颈时，再评估引入 Redis Streams、RabbitMQ 或其他消息系统。

不得为了使用 Redis 而提前增加系统复杂度。

---

# 3. Docker 项目目录设计

## 3.1 推荐目录结构

```text
modelflow-ai/
├── backend/
│   ├── cmd/
│   │   ├── api/
│   │   └── worker/
│   ├── internal/
│   ├── migrations/
│   ├── configs/
│   ├── go.mod
│   └── go.sum
│
├── frontend/
│   ├── src/
│   ├── public/
│   ├── package.json
│   ├── package-lock.json
│   └── vite.config.ts
│
├── deploy/
│   ├── docker/
│   │   ├── api/
│   │   │   └── Dockerfile
│   │   ├── worker/
│   │   │   └── Dockerfile
│   │   └── nginx/
│   │       ├── Dockerfile
│   │       └── nginx.conf
│   │
│   ├── compose/
│   │   ├── compose.yaml
│   │   ├── compose.dev.yaml
│   │   ├── compose.prod.yaml
│   │   └── compose.ollama.yaml
│   │
│   ├── env/
│   │   ├── .env.example
│   │   └── .env.production.example
│   │
│   ├── scripts/
│   │   ├── install.sh
│   │   ├── install.ps1
│   │   ├── deploy.sh
│   │   ├── deploy.ps1
│   │   ├── backup.sh
│   │   ├── restore.sh
│   │   ├── health-check.sh
│   │   ├── health-check.ps1
│   │   └── generate-secrets.sh
│   │
│   └── README.md
│
├── docs/
├── Makefile
├── .dockerignore
├── .gitignore
└── README.md
```

## 3.2 目录职责

| 目录 | 职责 |
|---|---|
| backend | Go 后端源代码 |
| frontend | Vue 前端源代码 |
| deploy/docker | Dockerfile 和容器构建配置 |
| deploy/compose | Compose 服务编排文件 |
| deploy/env | 环境变量示例 |
| deploy/scripts | 部署、检查、备份和恢复脚本 |
| docs | 项目技术文档 |

## 3.3 配置文件管理原则

必须区分：

1. 源代码配置。
2. 构建时配置。
3. 容器运行时配置。
4. 部署环境配置。
5. 密钥配置。
6. 持久化数据。

禁止：

- 把生产环境 `.env` 提交到 Git。
- 把 Provider API Key 写入 Dockerfile。
- 把数据库密码写入镜像。
- 在前端构建产物中写入服务端 Secret。
- 将生产数据放在容器可写层。
- 通过 Dockerfile ARG 传递生产密钥。

---

# 4. Docker 镜像构建设计

## 4.1 镜像构建原则

所有正式服务采用多阶段构建。

要求：

- 构建环境与运行环境分离。
- 运行镜像尽量精简。
- 不在运行镜像中安装编译工具。
- 非必要服务使用非 root 用户运行。
- 固定基础镜像版本。
- 生产环境尽量使用镜像 Digest 固定版本。
- 构建过程不包含生产密钥。
- 镜像构建结果可复现。
- 镜像扫描纳入 CI 流程。

正式发布不得使用 `latest` 作为唯一版本标识。

推荐版本格式：

```text
modelflow-api:1.0.0
modelflow-worker:1.0.0
modelflow-web:1.0.0
```

建议同时标记 Git Commit：

```text
modelflow-api:1.0.0
modelflow-api:sha-a1b2c3d
```

## 4.2 后端 API Dockerfile

文件：

`deploy/docker/api/Dockerfile`

```dockerfile
# syntax=docker/dockerfile:1

ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY backend/go.mod backend/go.sum ./

RUN go mod download

COPY backend/ ./

RUN CGO_ENABLED=0 GOOS=linux \
    go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/modelflow-api \
    ./cmd/api

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /out/modelflow-api /app/modelflow-api

USER app

EXPOSE 8080

ENTRYPOINT ["/app/modelflow-api"]
```

说明：

- Go 版本和 Alpine 版本应在正式实施时核验并固定。
- 生产构建应尽量使用 Digest 固定基础镜像。
- `CGO_ENABLED=0` 仅适用于项目依赖允许静态构建的情况。
- 如果使用依赖 CGO 的组件，应调整构建镜像和运行环境。
- 证书必须包含在运行镜像中。
- 应用不允许依赖容器内临时文件保存业务数据。

## 4.3 Worker Dockerfile

文件：

`deploy/docker/worker/Dockerfile`

第一阶段可复用 API 构建镜像：

```dockerfile
# syntax=docker/dockerfile:1

ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY backend/go.mod backend/go.sum ./

RUN go mod download

COPY backend/ ./

RUN CGO_ENABLED=0 GOOS=linux \
    go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/modelflow-worker \
    ./cmd/worker

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /out/modelflow-worker /app/modelflow-worker

USER app

ENTRYPOINT ["/app/modelflow-worker"]
```

Worker 不得自行实现一套与 API 不同的配置加载、数据库访问和安全策略。

API 与 Worker 必须共享：

- 配置模块。
- 数据库连接模块。
- Secret Manager。
- 日志模块。
- 任务状态定义。
- 错误码体系。
- 租户上下文传递规范。

## 4.4 前端 Dockerfile

文件：

`deploy/docker/nginx/Dockerfile`

```dockerfile
# syntax=docker/dockerfile:1

FROM node:22-alpine AS builder

WORKDIR /src

COPY frontend/package*.json ./

RUN npm ci

COPY frontend/ ./

RUN npm run build

FROM nginx:1.28-alpine

COPY deploy/docker/nginx/nginx.conf \
     /etc/nginx/conf.d/default.conf

COPY --from=builder /src/dist \
     /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
```

正式环境应核验 Node、Nginx 和基础镜像版本，并固定具体版本或 Digest。

## 4.5 .dockerignore

项目根目录：

`.dockerignore`

```text
.git
.gitignore

.env
.env.*
!.env.example

node_modules
dist
coverage

backend/tmp
backend/logs

*.log
*.bak
*.dump

deploy/data
deploy/backups

.DS_Store
Thumbs.db
```

禁止把本地数据库数据、备份、真实密钥和运行日志复制进镜像。

---

# 5. Nginx 反向代理设计

## 5.1 职责

Nginx 负责：

- Vue 静态资源服务。
- HTTPS 入口代理。
- API 反向代理。
- SSE 流式响应转发。
- 请求体大小限制。
- 基础安全 Header。
- 静态资源缓存。

Nginx 不负责：

- 用户认证。
- RBAC 授权。
- 模型选择。
- Prompt 优化。
- API Key 校验。
- 预算核算。

这些职责由 Go 后端完成。

## 5.2 Nginx 配置

文件：

`deploy/docker/nginx/nginx.conf`

```nginx
upstream modelflow_api {
    server api:8080;
    keepalive 32;
}

server {
    listen 80;
    server_name _;

    root /usr/share/nginx/html;
    index index.html;

    server_tokens off;

    client_max_body_size 20m;

    add_header X-Content-Type-Options nosniff always;
    add_header Referrer-Policy strict-origin-when-cross-origin always;

    location / {
        try_files $uri $uri/ /index.html;
    }

    location /api/ {
        proxy_pass http://modelflow_api;

        proxy_http_version 1.1;

        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        proxy_connect_timeout 10s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }

    location /v1/ {
        proxy_pass http://modelflow_api;

        proxy_http_version 1.1;

        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        proxy_buffering off;
        proxy_cache off;

        proxy_connect_timeout 10s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }

    location /health {
        proxy_pass http://modelflow_api/health;
        access_log off;
    }
}
```

注意：

1. `proxy_pass` 的路径转发行为必须结合实际 API 路由进行集成测试。
2. SSE 路由必须关闭响应缓冲。
3. 不允许对 SSE 响应进行普通缓存。
4. 超时时间应与后端请求时限协调。
5. 正式生产环境必须启用 HTTPS。
6. 不应把未经验证的客户端 `X-Forwarded-For` 当作可信身份信息。
7. Nginx 应只信任明确配置的上游代理地址。

## 5.3 HTTPS 设计

正式部署建议使用：

- Nginx + Let's Encrypt。
- 外部负载均衡器 TLS 终止。
- 企业现有反向代理。
- 用户自有证书。

证书和私钥不得写入镜像。

推荐目录：

```text
deploy/
└── certs/
    ├── fullchain.pem
    └── privkey.pem
```

生产环境建议通过只读挂载提供证书：

```yaml
volumes:
  - ./certs:/etc/nginx/certs:ro
```

证书目录权限必须限制，私钥不可被普通用户读取。

---

# 6. Docker Compose 服务编排

## 6.1 主 Compose 文件

文件：

`deploy/compose/compose.yaml`

```yaml
name: modelflow

services:

  postgres:
    image: postgres:17-alpine
    container_name: modelflow-postgres
    restart: unless-stopped

    environment:
      POSTGRES_DB: ${POSTGRES_DB}
      POSTGRES_USER: ${POSTGRES_USER}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}

    volumes:
      - postgres_data:/var/lib/postgresql/data

    networks:
      - backend

    healthcheck:
      test:
        [
          "CMD-SHELL",
          "pg_isready -U ${POSTGRES_USER} -d ${POSTGRES_DB}"
        ]
      interval: 10s
      timeout: 5s
      retries: 10
      start_period: 20s

    stop_grace_period: 60s

    security_opt:
      - no-new-privileges:true

  api:
    image: ${MODELFLOW_API_IMAGE}
    container_name: modelflow-api
    restart: unless-stopped

    environment:
      APP_ENV: ${APP_ENV}
      HTTP_ADDR: ":8080"

      DATABASE_HOST: postgres
      DATABASE_PORT: "5432"
      DATABASE_NAME: ${POSTGRES_DB}
      DATABASE_USER: ${POSTGRES_USER}
      DATABASE_PASSWORD: ${POSTGRES_PASSWORD}
      DATABASE_SSLMODE: ${DATABASE_SSLMODE:-disable}

      LOG_LEVEL: ${LOG_LEVEL:-info}

    depends_on:
      postgres:
        condition: service_healthy

    networks:
      - frontend
      - backend
      - outbound

    expose:
      - "8080"

    healthcheck:
      test:
        [
          "CMD",
          "/app/modelflow-api",
          "healthcheck"
        ]
      interval: 15s
      timeout: 5s
      retries: 5
      start_period: 30s

    stop_grace_period: 60s

    security_opt:
      - no-new-privileges:true

  worker:
    image: ${MODELFLOW_WORKER_IMAGE}
    container_name: modelflow-worker
    restart: unless-stopped

    environment:
      APP_ENV: ${APP_ENV}

      DATABASE_HOST: postgres
      DATABASE_PORT: "5432"
      DATABASE_NAME: ${POSTGRES_DB}
      DATABASE_USER: ${POSTGRES_USER}
      DATABASE_PASSWORD: ${POSTGRES_PASSWORD}
      DATABASE_SSLMODE: ${DATABASE_SSLMODE:-disable}

      WORKER_CONCURRENCY: ${WORKER_CONCURRENCY:-4}
      WORKER_POLL_INTERVAL: ${WORKER_POLL_INTERVAL:-2s}

      LOG_LEVEL: ${LOG_LEVEL:-info}

    depends_on:
      postgres:
        condition: service_healthy

    networks:
      - backend
      - outbound

    healthcheck:
      test:
        [
          "CMD",
          "/app/modelflow-worker",
          "healthcheck"
        ]
      interval: 20s
      timeout: 5s
      retries: 5
      start_period: 30s

    stop_grace_period: 60s

    security_opt:
      - no-new-privileges:true

  nginx:
    image: ${MODELFLOW_WEB_IMAGE}
    container_name: modelflow-nginx
    restart: unless-stopped

    depends_on:
      api:
        condition: service_healthy

    ports:
      - "${HTTP_PORT:-8080}:80"

    networks:
      - frontend

    security_opt:
      - no-new-privileges:true

volumes:
  postgres_data:
    name: modelflow-postgres-data

networks:
  frontend:
    name: modelflow-frontend
    driver: bridge

  backend:
    name: modelflow-backend
    driver: bridge
    internal: true

  outbound:
    name: modelflow-outbound
    driver: bridge
```

### 6.1.1 健康检查实现要求

上面的 `healthcheck` 假定 Go 程序提供 `healthcheck` 子命令。

如果当前程序尚未实现该命令，必须在正式使用该 Compose 文件前完成实现，或者改用实际存在的 HTTP 检查方式。

禁止直接复制配置后忽略健康检查失败。

API 建议提供：

```text
GET /health/live
GET /health/ready
```

其中：

- `live`：进程是否正常运行。
- `ready`：服务是否具备接收请求的条件。
- 数据库连接、迁移状态等可纳入 readiness。
- 外部 Provider 不可用不应直接导致整个 API readiness 失败。

Worker 应提供自身健康状态检查，至少检查主循环、任务租约和数据库连接。

### 6.1.2 网络划分说明

`frontend`：

- Nginx。
- API。

`backend`：

- API。
- Worker。
- PostgreSQL。

`outbound`：

- API。
- Worker。

PostgreSQL 不应连接到外部出站网络。

需要访问 Provider 的服务应具备出站能力，但必须结合 SSRF 防护和网络策略限制目标地址。

Docker 网络隔离不是完整的出站安全边界。生产环境应结合宿主机防火墙、云安全组或出站代理限制访问范围。

## 6.2 Compose 开发环境

文件：

`deploy/compose/compose.dev.yaml`

开发环境可以额外增加：

- API 源代码挂载。
- 前端开发服务器。
- PostgreSQL 本机端口映射。
- 调试端口。
- 开发日志级别。

例如：

```yaml
services:

  postgres:
    ports:
      - "127.0.0.1:54329:5432"

  api:
    build:
      context: ../..
      dockerfile: deploy/docker/api/Dockerfile
    environment:
      APP_ENV: development
      LOG_LEVEL: debug

  worker:
    build:
      context: ../..
      dockerfile: deploy/docker/worker/Dockerfile
    environment:
      APP_ENV: development
      LOG_LEVEL: debug
```

开发环境数据库端口只绑定本机地址。

生产环境不得直接复用开发环境的端口映射配置。

## 6.3 Compose 生产环境覆盖配置

文件：

`deploy/compose/compose.prod.yaml`

```yaml
services:

  postgres:
    restart: always

    environment:
      POSTGRES_INITDB_ARGS: "--data-checksums"

    # 不配置公网 ports

  api:
    restart: always

    environment:
      APP_ENV: production
      LOG_LEVEL: info

  worker:
    restart: always

    environment:
      APP_ENV: production
      LOG_LEVEL: info

  nginx:
    restart: always

    ports:
      - "80:80"
      - "443:443"

    volumes:
      - ../certs:/etc/nginx/certs:ro
```

生产环境需要结合实际目录位置检查相对路径是否正确。

建议部署脚本在执行前使用：

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  config
```

验证最终配置。

## 6.4 Ollama 可选服务

文件：

`deploy/compose/compose.ollama.yaml`

```yaml
services:

  ollama:
    image: ollama/ollama:latest
    container_name: modelflow-ollama
    restart: unless-stopped

    volumes:
      - ollama_data:/root/.ollama

    networks:
      - backend
      - outbound

    expose:
      - "11434"

    security_opt:
      - no-new-privileges:true

volumes:
  ollama_data:
    name: modelflow-ollama-data
```

正式环境必须将 Ollama 镜像固定为已验证的具体版本或 Digest，不允许依赖 `latest`。

启用方式：

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.ollama.yaml \
  up -d
```

ModelFlow Provider 配置中的 Ollama 地址应使用：

```text
http://ollama:11434
```

不能在 API 容器中使用 `localhost:11434` 访问 Ollama 容器。

如果 Ollama 部署在宿主机，则应使用经过验证的宿主机访问地址，并在不同操作系统环境中单独验证网络连通性。

### GPU 支持

GPU 不是基础部署的强制要求。

启用 GPU 时：

- 必须安装兼容的宿主机 GPU 驱动。
- 必须安装与 Docker 运行环境兼容的 GPU Container Runtime。
- Compose 使用当前 Docker Compose 版本支持的 GPU 配置。
- GPU 不可用时，不能导致 API 和 PostgreSQL 无法启动。
- GPU 显存、模型并发、上下文长度必须纳入容量规划。

---

# 7. 环境变量设计

## 7.1 环境变量模板

文件：

`deploy/env/.env.example`

```dotenv
# Application
APP_ENV=production
LOG_LEVEL=info

# Image
MODELFLOW_API_IMAGE=modelflow-api:1.0.0
MODELFLOW_WORKER_IMAGE=modelflow-worker:1.0.0
MODELFLOW_WEB_IMAGE=modelflow-web:1.0.0

# HTTP
HTTP_PORT=8080

# PostgreSQL
POSTGRES_DB=modelflow
POSTGRES_USER=modelflow
POSTGRES_PASSWORD=CHANGE_ME_WITH_RANDOM_SECRET
DATABASE_SSLMODE=disable

# Worker
WORKER_CONCURRENCY=4
WORKER_POLL_INTERVAL=2s

# Timezone
TZ=UTC
```

该文件只作为模板，不得直接用于正式生产环境。

## 7.2 环境变量分类

| 类型 | 示例 | 管理要求 |
|---|---|---|
| 普通配置 | APP_ENV | 环境变量 |
| 服务地址 | DATABASE_HOST | Compose 内部服务名 |
| 数据库密码 | POSTGRES_PASSWORD | Secret 管理 |
| Provider Key | OPENAI_API_KEY | Secret Manager |
| JWT 密钥 | JWT_PRIVATE_KEY | Secret Manager |
| 加密主密钥 | MASTER_KEY | 独立密钥管理 |
| 并发参数 | WORKER_CONCURRENCY | 可配置 |
| 日志级别 | LOG_LEVEL | 可配置 |

## 7.3 Secret 管理原则

生产环境至少应实现：

1. 数据库密码不进入 Git。
2. Provider API Key 通过 ModelFlow Secret Manager 管理。
3. 加密主密钥独立管理。
4. JWT 签名密钥独立管理。
5. 密钥轮换具备可执行流程。
6. 密钥不能进入日志。
7. 密钥不能进入错误响应。
8. 前端不能获取 Provider Secret 明文。

Docker Compose Secrets 可以用于向容器提供文件形式的密钥，但其保护能力取决于具体部署方式、宿主机权限和密钥文件来源。

普通 Compose 环境下不能将其等同于完整的企业级 Secret Manager。

建议生产环境：

- 使用外部 Secret Manager。
- 或由部署系统安全注入密钥文件。
- 或使用受限权限的宿主机密钥目录。

示例：

```yaml
services:
  api:
    secrets:
      - database_password

secrets:
  database_password:
    file: ./secrets/database_password.txt
```

应用必须支持读取文件形式的 Secret，例如：

```text
DATABASE_PASSWORD_FILE=/run/secrets/database_password
```

避免同时从环境变量和文件读取两个冲突的密码来源。

---

# 8. 数据持久化设计

## 8.1 持久化原则

所有需要跨容器重建保留的数据必须使用 Docker Volume 或受控宿主机目录。

核心数据包括：

- PostgreSQL 数据。
- Ollama 模型文件。
- 备份文件。
- 必要的运行时证书。
- 必要的本地加密密钥材料。

禁止将 PostgreSQL 数据放在容器可写层。

## 8.2 数据目录规划

```text
/opt/modelflow/
├── app/
│   ├── compose.yaml
│   └── .env
│
├── data/
│   ├── postgres/
│   └── ollama/
│
├── backups/
│   ├── database/
│   └── config/
│
├── secrets/
│   ├── database_password.txt
│   └── master_key
│
└── certs/
    ├── fullchain.pem
    └── privkey.pem
```

推荐权限：

| 目录 | 权限建议 |
|---|---|
| app | 管理员可写 |
| data/postgres | 仅数据库运行用户可访问 |
| data/ollama | 仅 Ollama 运行用户可访问 |
| backups | 仅备份管理员可访问 |
| secrets | 严格限制访问 |
| certs | 私钥仅必要服务可读取 |

## 8.3 Volume 命名

```yaml
volumes:
  postgres_data:
    name: modelflow-postgres-data

  ollama_data:
    name: modelflow-ollama-data
```

升级容器时不得主动删除这些 Volume。

特别禁止在正式生产环境执行：

```bash
docker compose down -v
```

该命令可能删除数据库和模型持久化数据。

---

# 9. 数据库初始化与迁移

## 9.1 初始化流程

系统首次启动：

1. PostgreSQL 容器启动。
2. PostgreSQL 健康检查通过。
3. API 启动。
4. API 检查数据库版本。
5. 执行受控数据库迁移。
6. 初始化必要的系统数据。
7. 创建默认租户和基础角色。
8. API readiness 通过。
9. Nginx 开始转发请求。
10. Worker 开始领取异步任务。

## 9.2 迁移执行原则

数据库迁移遵循：

- 版本化迁移。
- 历史迁移文件不可修改。
- 迁移执行需要锁。
- 多实例启动不能并发修改数据库结构。
- Dirty 状态不能自动 force。
- 生产迁移前必须备份。
- 升级优先采用 Expand-Migrate-Contract。
- 破坏性迁移需要独立审批和恢复计划。

建议迁移工具使用 golang-migrate 或其他成熟工具，具体以项目既定实现为准。

## 9.3 迁移执行位置

建议生产部署中：

- 使用独立 migration 命令。
- API 与 Worker 不重复执行迁移。
- 部署脚本在启动新版本服务前执行迁移。
- 迁移完成后再启动新版本 API 和 Worker。

推荐发布顺序：

```text
备份数据库
    |
检查迁移状态
    |
执行数据库迁移
    |
启动新 API
    |
健康检查
    |
启动新 Worker
    |
启动或更新 Nginx
    |
业务验收
```

对于需要新旧应用兼容的迁移，必须先发布兼容版本，再进行结构收缩。

---

# 10. 容器启动顺序和依赖管理

## 10.1 启动依赖

| 服务 | 依赖 |
|---|---|
| PostgreSQL | 无 |
| API | PostgreSQL |
| Worker | PostgreSQL |
| Nginx | API |
| Ollama | 无 |

`depends_on` 只负责容器启动顺序和指定条件，不代表应用永远不会遇到数据库连接中断。

Go 应用必须具备：

- 数据库连接重试。
- 连接池健康检查。
- 瞬时故障恢复。
- 请求超时。
- 优雅关闭。
- 连接池重新建立能力。

## 10.2 容器重启策略

生产环境推荐：

```yaml
restart: unless-stopped
```

PostgreSQL、API、Worker、Nginx 均应配置合理的重启策略。

注意：

- 重启策略不是故障恢复的全部方案。
- 无限快速重启可能掩盖配置错误。
- 必须通过日志和健康状态识别启动失败。
- 对永久性配置错误应快速失败并告警。

## 10.3 优雅关闭

Go API 和 Worker 必须处理：

- SIGTERM。
- SIGINT。

API 关闭流程：

1. 停止接受新请求。
2. 等待正在处理的请求。
3. 通知上游调用取消。
4. 完成必要的账本写入。
5. 释放数据库连接。
6. 关闭日志和监控组件。

Worker 关闭流程：

1. 停止领取新任务。
2. 正在执行的任务进入可控结束流程。
3. 完成已成功执行的状态提交。
4. 对未完成任务释放或等待租约过期。
5. 关闭数据库连接。

必须考虑：

- Provider 调用可能耗时较长。
- SSE 连接可能长期存在。
- Worker 任务可能执行到一半。
- Budget 预留需要提交或释放。
- Usage Ledger 必须保持幂等。
- 进程被强制终止时，租约机制能够恢复任务。

Compose 中配置 `stop_grace_period`，并让应用关闭时间与其协调。

---

# 11. 网络与端口设计

## 11.1 默认端口

| 服务 | 容器端口 | 宿主机端口 | 默认公网暴露 |
|---|---:|---:|---|
| Nginx | 80 | 8080 | 可配置 |
| Nginx HTTPS | 443 | 443 | 可配置 |
| API | 8080 | 无 | 否 |
| PostgreSQL | 5432 | 无 | 否 |
| Worker | 无 | 无 | 否 |
| Ollama | 11434 | 无 | 否 |

API、PostgreSQL 和 Ollama 默认不直接映射到公网。

## 11.2 API 直连调试

开发环境可以绑定：

```yaml
ports:
  - "127.0.0.1:18080:8080"
```

生产环境不应因为调试方便而将 API 直接暴露在公网。

## 11.3 Provider 出站访问

ModelFlow AI 需要访问：

- OpenAI。
- DeepSeek。
- OpenAI Compatible 服务。
- Ollama。
- 用户配置的其他 Provider。

Provider URL 是不可信输入，必须防护：

- SSRF。
- DNS Rebinding。
- 内网地址访问。
- 云元数据地址访问。
- 危险重定向。
- 非预期协议。
- TLS 证书校验绕过。

Docker 网络隔离不能代替应用层 SSRF 防护。

生产部署可进一步配置：

- 宿主机出站防火墙。
- 云安全组。
- 受控 HTTP 出站代理。
- DNS 访问策略。
- 禁止访问云元数据地址。

---

# 12. 资源限制与容量配置

## 12.1 初始资源建议

以下为初始部署参考值，不是压测后的性能承诺。

| 部署规模 | CPU | 内存 | 磁盘 |
|---|---:|---:|---:|
| 最小体验环境 | 2 核 | 4 GB | 30 GB |
| 轻量生产环境 | 4 核 | 8 GB | 100 GB |
| 中型单机环境 | 8 核 | 16 GB | 200 GB |
| 本地模型环境 | 8 核以上 | 32 GB 以上 | 按模型需求 |

本地模型实际资源需求取决于：

- 模型参数量。
- 量化方式。
- 上下文长度。
- 并发请求数量。
- GPU 显存。
- CPU 推理能力。
- 模型加载方式。

## 12.2 Compose 资源配置

可根据实际环境增加资源限制：

```yaml
services:
  api:
    cpus: 2.0
    mem_limit: 2g

  worker:
    cpus: 1.0
    mem_limit: 1g

  postgres:
    cpus: 2.0
    mem_limit: 3g
```

注意：

- 不同 Docker Compose 和容器运行环境对资源限制的支持可能存在差异。
- 必须在目标 Linux 或 Windows 环境实测。
- 资源上限不能代替容量规划。
- PostgreSQL 内存参数必须结合容器内存限制调整。

## 12.3 Worker 并发

初始配置：

```dotenv
WORKER_CONCURRENCY=4
```

Worker 并发应结合以下因素调整：

- CPU。
- 数据库连接池。
- Provider 限流。
- 单个任务平均执行时间。
- 最大任务租约。
- 外部 API 并发限制。
- 总预算。

不能单纯通过增加 Worker 数量提升吞吐量。

---

# 13. 日志、监控与健康检查

## 13.1 日志输出

所有服务统一输出结构化 JSON 日志到标准输出。

建议字段：

```json
{
  "timestamp": "2026-11-17T08:00:00Z",
  "level": "info",
  "service": "modelflow-api",
  "request_id": "req_xxx",
  "tenant_id": "tenant_xxx",
  "event": "request_completed",
  "duration_ms": 1250,
  "status": "success"
}
```

禁止记录：

- Provider API Key。
- 数据库密码。
- JWT。
- Refresh Token。
- 用户完整敏感信息。
- 未经授权的原始 Prompt。
- Secret 明文。

日志应使用统一脱敏模块。

## 13.2 Docker 日志限制

建议配置日志轮转：

```yaml
logging:
  driver: json-file
  options:
    max-size: "20m"
    max-file: "5"
```

所有服务应根据日志量设置合理的轮转上限。

Docker 日志文件不能作为唯一审计存储。

安全审计记录应由应用写入独立的持久化审计体系。

## 13.3 健康检查接口

API：

```text
GET /health/live
GET /health/ready
```

Worker：

```text
GET /health/live
GET /health/ready
```

建议 readiness 检查：

- 数据库连接可用。
- 数据库 Schema 版本兼容。
- 配置加载成功。
- 关键模块初始化完成。

不建议把所有外部 Provider 都设为 API readiness 的强制依赖，否则单个云服务故障可能导致整个 API 被判定不可用。

## 13.4 监控指标

至少提供：

| 指标 | 说明 |
|---|---|
| process_uptime | 进程运行时间 |
| http_requests_total | HTTP 请求数 |
| http_request_duration | HTTP 请求耗时 |
| active_requests | 活跃请求数 |
| db_pool_open_connections | 数据库连接数 |
| db_pool_wait_count | 连接池等待次数 |
| worker_active_jobs | 正在执行的任务 |
| worker_queue_depth | 队列积压数量 |
| worker_job_failed_total | 任务失败次数 |
| provider_request_total | Provider 请求数量 |
| provider_error_total | Provider 错误数 |
| budget_reserved_amount | 预算预留金额 |
| usage_unknown_cost_total | 未知费用记录数量 |

Prometheus 暴露的指标不能包含用户 Prompt、Secret 或高基数敏感字段。

---

# 14. Linux 生产部署实施

## 14.1 部署前检查

目标环境建议：

- Linux 服务器。
- Docker Engine。
- Docker Compose Plugin。
- 可用磁盘。
- 可访问的镜像仓库。
- 可用 HTTPS 证书。
- 独立备份空间。

检查命令：

```bash
docker version
docker compose version
docker info
df -h
free -h
```

检查 Docker 服务：

```bash
systemctl status docker
```

如果 Docker 服务未启动：

```bash
sudo systemctl enable --now docker
```

## 14.2 创建部署目录

```bash
sudo mkdir -p /opt/modelflow/app
sudo mkdir -p /opt/modelflow/data
sudo mkdir -p /opt/modelflow/backups
sudo mkdir -p /opt/modelflow/secrets
sudo mkdir -p /opt/modelflow/certs

sudo chmod 700 /opt/modelflow/secrets
sudo chmod 700 /opt/modelflow/backups
```

根据实际运行用户设置目录所有权。

## 14.3 准备配置

```bash
cd /opt/modelflow/app

cp .env.example .env

chmod 600 .env
```

修改：

- 数据库密码。
- 镜像版本。
- HTTP 端口。
- Worker 并发。
- 日志级别。
- Secret 文件路径。

正式生产环境必须使用强随机密码。

## 14.4 拉取镜像

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  pull
```

如果使用私有镜像仓库，先执行：

```bash
docker login
```

不得将仓库密码写入部署脚本。

## 14.5 配置验证

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  config
```

确认：

- 环境变量已正确解析。
- 镜像版本正确。
- 数据卷正确。
- 端口映射正确。
- Secret 挂载正确。
- 不存在意外公网数据库端口。
- 不存在敏感信息泄漏。

## 14.6 启动数据库

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  up -d postgres
```

检查：

```bash
docker compose ps
docker compose logs --tail=100 postgres
```

确认 PostgreSQL 健康检查通过。

## 14.7 执行数据库迁移

使用项目提供的 migration 命令执行迁移。

示例：

```bash
docker compose run --rm api migrate up
```

以上命令要求 API 镜像实际提供 `migrate up` 子命令；如果项目采用独立 migration 镜像或脚本，应使用对应实现。

不得假定未实现的命令已经存在。

迁移完成后检查数据库版本。

## 14.8 启动应用

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  up -d api worker nginx
```

检查：

```bash
docker compose ps
docker compose logs --tail=100 api
docker compose logs --tail=100 worker
docker compose logs --tail=100 nginx
```

## 14.9 验收

```bash
curl -f http://127.0.0.1:8080/health/live
curl -f http://127.0.0.1:8080/health/ready
```

根据实际端口调整访问地址。

通过浏览器访问管理后台，完成：

1. 首次初始化。
2. 管理员登录。
3. Provider 配置。
4. 模型注册。
5. 模型连接测试。
6. 一次真实模型调用。
7. Usage 账单检查。
8. Budget 检查。
9. Prompt 优化功能检查。
10. 日志和审计检查。

---

# 15. Windows Docker Desktop 部署

## 15.1 目标环境

支持：

- Windows 10/11。
- Docker Desktop。
- WSL2 后端。
- Docker Compose V2。

Windows 生产部署优先考虑 Linux 服务器。

Windows Docker Desktop 主要用于：

- 本地开发。
- 功能演示。
- 小规模测试。
- 用户本机部署。

## 15.2 部署目录

建议：

```text
D:\ModelFlow\
├── app\
├── data\
├── backups\
├── secrets\
└── certs\
```

不要将数据库数据放在临时目录。

对于高频数据库 IO，优先使用 Docker Named Volume，避免不必要的 Windows 文件系统挂载开销。

## 15.3 启动命令

PowerShell：

```powershell
cd D:\ModelFlow\app

docker version
docker compose version

docker compose `
  -f deploy/compose/compose.yaml `
  up -d
```

## 15.4 查看状态

```powershell
docker compose ps

docker compose logs --tail=100 api

docker compose logs --tail=100 postgres

docker compose logs --tail=100 worker
```

## 15.5 Windows 注意事项

1. 使用 Docker Desktop 管理容器。
2. 确认 WSL2 可用。
3. 确认 Docker Desktop 已分配足够内存。
4. 确认磁盘空间充足。
5. 检查目录挂载权限。
6. 注意 PowerShell 与 Bash 环境变量语法差异。
7. 不将 Linux Shell 脚本直接当作 PowerShell 脚本执行。
8. 不使用 Windows 路径覆盖容器内部 Linux 路径。
9. 不假设宿主机 `localhost` 与容器 `localhost` 相同。
10. GPU 推理需要额外验证驱动、Docker Desktop 和 Ollama 兼容性。

---

# 16. 部署脚本设计

## 16.1 deploy.sh

文件：

`deploy/scripts/deploy.sh`

```bash
#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"

cd "$ROOT_DIR"

COMPOSE_FILES=(
  -f deploy/compose/compose.yaml
  -f deploy/compose/compose.prod.yaml
)

echo "== Validate Compose =="

docker compose "${COMPOSE_FILES[@]}" config >/dev/null

echo "== Pull Images =="

docker compose "${COMPOSE_FILES[@]}" pull

echo "== Start PostgreSQL =="

docker compose "${COMPOSE_FILES[@]}" up -d postgres

echo "== Wait PostgreSQL =="

for i in $(seq 1 60); do
  if docker compose "${COMPOSE_FILES[@]}" exec -T postgres \
    pg_isready >/dev/null 2>&1; then
    break
  fi

  sleep 2
done

echo "== Run Migration =="

docker compose "${COMPOSE_FILES[@]}" run --rm api migrate up

echo "== Start Application =="

docker compose "${COMPOSE_FILES[@]}" up -d api worker nginx

echo "== Status =="

docker compose "${COMPOSE_FILES[@]}" ps

echo "Deployment completed."
```

注意：

- 脚本中的迁移命令必须与实际 Go CLI 实现一致。
- 等待数据库超时后必须退出，不能继续部署。
- 正式版本应在迁移前执行备份和版本兼容检查。
- 应增加部署锁，防止多人同时执行发布。

## 16.2 deploy.ps1

文件：

`deploy/scripts/deploy.ps1`

```powershell
$ErrorActionPreference = "Stop"

$Root = Resolve-Path "$PSScriptRoot\..\.."

Set-Location $Root

$ComposeFiles = @(
    "-f",
    "deploy/compose/compose.yaml",
    "-f",
    "deploy/compose/compose.prod.yaml"
)

Write-Host "== Validate Compose =="

docker compose @ComposeFiles config

if ($LASTEXITCODE -ne 0) {
    throw "Compose validation failed"
}

Write-Host "== Pull Images =="

docker compose @ComposeFiles pull

if ($LASTEXITCODE -ne 0) {
    throw "Image pull failed"
}

Write-Host "== Start PostgreSQL =="

docker compose @ComposeFiles up -d postgres

if ($LASTEXITCODE -ne 0) {
    throw "PostgreSQL startup failed"
}

Write-Host "== Run Migration =="

docker compose @ComposeFiles run --rm api migrate up

if ($LASTEXITCODE -ne 0) {
    throw "Database migration failed"
}

Write-Host "== Start Application =="

docker compose @ComposeFiles up -d api worker nginx

if ($LASTEXITCODE -ne 0) {
    throw "Application startup failed"
}

docker compose @ComposeFiles ps
```

生产使用前应增加数据库健康检查等待、备份、部署锁和验收逻辑。

---

# 17. 数据库备份与恢复

## 17.1 备份原则

数据库备份必须独立于容器生命周期。

禁止：

- 只依赖 Docker Volume。
- 只备份容器。
- 只备份 Compose 文件。
- 只备份数据库而不备份必要加密密钥。
- 将备份保存在唯一的数据库磁盘上。

需要备份：

1. PostgreSQL 数据。
2. 必要的系统配置。
3. 加密密钥恢复材料。
4. 部署版本和镜像信息。
5. 必要的证书及其恢复配置。
6. 需要持久化的业务文件。

Provider Secret 的密文如果没有对应密钥材料，恢复后可能无法解密，因此密钥恢复方案必须单独验证。

## 17.2 PostgreSQL 逻辑备份

示例：

```bash
mkdir -p /opt/modelflow/backups/database

docker compose exec -T postgres \
  pg_dump \
  -U modelflow \
  -d modelflow \
  -Fc \
  > /opt/modelflow/backups/database/modelflow-$(date +%Y%m%d-%H%M%S).dump
```

生产环境建议：

- 备份完成后验证文件。
- 记录备份时间和数据库版本。
- 将备份复制到独立存储。
- 对敏感备份加密。
- 定期恢复演练。

## 17.3 数据恢复

恢复前：

1. 停止 API。
2. 停止 Worker。
3. 确认数据库备份文件。
4. 确认目标数据库版本。
5. 确认加密密钥可用。
6. 记录当前数据库状态。

示例：

```bash
docker compose stop api worker

cat modelflow-backup.dump | \
  docker compose exec -T postgres \
  pg_restore \
  -U modelflow \
  -d modelflow \
  --clean \
  --if-exists
```

该命令只是逻辑恢复示例，生产恢复必须结合目标数据库是否为空、是否需要恢复角色、权限、扩展和迁移状态进行调整。

不得未经评估直接对正在运行的生产数据库执行 `--clean`。

恢复后：

- 验证数据库 Schema。
- 验证租户数据。
- 验证用户和权限。
- 验证 Provider 配置。
- 验证加密 Secret 解密。
- 验证 Usage Ledger。
- 验证 Budget 余额和交易。
- 验证审计记录。
- 验证 API 和 Worker。

---

# 18. 版本升级与回滚

## 18.1 版本策略

版本采用：

```text
MAJOR.MINOR.PATCH
```

示例：

```text
1.0.0
1.0.1
1.1.0
2.0.0
```

镜像必须能够关联：

- 产品版本。
- Git Commit。
- 构建时间。
- 构建流水线。
- SBOM。
- 镜像摘要。

## 18.2 升级流程

```text
确认升级版本
      |
检查兼容性
      |
备份数据库和密钥恢复材料
      |
拉取新镜像
      |
执行兼容性检查
      |
执行数据库迁移
      |
更新 API
      |
检查 API 健康状态
      |
更新 Worker
      |
检查任务处理状态
      |
更新 Nginx
      |
执行业务验收
      |
发布完成
```

## 18.3 回滚原则

容器镜像回滚不代表数据库可以自动回滚。

必须区分：

- 应用回滚。
- 数据库结构回滚。
- 数据恢复。
- 配置回滚。
- Secret 恢复。

优先使用向后兼容的数据库迁移，使旧版应用在一定时间内仍可运行。

生产环境禁止未经验证直接执行数据库 Down Migration。

如果迁移包含不可逆数据变更，应提前准备备份恢复方案。

## 18.4 升级前检查清单

- [ ] 当前版本记录完整。
- [ ] 目标版本确认。
- [ ] 镜像来源可信。
- [ ] 镜像签名或摘要已验证。
- [ ] 数据库备份成功。
- [ ] Secret 恢复材料可用。
- [ ] 数据库迁移已评估。
- [ ] 迁移兼容性测试完成。
- [ ] 维护窗口已确定。
- [ ] 回滚方案已验证。
- [ ] 监控和日志可用。

---

# 19. 安全部署基线

## 19.1 容器安全

要求：

- 非 root 运行。
- `no-new-privileges`。
- 不挂载 Docker Socket。
- 不使用 `privileged: true`。
- 不使用不必要的 Linux Capabilities。
- 限制容器资源。
- 固定镜像版本。
- 定期扫描镜像漏洞。
- 不在镜像中放置密钥。
- 不使用不可信镜像。

## 19.2 PostgreSQL 安全

- 不直接暴露公网端口。
- 使用独立数据库账号。
- 业务账号不使用超级用户权限。
- 定期备份。
- 使用强密码。
- 根据部署环境配置 TLS。
- 控制连接数。
- 记录必要的数据库审计信息。
- 使用应用层与 RLS 双层租户隔离。

## 19.3 Nginx 安全

- 生产启用 HTTPS。
- 隐藏版本信息。
- 限制请求体大小。
- 设置合理超时。
- 配置安全 Header。
- SSE 禁用缓冲。
- 不允许任意目录浏览。
- 不将管理接口绕过后端认证。

## 19.4 Provider 网络安全

- Provider URL 必须校验。
- 禁止访问不允许的内网目标。
- 禁止访问云元数据地址。
- 禁止不安全重定向。
- 验证 TLS 证书。
- 限制请求超时。
- 限制响应大小。
- 对外部错误信息脱敏。
- 不允许 Provider 响应内容覆盖系统安全策略。

## 19.5 密钥恢复

生产环境必须有密钥备份和恢复演练。

重点：

- 数据库密码。
- Provider Secret 加密主密钥。
- JWT 签名密钥。
- 其他必要的加密密钥。

密钥备份必须与数据库备份分开管理。

---

# 20. Docker Compose 运维命令

## 20.1 查看容器

```bash
docker compose ps
```

## 20.2 查看日志

```bash
docker compose logs -f api
docker compose logs -f worker
docker compose logs -f postgres
docker compose logs -f nginx
```

## 20.3 重启单个服务

```bash
docker compose restart api
```

## 20.4 重建 API

```bash
docker compose up -d --no-deps api
```

## 20.5 查看资源

```bash
docker stats
```

## 20.6 查看磁盘

```bash
docker system df
```

## 20.7 清理无用镜像

```bash
docker image prune
```

生产环境不要使用不加区分的自动清理操作。

尤其不能误删仍用于回滚的历史镜像。

## 20.8 停止服务

```bash
docker compose stop
```

## 20.9 停止并删除容器

```bash
docker compose down
```

该命令默认保留命名 Volume，但执行前仍应核对 Compose 配置和数据卷名称。

---

# 21. 故障处理设计

## 21.1 PostgreSQL 无法启动

排查：

1. 查看容器日志。
2. 检查磁盘空间。
3. 检查 Volume 权限。
4. 检查数据库版本兼容性。
5. 检查数据库文件是否损坏。
6. 检查内存限制。
7. 检查配置参数。

禁止在没有备份的情况下删除数据库目录尝试解决问题。

## 21.2 API 无法启动

排查：

- 环境变量。
- 数据库连通性。
- Schema 版本。
- Secret 可用性。
- 端口配置。
- 镜像版本。
- 启动日志。
- 资源限制。

## 21.3 Worker 不执行任务

排查：

- Worker 是否健康。
- 数据库连接池。
- 队列积压。
- 任务状态。
- 租约是否过期。
- 并发配置。
- 重试次数。
- 死信任务。
- Tenant Context 是否正确传递。

## 21.4 Provider 调用失败

排查：

- DNS。
- 网络出站。
- TLS。
- Provider URL。
- API Key。
- 模型名称。
- Provider 限流。
- Provider 熔断状态。
- 请求超时。

Provider 故障不得直接导致数据库、管理后台和其他 Provider 全部不可用。

## 21.5 Docker 宿主机磁盘满

应立即检查：

- PostgreSQL 数据目录。
- Docker 容器日志。
- Docker 镜像。
- Ollama 模型文件。
- 备份目录。
- 临时文件。

禁止直接删除 PostgreSQL 数据目录和正在使用的数据库文件。

应先清理可安全清理的日志、过期镜像和过期备份，并确认保留策略。

---

# 22. 部署自动化验收

## 22.1 部署验收矩阵

| 编号 | 验收项目 | 通过标准 |
|---|---|---|
| DEP-001 | Docker 环境 | Docker 和 Compose 正常 |
| DEP-002 | 镜像构建 | API、Worker、Web 构建成功 |
| DEP-003 | PostgreSQL | 容器健康且数据持久化 |
| DEP-004 | API | 能正常启动并通过健康检查 |
| DEP-005 | Worker | 能领取和处理任务 |
| DEP-006 | Nginx | 页面正常访问 |
| DEP-007 | API 代理 | `/api` 正常转发 |
| DEP-008 | OpenAI 兼容接口 | `/v1` 正常访问 |
| DEP-009 | SSE | 流式响应正常且无缓冲问题 |
| DEP-010 | Ollama | 可选服务正常连接 |
| DEP-011 | Secret | 不在日志和镜像中泄漏 |
| DEP-012 | 数据持久化 | 重建容器后数据保留 |
| DEP-013 | 数据库迁移 | 能按版本执行迁移 |
| DEP-014 | 备份恢复 | 能完成恢复演练 |
| DEP-015 | 优雅关闭 | API 和 Worker 可正常退出 |
| DEP-016 | 重启恢复 | 服务异常退出后可恢复 |
| DEP-017 | 网络隔离 | PostgreSQL 不暴露公网 |
| DEP-018 | Windows | Docker Desktop 部署通过 |
| DEP-019 | Linux | Linux Docker 部署通过 |
| DEP-020 | 升级回滚 | 应用升级和回滚流程通过 |
| DEP-021 | 资源限制 | CPU 和内存配置有效 |
| DEP-022 | 安全扫描 | 无未处置的阻断级漏洞 |

## 22.2 自动化检查脚本

建议：

`deploy/scripts/health-check.sh`

```bash
#!/usr/bin/env bash

set -euo pipefail

echo "== Container Status =="

docker compose ps

echo "== API Liveness =="

curl -fsS http://127.0.0.1:8080/health/live

echo

echo "== API Readiness =="

curl -fsS http://127.0.0.1:8080/health/ready

echo

echo "== Database =="

docker compose exec -T postgres pg_isready

echo

echo "Health check completed."
```

健康检查脚本应根据实际部署端口和 API 接口调整。

---

# 23. 部署配置与数据库结构的关系

部署模块不应直接承担业务数据管理职责，但必须确保数据库运行条件满足业务模块要求。

主要依赖：

| 业务模块 | 部署要求 |
|---|---|
| Gateway | API 网络入口、请求超时、SSE |
| Auth | JWT Secret、数据库 |
| RBAC | PostgreSQL 租户隔离 |
| Provider | 外部出站网络、Secret Manager |
| Prompt Engine | 数据库、模型调用网络 |
| Router | Provider 健康状态、模型配置 |
| Quality | 可选 Judge Provider |
| Cost | Usage Ledger 持久化 |
| Budget | PostgreSQL 事务和并发控制 |
| Worker | 数据库持久队列 |
| Logging | 容器日志与审计存储 |
| Config | 环境变量和 Secret |

特别要求：

- Budget 和 Usage Ledger 依赖数据库事务一致性。
- Worker 任务状态必须持久化。
- API 与 Worker 必须共享相同的数据库 Schema 版本。
- Provider Secret 不能通过前端环境变量注入。
- 业务模块不能依赖容器重启来恢复事务状态。

---

# 24. AI 编程工具实施任务拆分

## 24.1 阶段划分

### Phase 1：Docker 基础设施

任务：

- DEP-DEV-001：建立 deploy 目录。
- DEP-DEV-002：编写 API Dockerfile。
- DEP-DEV-003：编写 Worker Dockerfile。
- DEP-DEV-004：编写 Web Dockerfile。
- DEP-DEV-005：编写 `.dockerignore`。
- DEP-DEV-006：构建三类镜像。

验收：

- 三类镜像构建成功。
- 镜像不包含生产 Secret。
- 容器以非 root 用户运行（必要的基础设施容器按镜像要求另行评估）。
- 镜像启动正常。

### Phase 2：Compose 服务编排

任务：

- DEP-DEV-007：编写主 Compose。
- DEP-DEV-008：配置 PostgreSQL。
- DEP-DEV-009：配置 API。
- DEP-DEV-010：配置 Worker。
- DEP-DEV-011：配置 Nginx。
- DEP-DEV-012：配置 Volume。
- DEP-DEV-013：配置 Network。
- DEP-DEV-014：配置 Healthcheck。
- DEP-DEV-015：配置开发和生产覆盖文件。

验收：

- 所有服务能正常启动。
- 数据库端口不暴露公网。
- API 和 Worker 可以连接数据库。
- Nginx 可以访问 API。
- 容器重建后数据不丢失。

### Phase 3：部署配置和 Secret

任务：

- DEP-DEV-016：环境变量统一管理。
- DEP-DEV-017：Secret 文件读取支持。
- DEP-DEV-018：生产配置模板。
- DEP-DEV-019：配置校验。
- DEP-DEV-020：Secret 泄漏检查。

验收：

- 环境配置与代码解耦。
- 密钥不进入 Git。
- 密钥不出现在日志。
- 不同环境可使用不同配置。

### Phase 4：数据库部署和迁移

任务：

- DEP-DEV-021：PostgreSQL 健康检查。
- DEP-DEV-022：迁移命令。
- DEP-DEV-023：迁移锁。
- DEP-DEV-024：初始化数据。
- DEP-DEV-025：迁移失败处理。

验收：

- 首次启动可初始化。
- 多实例不会并发执行冲突迁移。
- 迁移失败不会启动不兼容的应用。
- Dirty 状态不会被自动忽略。

### Phase 5：部署脚本

任务：

- DEP-DEV-026：Linux 安装脚本。
- DEP-DEV-027：Linux 部署脚本。
- DEP-DEV-028：Windows PowerShell 脚本。
- DEP-DEV-029：健康检查脚本。
- DEP-DEV-030：部署锁。
- DEP-DEV-031：部署结果报告。

验收：

- Linux 可以一键部署。
- Windows 可以完成部署。
- 部署失败能返回非零状态。
- 脚本不会静默忽略错误。

### Phase 6：备份和恢复

任务：

- DEP-DEV-032：数据库备份脚本。
- DEP-DEV-033：备份完整性检查。
- DEP-DEV-034：数据库恢复脚本。
- DEP-DEV-035：密钥恢复演练。
- DEP-DEV-036：备份保留策略。

验收：

- 能完成数据库备份。
- 能完成独立环境恢复。
- 能验证加密数据恢复。
- 恢复过程不覆盖错误目标。

### Phase 7：升级与安全验收

任务：

- DEP-DEV-037：镜像版本管理。
- DEP-DEV-038：升级脚本。
- DEP-DEV-039：应用回滚脚本。
- DEP-DEV-040：镜像安全扫描。
- DEP-DEV-041：容器安全检查。
- DEP-DEV-042：Linux/Windows 部署验收。

验收：

- 升级流程可重复执行。
- 回滚不破坏数据库。
- 历史镜像可以恢复。
- 安全检查有明确报告。

---

# 25. AI 编程工具执行提示词

以下提示词可以直接交给 AI 编程工具。

```text
你现在负责实施 ModelFlow AI 的 Docker Compose 部署模块。

项目技术栈：
- Go 后端
- Vue 3 + TypeScript 前端
- PostgreSQL
- Docker Compose
- Nginx
- 可选 Ollama

请严格依据：
MF-12-001-Docker Compose 部署架构、服务编排与生产部署详细设计说明书-V1.0.md

执行要求：

1. 先检查当前项目真实目录和已有 Docker 配置。
2. 不要假设目录、命令或接口已经存在。
3. 优先复用已有实现，避免重复创建。
4. 不得修改无关业务代码。
5. 不得将任何真实密钥写入 Dockerfile、Compose、Git 或镜像。
6. 不得把 PostgreSQL 数据存储在容器可写层。
7. 不得在生产配置中公开 PostgreSQL 端口。
8. API、Worker 必须支持优雅关闭。
9. API、Worker 必须具备正确的健康检查。
10. SSE 必须关闭 Nginx 响应缓冲。
11. Provider 出站访问必须保留 SSRF 安全策略。
12. 数据库迁移必须独立、可检查、可追踪。
13. 禁止自动 force Dirty Migration。
14. 禁止在生产脚本中执行 docker compose down -v。
15. 必须支持 Linux Docker 和 Windows Docker Desktop。
16. 必须提供部署、健康检查、备份和恢复脚本。
17. 必须为部署配置编写自动化测试或静态验证。
18. 所有脚本失败时必须返回非零退出码。
19. 所有镜像版本必须可追溯。
20. 不得把示例配置未经验证直接作为生产配置。

实施步骤：

第一步：
检查项目现有目录、Go 启动入口、Worker 启动入口、前端构建命令、数据库迁移命令和健康检查接口。

第二步：
输出当前项目与部署设计的差异清单。

第三步：
建立 Dockerfile、Compose、Nginx 和环境配置。

第四步：
实现必要的健康检查、Secret 文件读取和优雅关闭能力。

第五步：
完成 PostgreSQL 持久化、迁移和启动依赖。

第六步：
完成 Linux 和 Windows 部署脚本。

第七步：
完成备份恢复、升级和回滚脚本。

第八步：
执行完整构建、启动、健康检查、数据持久化和部署验收。

每个阶段完成后必须输出：

- 修改文件清单。
- 核心实现说明。
- 执行命令。
- 测试结果。
- 未完成事项。
- 已知风险。
- 下一阶段任务。

不要只输出设计说明，必须实际创建和修改项目文件，并尽可能执行真实 Docker 构建与测试。

如果当前环境没有 Docker，必须明确说明无法执行的验证项，不得伪造测试通过结果。
```

---

# 26. 最终交付物清单

完成本文档后，项目至少应具备以下文件：

```text
deploy/
├── docker/
│   ├── api/
│   │   └── Dockerfile
│   ├── worker/
│   │   └── Dockerfile
│   └── nginx/
│       ├── Dockerfile
│       └── nginx.conf
│
├── compose/
│   ├── compose.yaml
│   ├── compose.dev.yaml
│   ├── compose.prod.yaml
│   └── compose.ollama.yaml
│
├── env/
│   ├── .env.example
│   └── .env.production.example
│
├── scripts/
│   ├── install.sh
│   ├── install.ps1
│   ├── deploy.sh
│   ├── deploy.ps1
│   ├── backup.sh
│   ├── restore.sh
│   ├── health-check.sh
│   ├── health-check.ps1
│   └── generate-secrets.sh
│
└── README.md
```

此外还应具备：

- API Docker 镜像。
- Worker Docker 镜像。
- Web Docker 镜像。
- PostgreSQL 持久化 Volume。
- 可选 Ollama Volume。
- Linux 部署验收报告。
- Windows 部署验收报告。
- 备份恢复演练报告。
- 镜像安全扫描报告。
- 部署版本记录。

---

# 27. 最终验收标准

只有同时满足以下条件，才能认为 Docker Compose 部署模块完成：

1. Linux Docker 环境能够完成全新安装。
2. Windows Docker Desktop 能够完成全新安装。
3. API、Worker、Nginx、PostgreSQL 可以正常协作。
4. PostgreSQL 数据不会因为容器重建而丢失。
5. API 和 Worker 能正确处理数据库短暂中断。
6. API 和 Worker 支持优雅关闭。
7. SSE 流式响应能够正常工作。
8. Provider Secret 不出现在镜像、日志和前端。
9. PostgreSQL 默认不暴露公网。
10. Ollama 能作为可选服务启用。
11. 数据库迁移具有版本管理和失败保护。
12. 数据库备份和恢复经过真实演练。
13. 应用升级和回滚流程经过测试。
14. 容器日志具备轮转策略。
15. 镜像版本具备可追溯性。
16. 部署脚本失败时能够正确退出。
17. 不存在未经验证的生产环境默认密码。
18. 不存在依赖 `latest` 进行生产版本管理的设计。
19. Docker Volume 不会被普通升级脚本误删。
20. 部署文档、实际 Compose 配置和代码实现保持一致。

**本设计的核心原则：Docker 负责运行环境和服务编排，Go 应用负责业务与安全策略，PostgreSQL 负责持久化一致性，部署脚本负责可重复的发布和恢复。任何容器重建、服务重启或版本升级，都不得破坏 ModelFlow AI 的业务数据、预算账本、调用记录和密钥安全。**


---

## 勘误（2026-11-19，以实现为准）

| 文档设定 | 实际实现 | 说明 |
|---|---|---|
| 环境变量混用 APP_ENV / DATABASE_* 等裸名 | 全部使用 `MOMELFLOW_*` 前缀（代码 config.go 既有事实） | 前缀拼写为历史遗留，更名属独立重构，本版本不动 |
| `compose.yaml` + compose.dev/prod/ollama 多文件与 `deploy/` 目录 | `deployments/docker-compose.yml` + `compose.prod.yml` + ollama profile | 目录名沿用现状 |
| 健康路径 `/health/live` + `/health/ready` | `/health` + `/ready` | gateway 已实现且 nginx/Dockerfile/compose 一致 |
| secrets `*_FILE=/run/secrets/...` | `.env` 插值（dev/单机），文件级 secrets 属后续加固 | README 部署步骤一致 |
| 三网络（frontend/backend/outbound）+ internal | backend/frontend 双网络，postgres 仅挂 backend | 达成"数据库不出公网"核心目标 |
| scripts 目录 `deploy/scripts/*` | `scripts/`（backup/restore/rollback/package + acceptance） | 位置以实现为准 |
