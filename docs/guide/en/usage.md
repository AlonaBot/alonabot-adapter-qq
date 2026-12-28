# Connect an official QQ bot

[简体中文](../zh-CN/usage.md)

QQ Adapter and Core must both use component protocol 3.0. Older components cannot run in the same Core session. Create a bot in QQ's developer console, obtain its AppID/AppSecret, and configure sandbox members, API permissions and outbound IP allowlisting. QQ controls approval, buttons, proactive messaging and group message visibility. Since April 23, 2026, custom Markdown is available to all bots in groups and C2C chats; channels still require permission.

## Configure an account

Merge this into the Core data directory's `core_config.json`:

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

`app_secret` is a secret field and supports Core environment references. Keep credentials local. See [adapter_config_schema.json](../../../adapter_config_schema.json).

- `mode`: `webhook` (default) or `websocket`, one transport per instance.
- `sandbox`: defaults to `false`; enables the QQ sandbox API. Sandbox and production events are separate; if the account is online but receives no group messages, check this setting first.
- `guild_messages`: `mentions` (default) subscribes to channel mentions; `all` subscribes to all channel messages and requires QQ permission.

Restart or re-enable the instance through Core management after editing. One Adapter process can manage multiple isolated accounts.

## Webhook

Reverse-proxy public HTTPS to Core and configure this QQ callback URL:

```text
https://YOUR_DOMAIN/plugins/alonabot-adapter-qq/webhook/main
```

`main` matches the instance name. The Adapter verifies the QQ signature with that instance's AppSecret; a Core management token is unnecessary. Subscribe to group, C2C, channel, channel DM events and `INTERACTION_CREATE`. Full group messages also require `GROUP_MESSAGE_CREATE` and permission in the QQ group settings.

Your deployment supplies the HTTPS domain and certificate. Start the Core instance before saving QQ's callback settings so verification can complete.

## WebSocket

Set `mode` to `websocket`. The Adapter obtains the gateway, authenticates, follows QQ's heartbeat interval, saves its Session/processed sequence and resumes after disconnects. The account shows **Reconnecting** with the reason in the meantime. No inbound callback is needed. Confirm account-specific WebSocket availability during live testing: older SDK deprecation notices and current API documentation differ in age.

## A wake word gets no reply in a group

Send the wake word on its own, then mention the bot with the same word in the same group. Compare the events QQ delivers over Webhook or WebSocket.

- If neither arrives, check that `sandbox` matches the group environment. Use `false` for production groups. WebSocket `READY` confirms the connection to the selected environment only.
- If only `GROUP_AT_MESSAGE_CREATE` arrives, check whether the group allows the bot to receive all messages. For Webhook, also check the `GROUP_MESSAGE_CREATE` subscription. The bot needs the ordinary message to detect a wake word in it.
- If `GROUP_MESSAGE_CREATE` arrives, check the Agent Profile for this group. Include `wake_word` in `triggers` and the test word in `wake_words`.

## Sessions and content

| Content | QQ group / C2C | Channel / channel DM |
| --- | --- | --- |
| Text, mentions, references | Receive/send | Receive/send |
| Markdown | Send | Send, permission required |
| Images | Receive/send | Receive/send |
| Voice, video, files | Receive/send | Receive attachments provided by QQ; sending returns `UNSUPPORTED` |
| Callback and URL buttons | Send with Markdown | Send with Markdown; DM keyboard follows QQ's parameter inheritance and awaits live confirmation |

Session IDs use `instance:type:chatID`. For an instance named `main`, use `main:group:<group_openid>`, `main:private:<user_openid>`, `main:channel:<channel_id>` and `main:private:dm:<dm_guild_id>` for groups, C2C chats, channels and channel DMs, respectively. When migrating saved targets like `qq:c2c:<user_openid>` or `qq:dm:<dm_guild_id>`, use the original bot's configured instance name. Message references change from `sid/messageID@instance` to `sid/messageID`. Build them with `message.Ref(sid, messageID)`.

Use `c.Session()` for the current chat and an instance-qualified SID to send to a different chat. C2C requires the application's `user_openid`. A group message's `member_openid` may be different.

Adjacent text and mentions are merged; mentions use QQ native interaction tags rendered through Markdown. Consecutive text and images, including image captions, form one Markdown message in their original order and can carry buttons at the end. Plain text is escaped when promoted; existing Markdown keeps its formatting. Standalone images and other media retain the media sending path. Buttons on a final standalone media message return `UNSUPPORTED` before contacting QQ. A logical send may contain several physical sends; failures preserve confirmed IDs and partial results. Platform rejection, quotas and unknown outcomes are returned without automatic send retries, except for the switch from passive to proactive delivery described below.

