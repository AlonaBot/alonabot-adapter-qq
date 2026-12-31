# 0.3.2 - 2026-12-31

## Fixed

- Commands and model replies now work when QQ delivers a group mention as a regular group message. The adapter recognizes the bot and strips its leading mention. ([#45](https://github.com/AlonaBot/alonabot-adapter-qq/pull/45))
- Webhook sequence numbers no longer interfere with WebSocket session recovery. When switching modes, update both the QQ dashboard and the adapter instance, then save the event subscriptions in the dashboard.
- When QQ rejects a subscription to all channel messages, the adapter reports close code `4014` and stops reconnecting. For group chats alone, set `guild_messages` to `mentions`. Receiving all channel messages still requires permission.
