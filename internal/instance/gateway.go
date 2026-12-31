package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/client"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
	"github.com/coder/websocket"
)

const (
	// 重连间隔避免断网时的忙循环。
	reconnectInterval   = time.Second
	gatewayRateLimited  = 40023001
	groupAndC2CIntent   = 1 << 25
	interactionIntent   = 1 << 26
	directMessageIntent = 1 << 12
	guildMentionIntent  = 1 << 30
	guildMessageIntent  = 1 << 9
)

var errGatewayReconnect = errors.New("QQ gateway requested reconnect")

type gateway struct {
	url          string
	conn         *websocket.Conn
	interval     time.Duration
	sequence     atomic.Int64 // 接收协程推进，心跳协程读取。
	hasSequence  atomic.Bool
	acknowledged atomic.Bool
}

func (g *gateway) close() { _ = g.conn.CloseNow() }

// connect 复用上次的网关地址。首次连接或旧地址失效时重新查询，查询受限时保留原地址。
func (i *instance) connect(ctx context.Context, url string, refresh bool) (*gateway, error) {
	// 1. 确定接入点并验证 Hello 提供的心跳周期。
	if url == "" || refresh {
		var address struct {
			URL string `json:"url"`
		}
		if err := i.client.Call(ctx, http.MethodGet, "/gateway", nil, &address); err != nil {
			rejected, ok := errors.AsType[*client.APIError](err)
			if url == "" || !ok || rejected.Status != http.StatusBadRequest || rejected.Code != gatewayRateLimited {
				return nil, err
			}
			slog.Warn(fmt.Sprintf("QQ %s gateway lookup was rate limited; reconnecting to the previous endpoint: %v", i.id, i.client.Safe(err)), "instance_id", i.id)
		} else {
			url = address.URL
		}
	}
	conn, response, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: i.client.HTTP})
	if err != nil {
		if response != nil {
			_ = response.Body.Close()
		}
		return nil, fmt.Errorf("connect QQ gateway: %w", err)
	}
	// 官方事件体可能含多附件，使用平台/宿主预算，移除库的默认 32 KiB 限制。
	conn.SetReadLimit(-1)
	g := &gateway{conn: conn, url: url}
	failed := true
	defer func() {
		if failed {
			g.close()
		}
	}()
	_, raw, err := conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	var hello protocol.Payload
	if err := json.Unmarshal(raw, &hello); err != nil {
		return nil, fmt.Errorf("decode QQ Hello: %w", err)
	}
	var timing struct {
		Milliseconds int64 `json:"heartbeat_interval"`
	}
	if err := json.Unmarshal(hello.Body, &timing); err != nil || hello.Op != opHello || timing.Milliseconds <= 0 {
		return nil, errors.New("invalid QQ gateway Hello")
	}
	g.interval = time.Duration(timing.Milliseconds) * time.Millisecond
	token, err := i.client.AccessToken(ctx)
	if err != nil {
		return nil, err
	}

	// 2. 已保存 Session 时恢复；失效时由接收循环清除 Session 后重新鉴权。
	i.receiveMu.Lock()
	previous := i.cursor
	i.receiveMu.Unlock()
	auth := map[string]any{"token": "QQBot " + token}
	opcode := opIdentify
	if previous.SessionID != "" && previous.Sequence != nil {
		opcode = opResume
		auth["session_id"], auth["seq"] = previous.SessionID, *previous.Sequence
		g.sequence.Store(*previous.Sequence)
		g.hasSequence.Store(true)
	} else {
		intents := groupAndC2CIntent | interactionIntent | directMessageIntent
		if i.config.GuildMessages == "all" {
			intents |= guildMessageIntent
		} else {
			intents |= guildMentionIntent
		}
		auth["intents"], auth["shard"] = intents, []int{0, 1}
	}
	if err := g.write(ctx, opcode, auth); err != nil {
		return nil, err
	}
	failed = false
	return g, nil
}

