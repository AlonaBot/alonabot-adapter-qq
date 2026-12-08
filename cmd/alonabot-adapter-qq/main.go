// Package main 从工作目录读取 bot.json，独立运行 QQ 官方机器人适配器。
package main

import (
	"log/slog"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	qq "github.com/AlonaBot/alonabot-adapter-qq"
)

func main() {
	if err := adapter.NewBot(qq.New()).Run(); err != nil {
		slog.Error("QQ adapter stopped", "error", err)
		os.Exit(1)
	}
}
