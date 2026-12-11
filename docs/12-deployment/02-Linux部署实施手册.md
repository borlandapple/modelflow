# MF-12-002-Linux 服务器安装、初始化配置与生产环境部署实施手册

**文档编号：** MF-12-002  
**文档名称：** Linux 服务器安装、初始化配置与生产环境部署实施手册  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**文档类型：** 部署实施手册 / 生产环境操作规范  
**适用平台：** Ubuntu Server、Debian、其他经验证的 Linux 发行版  
**部署方式：** Docker Engine + Docker Compose  
**关联文档：**
- MF-01-001 系统总体架构设计说明书
- MF-02-001 数据库总体设计说明书
- MF-02-004 数据库迁移初始化与数据保留设计说明书
- MF-03-001 统一 API 接口总体设计说明书
- MF-10-001 系统安全总体设计说明书
- MF-10-004 Provider API Key、Secret 加密存储与密钥轮换详细设计说明书
- MF-10-008 系统安全基线、漏洞管理与安全开发生命周期设计说明书
- MF-10-009 系统安全测试、渗透测试与安全验收详细设计说明书
- MF-11-005 兼容性测试、跨平台测试与部署环境验收详细设计说明书
- MF-12-001 Docker Compose 部署架构、服务编排与生产部署详细设计说明书

---

# 1. 文档目标

本文档将 ModelFlow AI 的 Linux Docker Compose 部署设计转化为可直接执行的服务器安装、系统初始化、生产环境部署、HTTPS 配置、安全加固、服务验收和日常维护步骤。

部署人员应能够按照本文档完成：

1. Linux 服务器基础环境准备。
2. Docker Engine 安装。
3. Docker Compose Plugin 安装。
4. 系统用户和目录初始化。
5. 防火墙和网络安全配置。
6. ModelFlow AI 部署文件准备。
7. 环境变量和 Secret 初始化。
8. PostgreSQL 初始化和数据库迁移。
9. API、Worker、Nginx 服务部署。
10. HTTPS 证书配置。
11. Ollama 可选本地模型部署。
12. Provider 配置和模型调用验证。
13. 数据库备份和恢复验证。
14. 应用升级与回滚。
15. 日常监控和故障排查。

本文档面向具有基本 Linux、Docker 和网络管理经验的部署人员。

## 1.1 适用部署场景

| 场景 | 是否支持 | 说明 |
|---|---|---|
| Ubuntu 单机部署 | 是 | 首选生产部署方式 |
| Debian 单机部署 | 是 | 需验证 Docker 安装流程 |
| 云服务器部署 | 是 | 需要配置安全组 |
| 企业内网服务器 | 是 | 可使用内部 HTTPS 证书 |
| 家庭服务器 | 是 | 需要处理公网访问和动态 IP |
| Windows Docker Desktop | 不属于本文范围 | 参考 MF-12-001 |
| Kubernetes | 暂不纳入 | 后续独立规划 |

## 1.2 部署基本原则

- 优先采用稳定的 Linux LTS 版本。
- 数据库不直接暴露公网。
- 管理后台必须启用 HTTPS。
- Provider API Key 不能写入前端。
- 加密主密钥必须独立保护。
- 所有生产配置必须经过检查。
- 数据库升级前必须备份。
- 不允许通过删除 Volume 解决普通部署故障。
- 任何升级必须有回滚方案。
- 所有部署操作必须可追溯。

---

# 2. 生产服务器规划

## 2.1 推荐服务器配置

以下为初始部署建议，实际资源需求必须通过 MF-11-004 性能测试和容量规划确定。

| 配置等级 | CPU | 内存 | 系统盘 | 数据盘 | 适用场景 |
|---|---:|---:|---:|---:|---|
| 最低体验 | 2 核 | 4 GB | 40 GB | 30 GB | 个人体验、开发 |
| 轻量生产 | 4 核 | 8 GB | 60 GB | 100 GB | 小规模使用 |
| 标准生产 | 8 核 | 16 GB | 80 GB | 200 GB | 多用户、中等并发 |
| 本地模型 | 8 核以上 | 32 GB 以上 | 100 GB | 500 GB 以上 | Ollama 本地推理 |

本地模型部署还需要根据模型选择评估 GPU 和显存。

**重要：** 如果主要使用 DeepSeek、OpenAI 等云端 Provider，ModelFlow AI 本身通常不需要高性能 GPU。服务器资源主要用于 API、数据库、Worker、日志和网络处理。

## 2.2 磁盘规划

建议将系统文件和业务数据分离：

```text
/
├── etc/
├── var/
├── opt/
│   └── modelflow/
│       ├── app/
│       ├── data/
│       │   ├── postgres/
│       │   └── ollama/
│       ├── backups/
│       ├── secrets/
│       ├── certs/
│       └── logs/
└── home/
```

生产环境推荐：

- 系统盘：操作系统、Docker 程序和基础日志。
- 数据盘：PostgreSQL、Ollama 模型和业务数据。
- 备份盘：数据库备份。
- 异地备份：独立对象存储或备份服务器。

如果只有一块磁盘，也必须使用明确的目录和容量告警策略。

## 2.3 服务器网络规划

| 端口 | 服务 | 公网开放建议 |
|---|---|---|
| 22 | SSH | 仅管理 IP |
| 80 | HTTP | 可开放，用于 HTTPS 跳转和证书验证 |
| 443 | HTTPS | 对外开放 |
| 8080 | ModelFlow 内部 HTTP | 不开放公网 |
| 5432 | PostgreSQL | 不开放公网 |
| 11434 | Ollama | 不开放公网 |

如果采用其他端口，应同步修改 Nginx、Docker Compose、防火墙和验收脚本。

## 2.4 域名规划

建议使用独立域名：

```text
modelflow.example.com
```

如需要拆分管理后台和 API，也可以使用：

```text
console.example.com
api.example.com
```

第一阶段建议采用同域名部署：

```text
https://modelflow.example.com/       # 前端
https://modelflow.example.com/api/   # 管理 API
https://modelflow.example.com/v1/    # OpenAI 兼容 API
```

这样可以降低跨域、Cookie 和浏览器安全配置复杂度。

---

# 3. 部署前准备

## 3.1 必须准备的资料

部署前准备：

- Linux 服务器 IP。
- SSH 登录方式。
- 域名。
- DNS 管理权限。
- HTTPS 证书或证书申请条件。
- Docker 镜像来源。
- ModelFlow AI 版本号。
- PostgreSQL 数据库密码。
- 加密主密钥。
- JWT 签名密钥。
- 备份存储位置。
- Provider 测试账号和独立测试 API Key。

Provider API Key 可在系统部署完成后通过管理后台配置，不需要提前写入部署文件。

## 3.2 版本确认

部署前记录：

| 组件 | 版本要求 |
|---|---|
| Linux | 选定的稳定发行版版本 |
| Docker Engine | 经验证的稳定版本 |
| Docker Compose | V2 Plugin |
| PostgreSQL | 与应用迁移兼容的主版本 |
| Go | 以项目构建配置为准 |
| Node.js | 以前端锁定版本为准 |
| Nginx | 固定已验证版本 |
| Ollama | 可选，固定已验证版本 |

不得仅根据本文示例中的版本号直接认定它们是部署时的最新或最佳版本。

正式发布应记录具体版本、镜像 Digest 和验证日期。

## 3.3 检查服务器是否满足要求

