# MF-10-003-RBAC 角色权限、资源授权与多租户隔离详细设计说明书

**文档编号：** MF-10-003  
**文档名称：** RBAC 角色权限、资源授权与多租户隔离详细设计说明书  
**版本：** V1.0  
**所属项目：** ModelFlow AI  
**文档分类：** 系统安全 / 身份与访问控制  
**适用阶段：** 第一阶段 MVP 至正式生产版本  
**技术栈：** Go + Vue 3 + TypeScript + PostgreSQL + Docker Compose  
**文档状态：** 开发实施基线

---

## 1. 文档目标

### 1.1 编写目的

本文档用于规范 ModelFlow AI 的角色访问控制（RBAC）、资源授权和多租户数据隔离机制，确保不同用户、角色、API Key 和租户只能访问其被授权的功能与数据。

ModelFlow AI 需要同时支持：

- 单用户个人部署。
- 多用户团队协作。
- 多租户 SaaS 部署。
- 系统级管理员与租户管理员。
- 自定义角色和权限。
- 用户通过 Web 管理后台访问。
- 外部应用通过 ModelFlow API Key 调用统一 AI Gateway。
- Provider、Model、Prompt、Router、Usage、Cost、Budget 等资源的分级访问控制。

权限体系必须在后端执行，不能依赖前端隐藏菜单或按钮实现安全隔离。

### 1.2 核心设计目标

| 目标 | 设计要求 |
|---|---|
| 权限最小化 | 默认拒绝，显式授权 |
| 租户隔离 | 不同 Tenant 的业务数据严格隔离 |
| 角色可配置 | 支持系统预置角色与自定义角色 |
| 资源级授权 | 除功能权限外，还要校验资源归属 |
| API Key 隔离 | API Key 的权限不得超过所属主体权限 |
| 数据库防护 | 应用层隔离与 PostgreSQL RLS 双重保护 |
| 异步任务隔离 | Worker 必须携带可信 Tenant Context |
| 审计可追溯 | 权限变化、跨租户访问拒绝、管理员操作均可审计 |
| 可扩展 | 支持未来组织、项目、资源组等授权范围 |

### 1.3 安全基本原则

必须遵守以下原则：

1. 默认拒绝（Deny by Default）。
2. 最小权限（Least Privilege）。
3. 每次请求重新进行授权检查，不信任前端传递的权限信息。
4. Tenant Context 必须来自可信认证上下文。
5. 不能仅凭请求中的 `tenant_id` 判断用户有权访问该租户。
6. 资源访问必须同时校验功能权限和资源归属。
7. API Key 权限是所属用户、租户授权与 API Key Scope 的交集。
8. PostgreSQL RLS 作为应用层授权之外的第二道隔离防线。
9. 异步任务、缓存、导出、日志、文件等数据通道同样必须执行租户隔离。
10. 超级管理员操作必须可审计，不能形成无记录的万能后门。

---

## 2. RBAC 与多租户整体架构

### 2.1 整体架构

权限控制分为六个层次：

```text
┌──────────────────────────────────────────────┐
│                  Vue Frontend                │
│                                              │
│  菜单权限 / 页面权限 / 按钮权限 / 路由守卫   │
└──────────────────────┬───────────────────────┘
                       │
                       ▼
┌──────────────────────────────────────────────┐
│                 API Gateway                  │
│                                              │
│  Authentication / API Key / Rate Limit      │
└──────────────────────┬───────────────────────┘
                       │
                       ▼
┌──────────────────────────────────────────────┐
│              Authorization Layer            │
│                                              │
│  User Identity                               │
│  Tenant Membership                           │
│  RBAC Permission                              │
│  API Key Scope                                │
│  Resource Ownership                          │
│  Tenant Context                              │
└──────────────────────┬───────────────────────┘
                       │
                       ▼
┌──────────────────────────────────────────────┐
│               Application Layer              │
│                                              │
│  Provider / Model / Prompt / Router          │
│  Usage / Cost / Budget / Analytics           │
└──────────────────────┬───────────────────────┘
                       │
                       ▼
┌──────────────────────────────────────────────┐
│               PostgreSQL                    │
│                                              │
│  Application Tenant Filter                   │
│  Row Level Security                          │
│  Tenant-aware Constraints                    │
└──────────────────────────────────────────────┘
```

### 2.2 六层权限控制

| 层级 | 控制内容 | 主要职责 |
|---|---|---|
| 身份认证层 | User、Session、API Key | 确认请求主体 |
| 租户上下文层 | Tenant Membership | 确认当前租户 |
| RBAC 层 | Role、Permission | 确认功能权限 |
| Scope 层 | API Key Scope、资源范围 | 限制访问范围 |
| 资源授权层 | Resource Ownership | 确认具体资源归属 |
| 数据隔离层 | PostgreSQL RLS | 限制数据库可见数据 |

任何一层拒绝访问，都不得继续执行受保护操作。

### 2.3 与其他模块的职责边界

| 模块 | 职责 | 不负责 |
|---|---|---|
| Auth | 身份认证、Session、API Key 验证 | 资源业务逻辑 |
| Tenant | Tenant Membership、Tenant Context | 具体业务功能 |
| RBAC | 角色和权限判断 | 数据库业务查询 |
| Resource Authorization | 资源归属和资源范围检查 | 角色配置管理 |
| Gateway | 请求身份认证和上下文建立 | 复杂业务授权 |
| Application | 执行业务授权检查 | 自行伪造身份 |
| Database | RLS 和约束 | 业务角色推断 |
| Frontend | 权限展示和交互限制 | 安全授权决策 |
| Audit | 记录授权和管理操作 | 修改授权结果 |

---

## 3. 多租户模型设计

### 3.1 核心实体

ModelFlow AI 第一阶段采用：

- User：用户。
- Tenant：租户。
- Tenant Membership：用户与租户的成员关系。
- Role：角色。
- Permission：权限。
- Role Permission：角色权限关联。
- User Role：用户角色关联。
- API Key：程序访问凭证。
- Resource Scope：资源授权范围。

关系如下：

```text
User
 │
 ├── Tenant Membership ── Tenant
 │                            │
 │                            ├── Role
 │                            │    │
 │                            │    └── Role Permission ── Permission
 │                            │
 │                            ├── User Role
 │                            │
 │                            ├── Provider
 │                            ├── Model
 │                            ├── Prompt
 │                            ├── Router Strategy
 │                            ├── Usage
 │                            ├── Cost
 │                            └── Budget
 │
 └── API Key
```

### 3.2 Tenant 数据模型

Tenant 是业务数据的基本隔离单位。

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_code | VARCHAR(64) | 租户唯一编码 |
| name | VARCHAR(128) | 租户名称 |
| status | VARCHAR(32) | active、suspended、deleted |
| plan_code | VARCHAR(64) | 套餐标识 |
| timezone | VARCHAR(64) | 默认时区 |
| settings | JSONB | 租户级配置 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 更新时间 |
| deleted_at | TIMESTAMPTZ | 软删除时间 |

约束：

- `tenant_code` 全局唯一。
- 已停用租户不能继续创建新业务请求。
- 租户删除应采用受控生命周期，不允许直接级联删除账本数据。
- Tenant ID 不允许通过普通业务接口任意修改。
- 系统级配置与租户级配置必须明确区分。

### 3.3 Tenant Membership

用户必须通过成员关系加入租户。

建议字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 ID |
| user_id | UUID | 用户 ID |
| status | VARCHAR(32) | invited、active、suspended、removed |
| joined_at | TIMESTAMPTZ | 加入时间 |
| invited_by | UUID | 邀请人 |
| created_at | TIMESTAMPTZ | 创建时间 |

唯一约束：

```sql
UNIQUE (tenant_id, user_id)
```

授权时必须检查：

```text
User.status = active
AND Membership.status = active
AND Tenant.status = active
```

不能只检查 User 是否存在。

### 3.4 Tenant Context

每次请求必须建立唯一、可信的 Tenant Context。

建议结构：

```go
type TenantContext struct {
    TenantID       uuid.UUID
    UserID         uuid.UUID
    MembershipID   uuid.UUID
    AuthType       string
    APIKeyID       *uuid.UUID
    RequestID      string
    IsSystemAdmin  bool
    CreatedAt      time.Time
}
```

Tenant Context 来源：

| 认证方式 | Tenant Context 来源 |
|---|---|
| Web Session | 用户当前选择的 Tenant + Membership 验证 |
| JWT | JWT 主体身份 + 服务端 Membership 校验 |
| ModelFlow API Key | API Key 绑定的 Tenant |
| System Admin | 明确的系统管理授权上下文 |
| Worker | 已验证任务记录中的 Tenant ID |

**禁止以下做法：**

```go
tenantID := request.Header.Get("X-Tenant-ID")
```

直接把 Header 中的 Tenant ID 当成可信上下文。

正确流程：

1. 认证用户。
2. 解析用户请求的 Tenant ID。
3. 从数据库读取用户与 Tenant 的 Membership。
4. 检查 Membership 和 Tenant 状态。
5. 检查当前用户是否允许访问该 Tenant。
6. 建立服务端 Tenant Context。
7. 后续业务只能从 Context 读取 Tenant ID。

请求 Header 可以用于表达用户希望切换到哪个租户，但不能作为授权依据。

### 3.5 Tenant 切换

用户属于多个 Tenant 时，可以切换当前工作租户。

接口：

```http
POST /api/v1/auth/switch-tenant
```

请求：

```json
{
  "tenant_id": "uuid"
}
```

服务端处理：

```text
验证当前 Session
    ↓
检查 Tenant 是否存在
    ↓
检查 Membership 是否 active
    ↓
检查 Tenant 是否 active
    ↓
更新当前 Session 的 Tenant Context
    ↓
重新加载权限
    ↓
返回当前 Tenant 信息和有效权限
```

注意：

