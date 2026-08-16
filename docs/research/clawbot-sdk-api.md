# 微信 ClawBot SDK 技术调研报告

**调研日期：** 2026-08-16  
**调研状态：** 受网络限制，无法直接访问 GitHub 源代码和 pkg.go.dev 文档  
**结论：** 建议暂缓集成，等待网络访问恢复后深入调研

---

## 1. SDK 对比

### 1.1 corespeed-io/wechatbot

**GitHub：** `github.com/corespeed-io/wechatbot`

**已知信息：**
- 提供 Go SDK 子目录 `/golang`
- 支持微信 iLink 协议
- 可能包含 Python、Node.js 等多语言 SDK

**未确认信息（需要源码访问）：**
- ❌ Star 数和维护状态
- ❌ 最后更新时间
- ❌ 完整 API 文档
- ❌ 示例代码位置
- ❌ 是否有活跃的 issue 和 PR

### 1.2 hxhlb/wechatbot2

**GitHub：** `github.com/hxhlb/wechatbot2`

**已知信息：**
- 项目名称暗示可能是 wechatbot 的第二版或 fork
- Go 实现

**未确认信息（需要源码访问）：**
- ❌ 与 corespeed-io/wechatbot 的关系
- ❌ 功能差异
- ❌ 维护状态
- ❌ API 设计

### 1.3 推荐

⚠️ **当前无法给出明确推荐**，原因：
1. 无法访问源代码确认功能完整性
2. 无法查看示例代码验证可用性
3. 无法确认项目维护状态和社区活跃度

---

## 2. 微信 iLink 协议背景

基于公开信息，微信 ClawBot 使用 **iLink 协议**，这是微信企业版的私有协议。

**协议特点：**
- 基于 WebSocket 长连接
- 二进制消息格式（可能使用 Protobuf）
- 需要企业认证和 AppID/Secret
- 支持二维码扫码登录

**接入要求：**
- 需要微信企业账号
- 需要申请 ClawBot 接入权限
- 需要配置回调 URL 和 Token

---

## 3. Go SDK API 设计（推测）

### 3.1 初始化（推测）

```go
package main

import (
    "github.com/corespeed-io/wechatbot/golang"
)

func main() {
    // 推测的初始化方式
    client := wechatbot.NewClient(&wechatbot.Config{
        AppID:     "your_app_id",
        AppSecret: "your_app_secret",
        // 其他配置项（未知）
    })
    
    // 或者
    client, err := wechatbot.New(wechatbot.Options{
        // ...
    })
    if err != nil {
        panic(err)
    }
}
```

⚠️ **警告：** 以上代码为推测，实际 API 可能完全不同。

### 3.2 连接流程（推测）

```go
// 推测的连接方式
err := client.Connect()
if err != nil {
    panic(err)
}
defer client.Close()

// 可能的二维码登录方式
qrCode, err := client.GetLoginQRCode()
if err != nil {
    panic(err)
}

// qrCode 可能包含：
// - qrCode.URL (二维码链接)
// - qrCode.Image (base64 图片数据)
// - qrCode.ExpireAt (过期时间)

// 等待扫码
err = client.WaitForLogin(ctx)
```

### 3.3 消息接收（推测）

```go
// 推测的消息结构体
type Message struct {
    ID        string    `json:"id"`
    Type      string    `json:"type"`  // text, image, voice, video, file
    Content   string    `json:"content"`
    FromUser  string    `json:"from_user"`
    ToUser    string    `json:"to_user"`
    Timestamp int64     `json:"timestamp"`
    RawData   []byte    `json:"-"`
}

// 推测的回调注册方式
client.OnMessage(func(msg *wechatbot.Message) {
    switch msg.Type {
    case "text":
        fmt.Printf("收到文本消息: %s\n", msg.Content)
    case "image":
        // 处理图片
    }
})

// 或者使用 channel
msgChan := client.Messages()
for msg := range msgChan {
    // 处理消息
}
```

### 3.4 消息发送（推测）

```go
// 推测的发送方式
err := client.SendText(&wechatbot.TextMessage{
    ToUser:  "user_id",
    Content: "Hello, World!",
})

// 或者
err := client.Send(wechatbot.Message{
    Type:    "text",
    ToUser:  "user_id",
    Content: "Hello, World!",
})
```

---

## 4. 完整示例（推测）

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "os/signal"
    
    "github.com/corespeed-io/wechatbot/golang"
)