登录服务器：

```bash
ssh root@SERVER_IP
```

查看系统：

```bash
cat /etc/os-release
uname -a
uname -m
```

查看 CPU：

```bash
lscpu
```

查看内存：

```bash
free -h
```

查看磁盘：

```bash
df -h
lsblk
```

查看网络：

```bash
ip addr
ip route
```

查看时间：

```bash
timedatectl
```

确认：

- CPU 架构符合镜像支持情况。
- 内存满足部署需求。
- 磁盘有足够空间。
- 系统时间同步正常。
- DNS 可以正常解析。
- 能够访问镜像仓库和所需 Provider。

---

# 4. Linux 系统初始化

以下以 Ubuntu Server LTS 为主要示例。

## 4.1 更新系统软件包

```bash
apt update

apt upgrade -y
```

安装常用工具：

```bash
apt install -y \
  curl \
  wget \
  git \
  vim \
  nano \
  unzip \
  tar \
  jq \
  ca-certificates \
  gnupg \
  lsb-release \
  chrony \
  htop \
  ncdu \
  rsync \
  openssl
```

检查软件包状态：

```bash
apt list --upgradable
```

生产服务器应安排维护窗口进行内核和关键系统组件升级，避免在业务高峰期间直接重启。

## 4.2 设置主机名

```bash
hostnamectl set-hostname modelflow-server
```

检查：

```bash
hostnamectl
```

建议使用有业务含义的主机名，例如：

```text
modelflow-prod-01
modelflow-test-01
```

## 4.3 设置时区

推荐服务器统一使用 UTC：

```bash
timedatectl set-timezone UTC
```

检查：

```bash
timedatectl
```

ModelFlow AI 内部时间、数据库时间和日志时间统一采用 UTC 存储。

前端展示时间时再根据用户时区转换。

不得将数据库中的时间戳按服务器本地时区重复转换。

## 4.4 配置时间同步

```bash
systemctl enable --now chrony
```

检查：

```bash
chronyc tracking
chronyc sources
```

要求：

- 系统时间同步正常。
- 时间偏差可监控。
- 时间异常不能导致 JWT 校验、审计记录和任务租约出现错误。

## 4.5 创建部署用户

生产环境不建议长期使用 root 账号执行普通应用部署操作。

创建用户：

```bash
adduser modelflow
```

根据管理策略授予 Docker 管理权限：

```bash
usermod -aG docker modelflow
```

注意：`docker` 组成员通常具备近似宿主机 root 的控制能力，因此不能把它视为普通低权限用户组。

更严格的生产环境可以使用受控 sudo 部署脚本，限制部署人员的权限范围。

重新登录后检查：

```bash
su - modelflow
```

```bash
id
```

## 4.6 SSH 安全配置

建议：

- 禁止密码暴露在脚本和文档中。
- 优先使用 SSH 公钥认证。
- 限制 SSH 来源 IP。
- 禁止直接使用 root 远程登录。
- 保留经过验证的备用登录通道。

编辑：

```bash
vim /etc/ssh/sshd_config
```

建议配置：

```text
PermitRootLogin no
PubkeyAuthentication yes
PasswordAuthentication no
```

**操作注意：**

在关闭密码认证前，必须确认 SSH 公钥登录已成功，并保留当前 SSH 会话。

检查配置：

```bash
sshd -t
```

重新加载：

```bash
systemctl reload ssh
```

部分发行版服务名称为 `sshd`，应根据系统实际情况执行。

不要在未验证的情况下关闭当前唯一可用的远程登录方式。

---

# 5. 安装 Docker Engine

## 5.1 Ubuntu 安装准备

先卸载可能存在的旧版本或冲突包：

```bash
apt remove -y \
  docker.io \
  docker-doc \
  docker-compose \
  docker-compose-v2 \
  podman-docker \
  containerd \
  runc
```

这一步应先检查服务器上是否有现存业务容器，避免误删正在使用的运行环境。

添加 Docker 官方仓库：

```bash
install -m 0755 -d /etc/apt/keyrings

curl -fsSL https://download.docker.com/linux/ubuntu/gpg \
  -o /etc/apt/keyrings/docker.asc

chmod a+r /etc/apt/keyrings/docker.asc
```

添加软件源：

```bash
cat > /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: $(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}")
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
```

更新软件源：

```bash
apt update
```

## 5.2 安装 Docker

```bash
apt install -y \
  docker-ce \
  docker-ce-cli \
  containerd.io \
  docker-buildx-plugin \
  docker-compose-plugin
```

启动 Docker：

```bash
systemctl enable --now docker
```

检查：

```bash
docker version
docker compose version
docker buildx version
```

## 5.3 验证 Docker

执行：

```bash
docker run --rm hello-world
```

确认容器可以正常启动和退出。

查看 Docker：

```bash
docker info
```

检查：

- Docker Server 正常。
- Storage Driver 正常。
- Cgroup Driver 正常。
- 容器运行正常。
- Docker Compose 可用。

## 5.4 Docker 数据目录规划

默认 Docker 数据目录通常位于：

```text
/var/lib/docker
```

如果系统盘空间有限，建议在安装正式业务前规划数据盘。

修改 Docker 数据目录属于高风险操作。

如果必须迁移：

1. 停止 Docker。
2. 备份现有 Docker 数据。
3. 使用 rsync 复制数据。
4. 配置 `data-root`。
5. 检查目录权限和文件系统。
6. 启动 Docker。
7. 验证原有容器和镜像。
8. 确认无误后再清理旧目录。

Docker 配置示例：

```json
{
  "data-root": "/data/docker",
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "20m",
    "max-file": "5"
  }
}
```

文件：

```text
/etc/docker/daemon.json
```

修改前先备份：

```bash
cp /etc/docker/daemon.json \
   /etc/docker/daemon.json.bak 2>/dev/null || true
```

修改后检查 JSON：

```bash
jq . /etc/docker/daemon.json
```

重启：

```bash
systemctl restart docker
```

只有确认迁移成功后才能处理旧数据目录。

---

# 6. 配置防火墙

## 6.1 防火墙规划

公网仅开放必要端口：

| 端口 | 用途 | 来源限制 |
|---|---|---|
| 22 | SSH | 管理 IP |
| 80 | HTTP/证书验证 | 按需要开放 |
| 443 | HTTPS | 对外开放 |

不开放：

- 5432 PostgreSQL。
- 8080 ModelFlow 内部 HTTP。
- 11434 Ollama。
- Worker 内部通信端口。

## 6.2 使用 UFW

安装：

```bash
apt install -y ufw
```

先允许 SSH：

```bash
ufw allow from ADMIN_IP to any port 22 proto tcp
```

将 `ADMIN_IP` 替换成实际管理 IP。

如果管理 IP 不固定，可以先配置一个受控的 SSH 来源范围，避免远程操作时锁死服务器。

开放 HTTP 和 HTTPS：

```bash
ufw allow 80/tcp
ufw allow 443/tcp
```

启用：

```bash
ufw enable
```

查看：

```bash
ufw status verbose
```

## 6.3 Docker 与 UFW 注意事项

Docker 发布端口可能通过自己的 iptables/nftables 规则处理流量，不应认为配置 UFW 后所有 Docker 端口都自动受到相同保护。

因此：

