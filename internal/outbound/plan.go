// Package outbound 规划并执行 QQ 消息发送，处理媒体、按钮与回执。
package outbound

import (
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	qqmessage "github.com/AlonaBot/alonabot-adapter-qq/message"
)

// FileType 标识 QQ 媒体上传协议中的文件类型。
type FileType int

const (
	// MediaImage 标识图片。
	MediaImage FileType = 1
	// MediaVideo 标识视频。
	MediaVideo FileType = 2
	// MediaVoice 标识语音。
	MediaVoice FileType = 3
	// MediaFile 标识普通文件。
	MediaFile FileType = 4
)

// Part 保存一个待执行的 QQ 消息操作及其在原链中的片段下标。
type Part struct {
	SegmentIndexes []uint32
	Text           string
	Markdown       bool
	Blocks         []MarkdownBlock      // 图文编排在媒体准备阶段取得 URL 和尺寸。
	Media          *message.MediaSource // 非 nil 时需要准备平台媒体。
	Filename       string
	FileType       FileType
	Keyboard       *Keyboard // 非 nil 时携带已通过校验的按钮。
	Reference      string
}

// Plan 编译有序物理消息，保留回复、提及与按钮，并在发送前拒绝不支持的组合。
func Plan(chain message.Chain, to string, imageOnly bool) ([]Part, *errcode.Error) {
	var parts []Part
	var reference string
	var referenceIndex uint32
	var keyboard *Keyboard
	var keyboardIndex uint32
	for index, segment := range chain {
		part := Part{SegmentIndexes: []uint32{uint32(index)}}
		blockStart := false
		switch s := segment.(type) {
		case message.TextSegment:
			part.Text = s.Text
			if len(s.Entities) > 0 || s.MarkdownOrigin != (message.TextSegment{}).MarkdownOrigin {
				var err error
				part.Text, err = renderText(s)
				if err != nil {
					return nil, errcode.Unsupported.New(err.Error())
				}
				part.Markdown = true
				blockStart = s.MarkdownOrigin != (message.TextSegment{}).MarkdownOrigin && markdownBlockPrefix(strings.SplitN(s.Text, "\n", 2)[0]) > 0
			}
		case message.MarkdownSegment:
			part.Text, part.Markdown = s.Content, true
		case message.ExtensionSegment:
			payload, err := qqmessage.MarkdownDef.Decode(s)
			if err != nil {
				return nil, errcode.InvalidArgument.New(err.Error())
			}
			part.Text, part.Markdown = payload.Text, true
		case message.MentionSegment:
			part.Text = renderMention(s.ExternalUserID)
			part.Markdown = true
		case message.ImageSegment:
			source := s.Source
			part.Media = &source
			part.FileType = MediaImage
			part.Text = s.Caption
		case message.VideoSegment:
			source := s.Source
			part.Media = &source
			part.FileType = MediaVideo
			part.Text = s.Caption
		case message.VoiceSegment:
			source := s.Source
			part.Media = &source
			part.FileType = MediaVoice
			part.Text = s.Caption
		case message.FileSegment:
			source := s.Source
			part.Media = &source
			part.FileType = MediaFile
			part.Text = s.Caption
			part.Filename = s.Filename
		case message.ReferenceSegment:
			if reference != "" {
				return nil, errcode.InvalidArgument.New("QQ supports one reference per message")
			}
			session, id, err := message.ParseRef(s.Ref)
			if err != nil {
				return nil, errcode.InvalidArgument.New(err.Error())
			}
			if session != to {
				return nil, errcode.InvalidArgument.New("QQ reference must belong to the same session")
			}
			reference, referenceIndex = id, uint32(index)
			continue
		case message.ButtonsSegment:
			if keyboard != nil {
				return nil, errcode.InvalidArgument.New("QQ supports one keyboard per message")
			}
			var safe *errcode.Error
			keyboard, safe = renderKeyboard(s)
			if safe != nil {
				return nil, safe
			}
			keyboardIndex = uint32(index)
			continue
		default:
			return nil, errcode.Unsupported.Errorf("QQ segment %T is not supported", segment)
		}
		if part.Media != nil && imageOnly && part.FileType != MediaImage {
			return nil, errcode.Unsupported.New("QQ channel and channel DM endpoints support image attachments only")
		}
		if part.Media == nil && part.Text == "" {
			continue
		}
		// 提及和相邻正文合并为同一条 Markdown，普通文本在提升格式前转义。
		if part.Media == nil && len(parts) > 0 && parts[len(parts)-1].Media == nil {
			previous := &parts[len(parts)-1]
			if blockStart && !strings.HasSuffix(previous.Text, "\n\n") {
				previous.Text += "\n\n"
			}
			if previous.Markdown && !part.Markdown {
				part.Text = escapeMarkdown(part.Text)
			} else if part.Markdown && !previous.Markdown {
				previous.Text = escapeMarkdown(previous.Text)
			}
			previous.Text += part.Text
			previous.Markdown = previous.Markdown || part.Markdown
			previous.SegmentIndexes = append(previous.SegmentIndexes, part.SegmentIndexes...)
		} else {
			parts = append(parts, part)
		}
	}
	parts = groupMarkdown(parts)
	if len(parts) == 0 {
		return nil, errcode.InvalidArgument.New("QQ message has no sendable content")
	}
	if reference != "" {
		parts[0].Reference = reference
		parts[0].SegmentIndexes = append(parts[0].SegmentIndexes, referenceIndex)
	}
	if keyboard != nil {
		last := &parts[len(parts)-1]
		if last.Media != nil {
			return nil, errcode.Unsupported.New("QQ keyboard requires final text or Markdown content")
		}
		if !last.Markdown {
			last.Text = escapeMarkdown(last.Text)
			last.Markdown = true
		}
		last.Keyboard = keyboard
		last.SegmentIndexes = append(last.SegmentIndexes, keyboardIndex)
	}
	return parts, nil
}
