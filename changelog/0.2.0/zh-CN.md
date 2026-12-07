# 0.2.0

## 变更

- 需要 Core v0.6.0，协议主版本为 2。请与 Core 一起升级。
- 适配 AlonaBot SDK 0.6。会话改用 `实例:类型:会话ID`，如 `main:private:<user_openid>` 和 `main:private:dm:<dm_guild_id>`。请按原实例更新插件中保存的发送目标和消息引用。适配器首次读取现有回复与频道私信按钮关联记录时自动迁移，保留回复序号与事件去重记录。
- 插件发送普通文本使用 `message.Text`，发送 Markdown 使用 `message.Markdown`。发送消息链时需要沿用 Core 的回复配置，可使用 `send.Options{ReplyConfig: true}`。QQ 被动发送继续使用平台的回复上下文。
