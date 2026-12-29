# 0.3.1 - 2026-12-29

## Fixed

- After an unexpected disconnect, the adapter tries the last gateway address first. It can also reuse that address when a gateway lookup returns rate-limit code `40023001`. Logs identify the instance and distinguish gateway reconnect requests from unexpected disconnects. ([#42](https://github.com/AlonaBot/alonabot-adapter-qq/pull/42))
