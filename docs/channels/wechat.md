# WeChat Channel

GoClaw 微信渠道通过 ClawBot (iLink 协议) 对接微信官方接口。

## 功能特性

- ✅ 扫码登录（QR code 认证）
- ✅ 接收/发送文本消息
- ✅ 图片消息支持
- ✅ 语音消息支持（含语音转文字）
- ✅ 文件消息支持
- ✅ 视频消息支持
- ✅ 配对策略（pairing/allowlist/open/disabled）
- ✅ 群聊策略（open/allowlist/disabled）
- ✅ 消息长度自动分片（4096 字符限制）

## 配置方式

### 1. 配置文件方式（config.json）

```json5
{
  "channels": {
    "wechat": {
      "enabled": true,
      "app_id": "your_clawbot_app_id",       // ClawBot Application ID
      "app_secret": "your_clawbot_secret",   // ClawBot Application Secret
      "allow_from": [],                      // 白名单（微信 ID 列表）
      "dm_policy": "pairing",                // 私聊策略: pairing(默认)/allowlist/open/disabled
      "group_policy": "open",                // 群聊策略: open(默认)/allowlist/disabled
      "api_base": ""                         // 可选：自定义 ClawBot API 端点
    }
  }
}
```

### 2. 数据库实例方式（推荐多租户场景）

通过 WebSocket RPC 方法 `channel_instances.create` 创建实例：

```javascript
{
  "method": "channel_instances.create",
  "params": {
    "name": "wechat-bot-1",
    "channelType": "wechat",
    "agentId": "agent-uuid",
    "credentials": {
      "app_id": "your_clawbot_app_id",
      "app_secret": "your_clawbot_secret"
    },
    "config": {
      // 未来扩展：实例级配置
    },
    "enabled": true
  }
}
```

## 认证流程

1. 启动 channel 后，系统调用 ClawBot API 获取 QR code URL
2. 通过 `channel.GetLastQRURL()` 获取二维码链接
3. 用户使用微信扫码授权
4. 授权成功后自动建立连接，开始接收消息

## 消息处理

### 入站消息映射

| 微信消息类型 | GoClaw 字段 | 说明 |
|------------|------------|------|
| 文本消息 | `Content` | 直接传递 |
| 图片消息 | `Media[0]` | JPEG 格式，包含 URL |
| 语音消息 | `Content` | 优先使用语音转文字结果 |
| 文件消息 | `Media[0]` | 包含文件名 |
| 视频消息 | `Media[0]` | MP4 格式 |

### 出站消息

- 自动分片：超过 4096 字符的消息自动拆分为多条
- 支持纯文本发送（未来可扩展富文本、卡片等）

## 健康状态

Channel 健康状态通过 `channel.GetHealth()` 查询：

| 状态 | 说明 |
|------|------|
| `starting` | 正在初始化 |
| `degraded` | 等待扫码 / QR 过期 |
| `healthy` | 已连接，正常运行 |
| `failed` | 登录失败 / 网络断开 |
| `stopped` | 已停止 |

## 数据存储

- 凭证文件：`/tmp/goclaw/wechat/wechat_credentials.json`（生产环境需配置 `dataDir`）
- 会话数据：由 ClawBot SDK 管理

## 故障排查

### 无法获取 QR code
- 检查 `app_id` 和 `app_secret` 是否正确
- 检查网络连接到 ClawBot API 端点
- 查看日志：`slog.Error("wechat: login failed")`

### QR code 过期
- 默认 60 秒超时，需重新触发登录流程
- Channel 状态会标记为 `degraded`，包含刷新提示

### 消息发送失败
- 检查 WeChat 账号是否在线
- 检查目标 `chatID` 是否有效
- 查看日志中的具体错误信息

## 限制

- 单条消息最大 4096 字符（自动分片）
- 依赖 ClawBot 官方服务可用性
- 群聊功能需 ClawBot 支持群消息接收

## 相关代码

- 实现：`internal/channels/wechat/channel.go`
- 工厂：`internal/channels/wechat/factory.go`
- 配置：`internal/config/config_channels.go`
- 注册：`cmd/gateway_channels_setup.go`
- SDK：`github.com/corespeed-io/wechatbot/golang v0.2.0`
