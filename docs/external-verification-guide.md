# ModelFlow AI 外部调用与效果验证指南

> 本文档提供可直接复制运行的 PowerShell 命令，覆盖所有核心模块的端到端验证。
> 前置：服务已启动（http://localhost:8080 可访问），管理员账号 `admin@modelflow.local / admin123`。

## 目录

- [0. 服务健康检查](#0-服务健康检查)
- [1. 获取 JWT 令牌](#1-获取-jwt-令牌)
- [2. 用户管理与 RBAC 验证](#2-用户管理与-rbac-验证)
- [3. API Key 治理验证](#3-api-key-治理验证)
- [4. Prompt 规则配置验证](#4-prompt-规则配置验证)
- [5. 多租户隔离验证](#5-多租户隔离验证)
- [6. 模型管理筛选与批量删除](#6-模型管理筛选与批量删除)
- [7. OpenAI 兼容接口验证](#7-openai-兼容接口验证)
- [8. 预算并发控制验证](#8-预算并发控制验证)
- [9. 前端界面验证](#9-前端界面验证)
- [10. 自动化验收脚本](#10-自动化验收脚本)

---

## 0. 服务健康检查

```powershell
# 检查服务是否运行
curl -s http://localhost:8080/health
# 预期: {"status":"ok","version":"..."}

# 如未启动，前往 D:\modelflow\release\win-launcher\modelflow-win-1.0.0\ 双击 modelflow-start.exe
# 等待出现 "启动完成！浏览器地址: http://localhost:8080/"
```

---

## 1. 获取 JWT 令牌

所有管理 API（`/api/v1/*`）需要 JWT 认证。

```powershell
$LOGIN = curl -s -X POST http://localhost:8080/api/v1/auth/login `
  -H 'Content-Type: application/json' `
  -d '{"email":"admin@modelflow.local","password":"admin123"}'
$JWT = ($LOGIN | ConvertFrom-Json).data.access_token
$H = @{ Authorization = "Bearer $JWT" }
Write-Host "JWT 长度: $($JWT.Length)"
# 预期输出: JWT 长度: 468（约）
```

---

## 2. 用户管理与 RBAC 验证

### 2.1 列出当前用户

```powershell
curl -s http://localhost:8080/api/v1/users @H | ConvertFrom-Json | Select-Object -Expand data
```

### 2.2 查看权限目录

```powershell
curl -s http://localhost:8080/api/v1/permissions @H | ConvertFrom-Json | Select-Object -Expand data
# 预期: 列出所有权限字符串，如 dashboard:read, provider:write, chat:execute 等
```

### 2.3 列出角色

```powershell
curl -s http://localhost:8080/api/v1/roles @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object id, name, is_builtin, permissions
# 预期: 至少看到 admin, operator, viewer 三个内置角色
```

### 2.4 创建 viewer 用户

```powershell
curl -s -X POST http://localhost:8080/api/v1/users @H `
  -H 'Content-Type: application/json' `
  -d '{"email":"viewer@test.local","full_name":"Test Viewer","role_id":"00000000-0000-0000-0000-0000000000a3","password":"viewerpass123"}' | ConvertFrom-Json
```

### 2.5 验证越权防护

```powershell
# 用 viewer 登录
$V_LOGIN = curl -s -X POST http://localhost:8080/api/v1/auth/login `
  -H 'Content-Type: application/json' `
  -d '{"email":"viewer@test.local","password":"viewerpass123"}'
$V_JWT = ($V_LOGIN | ConvertFrom-Json).data.access_token

# 尝试写操作（应返回 403）
curl -s -X POST http://localhost:8080/api/v1/providers `
  -H "Authorization: Bearer $V_JWT" `
  -H 'Content-Type: application/json' `
  -d '{"name":"should-fail","provider_type":"openai_compatible","base_url":"http://x/v1"}'
# 预期: {"code":"FORBIDDEN","message":"insufficient permission: provider:write"}
```

---

## 3. API Key 治理验证

### 3.1 列出当前 API Key

```powershell
curl -s http://localhost:8080/api/v1/api-keys @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object name, key_prefix, status, owner_email
```

### 3.2 创建新 API Key

```powershell
$NEW_KEY_RESP = curl -s -X POST http://localhost:8080/api/v1/api-keys @H `
  -H 'Content-Type: application/json' `
  -d '{"name":"test-key-1"}' | ConvertFrom-Json
$NEW_KEY = $NEW_KEY_RESP.data.api_key
$KEY_ID  = $NEW_KEY_RESP.data.record.id
Write-Host "新 key: $NEW_KEY"
# 重要: 明文仅显示一次，请立即保存
```

### 3.3 用新 Key 调用 /v1 接口

```powershell
curl -s -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $NEW_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"auto","messages":[{"role":"user","content":"hi"}],"max_tokens":30}' | ConvertFrom-Json | Select-Object -Expand choices
# 预期: 返回模型响应（owner=admin 有 chat:execute 权限）
```

### 3.4 禁用 Key → 验证失效

```powershell
# 禁用
curl -s -X POST "http://localhost:8080/api/v1/api-keys/$KEY_ID/status" @H `
  -H 'Content-Type: application/json' -d '{"status":"disabled"}' | ConvertFrom-Json

# 再调 /v1（应 401）
curl -s -o NUL -w "禁用后 /v1 返回: %{http_code}\n" `
  -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $NEW_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"auto","messages":[{"role":"user","content":"hi"}]}'
# 预期输出: 禁用后 /v1 返回: 401
```

### 3.5 启用 Key → 验证恢复

```powershell
curl -s -X POST "http://localhost:8080/api/v1/api-keys/$KEY_ID/status" @H `
  -H 'Content-Type: application/json' -d '{"status":"active"}' | Out-Null

curl -s -o NUL -w "启用后 /v1 返回: %{http_code}\n" `
  -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $NEW_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"auto","messages":[{"role":"user","content":"hi"}]}'
# 预期输出: 启用后 /v1 返回: 200
```

### 3.6 吊销 Key（终态，不可恢复）

```powershell
curl -s -X DELETE "http://localhost:8080/api/v1/api-keys/$KEY_ID" @H | ConvertFrom-Json

curl -s -o NUL -w "吊销后 /v1 返回: %{http_code}\n" `
  -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $NEW_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"auto","messages":[{"role":"user","content":"hi"}]}'
# 预期输出: 吊销后 /v1 返回: 401
```

---

## 4. Prompt 规则配置验证

### 4.1 读取当前规则配置

```powershell
curl -s http://localhost:8080/api/v1/prompts/rules @H | ConvertFrom-Json | Select-Object -Expand data
# 预期: 返回完整 RuleConfig 对象（version, optimize_system, min_size_ratio 等）
```

### 4.2 修改规则（启用 System 裁剪 + 放宽压缩比例）

```powershell
curl -s -X PUT http://localhost:8080/api/v1/prompts/rules @H `
  -H 'Content-Type: application/json' `
  -d (@{
      optimize_system = $true
      min_size_ratio = 0.3
      keep_recent_messages = 4
    } | ConvertTo-Json) | ConvertFrom-Json | Select-Object -Expand data | Select-Object version, optimize_system, min_size_ratio
# 预期: version 自动递增，字段更新
```

### 4.3 运行优化验证新规则生效

```powershell
$OPT_RESP = curl -s -X POST http://localhost:8080/api/v1/prompts/optimize @H `
  -H 'Content-Type: application/json' `
  -d @{
      request_id = "demo-verify-1"
      messages = @(
        @{ role = "system"; content = "你是一个助手。你是一个助手。你是一个助手。`n`n参考实现：`n```go`nfunc Charge(ctx context.Context, amount int64) error { return nil }`n```" },
        @{ role = "user"; content = "hi" }
      )
    } | ConvertTo-Json -Depth 4 | ConvertFrom-Json
$OPT_RESP.data | Select-Object status, @{N='saved_pct';E={[math]::Round($_.stats.savings_ratio*100,1)}}, @{N='protected';E={$_.stats.protected_fragments}}
# 预期: status 应为 "succeeded" 或 "optimized"，saved_pct 应 > 0（因为有重复句子）
```

### 4.4 恢复原始配置

```powershell
curl -s -X PUT http://localhost:8080/api/v1/prompts/rules @H `
  -H 'Content-Type: application/json' `
  -d (@{optimize_system=$false; min_size_ratio=0.6} | ConvertTo-Json) | Out-Null
```

---

## 5. 多租户隔离验证

### 5.1 创建新租户

```powershell
$TENANT_RESP = curl -s -X POST http://localhost:8080/api/v1/tenants @H `
  -H 'Content-Type: application/json' `
  -d '{"name":"Acme Corp","slug":"acme"}' | ConvertFrom-Json
$TENANT_ID = $TENANT_RESP.data.id
Write-Host "新租户 ID: $TENANT_ID"
```

### 5.2 在 acme 租户下创建用户

```powershell
curl -s -X POST http://localhost:8080/api/v1/users @H `
  -H 'Content-Type: application/json' `
  -d @{
      email = "alice@acme.local"
      full_name = "Alice"
      role_id = "00000000-0000-0000-0000-0000000000a2"  # operator
      password = "alicepass123"
      tenant_id = $TENANT_ID
    } | ConvertTo-Json | ConvertFrom-Json
```

### 5.3 平台管理员跨租户查看

```powershell
curl -s "http://localhost:8080/api/v1/users?tenant_id=$TENANT_ID" @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object email, full_name
# 预期: 看到 alice@acme.local
```

### 5.4 Alice 登录 → 只能看到 acme 用户

```powershell
$A_LOGIN = curl -s -X POST http://localhost:8080/api/v1/auth/login `
  -H 'Content-Type: application/json' `
  -d '{"email":"alice@acme.local","password":"alicepass123"}'
$A_JWT = ($A_LOGIN | ConvertFrom-Json).data.access_token

curl -s http://localhost:8080/api/v1/users -H "Authorization: Bearer $A_JWT" | ConvertFrom-Json | Select-Object -Expand data | Select-Object email
# 预期: 只有 alice@acme.local（看不到 default 租户的 admin）
```

---

## 6. 模型管理筛选与批量删除

### 6.1 列出模型（分页）

```powershell
curl -s "http://localhost:8080/api/v1/models?limit=5" @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object display_name, external_model_id, provider_name
```

### 6.2 按 Provider 过滤

```powershell
# 先获取某个 provider 的 ID
$PROVIDERS = curl -s http://localhost:8080/api/v1/providers @H | ConvertFrom-Json | Select-Object -Expand data
$PID = $PROVIDERS[0].id

curl -s "http://localhost:8080/api/v1/models?provider_id=$PID&limit=10" @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object display_name
```

### 6.3 模糊搜索名称

```powershell
curl -s "http://localhost:8080/api/v1/models?name=qwen&limit=10" @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object display_name, external_model_id
# 预期: 返回 display_name 或 external_model_id 包含 "qwen"（不区分大小写）的模型
```

### 6.4 批量删除（空数组测试）

```powershell
curl -s -X POST http://localhost:8080/api/v1/models/batch-delete @H `
  -H 'Content-Type: application/json' -d '{"ids":[]}' | ConvertFrom-Json
# 预期: {"deleted":0,"failed":[]}
```

---

## 7. OpenAI 兼容接口验证

### 7.1 非流式调用（使用 dev key）

```powershell
$DEV_KEY = "mf_dev_key_2f9c8a7e1b4d6a0c3e5f7a9b1c3d5e7f"

curl -s -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $DEV_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"auto","messages":[{"role":"user","content":"用一句话介绍 ModelFlow"}],"max_tokens":50}' `
  | ConvertFrom-Json | Select-Object model, @{N='reply';E={$_.choices[0].message.content}}, usage
```

### 7.2 显式指定模型（绕过 AUTO 路由）

```powershell
curl -s -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $DEV_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"qwen3.5:9b","messages":[{"role":"user","content":"hi"}],"max_tokens":20}' `
  | ConvertFrom-Json | Select-Object model
# 预期: model 字段应为 "qwen3.5:9b"（显式模型名取注册表的外部模型 ID；如本机未装该模型，先在 Ollama 拉取）
```

### 7.3 触发质量引擎（response_format）

```powershell
curl -s -X POST http://localhost:8080/v1/chat/completions `
  -H "Authorization: Bearer $DEV_KEY" `
  -H 'Content-Type: application/json' `
  -d '{"model":"qwen3.5:9b","messages":[{"role":"user","content":"give json"}],"response_format":{"type":"json_object"},"max_tokens":50}' `
  | ConvertFrom-Json | Select-Object model

# 查看质量评估结果
curl -s "http://localhost:8080/api/v1/quality/results?limit=3" @H | ConvertFrom-Json | Select-Object -Expand data | Select-Object score, passed, failure_category
# 预期: 应看到新插入的质量记录
```

---

## 8. 预算并发控制验证

### 8.1 查看当前预算

```powershell
curl -s http://localhost:8080/api/v1/budget @H | ConvertFrom-Json | Select-Object -Expand data
# 预期: monthly_limit, current_balance, reserved_amount 等字段
```

### 8.2 压到极低限额

```powershell
curl -s -X PUT http://localhost:8080/api/v1/budget @H `
  -H 'Content-Type: application/json' -d '{"monthly_limit":0.01}' | Out-Null
```

### 8.3 并发发送请求（部分应被 402 拒绝）

```powershell
$DEV_KEY = "mf_dev_key_2f9c8a7e1b4d6a0c3e5f7a9b1c3d5e7f"

1..5 | ForEach-Object -Parallel {
  $code = curl -s -o NUL -w "%{http_code}" `
    -X POST http://localhost:8080/v1/chat/completions `
    -H "Authorization: Bearer $using:DEV_KEY" `
    -H 'Content-Type: application/json' `
    -d '{"model":"auto","messages":[{"role":"user","content":"x"}],"max_tokens":20}'
  Write-Host "请求 $_: HTTP $code"
}
# 预期: 部分 200，部分 402（取决于余额和预估成本）
```

### 8.4 恢复预算

```powershell
curl -s -X PUT http://localhost:8080/api/v1/budget @H `
  -H 'Content-Type: application/json' -d '{"monthly_limit":1000}' | Out-Null
```

---

## 9. 前端界面验证

浏览器打开 http://localhost:8080/，登录 `admin@modelflow.local / admin123`，检查以下页面：

| 菜单项 | 验证点 |
|--------|--------|
| **Dashboard** | 调用量趋势图、Provider 健康状态、最近路由决策列表 |
| **Provider 管理** | 列表显示健康徽章，可编辑/删除/连接测试 |
| **模型管理** | 顶部有 Provider 下拉 + 名称搜索框；表格有复选框；选中后出现"批量删除"按钮 |
| **路由策略** | 四维权重滑块、复杂度→预期 Token、最大候选数 |
| **Prompt 规则** | **可编辑表单**：规则开关、System 裁剪、历史压缩、保护关键词、智能优化参数；保存后显示新版本号 |
| **质量记录** | 得分、分类、升级决策、检查摘要；点击行可展开抽屉看明细 |
| **Usage 统计** | 时间范围过滤、模型维度过滤、服务端分页 |
| **成本中心** | 趋势图 + 按模型分摊表 |
| **预算管理** | 月度限额编辑 + 30 天支出图 |
| **用户管理** | 可创建/编辑角色/禁用/重置密码；平台管理员可跨租户操作 |
| **角色管理** | 内置角色只读，可创建自定义角色并勾选权限 |
| **API Key** | 显示 owner 邮箱、配额占用（N/2）、可禁用/启用/吊销 |
| **个人档案** | 右上角头像菜单 → 查看身份 + 修改密码 |

---

## 10. 自动化验收脚本

```powershell
cd D:\modelflow
bash scripts/acceptance/run-all.sh
# 预期输出: 9/9 PASS
cat release/v1.0.0/test-summary.md
```

验收用例覆盖：
- A: Router 50 prompts（AUTO 路由 + 决策追溯）
- B: Quality 20 schemas（质量评估 + 升级链路）
- C: Budget 并发（预算拦截 + 并发安全）
- D: Prompt 零丢失（优化保护片段）
- E: OpenAI SDK（官方 Python SDK 流式/非流式）
- F: Ledger 一致性（账本无重复/孤儿）
- G: 安全注入探针（SQL 注入/Prompt 注入/敏感字段泄露）
- H: 部署流程（备份→恢复→回滚）
- I: RBAC 生命周期（角色→用户→key→吊销）

---

## 常见问题排查

### Q: 火山/Provider 报 "AuthenticationError: API key missing or invalid"

**三步定位法**：
1. 查 `launcher.log` 里有没有 `failed to decrypt provider credential`
2. 有 → master key 不匹配，检查 `.env` 的 `MOMELFLOW_CRYPTO_MASTER_KEY` 长度（必须恰好 44 字符，末尾含 `=`）
3. 重新生成 key：`python -c "import base64,secrets; print(base64.b64encode(secrets.token_bytes(32)).decode())"` → 写入 `.env` → 重启服务 → 重新保存 Provider API Key

详见 `docs/15-user-guide/10-错误码与FAQ.md` 的「Provider 订阅套餐类」Q21 与 `docs/10-security/03-API Key与Provider密钥管理规范.md` 的密钥管理章节（原 `docs/11-testing/known-issues.md` 不存在，已更正）。

### Q: 前端页面空白或 403

- 检查浏览器控制台是否有 CORS/网络错误
- 确认 JWT 未过期（默认 24h）
- 尝试 Ctrl+F5 强制刷新（SPA 路由缓存）

### Q: 批量删除模型报外键错误

- 被 usage_ledger / call_records 引用的模型无法删除
- 改为"停用"（enabled=false）而非删除

---

**文档版本**: 2026-11-24  
**适用版本**: ModelFlow AI v1.0.0+  
**维护者**: 开发团队
