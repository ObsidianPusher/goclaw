# 🚨 GoClaw 关键安全问题报告

**严重等级：** P0 - 需要立即修复  
**发现日期：** 2026-08-16  
**影响范围：** 多租户数据隔离  

---

## ⚠️ 执行摘要

在代码审查中发现 **4 个跨租户数据泄露漏洞**，攻击者可以通过猜测 ID 修改或删除其他租户的数据。

**风险评估：**
- **数据机密性：** 🔴 高风险 - 跨租户数据可被篡改/删除
- **数据完整性：** 🔴 高风险 - 租户隔离被破坏
- **合规性：** 🔴 违反多租户隔离承诺
- **利用难度：** 🟡 中等 - 需要猜测 UUID，但成功率可通过暴力破解提升

---

## 🔍 漏洞详情

### 漏洞 1：Skills 更新缺少租户隔离

**位置：** `internal/store/sqlitestore/skills.go:180`

**问题代码：**
```go
result, err := tx.ExecContext(ctx, `
    UPDATE skills 
    SET name = ?, content = ?, metadata = ?, updated_at = ? 
    WHERE id = ?`,
    skillUpdate.Name, skillUpdate.Content, metadataJSON, now, skillID)
```

**问题：** WHERE 子句仅检查 `id`，未检查 `tenant_id`

**攻击场景：**
```
1. 攻击者（Tenant A）获取其他租户（Tenant B）的 skill UUID
2. 调用 UpdateSkill API，传入 Tenant B 的 skill ID
3. Tenant A 成功修改 Tenant B 的 skill 内容
4. Tenant B 的 agent 执行被篡改的 skill 代码
```

**修复方案：**
```go
tenantID := store.TenantIDFromContext(ctx)
result, err := tx.ExecContext(ctx, `
    UPDATE skills 
    SET name = ?, content = ?, metadata = ?, updated_at = ? 
    WHERE id = ? AND tenant_id = ?`,
    skillUpdate.Name, skillUpdate.Content, metadataJSON, now, skillID, tenantID)

// 检查是否真正更新了行
rowsAffected, _ := result.RowsAffected()
if rowsAffected == 0 {
    return fmt.Errorf("skill not found or access denied")
}
```

---

### 漏洞 2：Skill Visibility 更新缺少租户隔离

**位置：** `internal/store/sqlitestore/skills_grants.go:40`

**问题代码：**
```go
result, err := tx.ExecContext(ctx, `
    UPDATE skills 
    SET visibility = ?, updated_at = ? 
    WHERE id = ? AND visibility != ?`,
    newVis, now, skillID, oldVis)
```

**攻击场景：**
```
1. 攻击者修改其他租户的 skill visibility
2. 将 private skill 改为 public，泄露敏感业务逻辑
3. 或将 public skill 改为 private，导致依赖该 skill 的系统故障
```

**修复方案：**
```go
tenantID := store.TenantIDFromContext(ctx)
result, err := tx.ExecContext(ctx, `
    UPDATE skills 
    SET visibility = ?, updated_at = ? 
    WHERE id = ? AND visibility != ? AND tenant_id = ?`,
    newVis, now, skillID, oldVis, tenantID)

rowsAffected, _ := result.RowsAffected()
if rowsAffected == 0 {
    return fmt.Errorf("skill not found or access denied")
}
```

---

### 漏洞 3：MCP Access Request 状态更新缺少租户隔离

**位置：** `internal/store/sqlitestore/mcp_servers_access.go:351`

**问题代码：**
```go
_, err = tx.ExecContext(ctx, `
    UPDATE mcp_access_requests 
    SET status = ?, resolved_at = ?, resolved_by = ?, updated_at = ? 
    WHERE id = ?`,
    newStatus, resolvedAt, resolvedBy, now, reqID)
```

**攻击场景：**
```
1. 攻击者批准其他租户的 MCP access request
2. 获取对其他租户 MCP server 的访问权限
3. 读取敏感数据或执行特权操作
```

**修复方案：**
```go
tenantID := store.TenantIDFromContext(ctx)
result, err := tx.ExecContext(ctx, `
    UPDATE mcp_access_requests 
    SET status = ?, resolved_at = ?, resolved_by = ?, updated_at = ? 
    WHERE id = ? AND tenant_id = ?`,
    newStatus, resolvedAt, resolvedBy, now, reqID, tenantID)

rowsAffected, _ := result.RowsAffected()
if rowsAffected == 0 {
    return fmt.Errorf("access request not found or access denied")
}
```

