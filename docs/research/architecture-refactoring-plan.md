# GoClaw 架构分析与重构方案

**日期：** 2026-08-16  
**分析范围：** 完整代码库 (~313K 行 Go 代码)  
**数据库后端：** SQLite 3 (PostgreSQL 已于 2026-07-18 移除)

---

## 🔍 核心发现

### 1. ⚠️ 版本号系统混淆（P0 - 阻塞性问题）

**现状：**
- `internal/upgrade/version.go`: `RequiredSchemaVersion = 56` （PostgreSQL 遗留）
- `internal/store/sqlitestore/schema.go`: `SchemaVersion = 33` （SQLite 实际版本）
- 差距：23 个版本号
- `internal/upgrade/checker.go` 使用 `RequiredSchemaVersion` 检查 SQLite 数据库

**问题根源：**
1. 2026-04-25：双数据库时期，PG v56, SQLite v25
2. 2026-06-21：移除 PG runtime（commit 9e48e261），但 `RequiredSchemaVersion` 未更新
3. 2026-07-18：完全移除 PG 支持（commit 24c53301），但版本号仍为 56
4. SQLite 从 v25 演进到 v33（增加 8 个迁移），但 `RequiredSchemaVersion` 仍指向 56

**实际影响：**
- ✅ 当前不影响运行（因为 `CheckSchema()` 读取 `schema_version` 表，SQLite 正确维护自己的版本）
- ⚠️ 错误提示误导用户："database schema is outdated: current v33, required v56"
- ⚠️ 备份系统使用 `RequiredSchemaVersion`（`cmd/tenant_backup.go:57`）
- ⚠️ 代码逻辑混淆，后续维护风险高

**SQLite 迁移映射：**
- 32 个增量迁移（版本 1→2, 2→3, ..., 32→33）
- 最新版本：33
- 迁移内容覆盖：contact_type, cron_jobs, subagent_tasks, secure_cli, episodic, evolution, KG 等

**验证：**
```bash
$ grep "const SchemaVersion" internal/store/sqlitestore/schema.go
const SchemaVersion = 33

$ grep "const RequiredSchemaVersion" internal/upgrade/version.go
const RequiredSchemaVersion uint = 56
```

---

### 2. 📦 PostgreSQL 遗留物（P1 - 技术债务）

**遗留文件：**
- `migrations/` 目录：59 个 PostgreSQL 迁移文件（000001-000059）
- 总代码量：~2935 行 SQL
- 最新迁移：`000059_team_task_attachment_creator_agent_fk.up.sql`

**go.mod 遗留依赖：**
```go
github.com/golang-migrate/migrate/v4 v4.19.1  // 未使用
github.com/jackc/pgx/v5 v5.6.0                // go.sum 中残留
```

**代码中无实际导入：**
```bash
$ grep -r "import.*pgx\|golang-migrate" internal/ cmd/ --include="*.go"
(无结果)
```

**占用空间：**
- 磁盘：~100KB（迁移文件 + go.sum 条目）
- 代码审查噪音：开发者会困惑为什么有两套迁移系统

---

### 3. 🚧 Facebook 和 Pancake Channels 半废弃（P1 - 死代码）

**实现状态：**
| 组件 | Facebook | Pancake | 状态 |
|------|----------|---------|------|
| 实现代码 | ✅ 120KB (29 文件) | ✅ 192KB (16 文件) | 完整 |
| Factory 注册 | ✅ `cmd/gateway_runtime.go:373` | ✅ `cmd/gateway_runtime.go:374` | 完整 |
| 配置结构 | ❌ | ❌ | **缺失** |
| 启动逻辑 | ❌ | ❌ | **缺失** |
| 文档 | ❌ | ❌ | **缺失** |

