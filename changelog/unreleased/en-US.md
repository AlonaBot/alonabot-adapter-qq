# Unreleased

## Fixed

- Group mentions now trigger commands and model replies. Webhook sequence numbers no longer interfere with gateway session recovery when switching back to WebSocket.
- When QQ rejects the subscription to all channel messages, the adapter reports close code `4014`, explains the required permission, and stops retrying.