---

### 漏洞 4：Hook Agents 删除缺少所有权验证

**位置：** `internal/store/sqlitestore/hooks.go:506`

**问题代码：**
```go
_, err = tx.ExecContext(ctx, `
    DELETE FROM hook_agents 
    WHERE hook_id = ?`, 
    hookID)
```

**攻击场景：**
```
1. 攻击者删除其他租户的 hook_agents 关联
2. 破坏其他租户的 hook 配置
3. 导致生产环境 hook 失效
```

**修复方案（使用子查询验证）：**
```go
tenantID := store.TenantIDFromContext(ctx)
result, err := tx.ExecContext(ctx, `
    DELETE FROM hook_agents 
    WHERE hook_id = ? 
      AND hook_id IN (
          SELECT id FROM hooks 
          WHERE id = ? AND tenant_id = ?
      )`,
    hookID, hookID, tenantID)

rowsAffected, _ := result.RowsAffected()
if rowsAffected == 0 {
    return fmt.Errorf("hook not found or access denied")
}
```

---

## 📊 影响评估

### 受影响的 API 端点

1. **HTTP API：**
   - `PUT /v1/skills/:id` - UpdateSkill
   - `POST /v1/skills/:id/visibility` - ChangeVisibility
   - `PUT /v1/mcp/access-requests/:id` - ResolveAccessRequest
   - `DELETE /v1/hooks/:id/agents` - RemoveHookAgents

2. **WebSocket RPC：**
   - `skills.update`
   - `skills.change_visibility`
   - `mcp.resolve_access_request`
   - `hooks.remove_agents`

### 受影响的租户

- **所有多租户部署** - Standard Edition（生产环境）
- **Lite Edition 不受影响** - 单租户部署

### 数据完整性影响

- ✅ 不影响数据库外键约束（仍然有效）
- ⚠️ 跨租户修改会留下 audit trail（`updated_at` 时间戳变化）
- ❌ 无法通过日志追溯攻击者（缺少审计日志）

---

## 🛠️ 修复清单

### 第 1 步：代码修复（2-3 小时）

```bash
# 1. 修复 4 个 SQL 语句
vi internal/store/sqlitestore/skills.go        # Line 180
vi internal/store/sqlitestore/skills_grants.go # Line 40
vi internal/store/sqlitestore/mcp_servers_access.go # Line 351
vi internal/store/sqlitestore/hooks.go         # Line 506

# 2. 添加 RowsAffected 检查
# 所有 4 个位置都需要检查更新/删除是否成功

# 3. 编译验证
go build -o goclaw .
go vet ./internal/store/sqlitestore/
```

### 第 2 步：测试（2-3 小时）

```bash
# 创建跨租户隔离测试
cat > tests/invariants/tenant_isolation_test.go << 'EOF'
package invariants

import (
    "context"
    "testing"
    "github.com/google/uuid"
    "github.com/nextlevelbuilder/goclaw/internal/store"
    "github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
)

func TestSkillUpdateCrossTenantBlocked(t *testing.T) {
    db := setupTestDB(t)
    defer db.Close()
    
    stores := sqlitestore.New(db)
    
    // Tenant A 创建 skill
    tenantA := uuid.New()
    ctxA := store.WithTenantID(context.Background(), tenantA)
    skill, err := stores.Skills.CreateSkill(ctxA, &store.SkillCreate{
        Name: "test-skill",
        Content: "original content",
    })
    if err != nil {
        t.Fatal(err)
    }
    
    // Tenant B 尝试更新 Tenant A 的 skill（应失败）
    tenantB := uuid.New()
    ctxB := store.WithTenantID(context.Background(), tenantB)
    err = stores.Skills.UpdateSkill(ctxB, skill.ID, &store.SkillUpdate{
        Name: "hacked content",
    })
    if err == nil {
        t.Fatal("Expected cross-tenant update to fail, but it succeeded")
    }
    
    // 验证 skill 内容未被修改
    skillAfter, _ := stores.Skills.GetSkill(ctxA, skill.ID)
    if skillAfter.Name != "test-skill" {
        t.Errorf("Skill was modified by cross-tenant attack")
    }
}

func TestMCPAccessRequestCrossTenantBlocked(t *testing.T) {
    // 类似测试逻辑
}

func TestHookAgentsCrossTenantBlocked(t *testing.T) {
    // 类似测试逻辑
}
EOF

# 运行测试（预期：修复前失败，修复后通过）
go test -v ./tests/invariants/ -run TestSkill
go test -v ./tests/invariants/ -run TestMCP
go test -v ./tests/invariants/ -run TestHook
```

