# 0.2.2

## Fixed

- Use QQ's current text interaction protocol for mentions, fixing replies that displayed raw `<@OpenID>` text. Plain text, text entities, and messages with buttons preserve the correct mention markup.

## Added

- Log instance startup, successful WebSocket authentication, session resumption, Webhook readiness and callback verification, shutdown, and fatal failures. Failure logs retain the redacted cause and continue reporting failures to Core, so the existing WebUI account page can display the failed state and reason.
