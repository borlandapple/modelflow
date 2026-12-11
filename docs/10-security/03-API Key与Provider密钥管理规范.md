# MF-10-004-Provider API Key、Secret 加密存储与密钥轮换详细设计说明书

**文档编号：** MF-10-004  
**文档名称：** Provider API Key、Secret 加密存储与密钥轮换详细设计说明书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**文档分类：** 系统安全 / 密钥管理  
**适用阶段：** 第一阶段 MVP 至正式生产版本  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL + Docker Compose  
**部署环境：** Linux Docker、Windows  
**文档状态：** 开发实施基线

---

## 1. 文档目标

### 1.1 编写目的

ModelFlow AI 作为统一 AI 模型接入与调用管理平台，需要保存多个 Provider 的 API Key、访问 Token、认证凭证及其他敏感配置。

支持的 Provider 包括：

- OpenAI。
- DeepSeek。
- Ollama。
- OpenAI Compatible Provider。
- 后续扩展的其他模型服务商。

其中，云端 Provider 通常需要 API Key 或其他认证凭证。本地 Ollama 通常不要求 API Key，但用户也可能配置反向代理认证、访问令牌或其他自定义凭证。

这些凭证一旦泄露，可能导致：

- 未授权模型调用。
- Provider 账户费用损失。
- 用户数据泄露。
- 模型服务被滥用。
- 账户被封禁。
- 企业业务系统受到影响。

因此，ModelFlow AI 必须建立完整的 Secret 生命周期管理机制。

本文档定义：

1. Provider Secret 数据结构。
2. Secret 加密存储方案。
3. 主密钥与数据密钥管理。
4. Secret 读取和解密权限。
5. Secret 创建、修改、轮换和撤销。
6. 主密钥轮换和历史数据重新加密。
7. Secret 泄露检测与应急处置。
8. Linux Docker 和 Windows 部署密钥保护。
9. 前后端 Secret 交互规范。
10. 测试与安全验收标准。

### 1.2 核心设计目标

| 目标 | 设计要求 |
|---|---|
| 安全存储 | 数据库不保存明文 Provider Secret |
| 强加密 | 使用经过验证的 AEAD 加密算法 |
| 密钥分层 | 主密钥与业务 Secret 分离 |
| 最小权限 | 只有必要的后端组件可以解密 |
| 不可回显 | API 和前端不返回完整 Secret |
| 可轮换 | 支持单个 Provider Secret 轮换 |
| 可迁移 | 支持主密钥轮换和历史密文重新加密 |
| 可审计 | 所有敏感操作均有审计记录 |
| 可恢复 | 密钥丢失时有明确恢复和重新配置策略 |
| 跨平台 | Linux Docker 与 Windows 均可部署 |

### 1.3 安全原则

必须遵守：

1. Provider Secret 只能在服务端加密和解密。
2. 数据库禁止保存明文 Secret。
3. Secret 不允许出现在普通 API 响应中。
4. Secret 不允许写入日志、Trace、异常堆栈和监控标签。
5. 不允许使用用户密码、JWT Secret 或普通配置字符串直接充当加密密钥。
6. 不允许将加密密钥与密文存储在同一数据库中。
7. 不允许通过 Base64、简单编码或哈希代替加密。
8. 所有加密操作必须使用唯一随机 Nonce。
9. 密文必须绑定用途、Tenant、记录 ID 等上下文，防止密文被跨记录替换。
10. 密钥轮换必须支持失败恢复，不能在轮换过程中造成全部 Provider 凭证不可用。
11. Secret 解密只允许发生在真正需要调用 Provider 的后端流程中。
12. 已泄露的上游 API Key 必须在 Provider 侧撤销，仅在 ModelFlow AI 内删除记录并不能使其失效。

---

## 2. Secret 管理总体架构

### 2.1 整体架构

```text
┌───────────────────────────────────────────────┐
│                 Vue Frontend                  │
│                                               │
│  Secret 输入 / 更新 / 状态展示 / 轮换操作     │
│  不接收、不保存、不展示完整历史 Secret        │
└───────────────────────┬───────────────────────┘
                        │ HTTPS
                        ▼
┌───────────────────────────────────────────────┐
│                  API Gateway                  │
│                                               │
│  Authentication / RBAC / Tenant Isolation     │
└───────────────────────┬───────────────────────┘
                        │
                        ▼
┌───────────────────────────────────────────────┐
│                Secret Manager                 │
│                                               │
│  Create / Encrypt / Decrypt / Rotate / Revoke │
│  Secret Version / Audit / Key Metadata        │
└───────────────┬───────────────────┬───────────┘
                │                   │
                ▼                   ▼
┌────────────────────────┐  ┌───────────────────┐
│   Encryption Service   │  │   Key Provider    │
│                        │  │                   │
│ AES-256-GCM            │  │ Linux Secret      │
│ Nonce Management       │  │ Windows DPAPI     │
│ AAD Binding            │  │ KMS / HSM         │
└────────────┬───────────┘  └───────────────────┘
             │
             ▼
┌───────────────────────────────────────────────┐
│                  PostgreSQL                   │
│                                               │
│  Encrypted Secret / Key Version / Metadata    │
│  No Plaintext Secret / No Master Key          │
└───────────────────────┬───────────────────────┘
                        │
                        ▼
┌───────────────────────────────────────────────┐
│              Provider Adapter                 │
│                                               │
│  按需获取 Secret → 认证请求 → 调用上游服务    │
└───────────────────────────────────────────────┘
```

### 2.2 模块职责

| 模块 | 职责 | 不负责 |
|---|---|---|
| Secret Manager | Secret 生命周期管理 | Provider 请求执行 |
| Encryption Service | 加密、解密、密文校验 | 权限管理 |
| Key Provider | 提供主密钥或密钥解密能力 | Secret 业务管理 |
| Secret Repository | 保存密文和元数据 | 保存明文 |
| Provider Adapter | 使用已授权的 Secret 调用上游 | 保存长期明文凭证 |
| Auth/RBAC | 控制谁能创建、更新、轮换 Secret | 加密算法实现 |
| Audit | 记录敏感操作 | 保存 Secret 内容 |
| Frontend | 提交 Secret、显示状态 | 解密或回显 Secret |

### 2.3 核心设计决策

第一阶段采用：

- 数据加密算法：AES-256-GCM。
- 加密密钥管理：Envelope Encryption。
- 数据密钥：DEK。
- 主密钥：KEK。
- 数据库存储：密文、Nonce、Wrapped DEK、Key ID、版本信息。
- Linux Docker：外部主密钥文件或受控 Secret 挂载。
- Windows：Windows DPAPI 保护本地密钥材料。
- 生产扩展：KMS/HSM。
- Secret 更新：创建新版本，不覆盖历史审计记录。
- Secret 展示：只展示状态、更新时间和脱敏标识，不回显完整内容。

---

## 3. Secret 数据分类

### 3.1 需要加密存储的数据

| 数据类型 | 是否加密 | 说明 |
|---|---|---|
| OpenAI API Key | 是 | Provider 认证凭证 |
| DeepSeek API Key | 是 | Provider 认证凭证 |
| OpenAI Compatible API Key | 是 | 自定义 Provider 凭证 |
| Ollama Access Token | 是 | 如果配置了认证 |
| OAuth Refresh Token | 是 | 未来扩展 |
| Provider Client Secret | 是 | OAuth 等认证方式 |
| Provider 私钥 | 是 | 如未来支持证书认证 |
| Webhook Secret | 是 | 用于签名验证 |
| 自定义认证 Header | 是 | 可能包含敏感值 |
| Proxy Authentication | 是 | 代理认证凭证 |

### 3.2 不需要使用可逆加密的数据

以下内容通常不需要保存明文或可逆密文：

| 数据 | 建议处理 |
|---|---|
| API Key 的展示前缀 | 可以保存 |
| Secret 创建时间 | 普通字段 |
| Secret 最后更新时间 | 普通字段 |
| Secret 最后使用时间 | 普通字段 |
| Secret 状态 | 普通字段 |
| Secret 版本号 | 普通字段 |
| Secret Hash | 仅在确有校验需求时使用 |

注意：Provider Secret 需要被后端重新读取并用于上游认证，因此不能只保存 Hash。应使用可逆加密，并严格限制解密权限。

### 3.3 Secret 与普通配置分离

Provider 配置示例：

```json
{
  "provider_id": "uuid",
  "name": "DeepSeek",
  "base_url": "https://api.deepseek.com",
  "auth_type": "bearer",
  "secret_ref": "secret_uuid",
  "timeout_seconds": 60,
  "status": "active"
}
```

其中：

