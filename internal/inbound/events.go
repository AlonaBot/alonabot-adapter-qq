// Package inbound 将 QQ 原始载荷转换为 Core 事件和回复上下文。
package inbound

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

// Convert 将 QQ 消息或按钮事件转换为 Core 入站事件和被动回复上下文；忽略不支持的事件。
func Convert(p protocol.Payload, raw []byte, instanceID, accountID, appID string, key ed25519.PrivateKey) (*message.Event, *protocol.ReplyContext, error) {
	// 1. 识别 QQ 事件类型和目标会话，非消息及按钮事件无需交付。
	event := &message.Event{Source: message.SourceAdapter, AdapterID: protocol.AdapterID, AdapterInstanceID: instanceID, AccountID: accountID, SourceEventID: p.ID, PlatformPayload: raw}
	if p.Event == "INTERACTION_CREATE" {
		return convertInteraction(p, event, appID)
	}
	var scene string
	switch p.Event {
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		scene = protocol.SceneGroup
	case "C2C_MESSAGE_CREATE":
		scene = protocol.SceneC2C
	case "AT_MESSAGE_CREATE", "MESSAGE_CREATE":
		scene = protocol.SceneChannel
	case "DIRECT_MESSAGE_CREATE":
		scene = protocol.SceneDM
	default:
		return nil, nil, nil
	}

	// 2. 解析消息并确定目标和发送者，缺失平台身份时返回错误。
	var incoming protocol.IncomingMessage
	if err := json.Unmarshal(p.Body, &incoming); err != nil {
		return nil, nil, fmt.Errorf("decode QQ %s: %w", p.Event, err)
	}
	id, user := incoming.ChannelID, incoming.Author.ID
	switch scene {
	case protocol.SceneGroup:
		id, user = incoming.GroupOpenID, incoming.Author.MemberOpenID
	case protocol.SceneC2C:
		id, user = incoming.Author.UserOpenID, incoming.Author.UserOpenID
	case protocol.SceneDM:
		id = incoming.GuildID
	}
	if id == "" || user == "" || incoming.ID == "" || incoming.Timestamp.IsZero() {
		return nil, nil, fmt.Errorf("QQ %s has no target, author, message id or timestamp", p.Event)
	}
	if scene == protocol.SceneC2C && strings.HasPrefix(id, protocol.DMPrefix) {
		return nil, nil, errors.New("QQ C2C target uses the reserved channel DM prefix")
	}
	event.Type = "message.created"
	event.Session, event.ChatType = protocol.TargetSession(instanceID, scene, id)
	if event.SourceEventID == "" {
		// 去重键跨升级保持一致，避免重放旧消息时再次执行插件。
		event.SourceEventID = p.Event + ":" + protocol.PreviousSessionKey(scene, id) + ":" + incoming.ID
	}
	event.OccurredAt = incoming.Timestamp
	event.Actor = &message.Actor{ExternalUserID: user, AdapterInstanceID: instanceID, DisplayName: incoming.Author.Username}
	text := incoming.Content
	toMe := scene == protocol.SceneC2C || scene == protocol.SceneDM || p.Event == "GROUP_AT_MESSAGE_CREATE" || p.Event == "AT_MESSAGE_CREATE"
	for _, mention := range incoming.Mentions {
		if mention.ID == accountID {
			toMe = true
		}
	}
	// QQ 的 @事件可能仍含机器人前缀，只移除这个确定指向本机器人的前缀。
	if toMe {
		for _, prefix := range []string{"<@!" + accountID + ">", "<@" + accountID + ">"} {
			if strings.HasPrefix(text, prefix) {
				text = strings.TrimPrefix(text, prefix)
				text = strings.TrimLeft(text, " ")
				break
			}
		}
	}

	// 3. 将正文、引用与附件转换为消息链，生成相同会话的回复上下文。
	chain := parseMentions(text)
	if incoming.Reference != nil && incoming.Reference.ID != "" {
		chain = append(chain, message.Quote(message.Ref(event.Session, incoming.Reference.ID)))
	}
	for _, file := range incoming.Attachments {
		source, err := incomingSource(key, file)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case strings.HasPrefix(file.MIME, "image/"):
			chain = append(chain, message.Image(source))
		case strings.HasPrefix(file.MIME, "video/"):
			chain = append(chain, message.Video(source))
		case file.MIME == "voice" || strings.HasPrefix(file.MIME, "audio/"):
			chain = append(chain, message.Voice(source))
		default:
			chain = append(chain, message.File(source, file.Filename))
		}
	}
	event.Message = &message.PlatformMessage{PlatformMessageID: incoming.ID, Chain: chain}
	event.Payload = &message.CreatedPayload{PlatformMessageID: incoming.ID, Chain: chain, ToMe: toMe}
	return event, &protocol.ReplyContext{Session: event.Session, MessageID: incoming.ID, At: incoming.Timestamp}, nil
}

