# 开发 QQ 适配器

[English](../en/README.md)

## 验证改动

在仓库根目录执行。使用 `go.mod` 声明的 Go 版本，本地运行时由 asdf 管理。安装匹配当前 SDK 的 CLI，再运行测试：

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

将 Go bin 目录加入 PATH。SDK 版本固定在 `go.mod`，由 Dependabot 每天检查并开 `build(deps): 升级 AlonaBot SDK` PR 升级；CI 使用固定版本构建匹配的 CLI。

仓库根的 [`.pre-commit-config.yaml`](../../../.pre-commit-config.yaml) 在提交时对暂存的 Go 文件运行 `gofmt -w` 与 Core 的[注释检查](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go)（`-fix` 自动补正 step 注释的空行，并报告编号与文档注释写法的问题），再运行 `golangci-lint run`。安装 [pre-commit](https://pre-commit.com/) 与 golangci-lint 后在仓库根执行一次 `pre-commit install`；钩子修改了文件时提交会中止，检查改动后重新暂存并提交。CI 运行同样的检查。

## 目录结构

- `adapter.go`：公开 `New() adapter.Adapter[*Instance]`，为普通 Go 构建与嵌入宿主提供内嵌的 `plugin.yaml`、`adapter_config_schema.json` 和 `assets/`。CLI 注入的资源优先。
- [公开包 `message/`](../../../message/) 提供仅供出站的 QQ 原生 Markdown 片段。
- `internal/instance/` 管理账号注册、配置、启停、Webhook 与 WebSocket、游标、会话状态和发送锁，可调用其余四个内部包。
- `internal/inbound/` 将 QQ 消息、附件和按钮互动转换为 Core 事件，内部只依赖 `protocol`。
- `internal/outbound/` 规划消息、渲染 Markdown、准备媒体、执行发送和生成回执，内部依赖 `client` 和 `protocol`。
- `internal/client/` 负责鉴权、请求、下载和错误脱敏，内部只可依赖 `protocol`。
- `internal/protocol/` 定义平台载荷、文件句柄和会话地址编解码，无其他内部依赖。它与 `inbound` 均不发网络请求。
- `cmd/alonabot-adapter-qq/`：通过 `adapter.NewBot(qq.New()).Run()` 独立运行一个 QQ 账号。
- `integration/adapter_test.go`：运行时生成隔离的库模式应用与探测插件，通过真实 Core/SDK、HTTP 代理和本地 QQ 模拟端验证两种接入、四类会话及按钮闭环。

集成测试需要匹配 SDK 的 `alonabot` CLI，并使用临时数据目录，不访问真实 QQ。`*_local_test.go` 保留临时单元和故障验证，已被忽略；提交只保留跨组件集成测试。PR 写明提交的测试新增行数和本地测试结果。

## 独立运行

在工作目录保存 `bot.json`，填入 QQ 账号凭据和 HTTP 接口的访问令牌：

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

`bot.json` 包含凭据，仅在本地保存。Git 会忽略仓库根目录下的这份文件。

在仓库根目录执行：

```fish
go run ./cmd/alonabot-adapter-qq
```

也可以用 `go build -o bin/alonabot-adapter-qq ./cmd/alonabot-adapter-qq` 构建可执行文件，再从存放 `bot.json` 的目录启动。程序打印收到的事件，将状态写入 `data/`，按 Ctrl-C 停止。

使用 Webhook 时，将公网 HTTPS 的 `/webhook/qq-main` 转发给监听端口，并在 QQ 开放平台填写该回调路径。发送消息时，目标使用收到的事件中的会话 ID：

```fish
curl -X POST http://127.0.0.1:8090/send \
    -H 'Authorization: Bearer <HTTP API token>' \
    -H 'Content-Type: application/json' \
    -d '{"to":"qq-main:private:<用户 ID>","text":"你好"}'
```

通过 `adapter.NewBot(qq.New()).Instance(...)` 在代码里配置账号，并用 `Run()` 接收 Webhook 时，必须调用 `Listen(address, token)` 开启 HTTP 监听。使用 `Start(ctx)` 时，由宿主的 HTTP 服务挂载 `bot.Handler(token)`。宿主也可以用 `embedded.New().Adapter(qq.New()).Instance(...).Start(ctx)` 将同一适配器交给 Core，再挂载 `core.Handler()`。

## 联调和交叉构建

按[使用指南](../../guide/zh-CN/usage.md)配置测试账号，再运行：

```fish
alonabot run . --data-dir ./data
```

此命令开始真实平台连接，需使用自己的本机凭据。普通自动化测试与 `alonabot test .` 保持离线。

```fish
for target in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64
    set -l parts (string split / $target)
    env GOOS=$parts[1] GOARCH=$parts[2] CGO_ENABLED=0 go build ./...
end
```

交叉编译只验证构建；平台行为留待真实账号联调。资源检查、相对链接、修改脚本及 `git diff --check` 随改动核对。遵循[编码规范](../../standards/zh-CN/README.md)、[贡献流程](../../../CONTRIBUTING.zh-CN.md)与[组件开发文档](https://alonabot.github.io/)。