- `base_url` 属于普通配置，但仍需 SSRF 防护。
- `auth_type` 属于普通配置。
- `secret_ref` 仅引用 Secret 记录。
- API Key 的真实内容只保存在 Secret Manager 加密存储中。

禁止：

```json
{
  "provider_id": "uuid",
  "api_key": "sk-xxxxxxxx"
}
```

直接将 API Key 写入 Provider 普通配置 JSON。

---

## 4. 加密方案设计

### 4.1 为什么采用 Envelope Encryption

如果直接使用一个固定主密钥加密所有 Provider Secret，会产生以下问题：

- 主密钥泄露后，全部 Secret 都可能被解密。
- 更换主密钥需要重新加密全部数据。
- 不同租户和不同 Secret 之间缺少独立密钥边界。
- 密钥管理和业务数据耦合。

因此采用 Envelope Encryption（信封加密）。

基本过程：

```text
生成随机 DEK
    ↓
使用 DEK 加密 Provider Secret
    ↓
使用 KEK 加密 DEK
    ↓
数据库保存：
  Secret Ciphertext
  Nonce
  Wrapped DEK
  KEK ID
  Algorithm Version
```

解密时：

```text
读取密文与 Wrapped DEK
    ↓
Key Provider 获取对应 KEK
    ↓
解密 Wrapped DEK
    ↓
使用 DEK 解密 Secret
    ↓
在受控内存中短暂使用
    ↓
尽可能清理临时明文
```

### 4.2 加密算法

第一阶段采用：

```text
AES-256-GCM
```

参数：

| 参数 | 建议值 |
|---|---|
| 算法 | AES-256-GCM |
| 密钥长度 | 256 bit |
| Nonce 长度 | 96 bit |
| Authentication Tag | 128 bit |
| DEK 生成 | crypto/rand |
| Nonce 生成 | crypto/rand |
| AAD | Secret 元数据绑定 |
| 数据格式 | Versioned Cipher Envelope |

AES-GCM 同时提供机密性和完整性校验。

不得自行实现 AES、GCM 或其他密码算法。

Go 实现应使用：

```go
crypto/aes
crypto/cipher
crypto/rand
```

### 4.3 DEK 生成

每个 Secret 版本默认生成一个独立的随机 DEK。

```go
func GenerateDEK() ([]byte, error) {
    key := make([]byte, 32)

    if _, err := rand.Read(key); err != nil {
        return nil, err
    }

    return key, nil
}
```

要求：

- 必须使用 `crypto/rand`。
- 不得使用 `math/rand`。
- 不得根据时间、UUID 或用户输入派生 DEK。
- 不得复用不同 Secret 版本的 DEK。
- DEK 不得写入日志。
- DEK 不得持久化明文。

### 4.4 Nonce 生成

```go
func GenerateNonce() ([]byte, error) {
    nonce := make([]byte, 12)

    if _, err := rand.Read(nonce); err != nil {
        return nil, err
    }

    return nonce, nil
}
```

必须保证：

- 同一个 AES-GCM 密钥下不得重复使用 Nonce。
- 每次加密生成新 Nonce。
- Nonce 随密文一起保存。
- 解密时使用保存的 Nonce。
- 不允许在加密失败后重复使用相同 DEK 和 Nonce 重新加密不同明文。

本方案每个 Secret 版本使用独立 DEK，并且每个版本只执行一次数据加密，有助于降低 Nonce 重用风险。

### 4.5 AAD 设计

AAD（Additional Authenticated Data）用于绑定密文与业务元数据。

建议格式：

```text
modelflow:
  tenant_id:
  provider_id:
  secret_id:
  secret_version:
  secret_type:
  algorithm_version:
```

示例：

```text
modelflow:v1:tenant-uuid:provider-uuid:secret-uuid:3:provider_api_key:1
```

加密和解密必须使用完全相同的 AAD。

这样可以防止：

- 把 Tenant A 的密文替换到 Tenant B。
- 把 Provider A 的密文替换到 Provider B。
- 把一个 Secret 版本的密文替换到另一个版本。
- 把 API Key 密文当成其他用途的凭证解密。

AAD 不是权限检查的替代品。解密前仍然必须检查 Tenant 和 Secret 访问权限。

### 4.6 DEK 加密

DEK 使用 KEK 加密。

第一阶段可采用：

```text
AES-256-GCM KEK Wrapping
```

如果未来接入 KMS/HSM，应通过统一接口实现 KEK 加解密，而不是修改业务 Secret 存储结构。

KEK Wrapping 同样必须使用独立 Nonce 和 AAD。

建议 Wrapped DEK 的 AAD 至少包含：

```text
modelflow:dek:v1:{secret_id}:{secret_version}:{kek_id}
```

### 4.7 加密数据结构

```go
type EncryptedSecret struct {
    Algorithm       string
    AlgorithmVersion int

    Ciphertext      []byte
    Nonce           []byte

    WrappedDEK      []byte
    DEKNonce        []byte

    KEKID           string

    SecretID        uuid.UUID
    SecretVersion   int64

    CreatedAt       time.Time
}
```

注意：

- `Ciphertext` 不包含明文。
- `WrappedDEK` 是经过 KEK 加密的数据密钥。
- `KEKID` 用于定位主密钥版本。
- 算法版本用于未来迁移。
- 不得只保存密文而不保存算法版本和密钥标识。

---

## 5. 主密钥管理设计

### 5.1 KEK 的作用

KEK（Key Encryption Key）用于加密和解密 DEK。

KEK 不直接用于加密 Provider API Key 原文。

这样可以在 KEK 轮换时重新包装 DEK，而不需要重新加密所有 Provider Secret 的原文。

### 5.2 KEK 生命周期

建议支持：

```text
created
  ↓
active
  ↓
decrypt_only
  ↓
retired
  ↓
destroyed
```

状态说明：

| 状态 | 是否允许加密 | 是否允许解密 |
|---|---|---|
| created | 否 | 否 |
| active | 是 | 是 |
| decrypt_only | 否 | 是 |
| retired | 否 | 默认否，需明确策略 |
| destroyed | 否 | 否 |

历史 KEK 在所有相关 DEK 完成重新包装之前，不能销毁。

### 5.3 KEK 标识

建议格式：

```text
modelflow-kek-v1
modelflow-kek-v2
modelflow-kek-v3
```

Key ID 必须唯一。

数据库只保存 Key ID 和元数据，不保存 KEK 明文。

### 5.4 主密钥存储方式

不同部署环境采用不同的 Key Provider。

| 部署环境 | 推荐方案 |
|---|---|
| Linux Docker 单机 | 外部只读密钥文件或 Docker Secret |
| Linux Docker Swarm | Docker Secret |
| Windows 单机 | DPAPI 保护的密钥材料 |
| 企业生产环境 | KMS / HSM |
| 云端托管部署 | 云厂商 KMS |
| 开发环境 | 独立开发密钥文件 |

不要将主密钥写入：

- Git 仓库。
- Docker 镜像。
- Dockerfile。
- `docker-compose.yml` 明文。
- 数据库。
- 普通应用日志。
- 前端构建产物。
- `.env.example`。

`.env.example` 只能包含变量名称和占位说明，不能包含真实密钥。

### 5.5 Linux Docker 密钥文件

建议目录：

```text
/opt/modelflow/
├── docker-compose.yml
├── .env
├── config/
│   └── app.yaml
├── secrets/
│   └── modelflow-kek-v1
└── data/
```

密钥文件权限：

```bash
sudo chown root:root /opt/modelflow/secrets/modelflow-kek-v1
sudo chmod 0400 /opt/modelflow/secrets/modelflow-kek-v1
```

如果应用容器使用非 root 用户，应通过受控组权限或 Docker Secret 授予只读访问，不要简单地将所有密钥文件设置为全局可读。

Docker Compose 示例：

```yaml
services:
  modelflow:
    image: modelflow:latest
    user: "10001:10001"
    environment:
      MODelfLOW_KEY_PROVIDER: "file"
      MODelfLOW_KEK_ID: "modelflow-kek-v1"
      MODelfLOW_KEK_FILE: "/run/secrets/modelflow-kek-v1"
    secrets:
      - modelflow-kek-v1

secrets:
  modelflow-kek-v1:
    file: ./secrets/modelflow-kek-v1
```

正式实现时应统一环境变量命名，建议采用：

```text
MODELFLOW_KEY_PROVIDER
MODELFLOW_KEK_ID
MODELFLOW_KEK_FILE
```

注意：

