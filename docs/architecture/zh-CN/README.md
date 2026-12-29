# QQ 适配器架构

[English](../en/README.md)

- [公开入口](../../../adapter.go)为每个账号注册独立实例。凭证、回复序号分配与持久化接收状态仍由实例管理。
- [公开包 `message/`](../../../message/) 提供仅供出站的 QQ 原生 Markdown 片段。
- [出站计划](../../../internal/outbound/plan.go)只把 SDK 消息链编译成有序 QQ 操作，不访问账号状态、媒体存储或网络。片段下标指向原链；图片尺寸由发送器解析后再生成最终发送正文。
- [发送器](../../../internal/outbound/send.go)使用实例提供的回复上下文，负责媒体准备、平台发送和回执。结果未知时不自动重发；集成测试接模拟端，不操作真实 QQ。
- [开发与检查](../../development/zh-CN/README.md) · [编码规范](../../standards/zh-CN/README.md) · [发行](../../development/zh-CN/releasing.md)
