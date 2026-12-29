# QQ adapter architecture

[简体中文](../zh-CN/README.md)

- The [public adapter](../../../adapter.go) registers a separate instance for each account. Account credentials, reply sequence allocation and persistent receive state stay with the instance.
- The [public `message/` package](../../../message/) provides an outbound-only native QQ Markdown segment.
- [Outbound planning](../../../internal/outbound/plan.go) turns an SDK chain into ordered QQ operations without accessing account state, media storage or the network. Part indexes refer to the original chain; final message text can depend on sender-resolved image dimensions.
- The [sender](../../../internal/outbound/send.go) uses the instance’s reply context, obtains media, submits the operations and records receipts. An unknown delivery result is never automatically retried; local integration tests use a simulator rather than a live QQ account.
- [Development and checks](../../development/en/README.md) · [Coding standards](../../standards/en/README.md) · [Releases](../../development/en/releasing.md)
