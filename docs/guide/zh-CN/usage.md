# 接入 QQ 官方机器人

[English](../en/usage.md)

QQ Adapter 与 Core 均需支持组件协议 3.0，不能与旧协议组件混跑。在 QQ 开放平台创建机器人，取得 AppID、AppSecret，配置沙箱成员、所需接口权限和出口 IP 白名单。账号审核、按钮权限、群主动发言和消息范围由 QQ 平台控制。QQ 自 2026 年 4 月 23 日起向全部机器人开放群聊和 C2C 自定义 Markdown，频道仍需申请权限。

## 配置账号

在 Core 数据目录的 `core_config.json` 中合并：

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

`app_secret` 是 secret 字段，支持 Core 的环境变量引用。凭证仅配置在本机。配置声明见 [adapter_config_schema.json](../../../adapter_config_schema.json)。

- `mode`：`webhook`（默认）或 `websocket`，每个实例选择一种。
- `sandbox`：默认 `false`，启用后使用 QQ 沙箱 API。沙箱与正式环境的事件相互独立；账号在线却收不到群消息时，先检查此项。
- `guild_messages`：`mentions`（默认）接收频道 @消息；`all` 订阅频道全量消息，需要对应平台权限。

修改后重启或通过 Core 管理入口重新启用实例。一个 Adapter 进程可管理多个独立实例。

## Webhook

将公网 HTTPS 反向代理转发到 Core，回调地址填写：

```text
https://YOUR_DOMAIN/plugins/alonabot-adapter-qq/webhook/main
```

末尾 `main` 与实例名一致。回调由适配器按该实例 AppSecret 验签，无需 Core 管理 token。在 QQ 控制台勾选群消息、C2C、频道、频道私信及 `INTERACTION_CREATE`；接收群全量消息需勾选 `GROUP_MESSAGE_CREATE` 并取得群设置授权。

公网 HTTPS、域名和证书由部署环境提供。先启动 Core 实例，再保存 QQ 回调配置，以便完成地址验证。

## WebSocket

将 `mode` 改为 `websocket`。适配器获取网关、鉴权并按 QQ 提供的周期发送心跳，保存 Session 与已处理序号，断线后按协议恢复，期间账号显示「重连中」和原因。此模式无需入站回调地址。账号是否仍允许使用 WebSocket，需由真实账号联调确认；SDK 的旧下线说明与现行平台文档存在时间差异。

## 群聊唤醒词没有触发回复

在同一个群里先单独发送唤醒词，再 @ 机器人发送相同的词。对照 QQ 推送的事件类型，Webhook 和 WebSocket 都适用。

- 两条都没收到时，先核对实例的 `sandbox` 与目标群所在环境。正式群使用 `false`。WebSocket 返回 `READY` 只说明当前环境的连接已就绪。
- 只收到 `GROUP_AT_MESSAGE_CREATE` 时，检查群内机器人是否获准接收全部消息。使用 Webhook 时还要核对 `GROUP_MESSAGE_CREATE` 订阅。仅靠 @ 消息无法触发普通群消息中的唤醒词。
- 已收到 `GROUP_MESSAGE_CREATE` 时，检查当前群所用 Agent Profile 的 `triggers` 是否包含 `wake_word`，并确认 `wake_words` 包含测试词。

## 会话与内容

| 内容 | QQ 群 / C2C | 频道 / 频道私信 |
| --- | --- | --- |
| 文本、提及、引用 | 收发 | 收发 |
| Markdown | 发送 | 发送，需权限 |
| 图片 | 收发 | 收发 |
| 语音、视频、文件 | 收发 | 接收平台下发的附件；发送返回 `UNSUPPORTED` |
| 回调与 URL 按钮 | 随 Markdown 发送 | 随 Markdown 发送；私信 keyboard 依官方参数继承条款实现，待真实账号确认 |

会话字符串采用 `实例:类型:会话ID`。实例名为 `main` 时，群、C2C、频道和频道私信分别使用 `main:group:<group_openid>`、`main:private:<user_openid>`、`main:channel:<channel_id>` 和 `main:private:dm:<dm_guild_id>`。原先使用 `qq:c2c:<user_openid>` 或 `qq:dm:<dm_guild_id>` 作为保存目标的插件，应按原配置的机器人实例换算。消息引用从 `sid/消息ID@实例` 改为 `sid/消息ID`，用 `message.Ref(sid, messageID)` 生成。

当前会话可直接使用 `c.Session()`。跨会话发送时使用带实例的 SID。C2C 私聊需要该应用的 `user_openid`，群消息中的 `member_openid` 可能不同。

连续文本和提及合并发送，提及使用 QQ 原生交互标签并通过 Markdown 呈现。连续文字与图片（含图片说明）合并为一条 Markdown 图文，保持原顺序，支持在末尾附加按钮。普通文本提升格式时转义，已有 Markdown 保留格式。独立图片和其他媒体沿用媒体发送流程；最后一条仍为独立媒体时，附加按钮在调用 QQ 前返回 `UNSUPPORTED`。一条逻辑消息可包含多个物理发送；后续失败保留已确认消息 ID 与部分成功回执。平台拒绝、限频和结果未知直接返回；除下文的被动回复转主动发送外，发送不自动重试。

