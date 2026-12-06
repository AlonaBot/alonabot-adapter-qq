# 0.1.0

## Added

- Official QQ Bot API adapter for groups, C2C chats, channels and channel DMs, with Webhook and WebSocket transports.
- Ordered message/media delivery, Markdown rendering, callback and URL buttons using Core tokens, and partial-send receipts.
- Signature verification, persisted event deduplication and reply sequences, incoming media reads, and bilingual setup documentation.
- Real Core/SDK integration verification against local QQ simulators. Live QQ account validation is pending.
- Official QQ logo from Tencent’s QQ website, included unchanged in component archives and the store listing.
- Migrate to AlonaBot SDK v0.5.1-0.20261206030809-8bd85b92bcbb with protocol major version 2, the generic Adapter registry, standard senders, and HTTPProvider. Existing protocol 1 deployments require a coordinated upgrade of Core and the QQ adapter to protocol 2-compatible versions.
