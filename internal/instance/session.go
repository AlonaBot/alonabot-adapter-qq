package instance

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

const (
	indexSeparator = "\x00"
	indexState     = "index"
	replyState     = "reply"
	messageState   = "message"
	keyboardState  = "keyboard"
	sidState       = "sid-"
)

var previousSessionUnescape = strings.NewReplacer("%25", "%", "%23", "#")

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
	sid, _ := protocol.TargetSession(i.id, scene, previousSessionUnescape.Replace(encodedID))
	convertedScene, convertedID, err := protocol.ParseTarget(i.id, sid)
	if err != nil {
		return fmt.Errorf("migrate legacy QQ session %q: %w", *session, err)
	}
	if protocol.PreviousSessionKey(convertedScene, convertedID) != *session || (prefix == replyState && sid != key) {
		return fmt.Errorf("legacy QQ session %q does not match its state record", *session)
	}

	// 3. 保存新记录。
	*session = sid
	return i.writeState(sidState+prefix, key, value)
}

// lookupMessage 等待发送回执落盘，缺失的索引表示该会话中没有可恢复的引用。
func (i *instance) lookupMessage(session, index string) (string, error) {
	i.sendMu.Lock()
	defer i.sendMu.Unlock()
	var id string
	err := i.readState(indexState, session+indexSeparator+index, &id)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return id, err
}

// indexMessage 在调用方持有 sendMu 时保存当前会话的消息索引。
func (i *instance) indexMessage(session, index, id string) error {
	if index == "" || strings.HasPrefix(index, "TMP_") {
		return nil
	}
	return i.writeState(indexState, session+indexSeparator+index, id)
}
