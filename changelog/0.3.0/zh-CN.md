# 0.3.0 - 2026-12-26

## 新增

- 引用消息时附上被引用的原文和图片，合并转发也能读到其中的文字。 ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22), [#25](https://github.com/AlonaBot/alonabot-adapter-qq/pull/25), [#33](https://github.com/AlonaBot/alonabot-adapter-qq/pull/33))
- 账号断线时显示重连状态和原因。启动时连不上会自动重试；AppSecret 错误等被 QQ 明确拒绝的情况显示「失败」。 ([#23](https://github.com/AlonaBot/alonabot-adapter-qq/pull/23))
- 插件可以用 `message.Markdown` 原样发送 QQ 的 Markdown 语法（`github.com/AlonaBot/alonabot-adapter-qq/message`）。 ([#29](https://github.com/AlonaBot/alonabot-adapter-qq/pull/29))

## 变更

- **需要 Core v0.7.0**：使用组件协议 3.0，须与 Core 和其他组件一起升级。升级前请备份数据；旧版 Core 不能加载本版本，新版 Core 也不能加载旧包。 ([#18](https://github.com/AlonaBot/alonabot-adapter-qq/pull/18), [#31](https://github.com/AlonaBot/alonabot-adapter-qq/pull/31))
- 正式环境的接口域名改为 `api.bot.qq.com`。限制出站域名的部署需要放行它。 ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22))
- 群聊和单聊在 60 分钟内按被动回复发送，减少占用主动消息额度。 ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22))
- 使用 Go 1.27.5 构建，包含上游对标准库的安全修复。

## 修复

- Core 没有公网地址时也能发送图片和文件，单个文件不超过 5 MiB。 ([#32](https://github.com/AlonaBot/alonabot-adapter-qq/pull/32))
- 带图片或表情的消息不再混入平台标记，图片和文字保持原来的顺序，表情显示名称。 ([#25](https://github.com/AlonaBot/alonabot-adapter-qq/pull/25))
- 修正普通文字按 Markdown 发送时括号丢失、出现多余反斜杠等问题。 ([#27](https://github.com/AlonaBot/alonabot-adapter-qq/pull/27))
- 单条异常消息、重连时被限流或令牌失效，不再使账号停止。 ([#28](https://github.com/AlonaBot/alonabot-adapter-qq/pull/28))
- 大于 1 MiB 的附件可以完整读取。 ([#30](https://github.com/AlonaBot/alonabot-adapter-qq/pull/30))
- 单聊快捷菜单点击后不再一直加载。 ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22))