- 切换 Tenant 不等于切换用户。
- 切换后应重新计算权限。
- 不允许沿用旧 Tenant 的权限缓存。
- 切换 Tenant 后应清理或隔离前端租户级数据缓存。
- API Key 不支持通过该接口切换 Tenant。

---

## 4. 角色体系设计

### 4.1 预置角色

第一阶段建议提供以下角色：

| 角色 | 角色代码 | 作用范围 | 说明 |
|---|---|---|---|
| 系统管理员 | system_admin | System | 管理系统级配置和租户 |
| 租户管理员 | tenant_admin | Tenant | 管理当前租户 |
| 运维人员 | operator | Tenant | 管理 Provider 和模型运行状态 |
| 分析人员 | analyst | Tenant | 查看成本、Usage 和分析数据 |
| 普通查看者 | viewer | Tenant | 只读查看 |
| 自定义角色 | custom | Tenant | 用户自行配置权限 |

### 4.2 系统管理员

系统管理员拥有系统级管理能力。

建议权限：

- 租户创建、停用和恢复。
- 用户管理。
- 全局配置管理。
- 全局 Provider 模板管理。
- 系统运行状态查看。
- 全局审计记录查看。
- 系统级安全策略管理。

限制：

1. 系统管理员权限不能自动等同于业务数据无限制读取。
2. 访问租户敏感业务数据时，必须使用显式授权的管理操作。
3. 跨租户读取 Prompt 原文、Provider Secret、用户凭证等敏感内容应默认禁止。
4. 高风险操作必须记录审计日志。
5. 系统管理员不得通过普通业务接口绕过 Tenant Context。
6. 必要的紧急访问应使用独立的 Break-glass 机制。

### 4.3 租户管理员

租户管理员管理当前租户内部资源：

- 用户邀请、移除和停用。
- 角色创建和分配。
- Tenant 级 Provider 管理。
- Model 管理。
- Prompt 策略管理。
- Router 策略管理。
- Budget 配置。
- Usage 和 Cost 查询。
- 租户级审计查询。
- 租户配置管理。

租户管理员不能：

- 管理其他 Tenant。
- 修改系统级安全配置。
- 查看其他 Tenant 的业务数据。
- 修改系统级角色定义。
- 通过普通接口获得 System Admin 权限。

### 4.4 运维人员

运维人员主要负责模型接入和运行维护：

- Provider 查看和管理。
- Provider 连接测试。
- Model Registry 管理。
- Provider 健康状态查看。
- Router 策略查看。
- Router 策略调整（可按权限细分）。
- 故障记录查看。
- 系统运行指标查看。

默认不允许：

- 管理用户和角色。
- 修改租户安全策略。
- 查看完整 Provider Secret。
- 修改账本记录。
- 执行账本冲正。
- 修改预算结算历史。

### 4.5 分析人员

分析人员主要用于成本和效果分析：

- Usage 查询。
- Cost 查询。
- Token 统计。
- Prompt 优化收益分析。
- 模型成本排行。
- Router 效果分析。
- Quality 统计。
- Dashboard 查看。

默认不允许：

- 修改 Provider。
- 修改模型配置。
- 修改路由策略。
- 创建或撤销 API Key。
- 修改预算。
- 修改账本。
- 查看未经授权的 Prompt 原文。

### 4.6 普通查看者

普通查看者仅拥有只读权限。

可查看内容由租户管理员分配，默认建议：

- Dashboard。
- Provider 状态。
- Model 列表。
- 基础 Usage 统计。
- 基础 Cost 统计。

不允许任何写操作。

### 4.7 自定义角色

租户管理员可以创建自定义角色。

要求：

- 角色名称在 Tenant 内唯一。
- 角色只能引用允许的权限集合。
- 不能授予系统级权限。
- 不能通过角色继承突破当前管理员授权边界。
- 删除角色前必须检查用户关联。
- 角色变更必须有审计记录。
- 角色权限更新后必须使相关权限缓存失效。

第一阶段可以不实现复杂角色继承，采用直接权限关联模型。

---

## 5. Permission 权限模型

### 5.1 权限命名规范

统一采用：

```text
resource:action
```

例如：

```text
provider:read
provider:create
provider:update
provider:delete

model:read
model:create
model:update
model:delete

usage:read
cost:read

budget:read
budget:update

user:read
user:invite

role:read
role:create
role:update
role:delete
```

禁止随意出现不统一的命名：

```text
read_provider
providerRead
provider.read
```

### 5.2 权限资源分类

建议第一阶段完整定义以下资源：

| 资源 | 权限代码 | 说明 |
|---|---|---|
| Tenant | tenant | 租户管理 |
| User | user | 用户管理 |
| Membership | membership | 成员管理 |
| Role | role | 角色管理 |
| Permission | permission | 权限定义查看 |
| Provider | provider | Provider 管理 |
| Model | model | 模型注册与管理 |
| Prompt | prompt | Prompt 管理 |
| Prompt Strategy | prompt_strategy | Prompt 优化策略 |
| Router | router | 路由策略管理 |
| Quality | quality | 质量评估数据 |
| Usage | usage | Token 与调用记录 |
| Cost | cost | 成本分析 |
| Budget | budget | 预算管理 |
| API Key | api_key | API Key 管理 |
| Audit | audit | 审计记录 |
| Dashboard | dashboard | 数据面板 |
| System Config | system_config | 系统级配置 |
| System Health | system_health | 系统运行状态 |

### 5.3 标准 Action

建议使用以下标准动作：

| Action | 说明 |
|---|---|
| read | 查看 |
| create | 创建 |
| update | 修改 |
| delete | 删除 |
| list | 列表查询 |
| execute | 执行 |
| test | 测试 |
| export | 导出 |
| manage | 管理 |
| approve | 审批 |
| revoke | 撤销 |

`manage` 不应默认代表所有权限，必须明确它与其他 Action 的关系。第一阶段建议尽量使用细粒度权限，避免泛化的 `manage`。

### 5.4 权限定义表

建议采用权限注册表，统一管理权限元数据。

示例：

| Permission Code | 名称 | 分类 | 危险等级 |
|---|---|---|---|
| provider:read | 查看 Provider | Provider | Low |
| provider:create | 创建 Provider | Provider | Medium |
| provider:update | 修改 Provider | Provider | Medium |
| provider:delete | 删除 Provider | Provider | High |
| provider:test | 测试 Provider | Provider | Medium |
| api_key:create | 创建 API Key | API Key | High |
| api_key:revoke | 撤销 API Key | API Key | High |
| cost:read | 查看成本 | Cost | Medium |
| cost:export | 导出成本 | Cost | High |
| budget:update | 修改预算 | Budget | High |
| audit:read | 查看审计记录 | Audit | High |
| system_config:update | 修改系统配置 | System | Critical |

危险等级用于辅助审批、审计和二次确认，不能代替真正的授权检查。

### 5.5 权限注册

建议通过 Seed 数据初始化权限。

```go
type PermissionDefinition struct {
    Code        string
    Name        string
    Resource    string
    Action      string
    Description string
    Scope       string
    RiskLevel   string
}
```

要求：

- Permission Code 全局唯一。
- 已发布权限不能随意更改语义。
- 新增权限必须经过代码评审。
- 废弃权限应标记 deprecated，不直接删除历史引用。
- Seed 必须幂等。
- 不允许用户通过普通 API 创建新的系统权限定义。

### 5.6 权限判断逻辑

标准权限判断：

```text
用户认证通过
    ↓
Tenant Context 有效
    ↓
Membership 有效
    ↓
查询用户有效角色
    ↓
查询角色对应权限
    ↓
检查 API Key Scope（如适用）
    ↓
检查资源授权范围
    ↓
允许或拒绝
```

Go 伪代码：

```go
func (s *AuthorizationService) HasPermission(
    ctx context.Context,
    principal Principal,
    tenantID uuid.UUID,
    permission string,
) (bool, error) {
    if principal.UserID == uuid.Nil {
        return false, ErrUnauthenticated
    }

    membership, err := s.membershipRepo.GetActive(
        ctx,
        tenantID,
        principal.UserID,
    )
    if err != nil {
        return false, err
    }

    if membership == nil {
        return false, ErrTenantAccessDenied
    }

    granted, err := s.permissionRepo.HasPermission(
        ctx,
        tenantID,
        principal.UserID,
        permission,
    )
    if err != nil {
        return false, err
    }

    if !granted {
        return false, nil
    }

    if principal.APIKey != nil {
        return s.apiKeyScopeService.Allows(
            ctx,
            principal.APIKey.ID,
            permission,
        )
    }

    return true, nil
}
```

实际实现必须将角色、Membership、Tenant 状态和 API Key 状态纳入同一套授权决策，并避免在多次查询之间出现明显的权限状态不一致。

对于系统管理员，应使用单独的系统权限判断分支，不得通过简单跳过 Tenant 检查来实现。

---

## 6. 角色与权限关联设计

### 6.1 角色表

建议表名：

```text
roles
```

字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID NULL | NULL 表示系统级角色 |
| code | VARCHAR(64) | 角色编码 |
| name | VARCHAR(128) | 角色名称 |
| description | TEXT | 角色描述 |
| scope | VARCHAR(32) | system、tenant |
| is_builtin | BOOLEAN | 是否系统内置 |
| is_editable | BOOLEAN | 是否允许修改 |
| status | VARCHAR(32) | active、disabled |
| created_by | UUID NULL | 创建人 |
| created_at | TIMESTAMPTZ | 创建时间 |
| updated_at | TIMESTAMPTZ | 更新时间 |

约束：

```sql
UNIQUE (tenant_id, code)
```

PostgreSQL 的普通 UNIQUE 对 NULL 有特殊语义，系统级角色建议另加部分唯一索引：

```sql
CREATE UNIQUE INDEX uk_roles_system_code
ON roles(code)
WHERE tenant_id IS NULL;

CREATE UNIQUE INDEX uk_roles_tenant_code
ON roles(tenant_id, code)
WHERE tenant_id IS NOT NULL;
```

