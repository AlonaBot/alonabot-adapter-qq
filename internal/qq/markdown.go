package qq

import (
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif" // 为 Markdown 图片读取实际尺寸。
	_ "image/jpeg"
	_ "image/png"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/AlonaBot/AlonaBot/sdk/message"
)

// markdownBlock 保留图文消息中的正文或图片及其说明，图片在媒体准备阶段解析。
type markdownBlock struct {
	text  string
	image *message.MediaSource
}

// renderMarkdownMessage 按编译后的次序生成图文，使用真实图片尺寸并保留媒体读取错误。
func (i *instance) renderMarkdownMessage(ctx context.Context, blocks []markdownBlock) (string, error) {
	var content strings.Builder
	for index, block := range blocks {
		if index > 0 {
			content.WriteString("\n\n")
		}
		if block.image != nil {
			address, err := i.mediaURL(ctx, *block.image)
			if err != nil {
				return "", err
			}
			reader, err := i.mediaReader(ctx, *block.image)
			if err != nil {
				return "", err
			}
			dimensions, _, decodeErr := image.DecodeConfig(reader)
			if err := errors.Join(decodeErr, reader.Close()); err != nil {
				return "", fmt.Errorf("read QQ Markdown image dimensions: %w", err)
			}
			fmt.Fprintf(&content, "![image #%dpx #%dpx](%s)", dimensions.Width, dimensions.Height, markdownURL(address))
			if block.text != "" {
				content.WriteString("\n\n")
			}
		}
		content.WriteString(block.text)
	}
	return content.String(), nil
}

// renderText 将 Core 的通用 UTF-16 实体还原成 QQ Markdown，保留嵌套与 Unicode 边界。
func renderText(segment message.TextSegment) (string, error) {
	boundaries := map[uint32]int{0: 0}
	var units uint32
	for index, r := range segment.Text {
		boundaries[units] = index
		units += uint32(utf16.RuneLen(r))
	}
	boundaries[units] = len(segment.Text)
	entities := append([]message.TextEntity(nil), segment.Entities...)
	sort.SliceStable(entities, func(a, b int) bool {
		if entities[a].OffsetUTF16 != entities[b].OffsetUTF16 {
			return entities[a].OffsetUTF16 < entities[b].OffsetUTF16
		}
		return entities[a].LengthUTF16 > entities[b].LengthUTF16
	})
	for _, entity := range entities {
		end := uint64(entity.OffsetUTF16) + uint64(entity.LengthUTF16)
		_, startOK := boundaries[entity.OffsetUTF16]
		_, endOK := boundaries[uint32(end)]
		if !startOK || !endOK || end > uint64(units) || entity.LengthUTF16 == 0 {
			return "", errors.New("QQ text entity has invalid UTF-16 boundaries")
		}
	}
	var render func(uint32, uint32, []message.TextEntity) (string, error)
	render = func(start, end uint32, nested []message.TextEntity) (string, error) {
		var out strings.Builder
		position := start
		for index := 0; index < len(nested); {
			entity := nested[index]
			finish := entity.OffsetUTF16 + entity.LengthUTF16
			if entity.OffsetUTF16 < position || finish > end {
				return "", errors.New("QQ text entities overlap without nesting")
			}
			out.WriteString(escapeMarkdown(segment.Text[boundaries[position]:boundaries[entity.OffsetUTF16]]))
			next := index + 1
			for next < len(nested) && nested[next].OffsetUTF16 < finish {
				next++
			}
			content, err := render(entity.OffsetUTF16, finish, nested[index+1:next])
			if err != nil {
				return "", err
			}
			raw := segment.Text[boundaries[entity.OffsetUTF16]:boundaries[finish]]
			switch entity.Type {
			case message.EntityBold:
				content = "**" + content + "**"
			case message.EntityItalic:
				content = "*" + content + "*"
			case message.EntityStrikethrough:
				content = "~~" + content + "~~"
			case message.EntityCode:
				fence := backtickFence(raw, 1)
				content = fence + " " + raw + " " + fence
			case message.EntityPre:
				if strings.ContainsAny(entity.Language, "\r\n`") {
					return "", errors.New("invalid QQ code block language")
				}
				fence := backtickFence(raw, 3)
				content = "\n" + fence + entity.Language + "\n" + raw + "\n" + fence + "\n"
			case message.EntityTextLink:
				content = "[" + content + "](" + markdownURL(entity.URL) + ")"
			case message.EntityTextMention:
				content = renderMention(entity.ExternalUserID)
			default:
				return "", fmt.Errorf("QQ does not support text entity %d", entity.Type)
			}
			out.WriteString(content)
			position = finish
			index = next
		}
		out.WriteString(escapeMarkdown(segment.Text[boundaries[position]:boundaries[end]]))
		return out.String(), nil
	}
	return render(0, units, entities)
}

// renderMention 按 QQ 文本交互协议生成适用于普通文本与 Markdown 的提及标签。
func renderMention(id string) string {
	return `<qqbot-at-user id="` + html.EscapeString(id) + `" />`
}

// markdownURL 转义 Markdown 链接目标中的分隔符，保持原始 URL 的含义。
func markdownURL(address string) string {
	return strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(address)
}

// groupMarkdown 合并连续的文字与可取得 URL 的图片，保留片段顺序和物理回执映射。
func groupMarkdown(parts []sendPart) []sendPart {
	var grouped []sendPart
	for start := 0; start < len(parts); {
		end := start
		var hasText, hasImage bool
		for end < len(parts) {
			part := parts[end]
			if part.media != nil && (part.fileType != 1 || part.media.InlineBase64 != "") {
				break
			}
			hasText = hasText || part.text != ""
			hasImage = hasImage || part.media != nil
			end++
		}
		if end == start {
			grouped = append(grouped, parts[start])
			start++
			continue
		}
		if hasText && hasImage {
			combined := sendPart{markdown: true}
			for _, part := range parts[start:end] {
				text := part.text
				if !part.markdown {
					text = escapeMarkdown(text)
				}
				combined.blocks = append(combined.blocks, markdownBlock{text: text, image: part.media})
				combined.indexes = append(combined.indexes, part.indexes...)
			}
			grouped = append(grouped, combined)
		} else {
			grouped = append(grouped, parts[start:end]...)
		}
		start = end
	}
	return grouped
}

func escapeMarkdown(text string) string {
	var out strings.Builder
	for _, r := range text {
		if strings.ContainsRune("\\`*_{}[]<>()#+-.!|~", r) {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String()
}

func backtickFence(text string, minimum int) string {
	longest, current := 0, 0
	for _, r := range text {
		if r == '`' {
			current++
			if current > longest {
				longest = current
			}
		} else {
			current = 0
		}
	}
	if longest >= minimum {
		minimum = longest + 1
	}
	return strings.Repeat("`", minimum)
}
