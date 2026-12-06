# 0.1.0

## 新增

- QQ 官方 Bot API 适配器，覆盖群聊、C2C、频道与频道私信，提供 Webhook 和 WebSocket 接入。
- 有序消息与媒体发送、Markdown 渲染、基于 Core token 的回调与 URL 按钮，以及部分成功回执。
- 签名验证、持久化事件去重与回复序号、入站媒体读取，以及双语配置文档。
- 使用本地 QQ 模拟端运行真实 Core/SDK 集成验收；真实 QQ 账号验证待后续进行。
- 采用腾讯 QQ 官网的官方 Logo 原始素材，随组件归档提供并用于商店展示。
- 迁移至 AlonaBot SDK v0.5.1-0.20261206030809-8bd85b92bcbb，使用协议主版本 2、泛型 Adapter 注册表、标准 Sender 和 HTTPProvider。协议 1 的现有部署需协调升级 Core 和 QQ 适配器至协议 2 兼容版本。
