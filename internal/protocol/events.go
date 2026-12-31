// Package protocol 定义 QQ 事件载荷、文件句柄与会话地址的编解码规则。
package protocol

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// AdapterID 标识 QQ 官方机器人平台。
const AdapterID = "qq"

// MediaChunkBytes SDK 单次媒体读取上限。
const MediaChunkBytes = 1 << 20

const (
	// EventReady 网关鉴权成功。
	EventReady = "READY"
	// EventResumed 网关会话恢复成功。
	EventResumed = "RESUMED"
	// EventInteraction 交互事件。
	EventInteraction = "INTERACTION_CREATE"
	// EventGroupAtMessage 群聊 @ 消息。
	EventGroupAtMessage = "GROUP_AT_MESSAGE_CREATE"
	// EventGroupMessage 群聊消息。
	EventGroupMessage = "GROUP_MESSAGE_CREATE"
	// EventC2CMessage 单聊消息。
	EventC2CMessage = "C2C_MESSAGE_CREATE"
	// EventAtMessage 频道 @ 消息。
	EventAtMessage = "AT_MESSAGE_CREATE"
	// EventMessage 频道消息。
	EventMessage = "MESSAGE_CREATE"
	// EventDirectMessage 频道私信。
	EventDirectMessage = "DIRECT_MESSAGE_CREATE"
	// TemporaryIndexPrefix 临时消息索引前缀。
	TemporaryIndexPrefix = "TMP_"
)

// Payload 保留 QQ 事件信封和原始正文。
type Payload struct {
	ID       string          `json:"id"`
	Op       int             `json:"op"`
	Sequence *int64          `json:"s,omitempty"`
	Event    string          `json:"t"`
	Body     json.RawMessage `json:"d"`
}

// User 记录 QQ 消息中的用户身份。
type User struct {
	IsYou        bool   `json:"is_you"`
	ID           string `json:"id"`
	Username     string `json:"username"`
	MemberOpenID string `json:"member_openid"`
	UserOpenID   string `json:"user_openid"`
	Role         string `json:"member_role"`
}

// Attachment 记录 QQ 附件地址、类型和大小。
type Attachment struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	MIME     string `json:"content_type"`
	Size     uint64 `json:"size"`
}

// MessageElement 记录被引用消息的索引和内容。
type MessageElement struct {
	Index       string       `json:"msg_idx"`
	Content     string       `json:"content"`
	Attachments []Attachment `json:"attachments"`
}

// IncomingMessage 描述 QQ 消息创建事件。
type IncomingMessage struct {
	ID          string           `json:"id"`
	Content     string           `json:"content"`
	Timestamp   time.Time        `json:"timestamp"`
	Author      User             `json:"author"`
	GroupOpenID string           `json:"group_openid"`
	ChannelID   string           `json:"channel_id"`
	GuildID     string           `json:"guild_id"`
	Mentions    []User           `json:"mentions"`
	Attachments []Attachment     `json:"attachments"`
	Elements    []MessageElement `json:"msg_elements"`
	Scene       struct {
		Extensions []string `json:"ext"`
	} `json:"message_scene"`
	Reference *struct {
		ID string `json:"message_id"`
	} `json:"message_reference"`
}

// Interaction 描述 QQ 按钮和快捷菜单互动载荷。
type Interaction struct {
	ID                string    `json:"id"`
	ApplicationID     string    `json:"application_id"`
	Type              int       `json:"type"`
	Scene             string    `json:"scene"`
	ChatType          int       `json:"chat_type"`
	GroupOpenID       string    `json:"group_openid"`
	GroupMemberOpenID string    `json:"group_member_openid"`
	UserOpenID        string    `json:"user_openid"`
	ChannelID         string    `json:"channel_id"`
	Timestamp         time.Time `json:"timestamp"`
	Body              struct {
		Resolved struct {
			ButtonData string `json:"button_data"`
			MessageID  string `json:"message_id"`
			UserID     string `json:"user_id"`
		} `json:"resolved"`
	} `json:"data"`
}

// ReplyContext 持久保存 QQ 被动回复凭据和序号；过期后按主动发送处理。
type ReplyContext struct {
	CallbackID   string    `json:"-"` // 互动应答使用 d.id，和回复凭据分开。
	MessageIndex string    `json:"-"` // 入站消息的引用索引，按会话单独保存。
	BindingID    string    `json:"-"` // 仅在频道互动入站时查询原消息绑定。
	MessageID    string    `json:"message_id,omitempty"`
	EventID      string    `json:"event_id,omitempty"`
	At           time.Time `json:"at"`
	Sequence     uint32    `json:"sequence"`
	Session      string    `json:"session"`
}

// PlatformAttachment 验证文件句柄签名并还原附件。
func PlatformAttachment(key ed25519.PrivateKey, fileID string) (Attachment, error) {
	encoded, err := base64.RawURLEncoding.DecodeString(fileID)
	if err != nil || len(encoded) <= ed25519.SignatureSize {
		return Attachment{}, errors.New("invalid QQ platform file handle")
	}
	signature, body := encoded[:ed25519.SignatureSize], encoded[ed25519.SignatureSize:]
	if !ed25519.Verify(key.Public().(ed25519.PublicKey), body, signature) {
		return Attachment{}, errors.New("invalid QQ platform file signature")
	}
	var file Attachment
	if err := json.Unmarshal(body, &file); err != nil {
		return Attachment{}, err
	}
	return file, nil
}
