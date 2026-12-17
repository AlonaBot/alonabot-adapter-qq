# QQ account configuration reference

[简体中文](../zh-CN/configuration.md)

The [configuration schema](../../../adapter_config_schema.json) defines the account fields. Environment variable names below are examples; do not commit real credentials.

| Field | Description | Default |
| --- | --- | --- |
| `app_id` | QQ bot AppID; required | None |
| `app_secret` | QQ bot AppSecret; required; secret field with support for Core environment variable references | None |
| `mode` | Event transport: `webhook` or `websocket` | `webhook` |
| `sandbox` | Use the QQ sandbox API | `false` |
| `guild_messages` | Channel subscriptions: `mentions` for @messages; `all` for all messages, requiring QQ permission | `mentions` |