- Docker Compose 的 file-backed Secret 在不同部署模式下的保护能力不同。
- 普通 Compose 文件引用宿主机文件，并不等同于 Swarm Secret 的加密分发。
- 宿主机文件权限、备份权限和管理员权限仍然决定安全性。
- 不能把主密钥文件放在容器镜像内部。
- 不允许通过 `docker inspect` 直接看到密钥明文。

### 5.6 Linux 启动检查

应用启动时必须检查：

1. Key Provider 是否可用。
2. 当前 KEK ID 是否存在。
3. KEK 长度和格式是否合法。
4. 是否能执行加密和解密自检。
5. 数据库中是否存在无法识别的 KEK ID。
6. 是否有正在使用的历史 KEK。
7. 当前密钥文件权限是否符合部署策略。

密钥缺失时：

- 不得自动生成新密钥覆盖旧密钥。
- 不得将密文解密失败当作空 Secret。
- 不得自动重建密钥后继续运行。
- 应进入安全失败状态。
- 明确输出密钥缺失或不匹配的错误，但不能输出密钥内容。

### 5.7 Windows DPAPI

Windows 部署可以使用 Windows DPAPI 保护本地 KEK 材料。

建议：

- 使用 `CryptProtectData` 保护 KEK。
- 使用 `CryptUnprotectData` 在服务运行时读取。
- 默认使用当前服务账户上下文。
- 限制服务账户对密钥文件的访问。
- 密钥文件存储在应用数据目录之外或受限目录内。
- 备份和恢复必须考虑 DPAPI 依赖的 Windows 用户或机器环境。

注意：

DPAPI 不是通用跨机器密钥备份方案。

如果使用用户级 DPAPI，密钥通常与特定用户上下文相关；使用机器级保护时，同一机器上的其他高权限主体可能具有更大的访问能力。

必须根据实际服务运行身份选择保护方式，并完成：

- 同机器重启恢复测试。
- 服务账户变更测试。
- 系统迁移测试。
- 备份恢复测试。

如果迁移到另一台 Windows 主机，不能假设原 DPAPI 密文可以直接解密。

### 5.8 KMS/HSM 扩展

企业生产部署建议支持 KMS/HSM。

统一接口：

```go
type KeyProvider interface {
    GetActiveKEK(ctx context.Context) (KeyMetadata, error)

    WrapDEK(
        ctx context.Context,
        kekID string,
        dek []byte,
        aad []byte,
    ) ([]byte, []byte, error)

    UnwrapDEK(
        ctx context.Context,
        kekID string,
        wrappedDEK []byte,
        nonce []byte,
        aad []byte,
    ) ([]byte, error)

    HealthCheck(ctx context.Context) error
}
```

实际接口可以根据 KMS 的原生能力进一步调整。

优先使用 KMS 的 Envelope Encryption 能力，不必强制把 KEK 明文导出到 ModelFlow AI。

---

## 6. Secret 数据库设计

### 6.1 表结构规划

建议新增：

```text
provider_secrets
provider_secret_versions
encryption_key_registry
secret_rotation_jobs
secret_access_audit_logs
```

职责：

| 表名 | 职责 |
|---|---|
| provider_secrets | Secret 主记录 |
| provider_secret_versions | Secret 各版本密文 |
| encryption_key_registry | KEK 元数据 |
| secret_rotation_jobs | 轮换任务 |
| secret_access_audit_logs | Secret 访问审计 |

### 6.2 provider_secrets

```sql
CREATE TABLE provider_secrets (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    provider_id UUID NOT NULL,

    name VARCHAR(128) NOT NULL,
    secret_type VARCHAR(64) NOT NULL,

    status VARCHAR(32) NOT NULL DEFAULT 'active',

    current_version BIGINT NOT NULL DEFAULT 1,

    display_hint VARCHAR(32),

    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    rotated_at TIMESTAMPTZ,

    created_by UUID,
    updated_by UUID,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,

    CONSTRAINT uk_provider_secrets_tenant_id
        UNIQUE(tenant_id, id),

    CONSTRAINT fk_provider_secrets_provider
        FOREIGN KEY(tenant_id, provider_id)
        REFERENCES providers(tenant_id, id),

    CONSTRAINT chk_provider_secret_status
        CHECK (
            status IN (
                'active',
                'disabled',
                'rotation_pending',
                'revoked',
                'expired'
            )
        )
);

CREATE INDEX idx_provider_secrets_tenant_provider
ON provider_secrets(tenant_id, provider_id);

CREATE INDEX idx_provider_secrets_status
ON provider_secrets(tenant_id, status);
```

说明：

- `display_hint` 只允许保存非敏感的脱敏提示。
- 不保存完整 Secret。
- `current_version` 指向当前有效版本。
- Secret 删除采用受控软删除或状态变更。
- 历史版本是否保留由安全策略和业务需要决定。

### 6.3 provider_secret_versions

```sql
CREATE TABLE provider_secret_versions (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    secret_id UUID NOT NULL,

    version BIGINT NOT NULL,

    algorithm VARCHAR(64) NOT NULL,
    algorithm_version INTEGER NOT NULL,

    ciphertext BYTEA NOT NULL,
    nonce BYTEA NOT NULL,

    wrapped_dek BYTEA NOT NULL,
    dek_nonce BYTEA NOT NULL,

    kek_id VARCHAR(128) NOT NULL,

    aad_version INTEGER NOT NULL DEFAULT 1,

    status VARCHAR(32) NOT NULL DEFAULT 'active',

    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    retired_at TIMESTAMPTZ,

    CONSTRAINT uk_provider_secret_version
        UNIQUE(tenant_id, secret_id, version),

    CONSTRAINT fk_provider_secret_version
        FOREIGN KEY(tenant_id, secret_id)
        REFERENCES provider_secrets(tenant_id, id)
);

CREATE INDEX idx_secret_versions_kek
ON provider_secret_versions(kek_id);

CREATE INDEX idx_secret_versions_secret
ON provider_secret_versions(tenant_id, secret_id, version DESC);
```

密文表中不允许出现明文 Secret 字段。

### 6.4 encryption_key_registry

```sql
CREATE TABLE encryption_key_registry (
    id UUID PRIMARY KEY,

    kek_id VARCHAR(128) NOT NULL UNIQUE,

    provider_type VARCHAR(32) NOT NULL,

    algorithm VARCHAR(64) NOT NULL,

    status VARCHAR(32) NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    activated_at TIMESTAMPTZ,
    decrypt_only_at TIMESTAMPTZ,
    retired_at TIMESTAMPTZ,
    destroyed_at TIMESTAMPTZ,

    description TEXT
);
```

该表只保存元数据，不保存 KEK 明文。

如果使用 KMS，`provider_type` 可以表示：

- file。
- dpapi。
- aws_kms。
- azure_key_vault。
- gcp_kms。
- hsm。

### 6.5 secret_rotation_jobs

```sql
CREATE TABLE secret_rotation_jobs (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,

    secret_id UUID,
    rotation_type VARCHAR(32) NOT NULL,

    source_kek_id VARCHAR(128),
    target_kek_id VARCHAR(128),

    status VARCHAR(32) NOT NULL,

    total_count BIGINT NOT NULL DEFAULT 0,
    completed_count BIGINT NOT NULL DEFAULT 0,
    failed_count BIGINT NOT NULL DEFAULT 0,

    last_error_code VARCHAR(128),

    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,

    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_secret_rotation_status
ON secret_rotation_jobs(status, created_at);
```

支持两种轮换：

- `secret_rotation`：上游 Provider API Key 本身发生变化。
- `kek_rotation`：ModelFlow AI 内部加密主密钥发生变化。

这两种操作不能混为一谈。

### 6.6 数据库 RLS

以下表均属于 Tenant 业务数据：

- `provider_secrets`
- `provider_secret_versions`
- `secret_rotation_jobs`
- `secret_access_audit_logs`

必须启用 RLS。

示例：

```sql
ALTER TABLE provider_secrets ENABLE ROW LEVEL SECURITY;
ALTER TABLE provider_secrets FORCE ROW LEVEL SECURITY;

CREATE POLICY provider_secrets_tenant_policy
ON provider_secrets
USING (
    tenant_id =
    NULLIF(
        current_setting('app.current_tenant_id', true),
        ''
    )::uuid
)
WITH CHECK (
    tenant_id =
    NULLIF(
        current_setting('app.current_tenant_id', true),
        ''
    )::uuid
);
```

其余租户表采用相同的隔离原则。

---

## 7. Secret Manager 接口设计

### 7.1 核心接口