1. PostgreSQL 不配置宿主机公网端口映射。
2. API 不配置公网端口映射。
3. Ollama 不配置公网端口映射。
4. 只通过 Nginx 暴露 HTTP/HTTPS。
5. 检查 Docker 生成的防火墙规则。
6. 必要时在 Docker 支持的防火墙链路中配置额外限制。
7. 云服务器还应配置安全组。

检查监听端口：

```bash
ss -lntup
```

检查 Docker 端口：

```bash
docker ps --format "table {{.Names}}\t{{.Ports}}"
```

如果发现 PostgreSQL 或 Ollama 监听公网地址，应立即整改。

---

# 7. 创建 ModelFlow AI 部署目录

## 7.1 创建目录

```bash
mkdir -p /opt/modelflow/app
mkdir -p /opt/modelflow/data
mkdir -p /opt/modelflow/backups/database
mkdir -p /opt/modelflow/backups/config
mkdir -p /opt/modelflow/secrets
mkdir -p /opt/modelflow/certs
mkdir -p /opt/modelflow/logs
```

设置目录权限：

```bash
chmod 750 /opt/modelflow
chmod 750 /opt/modelflow/app
chmod 750 /opt/modelflow/data
chmod 700 /opt/modelflow/backups
chmod 700 /opt/modelflow/secrets
chmod 700 /opt/modelflow/certs
chmod 750 /opt/modelflow/logs
```

## 7.2 设置目录所有权

```bash
chown -R modelflow:modelflow /opt/modelflow
```

PostgreSQL 使用 Docker Named Volume 时，容器内部负责管理数据目录权限，不要随意对 Named Volume 内部文件执行递归 `chown`。

## 7.3 部署文件准备

将发布包解压到：

```text
/opt/modelflow/app/
```

建议正式部署包包含：

```text
app/
├── deploy/
│   ├── compose/
│   ├── env/
│   ├── scripts/
│   └── docker/
├── VERSION
├── RELEASE_NOTES.md
└── SHA256SUMS
```

如果通过 Git 拉取代码，生产部署应使用经过验证的 Release Tag 或 Commit，不应直接部署未经测试的主分支代码。

## 7.4 校验发布包

```bash
sha256sum -c SHA256SUMS
```

如果发布包来自可信制品仓库，还应校验镜像摘要或签名。

---

# 8. 生产环境配置初始化

## 8.1 创建生产环境变量文件

进入部署目录：

```bash
cd /opt/modelflow/app
```

复制模板：

```bash
cp deploy/env/.env.production.example .env
```

如果当前发布包没有生产模板，应根据 MF-12-001 创建并核验后再部署。

设置权限：

```bash
chmod 600 .env
```

## 8.2 生成随机密码

数据库密码可以使用：

```bash
openssl rand -base64 36
```

生成高熵随机值。

生成后通过安全方式写入 Secret 文件，不要将其粘贴到公开终端记录、工单或聊天日志。

## 8.3 数据库 Secret

创建：

```bash
umask 077

openssl rand -base64 36 \
  > /opt/modelflow/secrets/database_password.txt

chmod 600 \
  /opt/modelflow/secrets/database_password.txt
```

应用必须支持：

```text
DATABASE_PASSWORD_FILE=/run/secrets/database_password
```

如果当前版本只支持环境变量，则应优先完成 Secret 文件读取能力，再用于生产部署。

## 8.4 加密主密钥

ModelFlow AI 的 Provider Secret 需要通过加密机制存储。

生成密钥示例：

```bash
openssl rand -hex 32 \
  > /opt/modelflow/secrets/master_key
```

设置权限：

```bash
chmod 600 /opt/modelflow/secrets/master_key
```

**关键要求：**

- 必须确认应用使用的密钥格式和长度。
- 不得未经验证就把任意随机值当作应用兼容密钥。
- 密钥生成后必须进行受控备份。
- 数据库备份和密钥备份必须分别管理。
- 不得在更换容器或升级时自动重新生成主密钥。
- 丢失加密主密钥可能导致历史 Provider Secret 无法恢复。

如果应用使用版本化密钥体系，应记录密钥版本、创建时间、用途和轮换状态。

## 8.5 JWT 签名密钥

JWT 签名密钥由 Auth 模块统一管理。

如果采用 Ed25519：

```bash
openssl genpkey \
  -algorithm ED25519 \
  -out /opt/modelflow/secrets/jwt_private.pem

openssl pkey \
  -in /opt/modelflow/secrets/jwt_private.pem \
  -pubout \
  -out /opt/modelflow/secrets/jwt_public.pem
```

设置权限：

```bash
chmod 600 /opt/modelflow/secrets/jwt_private.pem
chmod 644 /opt/modelflow/secrets/jwt_public.pem
```

如果应用采用不同的 JWT 密钥格式，应以实际 Auth 实现为准。

## 8.6 配置文件检查

生产配置至少需要包含：

```dotenv
APP_ENV=production
LOG_LEVEL=info

MODELFLOW_API_IMAGE=registry.example.com/modelflow/api:1.0.0
MODELFLOW_WORKER_IMAGE=registry.example.com/modelflow/worker:1.0.0
MODELFLOW_WEB_IMAGE=registry.example.com/modelflow/web:1.0.0

HTTP_PORT=8080

POSTGRES_DB=modelflow
POSTGRES_USER=modelflow
DATABASE_SSLMODE=disable

WORKER_CONCURRENCY=4
WORKER_POLL_INTERVAL=2s
```

以上为非密钥配置示例。

数据库密码、加密主密钥和 JWT 私钥应通过 Secret 文件或外部 Secret Manager 注入，不应直接写在该示例中。

注意：

- `DATABASE_SSLMODE=disable` 仅适用于同一受信任 Docker 内部网络的初始部署示例。
- 跨主机数据库连接必须评估 TLS。
- 不允许将示例域名、镜像仓库和密码原样用于生产。

---

# 9. DNS 与域名配置

## 9.1 DNS 记录

在 DNS 服务商配置：

```text
类型：A
名称：modelflow
值：服务器公网 IPv4
```

如果支持 IPv6，并且服务器、防火墙、Docker 和 Nginx 均已验证 IPv6，应另外配置 AAAA。

不要在 IPv6 尚未正确配置时随意添加 AAAA 记录。

## 9.2 检查 DNS

```bash
dig modelflow.example.com
```

或者：

```bash
nslookup modelflow.example.com
```

检查：

- 域名解析正确。
- 公网 IP 正确。
- TTL 合理。
- 不存在错误的旧记录。
- IPv6 记录与实际网络能力一致。

---

# 10. HTTPS 证书配置

## 10.1 证书方案

可选择：

1. Let's Encrypt。
2. 云厂商证书。
3. 企业 CA 证书。
4. 用户自有证书。

生产环境必须启用 HTTPS。

## 10.2 Let's Encrypt 证书申请

可以使用 Certbot。

Ubuntu 环境安装：

```bash
apt install -y certbot
```

在 Nginx 服务尚未占用 80 端口时，可以使用 Standalone 模式：

```bash
certbot certonly \
  --standalone \
  -d modelflow.example.com
```

前提：

- 域名已正确解析。
- 80 端口从公网可访问。
- 没有其他服务占用该端口。
- 防火墙和云安全组允许 HTTP 验证。

证书通常位于：

```text
/etc/letsencrypt/live/modelflow.example.com/
```

## 10.3 证书挂载

建议将证书只读挂载到 Nginx：