func (g *gateway) write(ctx context.Context, op int, body any) error {
	encoded, err := json.Marshal(struct {
		Op   int `json:"op"`
		Body any `json:"d"`
	}{op, body})
	if err != nil {
		return err
	}
	return g.conn.Write(ctx, websocket.MessageText, encoded)
}

func (g *gateway) heartbeat(ctx context.Context) error {
	var sequence any
	if g.hasSequence.Load() {
		sequence = g.sequence.Load()
	}
	return g.write(ctx, opHeartbeat, sequence)
}

// runGateway 接收平台事件并恢复可重连故障，致命故障上报 Core 后停止实例。
func (i *instance) runGateway(g *gateway) {
	defer close(i.done) // Stop 等待此通道，确保再无事件交付。
	for {
		err := i.receiveGateway(g)
		g.close()
		if i.ctx.Err() != nil {
			return
		}
		status := websocket.CloseStatus(err)
		if status == 4014 && i.config.GuildMessages == "all" {
			i.fail(fmt.Errorf("QQ rejected the subscription, check channel permissions or set guild_messages to mentions: %w", err))
			return
		}
		if status == 4001 || status == 4002 || status == 4004 || (status >= 4010 && status <= 4014) || status == 4914 || status == 4915 {
			i.fail(fmt.Errorf("QQ gateway rejected authentication or intents: %w", err))
			return
		}
		if status == 4006 || status == 4007 || (status >= 4900 && status <= 4913) {
			i.receiveMu.Lock()
			i.cursor = cursor{}
			cursorErr := i.core.SaveCursor(i.ctx, []byte(`{}`))
			i.receiveMu.Unlock()
			if cursorErr != nil {
				i.fail(cursorErr)
				return
			}
		}
		if errors.Is(err, errGatewayReconnect) {
			slog.Debug(fmt.Sprintf("QQ %s gateway requested reconnect for account %s", i.id, i.account.ID), "instance_id", i.id, "account_id", i.account.ID)
		} else {
			slog.Warn(fmt.Sprintf("QQ %s gateway disconnected; reconnecting: %v", i.id, i.client.Safe(err)), "instance_id", i.id, "error", i.client.Safe(err))
		}
		i.reportConnection(err)
		previous := g.url
		refresh := errors.Is(err, errGatewayReconnect)
		for {
			timer := time.NewTimer(reconnectInterval)
			select { // 连接恢复属于平台协议，停止实例时立即打断等待。
			case <-i.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			var connectErr error
			g, connectErr = i.connect(i.ctx, previous, refresh)
			if connectErr == nil {
				break
			}
			refresh = true
			// 401 表示缓存的令牌已失效，下次连接会重新获取；429 等待后重试。
			var rejected *client.APIError
			if errors.As(connectErr, &rejected) && rejected.Status >= 400 && rejected.Status < 500 && rejected.Status != http.StatusUnauthorized && rejected.Status != http.StatusTooManyRequests {
				i.fail(connectErr)
				return
			}
			slog.Warn(fmt.Sprintf("QQ %s gateway reconnect failed: %v", i.id, i.client.Safe(connectErr)), "instance_id", i.id, "error", i.client.Safe(connectErr))
			i.reportConnection(connectErr)
		}
	}
}

// receiveGateway 处理当前连接的心跳与事件，仅在平台确认鉴权或恢复后记录成功。
func (i *instance) receiveGateway(g *gateway) error {
	ctx, cancel := context.WithCancel(i.ctx)
	defer cancel()
	heartbeatDone := make(chan struct{})
	g.acknowledged.Store(true)
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(g.interval)
		defer ticker.Stop()
		for {
			select { // 心跳独立于 Core 事件接纳，避免插件处理影响连接保活。
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !g.acknowledged.Swap(false) {
					g.close()
					return
				}
				if err := g.heartbeat(ctx); err != nil {
					g.close()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-heartbeatDone }()
	for {
		_, raw, err := g.conn.Read(ctx)
		if err != nil {
			return err
		}
		var p protocol.Payload
		if err := json.Unmarshal(raw, &p); err != nil {
			return fmt.Errorf("decode QQ gateway event: %w", err)
		}
		switch p.Op {
		case opHeartbeatACK:
			g.acknowledged.Store(true)
		case opHeartbeat:
			if err := g.heartbeat(ctx); err != nil {
				return err
			}
		case opReconnect:
			return errGatewayReconnect
		case opInvalidSession:
			var resumable bool
			if err := json.Unmarshal(p.Body, &resumable); err != nil {
				return err
			}
			if !resumable {
				i.receiveMu.Lock()
				i.cursor = cursor{}
				i.receiveMu.Unlock()
				if err := i.core.SaveCursor(ctx, []byte(`{}`)); err != nil {
					return err
				}
			}
			// QQ 在 OP 9 后才发送 4014 等关闭码。最多等一个重连间隔，保留无关闭帧时的重连路径。
			closeCtx, stop := context.WithTimeout(ctx, reconnectInterval)
			_, _, closeErr := g.conn.Read(closeCtx)
			stop()
			if closeErr != nil && !errors.Is(closeErr, context.DeadlineExceeded) {
				return fmt.Errorf("QQ gateway session is invalid: %w", closeErr)
			}
			return errors.New("QQ gateway session is invalid")
		case opDispatch:
			switch p.Event {
			case "READY":
				var ready struct {
					SessionID string `json:"session_id"`
				}
				if err := json.Unmarshal(p.Body, &ready); err != nil || ready.SessionID == "" {
					return errors.New("invalid QQ READY event")
				}
				i.receiveMu.Lock()
				i.cursor = cursor{SessionID: ready.SessionID}
				err = i.saveSequence(ctx, p.Sequence)
				i.receiveMu.Unlock()
				if err == nil {
					slog.Info(fmt.Sprintf("QQ %s gateway authenticated and connected (account_id=%v)", i.id, i.account.ID), "instance_id", i.id, "account_id", i.account.ID)
					i.reportConnection(nil)
				}
			case "RESUMED":
				i.receiveMu.Lock()
				err = i.saveSequence(ctx, p.Sequence)
				i.receiveMu.Unlock()
				if err == nil {
					slog.Debug(fmt.Sprintf("QQ %s gateway session resumed (account_id=%v)", i.id, i.account.ID), "instance_id", i.id, "account_id", i.account.ID)
					i.reportConnection(nil)
				}
			default:
				err = i.dispatch(ctx, p, raw)
			}
			if err != nil {
				i.fail(err)
				return err
			}
			if p.Sequence != nil {
				g.sequence.Store(*p.Sequence)
				g.hasSequence.Store(true)
			}
		}
	}
}

// reportConnection 向 Core 报告网关中断的原因，nil 表示会话已恢复。
func (i *instance) reportConnection(cause error) {
	var safe *errcode.Error
	if cause != nil {
		safe = errcode.Unavailable.New(i.client.Safe(cause).Error())
	}
	if err := i.core.ReportConnection(i.ctx, safe); err != nil && i.ctx.Err() == nil {
		slog.Warn(fmt.Sprintf("QQ %s gateway connection state report failed: %v", i.id, i.client.Safe(err)), "instance_id", i.id, "error", i.client.Safe(err))
	}
}

// fail 记录脱敏后的致命故障，上报实例失败供管理端展示，再停止连接。
func (i *instance) fail(err error) {
	safe := i.client.Safe(err)
	slog.Error(fmt.Sprintf("QQ %s instance failed (mode=%v): %v", i.id, i.config.Mode, safe), "instance_id", i.id, "mode", i.config.Mode, "error", safe)
	if reportErr := i.core.ReportFailure(i.ctx, errcode.Unavailable.New(safe.Error())); reportErr != nil {
		slog.Error(fmt.Sprintf("QQ %s instance failure report failed: %v", i.id, reportErr), "instance_id", i.id, "error", reportErr)
	}
	i.cancel()
}
