<div align="center">

[English](README.md) · **简体中文**

<img src="assets/qq.png" width="80" height="80" alt="QQ 图标">

# AlonaBot QQ 适配器

通过 QQ 官方 Bot API，将 QQ 群、C2C 单聊、频道与频道私信接入 AlonaBot。

[![CI](https://img.shields.io/github/actions/workflow/status/AlonaBot/alonabot-adapter-qq/ci.yml?branch=main&label=CI)](https://github.com/AlonaBot/alonabot-adapter-qq/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AlonaBot/alonabot-adapter-qq)](https://github.com/AlonaBot/alonabot-adapter-qq/releases/latest)
[![License](https://img.shields.io/github/license/AlonaBot/alonabot-adapter-qq)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/AlonaBot/alonabot-adapter-qq)](go.mod)

</div>

## 功能

- **四类会话**：接收 QQ 群、C2C 单聊、频道与频道私信消息，并向对应会话发送回复。
- **两种接入方式**：默认使用带签名验证的 Webhook，也可选择 WebSocket；WebSocket 维护心跳与会话恢复。
- **文本与媒体**：收发文本、提及和图片；群与 C2C 还支持收发语音、视频和文件。
- **Markdown 与按钮**：发送 Markdown、回调按钮与 URL 按钮，将按钮点击交给 AlonaBot 插件处理。
- **多账号实例**：一个适配器进程管理多个独立 QQ 账号实例，可分别配置沙箱与频道消息订阅范围。
- **持久化接收状态**：跨重启保存事件去重记录、回复上下文和消息序号。

## 安装

在 AlonaBot WebUI 的「插件 → 商店」中找到 **QQ** 并一键安装，或执行：

```fish
alonabot plugin install alonabot-adapter-qq
```

安装依赖仓库已发布的 Release。也可按仓库来源安装：

```fish
alonabot plugin install --source AlonaBot/alonabot-adapter-qq
```

源码构建见[开发指南](docs/development/zh-CN/README.md)。

## 配置

按[使用指南](docs/guide/zh-CN/usage.md)配置账号、Webhook 或 WebSocket；[配置参考](docs/reference/zh-CN/configuration.md)列出字段与默认值。

## 平台能力

| 能力 | QQ 群 / C2C 单聊 | 频道 / 频道私信 |
| --- | --- | --- |
| 会话接入 | QQ 群、C2C 单聊 | 频道、频道私信 |
| 文本、提及 | 收发 | 收发 |
| 图片 | 收发 | 收发 |
| 语音、视频、文件 | 收发 | 接收 QQ 下发的附件；发送暂不支持 |
| Markdown | 发送，需平台权限 | 发送，需平台权限 |
| QQ 原生 Markdown（`qq.markdown`） | 原样发送 | 原样发送，需平台权限 |
| 引用与回复 | 回复已接收消息，使用其 QQ 回复上下文 | 收发引用消息 |
| 回调按钮、URL 按钮 | 随 Markdown 发送，需平台权限 | 随 Markdown 发送，需平台权限；频道私信按钮待实号确认 |
| 主动发送 | 受账号授权与 QQ 配额约束 | 受账号授权与 QQ 配额约束 |
| 消息编辑、撤回 | 暂不支持 | 暂不支持 |
| 命令菜单同步 | 暂不支持 | 暂不支持 |

按钮附在消息末尾的文本或 Markdown 上，最多 5 行、每行 5 个，标签最多 10 个 Unicode 字符。语音优先使用 SILK，媒体格式由 QQ 平台决定，适配器保留原格式。

当前自动化验证使用本地 QQ 模拟端与真实 Core/SDK；真实账号的审核、权限、WebSocket 可用性及频道私信按钮仍需平台联调。场景限制和验证范围见[使用指南](docs/guide/zh-CN/usage.md)。

## 开发

[全部文档](docs/README.md)

使用配套 AlonaBot CLI 构建时自动包含工程资源。独立运行时，将 `bot.json` 放在工作目录并在仓库根目录执行 `go run ./cmd/alonabot-adapter-qq`。[独立运行指南](docs/development/zh-CN/README.md#独立运行)提供账号配置和消息发送示例。

- [开发与验证](docs/development/zh-CN/README.md) · [贡献指南](CONTRIBUTING.zh-CN.md)
- [编码规范](docs/standards/zh-CN/README.md) · [打包与发布](docs/development/zh-CN/releasing.md)
- [AlonaBot 文档站](https://alonabot.github.io/) · [Core 仓库](https://github.com/AlonaBot/AlonaBot)

许可证：[MIT License](LICENSE)。

QQ Logo 版权归腾讯所有，素材原样取自 [QQ 官网](https://im.qq.com/index)的[官方 PNG](https://static-res.qq.com/static-res/imqq/qq-logo.png)。