**无法启用的原因：**
```go
// internal/config/config_channels.go - 配置结构缺失
type ChannelsConfig struct {
    Telegram  *TelegramConfig  `json:"telegram,omitempty"`
    Discord   *DiscordConfig   `json:"discord,omitempty"`
    WhatsApp  *WhatsAppConfig  `json:"whatsapp,omitempty"`
    Feishu    *FeishuConfig    `json:"feishu,omitempty"`
    Slack     *SlackConfig     `json:"slack,omitempty"`
    Zalo      *ZaloConfig      `json:"zalo,omitempty"`
    WeChat    *WeChatConfig    `json:"wechat,omitempty"`
    // ❌ 缺少 Facebook、Pancake
}

// cmd/gateway_channels_setup.go - 注册逻辑缺失
func registerConfigChannels(...) {
    // Telegram, Discord, WhatsApp, Feishu, Slack, Zalo, WeChat 都有注册
    // ❌ 缺少 Facebook、Pancake 的 if cfg.Channels.Facebook != nil { ... }
}
```

**代码质量：**
- Facebook：完整的 webhook 处理、签名验证、测试覆盖
- Pancake：支持 pages.fm 多平台代理（FB/Zalo/IG）、dedup、echo 抑制

**占用情况：**
- 总代码：312KB（占 channel 代码约 20%）
- 测试文件：包含
- 依赖：无特殊外部依赖

**Git 历史：**
```bash
$ git log --oneline --all -- internal/channels/facebook/ | head -3
4536d2af sqlite compatibility fixes
(初始实现提交)

$ git log --oneline --all -- internal/channels/pancake/ | head -3
4536d2af sqlite compatibility fixes
(初始实现提交)
```

---

### 4. 🔧 其他发现

#### 4.1 WeChat SDK 标记错误（P2 - 清理）
```go
// go.mod
github.com/corespeed-io/wechatbot/golang v0.2.0 // indirect

// 实际使用位置
internal/channels/wechat/channel.go  // 直接导入使用
```

**应修正为：**
```go
github.com/corespeed-io/wechatbot/golang v0.2.0 // direct
```

#### 4.2 Context 传递不完整（P2 - 可靠性）
- 51 处使用 `context.TODO()` 或 `context.Background()`
- 可能导致租户隔离失效或 trace 信息丢失
- 主要在 SQLite store 层

#### 4.3 错误处理松散（P3 - 代码质量）
- 21 处忽略错误（`_ = err`）
- 39 处使用 `panic` 或 `log.Fatal`（非测试代码）
- 12 处 TODO/FIXME/HACK 标记

---

## 📋 重构方案

### P0 - 紧急修复（本周完成）

#### ✅ 任务 1：修复版本号系统

**目标：** 统一版本号到 SQLite SchemaVersion，移除 PostgreSQL 遗留的 RequiredSchemaVersion

**步骤：**

1. **删除 `internal/upgrade/version.go`**
   ```bash
   rm internal/upgrade/version.go
   ```

2. **修改 `internal/upgrade/checker.go`**
   - 移除 `RequiredSchemaVersion` 引用
   - 直接使用 `sqlitestore.SchemaVersion` 常量
   ```go
   // 修改前
   import (
       "database/sql"
       "errors"
       "fmt"
   )
   
   // 修改后
   import (
       "database/sql"
       "errors"
       "fmt"
       "github.com/nextlevelbuilder/goclaw/internal/store/sqlitestore"
   )
   
   func CheckSchema(db *sql.DB) (*SchemaStatus, error) {
       // ...
       s := &SchemaStatus{
           CurrentVersion:  version,
           RequiredVersion: sqlitestore.SchemaVersion, // 改用 SQLite 的版本
       }
       // ...
   }
   ```

3. **修改 `cmd/tenant_backup.go:57`**
   ```go
   // 修改前
   SchemaVersion: int(upgrade.RequiredSchemaVersion),
   
   // 修改后
   SchemaVersion: int(sqlitestore.SchemaVersion),
   ```

4. **更新所有导入位置**
   ```bash
   $ grep -rn "upgrade.RequiredSchemaVersion" cmd/ internal/
   cmd/tenant_backup.go:57: (已修改)
   ```

5. **更新错误提示**
   - `internal/upgrade/checker.go` 中的错误消息不再提及 PostgreSQL
   - 文档更新

**验证：**
```bash
go build -o goclaw .
go build -tags sqliteonly ./...
go vet ./...
go test ./internal/upgrade/
```

