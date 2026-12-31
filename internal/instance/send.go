package instance

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/outbound"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

const (
	// chatReplyWindow 群聊和单聊被动回复有效期。
	chatReplyWindow = time.Hour
	// channelReplyWindow 频道消息和私信被动回复有效期。
	channelReplyWindow = 5 * time.Minute
)

// replyWindow 按 QQ 会话类型选取被动回复有效期。
func replyWindow(scene string) time.Duration {
	if scene == protocol.SceneGroup || scene == protocol.SceneC2C {
		return chatReplyWindow
	}
	return channelReplyWindow
}

// SendChain 在首个平台请求前生成有序发送计划，逐项保留成功、拒绝或结果未知。
func (i *instance) SendChain(ctx context.Context, to string, chain message.Chain) (*message.SendResult, *errcode.Error) {
	// 1. 在调用 QQ 平台前解析目标、编译整链并建立实例操作。
	result := &message.SendResult{Session: to, Status: message.SendRejected}
	ctx, finish, err := i.operation(ctx)
	if err != nil {
		return result, errcode.FailedPrecondition.New(err.Error())
	}
	defer finish()
	scene, id, err := protocol.ParseTarget(i.id, to)
	if err != nil {
		return result, errcode.InvalidArgument.New(err.Error())
	}
	parts, safe := outbound.Plan(chain, to, scene == protocol.SceneChannel || scene == protocol.SceneDM)
	if safe != nil {
		return result, safe
	}

	// 准备阶段失败时仍返回已编译的完整计划；执行后由实际物理回执替换。
	result.PartResults = make([]message.PartResult, len(parts))
	for index, part := range parts {
		result.PartResults[index] = message.PartResult{PartIndex: uint32(index), SegmentIndexes: part.SegmentIndexes, Status: message.PartNotAttempted}
	}

	// 2. 串行读取被动回复上下文；后续发送未知也占用已分配的序号。
	i.sendMu.Lock()
	defer i.sendMu.Unlock()
	var latest protocol.ReplyContext
	if err := i.readSessionState(replyState, to, protocol.PreviousSessionKey(scene, id), &latest, &latest.Session); err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, errcode.Internal.New(err.Error())
	}
	reply := latest
	if parts[0].Reference != "" {
		reply = protocol.ReplyContext{}
		if err := i.readSessionState(messageState, parts[0].Reference, parts[0].Reference, &reply, &reply.Session); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return result, errcode.Internal.New(err.Error())
			}
			if scene == protocol.SceneGroup || scene == protocol.SceneC2C {
				return result, errcode.FailedPrecondition.New("QQ reply requires a known incoming message")
			}
		}
	}
	if reply.Session != "" && reply.Session != to {
		return result, errcode.InvalidArgument.New("QQ reply context belongs to another session")
	}
	updateLatest := reply.MessageID == latest.MessageID && reply.EventID == latest.EventID
	if time.Since(reply.At) > replyWindow(scene) {
		reply = protocol.ReplyContext{}
	}

	sender := outbound.Sender{Client: i.client, Core: i.core, Key: i.key, Directory: i.directory, InstanceID: i.id,
		SaveReply: func(reply protocol.ReplyContext) error {
			var err error
			if updateLatest {
				err = i.writeState(sidState+replyState, to, reply)
			}
			if err == nil && reply.MessageID != "" {
				err = i.writeState(sidState+messageState, reply.MessageID, reply)
			}
			return err
		},
		IndexMessage: i.indexMessage,
		BindKeyboard: func(messageID string) error { return i.writeState(sidState+keyboardState, messageID, to) },
	}
	return sender.Send(ctx, scene, id, parts, reply, result)
}