系统内置角色的权限由受控 Seed 管理，租户自定义角色不能修改系统级角色。

### 6.2 用户角色关联表

建议表名：

```text
user_roles
```

字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| tenant_id | UUID | 租户 ID |
| user_id | UUID | 用户 ID |
| role_id | UUID | 角色 ID |
| assigned_by | UUID | 授权人 |
| created_at | TIMESTAMPTZ | 创建时间 |

约束：

```sql
UNIQUE (tenant_id, user_id, role_id)
```

角色分配时必须检查：

- User 是否属于当前 Tenant。
- Role 是否属于当前 Tenant 或允许被该 Tenant 使用。
- 授权人是否拥有 `role:assign` 权限。
- 授权人是否有权授予目标角色。
- 不得把系统级管理员角色授予普通租户成员。

### 6.3 角色权限关联表

建议表名：

```text
role_permissions
```

字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | UUID | 主键 |
| role_id | UUID | 角色 ID |
| permission_id | UUID | 权限 ID |
| created_at | TIMESTAMPTZ | 创建时间 |

约束：

```sql
UNIQUE (role_id, permission_id)
```

### 6.4 权限缓存

权限数据可缓存，但必须具备明确失效机制。

缓存 Key：

```text
authz:{tenant_id}:{user_id}:{permission_version}
```

缓存内容：

```json
{
  "tenant_id": "uuid",
  "user_id": "uuid",
  "permissions": [
    "provider:read",
    "model:read",
    "usage:read"
  ],
  "version": 12,
  "expires_at": "2026-11-16T10:00:00Z"
}
```

失效事件：

- 用户角色变更。
- 角色权限变更。
- 用户 Membership 变更。
- Tenant 状态变更。
- 用户停用。
- API Key Scope 变更。
- API Key 撤销。
- 管理员权限策略变更。

建议：

- 第一阶段使用短 TTL + 版本号。
- 高风险操作优先查询数据库中的最新授权状态。
- 权限缓存不可跨 Tenant 复用。
- Redis 缓存不可作为唯一授权事实来源。
- 缓存失效失败时，对高风险写操作采取拒绝或重新读取数据库的保守策略。

---

## 7. API Key Scope 与 RBAC 组合授权

### 7.1 基本原则

ModelFlow AI 的 API Key 用于外部程序调用统一 Gateway。

API Key 不应拥有独立于用户和 Tenant 的无限权限。

最终权限必须满足：

```text
Effective Permission
=
User Permission
∩ Tenant Permission
∩ API Key Scope
∩ Resource Scope
```

对于独立服务账号，User Permission 可以替换为服务账号自身的权限集合，但仍必须受 Tenant 和 API Key Scope 限制。

### 7.2 API Key 绑定关系

建议 API Key 包含：

| 字段 | 说明 |
|---|---|
| id | API Key ID |
| tenant_id | 固定所属租户 |
| owner_user_id | 所属用户，可选 |
| service_account_id | 服务账号，可选 |
| name | Key 名称 |
| scopes | 允许的权限集合 |
| model_allowlist | 允许调用的模型 |
| provider_allowlist | 允许调用的 Provider |
| status | active、revoked、expired |
| expires_at | 过期时间 |

用户 API Key 与服务账号 API Key 的身份模型必须在认证阶段明确区分。

### 7.3 API Key Scope 示例

只允许调用模型：

```json
{
  "scopes": [
    "gateway:chat"
  ],
  "model_allowlist": [
    "deepseek-chat"
  ]
}
```

允许调用并查看使用统计：

```json
{
  "scopes": [
    "gateway:chat",
    "usage:read"
  ],
  "model_allowlist": [
    "deepseek-chat",
    "gpt-4.1-mini"
  ]
}
```

禁止通过 API Key Scope 获得：

- `system_config:update`
- `tenant:delete`
- `user:manage`
- `role:manage`

等不属于程序调用场景的管理权限，除非明确设计了对应的管理 API Key 类型和独立安全策略。

### 7.4 API Key 权限检查示例

```go
func CheckAPIKeyPermission(
    userPermissions map[string]bool,
    keyScopes map[string]bool,
    required string,
) bool {
    return userPermissions[required] &&
        keyScopes[required]
}
```

以上仅展示交集原则。实际实现还需校验：

- API Key 是否已撤销。
- 是否过期。
- 是否属于当前 Tenant。
- 所属 User 或 Service Account 是否有效。
- 模型白名单。
- Provider 白名单。
- 请求额度和速率限制。
- 当前 Tenant 是否仍处于 active 状态。

对于通配 Scope，例如 `gateway:*`，必须采用明确的通配匹配规则，不能通过字符串前缀匹配意外授予其他资源权限。

---

## 8. 资源级授权设计

### 8.1 功能权限与资源权限的区别

功能权限只能说明用户可以操作某类资源，不能说明用户可以操作所有该类资源。

例如：

```text
provider:update
```

只代表用户具备修改 Provider 的能力。

仍然需要确认：

```text
Provider.tenant_id == CurrentTenantID
```

否则用户不能修改该 Provider。

### 8.2 资源访问规则

标准检查：

```text
Permission Check
    ↓
Tenant Ownership Check
    ↓
Resource Scope Check
    ↓
Resource Status Check
    ↓
Execute Operation
```

建议实现统一接口：

```go
type ResourceAuthorization interface {
    CanAccess(
        ctx context.Context,
        principal Principal,
        tenantID uuid.UUID,
        resourceType string,
        resourceID uuid.UUID,
        action string,
    ) error
}
```

### 8.3 资源授权范围

第一阶段支持：

| 范围 | 说明 |
|---|---|
| tenant | 当前租户全部资源 |
| owner | 仅资源创建者 |
| assigned | 显式分配给用户或角色的资源 |
| group | 资源组内的资源 |

MVP 可以先实现 `tenant` 和 `owner`，预留 `assigned`、`group`。

### 8.4 资源级授权示例

用户访问 Provider：

```http
GET /api/v1/providers/{provider_id}
```

执行逻辑：

1. 验证用户身份。
2. 建立 Tenant Context。
3. 检查 `provider:read`。
4. 查询 Provider 时附加 Tenant ID。
5. 检查 Provider 状态。
6. 返回允许访问的字段。

推荐查询：

```sql
SELECT *
FROM providers
WHERE id = $1
  AND tenant_id = $2
  AND deleted_at IS NULL;
```

禁止先根据 ID 查询完整资源，再在业务代码中忘记检查 Tenant ID。

### 8.5 资源创建

创建资源时，Tenant ID 必须来自服务端 Tenant Context。

错误示例：

```go
provider.TenantID = req.TenantID
```

正确示例：

```go
provider.TenantID = tenantContext.TenantID
```

客户端可以提交资源属性，但不能决定资源所属 Tenant。

### 8.6 资源删除

删除资源必须：

- 检查 `resource:delete`。
- 校验资源 Tenant ID。
- 检查资源依赖关系。
- 检查账本或审计数据保留要求。
- 记录删除操作审计。
- 按资源类型决定软删除、停用或归档。

Provider 删除不能直接级联删除 Usage、Cost、Budget 等历史记录。

---

## 9. PostgreSQL RLS 多租户隔离设计

### 9.1 为什么需要 RLS

应用层 Tenant Filter 容易因开发疏忽遗漏。

例如：

```sql
SELECT * FROM providers;
```

如果开发人员忘记增加：

```sql
AND tenant_id = ?
```

可能造成跨租户数据泄露。

PostgreSQL Row Level Security（RLS）可以在数据库层进一步限制查询范围。

建议：

**应用层 Tenant Filter + PostgreSQL RLS 双重隔离。**

### 9.2 Tenant Context 数据库变量

每个业务事务必须设置当前 Tenant ID：

```sql
SET LOCAL app.current_tenant_id = '00000000-0000-0000-0000-000000000001';
```

建议在事务开始后执行：

```sql
SELECT set_config(
    'app.current_tenant_id',
    $1,
    true
);
```

第三个参数 `true` 表示事务局部设置，事务结束后自动恢复。

禁止使用跨事务持久的普通 Session 变量来承载请求级 Tenant Context，否则连接池复用时可能发生租户上下文泄漏。

### 9.3 RLS Policy 示例

以 `providers` 为例：

```sql
ALTER TABLE providers ENABLE ROW LEVEL SECURITY;

ALTER TABLE providers FORCE ROW LEVEL SECURITY;
```

创建策略：