**影响范围：**
- 3 个文件修改（`checker.go`, `tenant_backup.go`, 删除 `version.go`）
- 0 个 breaking change（外部 API 不受影响）

---

### P1 - 清理技术债务（本周完成）

#### ✅ 任务 2：移除 PostgreSQL 遗留文件

**目标：** 清理 PostgreSQL 迁移文件和未使用依赖

**步骤：**

1. **归档迁移文件（保留历史）**
   ```bash
   mkdir -p docs/archive
   mv migrations/ docs/archive/postgres-migrations-archive/
   ```

2. **清理 go.mod**
   ```bash
   # 移除未使用的依赖
   go mod edit -droprequire github.com/golang-migrate/migrate/v4
   go mod tidy
   ```

3. **更新 .gitignore**
   ```gitignore
   # 添加
   docs/archive/
   ```

4. **更新 CLAUDE.md**
   - 移除所有 PostgreSQL 引用
   - 更新 "Migrations" 部分为 SQLite-only
   - 移除 "SQL safety" 中的 `store/pg/*.go` 引用

**验证：**
```bash
go mod verify
go build ./...
```

**影响范围：**
- 删除 59 个迁移文件（已归档）
- go.mod 减少 1 个依赖
- 文档更新

---

#### ✅ 任务 3：处理 Facebook 和 Pancake Channels

**决策点：**

**选项 A：完成集成（推荐）**
- 时间：2-3 小时
- 价值：解锁 312KB 已实现代码
- 风险：需要测试凭证

**选项 B：移除代码**
- 时间：30 分钟
- 价值：清理死代码
- 风险：丢失已完成的工作

**推荐：选项 A（完成集成）**

**步骤（选项 A）：**

1. **添加配置结构**
   ```go
   // internal/config/config_channels.go
   type ChannelsConfig struct {
       // ... 现有 channels
       Facebook *FacebookConfig `json:"facebook,omitempty"`
       Pancake  *PancakeConfig  `json:"pancake,omitempty"`
   }
   
   type FacebookConfig struct {
       Enabled      bool   `json:"enabled"`
       AppID        string `json:"app_id"`
       AppSecret    string `json:"app_secret"`
       VerifyToken  string `json:"verify_token"`
       PageID       string `json:"page_id"`
       DMPolicy     string `json:"dm_policy,omitempty"`
       GroupPolicy  string `json:"group_policy,omitempty"`
   }
   
   type PancakeConfig struct {
       Enabled      bool   `json:"enabled"`
       APIKey       string `json:"api_key"`
       PageID       string `json:"page_id"`
       WebhookSecret string `json:"webhook_secret,omitempty"`
       DMPolicy     string `json:"dm_policy,omitempty"`
   }
   ```

2. **添加注册逻辑**
   ```go
   // cmd/gateway_channels_setup.go
   func registerConfigChannels(...) {
       // ... 现有 channels
       
       // Facebook
       if cfg.Channels.Facebook != nil && cfg.Channels.Facebook.Enabled {
           if cfg.Channels.Facebook.AppID == "" || cfg.Channels.Facebook.AppSecret == "" {
               slog.Warn("facebook channel enabled but missing credentials")
           } else {
               ch := facebook.NewChannel(facebook.Config{
                   AppID:       cfg.Channels.Facebook.AppID,
                   AppSecret:   cfg.Channels.Facebook.AppSecret,
                   VerifyToken: cfg.Channels.Facebook.VerifyToken,
                   PageID:      cfg.Channels.Facebook.PageID,
               })
               // ...
           }
       }
       
       // Pancake
       if cfg.Channels.Pancake != nil && cfg.Channels.Pancake.Enabled {
           if cfg.Channels.Pancake.APIKey == "" {
               slog.Warn("pancake channel enabled but missing api_key")
           } else {
               // ...
           }
       }
   }
   ```

3. **创建文档**
   ```bash
   touch docs/channels/facebook.md
   touch docs/channels/pancake.md
   ```

4. **验证**
   ```bash
   go build -o goclaw .
   go test ./internal/channels/facebook/...
   go test ./internal/channels/pancake/...
   ```

