package instance

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/inbound"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

const (
	opDispatch       = 0
	opHeartbeat      = 1
	opIdentify       = 2
	opResume         = 6
	opReconnect      = 7
	opInvalidSession = 9
	opHello          = 10
	opHeartbeatACK   = 11
	opCallbackACK    = 12
	opValidation     = 13
)

type cursor struct {
	SessionID string `json:"session_id,omitempty"`
	Sequence  *int64 `json:"sequence,omitempty"`
}

// dispatch 串行准入事件；磁盘 ID 日志避免重放时重复执行插件副作用。
// 日志在 Core 接纳后落盘，进程在两个提交点之间崩溃时保持至少一次交付语义。
func (i *instance) dispatch(ctx context.Context, p protocol.Payload, raw []byte) error {
	i.receiveMu.Lock()
	defer i.receiveMu.Unlock()
	if err := i.ctx.Err(); err != nil {
		return err
	}
	if p.Sequence != nil && i.config.Mode == "websocket" && i.cursor.Sequence != nil && *p.Sequence <= *i.cursor.Sequence {
		return nil
	}
	event, reply, err := inbound.Convert(p, raw, i.id, i.account.ID, i.config.AppID, i.key)
	if err != nil {
		return err
	}
	if event == nil {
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

	key := event.SourceEventID
	if _, err := os.Stat(i.statePath("event", key)); err == nil {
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
	if event != nil {
		// 先保存回复上下文，Core 在 Deliver 返回前即可调度自动回复。
		if reply != nil {
			i.sendMu.Lock()
			err = i.writeState(sidState+replyState, event.Session, reply)
			if err == nil && reply.MessageID != "" {
				err = i.writeState(sidState+messageState, reply.MessageID, reply)
			}
			i.sendMu.Unlock()
			if err != nil {
				return err
			}
		}
		if event.Type == "button.clicked" {
			callback := event.Payload.(*message.ButtonClickedPayload)
			if err := i.client.Call(ctx, http.MethodPut, "/interactions/"+url.PathEscape(callback.CallbackID), map[string]int{"code": 0}, nil); err != nil {
				slog.Warn("QQ button callback acknowledgement failed", "instance_id", i.id, "error", i.client.Safe(err))
			}
		}
		if _, err := i.core.Emit(ctx, event, adapter.Cursor(encoded)); err != nil {
			return err
		}
	} else if err := i.core.SaveCursor(ctx, encoded); err != nil {
		return err
	}
	i.cursor = next
	return i.writeState("event", key, struct{}{})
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