func convertInteraction(p protocol.Payload, event *message.Event, appID string) (*message.Event, *protocol.ReplyContext, error) {
	instanceID := event.AdapterInstanceID
	var click protocol.Interaction
	if err := json.Unmarshal(p.Body, &click); err != nil {
		return nil, nil, fmt.Errorf("decode QQ interaction: %w", err)
	}
	if click.Type != 11 {
		return nil, nil, nil
	}
	if click.ApplicationID != "" && click.ApplicationID != appID {
		return nil, nil, errors.New("QQ interaction application does not match instance")
	}
	scene, id, user := click.Scene, click.UserOpenID, click.UserOpenID
	if scene == "" {
		switch click.ChatType {
		case 0:
			scene = "guild"
		case 1:
			scene = protocol.SceneGroup
		case 2:
			scene = protocol.SceneC2C
		}
	}
	switch scene {
	case protocol.SceneGroup:
		id, user = click.GroupOpenID, click.GroupMemberOpenID
	case protocol.SceneC2C:
		if strings.HasPrefix(id, protocol.DMPrefix) {
			return nil, nil, errors.New("QQ C2C target uses the reserved channel DM prefix")
		}
	case "guild":
		scene = protocol.SceneChannel
		id, user = click.ChannelID, click.Body.Resolved.UserID
	default:
		return nil, nil, errors.New("QQ button interaction has an unknown scene")
	}
	if id == "" || user == "" || click.ID == "" || click.Body.Resolved.ButtonData == "" {
		return nil, nil, errors.New("QQ button interaction has no target, actor, id or token")
	}
	event.Type = "button.clicked"
	event.Session, event.ChatType = protocol.TargetSession(instanceID, scene, id)
	event.Actor = &message.Actor{ExternalUserID: user, AdapterInstanceID: instanceID}
	event.OccurredAt = click.Timestamp
	event.Payload = &message.ButtonClickedPayload{Value: click.Body.Resolved.ButtonData, CallbackID: click.ID, OriginPlatformMessageID: click.Body.Resolved.MessageID}
	eventID := p.ID
	if eventID == "" {
		eventID = "INTERACTION_CREATE:" + click.ID
	}
	event.SourceEventID = eventID
	var bindingID string
	if click.Scene == "guild" {
		bindingID = click.Body.Resolved.MessageID
	}
	return event, &protocol.ReplyContext{BindingID: bindingID, Session: event.Session, EventID: eventID, At: click.Timestamp}, nil
}

func parseMentions(text string) message.Chain {
	var chain message.Chain
	for text != "" {
		start := strings.Index(text, "<@")
		if start < 0 {
			chain = append(chain, message.Text(text))
			break
		}
		end := strings.IndexByte(text[start:], '>')
		if end < 0 {
			chain = append(chain, message.Text(text))
			break
		}
		if start > 0 {
			chain = append(chain, message.Text(text[:start]))
		}
		id := strings.TrimPrefix(text[start+2:start+end], "!")
		if id == "" {
			chain = append(chain, message.Text(text[start:start+end+1]))
		} else {
			chain = append(chain, message.Mention(id))
		}
		text = text[start+end+1:]
	}
	return chain
}

// incomingSource 为附件签发可由 Core 交回并验证的读取句柄。
func incomingSource(key ed25519.PrivateKey, file protocol.Attachment) (message.MediaSource, error) {
	address, err := url.Parse(file.URL)
	if err != nil || address.Scheme != "https" || address.Host == "" || address.User != nil {
		return message.MediaSource{}, errors.New("QQ attachment URL must be HTTPS without user credentials")
	}
	encoded, err := json.Marshal(file)
	if err != nil {
		return message.MediaSource{}, err
	}
	// fileID 自带签名，Core 再交回时可验证来源且无需常驻 URL 缓存。
	signature := ed25519.Sign(key, encoded)
	fileID := base64.RawURLEncoding.EncodeToString(append(signature, encoded...))
	mime := file.MIME
	if mime == "voice" {
		mime = "audio/silk"
	}
	return message.MediaSource{Incoming: &message.IncomingMedia{Token: fileID, Size: file.Size, MIME: mime, Readability: message.Readable}}, nil
}