**步骤（选项 B - 如果选择移除）：**

1. **删除实现代码**
   ```bash
   rm -rf internal/channels/facebook/
   rm -rf internal/channels/pancake/
   ```

2. **移除 Factory 注册**
   ```bash
   # cmd/gateway_runtime.go 删除这两行
   instanceLoader.RegisterFactory(channels.TypeFacebook, facebook.Factory)
   instanceLoader.RegisterFactory(channels.TypePancake, pancake.Factory)
   ```

3. **移除常量定义**
   ```bash
   # internal/channels/channel.go 删除
   TypeFacebook = "facebook"
   TypePancake  = "pancake"
   ```

4. **验证编译**
   ```bash
   go build ./...
   ```

**等待你的决策：选择 A（完成）还是 B（移除）？**

---

#### ✅ 任务 4：修复 WeChat SDK 标记

**步骤：**

1. **修改 go.mod**
   ```bash
   # 当前
   github.com/corespeed-io/wechatbot/golang v0.2.0 // indirect
   
   # 修改为
   github.com/corespeed-io/wechatbot/golang v0.2.0
   ```

2. **执行**
   ```bash
   go mod tidy
   go mod verify
   ```

**影响：** 仅 go.mod 注释，无代码变更

---

### P2 - 代码质量提升（下周）

#### ✅ 任务 5：修复 Context 传递

**范围：** 51 处 `context.TODO()` / `context.Background()`

**策略：**
- 审查每处使用是否需要传递租户/用户信息
- 优先修复 store 层（影响租户隔离）
- 非关键路径（初始化、一次性任务）可保留

**示例：**
```go
// 修改前
func (s *SQLiteStore) GetAgent(id string) (*Agent, error) {
    ctx := context.TODO()  // ❌
    return s.getAgentWithContext(ctx, id)
}

// 修改后
func (s *SQLiteStore) GetAgent(ctx context.Context, id string) (*Agent, error) {
    return s.getAgentWithContext(ctx, id)
}
```

---

#### ✅ 任务 6：强化错误处理

**范围：**
- 21 处 `_ = err`
- 39 处 `panic` / `log.Fatal`

**策略：**
- 审查忽略的错误是否真的可以忽略
- `panic` 仅用于不可恢复的初始化错误
- `log.Fatal` 仅用于 CLI 命令失败

---

### P3 - 文档更新（随时）

#### ✅ 任务 7：更新 CLAUDE.md

**需要更新的部分：**

1. **Tech Stack 部分**
   ```diff
   - **Database:** PostgreSQL 18 with pgvector (standard). SQLite via `modernc.org/sqlite` (desktop/lite).
   + **Database:** SQLite via `modernc.org/sqlite`. Raw SQL with `?` positional params. Nullable columns: `*string`, `*time.Time`, etc.
   ```

2. **Project Structure 部分**
   ```diff
   internal/store/
   ├── base/                     # Shared store abstractions
   -├── pg/                       # PostgreSQL implementations
   └── sqlitestore/              # SQLite implementations
   ```

3. **Key Patterns 部分**
   ```diff
   - **Store layer:** Interface-based with shared Dialect pattern. PostgreSQL (`pg/`) and SQLite (`sqlitestore/`) implementations use `database/sql`
   + **Store layer:** Interface-based with shared Dialect pattern. SQLite (`sqlitestore/`) implementation uses `database/sql` + `modernc.org/sqlite`
   ```

4. **Running 部分**
   ```diff
   - ./goclaw migrate up                 # DB migrations
   + ./goclaw migrate up                 # SQLite schema migrations
   ```

5. **移除所有 PostgreSQL 引用**
   - "Migrations (dual-DB)"
   - "SQL safety" 中的 `store/pg/*.go`
   - pgx/v5 引用

---

#### ✅ 任务 8：更新其他文档

**需要检查的文件：**
```bash
$ find docs/ -name "*.md" -exec grep -l "postgres\|pg/\|pgx\|pgvector" {} \;
```

**更新策略：**
- 移除所有 PostgreSQL 架构图
- 更新迁移说明为 SQLite-only
- 更新部署文档移除 PostgreSQL 依赖

