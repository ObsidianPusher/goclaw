# Chat Media Display

## 背景

2026-08-05 排查 Web 聊天页用户消息附件展示时，发现用户发送图片后，消息气泡里只显示“图片已附加”标签，没有把图片或附件画廊真正渲染出来。

本次目标是修正用户消息附件展示链，确保图片、文档等附件在消息列表中可直接展示，而不是只保留 `<media:*>` 占位语义。

## 现状链路

入口到展示链路如下：

1. `ui/web/src/pages/chat/hooks/use-chat-send.ts`
   - 前端先上传文件到 `/v1/media/upload`
   - 再通过 `chat.send` 发送 `{ path, filename }[]`
   - 乐观态消息会先带 `mediaItems`
2. `internal/gateway/methods/chat.go`
   - 把上传后的媒体转换成 `bus.MediaFile`
   - 把 `<media:image>` / `<media:document>` 等标签前置到用户消息正文
   - 调用 agent loop
3. `internal/agent/loop_input_media.go`
   - 持久化当前轮媒体文件
   - 富化 `<media:*>` 标签属性
   - 为工具调用准备媒体上下文
4. `internal/gateway/methods/sessions.go`
   - 历史消息通过 `TranscriptMessages()` 回放
   - 仅 `media_refs` 会被前端转成可展示的 `mediaItems`
5. `ui/web/src/adapters/chat-message.adapter.ts`
   - 将 `message.media_refs` 映射成 `ChatMessage.mediaItems`
6. `ui/web/src/components/chat/message-bubble.tsx`
   - `MessageContent` 渲染文本中的 `<media:*>` 占位 badge
   - `MediaGallery` 只在 `message.mediaItems` 存在时渲染真实图片或附件

## 关键证据

### 1. UI 真实展示依赖 `mediaItems`

`ui/web/src/components/chat/message-bubble.tsx`

- `MessageContent` 负责正文
- `MediaGallery` 只有在 `message.mediaItems?.length > 0` 时才渲染

### 2. “图片已附加” 只是占位 badge

`ui/web/src/components/chat/rich-content.tsx`

- `<media:image>` 会被解析成 `MediaBadge`
- 该组件只显示“图片 已附加”样式标签，不负责展示真实图片

### 3. 历史回放只认 `media_refs`

`ui/web/src/adapters/chat-message.adapter.ts`

- 只有 `m.media_refs` 存在时，才会生成 `chatMsg.mediaItems`

### 4. 真正根因在 v3 pipeline 的首次持久化阶段

修复前 `internal/agent/loop_input_media.go`

- 当前轮媒体通过 `persistMedia()` 生成了 `mediaRefs`
- 这些 `mediaRefs` 会回挂到当前轮用户消息
- 但 v3 pipeline 在首次 `FlushMessages` 时，又用裸 `req.Message` 单独持久化了一次用户消息
- 这一步没有带富化后的 `<media:*>` 内容，也没有带 `mediaRefs`
- 结果是：
  - 最终 transcript 里的用户消息缺失 `media_refs`
  - 前端只能显示 badge，无法显示真实图片/附件

## 数据 / 状态流

### 修复前

1. 用户上传图片
2. `chat.send` 带媒体路径进入 agent
3. 后端持久化图片成功
4. 当前轮用户消息正文被改成带 `<media:image ...>` 的文本
5. 当前轮用户消息没有持久化 `media_refs`
6. 历史回放时前端拿不到 `mediaItems`
7. UI 只显示 “图片已附加”

### 修复后

1. 用户上传图片
2. `persistMedia()` 生成当前轮 `mediaRefs`
3. 当前轮用户消息在内存中被富化
4. `FlushMessages` 却把裸 `req.Message` 持久化进 session
5. 历史回放返回的用户消息没有 `media_refs`
6. UI 只剩 “图片已附加”

### 修复后

1. 用户上传图片
2. `persistMedia()` 生成当前轮 `mediaRefs`
3. `attachMediaRefsToLastUserMessage()` 将这些 refs 挂回最后一条用户消息
4. `makeEnrichMedia()` 捕获富化后的当前轮用户消息
5. `makeFlushMessages()` 优先持久化这份富化消息，而不是裸 `req.Message`
6. 历史回放返回 `media_refs`
7. `transformHistoryMessages()` 正常映射为 `mediaItems`
8. `MediaGallery` 直接展示图片或附件

## 结论

根因不是前端画廊组件缺失，而是用户消息媒体元数据在 v3 pipeline 首次持久化时被裸文本覆盖掉了。

修复点是：

- 在 `internal/agent/loop_input_media.go` 中，把当前轮持久化得到的 `mediaRefs` 立即挂回最后一条用户消息
- 在 `internal/agent/loop_pipeline_callbacks.go` 中，让 `FlushMessages` 持久化富化后的当前轮用户消息

这样既保持现有 `<media:*>` 语义标签能力，也恢复了前端对真实媒体的展示能力。

## 风险

- 当前实现依赖“当前轮最后一条用户消息就是本次输入”这一现有约束
- 如果未来修改 `BuildMessages -> EnrichMedia -> FlushMessages` 的时序，需要同步检查当前轮用户消息捕获逻辑

## 待确认

- 需要在实际 Web 聊天页面手动验证：
  - 用户发送图片时，消息气泡内是否直接显示缩略图
  - 用户发送非图片附件时，是否显示文件卡片
  - 历史刷新后展示是否仍然正常

## 改动点清单与影响面

### 改动点

- `internal/agent/loop_input_media.go`
  - 新增 `attachMediaRefsToLastUserMessage()`
  - 在 `persistMedia()` 后把当前轮 refs 挂回最后一条用户消息
- `internal/agent/loop_pipeline_callbacks.go`
  - `makeEnrichMedia()` 捕获富化后的当前轮用户消息
  - `makeFlushMessages()` 优先持久化捕获到的富化消息
- `internal/agent/media_test.go`
  - 增加回归测试，确保仅最后一条用户消息接收当前轮媒体 refs
- `internal/agent/loop_pipeline_callbacks_test.go`
  - 增加回归测试，确保 session 持久化的是带 `mediaRefs` 的用户消息

### 影响面

- Web 聊天消息附件展示
- 历史消息回放时的用户附件可见性
- 不改变既有媒体标签、工具上下文、媒体持久化和 assistant 附件链路