Core 的 `c.Reply` 使用管理员的回复配置。需要在发送消息链时沿用该配置，调用 `c.Send(chain, send.Options{ReplyConfig: true})`。QQ 被动发送独立遵循平台规则：无显式引用时，使用该会话最近收到的消息或按钮事件；显式引用的入站消息使用自己的回复上下文。群聊和单聊的被动回复有效期为 60 分钟，频道和频道私信为 5 分钟。过期后转为主动发送。群聊和单聊中，如果 QQ 明确拒绝被动回复，原因是过期或次数用完，适配器会将当前消息主动发送一次。同一条链的剩余消息和后续使用该回复上下文的消息也按主动消息发送。每次被动发送持久分配 `msg_seq`；主动发送受账号授权和 QQ 配额约束。

普通文本用 `message.Text(text)`，Markdown 用 `message.Markdown(content)`。升级时将原先带 `TextSegment.Format` 的写法替换为相应构造函数。

## Markdown 格式

要保留 QQ 专有语法，将 `github.com/AlonaBot/alonabot-adapter-qq/message` 导入为 `qqmessage`，直接写 `qqmessage.Markdown("__标题__")`。SDK 的 `message.Markdown` 会先由 Core 解析，再由适配器还原为 QQ Markdown。`qq.markdown`（版本 1，仅出站）将正文原样写入 `markdown.content`，调用方须自行转义外部文本。发往其他平台时返回 `UNSUPPORTED`。

适配器保留 QQ 支持的一级、二级标题、粗体、斜体、粗斜体、删除线、链接、有序和无序列表、嵌套列表、引用、分隔线、段落与换行，并发送行内代码和围栏代码块。Core 转换出的 Markdown 块标记会恢复为平台语法，普通文本保持字面含义。GFM 表格和任务清单沿用可读文本表示。官方能力范围见 [Markdown 消息](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/type/markdown.html)与[素材管理](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/material-management.html)。

## 媒体

Markdown 图文在发送前读取 PNG、JPEG 或 GIF 的实际尺寸；WebP 使用 QQ 允许的省略尺寸语法。公网图片使用 HTTPS URL；Core 媒体和内联 Base64 图片通过 QQ 素材管理接口上传，使用 `qqbot-media://` 引用，单图上限为 10 MiB。发送确认后删除本次上传素材以释放配额，QQ 已转存的历史消息保留；投递结果未知时保留素材并记录标识，清理失败同样记录原因。读取、解析或上传失败会在发送消息前返回完整错误。

群/C2C 先上传媒体再发送 `file_info`。HTTPS 来源直接交给 QQ；5 MiB 以内的 Core 媒体使用 `file_data` 直接上传；更大的 Core 媒体通过 `Core.MediaURL` 签发临时 URL，需将 Core `base_url` 配置为 QQ 可访问的公网 HTTPS 地址，并代理 `/media/`。频道及频道私信图片通过 multipart 流式读取 Core 媒体。5 MiB 以内的内联 Base64 在群/C2C 使用 `file_data` 直接上传；更大内容先经 `sdk/media.Upload` 上传到 Core。

适配器不转码。群/C2C 语音优先提供 SILK；其他格式以平台权限和响应为准。入站附件按需分块读取，签名文件句柄随账号凭证轮换失效，平台下载 URL 到期后读取会返回错误。

## 在插件中使用按钮

```go
// Selection 保存按钮动作的业务参数。
type Selection struct {
    Item string `json:"item"`
}

// 在插件构造函数中登记；p 为 *sdk.Plugin。
action := button.New[Selection]("select")
p.OnButton(action).Handle(func(c *sdk.ButtonContext, selected Selection) error {
    // 在这里处理 selected.Item；错误返回给 Core。
    return nil
})

// 在消息 Handler 中发送；正文和按钮标签由插件 i18n 提供。
_, err := c.Send(message.Chain{
    message.Markdown(c.T("selection_prompt")),
    message.Buttons([]message.Button{
        action.Button(c.T("selection_confirm"), Selection{Item: "example"}),
        message.URLButton(c.T("selection_docs"), "https://alonabot.github.io/"),
    }),
}, send.Options{ReplyConfig: true})
```

导入 `sdk`、`sdk/button`、`sdk/message`、`sdk/send`。按钮最多五行，每行五个，标签最多十个 Unicode 字符；超限返回错误并保留原输入。Core 负责 token、Schema、目标和每次点击的权限验证；适配器负责 QQ 渲染、点击者身份和互动确认。QQ 协议确认只结束客户端等待，业务结果由插件后续回复提供。

## 接收状态与验证范围

事件 ID 去重记录、回复上下文和消息序号存放在组件受管数据目录，跨重启保留。去重日志写入发生在 Core 接纳后；进程在两个提交点之间崩溃时，事件可能再次交付。QQ 未公开确定的重放窗口，本版本保留记录至组件数据清理，磁盘占用随事件量增长。

升级到 Core 0.6 时保留组件数据目录。适配器首次读取旧回复或私信按钮关联记录时，按记录所在的实例和 QQ 应用转换会话并保存新记录，原文件与事件去重键保留。Core 单独迁移其状态库中的会话记录。

自动化验收使用本地 QQ 模拟端与真实 Core/SDK。真实 QQ 账号、权限、审核、频道私信按钮及 WebSocket 可用性留待平台联调。

官方依据：[事件与签名](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/interface-framework/sign.html)、[群消息发送](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_messages.post.html)、[频道消息发送](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/send.html)、[互动回应](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/interactions_interaction_id.put.html)。