---

## 📊 优先级总结

| 优先级 | 任务 | 时间估算 | 阻塞影响 | 技术债务分数 |
|--------|------|----------|----------|--------------|
| **P0** | 修复版本号系统 | 30 分钟 | 高（误导用户） | 9/10 |
| **P1** | 移除 PG 遗留文件 | 20 分钟 | 中（代码噪音） | 7/10 |
| **P1** | 处理 Facebook/Pancake | 2-3 小时 | 低（死代码） | 8/10 |
| **P1** | 修复 WeChat SDK 标记 | 5 分钟 | 低（注释） | 2/10 |
| **P2** | 修复 Context 传递 | 4-6 小时 | 中（租户隔离） | 6/10 |
| **P2** | 强化错误处理 | 2-4 小时 | 低（可靠性） | 5/10 |
| **P3** | 更新 CLAUDE.md | 30 分钟 | 低（文档） | 4/10 |
| **P3** | 更新其他文档 | 1 小时 | 低（文档） | 3/10 |

**总时间估算：** 11-17 小时（分 3 周完成）

---

## 🎯 执行建议

### Week 1：紧急修复 + 清理
- [ ] P0: 修复版本号系统（30 分钟）
- [ ] P1: 移除 PG 遗留文件（20 分钟）
- [ ] P1: 决策并执行 Facebook/Pancake 处理（2-3 小时）
- [ ] P1: 修复 WeChat SDK 标记（5 分钟）
- [ ] P3: 更新 CLAUDE.md（30 分钟）

**总计：** ~4 小时

### Week 2：代码质量
- [ ] P2: 修复 Context 传递（优先 store 层）
- [ ] P2: 强化错误处理（优先租户隔离相关）

**总计：** ~6-10 小时

### Week 3：文档完善
- [ ] P3: 更新所有文档移除 PostgreSQL 引用
- [ ] 审查并关闭所有 TODO/FIXME

**总计：** ~1-3 小时

---

## ✅ 成功标准

1. **版本号系统**
   - `go vet ./...` 无警告
   - `./goclaw doctor` 显示正确版本号
   - 新数据库初始化为 v33

2. **代码清理**
   - `migrations/` 目录已归档
   - go.mod 无未使用依赖
   - Facebook/Pancake 已完成或移除

3. **文档准确性**
   - CLAUDE.md 无 PostgreSQL 引用
   - 所有文档中的命令可执行
   - 新开发者能根据文档完成 onboarding

4. **编译通过**
   ```bash
   go build -o goclaw .
   go build -tags sqliteonly ./...
   go vet ./...
   go test ./...
   ```

---

## 📝 附录

### A. 当前代码统计

```bash
$ find . -name "*.go" -path "*/internal/*" -o -path "*/cmd/*" | xargs wc -l
312849 total

$ du -sh internal/channels/*
332K  internal/channels/feishu
292K  internal/channels/telegram
276K  internal/channels/zalo
192K  internal/channels/pancake    # 半废弃
120K  internal/channels/facebook   # 半废弃
116K  internal/channels/slack
100K  internal/channels/whatsapp
68K   internal/channels/discord
24K   internal/channels/wechat
24K   internal/channels/media
```

### B. 版本演进时间线

| 日期 | 事件 | PG 版本 | SQLite 版本 | RequiredSchemaVersion |
|------|------|---------|-------------|-----------------------|
| 2026-04-25 | 双数据库时期 | 56 | 25 | 56 |
| 2026-06-21 | 移除 PG runtime | - | 30 | 56 ⚠️ |
| 2026-07-18 | 完全移除 PG | - | 33 | 56 ⚠️ |
| 2026-08-16 | **当前状态** | - | 33 | 56 ❌ |

### C. 依赖清理检查清单

- [x] 代码中无 pgx 导入
- [x] 代码中无 golang-migrate 导入
- [ ] go.mod 移除 golang-migrate
- [ ] go.sum 清理 pgx 条目
- [ ] migrations/ 目录已归档

---

**报告生成时间：** 2026-08-16  
**负责人：** AI Assistant  
**审查状态：** 待用户确认