```go
type SecretManager interface {
    CreateSecret(
        ctx context.Context,
        req CreateSecretRequest,
    ) (*SecretMetadata, error)

    UpdateSecret(
        ctx context.Context,
        req UpdateSecretRequest,
    ) (*SecretMetadata, error)

    GetSecretForProvider(
        ctx context.Context,
        secretID uuid.UUID,
    ) (*SecretHandle, error)

    RotateSecret(
        ctx context.Context,
        req RotateSecretRequest,
    ) (*SecretMetadata, error)

    RevokeSecret(
        ctx context.Context,
        secretID uuid.UUID,
    ) error

    DeleteSecret(
        ctx context.Context,
        secretID uuid.UUID,
    ) error

    GetSecretStatus(
        ctx context.Context,
        secretID uuid.UUID,
    ) (*SecretMetadata, error)
}
```

### 7.2 Secret Metadata

```go
type SecretMetadata struct {
    ID            uuid.UUID
    TenantID      uuid.UUID
    ProviderID    uuid.UUID

    Name          string
    SecretType    string

    Status        string
    CurrentVersion int64

    DisplayHint   string

    CreatedAt     time.Time
    UpdatedAt     time.Time
    LastUsedAt    *time.Time
    ExpiresAt     *time.Time
}
```

Metadata 不包含明文 Secret、DEK、KEK。

### 7.3 Secret Handle

Provider Adapter 不应该直接接触数据库密文，也不应该获得长期保存的 Secret。

建议：

```go
type SecretHandle interface {
    WithValue(
        ctx context.Context,
        fn func([]byte) error,
    ) error
}
```

使用示例：

```go
err := handle.WithValue(ctx, func(secret []byte) error {
    req.Header.Set(
        "Authorization",
        "Bearer "+string(secret),
    )

    return providerClient.Do(req)
})
```

这是接口层面的示意。实际实现必须注意：

- 不要把 Secret 转换成长期保存的字符串。
- 不要在闭包外缓存 Secret。
- 不要在错误中输出 Header。
- 不要将 Secret 写入请求调试日志。
- 使用后尽可能清理可控的临时字节缓冲区。

Go 的字符串不可变，且运行时可能复制内存，因此不能承诺绝对清除所有内存副本。应尽量缩短明文存活时间，并限制进程调试和内存转储权限。

### 7.4 解密权限边界

只有以下服务流程允许申请解密：

- Provider Adapter 调用上游服务。
- Provider 连接测试。
- Secret 安全验证任务。
- 经过授权的密钥迁移任务。

禁止：

- 普通 Provider 列表 API 解密 Secret。
- Dashboard 解密 Secret。
- 日志服务解密 Secret。
- 普通 Worker 任意读取所有 Secret。
- 前端请求直接调用解密接口。

Secret Manager 必须验证：

1. 当前请求主体。
2. Tenant Context。
3. Secret 所属 Provider。
4. Secret 状态。
5. 调用目的。
6. 是否允许当前 Provider Adapter 使用。
7. 是否存在有效的 Key Provider。

---

## 8. Secret 创建流程

### 8.1 创建流程

```text
用户输入 Provider API Key
    ↓
HTTPS 提交
    ↓
Authentication
    ↓
RBAC: provider:create / provider_secret:create
    ↓
Tenant Context 检查
    ↓
校验 Provider 归属
    ↓
Secret Manager
    ↓
生成 DEK
    ↓
AES-256-GCM 加密 Secret
    ↓
使用 KEK 包装 DEK
    ↓
保存密文和元数据
    ↓
记录审计
    ↓
返回 Secret Metadata
```

### 8.2 创建请求

```http
POST /api/v1/providers/{provider_id}/secrets
```

请求：

```json
{
  "name": "production-api-key",
  "secret_type": "provider_api_key",
  "value": "sk-xxxxxxxxxxxxxxxx",
  "expires_at": null
}
```

注意：

- `value` 只在 HTTPS 请求过程中短暂存在。
- 不允许写入普通请求日志。
- 不允许将请求体记录到 APM。
- 不允许在异常响应中返回请求体。
- 服务端加密完成后应尽可能释放明文缓冲区。

### 8.3 返回响应

```json
{
  "id": "uuid",
  "provider_id": "uuid",
  "name": "production-api-key",
  "secret_type": "provider_api_key",
  "status": "active",
  "current_version": 1,
  "display_hint": "sk-****abcd",
  "created_at": "2026-11-16T08:00:00Z"
}
```

注意：

`display_hint` 仅是创建时生成的脱敏展示信息，不代表 Secret 可被恢复。

建议只显示有限长度的前缀或后缀，具体策略应考虑不同 Provider 的 Key 格式。对于格式不明确或熵不足的凭证，直接显示 `已配置`，不要强制截取。

---

## 9. Secret 更新与轮换设计

> **V1 落地状态（2026-12-01）**：本章 §9.1 A 类「上游 Key 替换」已落地——通过 `PUT /api/v1/providers/{id}` 更新单个 `api_key`（留空表示不修改）。§9.1 B 类 KEK/DEK 分层、§9.4 独立 secrets 端点与 `rotation_mode`、§9.5 轮换状态机、`secret_rotation_jobs` 均为**规划设计，V1 未实现**。多 Key 并发池 / 401-429 自动换 Key 同样不在 V1 范围，书面结论见 `docs/14-ai-development/06-未实现项与后续实现计划.md` F3-2。

### 9.1 两种不同的轮换

必须区分：

**A. Provider API Key 轮换**

例如：

- 用户在 OpenAI 控制台创建新 API Key。
- ModelFlow AI 更新保存的新 Key。
- Provider 侧撤销旧 Key。

这是真正的上游凭证轮换。

**B. KEK 轮换**

例如：

- ModelFlow AI 内部 `modelflow-kek-v1` 更换为 `modelflow-kek-v2`。
- 重新包装历史 DEK。
- Provider 原有 API Key 不变。

两者独立进行。

### 9.2 Provider API Key 轮换流程

```text
用户创建新的上游 API Key
    ↓
提交新 Secret
    ↓
加密新 Secret
    ↓
创建新版本
    ↓
执行 Provider 连接测试
    ↓
测试成功
    ↓
切换 current_version
    ↓
旧版本进入 retired
    ↓
用户在 Provider 官方控制台撤销旧 Key
    ↓
完成轮换
```

### 9.3 是否自动撤销上游旧 Key

第一阶段不自动调用 Provider 的 Key 删除接口。

原因：

- 并非所有 Provider 都支持 API Key 管理接口。
- 用户可能没有对应管理权限。
- 部分服务商无法通过普通 API 查询 Key 状态。
- 自动撤销可能影响其他系统共用的凭证。

因此：

- ModelFlow AI 负责切换本地使用版本。
- 用户负责在 Provider 官方控制台撤销旧凭证。
- 系统提供轮换状态和提醒。
- 只有 Provider 明确支持且用户授权时，未来才考虑自动撤销。

### 9.4 更新接口

```http
PUT /api/v1/providers/{provider_id}/secrets/{secret_id}
```

请求：

```json
{
  "value": "sk-newxxxxxxxxxxxxxxxx",
  "rotation_mode": "validate_before_activate"
}
```

建议默认采用：

```text
validate_before_activate
```

流程：

1. 创建新版本密文。
2. 使用新凭证测试 Provider。
3. 测试成功后切换当前版本。
4. 测试失败时保留旧版本继续使用。
5. 记录轮换失败原因。
6. 不把新旧 Secret 写入日志。

如果 Provider 测试会产生实际费用，应明确记录测试调用的 Usage 和 Cost。

### 9.5 轮换状态机

```text
pending
   ↓
encrypting
   ↓
validating
   ├── failed
   │      ↓
   │   rollback
   │
   └── succeeded
          ↓
       activating
          ↓
        active
          ↓
      old_retired
```

要求：

- 每次轮换必须有唯一任务 ID。
- 轮换必须支持幂等。
- 并发轮换必须通过乐观锁或数据库锁控制。
- 不能在新 Secret 未通过必要验证时直接删除旧版本。
- 切换当前版本必须在数据库事务中完成。
- Provider 测试失败不能影响原有生产调用。
- 上游 API Key 已被撤销的场景，需要明确返回凭证失效状态，不能无限回退到已失效凭证。

---

## 10. KEK 主密钥轮换设计

### 10.1 轮换目标

KEK 轮换的目的包括：

- 定期更新主密钥。
- 应对密钥疑似泄露。
- 满足企业安全策略。
- 更换密钥存储后端。
- 从本地文件迁移到 KMS。

### 10.2 轮换原则

优先使用重新包装 DEK 的方式：

```text
旧 KEK
  ↓
解密 Wrapped DEK
  ↓
获得 DEK
  ↓
新 KEK
  ↓
重新包装 DEK
  ↓
保存新的 Wrapped DEK
```

