// Package qq 提供 QQ 官方机器人适配器的公开构造入口。
//
// New 创建独立 Adapter；每个账号的接入模式、凭证和事件状态由实例持有。
package qq

import (
	"embed"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/instance"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

//go:embed plugin.yaml adapter_config_schema.json assets
var projectFiles embed.FS

// AdapterID 标识 QQ 官方机器人平台。
const AdapterID = protocol.AdapterID

// componentAdapter 保持 CLI 查找注入资源时使用的工程入口包。
type componentAdapter struct{ *instance.Adapter }

// Instance 提供一个 QQ 账号的生命周期和标准消息能力。
type Instance = instance.Instance

// New 创建同时提供 WebSocket 与 Webhook 接入的适配器。
func New() adapter.Adapter[*Instance] {
	return &componentAdapter{instance.New(component.FromFS(projectFiles))}
}
