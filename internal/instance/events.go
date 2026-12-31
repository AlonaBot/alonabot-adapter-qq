package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/inbound"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

const (
	// opDispatch 事件分发。
	opDispatch = 0
	// opHeartbeat 心跳请求。
	opHeartbeat = 1
	// opIdentify 首次鉴权。
	opIdentify = 2
	// opResume 会话恢复。
	opResume = 6
	// opReconnect 重连请求。
	opReconnect = 7
	// opInvalidSession 会话失效。
	opInvalidSession = 9
	// opHello 网关握手。
	opHello = 10
	// opHeartbeatACK 心跳确认。
	opHeartbeatACK = 11
	// opCallbackACK 回调确认。
	opCallbackACK = 12
	// opValidation 回调地址验证。
	opValidation = 13
)

type cursor struct {
	SessionID string `json:"session_id,omitempty"`
	Sequence  *int64 `json:"sequence,omitempty"`
}

// dispatch 串行准入事件；磁盘 ID 日志避免重放时重复执行插件副作用。
// 日志在 Core 接纳后落盘，进程在两个提交点之间崩溃时保持至少一次交付语义。
func (i *instance) dispatch(ctx context.Context, p protocol.Payload, raw []byte) error {
	// 1. 串行转换事件，恢复频道私信的按钮绑定。
	i.receiveMu.Lock()
	defer i.receiveMu.Unlock()
	if err := i.ctx.Err(); err != nil {
		return err
	}
	if p.Sequence != nil && i.config.Mode == ModeWebSocket && i.cursor.Sequence != nil && *p.Sequence <= *i.cursor.Sequence {
		return nil
	}
	event, reply, err := inbound.Convert(p, raw, i.id, i.account.ID, i.config.AppID, i.key, i.lookupMessage)
	if err != nil {
		// 重推同一事件不会得到不同结果，记录后跳过，避免阻塞后续消息。
		slog.Error(fmt.Sprintf("QQ %s skipped an event that could not be converted (event %q, id %q): %v", i.id, p.Event, p.ID, i.client.Safe(err)), "instance_id", i.id, "event", p.Event, "event_id", p.ID, "error", i.client.Safe(err))
		return i.saveSequence(ctx, p.Sequence)
	}
	if reply == nil {
		return i.saveSequence(ctx, p.Sequence)
	}
	// 频道私信复用 guild 互动载荷，原消息绑定恢复实际会话。
	if reply.BindingID != "" {
		var sentSession string
		i.sendMu.Lock() // 平台可能在发送回执返回后立即推送点击，等待绑定落盘。
		bindingErr := i.readSessionState(keyboardState, reply.BindingID, reply.BindingID, &sentSession, &sentSession)
		i.sendMu.Unlock()
		if err := bindingErr; err == nil {
			sentScene, sentID, err := protocol.ParseTarget(i.id, sentSession)
			if err != nil {
				return err
			}
			if sentScene == protocol.SceneDM {
				event.Session, event.ChatType = protocol.TargetSession(i.id, sentScene, sentID)
				reply.Session = event.Session
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	// 2. 应答与交付共用事件去重记录，重推只推进游标。
	key := reply.EventID
	if event != nil {
		key = event.SourceEventID
	}
	if _, err := os.Stat(i.statePath(eventState, key)); err == nil {
		return i.saveSequence(ctx, p.Sequence)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	next := i.cursor
	if p.Sequence != nil {
		next.Sequence = p.Sequence
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}

	// 3. 保存会话状态后应答互动，快捷菜单只提交游标。
	if event != nil {
		// Core 在 Emit 返回前即可调度自动回复，先保存回复凭据和引用索引。
		i.sendMu.Lock()
		err = i.writeState(sidState+replyState, event.Session, reply)
		if err == nil && reply.MessageID != "" {
			err = i.writeState(sidState+messageState, reply.MessageID, reply)
		}
		if err == nil {
			err = i.indexMessage(event.Session, reply.MessageIndex, reply.MessageID)
		}
		i.sendMu.Unlock()
		if err != nil {
			return err
		}
	}
	if reply.CallbackID != "" {
		if err := i.client.Call(ctx, http.MethodPut, "/interactions/"+url.PathEscape(reply.CallbackID), map[string]int{"code": 0}, nil); err != nil {
			slog.Warn(fmt.Sprintf("QQ %s interaction acknowledgement failed (event %q, id %q): %v", i.id, p.Event, p.ID, i.client.Safe(err)), "instance_id", i.id, "error", i.client.Safe(err))
		}
	}
	if event != nil {
		if _, err := i.core.Emit(ctx, event, adapter.Cursor(encoded)); err != nil {
			return err
		}
	} else if err := i.core.SaveCursor(ctx, encoded); err != nil {
		return err
	}
	i.cursor = next
	return i.writeState(eventState, key, struct{}{})
}

func (i *instance) saveSequence(ctx context.Context, sequence *int64) error {
	if sequence == nil {
		return nil
	}
	next := i.cursor
	next.Sequence = sequence
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := i.core.SaveCursor(ctx, encoded); err != nil {
		return err
	}
	i.cursor = next
	return nil
}