不需要重新解密 Provider Secret 明文，也不需要重新使用 AES-GCM 加密 Provider Secret 原文。

### 10.3 KEK 轮换步骤

**步骤一：创建新 KEK**

```text
modelflow-kek-v2
```

状态：

```text
created
```

**步骤二：验证新 KEK**

执行：

- 加密自检。
- 解密自检。
- 权限检查。
- Key Provider 可用性检查。

**步骤三：激活新 KEK**

```text
modelflow-kek-v2 = active
modelflow-kek-v1 = decrypt_only
```

之后新建 Secret 使用 v2。

**步骤四：重新包装历史 DEK**

按批次扫描仍在使用旧 KEK 的 Secret 版本：

1. 读取旧 Wrapped DEK。
2. 使用旧 KEK 解密 DEK。
3. 使用新 KEK 重新包装。
4. 保存新 Wrapped DEK 和 KEK ID。
5. 校验新 Wrapped DEK 可正常解密。
6. 提交事务。
7. 记录进度。

**步骤五：验证迁移完整性**

检查：

```text
old_kek_reference_count = 0
```

这里的计数应覆盖所有仍需要保留和解密的 Secret 版本，而不是仅检查当前版本。

**步骤六：停用旧 KEK**

确认：

- 所有需要保留的密文均已迁移。
- 历史备份的恢复策略已处理。
- 不再有正在执行的旧密钥解密任务。
- 恢复演练成功。

然后才能进入旧 KEK 的销毁审批流程。

### 10.4 轮换期间兼容

轮换过程中：

- 新建 Secret 使用新 KEK。
- 历史 Secret 暂时继续使用旧 KEK。
- 解密时根据记录中的 KEK ID 选择密钥。
- 旧 KEK 只允许解密，不允许新加密。
- 不允许将无法解密的历史数据静默标记为空。

### 10.5 批量轮换实现

建议：

- 每批处理 100～500 条记录，具体值通过性能测试确定。
- 使用 PostgreSQL 事务。
- 使用 `FOR UPDATE SKIP LOCKED` 避免多个 Worker 重复处理。
- 保存迁移进度。
- 失败任务支持重试。
- 重试必须幂等。
- 记录旧 KEK、新 KEK、成功数和失败数。
- 轮换任务不能占满 Provider 正常调用资源。

### 10.6 历史备份处理

KEK 轮换后，历史备份可能仍包含旧 KEK 包装的 DEK。

必须选择以下一种策略：

**策略 A：保留旧 KEK**

- 旧 KEK 转为受限归档密钥。
- 仅允许备份恢复使用。
- 使用独立访问审批。
- 直到所有依赖旧 KEK 的备份过期。

**策略 B：重建历史备份**

- 完成全部数据重新包装。
- 重新生成备份。
- 验证新备份可恢复。
- 确认旧备份过期或销毁。
- 再销毁旧 KEK。

禁止在历史备份仍依赖旧 KEK 时直接删除旧 KEK。

---

## 11. Secret 解密与 Provider 调用流程

### 11.1 标准调用流程

```text
Gateway 接收请求
    ↓
Authentication
    ↓
Tenant Context
    ↓
RBAC / API Key Scope
    ↓
Application
    ↓
Router 选择 Provider 和 Model
    ↓
Provider Adapter 请求 Secret Handle
    ↓
Secret Manager 检查权限
    ↓
读取当前 Secret 版本
    ↓
读取对应 KEK
    ↓
解密 DEK
    ↓
解密 Provider Secret
    ↓
Provider Adapter 发送上游请求
    ↓
请求完成
    ↓
释放临时 Secret
    ↓
记录使用时间和审计元数据
```

### 11.2 Secret 不得提前解密

不建议：

- 应用启动时解密所有 Provider Secret。
- 将所有 Provider Secret 缓存在全局内存 Map。
- 在 Provider Registry 中长期保存明文 API Key。
- 把 Secret 写入通用配置对象。
- 将 Secret 放入 Router 决策结构。

推荐：

- Provider Adapter 需要调用上游时再申请 Secret Handle。
- 使用短生命周期明文缓冲区。
- 解密失败时阻止调用。
- Secret 状态变化后快速停止使用旧版本。

### 11.3 解密缓存

第一阶段默认不启用长期明文缓存。

如果后续性能测试证明解密和 KMS 调用产生明显瓶颈，可引入短期缓存。

缓存要求：

- 默认 TTL 不超过 60 秒，具体值可配置。
- Key 包含 Tenant ID、Secret ID、Version。
- 轮换或撤销时主动失效。
- 禁止缓存写入 Redis。
- 禁止跨进程共享明文 Secret。
- 禁止在缓存中保存 Wrapped DEK 的解密结果超过规定期限。
- 对内存转储和调试访问实施限制。

### 11.4 Provider Adapter 集成

Provider Adapter 只能通过统一 Secret Manager 获取凭证。

禁止各 Provider Adapter 自行：

- 读取加密表。
- 管理 KEK。
- 解密 Wrapped DEK。
- 实现自己的加密逻辑。
- 保存明文 Secret 到全局变量。

建议接口：

```go
type ProviderCredential struct {
    SecretID      uuid.UUID
    SecretVersion int64
    AuthType      string
}

type ProviderAuthResolver interface {
    Resolve(
        ctx context.Context,
        credential ProviderCredential,
    ) (SecretHandle, error)
}
```

Provider Adapter 负责将 Secret 安全地注入对应认证 Header 或请求参数。

---

## 12. 前端交互设计

### 12.1 Provider Secret 表单

前端表单：

```text
Provider 配置

名称：
[DeepSeek Production]

API Key：
[请输入 API Key]

[保存]
```

输入框要求：

- 默认使用 Password 类型。
- 不允许自动回填历史 Secret。
- 不允许浏览器自动保存敏感凭证，具体通过表单属性和浏览器兼容测试处理。
- 保存成功后清空输入框。
- 不将 Secret 放入 Pinia。
- 不将 Secret 写入 localStorage。
- 不将 Secret 写入 sessionStorage。
- 不在 URL 中传递 Secret。

### 12.2 Secret 列表

建议显示：

| 名称 | 类型 | 状态 | 当前版本 | 最后使用 | 操作 |
|---|---|---|---|---|---|
| Production Key | API Key | Active | v3 | 10:30 | 更新 / 撤销 |
| Test Key | API Key | Disabled | v1 | - | 启用 / 删除 |

Secret 内容显示：

```text
已配置
```

或：

```text
sk-****abcd
```

不提供“查看完整 Secret”功能。

### 12.3 Secret 更新交互

操作流程：

1. 用户点击更新。
2. 打开新的输入框。
3. 输入新 API Key。
4. 选择是否先执行 Provider 连接测试。
5. 提交。
6. 后端加密保存。
7. 测试通过后切换版本。
8. 返回更新结果。
9. 清空前端输入内容。

### 12.4 撤销交互

撤销操作需要二次确认：

```text
确认停用该 Provider Secret？

停用后，使用该凭证的模型调用将失败。
如果该 API Key 已在 Provider 官方平台泄露，
还需要前往 Provider 官方控制台撤销原 Key。

[取消] [确认停用]
```

### 12.5 前端错误提示

禁止把底层加密异常原文直接展示给用户。

例如：

```text
Secret encryption failed
```

可以转换为：

```text
凭证保存失败，请检查系统密钥配置或联系管理员。
请求编号：req_xxx
```

---

## 13. API 接口设计

统一前缀：

```text
/api/v1
```

所有接口必须经过身份认证、Tenant Context 和 RBAC 授权。

### 13.1 创建 Secret

```http
POST /api/v1/providers/{provider_id}/secrets
```

权限：

```text
provider_secret:create
```

请求：

```json
{
  "name": "production-key",
  "secret_type": "provider_api_key",
  "value": "sk-xxxxxxxx"
}
```

返回 Secret Metadata，不返回完整凭证。

### 13.2 查询 Secret 列表

```http
GET /api/v1/providers/{provider_id}/secrets
```

权限：

```text
provider_secret:read
```

返回：

```json
{
  "items": [
    {
      "id": "uuid",
      "name": "production-key",
      "secret_type": "provider_api_key",
      "status": "active",
      "current_version": 3,
      "display_hint": "sk-****abcd",
      "updated_at": "2026-11-16T08:00:00Z"
    }
  ]
}
```

### 13.3 更新 Secret

```http
PUT /api/v1/providers/{provider_id}/secrets/{secret_id}
```

权限：

```text
provider_secret:update
```

### 13.4 测试 Secret

