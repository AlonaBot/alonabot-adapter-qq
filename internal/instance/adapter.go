// Package instance 管理 QQ 账号、接收链路、会话状态与发送操作。
//
// 一个 Adapter 持有账号索引，实例拥有令牌、连接及磁盘状态。
// 接收串行提交事件和游标；发送串行分配 QQ msg_seq 并保留各物理操作回执。
package instance

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/permission/request"
	"github.com/AlonaBot/AlonaBot/sdk/web"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/client"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/outbound"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
	qqmessage "github.com/AlonaBot/alonabot-adapter-qq/message"
)

const (
	// ModeWebSocket 网关长连接模式。
	ModeWebSocket = "websocket"
	// ModeWebhook HTTP 回调模式。
	ModeWebhook = "webhook"
	// GuildMessagesMentions 仅订阅频道 @ 消息。
	GuildMessagesMentions = "mentions"
	// GuildMessagesAll 订阅全部频道消息。
	GuildMessagesAll = "all"
)

// adapterID QQ 适配器标识。
const adapterID = protocol.AdapterID

// Adapter 管理由 SDK 启停的账号索引；配置只保留在所属实例。
type Adapter struct {
	metadata  component.Metadata
	mu        sync.RWMutex
	instances map[string]*instance
}

type configuration struct {
	AppID         string `json:"app_id"`
	AppSecret     string `json:"app_secret"`
	Mode          string `json:"mode"`
	Sandbox       bool   `json:"sandbox"`
	GuildMessages string `json:"guild_messages"`
}

// Instance 提供 QQ 账号的生命周期、消息发送和媒体读取。
type Instance = instance

// instance 的 opMu 保护操作计数和排空通道；receiveMu 串行化事件提交和状态写入。
type instance struct {
	owner     *Adapter
	id        string
	config    configuration
	client    *client.Client
	core      adapter.Core
	account   adapter.Account
	directory string
	key       ed25519.PrivateKey
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	opMu      sync.Mutex
	inflight  int           // 由 opMu 保护。
	drained   chan struct{} // 首次 Stop 创建，最后一个操作结束时关闭。
	receiveMu sync.Mutex
	sendMu    sync.Mutex
	cursor    cursor
}

// New 创建独立的 QQ Adapter。
func New(metadata component.Metadata) *Adapter {
	return &Adapter{metadata: metadata, instances: make(map[string]*instance)}
}

// Registry 登记 QQ 的标准消息格式、媒体来源和附着格式。
func (a *Adapter) Registry() *adapter.Registry[*Instance] {
	media := adapter.FormatPolicy{Sources: []message.MediaSourceName{
		message.SourceHTTPSURL, message.SourceMediaRef, message.SourceIncoming, message.SourceInlineBase64,
	}}
	return adapter.NewRegistry[*Instance](adapterID, a.metadata).
		Messages(qqmessage.MarkdownDef.Directions(false, true)).
		Support(message.StandardText.Key(), adapter.FormatPolicy{}).
		Support(message.StandardMention.Key(), adapter.FormatPolicy{}).
		Support(message.StandardMarkdown.Key(), adapter.FormatPolicy{}).
		Support(message.StandardQuote.Key(), adapter.FormatPolicy{}).
		Support(message.StandardButtons.Key(), adapter.FormatPolicy{
			ButtonLabelLimit: &message.TextLimit{Max: outbound.KeyboardMaxLabelCharacters, Unit: message.TextUnicodeCodePoints},
		}).
		Support(message.StandardImage.Key(), media).
		Support(message.StandardVideo.Key(), media).
		Support(message.StandardVoice.Key(), media).
		Support(message.StandardFile.Key(), media)
}

// RegisterHTTP 为当前 Session 登记由 QQ 签名认证的公开回调入口。
func (a *Adapter) RegisterHTTP(routes web.Registrar) {
	routes.HTTP(http.MethodPost, webhookPath).
		Permission(request.Anyone).
		Handle(http.HandlerFunc(a.webhook))
}

