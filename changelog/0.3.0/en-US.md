# 0.3.0 - 2026-12-26

## Added

- Quoted messages include the original text and images, and quoted merged forwards include their text. ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22), [#25](https://github.com/AlonaBot/alonabot-adapter-qq/pull/25), [#33](https://github.com/AlonaBot/alonabot-adapter-qq/pull/33))
- Accounts show their reconnecting state and the reason while disconnected. Startup connection failures are retried, while clear rejections from QQ, such as a wrong AppSecret, show as failed. ([#23](https://github.com/AlonaBot/alonabot-adapter-qq/pull/23))
- Plugins can send QQ's own Markdown syntax unchanged with `message.Markdown` from `github.com/AlonaBot/alonabot-adapter-qq/message`. ([#29](https://github.com/AlonaBot/alonabot-adapter-qq/pull/29))

## Changed

- **Requires Core v0.7.0**: this release uses component protocol 3.0 and must be upgraded together with Core and the other components. Back up your data first. Older Core versions cannot load this package, and Core v0.7.0 cannot load older packages. ([#18](https://github.com/AlonaBot/alonabot-adapter-qq/pull/18), [#31](https://github.com/AlonaBot/alonabot-adapter-qq/pull/31))
- Production API calls use `api.bot.qq.com`. Deployments that restrict outbound domains must allow it. ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22))
- Group and direct replies within 60 minutes are sent as passive replies, which uses less of the proactive message quota. ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22))
- Built with Go 1.27.5, which includes upstream security fixes in the standard library.

## Fixed

- Images and files up to 5 MiB each can be sent when Core has no public address. ([#32](https://github.com/AlonaBot/alonabot-adapter-qq/pull/32))
- Messages with images or stickers no longer contain platform markup. Images and text keep their original order, and stickers show their names. ([#25](https://github.com/AlonaBot/alonabot-adapter-qq/pull/25))
- Plain text sent as Markdown no longer loses parentheses or gains extra backslashes. ([#27](https://github.com/AlonaBot/alonabot-adapter-qq/pull/27))
- One malformed message, rate limiting while reconnecting, or an expired token no longer stops the account. ([#28](https://github.com/AlonaBot/alonabot-adapter-qq/pull/28))
- Attachments larger than 1 MiB can be read in full. ([#30](https://github.com/AlonaBot/alonabot-adapter-qq/pull/30))
- Quick menu items in direct chats no longer keep loading after a tap. ([#22](https://github.com/AlonaBot/alonabot-adapter-qq/pull/22))