```http
POST /api/v1/providers/{provider_id}/secrets/{secret_id}/test
```

权限：

```text
provider_secret:test
```

要求：

- 测试结果不返回 Secret。
- 测试请求不能记录 Authorization Header。
- 测试产生的 Usage 和 Cost 必须计量。
- 测试失败时不自动删除当前有效凭证。

### 13.5 查询 Secret 状态

```http
GET /api/v1/providers/{provider_id}/secrets/{secret_id}
```

权限：

```text
provider_secret:read
```

只返回元数据。

### 13.6 撤销 Secret

```http
POST /api/v1/providers/{provider_id}/secrets/{secret_id}/revoke
```

权限：

```text
provider_secret:revoke
```

撤销后：

- 不允许继续使用该 Secret。
- 清理相关明文缓存。
- 更新 Secret 状态。
- 记录审计。
- 对正在执行的请求采取明确的中断或允许完成策略。

### 13.7 KEK 轮换管理

系统管理接口：

```http
POST /api/v1/system/security/encryption-keys/rotate
```

权限：

```text
system_security:key_rotate
```

请求：

```json
{
  "target_kek_id": "modelflow-kek-v2",
  "mode": "rewrap"
}
```

返回：

```json
{
  "job_id": "uuid",
  "status": "pending",
  "rotation_type": "kek_rotation"
}
```

该接口不接收明文 KEK。目标密钥必须已经由受信任 Key Provider 注册并验证。

### 13.8 查询轮换任务

```http
GET /api/v1/system/security/encryption-keys/rotation-jobs/{job_id}
```

权限：

```text
system_security:read
```

### 13.9 统一错误码

| 错误码 | 说明 |
|---|---|
| SECRET_NOT_FOUND | Secret 不存在 |
| SECRET_ACCESS_DENIED | 无权访问 Secret |
| SECRET_ENCRYPTION_FAILED | 加密失败 |
| SECRET_DECRYPTION_FAILED | 解密失败 |
| SECRET_KEY_NOT_FOUND | 对应 KEK 不存在 |
| SECRET_VERSION_CONFLICT | Secret 版本冲突 |
| SECRET_ROTATION_FAILED | 轮换失败 |
| SECRET_REVOKED | Secret 已撤销 |
| SECRET_EXPIRED | Secret 已过期 |
| KEY_PROVIDER_UNAVAILABLE | Key Provider 不可用 |
| KEY_ROTATION_IN_PROGRESS | 密钥轮换进行中 |
| KEY_ROTATION_INCOMPLETE | 密钥轮换未完成 |

错误响应不得包含：

- 明文 Secret。
- DEK。
- KEK。
- 完整密文。
- 加密算法内部敏感参数。
- Provider Authorization Header。

---

## 14. Secret 安全审计

### 14.1 审计事件

建议事件：

```text
SECRET_CREATED
SECRET_UPDATED
SECRET_TESTED
SECRET_ROTATION_STARTED
SECRET_ROTATION_SUCCEEDED
SECRET_ROTATION_FAILED
SECRET_REVOKED
SECRET_DELETED
SECRET_DECRYPT_REQUESTED
SECRET_DECRYPT_DENIED
KEK_CREATED
KEK_ACTIVATED
KEK_REWRAP_STARTED
KEK_REWRAP_COMPLETED
KEK_REWRAP_FAILED
KEK_RETIRED
KEK_DESTROYED
```

### 14.2 审计字段

```go
type SecretAuditEvent struct {
    ID          uuid.UUID
    TenantID    *uuid.UUID

    ActorID     *uuid.UUID
    ActorType   string

    SecretID    *uuid.UUID
    ProviderID  *uuid.UUID

    Action      string
    Result      string
    ReasonCode  string

    RequestID   string
    TraceID     string

    CreatedAt   time.Time
}
```

审计不得包含 Secret 内容。

### 14.3 解密审计

解密是敏感操作，但不能每次将 Secret 明文记录在审计中。

建议记录：

- 谁申请解密。
- 哪个 Provider 使用。
- 哪个 Secret 版本。
- 访问目的。
- 是否成功。
- 请求 ID。
- 调用时间。

对于高频模型调用，可以将解密审计与请求 Trace 关联，并通过受控聚合降低审计存储压力。

---

## 15. Secret 泄露检测与应急处置

### 15.1 泄露来源

重点排查：

- 应用日志。
- Nginx 访问日志。
- API 调试日志。
- Docker 日志。
- APM。
- 错误堆栈。
- 数据库备份。
- Git 仓库。
- CI/CD 日志。
- 前端浏览器缓存。
- 开发人员本地调试文件。
- 内存转储。

### 15.2 泄露应急流程

```text
发现 Secret 疑似泄露
    ↓
确认影响范围
    ↓
立即在 Provider 官方平台撤销或禁用旧 Key
    ↓
创建新的 Provider API Key
    ↓
在 ModelFlow AI 更新 Secret
    ↓
测试新凭证
    ↓
切换生产调用
    ↓
检查异常调用与费用
    ↓
检查日志、数据库、备份等泄露来源
    ↓
记录安全事件
    ↓
完成整改和复盘
```

### 15.3 自动停用策略

如果发现：

- Secret 被写入日志。
- 未授权解密行为。
- Key Provider 异常。
- Secret 元数据与密文绑定校验失败。

系统应根据风险等级执行：

- 拒绝后续解密。
- 暂停相关 Provider。
- 禁用 Secret。
- 触发安全告警。
- 保留审计证据。

不能仅因一次网络错误就自动撤销所有 Provider Secret。

### 15.4 泄露后的数据处理

如果数据库密文泄露：

- 评估 KEK 是否同时泄露。
- 检查主密钥是否存在于备份或容器镜像。
- 如仅密文泄露且 KEK 可信，仍需评估其他攻击路径。
- 如果 KEK 疑似泄露，应启动 KEK 事件响应。
- 如果明文已经泄露，必须在 Provider 官方平台撤销旧凭证。
- 仅重新加密数据库中的同一明文，不会使已经泄露的上游 API Key 失效。

---

## 16. 日志与运行时安全

### 16.1 敏感字段过滤

日志层必须对以下字段实施脱敏或完全禁止记录：

```text
api_key
authorization
secret
client_secret
refresh_token
access_token
private_key
password
wrapped_dek
dek
kek
```

不能只依赖开发人员手动避免打印。

### 16.2 HTTP 请求日志

禁止：

```go
log.Printf("request body: %s", body)
log.Printf("headers: %+v", req.Header)
```

应使用字段白名单记录：

```go
type SafeRequestLog struct {
    RequestID string
    Method    string
    Path      string
    Provider  string
    Model     string
    Status    int
    Duration  time.Duration
}
```

### 16.3 内存安全

Go 不提供绝对可靠的内存清零保证。

因此：

- 尽量使用短生命周期 `[]byte`。
- 不将 Secret 转换为长期保存的字符串。
- 不把 Secret 传入多个无关模块。
- 不使用全局变量保存明文。
- 不在闭包或异步任务中保留 Secret。
- 不允许普通用户访问进程内存转储。
- 限制容器和主机调试权限。
- 使用后尽可能清理可控缓冲区。

### 16.4 容器安全

Linux Docker 部署：

- 非 root 运行。
- 只读挂载密钥文件。
- 限制容器 Capabilities。
- 不挂载不必要的宿主机目录。
- 限制 Docker Socket 访问。
- 使用受控镜像仓库。
- 密钥文件不进入镜像层。
- 限制容器日志访问权限。

Windows 部署：

- 使用专用服务账户。
- 限制应用数据目录 ACL。
- 限制本地管理员以外的访问。
- 禁止普通用户读取 DPAPI 密钥文件。
- 关闭不必要的调试接口。
- 保护系统备份和转储文件。

---

## 17. 备份与恢复设计

### 17.1 必须备份的内容

- PostgreSQL Secret 密文。
- Secret 元数据。
- Secret 历史版本。
- KEK ID 和算法版本信息。
- KEK 本身或可恢复的 Key Provider 引用。
- KEK 版本映射。
- 密钥恢复操作文档。

### 17.2 备份安全要求

数据库备份和 KEK 备份必须采用不同的保护路径。

建议：

```text
Database Backup
      +
KEK Backup
      +
Recovery Procedure
```

三者缺一不可。

仅备份数据库但丢失 KEK，会导致所有 Provider Secret 无法恢复。

仅备份 KEK 而数据库密文丢失，也无法恢复原凭证。

### 17.3 恢复流程

```text
恢复数据库备份
    ↓
恢复 Key Provider
    ↓
恢复 KEK 访问权限
    ↓
检查 KEK ID
    ↓
抽样解密 Secret
    ↓
执行 Provider 连接测试
    ↓
恢复正常服务
```