// Start 校验凭证、验证账号并建立所选接收链路。
func (a *Adapter) Start(ctx *adapter.Context) (*Instance, error) {
	// 1. 解析账号配置并经 QQ API 验证身份；配置诊断省略凭据。
	config := configuration{Mode: ModeWebhook, GuildMessages: GuildMessagesMentions}
	if err := json.Unmarshal(ctx.ConfigJSON, &config); err != nil {
		return nil, errors.New("invalid QQ instance configuration JSON")
	}
	if config.AppID == "" || config.AppSecret == "" {
		return nil, errors.New("app_id and app_secret are required")
	}
	if config.Mode != ModeWebSocket && config.Mode != ModeWebhook {
		return nil, errors.New("mode must be webhook or websocket")
	}
	if config.GuildMessages != GuildMessagesMentions && config.GuildMessages != GuildMessagesAll {
		return nil, errors.New("guild_messages must be mentions or all")
	}
	slog.Info(fmt.Sprintf("QQ %s instance is starting (mode=%v)", ctx.InstanceID, config.Mode), "instance_id", ctx.InstanceID, "mode", config.Mode, "guild_messages", config.GuildMessages)

	c := client.New(config.AppID, config.AppSecret, config.Sandbox)
	var account struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	if err := c.Call(ctx, http.MethodGet, "/users/@me", nil, &account); err != nil {
		return nil, startError(c, err)
	}
	if account.ID == "" {
		return nil, errors.New("QQ account response has no id")
	}

	// 2. 创建独立实例生命周期，恢复游标并建立 WebSocket 连接。
	lifetime, cancel := context.WithCancel(context.WithoutCancel(ctx))
	i := &instance{owner: a, id: ctx.InstanceID, config: config, client: c, core: ctx.Core, account: adapter.Account{ID: account.ID, DisplayName: account.Username}, ctx: lifetime, cancel: cancel, done: make(chan struct{}), key: signingKey(config.AppSecret)}
	i.directory = filepath.Join(component.DataDir(ctx), adapterID, fileKey(ctx.InstanceID), fileKey(config.AppID))
	if err := os.MkdirAll(i.directory, 0700); err != nil {
		cancel()
		return nil, fmt.Errorf("create QQ instance state: %w", err)
	}
	if config.Mode == ModeWebSocket && len(ctx.Cursor) > 0 {
		if err := json.Unmarshal(ctx.Cursor, &i.cursor); err != nil {
			cancel()
			return nil, fmt.Errorf("decode QQ cursor: %w", err)
		}
	}
	var connection *gateway
	if config.Mode == ModeWebSocket {
		var err error
		connection, err = i.connect(ctx, "", false)
		if err != nil {
			cancel()
			return nil, startError(c, err)
		}
	}

	// 3. 注册后才对公开路由可见，避免访问半初始化实例。
	a.mu.Lock()
	if _, exists := a.instances[i.id]; exists {
		a.mu.Unlock()
		cancel()
		if connection != nil {
			connection.close()
		}
		return nil, errors.New("QQ instance already exists")
	}
	a.instances[i.id] = i
	a.mu.Unlock()
	if connection != nil {
		go i.runGateway(connection)
	} else {
		close(i.done)
		slog.Info(fmt.Sprintf("QQ %s webhook instance is ready and waiting for signed callbacks", i.id), "instance_id", i.id, "path", webhookPath+i.id)
	}
	return i, nil
}

// startError 过滤凭据并区分启动失败的原因。QQ 明确拒绝时返回权限错误，其余情况由 Core 等待平台恢复后重试。
func startError(c *client.Client, err error) error {
	code := errcode.Unavailable
	if rejected, ok := client.Rejection(err); ok && rejected.Status != http.StatusTooManyRequests {
		code = errcode.PermissionDenied
	}
	return code.New(c.Safe(err).Error())
}

// Account 返回由 QQ API 验证的机器人身份。
func (i *instance) Account() adapter.Account { return i.account }

// Stop 先取消网络操作，再等待接收和已进入的请求结束。
func (i *instance) Stop(ctx context.Context) error {
	i.cancel()
	i.owner.mu.Lock()
	if i.owner.instances[i.id] == i {
		delete(i.owner.instances, i.id)
	}
	i.owner.mu.Unlock()
	select { // 等待接收协程退出，同时遵守宿主停止期限。
	case <-i.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	i.opMu.Lock()
	if i.drained == nil {
		i.drained = make(chan struct{})
		if i.inflight == 0 {
			close(i.drained)
		}
	}
	drained := i.drained
	i.opMu.Unlock()
	select {
	case <-drained:
		slog.Info(fmt.Sprintf("QQ %s instance stopped (mode=%v)", i.id, i.config.Mode), "instance_id", i.id, "mode", i.config.Mode)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (i *instance) operation(ctx context.Context) (context.Context, func(), error) {
	i.opMu.Lock()
	if err := i.ctx.Err(); err != nil {
		i.opMu.Unlock()
		return nil, nil, errcode.FailedPrecondition.New("QQ instance is stopped")
	}
	i.inflight++
	i.opMu.Unlock()
	linked, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(i.ctx, cancel)
	return linked, func() {
		stop()
		cancel()
		i.opMu.Lock()
		i.inflight--
		if i.inflight == 0 && i.drained != nil {
			close(i.drained)
		}
		i.opMu.Unlock()
	}, nil
}

func signingKey(secret string) ed25519.PrivateKey {
	seed := secret
	for len(seed) < ed25519.SeedSize {
		seed += seed
	}
	return ed25519.NewKeyFromSeed([]byte(seed[:ed25519.SeedSize]))
}

func fileKey(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func (i *instance) statePath(prefix, key string) string {
	return filepath.Join(i.directory, prefix+"-"+fileKey(key)+".json")
}

// writeState 原子替换实例状态，崩溃时保留上一份完整内容。
func (i *instance) writeState(prefix, key string, value any) (err error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(i.directory, ".state-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(file.Name())
		}
	}()
	if _, err = file.Write(encoded); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), i.statePath(prefix, key))
}

func (i *instance) readState(prefix, key string, out any) error {
	encoded, err := os.ReadFile(i.statePath(prefix, key))
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, out)
}
