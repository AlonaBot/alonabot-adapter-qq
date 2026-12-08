<div align="center">

**English** · [简体中文](README.zh-CN.md)

<img src="assets/qq.png" width="80" height="80" alt="QQ icon">

# AlonaBot QQ Adapter

Connect QQ groups, C2C chats, channels and channel DMs to AlonaBot through QQ's official Bot API.

[![CI](https://img.shields.io/github/actions/workflow/status/AlonaBot/alonabot-adapter-qq/ci.yml?branch=main&label=CI)](https://github.com/AlonaBot/alonabot-adapter-qq/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AlonaBot/alonabot-adapter-qq)](https://github.com/AlonaBot/alonabot-adapter-qq/releases/latest)
[![License](https://img.shields.io/github/license/AlonaBot/alonabot-adapter-qq)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/AlonaBot/alonabot-adapter-qq)](go.mod)

</div>

## Features

- **Four conversation types**: receive messages and send replies in QQ groups, C2C chats, channels and channel DMs.
- **Two event transports**: use signed Webhooks by default, or choose WebSocket with heartbeats and session recovery.
- **Text and media**: send and receive text, mentions and images; groups and C2C also support voice, video and files.
- **Markdown and buttons**: send Markdown, callback buttons and URL buttons, and route button clicks to AlonaBot plugins.
- **Multiple accounts**: manage independent QQ account instances in one adapter process, each with its own sandbox and channel subscription settings.
- **Persistent receive state**: preserve event deduplication records, reply contexts and message sequences across restarts.

## Installation

Find **QQ** under **Plugins → Store** in the AlonaBot WebUI and install it with one click, or run:

```fish
alonabot install alonabot-adapter-qq
```

Installation requires a published release. You can also install by repository source:

```fish
alonabot install --source AlonaBot/alonabot-adapter-qq
```

To build from source, see the [development guide](docs/development.md).

## Configuration

Create a bot in the [QQ developer console](https://bot.q.qq.com/), obtain its AppID and AppSecret, and configure API permissions, sandbox members and outbound IP allowlisting.

These are all settings for an account instance, as defined in the [configuration schema](adapter_config_schema.json):

| Field | Description | Default |
| --- | --- | --- |
| `app_id` | QQ bot AppID; required | None |
| `app_secret` | QQ bot AppSecret; required; secret field with support for Core environment variable references | None |
| `mode` | Event transport: `webhook` or `websocket` | `webhook` |
| `sandbox` | Use the QQ sandbox API | `false` |
| `guild_messages` | Channel subscriptions: `mentions` for @messages; `all` for all messages, requiring QQ permission | `mentions` |

Merge this account instance into `core_config.json` in the Core data directory. Fill in the AppID and set `QQ_APP_SECRET` in the environment that runs Core:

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

Restart or re-enable the instance through Core management. The default Webhook mode requires a public HTTPS reverse proxy to Core. Start the instance, then save this callback URL in the QQ developer console:

```text
https://YOUR_DOMAIN/plugins/alonabot-adapter-qq/webhook/main
```

The final `main` matches the instance name. Subscribe to the message events you need and `INTERACTION_CREATE` for buttons. Full group messages also require `GROUP_MESSAGE_CREATE` and permission in the QQ group settings.

For WebSocket, set `mode` to `websocket`; no inbound callback URL is needed. Confirm availability with your QQ account. See the [usage guide](docs/usage.md) for the full setup, public media URL requirements and button examples.

## Platform capabilities

| Capability | QQ groups / C2C chats | Channels / channel DMs |
| --- | --- | --- |
| Conversations | QQ groups, C2C chats | Channels, channel DMs |
| Text, mentions | Send and receive | Send and receive |
| Images | Send and receive | Send and receive |
| Voice, video, files | Send and receive | Receive attachments supplied by QQ; sending is not yet supported |
| Markdown | Send; platform permission required | Send; platform permission required |
| References and replies | Reply to received messages using their QQ reply context | Send and receive message references |
| Callback and URL buttons | Send with Markdown; platform permission required | Send with Markdown; platform permission required; DM buttons await live confirmation |
| Proactive messages | Subject to account permissions and QQ quotas | Subject to account permissions and QQ quotas |
| Message editing, deletion | Not yet supported | Not yet supported |
| Command menu synchronization | Not yet supported | Not yet supported |

Buttons attach to the final text or Markdown part of a message, with up to 5 rows, 5 buttons per row and 10 Unicode characters per label. Prefer SILK for voice. QQ determines accepted media formats; the adapter preserves the original format.

Automated verification uses local QQ simulators and real Core/SDK. Live account approval, permissions, WebSocket availability and channel DM buttons still require platform testing. See the [usage guide](docs/usage.md) for scenario limits and validation coverage.

## Development

`qq.New()` supplies the adapter with its embedded project resources. To run it on its own, put `bot.json` in the working directory and use `go run ./cmd/alonabot-adapter-qq` from the repository root. The [standalone guide](docs/development.md#run-standalone) shows the account settings and how to send a message.

- [Development and verification](docs/development.md) · [Contributing](CONTRIBUTING.md)
- [Coding standards](docs/coding-standards.md) · [Packaging and releases](docs/releasing.md)
- [AlonaBot documentation](https://alonabot.github.io/) · [Core repository](https://github.com/AlonaBot/AlonaBot)

License: [MIT License](LICENSE).

QQ logo © Tencent. Original asset from the [official QQ website](https://im.qq.com/index): [source PNG](https://static-res.qq.com/static-res/imqq/qq-logo.png).