恢复过程不得将 Secret 明文导出到临时文件。

### 17.4 恢复演练

每个正式版本至少执行一次完整恢复演练，验证：

- 数据库备份可恢复。
- KEK 可恢复。
- Secret 可以正常解密。
- Provider Adapter 可以正常调用。
- 历史 Secret 版本可以按策略访问。
- KEK 轮换后旧备份仍有可执行的恢复方案。

---

## 18. 监控与告警

### 18.1 监控指标

| 指标 | 说明 |
|---|---|
| secret_create_total | Secret 创建次数 |
| secret_update_total | Secret 更新次数 |
| secret_decrypt_total | Secret 解密次数 |
| secret_decrypt_failure_total | 解密失败次数 |
| secret_revoke_total | Secret 撤销次数 |
| secret_rotation_total | Secret 轮换次数 |
| kek_rotation_total | KEK 轮换次数 |
| kek_rewrap_success_total | DEK 重新包装成功次数 |
| kek_rewrap_failure_total | DEK 重新包装失败次数 |
| key_provider_health | Key Provider 健康状态 |
| secret_expiring_total | 即将过期 Secret 数量 |

监控标签禁止使用 Secret 明文或完整密钥标识内容。

### 18.2 重要告警

以下情况必须告警：

- KEK 文件缺失。
- KEK 解密失败。
- 数据库出现未知 KEK ID。
- Secret 解密失败率突然升高。
- KEK 轮换失败。
- Secret 长时间未完成轮换。
- 未授权解密尝试。
- Secret 被错误写入日志。
- Secret 即将过期。
- Provider 认证持续失败。

---

## 19. 测试策略

### 19.1 加密单元测试

必须测试：

1. 加密后密文与明文不同。
2. 正确密钥可以解密。
3. 错误密钥不能解密。
4. 错误 Nonce 不能解密。
5. 密文被篡改后验证失败。
6. AAD 被篡改后验证失败。
7. Secret ID 不匹配时解密失败。
8. Tenant ID 不匹配时解密失败。
9. Secret Version 不匹配时解密失败。
10. 每次新版本使用新的 DEK。
11. Nonce 使用安全随机数生成。
12. 空 Secret 按业务规则拒绝或明确处理。

### 19.2 Secret 生命周期测试

| 场景 | 预期结果 |
|---|---|
| 创建 Secret | 成功保存密文 |
| 查询 Secret | 只返回 Metadata |
| 更新 Secret | 创建新版本 |
| 新版本测试失败 | 旧版本继续可用 |
| 新版本测试成功 | 切换 current_version |
| 撤销 Secret | 不允许继续使用 |
| 访问已撤销 Secret | 拒绝 |
| 删除 Secret | 按保留策略处理 |
| 并发更新 | 版本冲突得到正确处理 |
| Tenant A 读取 Tenant B Secret | 拒绝 |

### 19.3 KEK 轮换测试

必须测试：

- 新 KEK 创建。
- 新 KEK 激活。
- 旧 KEK 进入 decrypt_only。
- 新 Secret 使用新 KEK。
- 历史 DEK 重新包装。
- 轮换中途进程崩溃。
- 轮换任务恢复。
- 轮换任务重复执行。
- 新旧 KEK 同时存在。
- 历史备份恢复。
- 旧 KEK 引用未清零时禁止销毁。
- 错误 KEK ID 无法解密。
- KMS 不可用时安全失败。

### 19.4 Linux Docker 测试

必须测试：

- 容器正常读取只读密钥文件。
- 容器重启后 Secret 可解密。
- 密钥文件权限不足时启动失败。
- 密钥文件丢失时不自动生成新密钥。
- 镜像内不存在 KEK。
- `docker inspect` 不暴露 KEK 明文。
- 容器日志不暴露 Secret。
- 数据库备份和密钥备份恢复成功。

### 19.5 Windows 测试

必须测试：

- DPAPI 正常加密和解密。
- 服务重启后密钥可用。
- 服务账户权限正确。
- 普通用户不能读取密钥文件。
- 服务账户变更后的恢复行为符合设计。
- 系统迁移后的恢复流程明确。
- 数据库和 KEK 备份可以恢复。
- 日志和异常不包含明文凭证。

### 19.6 安全测试

必须增加：

- Secret API 越权测试。
- 跨租户 Secret 访问测试。
- 解密接口滥用测试。
- API Key 在日志中的泄漏扫描。
- Docker 镜像 Secret 扫描。
- Git 仓库 Secret 扫描。
- 数据库明文 Secret 扫描。
- 前端存储泄漏扫描。
- APM 请求体泄漏检查。
- 内存缓存和并发轮换测试。

---

## 20. 开发实施计划

### Phase 1：加密基础设施

任务：

- 实现 Encryption Service。
- 实现 AES-256-GCM。
- 实现 DEK 生成。
- 实现 Nonce 生成。
- 实现 AAD 绑定。
- 实现 KEK 包装。
- 实现 Key Provider 抽象。
- 实现本地文件 Key Provider。

交付：

- 可运行的加密和解密模块。
- 完整单元测试。
- 加密数据格式版本管理。

### Phase 2：Secret Manager

任务：

- 创建 Secret 数据库表。
- 实现 Secret Repository。
- 实现 Secret Manager。
- 实现 Secret Metadata。
- 实现 Secret 创建和更新。
- 实现 Secret 查询和撤销。
- 接入 Tenant RLS。
- 接入 RBAC。

交付：

- Provider Secret 不再以明文保存。
- 管理 API 不返回完整 Secret。
- Secret 生命周期可管理。

### Phase 3：Provider Adapter 集成

任务：

- 实现 Secret Handle。
- 改造 OpenAI Adapter。
- 改造 DeepSeek Adapter。
- 改造 OpenAI Compatible Adapter。
- 改造 Ollama Adapter。
- 实现按需解密。
- 实现 Secret 版本切换。
- 清理原有明文凭证缓存。

交付：

- 所有 Provider Adapter 统一使用 Secret Manager。
- Adapter 不自行解密数据库密文。
- Provider 调用不在日志中泄漏 Secret。

### Phase 4：轮换与审计

任务：

- 实现 Provider API Key 轮换。
- 实现 KEK Registry。
- 实现 KEK 轮换任务。
- 实现 DEK 重新包装。
- 实现失败恢复。
- 实现 Secret Audit。
- 实现密钥状态监控。

交付：

- 支持 Provider Secret 轮换。
- 支持 KEK 主密钥轮换。
- 支持历史数据重新包装。

### Phase 5：跨平台部署

任务：

- Linux Docker 文件密钥方案。
- Docker Secret 适配。
- Windows DPAPI 适配。
- KMS 接口预留。
- 启动自检。
- 密钥备份恢复。
- 部署文档更新。

交付：

- Linux Docker 可运行。
- Windows 可运行。
- 密钥丢失时安全失败。
- 完成恢复演练。

### Phase 6：安全验收

任务：

- Secret 泄漏扫描。
- 日志脱敏检查。
- Docker 镜像扫描。
- 前端存储扫描。
- 数据库明文扫描。
- 跨租户访问测试。
- KEK 轮换测试。
- 灾难恢复测试。

交付：

- 安全验收报告。
- 风险清单。
- 未完成事项清单。
- 生产部署建议。

---

## 21. AI 编程工具执行任务书

### 21.1 开发约束

AI 编程工具必须遵守：

1. 先检查现有 Provider Adapter 和 Secret 配置实现。
2. 先检查 MF-10-002 和 MF-10-003 的认证、RBAC 和 Tenant Context。
3. 不得重复实现认证体系。
4. 不得把 Provider Secret 放入普通 Provider Config JSON。
5. 不得使用 Base64 或 Hash 代替可逆加密。
6. 必须使用 AES-256-GCM 或经过安全评估的等效 AEAD 方案。
7. 必须实现 Envelope Encryption。
8. KEK 不得保存在数据库中。
9. DEK 必须随机生成。
10. 每个 Secret 版本使用独立 DEK。
11. 必须实现 AAD 绑定。
12. 必须实现 Key Provider 抽象。
13. 必须实现 Linux 文件密钥和 Windows DPAPI。
14. 不得将 Secret 写入日志、Trace、错误信息或前端 Store。
15. Provider Adapter 只能通过 Secret Manager 获取 Secret Handle。
16. 不允许启动时解密所有 Secret。
17. KEK 轮换不能直接删除旧 KEK。
18. 必须保留历史备份恢复所需的密钥版本。
19. Secret 轮换和 KEK 轮换必须区分。
20. 所有敏感操作必须审计。
21. 所有租户 Secret 表必须启用 RLS。
22. 必须使用真实 PostgreSQL 执行跨租户测试。
23. 不得虚构安全测试结果。

