# 0.2.0

## 新增

- 可以脱离 Core 直接运行：`go run ./cmd/alonabot-adapter-qq` 读取工作目录的 `bot.json` 启动一个账号，把收到的事件打印到标准输出，并可通过 HTTP 发送消息；Go 程序也可以用 `embedded.New().Adapter(qq.New())` 嵌入本适配器。在代码中配置 Webhook 账号时须调用 `Listen`。见[独立运行](https://github.com/AlonaBot/alonabot-adapter-qq/blob/v0.2.0/docs/development.zh-CN.md#独立运行)。 ([#10](https://github.com/AlonaBot/alonabot-adapter-qq/pull/10))
- 用 Core 0.6.0 构建后，适配器的日志自动归到对应的调用，可在管理端按调用查看。 ([#11](https://github.com/AlonaBot/alonabot-adapter-qq/pull/11), [Core #431](https://github.com/AlonaBot/AlonaBot/pull/431))

## 变更

- **需要 Core v0.6.0**：本版本使用组件协议 2.0，须与 Core 一起升级。 ([#9](https://github.com/AlonaBot/alonabot-adapter-qq/pull/9))
- 会话改用 `实例:类型:会话ID`，如 `main:private:<user_openid>` 和 `main:private:dm:<dm_guild_id>`。请按原实例更新插件中保存的发送目标和消息引用。适配器首次读取已有的回复与频道私信按钮关联记录时自动迁移，保留回复序号与事件去重记录。 ([#9](https://github.com/AlonaBot/alonabot-adapter-qq/pull/9))
- 插件发送普通文本使用 `message.Text`，发送 Markdown 使用 `message.Markdown`。发送消息链时需要沿用 Core 的回复配置，可传入 `send.Options{ReplyConfig: true}`；QQ 被动发送继续使用平台的回复上下文。 ([#9](https://github.com/AlonaBot/alonabot-adapter-qq/pull/9))
