# Linux musl + SQLite 部署说明

本文档只针对 `linux + musl + sqliteonly` 这条交付链，且只考虑输出单文件二进制，不考虑 Docker、tar 安装包或桌面包。

## 适用范围

- 目标平台：`linux/arm64`
- 运行时：`musl`
- 存储：`SQLite`
- 构建标签：`sqliteonly,embedui`

该方案默认：

- 单二进制运行
- 内嵌 `ui/web` 前端
- 本地 SQLite 数据库
- 不附带运行时 bundle
- 执行时直接使用系统 PATH 中的 `python3`，`pip3` 不存在时会回退到 `python3 -m pip`
- 保留 GitHub 二进制安装目录

## 产物内容

构建脚本会直接生成二进制文件：

```text
dist/linux-musl-sqlite/
├── goclaw-<version>-linux-musl-arm64
└── goclaw-<version>-linux-musl-arm64.sha256
```

## 构建

在仓库根目录执行：

```bash
./scripts/package-linux-musl-sqlite.sh
```

脚本只生成 `arm64` 产物。

如果本机 Node 版本低于要求，脚本会自动下载一个本地 `Node.js 22.12.0` 运行时用于构建 `ui/web`，不依赖你先手工升级全局 Node。

输出目录默认是：

```text
dist/linux-musl-sqlite/
```

其中会包含：

- 二进制文件本体
- 对应的 `*.sha256`

## 运行

示例：

```bash
mkdir -p /var/lib/goclaw/workspace
export GOCLAW_STORAGE_BACKEND=sqlite
export GOCLAW_DATA_DIR=/var/lib/goclaw
export GOCLAW_WORKSPACE=/var/lib/goclaw/workspace
export GOCLAW_SQLITE_PATH=/var/lib/goclaw/goclaw.db
export GOCLAW_HOST=0.0.0.0
export GOCLAW_PORT=18790
./dist/linux-musl-sqlite/goclaw-<version>-linux-musl-arm64
```

如果你需要系统技能目录，可任选一种方式：

```bash
# 方式 1：显式指定技能目录
export GOCLAW_BUNDLED_SKILLS_DIR=/path/to/skills

# 方式 2：把 skills/ 或 bundled-skills/ 放到二进制同级目录
```

## 必要环境变量

至少确认以下变量：

```bash
GOCLAW_STORAGE_BACKEND=sqlite
GOCLAW_SQLITE_PATH=/var/lib/goclaw/goclaw.db
GOCLAW_DATA_DIR=/var/lib/goclaw
GOCLAW_WORKSPACE=/var/lib/goclaw/workspace
GOCLAW_HOST=0.0.0.0
GOCLAW_PORT=18790
```

生产环境建议额外配置：

```bash
GOCLAW_GATEWAY_TOKEN=replace-me
GOCLAW_ENCRYPTION_KEY=replace-with-32-byte-key
```

## 健康检查

```bash
curl http://127.0.0.1:18790/health
```

诊断当前 SQLite 部署：

```bash
./dist/linux-musl-sqlite/goclaw-<version>-linux-musl-arm64 doctor
```

## 设计约束

这条发布链有意不考虑：

- PostgreSQL
- Redis
- 多数据库切换
- Docker 打包
- systemd 安装包
- glibc 兼容性定制

目标是让 `linux-musl-sqliteonly` 成为一条更简单、稳定、长期可维护的生产构建链。

GoClaw 不会修改系统 `PATH`。如果系统里没有 `python3`，核心技能相关依赖检查会显示缺失；如果只有 `python3` 没有 `pip3`，会自动回退到 `python3 -m pip`。