### 21.2 推荐任务编号

```text
SECRET-001 Encryption Service
SECRET-002 AES-256-GCM
SECRET-003 DEK Generator
SECRET-004 Nonce Generator
SECRET-005 AAD Binding
SECRET-006 KEK Provider Interface
SECRET-007 File Key Provider
SECRET-008 Windows DPAPI Provider
SECRET-009 Encryption Key Registry
SECRET-010 Provider Secret Database
SECRET-011 Secret Repository
SECRET-012 Secret Manager
SECRET-013 Secret Metadata API
SECRET-014 Secret Create API
SECRET-015 Secret Update API
SECRET-016 Secret Revoke API
SECRET-017 Secret Handle
SECRET-018 OpenAI Adapter Integration
SECRET-019 DeepSeek Adapter Integration
SECRET-020 OpenAI Compatible Adapter Integration
SECRET-021 Ollama Adapter Integration
SECRET-022 Provider Secret Rotation
SECRET-023 KEK Rotation
SECRET-024 DEK Rewrap Worker
SECRET-025 Secret Audit
SECRET-026 Log Redaction
SECRET-027 Frontend Secret Management
SECRET-028 Docker Secret Deployment
SECRET-029 Windows Deployment
SECRET-030 Backup and Restore
SECRET-031 Security Tests
SECRET-032 Production Acceptance
```

### 21.3 AI 编程任务提示词

```text
你正在开发 ModelFlow AI。

当前任务：
实现 MF-10-004《Provider API Key、Secret 加密存储与密钥轮换详细设计说明书 V1.0》。

技术栈：
- Go
- Vue 3 + TypeScript
- PostgreSQL
- Docker Compose
- Linux Docker
- Windows

第一步：
检查现有 Provider、Provider Adapter、认证、RBAC、Tenant Context、数据库迁移实现。

第二步：
输出现有明文 Secret 存储位置、日志风险、配置风险和改造清单。

第三步：
实现加密基础设施：
- AES-256-GCM
- DEK 随机生成
- Nonce 随机生成
- AAD 绑定
- KEK 包装
- Key Provider 接口

第四步：
实现 Secret Manager：
- Secret 创建
- Secret 更新
- Secret 查询
- Secret 撤销
- Secret 版本管理
- Secret Metadata

第五步：
改造所有 Provider Adapter：
- 禁止读取明文数据库字段
- 禁止自行解密
- 统一使用 Secret Handle
- 禁止长期保存明文凭证

第六步：
实现密钥轮换：
- Provider API Key 轮换
- KEK 轮换
- DEK 重新包装
- 轮换失败恢复
- 历史密钥兼容

第七步：
实现部署适配：
- Linux 文件密钥
- Docker Secret
- Windows DPAPI
- 启动密钥自检
- 备份恢复

第八步：
实现安全审计和监控：
- Secret 操作审计
- 解密操作审计
- KEK 轮换审计
- 日志敏感字段过滤
- Secret 泄漏扫描

严格要求：

- 数据库不得保存明文 Provider Secret。
- 数据库不得保存 KEK 明文。
- 前端不得保存完整 Secret。
- 普通 API 不得回显 Secret。
- 不得把 Secret 写入日志。
- 不得使用 Base64 代替加密。
- 不得使用 math/rand 生成密钥。
- 不得重复使用 AES-GCM Nonce。
- 必须校验 AAD。
- 必须支持跨租户隔离。
- 必须支持密钥轮换和恢复。
- 不允许在 KEK 迁移完成前销毁旧 KEK。

每个阶段必须：
1. 输出修改文件清单。
2. 输出数据库迁移文件。
3. 输出关键接口和实现。
4. 执行测试。
5. 输出真实测试结果。
6. 说明尚未完成的安全事项。

最终目标：
Provider API Key 以密文形式保存，Provider Adapter 按需获取凭证，系统能够安全完成 Secret 轮换、KEK 轮换、历史数据恢复，并且不发生跨租户访问和敏感凭证泄漏。
```

---

## 22. 验收标准

### 22.1 加密功能验收

| 编号 | 验收项 | 优先级 |
|---|---|---|
| SECRET-001 | AES-256-GCM 加密正常 | P0 |
| SECRET-002 | 正确密钥可以解密 | P0 |
| SECRET-003 | 错误密钥不能解密 | P0 |
| SECRET-004 | 密文篡改后验证失败 | P0 |
| SECRET-005 | AAD 绑定正常 | P0 |
| SECRET-006 | 每个 Secret 版本使用独立 DEK | P0 |
| SECRET-007 | KEK 不存储在数据库 | P0 |
| SECRET-008 | 数据库不保存明文 Secret | P0 |
| SECRET-009 | Secret Metadata 不返回明文 | P0 |
| SECRET-010 | 支持多 KEK 版本 | P0 |

### 22.2 生命周期验收

| 编号 | 验收项 | 优先级 |
|---|---|---|
| SECRET-011 | Secret 创建 | P0 |
| SECRET-012 | Secret 更新 | P0 |
| SECRET-013 | Secret 版本管理 | P0 |
| SECRET-014 | Secret 撤销 | P0 |
| SECRET-015 | Secret 过期状态 | P1 |
| SECRET-016 | Provider 连接测试 | P0 |
| SECRET-017 | Secret 轮换失败恢复 | P0 |
| SECRET-018 | KEK 轮换 | P0 |
| SECRET-019 | DEK 重新包装 | P0 |
| SECRET-020 | 历史 KEK 安全停用 | P0 |

### 22.3 安全验收

| 编号 | 验收项 | 优先级 |
|---|---|---|
| SECRET-021 | 日志无明文 Secret | P0 |
| SECRET-022 | Trace 无明文 Secret | P0 |
| SECRET-023 | 前端不保存完整 Secret | P0 |
| SECRET-024 | API 不回显完整 Secret | P0 |
| SECRET-025 | 跨租户 Secret 访问被拒绝 | P0 |
| SECRET-026 | 未授权解密被拒绝 | P0 |
| SECRET-027 | Provider Adapter 不自行解密 | P0 |
| SECRET-028 | KEK 缺失时安全失败 | P0 |
| SECRET-029 | Docker 镜像不包含 KEK | P0 |
| SECRET-030 | Windows DPAPI 权限正确 | P1 |
| SECRET-031 | 历史备份可以恢复 | P0 |
| SECRET-032 | Secret 轮换操作有审计 | P0 |

### 22.4 生产上线门槛

必须满足：

- 所有 P0 加密测试通过。
- 所有 P0 Secret 生命周期测试通过。
- 所有 P0 安全测试通过。
- Provider Adapter 已全部改造。
- 不存在明文 Secret 数据库字段。
- 不存在明文 Secret 日志。
- KEK 与数据库备份分离。
- KEK 轮换完成恢复演练。
- Linux Docker 密钥部署通过。
- Windows DPAPI 方案完成验证。
- 跨租户访问测试通过。
- 未解决的 P0 安全问题为零。

---

## 23. 最终设计决策

| 项目 | 采用方案 |
|---|---|
| 数据加密算法 | AES-256-GCM |
| 密钥管理 | Envelope Encryption |
| DEK | 每个 Secret 版本独立随机生成 |
| KEK | 独立密钥管理 |
| AAD | Tenant + Provider + Secret + Version |
| Linux Docker | 外部只读密钥文件 / Docker Secret |
| Windows | DPAPI |
| 企业扩展 | KMS / HSM |
| Secret 数据库 | 只保存密文 |
| Provider Adapter | Secret Handle 按需获取 |
| 前端 | 只提交，不回显 |
| Secret 更新 | 新版本机制 |
| Provider Key 轮换 | 新凭证验证后切换 |
| KEK 轮换 | 重新包装 DEK |
| 历史密钥 | 迁移和备份验证后才能销毁 |
| 审计 | 记录元数据，不记录明文 |
| 失败策略 | 安全失败，不自动生成替代密钥 |

**本设计最重要的三项安全要求：**

1. **数据库泄露不能直接获得 Provider API Key。** Secret 必须使用独立 KEK 保护，KEK 不能与数据库一起保存。
2. **密钥轮换不能破坏历史数据恢复能力。** 旧 KEK 必须保留到所有相关数据和备份完成迁移。
3. **Provider Adapter 不能成为新的 Secret 泄漏点。** 必须通过统一 Secret Manager 按需获取凭证，并严格限制明文存活时间。

