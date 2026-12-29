# 0.2.0

## Added

- The adapter can run without Core: `go run ./cmd/alonabot-adapter-qq` reads `bot.json` from the working directory, starts one account, prints received events to standard output, and can send messages over HTTP. Go programs can also embed it with `embedded.New().Adapter(qq.New())`. Call `Listen` when a Webhook account is configured in code. See [Run standalone](https://github.com/AlonaBot/alonabot-adapter-qq/blob/v0.2.0/docs/development.md#run-standalone). ([#10](https://github.com/AlonaBot/alonabot-adapter-qq/pull/10))
- When built with Core 0.6.0, adapter logs are attributed to the matching call and can be viewed per call in management clients. ([#11](https://github.com/AlonaBot/alonabot-adapter-qq/pull/11), [Core #431](https://github.com/AlonaBot/AlonaBot/pull/431))

## Changed

- **Requires Core v0.6.0**: this version uses component protocol 2.0 and must be upgraded together with Core. ([#9](https://github.com/AlonaBot/alonabot-adapter-qq/pull/9))
- Sessions use `instance:type:chatID`, such as `main:private:<user_openid>` and `main:private:dm:<dm_guild_id>`. Update saved plugin targets and message references using the original instance. The adapter migrates stored reply contexts and channel DM button bindings on first read and keeps reply sequences and event deduplication. ([#9](https://github.com/AlonaBot/alonabot-adapter-qq/pull/9))
- Use `message.Text` for plain text and `message.Markdown` for Markdown. Pass `send.Options{ReplyConfig: true}` to apply Core's reply settings when sending a chain; QQ passive delivery continues to use the platform's reply context. ([#9](https://github.com/AlonaBot/alonabot-adapter-qq/pull/9))