Core's `c.Reply` applies the administrator's reply settings. Use `c.Send(chain, send.Options{ReplyConfig: true})` to apply those settings when sending a chain. QQ's passive delivery follows its own rules. With no explicit reference it uses the session's latest incoming message or button click. A reference to an incoming message uses that message's context. The passive reply window lasts 60 minutes for group and C2C chats and 5 minutes for channels and channel DMs. Sends become proactive after the window expires. If QQ explicitly rejects a group or C2C reply because the window expired or the reply count was exhausted, the adapter sends the current message proactively once. The rest of the chain and later sends using that reply context also use proactive delivery. Each passive send durably allocates a `msg_seq`. Proactive sends require QQ authorization and quota.

Use `message.Text(text)` for plain text and `message.Markdown(content)` for Markdown. Replace uses of `TextSegment.Format` with the corresponding constructor when upgrading.

## Markdown formats

To preserve QQ syntax, import `github.com/AlonaBot/alonabot-adapter-qq/message` as `qqmessage` and use `qqmessage.Markdown("__Title__")`. Core parses the SDK’s `message.Markdown` before the adapter renders it as QQ Markdown. The outbound-only `qq.markdown` format (version 1) writes the text verbatim to `markdown.content`. Escape external text yourself. Sending this segment to another platform returns `UNSUPPORTED`.

The Adapter preserves QQ-supported level-one and level-two headings, bold, italic, combined emphasis, strikethrough, links, ordered and unordered lists, nested lists, blockquotes, separators, paragraphs and line breaks. It also sends inline code and fenced code blocks. Block markers produced by Core Markdown conversion are restored to QQ syntax; plain text retains its literal meaning. GFM tables and task lists keep a readable text representation. See the official [Markdown reference](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/type/markdown.html) and [material management](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/material-management.html).

## Media

Before sending combined Markdown, the Adapter reads actual PNG, JPEG or GIF dimensions; WebP uses QQ’s optional-dimensions syntax. Public images use HTTPS URLs; Core media and inline Base64 images use QQ material uploads and `qqbot-media://` references, with a 10 MiB limit per uploaded image. Confirmed sends delete their temporary materials to release quota while QQ retains copies in historical messages. Unknown delivery outcomes retain materials and log their IDs; cleanup failures also log their causes. Read, decode or upload failures return the full error before message delivery.

Group/C2C uploads precede sending `file_info`. HTTPS sources go directly to QQ. Core media up to 5 MiB is uploaded directly with `file_data`. Larger Core media uses temporary `Core.MediaURL` URLs: set Core `base_url` to public HTTPS reachable by QQ and proxy `/media/`. Channel and channel DM images stream Core media through multipart. Inline Base64 up to 5 MiB uses direct `file_data` uploads in group/C2C; upload larger content to Core with `sdk/media.Upload` first.

No transcoding is performed. Prefer SILK for group/C2C voice; other formats depend on platform acceptance. Incoming attachments are read in chunks on demand. Signed file handles become invalid after credential rotation; expired platform download URLs return errors.

## Buttons in plugins

```go
// Selection carries the button's application parameters.
type Selection struct {
    Item string `json:"item"`
}

// Register in the plugin constructor; p is *sdk.Plugin.
action := button.New[Selection]("select")
p.OnButton(action).Handle(func(c *sdk.ButtonContext, selected Selection) error {
    // Handle selected.Item here; return errors to Core.
    return nil
})

// In a message Handler, localize the prompt and labels through plugin i18n.
_, err := c.Send(message.Chain{
    message.Markdown(c.T("selection_prompt")),
    message.Buttons([]message.Button{
        action.Button(c.T("selection_confirm"), Selection{Item: "example"}),
        message.URLButton(c.T("selection_docs"), "https://alonabot.github.io/"),
    }),
}, send.Options{ReplyConfig: true})
```

Import `sdk`, `sdk/button`, `sdk/message` and `sdk/send`. A keyboard supports five rows, five buttons per row and ten Unicode characters per label; excess input returns an error without truncation. Core validates tokens, schemas, targets and each click's permissions. The Adapter renders QQ buttons, preserves the clicking user's identity and acknowledges interactions. QQ acknowledgement ends client waiting; the plugin sends the application result separately.

## Receive state and validation

Deduplication records, reply contexts and message sequences reside in the managed component data directory and survive restarts. The event journal is written after Core admission; a crash between these commits can cause another delivery. QQ publishes no definite replay window, so this version retains records until component data cleanup; disk usage grows with event volume.

Keep the component data directory when upgrading to Core 0.6. The Adapter migrates stored reply contexts and channel DM button bindings on first read using the instance and QQ application that own the record. It saves the new record and retains the original files and deduplication keys. Core migrates the session records in its own database separately.

Automated verification uses local QQ simulators and real Core/SDK. Live QQ accounts, permissions, moderation, channel DM keyboards and WebSocket availability require later platform testing.

Official references: [signatures](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/interface-framework/sign.html), [group messages](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_messages.post.html), [channel messages](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/send.html), [interaction acknowledgement](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/interactions_interaction_id.put.html).