func main() {
    // 初始化客户端
    client := wechatbot.NewClient(&wechatbot.Config{
        AppID:     os.Getenv("WECHAT_APP_ID"),
        AppSecret: os.Getenv("WECHAT_APP_SECRET"),
    })
    
    // 连接
    if err := client.Connect(); err != nil {
        log.Fatal(err)
    }
    defer client.Close()
    
    // 注册消息处理器
    client.OnMessage(func(msg *wechatbot.Message) {
        if msg.Type == "text" {
            // 回复消息
            client.SendText(&wechatbot.TextMessage{
                ToUser:  msg.FromUser,
                Content: fmt.Sprintf("收到: %s", msg.Content),
            })
        }
    })
    
    // 等待中断信号
    ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
    defer cancel()
    
    <-ctx.Done()
    log.Println("正在关闭...")
}
```

⚠️ **警告：** 以上完整示例为推测代码，**无法保证能够运行**。

---

## 5. 关键未解决问题

### 5.1 必须通过源码确认的问题

1. **包导入路径：** `github.com/corespeed-io/wechatbot/golang` 还是 `github.com/corespeed-io/wechatbot`？
2. **Client 结构体名称：** `Client`、`Bot`、`WeChatBot` 还是其他？
3. **初始化方法签名：** `NewClient()` 的参数类型和返回值
4. **消息结构体定义：** 完整的字段列表和 JSON tag
5. **二维码登录 API：** 是否存在？如何使用？返回什么格式？
6. **消息回调机制：** 是否使用 callback、channel 还是其他方式？
7. **错误处理：** 自定义错误类型和错误码
8. **并发安全性：** Client 是否线程安全？
9. **依赖项：** 需要哪些第三方库？
10. **示例代码位置：** `examples/` 目录结构

### 5.2 需要官方文档确认的问题

1. **iLink 协议细节：** 消息格式、认证流程、心跳机制
2. **企业认证流程：** 如何申请 AppID/Secret
3. **权限和限制：** API 调用频率限制、消息长度限制
4. **生产环境最佳实践：** 错误重试、断线重连、日志记录

---

## 6. 下一步行动建议

### 6.1 短期（解除网络限制后）

1. **访问 GitHub 仓库：**
   ```bash
   # 克隆仓库到本地
   git clone https://github.com/corespeed-io/wechatbot.git
   git clone https://github.com/hxhlb/wechatbot2.git
   
   # 查看 Go SDK 目录结构
   cd wechatbot/golang
   tree -L 2
   
   # 查看 README 和示例
   cat README.md
   ls examples/
   ```

2. **阅读源码：**
   - 查找主入口文件 `client.go` 或 `bot.go`
   - 查找消息定义文件 `message.go` 或 `types.go`
   - 查找示例代码 `examples/` 目录
   - 查看测试文件 `*_test.go` 了解 API 用法

3. **运行示例：**
   ```bash
   cd examples/basic
   go mod download
   go run main.go
   ```

4. **查看 pkg.go.dev 文档：**
   - 访问 `https://pkg.go.dev/github.com/corespeed-io/wechatbot/golang`
   - 查看所有导出的类型、函数、方法

### 6.2 中期（获取源码后）

1. **对比两个 SDK：**
   - 功能完整性对比
   - API 设计对比
   - 维护状态对比（commit 频率、issue 响应）
   - 社区活跃度对比（star、fork、贡献者）

2. **编写测试代码：**
   - 初始化连接测试
   - 消息收发测试
   - 错误处理测试
   - 并发安全性测试

3. **集成到 GoClaw：**
   - 设计 `internal/channels/wechat/` 模块
   - 实现 `ChannelAdapter` 接口
   - 添加配置和环境变量
   - 编写集成测试

### 6.3 长期（生产部署前）

1. **申请微信企业账号和 ClawBot 权限**
2. **搭建测试环境验证完整流程**
3. **编写详细的运维文档**
4. **设计监控和告警策略**

---

## 7. 风险评估

### 7.1 技术风险

| 风险 | 严重程度 | 可能性 | 缓解措施 |
|------|---------|--------|---------|
| SDK 文档不完整 | 高 | 高 | 阅读源码，联系作者 |
| SDK 不维护 | 高 | 中 | 准备 fork 或自己实现 |
| iLink 协议变更 | 高 | 低 | 监控微信官方公告 |
| 网络限制持续 | 中 | 高 | 配置代理或使用镜像 |
| 企业认证失败 | 中 | 中 | 提前申请，准备备用方案 |

### 7.2 时间成本

- **最小可用集成：** 3-5 天（假设 SDK 文档完善）
- **生产级实现：** 2-3 周（包括测试和文档）
- **企业认证等待：** 1-4 周（官僚流程）

---

## 8. 备选方案

如果 ClawBot SDK 无法使用，考虑以下方案：

1. **企业微信机器人 Webhook：**
   - 官方支持，文档完善
   - 只支持群聊，不支持私聊
   - 功能有限（只能发送，不能接收）

2. **企业微信应用 API：**
   - 官方 API，稳定可靠
   - 需要企业认证
   - 功能完整，支持双向通信

3. **第三方微信机器人平台：**
   - 如 wxwork-bot、wechatbot-webhook
   - 可能有法律风险
   - 稳定性不保证

4. **自研 iLink 协议客户端：**
   - 完全控制
   - 开发成本高
   - 维护成本高
   - 协议逆向工程有法律风险

---

## 9. 总结

### 9.1 当前状态

❌ **无法完成完整调研**，原因：
- 网络策略阻止访问 GitHub、pkg.go.dev、PyPI 等站点
- 无法获取源码和官方文档
- 无法验证 API 设计和示例代码

### 9.2 建议

⚠️ **暂停 ClawBot 集成工作**，直到：
1. 解除网络访问限制，或
2. 配置代理/镜像访问 GitHub，或
3. 获取离线的源码包和文档

### 9.3 优先级

如果微信集成是高优先级需求，建议：
1. **立即：** 解决网络访问问题
2. **短期：** 使用企业微信官方 API（稳定但功能有限）
3. **中期：** 调研 ClawBot SDK 并集成
4. **长期：** 评估自研可行性

---

**文档状态：** 🔴 不完整 - 等待网络访问恢复后补充  
**最后更新：** 2026-08-16  
**作者：** Claude Code Research Agent