```sql
CREATE POLICY providers_tenant_isolation
ON providers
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

作用：

- SELECT：只能读取当前 Tenant 数据。
- UPDATE：只能更新当前 Tenant 数据。
- DELETE：只能删除当前 Tenant 数据。
- INSERT：只能插入当前 Tenant 数据。

当 Tenant Context 缺失时，表达式结果为 NULL，策略不会允许访问任何 Tenant 行。

### 9.4 Go 数据库事务封装

建议所有业务查询通过统一 Tenant Transaction 执行。

```go
func (r *Repository) WithTenantTx(
    ctx context.Context,
    tenantID uuid.UUID,
    fn func(tx *gorm.DB) error,
) error {
    return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
        if err := tx.Exec(
            "SELECT set_config('app.current_tenant_id', ?, true)",
            tenantID.String(),
        ).Error; err != nil {
            return err
        }

        return fn(tx)
    })
}
```

说明：

- 上例以 GORM 风格演示。
- 正式实现应使用实际数据库驱动支持的参数占位符。
- `SET LOCAL` / `set_config(..., true)` 必须在同一个事务内执行。
- 业务 SQL 必须使用同一个事务连接。
- 不允许设置 Tenant Context 后，又通过全局 DB 对象执行查询。
- 所有事务必须保证提交或回滚。
- 不允许在事务结束后继续使用事务对象。

### 9.5 数据库角色权限

生产环境必须使用专门的应用数据库角色。

建议区分：

| 数据库角色 | 用途 |
|---|---|
| migration_user | 执行数据库迁移 |
| app_user | 正常业务请求 |
| worker_user | Worker 业务处理 |
| readonly_user | 受控只读分析 |
| backup_user | 备份任务 |

关键要求：

- `app_user` 不得拥有 `BYPASSRLS`。
- `worker_user` 不得拥有 `BYPASSRLS`。
- 普通应用角色不应是业务表 Owner。
- 表 Owner 的 RLS 行为必须通过 `FORCE ROW LEVEL SECURITY` 等机制明确控制。
- `migration_user` 仅用于迁移，不允许作为长期业务连接。
- 不允许应用直接使用 PostgreSQL 超级用户账号。
- 只读分析账号也必须受到租户隔离约束。

### 9.6 RLS 与连接池注意事项

必须覆盖以下风险：

1. 事务连接被连接池复用。
2. Tenant Context 设置失败。
3. 查询误用全局 DB。
4. 事务中途切换 Tenant。
5. 并发请求使用相同数据库连接。
6. 后台任务没有 Tenant ID。
7. 流式请求生命周期过长。
8. 事务回滚后连接状态异常。

建议：

- 所有请求级 Tenant Context 都通过事务局部变量设置。
- 禁止在连接级别设置永久 Tenant 变量。
- Repository 只接受 Tenant Transaction 或明确的系统级受控上下文。
- 在开发环境增加 SQL 审计和 Tenant Context 缺失检测。
- 使用真实连接池进行并发隔离测试。

### 9.7 系统级数据访问

某些表可能不属于任何 Tenant，例如：

- 权限定义表。
- 系统级配置表。
- 系统版本信息。
- 全局功能开关。
- 系统级 Provider 模板。

这些表应明确标记为系统级资源。

禁止通过 `tenant_id IS NULL` 就自动获得系统管理员权限。

系统级访问必须通过独立的授权路径，并使用最小权限的数据库操作。

---

## 10. 数据库表结构设计

### 10.1 核心表清单

| 表名 | 用途 |
|---|---|
| tenants | 租户 |
| tenant_memberships | 租户成员关系 |
| roles | 角色 |
| permissions | 权限定义 |
| role_permissions | 角色权限 |
| user_roles | 用户角色 |
| api_key_scopes | API Key 权限范围 |
| resource_grants | 资源级授权 |
| authorization_audit_logs | 授权操作审计 |
| authorization_policy_versions | 权限策略版本 |

### 10.2 Permissions

```sql
CREATE TABLE permissions (
    id UUID PRIMARY KEY,
    code VARCHAR(128) NOT NULL UNIQUE,
    name VARCHAR(128) NOT NULL,
    resource VARCHAR(64) NOT NULL,
    action VARCHAR(64) NOT NULL,
    description TEXT,
    scope VARCHAR(32) NOT NULL DEFAULT 'tenant',
    risk_level VARCHAR(32) NOT NULL DEFAULT 'low',
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_permissions_scope
        CHECK (scope IN ('system', 'tenant')),

    CONSTRAINT chk_permissions_risk
        CHECK (risk_level IN ('low', 'medium', 'high', 'critical'))
);
```

### 10.3 Roles

```sql
CREATE TABLE roles (
    id UUID PRIMARY KEY,
    tenant_id UUID,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    description TEXT,
    scope VARCHAR(32) NOT NULL DEFAULT 'tenant',
    is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
    is_editable BOOLEAN NOT NULL DEFAULT TRUE,
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_roles_scope
        CHECK (scope IN ('system', 'tenant')),

    CONSTRAINT chk_roles_tenant_scope
        CHECK (
            (scope = 'system' AND tenant_id IS NULL)
            OR
            (scope = 'tenant' AND tenant_id IS NOT NULL)
        )
);

CREATE UNIQUE INDEX uk_roles_system_code
ON roles(code)
WHERE tenant_id IS NULL;

CREATE UNIQUE INDEX uk_roles_tenant_code
ON roles(tenant_id, code)
WHERE tenant_id IS NOT NULL;

