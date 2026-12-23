---
name: alonabot-platform-api
description: 修改或排查 QQ 机器人 API v2 的 access_token、Webhook 验签、WebSocket 会话、openid、消息收发与回复序号、富媒体、Markdown、按钮互动或平台错误码时使用。
---

# QQ 机器人平台接口

以 [QQ 机器人 API v2](https://bot.q.qq.com/wiki/develop/api-v2/#接入票据) 为准，SDK 示例只作参考。按现行目录和[消息收发概述](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html#收发场景)选页，群聊、单聊和互动查 `autogen/api/` 与 `autogen/event/`，频道、私信和素材查 `server-inter/`。新旧页冲突时，先核对[变更记录](https://bot.q.qq.com/wiki/develop/api-v2/changelog.html#变更记录)明确生效的调整，再按对应接口的字段表处理，其余通则查调用指南。

## 按任务查官方文档

| 要改什么 | 官方文档 | 本仓代码 |
| --- | --- | --- |
| 获取、缓存和刷新 access_token | [获取凭证](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/access-token.html#获取-access-token) · [刷新](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/access-token.html#凭证有效期与刷新) · [请求地址与鉴权](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html#调用方式) | [AccessToken、Request](../../../internal/client/client.go) |
| Webhook 签名、验证地址和确认事件 | [验签](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/interface-framework/sign.html#验证签名) · [地址验证](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/webhook.html#回调地址及事件监听配置) · [OpCode](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/payload.html#opcode-含义) | [signingKey](../../../internal/instance/adapter.go) · [webhook](../../../internal/instance/webhook.go) |
| WebSocket 鉴权与订阅 | [Identify](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/websocket.html#登录鉴权获得-session) · [Intents](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/payload.html#事件订阅-intents) | [connect 和各 intent 常量](../../../internal/instance/gateway.go) · [Payload](../../../internal/protocol/events.go) |
| 心跳、断线和补发 | [心跳 ACK](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/websocket.html#发送心跳-ack) · [Resume](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/websocket.html#恢复登录态-session) · [关闭码](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/event-emit/websocket.html#websocket-错误码) | [receiveGateway、runGateway](../../../internal/instance/gateway.go) · [dispatch、saveSequence](../../../internal/instance/events.go) |
| 识别发送者与目标 | [openid 范围](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html#唯一身份机制) · [群 @](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_at_message_create.html#事件体) · [单聊](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/c2c_message_create.html#事件体) | [Convert](../../../internal/inbound/events.go) · [TargetSession、ParseTarget](../../../internal/protocol/session.go) |
| 群聊 `/v2/groups/{group_openid}/messages`、单聊 `/v2/users/{user_openid}/messages` | [群聊请求体](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_messages.post.html#请求体) · [单聊请求体](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_messages.post.html#请求体) | [messagePath、Sender.Send](../../../internal/outbound/send.go) |
| 子频道 `/channels/{channel_id}/messages`、频道私信 `/dms/{guild_id}/messages` | [子频道权限和参数](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/send.html#功能描述) · [发送私信](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/dms.html#发送私信) | [messagePath、sendImage](../../../internal/outbound/send.go) · [DMPrefix](../../../internal/protocol/session.go) |
| 被动回复、主动推送与去重 | [频率与时效](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html#频率与时效规则) · [消息去重](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html#消息去重) | [SendChain、replyWindow](../../../internal/instance/send.go) · [ReplyContext](../../../internal/protocol/events.go) · [Sender.Send](../../../internal/outbound/send.go) |
| 富媒体上传 | [群聊文件](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_files.post.html#请求体) · [单聊文件](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_files.post.html#请求体) · [频道图片](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/send.html#multipart-form-data-专有参数) | [directMediaMaxBytes、mediaUploadRequest、sendImage](../../../internal/outbound/send.go) · [媒体读取](../../../internal/outbound/media.go) |
| Markdown 图文 | [格式](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/type/markdown.html#支持格式) · [素材上传](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/material-management.html#使用流程) | [groupMarkdown](../../../internal/outbound/markdown.go) · [图文渲染](../../../internal/outbound/render.go) · [markdownImageMaxBytes、markdownImage](../../../internal/outbound/markdown_media.go) |
| 按钮布局与动作 | [键盘](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_groups_group_openid_messages.post.html#schema-keyboard) · [Action](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_messages.post.html#schema-action) | [Plan](../../../internal/outbound/plan.go) · [renderButton、keyboardMaxRows、keyboardMaxColumns、KeyboardMaxLabelCharacters](../../../internal/outbound/keyboard.go) |
| 互动事件与应答 | [INTERACTION_CREATE](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/interaction_create.html#事件体) · [PUT 应答](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/interactions_interaction_id.put.html#互动事件响应) | [convertInteraction](../../../internal/inbound/events.go) · [dispatch](../../../internal/instance/events.go) |
| 失败分类、追踪和重试 | [响应结构](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html#响应结构) · [错误码](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html#openapi-错误码) · [重试策略](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html#错误处理与重试策略) | [APIError、Request](../../../internal/client/client.go) · [sendError](../../../internal/outbound/send.go) |

## 容易出错的地方

1. **凭证与错误体**。用 `appId`、`clientSecret` 换取凭证，按 `expires_in` 秒缓存，进入刷新窗口前重复获取通常返回原值。[凭证接口](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/access-token.html#返回参数)即使 HTTP 200 也可能返回非零 `code`，通用 OpenAPI 看 `err_code`，[频道审核](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/send.html#错误码)示例仍用 `code`。只看 HTTP 会漏判业务失败。遇 `40011027` 时按上表重试策略先刷新凭证。
2. **两处签名**。[Webhook](../../../internal/instance/webhook.go) 用 `X-Signature-Timestamp` 拼原始请求体，验十六进制解码后的 `X-Signature-Ed25519`。地址验证 `opValidation` 则签 `event_ts + plain_token`，回传原令牌和十六进制签名。重编码 JSON 或混用时间戳会导致验证失败。
3. **网关序号**。[connect](../../../internal/instance/gateway.go) 从 Hello 读取毫秒周期，首次用 `QQBot <access_token>` 和 intents 鉴权。心跳 `d` 带最新 `s`，尚无序号时传 `null`。恢复时用 READY 的 `session_id` 和已处理的 `s`，提前推进会漏掉补发事件。关闭码 `4006`、`4007` 要重新 Identify，继续 Resume 会被拒绝。
4. **会话身份**。openid 随 AppID 变化。群消息用 `group_openid` 定位群，`author.member_openid` 标识发言人，单聊用 `author.user_openid`。频道私信取私信会话的 `guild_id`，保留 [DMPrefix](../../../internal/protocol/session.go)，否则会按 C2C 路由。
5. **回复凭据**。群聊和单聊回复消息用 `d.id` 作 `msg_id`，回复接口支持的事件用外层 `id` 作 `event_id`，二选一。两者都省略会按主动消息处理，可能被用户开关或频控拒绝。群聊和单聊分机器人与接收关系限频，子频道还要求 WebSocket 在线，私信另有每日额度，具体数值见上表。核对各场景的被动时效，[SendChain](../../../internal/instance/send.go) 超过 `replyWindow` 会清空凭据。
6. **拆发与重试**。同一 `msg_id` 下每条新消息递增 `msg_seq`，复用组合会被去重。[Sender.Send](../../../internal/outbound/send.go) 在请求前保存序号。若重试同一次发送，[复用原组合](https://bot.q.qq.com/wiki/develop/api-v2/dev-prepare/api-call-guide.html#重试时的幂等要求)，换号可能多发一条。
7. **上传副作用**。群聊和单聊各用目标的 `/files`，设置 `srv_send_msg=false`，再把有效的 `file_info` 填到 `media.file_info`。设为 `true` 会直接发送并消耗主动额度，再调用消息接口会重复发送。[上传结果](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html#富媒体消息)有 `ttl`，两种场景不互通。子频道图片走 `image` 或 multipart `file_image`。
8. **Markdown 素材**。群聊和单聊传 `markdown` 时清空顶层 `content` 和 `ark`，避免字段冲突。内联图片经 `prepare`、预签名 PUT、`complete` 取得 `qqbot-media://` 引用。引用绑定机器人，[删除素材](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/material-management.html#删除图片)后新消息立即失去引用，已转存的消息仍可显示。
9. **键盘与应答**。键盘模板 `id` 与自定义 `content` 互斥。[renderButton](../../../internal/outbound/keyboard.go) 将回调令牌放进 `action.data`，点击从 `data.resolved.button_data` 取回。按钮和快捷菜单须在有效期内用 `d.id` 应答一次，误用外层事件 ID 或只回 Webhook ACK 会让客户端等待至超时。本仓只处理按钮。频道[被动事件清单](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/channel/message/send.html#主动消息与被动消息)未列按钮事件，频道点击后的消息回复需单独验证。

## 修改接口的步骤

1. 对照[变更记录](https://bot.q.qq.com/wiki/develop/api-v2/changelog.html#变更记录)核实目标场景、权限、事件名和字段。改订阅时同时核对 Webhook 管理端选项和 WebSocket intents。
2. 同步[本地 QQ 模拟端](../../../integration/adapter_test.go)相应的主机拦截、网关帧、签名回调或请求断言。流程见[开发技能](../alonabot-develop/SKILL.md)、[测试技能](../alonabot-test/SKILL.md)，命令见[开发指南](../../../docs/agent/zh-CN/development.md)。
3. 账号能否连接 WebSocket、子频道在线要求、主动消息开关与审核、频道 Markdown 权限、私信按钮回流和图片实际转存，须经授权用真实 QQ 账号确认。
