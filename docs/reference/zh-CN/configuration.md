# QQ 账号配置参考

[English](../en/configuration.md)

账号实例字段以 [配置 Schema](../../../adapter_config_schema.json) 为准。环境变量名称是示例，不要把真实凭证提交到仓库。

| 字段 | 说明 | 默认值 |
| --- | --- | --- |
| `app_id` | QQ 机器人的 AppID，必填 | 无 |
| `app_secret` | QQ 机器人的 AppSecret，必填；密钥字段，支持 Core 环境变量引用 | 无 |
| `mode` | 事件接入方式：`webhook` 或 `websocket` | `webhook` |
| `sandbox` | 是否使用 QQ 沙箱 API | `false` |
| `guild_messages` | 频道消息范围：`mentions` 接收 @消息；`all` 接收全量消息，需 QQ 授权 | `mentions` |