```yaml
services:
  nginx:
    volumes:
      - /etc/letsencrypt/live/modelflow.example.com/fullchain.pem:/etc/nginx/certs/fullchain.pem:ro
      - /etc/letsencrypt/live/modelflow.example.com/privkey.pem:/etc/nginx/certs/privkey.pem:ro
```

注意证书目录中可能存在符号链接。

必须确认容器实际能够读取证书文件。可以采用经过验证的证书复制或续期部署脚本，避免容器内符号链接指向不存在的路径。

## 10.4 Nginx HTTPS 配置

示例：

```nginx
server {
    listen 80;
    server_name modelflow.example.com;

    location /.well-known/acme-challenge/ {
        root /var/www/certbot;
    }

    location / {
        return 301 https://$host$request_uri;
    }
}

server {
    listen 443 ssl;
    http2 on;

    server_name modelflow.example.com;

    ssl_certificate /etc/nginx/certs/fullchain.pem;
    ssl_certificate_key /etc/nginx/certs/privkey.pem;

    ssl_protocols TLSv1.2 TLSv1.3;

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
        proxy_pass http://api:8080;

        proxy_http_version 1.1;

        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;

        proxy_connect_timeout 10s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }

    location /v1/ {
        proxy_pass http://api:8080;

        proxy_http_version 1.1;

        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;

        proxy_buffering off;
        proxy_cache off;

        proxy_connect_timeout 10s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }
}
```

注意：

- Nginx 配置必须根据实际 API 路由验证路径转发行为。
- SSE 必须关闭响应缓冲。
- HTTPS 终止后，后端应正确识别可信代理传递的协议。
- 不得无条件信任客户端传入的代理头。
- HTTP 跳转和证书验证路径必须同时可用。

## 10.5 证书自动续期

检查：

```bash
certbot renew --dry-run
```

证书续期后必须执行：

1. 确认证书更新成功。
2. 确认证书文件已同步到 Nginx 可访问位置。
3. 检查 Nginx 配置。
4. Reload Nginx。
5. 验证外部 HTTPS 握手。

如果使用 Docker Nginx，可通过宿主机受控部署脚本执行容器内 reload。

不能只验证 Certbot 续期成功而忽略 Nginx 实际加载的证书。

---

# 11. Docker Compose 生产部署

## 11.1 部署文件检查

进入：

```bash
cd /opt/modelflow/app
```

检查文件：

```bash
find deploy -maxdepth 4 -type f -print
```

至少应有：

```text
deploy/compose/compose.yaml
deploy/compose/compose.prod.yaml
deploy/docker/api/Dockerfile
deploy/docker/worker/Dockerfile
deploy/docker/nginx/Dockerfile
deploy/docker/nginx/nginx.conf
deploy/env/.env.production.example
```

## 11.2 检查 Compose 配置

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  config
```

重点检查：

- 所有镜像版本明确。
- 数据库没有公网端口映射。
- API 没有不必要的公网端口映射。
- Ollama 没有公网端口映射。
- Secret 文件挂载正确。
- 数据卷名称正确。
- Nginx 证书挂载正确。
- 环境变量没有缺失。

如果配置验证失败，不得继续启动。

## 11.3 拉取镜像

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  pull
```

查看镜像：

```bash
docker images
```

记录：

- 镜像版本。
- 镜像 ID。
- Digest。
- 拉取时间。

## 11.4 启动 PostgreSQL

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  up -d postgres
```

检查：

```bash
docker compose ps
```

查看日志：

```bash
docker compose logs --tail=100 postgres
```

等待：

```bash
docker compose exec -T postgres \
  pg_isready
```

必须确认数据库健康后再继续。

## 11.5 执行数据库迁移

生产部署必须先备份，再执行迁移。

如果项目提供独立 migration 命令，按实际命令执行。

例如：

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  run --rm api migrate up
```

此命令只有在 API 镜像已经实现 `migrate up` 子命令时才可使用。

迁移完成后检查：

- 数据库版本。
- Migration 状态。
- 核心表结构。
- 必要索引。
- 默认系统数据。
- 关键约束。

禁止直接跳过迁移错误启动新版本应用。

## 11.6 启动 API 和 Worker

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  up -d api worker
```

检查：

```bash
docker compose ps
```

查看日志：

```bash
docker compose logs -f --tail=100 api
docker compose logs -f --tail=100 worker
```

确认：

- API 初始化成功。
- 数据库连接成功。
- 配置加载成功。
- Worker 成功启动。
- Worker 没有重复消费任务。
- 没有持续重启。

## 11.7 启动 Nginx

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  up -d nginx
```

检查：

```bash
docker compose logs --tail=100 nginx
```

验证配置：

```bash
docker compose exec nginx nginx -t
```

如果 Nginx 使用 HTTPS 配置，必须确认容器能够读取证书和私钥。

---

# 12. 首次系统初始化

## 12.1 访问管理后台

浏览器访问：

```text
https://modelflow.example.com/
```

首次访问应进入项目实际设计的初始化或登录页面。

如果系统采用命令行初始化，则按照应用实际提供的初始化命令执行。

禁止在生产环境使用硬编码默认管理员密码。

## 12.2 初始化管理员

建议首次初始化流程：

1. 创建首个管理员账号。
2. 设置强密码。
3. 创建默认租户。
4. 初始化基础角色。
5. 创建必要的系统配置。
6. 记录初始化审计事件。
7. 立即验证登录。
8. 检查管理员权限范围。

初始化过程应具备一次性控制，避免未授权用户重复创建管理员。

## 12.3 管理员安全设置

建议：

- 使用独立管理账号。
- 不与普通 API 调用账号共用凭据。
- 使用强密码。
- 启用必要的登录限流。
- 定期检查登录审计。
- 不使用共享管理员账号。
- 及时撤销离职人员会话和 API Key。

## 12.4 创建 ModelFlow API Key

如果业务客户端需要调用 ModelFlow AI 的 OpenAI 兼容接口：

1. 登录管理后台。
2. 创建专用 API Key。
3. 设置允许访问的模型或 Alias。
4. 设置 Scope。
5. 设置预算。
6. 设置有效期。
7. 只在创建时保存明文 Key。
8. 在客户端安全保存。

ModelFlow API Key 与 Provider API Key 必须区分：

- ModelFlow API Key：客户端访问 ModelFlow AI。
- Provider API Key：ModelFlow AI 访问外部模型服务。

两类密钥不能混用。

---

# 13. Provider 配置与模型验证

## 13.1 Provider 配置顺序

建议按以下顺序：

1. 添加 Provider。
2. 配置 Provider 类型。
3. 配置 Base URL。
4. 配置 API Key。
5. 测试连接。
6. 注册模型。
7. 声明模型能力。
8. 设置模型上下文窗口。
9. 设置价格。
10. 启用模型。
11. 配置 Alias。
12. 测试真实请求。

## 13.2 云端 Provider 配置

支持的 Provider 类型包括：

- OpenAI。
- DeepSeek。
- OpenAI Compatible。
- Ollama。

云端 Provider 配置时必须检查：

- Base URL。
- API Key。
- 模型标识。
- 超时时间。
- TLS 证书。
- 限流规则。
- Usage 返回情况。
- Token 计量方式。
- 价格版本。

## 13.3 Provider 测试要求

至少验证：

