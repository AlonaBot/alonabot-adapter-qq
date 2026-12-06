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
alonabot install alonabot-adapter-qq
```

安装依赖仓库已发布的 Release。也可按仓库来源安装：

```fish
alonabot install --source AlonaBot/alonabot-adapter-qq
```

源码构建见[开发指南](docs/development.zh-CN.md)。

## 配置

先在 [QQ 开放平台](https://bot.q.qq.com/)创建机器人，取得 AppID、AppSecret，并配置所需接口权限、沙箱成员和出口 IP 白名单。

以下为单个账号实例的全部配置项，以 [配置 Schema](adapter_config_schema.json) 为准：

| 字段 | 说明 | 默认值 |
| --- | --- | --- |
| `app_id` | QQ 机器人的 AppID，必填 | 无 |
| `app_secret` | QQ 机器人的 AppSecret，必填；密钥字段，支持 Core 环境变量引用 | 无 |
| `mode` | 事件接入方式：`webhook` 或 `websocket` | `webhook` |
| `sandbox` | 是否使用 QQ 沙箱 API | `false` |
| `guild_messages` | 频道消息范围：`mentions` 接收 @消息；`all` 接收全量消息，需 QQ 授权 | `mentions` |

将以下账号实例合并到 Core 数据目录的 `core_config.json`，填入 AppID，并在运行 Core 的环境中设置 `QQ_APP_SECRET`：

```json
{
  "adapters": {
    "qq": {
      "default_instance": "main",
      "instances": {
        "main": {
          "app_id": "YOUR_APP_ID",
          "app_secret": "${QQ_APP_SECRET}",
          "mode": "webhook",
          "sandbox": false,
          "guild_messages": "mentions"
        }
      }
    }
  }
}
```

重启或通过 Core 管理入口重新启用实例。默认 Webhook 模式需要将公网 HTTPS 反向代理转发到 Core；先启动实例，再在 QQ 开放平台保存回调地址：

```text
https://YOUR_DOMAIN/plugins/alonabot-adapter-qq/webhook/main
```

末尾的 `main` 对应实例名。在 QQ 开放平台订阅所需消息事件及按钮互动事件 `INTERACTION_CREATE`；群全量消息还需订阅 `GROUP_MESSAGE_CREATE` 并取得群设置授权。

选择 WebSocket 时，将 `mode` 改为 `websocket`，无需入站回调地址；账号是否可用需实号确认。完整接入步骤、媒体公网地址要求和按钮示例见[使用指南](docs/usage.zh-CN.md)。

## 平台能力

| 能力 | QQ 群 / C2C 单聊 | 频道 / 频道私信 |
| --- | --- | --- |
| 会话接入 | QQ 群、C2C 单聊 | 频道、频道私信 |
| 文本、提及 | 收发 | 收发 |
| 图片 | 收发 | 收发 |
| 语音、视频、文件 | 收发 | 接收 QQ 下发的附件；发送暂不支持 |
| Markdown | 发送，需平台权限 | 发送，需平台权限 |
| 引用与回复 | 回复已接收消息，使用其 QQ 回复上下文 | 收发引用消息 |
| 回调按钮、URL 按钮 | 随 Markdown 发送，需平台权限 | 随 Markdown 发送，需平台权限；频道私信按钮待实号确认 |
| 主动发送 | 受账号授权与 QQ 配额约束 | 受账号授权与 QQ 配额约束 |
| 消息编辑、撤回 | 暂不支持 | 暂不支持 |
| 命令菜单同步 | 暂不支持 | 暂不支持 |

按钮附在消息末尾的文本或 Markdown 上，最多 5 行、每行 5 个，标签最多 10 个 Unicode 字符。语音优先使用 SILK，媒体格式由 QQ 平台决定，适配器保留原格式。

当前自动化验证使用本地 QQ 模拟端与真实 Core/SDK；真实账号的审核、权限、WebSocket 可用性及频道私信按钮仍需平台联调。场景限制和验证范围见[使用指南](docs/usage.zh-CN.md)。

## 开发

公开入口 `qq.go` 导出 `New() adapter.Adapter[*Instance]`，实现位于 `internal/qq/`，进程入口调用 `sdk.RunAdapter`。项目源自 [AlonaBot 组件模板](https://github.com/FlanChanXwO/alonabot-plugin-template)。

- [开发与验证](docs/development.zh-CN.md) · [贡献指南](CONTRIBUTING.zh-CN.md)
- [编码规范](docs/coding-standards.zh-CN.md) · [打包与发布](docs/releasing.zh-CN.md)
- [AlonaBot 文档站](https://alonabot.github.io/) · [Core 仓库](https://github.com/AlonaBot/AlonaBot)

许可证：[MIT License](LICENSE)。

QQ Logo 版权归腾讯所有，素材原样取自 [QQ 官网](https://im.qq.com/index)的[官方 PNG](https://static-res.qq.com/static-res/imqq/qq-logo.png)。
