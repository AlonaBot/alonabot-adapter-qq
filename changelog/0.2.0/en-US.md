# 0.2.0

## Changed

- Requires Core v0.6.0 and protocol major version 2. Upgrade this adapter together with Core.
- Adopt AlonaBot SDK 0.6. Sessions use `instance:type:chatID`, such as `main:private:<user_openid>` and `main:private:dm:<dm_guild_id>`. Update saved plugin targets and message references using the original instance. The Adapter migrates stored reply contexts and channel DM button bindings on first read and preserves reply sequences and event deduplication.
- Use `message.Text` for plain text and `message.Markdown` for Markdown. Pass `send.Options{ReplyConfig: true}` to apply Core's reply settings when sending a chain. QQ passive delivery continues to use the platform's reply context.