| 测试 | 预期结果 |
|---|---|
| 连通性 | 能连接上游 |
| 鉴权 | API Key 有效 |
| 模型调用 | 正常返回 |
| 错误处理 | 错误分类正确 |
| 超时 | 超时可控 |
| Token Usage | 正确解析或标记估算 |
| SSE | 流式响应正常 |
| Tool Calling | 协议转换正确 |
| 价格 | 使用正确价格版本 |
| Secret | 不出现在日志 |

## 13.4 初始路由策略

建议首次部署：

- 只启用已经测试通过的模型。
- 对不支持的能力明确标记。
- 先使用固定模型验证业务链路。
- 再启用 AUTO 路由。
- 逐步调整成本和质量权重。

不得因为模型名称包含某个厂商或型号，就自动推断其支持所有多模态、工具调用和结构化输出能力。

---

# 14. Ollama 本地模型部署（可选）

## 14.1 是否需要安装 Ollama

如果 ModelFlow AI 只使用云端 Provider，可以跳过本章节。

如果需要本地模型：

- 可将 Ollama 部署为独立容器。
- 可在宿主机安装 Ollama。
- 可在独立 GPU 服务器部署 Ollama。

第一阶段建议优先采用独立容器，减少宿主机环境污染。

## 14.2 启动 Ollama

使用 MF-12-001 中定义的 Compose 扩展文件：

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.ollama.yaml \
  up -d ollama
```

检查：

```bash
docker compose ps ollama
```

查看日志：

```bash
docker compose logs -f ollama
```

## 14.3 下载模型

进入容器：

```bash
docker compose exec ollama ollama list
```

下载模型：

```bash
docker compose exec ollama \
  ollama pull MODEL_NAME
```

`MODEL_NAME` 必须替换为经过评估的真实模型名称和版本标识。

## 14.4 验证模型

```bash
docker compose exec ollama \
  ollama list
```

执行一次测试推理：

```bash
docker compose exec ollama \
  ollama run MODEL_NAME "请用一句话介绍自己"
```

## 14.5 注册 Ollama Provider

ModelFlow 管理后台配置：

```text
Provider Type: Ollama
Base URL: http://ollama:11434
Model Name: 实际模型名称
```

验证：

- API 可以连接 Ollama。
- 模型正常加载。
- 请求可以正常完成。
- Token 统计有明确精度标识。
- 本地资源成本可核算。
- Ollama 故障不会影响云端 Provider。

## 14.6 GPU 部署注意事项

GPU 部署前检查：

```bash
nvidia-smi
```

如果宿主机没有 GPU 或 GPU Container Runtime，不得直接复制 GPU Compose 配置。

先完成 CPU 推理验证，再进行 GPU 部署。

---

# 15. 部署验收

## 15.1 基础服务验收

执行：

```bash
docker compose ps
```

要求：

- PostgreSQL 正常运行。
- API 正常运行。
- Worker 正常运行。
- Nginx 正常运行。
- 所有必需服务健康状态正常。

## 15.2 HTTP 验收

```bash
curl -I https://modelflow.example.com/
```

检查 API：

```bash
curl -i \
  https://modelflow.example.com/health/live
```

检查 readiness：

```bash
curl -i \
  https://modelflow.example.com/health/ready
```

具体路径以项目实际路由为准。

## 15.3 HTTPS 验收

```bash
openssl s_client \
  -connect modelflow.example.com:443 \
  -servername modelflow.example.com
```

确认：

- 证书有效。
- 域名匹配。
- 证书链完整。
- TLS 握手成功。
- 没有过期证书。

## 15.4 端口安全验收

```bash
ss -lntup
```

从外部网络进行端口扫描或使用受控安全扫描工具，确认：

- SSH 仅对允许来源开放。
- HTTP/HTTPS 正常开放。
- PostgreSQL 不对公网开放。
- Ollama 不对公网开放。
- API 内部端口不对公网开放。

## 15.5 数据持久化验收

步骤：

1. 创建测试数据。
2. 记录测试数据 ID。
3. 重建 API 容器。
4. 重建 Worker 容器。
5. 重启 Nginx。
6. 查询原测试数据。
7. 验证数据仍然存在。

示例：

```bash
docker compose up -d --force-recreate api worker nginx
```

不得在这一步执行 `down -v`。

## 15.6 模型调用验收

通过 ModelFlow API Key 调用：

```bash
curl https://modelflow.example.com/v1/chat/completions \
  -H "Authorization: Bearer YOUR_MODELFLOW_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "YOUR_MODEL_ALIAS",
    "messages": [
      {
        "role": "user",
        "content": "请用一句话介绍 ModelFlow AI。"
      }
    ]
  }'
```

其中：

- `YOUR_MODELFLOW_API_KEY` 替换为实际创建的 ModelFlow API Key。
- `YOUR_MODEL_ALIAS` 替换为已启用的模型 Alias。

验收：

- 请求成功。
- 返回结构符合 OpenAI 兼容接口。
- Usage 记录正常。
- 成本计算正常。
- Budget 结算正常。
- 审计记录正常。

## 15.7 SSE 验收

```bash
curl -N \
  https://modelflow.example.com/v1/chat/completions \
  -H "Authorization: Bearer YOUR_MODELFLOW_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "YOUR_MODEL_ALIAS",
    "stream": true,
    "messages": [
      {
        "role": "user",
        "content": "请分步骤解释 Docker Compose 的作用。"
      }
    ]
  }'
```

验收：

- 响应逐步返回。
- 不出现明显的 Nginx 缓冲问题。
- 客户端断开后，上游请求能够按设计取消。
- 不会在已经输出可见内容后跨模型拼接另一个模型结果。

---

# 16. 生产环境备份实施

## 16.1 备份范围

至少备份：

| 备份内容 | 重要性 |
|---|---|
| PostgreSQL | 最高 |
| 加密主密钥 | 最高 |
| JWT 签名密钥 | 高 |
| 部署配置 | 高 |
| 版本信息 | 高 |
| 证书 | 根据恢复方案 |
| Ollama 模型文件 | 可重新下载时可选 |
| 运行日志 | 按保留策略 |

## 16.2 创建数据库备份

进入部署目录：

```bash
cd /opt/modelflow/app
```

创建备份：

```bash
BACKUP_DIR=/opt/modelflow/backups/database

mkdir -p "$BACKUP_DIR"

BACKUP_FILE="$BACKUP_DIR/modelflow-$(date -u +%Y%m%d-%H%M%S).dump"

docker compose exec -T postgres \
  pg_dump \
  -U modelflow \
  -d modelflow \
  -Fc \
  > "$BACKUP_FILE"
