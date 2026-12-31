package protocol

import (
	"errors"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/message"
)

const (
	// SceneGroup 群聊。
	SceneGroup = "group"
	// SceneC2C 单聊。
	SceneC2C = "c2c"
	// SceneChannel 频道。
	SceneChannel = "channel"
	// SceneDM 频道私信。
	SceneDM = "dm"
	// DMPrefix 频道私信地址前缀。
	DMPrefix = SceneDM + ":"
)

// TargetSession 把 QQ 场景和平台 ID 转为当前实例的 SID，频道私信在会话 ID 中保留 dm: 前缀。
func TargetSession(owner, scene, id string) (string, message.ChatType) {
	var chatType message.ChatType
	switch scene {
	case SceneGroup:
		chatType = message.ChatGroup
	case SceneC2C:
		chatType = message.ChatPrivate
	case SceneChannel:
		chatType = message.ChatChannel
	case SceneDM:
		chatType, id = message.ChatPrivate, DMPrefix+id
	}
	return message.SID(owner, chatType, id, ""), chatType
}

// ParseTarget 从 SID 取得 QQ 场景和平台 ID，只接受当前实例且不带话题的目标。
func ParseTarget(owner, to string) (scene, id string, err error) {
	instanceID, chatType, chatID, thread, err := message.ParseSID(to)
	if err != nil {
		return "", "", err
	}
	if instanceID != owner || thread != "" {
		return "", "", errors.New("QQ target requires the current instance and no thread")
	}
	switch chatType {
	case message.ChatGroup:
		return SceneGroup, chatID, nil
	case message.ChatChannel:
		return SceneChannel, chatID, nil
	case message.ChatPrivate:
		if dmID, ok := strings.CutPrefix(chatID, DMPrefix); ok {
			if dmID == "" {
				return "", "", errors.New("QQ channel DM target requires a guild id")
			}
			return SceneDM, dmID, nil
		}
		return SceneC2C, chatID, nil
	default:
		return "", "", errors.New("QQ target requires a private, group or channel session")
	}
}

var previousSessionEscape = strings.NewReplacer("%", "%25", "#", "%23")

// PreviousSessionKey 保留旧回复索引和事件去重键使用的会话部分。
func PreviousSessionKey(scene, id string) string {
	return AdapterID + ":" + scene + ":" + previousSessionEscape.Replace(id)
}
