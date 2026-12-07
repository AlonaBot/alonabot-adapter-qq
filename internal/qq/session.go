package qq

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/message"
)

const (
	sceneGroup   = "group"
	sceneC2C     = "c2c"
	sceneChannel = "channel"
	sceneDM      = "dm"
	dmPrefix     = sceneDM + ":"

	replyState    = "reply"
	messageState  = "message"
	keyboardState = "keyboard"
	sidState      = "sid-"
)

// targetSession 把 QQ 场景和平台 ID 转为当前实例的 SID，频道私信在会话 ID 中保留 dm: 前缀。
func (i *instance) targetSession(scene, id string) (string, message.ChatType) {
	var chatType message.ChatType
	switch scene {
	case sceneGroup:
		chatType = message.ChatGroup
	case sceneC2C:
		chatType = message.ChatPrivate
	case sceneChannel:
		chatType = message.ChatChannel
	case sceneDM:
		chatType, id = message.ChatPrivate, dmPrefix+id
	}
	return message.SID(i.id, chatType, id, ""), chatType
}

// parseTarget 从 SID 取得 QQ 场景和平台 ID，只接受当前实例且不带话题的目标。
func (i *instance) parseTarget(to string) (scene, id string, err error) {
	instanceID, chatType, chatID, thread, err := message.ParseSID(to)
	if err != nil {
		return "", "", err
	}
	if instanceID != i.id || thread != "" {
		return "", "", errors.New("QQ target requires the current instance and no thread")
	}
	switch chatType {
	case message.ChatGroup:
		return sceneGroup, chatID, nil
	case message.ChatChannel:
		return sceneChannel, chatID, nil
	case message.ChatPrivate:
		if dmID, ok := strings.CutPrefix(chatID, dmPrefix); ok {
			if dmID == "" {
				return "", "", errors.New("QQ channel DM target requires a guild id")
			}
			return sceneDM, dmID, nil
		}
		return sceneC2C, chatID, nil
	default:
		return "", "", errors.New("QQ target requires a private, group or channel session")
	}
}

var previousSessionEscape = strings.NewReplacer("%", "%25", "#", "%23")
var previousSessionUnescape = strings.NewReplacer("%25", "%", "%23", "#")

// previousSessionKey 保留旧回复索引和事件去重键使用的会话部分。
func previousSessionKey(scene, id string) string {
	return adapterID + ":" + scene + ":" + previousSessionEscape.Replace(id)
}

// readSessionState 从当前实例和应用的旧记录延迟迁移，保留原文件。
func (i *instance) readSessionState(prefix, key, previousKey string, value any, session *string) error {
	// 1. 已有新记录时直接使用，只有缺失才读取旧记录。
	if err := i.readState(sidState+prefix, key, value); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := i.readState(prefix, previousKey, value); err != nil {
		return err
	}

	// 2. 转换旧会话，写入前确认它与所在的记录一致。
	address, legacy := strings.CutPrefix(*session, adapterID+":")
	scene, encodedID, ok := strings.Cut(address, ":")
	if !legacy || !ok || encodedID == "" {
		return fmt.Errorf("invalid legacy QQ session %q", *session)
	}
	sid, _ := i.targetSession(scene, previousSessionUnescape.Replace(encodedID))
	convertedScene, convertedID, err := i.parseTarget(sid)
	if err != nil {
		return fmt.Errorf("migrate legacy QQ session %q: %w", *session, err)
	}
	if previousSessionKey(convertedScene, convertedID) != *session || (prefix == replyState && sid != key) {
		return fmt.Errorf("legacy QQ session %q does not match its state record", *session)
	}

	// 3. 保存新记录。
	*session = sid
	return i.writeState(sidState+prefix, key, value)
}