### 第 3 步：代码审查

```bash
# 全局搜索类似模式
grep -rn "UPDATE.*WHERE id = ?" internal/store/sqlitestore/*.go
grep -rn "DELETE.*WHERE.*= ?" internal/store/sqlitestore/*.go

# 逐个审查是否所有更新/删除都有 tenant_id 过滤
```

### 第 4 步：部署热修复

```bash
# 1. 创建热修复分支
git checkout -b hotfix/tenant-isolation-sql-bugs

# 2. 提交修复
git add internal/store/sqlitestore/skills.go
git add internal/store/sqlitestore/skills_grants.go
git add internal/store/sqlitestore/mcp_servers_access.go
git add internal/store/sqlitestore/hooks.go
git add tests/invariants/tenant_isolation_test.go
git commit -m "fix(security): add tenant_id filtering to 4 SQL statements

Fixes critical cross-tenant data leakage vulnerabilities:
- skills.go:180 - UpdateSkill
- skills_grants.go:40 - ChangeVisibility  
- mcp_servers_access.go:351 - ResolveAccessRequest
- hooks.go:506 - RemoveHookAgents

All UPDATE/DELETE statements now verify tenant ownership.
Added integration tests to prevent regression."

# 3. 创建 PR 并标记为 [SECURITY]
gh pr create --title "[SECURITY] Fix cross-tenant SQL injection" \
    --body "P0 security fix - see docs/research/critical-security-issues.md" \
    --label security,P0

# 4. 合并后立即部署
git checkout main
git merge hotfix/tenant-isolation-sql-bugs
git tag v3.1.1-security
git push origin v3.1.1-security
```

---

## 🔒 预防措施

### 代码审查清单

为所有未来的 PR 添加检查：

```markdown
## 多租户安全检查清单

- [ ] 所有 UPDATE 语句的 WHERE 子句包含 `tenant_id = ?`
- [ ] 所有 DELETE 语句的 WHERE 子句包含 `tenant_id = ?` 或所有权子查询
- [ ] 检查 `RowsAffected()` 以确保操作成功
- [ ] 跨租户操作有集成测试覆盖
- [ ] 敏感操作记录审计日志
```

### Linter 规则（未来改进）

```bash
# 使用 semgrep 检测缺少 tenant_id 的 SQL
cat > .semgrep/tenant-isolation.yml << 'EOF'
rules:
  - id: missing-tenant-id-in-update
    patterns:
      - pattern: |
          UPDATE $TABLE SET ... WHERE id = ?
      - pattern-not: |
          ... AND tenant_id = ?
    message: "UPDATE statement missing tenant_id in WHERE clause"
    severity: ERROR
    languages: [go]
EOF

# CI 中运行
semgrep --config .semgrep/tenant-isolation.yml internal/
```

### 架构改进建议（长期）

1. **强制租户上下文：**
   ```go
   // 所有 Store 方法签名改为
   func (s *Store) UpdateSkill(ctx context.Context, skillID uuid.UUID, ...) error {
       tenantID := store.MustTenantIDFromContext(ctx) // panic if missing
       // ...
   }
   ```

2. **Row-Level Security（如果迁移回 PostgreSQL）：**
   ```sql
   ALTER TABLE skills ENABLE ROW LEVEL SECURITY;
   CREATE POLICY tenant_isolation ON skills 
       USING (tenant_id = current_setting('app.tenant_id')::uuid);
   ```

3. **审计日志系统：**
   - 记录所有跨租户访问尝试
   - 记录所有失败的权限检查
   - 定期扫描异常模式

---

## 📞 联系与上报

**安全问题报告：** security@goclaw.io  
**严重等级：** 🔴 P0 - Critical  
**预计修复时间：** 4-6 小时（代码 2-3h + 测试 2-3h）  
**建议部署窗口：** 立即（热修复）

---

**报告生成时间：** 2026-08-16  
**发现者：** AI Code Auditor  
**审查状态：** ✅ 完成 - 等待修复确认