CREATE INDEX idx_roles_tenant_status
ON roles(tenant_id, status);
```

### 10.4 Role Permissions

```sql
CREATE TABLE role_permissions (
    id UUID PRIMARY KEY,
    role_id UUID NOT NULL REFERENCES roles(id),
    permission_id UUID NOT NULL REFERENCES permissions(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uk_role_permission
        UNIQUE(role_id, permission_id)
);

CREATE INDEX idx_role_permissions_permission
ON role_permissions(permission_id);
```

### 10.5 User Roles

```sql
CREATE TABLE user_roles (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    role_id UUID NOT NULL REFERENCES roles(id),
    assigned_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uk_user_role
        UNIQUE(tenant_id, user_id, role_id)
);

CREATE INDEX idx_user_roles_user_tenant
ON user_roles(tenant_id, user_id);

CREATE INDEX idx_user_roles_role
ON user_roles(tenant_id, role_id);
```

正式实现还应增加复合外键，确保：

- `user_roles.tenant_id` 对应真实 Tenant。
- `user_roles.user_id` 对应有效用户。
- `user_roles.role_id` 对应同一 Tenant 的角色，或明确允许使用的系统角色。

不能仅依赖业务代码保证这些关系。

### 10.6 Resource Grants

```sql
CREATE TABLE resource_grants (
    id UUID PRIMARY KEY,
    tenant_id UUID NOT NULL,
    resource_type VARCHAR(64) NOT NULL,
    resource_id UUID NOT NULL,
    subject_type VARCHAR(32) NOT NULL,
    subject_id UUID NOT NULL,
    permission_code VARCHAR(128) NOT NULL,
    granted_by UUID,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_resource_grant_subject
        CHECK (subject_type IN ('user', 'role', 'service_account'))
);

CREATE INDEX idx_resource_grants_resource
ON resource_grants(
    tenant_id,
    resource_type,
    resource_id
);

CREATE INDEX idx_resource_grants_subject
ON resource_grants(
    tenant_id,
    subject_type,
    subject_id
);
```

第一阶段可以不开放资源授权管理 UI，但应预留数据模型。

### 10.7 API Key Scopes

如果现有 API Key 表采用 JSONB 保存 Scope，可以暂时保持兼容；但如果需要独立管理、审计和查询，建议使用关联表。

```sql
CREATE TABLE api_key_scopes (
    id UUID PRIMARY KEY,
    api_key_id UUID NOT NULL,
    permission_code VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uk_api_key_scope
        UNIQUE(api_key_id, permission_code)
);
```

API Key 所属 Tenant 应由 API Key 主表固定绑定，不允许在 Scope 表中重新定义 Tenant。

### 10.8 授权审计表

```sql
CREATE TABLE authorization_audit_logs (
    id UUID PRIMARY KEY,
    tenant_id UUID,
    actor_user_id UUID,
    actor_api_key_id UUID,
    action VARCHAR(128) NOT NULL,
    resource_type VARCHAR(64),
    resource_id UUID,
    target_user_id UUID,
    old_value JSONB,
    new_value JSONB,
    result VARCHAR(32) NOT NULL,
    reason_code VARCHAR(128),
    request_id VARCHAR(128),
    ip_address INET,
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_auth_audit_tenant_time
ON authorization_audit_logs(tenant_id, created_at DESC);

CREATE INDEX idx_auth_audit_actor_time
ON authorization_audit_logs(actor_user_id, created_at DESC);

CREATE INDEX idx_auth_audit_resource
ON authorization_audit_logs(resource_type, resource_id);
```

审计记录不得保存：

- 明文密码。
- JWT。
- API Key Secret。
- Provider Secret。
- Refresh Token。
- 完整敏感 Prompt。

对于权限变更，`old_value` 和 `new_value` 只保存必要的权限代码、角色 ID 等元数据。

### 10.9 租户复合约束

所有 Tenant 业务表必须优先采用复合约束。

例如 Provider：

```sql
ALTER TABLE providers
ADD CONSTRAINT uk_providers_tenant_id_id
UNIQUE (tenant_id, id);
```

引用 Provider 的业务表：

```sql
FOREIGN KEY (tenant_id, provider_id)
REFERENCES providers(tenant_id, id)
```

这样可以防止某个 Tenant 的业务记录错误关联另一个 Tenant 的 Provider。

对于所有多租户业务表，应逐项检查：

- 是否有 `tenant_id`。
- 是否有租户过滤索引。
- 是否有 RLS。
- 是否有复合外键。
- 是否存在跨租户引用风险。
- 是否有明确的数据保留策略。

---

## 11. 后端 Go 模块设计

### 11.1 目录结构

```text
internal/
├── auth/
│   ├── middleware/
│   ├── session/
│   └── apikey/
│
├── tenant/
│   ├── context.go
│   ├── service.go
│   ├── repository.go
│   └── membership.go
│
├── authorization/
│   ├── principal.go
│   ├── service.go
│   ├── checker.go
│   ├── permission.go
│   ├── resource.go
│   ├── scope.go
│   ├── cache.go
│   ├── middleware.go
│   └── errors.go
│
├── role/
│   ├── handler.go
│   ├── service.go
│   ├── repository.go
│   └── dto.go
│
├── permission/
│   ├── registry.go
│   ├── definitions.go
│   └── seed.go
│
├── audit/
│   ├── service.go
│   ├── repository.go
│   └── events.go
│
└── database/
    ├── tenant_tx.go
    ├── rls.go
    └── transaction.go
```

### 11.2 Principal

统一定义请求主体：

```go
type Principal struct {
    UserID          uuid.UUID
    ServiceAccountID *uuid.UUID
    APIKeyID        *uuid.UUID
    AuthType        string
    IsSystemAdmin   bool
}
```

Principal 由认证中间件建立，不能由普通业务请求参数直接构造。

### 11.3 Authorization Service

```go
type AuthorizationService interface {
    HasPermission(
        ctx context.Context,
        permission string,
    ) error

    CanAccessResource(
        ctx context.Context,
        resourceType string,
        resourceID uuid.UUID,
        action string,
    ) error

    GetEffectivePermissions(
        ctx context.Context,
    ) ([]string, error)

    InvalidateUserPermissions(
        ctx context.Context,
        tenantID uuid.UUID,
        userID uuid.UUID,
    ) error
}
```

### 11.4 中间件设计

建议提供：

```go
RequirePermission("provider:read")
RequirePermission("provider:create")
RequirePermission("usage:read")
RequirePermission("cost:export")
```

示例：

```go
router.GET(
    "/providers",
    auth.RequirePermission("provider:read"),
    providerHandler.List,
)
```

资源级权限不能仅靠路由中间件完成，应在业务 Service 中再次检查具体资源归属。

### 11.5 服务层强制检查

建议 Service 方法内部也执行权限校验。

例如：

```go
func (s *ProviderService) Update(
    ctx context.Context,
    id uuid.UUID,
    req UpdateProviderRequest,
) error {
    if err := s.authz.HasPermission(
        ctx,
        "provider:update",
    ); err != nil {
        return err
    }

    tenantID := tenant.FromContext(ctx)

    provider, err := s.repo.GetByTenant(
        ctx,
        tenantID,
        id,
    )
    if err != nil {
        return err
    }

    if provider == nil {
        return ErrResourceNotFound
    }

    return s.repo.Update(ctx, tenantID, id, req)
}
```

注意：

- 路由中间件负责第一道权限控制。
- Service 负责业务操作授权。
- Repository 负责 Tenant 数据过滤。
- 数据库 RLS 负责最终数据隔离。

不能因为路由已校验权限，就允许 Repository 无 Tenant 约束地访问数据。

---

## 12. API 接口设计

统一前缀：

```text
/api/v1
```

### 12.1 当前用户权限

```http
GET /api/v1/auth/me/permissions
```

响应：

```json
{
  "tenant_id": "uuid",
  "user_id": "uuid",
  "permissions": [
    "provider:read",
    "model:read",
    "usage:read",
    "cost:read"
  ],
  "role_codes": [
    "analyst"
  ],
  "permission_version": 12
}
```

### 12.2 Tenant 成员列表

```http
GET /api/v1/tenants/{tenant_id}/members
```

权限：

```text
membership:read
```

必须检查当前用户对该 Tenant 的 Membership。

### 12.3 邀请成员

```http
POST /api/v1/tenants/{tenant_id}/members
```

权限：

```text
membership:invite
```

请求：

```json
{
  "email": "user@example.com",
  "role_ids": [
    "uuid"
  ]
}
```

服务端必须验证：

- 当前用户拥有邀请权限。
- 当前 Tenant 有效。
- 被邀请用户没有被禁止加入。
- 角色属于当前 Tenant 或允许使用的系统角色。
- 邀请人拥有授予该角色的权限。
- 不得通过邀请流程提升邀请人的权限等级。

### 12.4 角色列表

```http
GET /api/v1/roles
```

权限：

```text
role:read
```

### 12.5 创建角色

```http
POST /api/v1/roles
```

权限：

```text
role:create
```

请求：

```json
{
  "code": "finance_viewer",
  "name": "财务查看者",
  "description": "仅查看成本与预算数据",
  "permission_codes": [
    "cost:read",
    "budget:read"
  ]
}
```

服务端必须验证：

- 所有权限代码存在。
- 所有权限允许 Tenant 使用。
- 不允许创建系统级权限。
- 当前操作者有权授予这些权限。
- 不允许通过角色创建提升权限。

### 12.6 修改角色权限

```http
PUT /api/v1/roles/{role_id}/permissions
```

权限：

```text
role:update
```

请求：

```json
{
  "permission_codes": [
    "provider:read",
    "model:read",
    "usage:read"
  ]
}
```

要求：

- 在数据库事务中完成。
- 记录旧权限和新权限。
- 增加权限版本。
- 使相关用户权限缓存失效。
- 记录审计。
- 检查操作者是否有权授予每个目标权限。

### 12.7 用户角色分配

```http
PUT /api/v1/users/{user_id}/roles
```

权限：

```text
role:assign
```

请求：

```json
{
  "role_ids": [
    "uuid"
  ]
}
```

必须校验用户与角色属于当前 Tenant。

### 12.8 撤销用户角色

```http
DELETE /api/v1/users/{user_id}/roles/{role_id}
```

权限：

```text
role:assign
```

需要防止删除租户最后一个有效管理员的全部管理权限。

### 12.9 查询资源授权

```http
GET /api/v1/resources/{resource_type}/{resource_id}/grants
```

权限：

```text
resource_grant:read
```

### 12.10 创建资源授权

```http
POST /api/v1/resources/{resource_type}/{resource_id}/grants
```

权限：

```text
resource_grant:create
```

第一阶段可仅提供 Service 内部接口，待资源级协作需求明确后再开放完整管理 API。

### 12.11 统一错误响应

无权限：

```json
{
  "error": {
    "code": "AUTHZ_PERMISSION_DENIED",
    "message": "Permission denied",
    "request_id": "req_xxx"
  }
}
```

租户访问被拒绝：

```json
{
  "error": {
    "code": "AUTHZ_TENANT_ACCESS_DENIED",
    "message": "Tenant access denied",
    "request_id": "req_xxx"
  }
}
```

资源不存在或不属于当前 Tenant：

```json
{
  "error": {
    "code": "RESOURCE_NOT_FOUND",
    "message": "Resource not found",
    "request_id": "req_xxx"
  }
}
```

对普通租户用户，资源不存在和资源不属于当前 Tenant 可以统一返回 404，避免泄漏其他租户资源是否存在。

---

## 13. 前端权限控制设计

### 13.1 前端权限定位

Vue 前端权限控制仅用于：

- 菜单显示。
- 路由访问体验。
- 按钮显示。
- 表单操作控制。
- 页面操作提示。

不能代替后端授权。

即使用户通过浏览器开发者工具直接调用 API，后端也必须拒绝未经授权的操作。

### 13.2 Permission Store

建议：

```text
src/
├── stores/
│   ├── auth.ts
│   ├── tenant.ts
│   └── permission.ts
│
├── directives/
│   └── permission.ts
│
├── composables/
│   └── usePermission.ts
│
└── components/
    └── PermissionGate.vue
```

权限 Store：

```ts
interface PermissionState {
  permissions: Set<string>
  roleCodes: string[]
  tenantId: string | null
  version: number
  loaded: boolean
}
```

### 13.3 usePermission

```ts
export function usePermission() {
  const permissionStore = usePermissionStore()

  const hasPermission = (code: string) => {
    return permissionStore.permissions.has(code)
  }

  const hasAnyPermission = (codes: string[]) => {
    return codes.some(code =>
      permissionStore.permissions.has(code)
    )
  }

  const hasAllPermissions = (codes: string[]) => {
    return codes.every(code =>
      permissionStore.permissions.has(code)
    )
  }

  return {
    hasPermission,
    hasAnyPermission,
    hasAllPermissions
  }
}
```

### 13.4 按钮权限控制

```vue
<el-button
  v-if="hasPermission('provider:create')"
  type="primary"
  @click="handleCreate"
>
  创建 Provider
</el-button>
```

也可以封装：

```vue
<PermissionGate permission="provider:create">
  <el-button type="primary">
    创建 Provider
  </el-button>
</PermissionGate>
```

### 13.5 Tenant 切换

切换租户后必须：

1. 请求后端切换接口。
2. 更新当前 Tenant。
3. 重新获取用户权限。
4. 清除旧 Tenant 的业务数据缓存。
5. 重建动态菜单。
6. 检查当前路由是否允许访问。
7. 如果无权访问，跳转到默认首页。

不能只在前端修改 `tenantId`，而不调用后端验证。

### 13.6 前端缓存隔离

所有租户相关的查询缓存必须包含 Tenant ID。

例如：

```ts
const queryKey = [
  'providers',
  tenantStore.currentTenantId
]
```

禁止：

```ts
const queryKey = ['providers']
```

导致不同 Tenant 共享同一个缓存。

如果使用 Pinia 持久化：

- 默认不持久化敏感业务数据。
- Tenant 切换后清理旧数据。
- 退出登录后清除权限和租户状态。
- 不将 Provider Secret、API Key Secret 放入持久化 Store。

---

## 14. Worker、异步任务和后台操作隔离

### 14.1 设计原则

异步任务执行时可能已经脱离原始 HTTP 请求，因此不能依赖请求上下文自动传递 Tenant ID。

任务创建时必须持久化：

```go
type JobContext struct {
    JobID       uuid.UUID
    TenantID    uuid.UUID
    CreatedBy   *uuid.UUID
    RequestID   string
    JobType     string
    CreatedAt   time.Time
}
```

### 14.2 Worker 执行流程

```text
接收 Job
    ↓
验证 Job 数据完整性
    ↓
读取 Job.TenantID
    ↓
验证 Tenant 状态
    ↓
建立 Tenant Context
    ↓
开启 Tenant Transaction
    ↓
执行 RLS 和业务授权检查
    ↓
处理任务
    ↓
写入 Tenant 级结果
    ↓
完成 Job
```

### 14.3 后台任务权限

Worker 不应使用普通用户的无限权限。

建议：

- 每种 Job Type 定义允许的操作权限。
- Worker 使用独立的 Service Principal。
- Service Principal 绑定明确的 Tenant。
- 任务执行前验证任务来源。
- Job 记录 Tenant ID，不允许任务执行时由外部参数覆盖。
- Worker 执行敏感操作必须留下审计记录。
- 失败重试必须保持原 Tenant ID 和幂等键。

### 14.4 定时任务

例如：

- Usage 统计聚合。
- Cost 账本对账。
- Budget 周期重置。
- Prompt 优化记录清理。
- Provider 健康检查。

租户级任务必须按 Tenant 分批执行，不能通过一次无约束的全表查询处理所有租户数据。

系统级任务必须明确标记其系统身份与数据访问范围。

---

## 15. 缓存、导出和其他数据通道隔离

### 15.1 Redis 缓存

缓存 Key 必须包含 Tenant ID：

```text
tenant:{tenant_id}:provider:{provider_id}
tenant:{tenant_id}:usage:{date}
tenant:{tenant_id}:cost:{date}
tenant:{tenant_id}:permissions:{user_id}
```

不能将不同 Tenant 的业务结果写入同一个无隔离缓存 Key。

缓存 Value 中建议也包含：

```json
{
  "tenant_id": "uuid",
  "data_version": 12
}
```

读取时进行必要的一致性校验。

### 15.2 对象存储

未来如果增加：

- Prompt 导出。
- Usage 报表。
- Cost 报表。
- 日志附件。
- 模型评估文件。

对象存储路径必须带 Tenant：

```text
tenants/{tenant_id}/exports/{file_id}
```

下载时必须重新检查 Tenant 和资源权限。

不能因为用户知道文件 URL 就允许访问。

### 15.3 数据导出

导出权限必须单独控制：

```text
usage:export
cost:export
audit:export
```

导出流程：

1. 检查导出权限。
2. 校验 Tenant Context。
3. 生成租户范围内的查询任务。
4. 记录导出任务。
5. 生成文件。
6. 绑定 Tenant ID 和创建者。
7. 下载时再次检查权限。
8. 超时删除临时文件。

导出数据可能包含敏感信息，应设置文件有效期、访问审计和下载次数限制。

### 15.4 日志和 Trace

业务日志必须携带：

- tenant_id（必要时使用内部标识）。
- user_id 或 service_account_id。
- request_id。
- trace_id。
- resource_id。
- action。

但不得直接把 Tenant ID、User ID 当作可授权依据。

日志查询本身也需要租户隔离，不能因为日志平台可以查询全部数据就绕过权限体系。

### 15.5 SSE 和 WebSocket

实时连接建立时：

1. 完成身份认证。
2. 校验 Tenant Membership。
3. 校验订阅资源权限。
4. 将 Tenant Context 绑定到连接。
5. 每条消息只推送该 Tenant 可见数据。

Tenant 切换、用户停用或 Session 撤销时，应关闭或重新校验现有连接。

---

## 16. 超级管理员与 Break-glass 机制

### 16.1 设计目标

系统管理员在生产环境中可能需要处理租户故障，但不能因此获得无条件、不可追踪的跨租户数据访问能力。

建议区分：

- 系统管理权限。
- 租户业务管理权限。
- 紧急访问权限。

### 16.2 Break-glass 流程

```text
管理员提出紧急访问申请
    ↓
填写 Tenant、目标资源和原因
    ↓
执行强认证
    ↓
检查审批要求
    ↓
生成短时授权
    ↓
访问指定资源
    ↓
完整记录操作
    ↓
授权自动失效
    ↓
事后审计
```

### 16.3 安全限制

- 必须明确指定目标 Tenant。
- 必须明确访问资源类型。
- 必须说明访问原因。
- 必须设置有效期。
- 不能默认获得 Provider Secret 或 API Key Secret。
- 不允许通过 Break-glass 绕过数据加密。
- 所有操作必须写入不可随意修改的审计记录。
- 高风险操作建议双人审批。
- Break-glass 授权结束后立即撤销。

第一阶段如果暂不实现完整审批 UI，也必须确保普通 System Admin 接口不会隐式拥有无限制租户数据读取能力。

---

## 17. 安全防护与常见攻击场景

### 17.1 越权访问

攻击方式：

用户修改 URL 中的资源 ID，尝试访问其他 Tenant 的 Provider。

防护：

- Service 层检查资源 Tenant ID。
- Repository 查询包含 Tenant ID。
- PostgreSQL RLS 强制隔离。
- 资源不存在时统一返回 404。
- 记录异常访问事件。

### 17.2 Tenant ID 伪造

攻击方式：

用户修改：

```http
X-Tenant-ID: another-tenant-id
```

防护：

- Header 只表达请求目标，不作为可信授权来源。
- 必须校验 Membership。
- API Key Tenant 固定绑定。
- Tenant Context 由服务端建立。

### 17.3 角色提升

攻击方式：

普通用户通过修改请求，将自身角色设置为：

```json
{
  "role": "system_admin"
}
```

防护：

- 不接受客户端直接指定角色。
- 角色分配必须校验授权者权限。
- 系统角色不能由租户普通接口分配。
- 角色变更必须审计。

### 17.4 IDOR

攻击方式：

通过猜测或获取资源 ID 访问其他用户或租户的数据。

防护：

- 所有资源操作增加 Tenant 条件。
- 所有资源 ID 必须重新授权。
- UUID 不能代替权限验证。
- 敏感资源采用资源级授权。

### 17.5 RLS 绕过

攻击方式：

应用使用数据库超级用户或拥有 `BYPASSRLS` 权限的账号执行查询。

防护：

- 应用数据库角色最小权限。
- 禁止普通应用连接使用超级用户。
- 开启并强制 RLS。
- 对 RLS 配置进行自动化测试。
- 数据库连接权限纳入安全审计。

### 17.6 权限缓存滞后

攻击方式：

用户被撤销角色后，仍然通过旧缓存访问资源。

防护：

- 权限版本号。
- 短 TTL。
- 主动失效。
- 高风险操作重新检查数据库。
- 用户停用和 API Key 撤销采用快速失效机制。

### 17.7 Worker Tenant 伪造

攻击方式：

攻击者构造 Job 数据，将 Tenant ID 改成其他租户。

防护：

- Job 只能通过受控服务创建。
- Worker 验证任务来源。
- Tenant ID 在创建时写入持久记录。
- Worker 不接受任意外部 Tenant ID 覆盖。
- Job 执行前校验租户状态和资源归属。

### 17.8 通配权限错误

攻击方式：

错误的字符串前缀判断导致：

```text
provider:*
```

意外匹配：

```text
provider_admin:delete
```

防护：

- 使用明确的 Permission Registry。
- 通配权限使用结构化匹配。
- 默认不支持模糊匹配。
- 对所有通配规则编写单元测试。

---

## 18. 监控、审计与告警

### 18.1 关键监控指标

| 指标 | 说明 |
|---|---|
| authz_check_total | 权限检查次数 |
| authz_denied_total | 权限拒绝次数 |
| authz_cache_hit_ratio | 权限缓存命中率 |
| tenant_context_missing_total | Tenant Context 缺失次数 |
| rls_policy_violation_total | RLS 隔离拒绝次数 |
| cross_tenant_access_attempt_total | 跨租户访问尝试次数 |
| role_change_total | 角色变更次数 |
| permission_change_total | 权限变更次数 |
| api_key_scope_change_total | API Key Scope 变更次数 |
| break_glass_access_total | 紧急访问次数 |

### 18.2 安全告警

以下情况应触发告警：

- 同一用户短时间大量权限拒绝。
- 同一用户连续访问其他 Tenant 资源。
- 系统管理员频繁执行租户敏感数据访问。
- 租户最后一个管理员被删除或降权。
- 角色权限突然大幅增加。
- API Key Scope 突然扩大。
- RLS Tenant Context 缺失。
- 应用数据库角色权限发生变化。
- Worker 执行未知 Tenant 的任务。

### 18.3 审计事件

建议统一事件代码：

```text
TENANT_CREATED
TENANT_SUSPENDED
TENANT_MEMBERSHIP_CREATED
TENANT_MEMBERSHIP_REMOVED
TENANT_SWITCHED
ROLE_CREATED
ROLE_UPDATED
ROLE_DELETED
ROLE_ASSIGNED
ROLE_REVOKED
PERMISSION_CHANGED
RESOURCE_GRANT_CREATED
RESOURCE_GRANT_REVOKED
API_KEY_SCOPE_UPDATED
AUTHZ_PERMISSION_DENIED
CROSS_TENANT_ACCESS_DENIED
BREAK_GLASS_REQUESTED
BREAK_GLASS_APPROVED
BREAK_GLASS_REVOKED
```

---

## 19. 配置设计

建议统一配置：

```yaml
authorization:
  enabled: true

  default_policy: deny

  permission_cache:
    enabled: true
    ttl_seconds: 60
    version_check: true

  resource_authorization:
    enabled: true
    default_scope: tenant

  tenant:
    require_membership: true
    allow_user_tenant_switch: true
    reject_suspended_tenant: true

  api_key:
    enforce_scopes: true
    enforce_tenant_binding: true
    enforce_model_allowlist: true

  database:
    rls_enabled: true
    tenant_context_variable: app.current_tenant_id
    require_tenant_transaction: true

  audit:
    enabled: true
    log_permission_changes: true
    log_denied_access: true
    log_role_assignment: true

  break_glass:
    enabled: false
    require_reason: true
    require_approval: true
    max_duration_minutes: 30
```

注意：

- 生产环境不得通过普通配置关闭 Tenant 隔离。
- `rls_enabled` 在生产环境必须强制开启，不能由租户管理员修改。
- 关闭授权模块只能用于受控测试环境。
- 系统安全配置必须由部署级配置或系统管理员控制。

---

## 20. 测试策略

### 20.1 单元测试

必须覆盖：

- 权限代码解析。
- 角色权限查询。
- 多角色权限合并。
- Tenant Membership 检查。
- API Key Scope 交集。
- 资源级授权。
- 角色授予边界。
- 通配权限匹配。
- 权限缓存失效。
- 系统管理员特殊权限。
- Break-glass 授权过期。

### 20.2 集成测试

必须创建：

```text
Tenant A
  User A1
  User A2
  Provider A1

Tenant B
  User B1
  Provider B1
```

测试矩阵：

| 场景 | 预期结果 |
|---|---|
| A1 访问 A1 Provider | 允许，前提是有权限 |
| A1 访问 B1 Provider | 拒绝 |
| B1 访问 A1 Provider | 拒绝 |
| A1 修改 B1 Provider | 拒绝 |
| A1 使用 B Tenant ID 创建 Provider | 拒绝 |
| A1 查询 B Tenant Usage | 拒绝 |
| A1 导出 B Tenant Cost | 拒绝 |
| A1 访问被停用 Tenant | 拒绝 |
| A1 被撤销 Membership 后访问 | 拒绝 |
| API Key 访问其他 Tenant | 拒绝 |
| API Key 调用未授权模型 | 拒绝 |
| Worker 执行其他 Tenant Job | 拒绝 |

### 20.3 PostgreSQL RLS 测试

必须使用真实 PostgreSQL 测试环境，不能只用 Mock Repository。

测试内容：

1. Tenant A 查询只能看到 A 数据。
2. Tenant B 查询只能看到 B 数据。
3. 不设置 Tenant Context 时查询不到 Tenant 数据。
4. 不设置 Tenant Context 时不能插入 Tenant 数据。
5. 使用 Tenant A Context 更新 B 数据，影响行数为零或被拒绝。
6. 使用 Tenant A Context 删除 B 数据，影响行数为零或被拒绝。
7. Tenant A 无法关联 Tenant B 的 Provider。
8. 事务提交后连接复用不能泄漏 Tenant Context。
9. 事务回滚后连接复用不能泄漏 Tenant Context。
10. 并发请求不会相互覆盖 Tenant Context。
11. `app_user` 无法绕过 RLS。
12. `worker_user` 无法绕过 RLS。
13. 表 Owner 和迁移账号的 RLS 行为符合设计。

### 20.4 前端测试

- 无权限菜单不显示。
- 无权限按钮不显示。
- 手工输入受保护页面路径时正确处理。
- Tenant 切换后重新加载权限。
- Tenant 切换后清除旧租户缓存。
- 用户退出后清除权限状态。
- API 返回 403 时正确提示。
- API 返回 404 时不泄露其他 Tenant 资源信息。

### 20.5 安全测试

必须增加：

- IDOR 测试。
- Tenant ID 伪造测试。
- Role Escalation 测试。
- API Key Scope 绕过测试。
- RLS 绕过测试。
- 并发权限撤销测试。
- 缓存权限滞后测试。
- Worker 上下文伪造测试。
- 导出文件跨租户下载测试。
- SSE/WebSocket 跨租户订阅测试。

---

## 21. 开发实施计划

### Phase 1：权限基础设施

任务：

- 建立 Permission Registry。
- 建立 Tenant Context。
- 建立 Authorization Service。
- 建立统一授权中间件。
- 建立 Tenant Transaction。
- 建立统一错误码。
- 建立授权审计事件。

交付：

- 可用的权限判断基础能力。
- Tenant Context 自动建立。
- 所有受保护 API 可以使用统一授权机制。

### Phase 2：RBAC 数据模型

任务：

- 创建 tenants。
- 创建 tenant_memberships。
- 创建 roles。
- 创建 permissions。
- 创建 role_permissions。
- 创建 user_roles。
- 创建 api_key_scopes。
- 初始化预置角色和权限。
- 实现角色管理 API。

交付：

- 用户可以加入 Tenant。
- Tenant 管理员可以管理租户成员和角色。
- 角色权限能够正确分配和撤销。

### Phase 3：数据库隔离

任务：

- 梳理所有 Tenant 业务表。
- 增加 Tenant ID。
- 增加复合索引。
- 增加复合外键。
- 配置 PostgreSQL RLS。
- 配置最小权限数据库账号。
- 实现 Tenant Transaction。
- 编写 RLS 并发测试。

交付：

- 所有核心业务表具备租户隔离。
- 应用层与数据库层双重保护。
- 无 Tenant Context 时默认拒绝访问。

### Phase 4：API 与前端集成

任务：

- 完成当前用户权限接口。
- 完成 Tenant 切换接口。
- 完成角色管理接口。
- 完成成员管理接口。
- 完成 API Key Scope 校验。
- 完成 Permission Store。
- 完成动态菜单和按钮权限。
- 完成租户切换后的缓存清理。

交付：

- 管理后台支持租户和权限管理。
- 不同角色看到不同菜单和操作入口。

### Phase 5：全模块权限接入

对以下模块逐一增加授权：

- Provider。
- Model Registry。
- Prompt Engine。
- Router。
- Quality。
- Usage。
- Cost。
- Budget。
- API Key。
- Dashboard。
- Audit。
- System Config。

每个模块必须完成：

1. Permission Code 注册。
2. API 授权中间件。
3. Service 层资源检查。
4. Repository Tenant Filter。
5. RLS 策略。
6. 审计事件。
7. 单元和集成测试。

### Phase 6：安全验收

任务：

- 执行跨租户渗透测试。
- 检查数据库角色。
- 检查所有 Repository 查询。
- 检查 Worker Tenant Context。
- 检查 Redis 和对象存储隔离。
- 检查导出与实时推送。
- 检查权限缓存失效。
- 检查管理员操作审计。

完成后才能进入生产部署。

---

## 22. AI 编程工具执行任务书

### 22.1 总体开发约束

AI 编程工具必须遵守：

1. 先检查现有 MF-10-002 认证、Session、API Key 实现。
2. 不得重复创建用户认证体系。
3. 不得改变已有 JWT 和 API Key 的基本协议，除非有明确迁移方案。
4. 所有业务请求必须建立可信 Tenant Context。
5. 不得使用请求参数直接设置资源 Tenant ID。
6. 不得只依赖前端权限控制。
7. 所有租户业务表必须纳入 RLS 评估。
8. 不得让应用数据库角色拥有 `BYPASSRLS`。
9. 不得在连接池中使用跨请求持久化 Tenant 变量。
10. 不得把 System Admin 权限简单实现为跳过所有检查。
11. 所有权限变更必须可审计。
12. 所有权限缓存必须具备失效机制。
13. 所有跨租户访问必须默认拒绝。
14. 所有敏感操作必须有测试。

### 22.2 推荐开发顺序

```text
AUTHZ-001 Permission Registry
AUTHZ-002 Tenant Context
AUTHZ-003 Tenant Membership
AUTHZ-004 RBAC Database Schema
AUTHZ-005 Authorization Service
AUTHZ-006 Permission Middleware
AUTHZ-007 Resource Authorization
AUTHZ-008 API Key Scope Integration
AUTHZ-009 PostgreSQL RLS
AUTHZ-010 Tenant Transaction
AUTHZ-011 Role Management API
AUTHZ-012 Membership Management API
AUTHZ-013 Frontend Permission Store
AUTHZ-014 Tenant Switch
AUTHZ-015 Worker Tenant Isolation
AUTHZ-016 Cache Isolation
AUTHZ-017 Export Isolation
AUTHZ-018 Authorization Audit
AUTHZ-019 Cross-Tenant Integration Tests
AUTHZ-020 Security Acceptance
```

### 22.3 AI 编程任务提示词

```text
你正在开发 ModelFlow AI 项目。

当前任务：
实现 MF-10-003《RBAC 角色权限、资源授权与多租户隔离详细设计说明书 V1.0》。

技术栈：
- Backend: Go
- Frontend: Vue 3 + TypeScript
- Database: PostgreSQL
- Deployment: Docker Compose
- Cache: Redis（如果项目已经启用）

开发要求：

1. 首先检查现有项目代码、数据库结构和 MF-10-002 认证模块。
2. 输出当前实现与设计文档之间的差异。
3. 不要重复创建已有功能。
4. 先实现 Permission Registry、Tenant Context 和 Authorization Service。
5. 实现 Tenant Membership 和 RBAC 数据表。
6. 实现用户角色、角色权限和 API Key Scope 的组合授权。
7. 实现资源级 Tenant Ownership 检查。
8. 为所有租户业务表配置 PostgreSQL RLS。
9. 使用事务局部 Tenant Context，禁止连接级持久 Tenant 变量。
10. 应用数据库账号禁止 BYPASSRLS。
11. 所有业务 Repository 必须使用 Tenant-aware 查询。
12. 实现租户切换、权限缓存失效和前端权限 Store。
13. Worker、缓存、导出、SSE/WebSocket 必须保持租户隔离。
14. 所有权限变更必须记录审计。
15. 不允许使用 System Admin 身份绕过所有业务检查。
16. 不允许将 API Key Scope 当作独立于 Tenant 授权的权限来源。

代码要求：

- 使用清晰的接口和模块边界。
- Go 代码必须支持 context.Context。
- 数据库操作必须使用事务。
- SQL 必须参数化。
- 关键授权逻辑必须有单元测试。
- RLS 必须使用真实 PostgreSQL 集成测试。
- 前端权限仅用于 UI，不作为安全边界。
- 错误响应使用统一错误码。
- 不得记录任何明文密钥或敏感凭证。

执行方式：

第一步：检查现有代码并输出差异分析。
第二步：给出数据库迁移计划。
第三步：实现权限基础设施。
第四步：实现 RBAC 和 Tenant Membership。
第五步：实现 RLS 和 Tenant Transaction。
第六步：实现 API 与前端权限集成。
第七步：实现 Worker 和其他数据通道隔离。
第八步：执行测试和安全检查。

每个阶段完成后：
- 输出修改文件清单。
- 输出关键代码实现。
- 执行测试。
- 输出测试结果。
- 列出尚未完成的事项。
- 不得虚构测试通过结果。

最终交付必须能够通过跨租户隔离测试和权限提升测试。
```

---

## 23. 验收标准

### 23.1 功能验收

| 编号 | 验收项 | 优先级 |
|---|---|---|
| AUTHZ-001 | 支持 Tenant 创建与状态管理 | P0 |
| AUTHZ-002 | 支持用户加入多个 Tenant | P0 |
| AUTHZ-003 | 支持 Tenant Membership 状态控制 | P0 |
| AUTHZ-004 | 支持预置角色 | P0 |
| AUTHZ-005 | 支持自定义角色 | P1 |
| AUTHZ-006 | 支持角色权限关联 | P0 |
| AUTHZ-007 | 支持用户角色分配与撤销 | P0 |
| AUTHZ-008 | 支持细粒度 Permission Code | P0 |
| AUTHZ-009 | 支持 API Key Scope | P0 |
| AUTHZ-010 | 支持资源级 Tenant Ownership 检查 | P0 |
| AUTHZ-011 | 支持当前用户权限查询 | P0 |
| AUTHZ-012 | 支持 Tenant 切换 | P0 |
| AUTHZ-013 | 支持权限缓存失效 | P0 |
| AUTHZ-014 | 支持授权操作审计 | P0 |
| AUTHZ-015 | 支持 Worker Tenant Context | P0 |
| AUTHZ-016 | 支持租户级数据导出隔离 | P1 |
| AUTHZ-017 | 支持资源级授权 | P1 |
| AUTHZ-018 | 支持 Break-glass | P2 |

### 23.2 安全验收

| 编号 | 验收项 | 优先级 |
|---|---|---|
| AUTHZ-019 | 跨租户读取被拒绝 | P0 |
| AUTHZ-020 | 跨租户修改被拒绝 | P0 |
| AUTHZ-021 | 跨租户删除被拒绝 | P0 |
| AUTHZ-022 | Tenant ID 伪造被拒绝 | P0 |
| AUTHZ-023 | 普通用户不能提升为管理员 | P0 |
| AUTHZ-024 | API Key 不能突破 Scope | P0 |
| AUTHZ-025 | API Key 不能跨 Tenant 使用 | P0 |
| AUTHZ-026 | RLS 无 Tenant Context 时默认拒绝 | P0 |
| AUTHZ-027 | 应用数据库账号不能绕过 RLS | P0 |
| AUTHZ-028 | 连接池不会发生 Tenant Context 泄漏 | P0 |
| AUTHZ-029 | Worker 不会跨 Tenant 执行任务 | P0 |
| AUTHZ-030 | Redis 缓存不会跨 Tenant 混用 | P0 |
| AUTHZ-031 | 导出文件不能跨 Tenant 下载 | P1 |
| AUTHZ-032 | 权限撤销后缓存及时失效 | P0 |
| AUTHZ-033 | 最后一个租户管理员受到保护 | P0 |
| AUTHZ-034 | 所有高风险授权操作有审计记录 | P0 |

### 23.3 上线门槛

以下条件必须全部满足：

- P0 功能验收通过。
- P0 安全验收通过。
- PostgreSQL RLS 集成测试通过。
- 至少两个 Tenant 的跨租户测试通过。
- 数据库应用角色无 RLS 绕过能力。
- API Key 权限交集逻辑通过。
- Tenant 切换不会残留旧权限和旧数据。
- Worker 任务不会丢失 Tenant Context。
- 角色和权限修改均可审计。
- 不存在已知的 P0 跨租户数据泄露问题。

---

## 24. 设计决策总结

ModelFlow AI 第一阶段采用以下实现方案：

| 设计项 | 最终方案 |
|---|---|
| 权限模型 | RBAC |
| 资源授权 | RBAC + Resource Ownership |
| 多租户隔离 | Tenant ID + PostgreSQL RLS |
| 授权策略 | Default Deny |
| 权限命名 | resource:action |
| 用户角色 | User + Tenant Membership + Role |
| API Key | 固定 Tenant + Scope |
| 数据访问 | Application Filter + RLS |
| Tenant Context | 服务端可信上下文 |
| 数据库上下文 | Transaction-local Tenant Variable |
| 权限缓存 | Tenant 隔离 + 版本号 + TTL |
| Worker | Service Principal + Tenant Context |
| 系统管理员 | 系统级权限与租户数据访问分离 |
| 审计 | 追加式授权审计记录 |
| 前端 | 仅负责权限展示和交互控制 |

**最重要的实施要求：**

ModelFlow AI 的多租户隔离不能只依赖开发人员在 SQL 中记得添加 `tenant_id` 条件。必须通过可信 Tenant Context、应用层授权、Repository Tenant Filter、PostgreSQL RLS 和跨租户自动化测试共同保证。

尤其要避免两个高风险实现错误：

1. 使用 PostgreSQL 超级用户或 `BYPASSRLS` 账号运行普通业务服务，导致 RLS 形同虚设。
2. 使用连接级持久化 Tenant 变量配合数据库连接池，导致请求之间发生 Tenant Context 泄漏。

这两个问题必须在生产上线前通过真实 PostgreSQL 集成测试验证。

---

## 附录 B：V1.0.1 RLS 落地实现（2026-11-25，P0-3）

上文第 9 章的「应用层 Filter + PostgreSQL RLS 双重隔离」已完成数据库层部分。

### B.1 已落地组件

| 层 | 组件 | 说明 |
|---|---|---|
| 数据 | `migrations/0021_rls_tenant_isolation.up.sql` | 为 16 张含 `tenant_id` 的表启用 RLS（9 张严格 + 7 张系统级可空）；策略 `rls_row_visible(tenant_id)`：`app_platform_scope() OR tenant_id IS NULL OR tenant_id = current_tenant_id()`。后续 0022/0023/0024 再覆盖 `model_quality_profiles` / `sandbox_jobs` / `routing_privacy_settings`，0031 对 7 张无 `tenant_id` 的子表按父表归属补策略，合计 26 张受 RLS 保护 |
| 上下文 | `current_tenant_id()` / `app_platform_scope()` | 读取事务级 GUC `app.current_tenant_id` / `app.rls_platform`；缺失时返回 NULL/off → **默认拒绝** |
| 角色 | `mf_app` | `NOLOGIN / NOSUPERUSER / NOBYPASSRLS`，仅用于 `SET ROLE` 直连验证与将来切换应用账号；已授予全部业务表 DML 权限与默认权限 |
| 应用 | `internal/database/rls.go` | `WithTenant(ctx, id)`、`WithPlatformScope(ctx)`、`BeginTenantTx(ctx, opts)`（首语句 `set_config(..., true)` 事务级注入，提交/回滚即失效）、`SetTenantOnConn`（供独占连接/事务使用） |
| 中间件 | `gateway/middleware.NewAuth` | 认证成功后由 `withRLSContext` 把主体租户注入 context；持 `tenant:switch` 且显式指定其他租户时标记平台作用域 |

### B.2 策略分组

- **严格表（tenant_id NOT NULL，9 张）**：`budget_accounts`、`iam_api_keys`、`iam_users`、`model_registry`、`prompt_templates`、`provider_configs`、`quality_results`、`request_records`、`usage_ledger`。策略名 `tenant_isolation`。
- **系统级表（tenant_id 可空，7 张）**：`audit_logs`、`context_compression_runs`、`iam_roles`、`outbox_events`、`prompt_optimization_runs`、`router_decisions`、`worker_tasks`。策略名 `tenant_isolation_with_system`，允许 `tenant_id IS NULL` 的系统级行（内置角色、系统审计事件、后台任务）对租户可见，非 NULL 行仍严格隔离。
- **后续增量（0022/0023/0024，各 1 张）**：`model_quality_profiles`、`sandbox_jobs`、`routing_privacy_settings`，策略名 `tenant_isolation`。
- **纵深防御（0031，7 张无 `tenant_id` 的子表）**：`provider_credentials`、`iam_refresh_tokens`、`call_records`、`budget_reservations`、`prompt_optimization_snapshots`、`prompt_template_versions`、`routing_strategy_versions`，用 `rls_parent_visible()` 经父表归属判定，孤儿行默认拒绝。合计受 RLS 保护的表为 26 张。

两层策略均含 `WITH CHECK`，因此跨租户写入同样被拒绝。

### B.3 关键工程决策

1. **GUC 统一为 `app.current_tenant_id`**（安全规范主流写法），封装 SQL 函数 `current_tenant_id()` 供策略与手工核查复用，消除文档中 `app.tenant_id` 的歧义。
2. **平台跨租户用 `app.rls_platform=on` 显式开关**，而非 BYPASSRLS 账号或超级用户；开关由网关在 RBAC（`tenant:switch`）通过后才写入 context，且为事务级，不跨请求残留。
3. **事务级而非连接级**：`BeginTenantTx` 使用 `set_config(..., true)`，避免连接池复用导致租户上下文泄漏（对应上文结尾的高风险实现错误 2）。
4. **当前应用账号仍是 `modelflow`（SUPERUSER + BYPASSRLS + owner）**，PostgreSQL 不对其应用 RLS —— 这正是上文结尾警示的高风险实现错误 1。策略与工具链已就位，但**要让数据库层真正兜住应用层的过滤遗漏，必须把应用连接切换为 `mf_app` 这类非特权角色**，属后续运维变更，上线前必须完成。

### B.4 验收记录（2026-11-25 实测）

以 `SET ROLE mf_app` 模拟受 RLS 约束的直连账号：

| 场景 | 结果 |
|---|---|
| 无租户上下文查询 `iam_users` | ✅ 0 行（默认拒绝） |
| 设租户 A 查询 | ✅ 仅见 A 的 2 个用户 |
| 设租户 B 查询 | ✅ 仅见 B 的 1 个用户 |
| `app.rls_platform=on` | ✅ 见全部 11 个用户 |
| 以租户 A 身份写入租户 B 的 Provider | ✅ 被 `WITH CHECK` 拒绝 |
| 租户 A 查询系统级 `iam_roles`（tenant_id NULL） | ✅ 可见 |
| `BeginTenantTx` 后新事务无 context | ✅ GUC 为空，无连接池泄漏 |

另含 5 个集成测试（`internal/database/rls_integration_test.go`）与全量 `go test ./...`，均通过。