```

如果数据库用户名和数据库名不同，必须根据实际配置修改。

## 16.3 校验备份

```bash
test -s "$BACKUP_FILE"
```

检查：

```bash
pg_restore --list "$BACKUP_FILE" | head
```

记录校验结果。

仅仅生成文件并不能证明备份可以恢复。

必须定期在独立环境中执行真实恢复演练。

## 16.4 备份加密

备份文件可能包含：

- 用户信息。
- Prompt 内容。
- Provider Secret 密文。
- 调用记录。
- 审计数据。
- 预算信息。

应使用受控加密机制保护备份。

加密密钥不能与备份文件放在同一个未经保护的位置。

## 16.5 异地备份

建议至少保留：

- 本地短期备份。
- 独立存储备份。
- 异地或对象存储备份。

备份策略建议：

| 类型 | 建议频率 |
|---|---|
| 数据库全量备份 | 每日 |
| 增量或 WAL 归档 | 根据 RPO 需求 |
| 配置备份 | 每次变更 |
| Secret 恢复材料 | 每次轮换后 |
| 恢复演练 | 至少每季度 |

具体保留周期应结合数据保留政策、合规要求和存储预算确定。

## 16.6 RPO/RTO 目标

初始建议：

| 指标 | 初始目标 |
|---|---|
| RPO | 24 小时以内 |
| RTO | 4 小时以内 |

这是初始运维目标，不是已经验证的服务承诺。

如果业务要求更低 RPO，需要配置 PostgreSQL WAL 归档或其他持续备份机制，并完成恢复时间验证。

---

# 17. 生产升级实施

## 17.1 升级前准备

必须完成：

- [ ] 记录当前版本。
- [ ] 确认目标版本。
- [ ] 检查 Release Notes。
- [ ] 检查数据库迁移兼容性。
- [ ] 备份 PostgreSQL。
- [ ] 备份必要配置。
- [ ] 确认 Secret 可恢复。
- [ ] 拉取新镜像。
- [ ] 确认回滚镜像仍然可用。
- [ ] 确认维护窗口。

## 17.2 记录当前版本

```bash
docker compose images
docker compose ps
```

记录当前 Compose 配置和镜像 Digest。

## 17.3 拉取新版本

```bash
docker compose pull
```

## 17.4 执行升级

升级流程：

1. 检查当前服务状态。
2. 完成数据库备份。
3. 检查迁移脚本。
4. 执行数据库迁移。
5. 更新 API。
6. 检查 API readiness。
7. 更新 Worker。
8. 检查任务队列。
9. 更新 Nginx。
10. 执行业务验收。
11. 记录发布结果。

## 17.5 升级失败处理

如果 API 启动失败：

1. 保存错误日志。
2. 判断是否数据库迁移失败。
3. 判断是否配置不兼容。
4. 判断是否 Secret 读取失败。
5. 判断是否 Provider 配置错误。
6. 决定应用回滚或数据恢复。

禁止在不明确数据库兼容性的情况下直接回滚应用。

## 17.6 应用回滚

如果数据库结构保持向后兼容，可以回滚应用镜像。

示例：

```bash
docker compose \
  -f deploy/compose/compose.yaml \
  -f deploy/compose/compose.prod.yaml \
  up -d api worker nginx
```

前提是 `.env` 中已经恢复为原版本镜像标签。

数据库迁移不能自动假定可以回滚。

如果迁移发生不可逆数据变更，必须按经过验证的数据库恢复方案处理。

---

# 18. 日常运维管理

## 18.1 每日检查

建议每日检查：

```bash
docker compose ps
docker stats --no-stream
df -h
free -h
```

查看服务日志：

```bash
docker compose logs --since=24h api
docker compose logs --since=24h worker
docker compose logs --since=24h postgres
```

检查：

- 服务运行状态。
- 数据库连接。
- Worker 积压。
- Provider 错误率。
- 磁盘空间。
- 内存使用。
- CPU 使用。
- 备份执行情况。
- 预算异常。

## 18.2 每周检查

- 检查磁盘增长。
- 检查日志轮转。
- 检查数据库大小。
- 检查死信任务。
- 检查 Provider 健康状态。
- 检查异常 API Key 使用。
- 检查异常费用增长。
- 检查安全告警。
- 检查镜像漏洞。

## 18.3 每月检查

- 检查系统补丁。
- 检查 Docker 版本。
- 检查数据库备份。
- 检查证书有效期。
- 检查密钥轮换计划。
- 检查账户和权限。
- 检查依赖漏洞。
- 检查备份存储空间。
- 检查资源容量趋势。

## 18.4 每季度检查

- 执行完整恢复演练。
- 执行升级回滚演练。
- 执行安全基线复核。
- 执行 Provider 故障演练。
- 执行 Worker 异常恢复测试。
- 执行数据库容量评估。
- 执行灾难恢复演练。

---

# 19. 故障排查手册

## 19.1 Docker 无法启动

检查：

```bash
systemctl status docker
journalctl -u docker -n 200
```

检查磁盘：

```bash
df -h
```

检查配置：

```bash
cat /etc/docker/daemon.json
jq . /etc/docker/daemon.json
```

常见原因：

- Docker 配置文件格式错误。
- 数据目录权限错误。
- 磁盘满。
- containerd 异常。
- 文件系统故障。

## 19.2 PostgreSQL 启动失败

检查：

```bash
docker compose logs --tail=200 postgres
```

检查磁盘：

```bash
df -h
```

检查 Volume：

```bash
docker volume ls
docker volume inspect modelflow-postgres-data
```

禁止通过删除 Volume 解决数据库启动问题。

## 19.3 API 无法访问

检查：

```bash
docker compose ps
docker compose logs --tail=200 api
docker compose logs --tail=200 nginx
```

检查网络：

```bash
docker network ls
docker network inspect modelflow-frontend
docker network inspect modelflow-backend
```

检查 Nginx：

```bash
docker compose exec nginx nginx -t
```

检查后端端口：

```bash
docker compose exec nginx \
  sh -c 'wget -qO- http://api:8080/health/live'
```

该命令要求 Nginx 容器包含 `wget`；如果没有，应使用其他已安装的诊断工具或临时诊断容器。

## 19.4 HTTPS 访问失败

检查：

```bash
openssl s_client \
  -connect modelflow.example.com:443 \
  -servername modelflow.example.com
