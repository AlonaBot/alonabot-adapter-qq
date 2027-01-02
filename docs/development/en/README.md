# Develop the QQ adapter

[简体中文](../zh-CN/README.md)

## Verify changes

Run from the repository root using the Go version in `go.mod`, managed locally with asdf. Install a CLI matching the selected SDK before testing:

```fish
go mod download
env GOTOOLCHAIN=(go env GOVERSION) go -C (go list -m -f '{{.Dir}}' github.com/AlonaBot/AlonaBot) install ./cmd/alonabot
go build ./...
./scripts/check-deps.sh
go vet ./...
golangci-lint run
go test -race -count=1 ./...
alonabot check .
alonabot test .
```

Add the Go bin directory to PATH. The SDK version is pinned in `go.mod`; Dependabot checks daily and opens `build(deps): 升级 AlonaBot SDK` PRs to upgrade it. CI builds the matching CLI using the pinned version.

The root [`.pre-commit-config.yaml`](../../../.pre-commit-config.yaml) runs `gofmt -w` and Core's [comment check](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go) on staged Go files at commit time (`-fix` corrects blank lines around step comments and reports numbering and doc-comment wording problems), then `golangci-lint run`. After installing [pre-commit](https://pre-commit.com/) and golangci-lint, run `pre-commit install` once in the repository root. When a hook modifies files the commit stops; review the changes, stage them and commit again. CI runs the same checks.

## Directory layout

- `adapter.go` exposes `New() adapter.Adapter[*Instance]`. The matching AlonaBot CLI collects the manifest, configuration schemas, translations and assets at build time. Plain `go build` does not inject project resources.
- The [public `message/` package](../../../message/) provides an outbound-only native QQ Markdown segment.
- `internal/instance/` owns registration, configuration, lifecycle, Webhook and WebSocket reception, cursors, session state and send locking. It may use all four other internal packages.
- `internal/inbound/` converts messages, attachments and button interactions into Core events. Its only internal dependency is `protocol`.
- `internal/outbound/` plans messages, renders Markdown, prepares media, sends requests and builds receipts. It uses `client` and `protocol`.
- `internal/client/` handles authentication, requests, downloads and error redaction. Its only allowed internal dependency is `protocol`.
- `internal/protocol/` defines payloads and encodes and decodes file handles and session addresses. It has no other internal dependencies. Both `protocol` and `inbound` stay offline.
- `cmd/alonabot-adapter-qq/`: runs one QQ account with `adapter.NewBot(qq.New()).Run()`.
- `integration/adapter_test.go`: generates an isolated library-mode app and probe plugin at runtime, exercising real Core/SDK, the HTTP proxy and a local QQ simulator for both transports, four scenes and callback routing.

The integration test requires the matching `alonabot` CLI, uses temporary data directories and never contacts real QQ. Ignored `*_local_test.go` files hold temporary unit/failure checks. Commit only cross-component integration tests; report committed test lines and local results in the PR.

## Run standalone

Save `bot.json` in the working directory and fill in your QQ account credentials and an HTTP API token:

```json
{
  "instance": "qq-main",
  "config": {
    "app_id": "<QQ AppID>",
    "app_secret": "<QQ AppSecret>",
    "mode": "webhook"
  },
  "listen": "127.0.0.1:8090",
  "token": "<HTTP API token>"
}
```

Keep `bot.json` local because it contains credentials. Git ignores the file at the repository root.

From the repository root, run:

```fish
go run ./cmd/alonabot-adapter-qq
```

You can also build the executable with `go build -o bin/alonabot-adapter-qq ./cmd/alonabot-adapter-qq` and run it from the directory containing `bot.json`. It prints received events, writes state under `data/` and stops on Ctrl-C.

For Webhook, forward public HTTPS requests for `/webhook/qq-main` to the listener and use that path in the QQ developer console. To send a message, use the session ID from a received event:

```fish
curl -X POST http://127.0.0.1:8090/send \
    -H 'Authorization: Bearer <HTTP API token>' \
    -H 'Content-Type: application/json' \
    -d '{"to":"qq-main:private:<user ID>","text":"Hello"}'
```

When you supply the account in code with `adapter.NewBot(qq.New()).Instance(...)` and use Webhook with `Run()`, call `Listen(address, token)` to open the HTTP listener. With `Start(ctx)`, mount `bot.Handler(token)` on the host's HTTP server instead. A host running Core can register the same adapter with `embedded.New().Adapter(qq.New()).Instance(...).Start(ctx)` and mount `core.Handler()`.

## Live testing and cross-compilation

Configure a test account using [usage](../../guide/en/usage.md), then run:

```fish
alonabot run . --data-dir ./data
```

This command opens real platform connections using your local credentials. Ordinary automated tests and `alonabot test .` remain offline.

```fish
for target in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64
    set -l parts (string split / $target)
    env GOOS=$parts[1] GOARCH=$parts[2] CGO_ENABLED=0 go build ./...
end
```

Cross-compilation proves builds only; live QQ behavior requires later testing. Inspect resources, relative links, changed scripts and `git diff --check` as applicable. Follow the [coding standards](../../standards/en/README.md), [contribution workflow](../../../CONTRIBUTING.md) and [component developer documentation](https://alonabot.github.io/).