```

检查证书文件：

```bash
ls -l /etc/letsencrypt/live/modelflow.example.com/
```

检查容器挂载：

```bash
docker inspect modelflow-nginx
```

检查 Nginx：

```bash
docker compose logs nginx
```

常见原因：

- 域名解析错误。
- 证书过期。
- 证书挂载路径错误。
- 私钥权限错误。
- Nginx 配置错误。
- 443 端口被防火墙阻断。

## 19.5 Provider 无法调用

检查：

- DNS 解析。
- 上游网络。
- Provider Base URL。
- TLS 证书。
- API Key。
- 模型标识。
- Provider 限流。
- 请求超时。
- 出站网络策略。

不要为了临时排障关闭 TLS 校验或 SSRF 防护。

## 19.6 Worker 队列积压

检查：

- Worker 容器状态。
- 数据库连接池。
- Worker 并发。
- 任务租约。
- 任务失败次数。
- 死信任务。
- Provider 限流。
- 任务平均执行时间。

不能直接无限增加 Worker 并发来解决积压。

## 19.7 磁盘空间不足

检查：

```bash
df -h
du -sh /opt/modelflow/*
docker system df
```

重点检查：

- PostgreSQL。
- Docker 日志。
- Ollama 模型文件。
- 数据库备份。
- 临时文件。
- 容器镜像。

清理前必须确认文件用途和保留策略。

禁止直接删除 PostgreSQL 数据目录、数据库 WAL 文件或正在使用的 Volume 文件。

---

# 20. 部署安全检查清单

## 20.1 系统安全

- [ ] Linux 系统已更新。
- [ ] SSH 公钥登录正常。
- [ ] 已禁用不必要的远程登录方式。
- [ ] SSH 来源已限制。
- [ ] 系统时间同步正常。
- [ ] 防火墙已启用。
- [ ] 不必要端口已关闭。
- [ ] 管理用户权限已检查。

## 20.2 Docker 安全

- [ ] Docker 使用受信任的软件源。
- [ ] Docker Compose 版本已确认。
- [ ] 镜像版本已固定。
- [ ] 镜像漏洞已扫描。
- [ ] 容器不使用不必要的特权。
- [ ] 容器不挂载 Docker Socket。
- [ ] Secret 不写入镜像。
- [ ] 数据卷权限正确。
- [ ] Docker 日志已轮转。

## 20.3 ModelFlow 安全

- [ ] HTTPS 已启用。
- [ ] 管理员密码安全。
- [ ] ModelFlow API Key 已安全保存。
- [ ] Provider Secret 加密存储。
- [ ] 加密主密钥已备份。
- [ ] JWT 签名密钥已保护。
- [ ] PostgreSQL 不暴露公网。
- [ ] Ollama 不暴露公网。
- [ ] Provider SSRF 防护已启用。
- [ ] 审计日志正常。
- [ ] 预算控制正常。
- [ ] 日志脱敏正常。

## 20.4 数据安全

- [ ] PostgreSQL 数据持久化。
- [ ] 数据库备份正常。
- [ ] 备份已加密。
- [ ] 备份已异地保存。
- [ ] 加密密钥独立备份。
- [ ] 恢复演练已执行。
- [ ] 数据保留策略已配置。
- [ ] 生产 Prompt 日志策略已确认。

---

# 21. 生产环境验收记录模板

每次部署必须生成一份验收记录。

```markdown
# ModelFlow AI Linux 生产部署验收报告

## 1. 基本信息

- 部署日期：
- 部署人员：
- 服务器名称：
- Linux 发行版：
- Linux 版本：
- CPU：
- 内存：
- 磁盘：
- Docker 版本：
- Docker Compose 版本：
- ModelFlow AI 版本：
- Git Commit：
- 镜像 Digest：

## 2. 服务状态

| 服务 | 状态 | 健康检查 | 备注 |
|---|---|---|---|
| PostgreSQL | | | |
| API | | | |
| Worker | | | |
| Nginx | | | |
| Ollama | | | |

## 3. 网络检查

- [ ] HTTPS 可访问
- [ ] HTTP 跳转 HTTPS
- [ ] PostgreSQL 未暴露公网
- [ ] API 内部端口未暴露公网
- [ ] Ollama 未暴露公网
- [ ] 防火墙配置正确

## 4. 业务检查

- [ ] 管理员登录
- [ ] Provider 配置
- [ ] 模型注册
- [ ] 模型连接测试
- [ ] OpenAI 兼容接口调用
- [ ] SSE 流式调用
- [ ] Usage 记录
- [ ] Cost 核算
- [ ] Budget 结算
- [ ] 审计记录

## 5. 数据安全

- [ ] PostgreSQL 备份
- [ ] Secret 独立保护
- [ ] 加密主密钥备份
- [ ] 备份文件校验
- [ ] 数据恢复演练

## 6. 部署结论

- 部署结果：
- 未通过项目：
- 风险说明：
- 后续整改任务：
- 验收人员：
```

---

# 22. AI 编程工具实施任务拆分

本章节用于指导 AI 编程工具完善项目部署能力。

## 22.1 任务清单

| 任务编号 | 任务名称 | 优先级 | 主要交付物 |
|---|---|---|---|
| LINUX-001 | Linux 环境检查脚本 | P0 | check-environment.sh |
| LINUX-002 | Docker 安装辅助脚本 | P1 | install-docker.sh |
| LINUX-003 | 部署目录初始化 | P0 | init-directory.sh |
| LINUX-004 | Secret 生成工具 | P0 | generate-secrets.sh |
| LINUX-005 | 生产配置模板 | P0 | .env.production.example |
| LINUX-006 | Compose 配置检查 | P0 | validate-compose.sh |
| LINUX-007 | 部署脚本 | P0 | deploy.sh |
| LINUX-008 | 数据库迁移入口 | P0 | migration CLI |
| LINUX-009 | 健康检查脚本 | P0 | health-check.sh |
| LINUX-010 | 数据库备份脚本 | P0 | backup.sh |
| LINUX-011 | 数据库恢复脚本 | P0 | restore.sh |
| LINUX-012 | 证书检查脚本 | P1 | check-cert.sh |
| LINUX-013 | 证书续期部署脚本 | P1 | renew-cert.sh |
| LINUX-014 | 升级脚本 | P0 | upgrade.sh |
| LINUX-015 | 应用回滚脚本 | P0 | rollback.sh |
| LINUX-016 | 部署验收报告 | P1 | deployment-report |
| LINUX-017 | 日志和资源检查 | P1 | diagnostics.sh |
| LINUX-018 | 自动化部署测试 | P0 | deployment tests |

## 22.2 开发实施要求

AI 编程工具执行时：

1. 先检查当前仓库。
2. 读取 MF-12-001 和本文档。
3. 检查实际 Compose 文件。
4. 检查真实 API 启动参数。
5. 检查 Worker 启动参数。
6. 检查数据库迁移工具。
7. 检查健康检查接口。
8. 检查 Secret 文件读取能力。
9. 检查备份和恢复流程。
10. 不得臆造不存在的命令。
11. 不得为了让脚本通过而跳过关键检查。
12. 不得在脚本中输出密钥。
13. 不得在生产环境自动删除 Volume。
14. 所有破坏性操作必须二次确认。
15. 所有失败必须返回非零状态。
16. 所有操作应输出清晰日志。

## 22.3 AI 编程工具执行提示词

```text
你现在负责 ModelFlow AI 的 Linux 生产部署实施模块。

请严格依据：

1. MF-12-001-Docker Compose 部署架构、服务编排与生产部署详细设计说明书-V1.0.md
2. MF-12-002-Linux 服务器安装、初始化配置与生产环境部署实施手册-V1.0.md

目标：
让 ModelFlow AI 可以在 Ubuntu Server LTS 上通过 Docker Compose 完成可重复的生产部署。

技术栈：
- Go
- Vue 3 + TypeScript
- PostgreSQL
- Docker Engine
- Docker Compose V2
- Nginx
- 可选 Ollama

执行步骤：

第一步：检查仓库

检查：
- 当前目录结构。
- Dockerfile。
- Compose 文件。
- Go API 启动入口。
- Worker 启动入口。
- 数据库迁移工具。
- 健康检查接口。
- Secret Manager。
- Nginx 配置。

输出真实目录和实现情况，不允许猜测。

第二步：实现环境检查

创建 Linux 环境检查脚本，检查：
- Linux 版本。
- CPU 架构。
- 内存。
- 磁盘。
- Docker。
- Docker Compose。
- 网络连通性。
- 端口占用。
- 系统时间。

第三步：实现生产配置

完成：
- .env.production.example。
- Secret 文件读取。
- 配置合法性检查。
- 配置缺失时快速失败。
- Secret 日志脱敏。

第四步：实现部署脚本

要求：
- 检查 Compose 配置。
- 拉取固定版本镜像。
- 启动 PostgreSQL。
- 等待数据库健康。
- 备份数据库。
- 执行数据库迁移。
- 启动 API。
- 启动 Worker。
- 启动 Nginx。
- 执行健康检查。
- 输出部署结果。

第五步：实现 HTTPS

完成：
- Nginx HTTPS 配置。
- 证书只读挂载。
- HTTP 跳转 HTTPS。
- SSE 禁用响应缓冲。
- 证书检查。
- 证书续期后的 Nginx Reload。

第六步：实现数据保护

完成：
- PostgreSQL 备份。
- 备份校验。
- 数据恢复。
- Secret 恢复说明。
- 数据保留策略。
- 备份文件访问控制。

第七步：实现升级和回滚

要求：
- 记录当前版本。
- 记录镜像 Digest。
- 升级前自动备份。
- 检查数据库迁移兼容性。
- 应用回滚与数据库恢复分离。
- 不自动执行破坏性数据库回滚。
- 不删除业务 Volume。

第八步：执行测试

至少测试：
- 全新部署。
- 重复部署。
- API 重启。
- Worker 重启。
- PostgreSQL 重启。
- 数据持久化。
- HTTPS。
- SSE。
- 数据库备份。
- 数据库恢复。
- 应用升级。
- 应用回滚。
- Secret 泄漏检查。

交付要求：

- 所有实际修改的文件。
- 所有新增脚本。
- 每个脚本的使用方法。
- 实际执行命令。
- 自动化测试结果。
- 部署验收报告。
- 未完成事项。
- 风险清单。

不允许仅生成文档，必须尽可能实际创建文件并执行测试。

如果当前开发环境没有 Linux 或 Docker，必须明确区分静态检查与真实部署测试，不得伪造通过结果。
```

---

# 23. 部署完成定义

Linux 生产部署只有满足以下条件，才可以正式交付：

1. Linux 服务器环境符合最低要求。
2. Docker Engine 安装和运行正常。
3. Docker Compose 正常工作。
4. 生产部署目录和权限正确。
5. 环境变量和 Secret 配置正确。
6. PostgreSQL 正常运行且数据持久化。
7. 数据库迁移成功。
8. API、Worker、Nginx 全部健康。
9. HTTPS 证书有效。
10. HTTP 自动跳转 HTTPS。
11. PostgreSQL、API 和 Ollama 不暴露公网。
12. 管理员可以正常登录。
13. Provider 配置和模型调用成功。
14. OpenAI 兼容 API 调用成功。
15. SSE 流式调用正常。
16. Usage、Cost 和 Budget 记录正常。
17. Provider Secret 未泄漏。
18. 数据库备份成功。
19. 数据库恢复演练成功。
20. 升级和应用回滚方案经过验证。
21. 日志和监控正常。
22. 防火墙规则正确。
23. 部署验收报告完整。

---

# 24. 文档变更记录

| 版本 | 日期 | 变更说明 |
|---|---|---|
| V1.0 | 2026-11-17 | 初始版本，定义 Linux 服务器安装、Docker 环境初始化、生产部署、HTTPS、安全、备份恢复和运维流程 |

---

# 25. 后续部署文档建议

建议后续按照以下顺序继续完善：

1. `MF-12-003-Windows 安装、初始化配置与生产部署实施手册-V1.0.md`
2. `MF-12-004-Docker 镜像构建、版本发布与镜像仓库管理设计说明书-V1.0.md`
3. `MF-12-005-系统升级、数据库迁移与版本回滚详细设计说明书-V1.0.md`
4. `MF-12-006-数据库备份、恢复与灾难恢复实施手册-V1.0.md`
5. `MF-12-007-Ollama 本地模型部署、GPU 配置与资源管理实施手册-V1.0.md`


---

# 附录 A：P2-6 灾备增强 —— WAL 归档 / PITR 与初始化脚本（2026-11-25）

> 本附录落地正文第 "备份恢复" 章中列为"二期"的 WAL/PITR 能力，并补全 phase-10 未勾选项 #003（独立 Linux init 脚本）。所有脚本位于 `scripts/`，compose 覆盖位于 `deployments/`。

## A.1 组件清单

| 文件 | 作用 |
|---|---|
| `deployments/compose.wal-archive.yml` | 可选 compose 覆盖：开启 postgres `archive_mode`，`archive_command` 调用挂载的 `wal-archive.sh`，WAL 归档到宿主 `./wal-archive` |
| `scripts/wal-archive.sh` | `archive_command` 宿主/容器内包装器：复制 WAL 段到归档目录、原子写、幂等、按天清理 |
| `scripts/make-basebackup.sh` | 在线基础备份（`pg_basebackup -X stream`），产出可直接用于 PITR 的目录 + sha256 清单 |
| `scripts/pitr-restore.sh` | 基于基础备份 + WAL 归档恢复到指定时间点/XID/LSN，产出**独立端口的临时实例**，不覆盖生产 |
| `scripts/init-linux.sh` | 幂等 Linux 初始化（packages/user/dirs/firewall/docker/verify），支持 `--dry-run` 与 `--step` |

## A.2 开启 WAL 归档

```bash
# 叠加在基础 compose 之上
docker compose -f deployments/docker-compose.yml \
  -f deployments/compose.wal-archive.yml up -d

# 调整保留窗口（默认 7 天）
MF_WAL_KEEP_DAYS=14 docker compose ... up -d
```

验证归档生效：

```bash
docker exec modelflow-postgres psql -U modelflow -d modelflow -c \
  "SHOW archive_mode; SHOW archive_command;"
# 产生一次 WAL 切换后应有归档文件：
docker exec modelflow-postgres psql -U modelflow -d modelflow -c "SELECT pg_switch_wal();"
ls -l wal-archive/ | head
```

## A.3 基础备份（PITR 基线）

```bash
# 每日一次（建议 crontab）
bash scripts/make-basebackup.sh /opt/modelflow/backups/base
# 产物：base-YYYYMMDD-HHMM/（数据目录）+ base-YYYYMMDD-HHMM.sha256（清单）
```

保留最近 `MF_BASEBACKUP_KEEP`（默认 3）份。**PITR 可恢复的最早时间点 = 最早仍保留的基线备份时间。**

## A.4 时间点恢复演练

```bash
bash scripts/pitr-restore.sh \
  /opt/modelflow/backups/base/base-20261125-0300 \
  /opt/modelflow/wal-archive \
  /opt/modelflow/pitr-test \
  --target "2026-11-25 14:00:00+08" --port 55432
```

脚本会：复制基础备份 → 追加 `restore_command`/`recovery_target_*` → 建 `recovery.signal` → 在独立端口启动 → 抽查关键表行数。验证后手动停止该实例；**脚本绝不自动替换生产数据目录**。

也可用 `--target-xid <xid>` 或 `--target-lsn <lsn>` 精确恢复。

## A.5 初始化脚本

```bash
sudo bash scripts/init-linux.sh --dry-run          # 先看将执行的动作
sudo bash scripts/init-linux.sh --all              # 全量初始化（幂等）
sudo bash scripts/init-linux.sh --step dirs        # 仅某一步
```

- 涉及 sshd/firewall 的破坏性变更**只提示不自动改**，避免覆盖运维既有策略。
- Docker 安装只检测不自动装（避免外网依赖），按正文 Docker 章节手动安装。

## A.6 与正文的差异说明

正文第 "增量或 WAL 归档根据 RPO 需求"、"WAL/PITR 按详设属二期" 的表述，自 P2-6 起由本附录取代：WAL 归档与 PITR 脚本已交付，但仍需运维按 A.2/A.3 配置并定期演练验证 RPO/RTO。对象存储备份仍属可选项，未纳入本轮。
