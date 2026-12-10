package qq

import (
	"context"
	"errors"
	"fmt"
	"html"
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
func (i *instance) renderMarkdownMessage(ctx context.Context, blocks []markdownBlock) (string, []string, error) {
	var content strings.Builder
	var imageIDs []string
	for index, block := range blocks {
		if index > 0 {
			content.WriteString("\n\n")
		}
		if block.image != nil {
			address, dimensions, imageID, err := i.markdownImage(ctx, *block.image)
			if imageID != "" {
				imageIDs = append(imageIDs, imageID)
			}
			if err != nil {
				return "", imageIDs, err
			}
			if dimensions.Width == 0 {
				fmt.Fprintf(&content, "![image](%s)", markdownURL(address))
			} else {
				fmt.Fprintf(&content, "![image #%dpx #%dpx](%s)", dimensions.Width, dimensions.Height, markdownURL(address))
			}
			if block.text != "" {
				content.WriteString("\n\n")
			}
		}
		content.WriteString(block.text)
	}
	return content.String(), imageIDs, nil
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
	blocks := markdownBlockOffsets(segment)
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
			out.WriteString(escapeMarkdownAt(segment.Text[boundaries[position]:boundaries[entity.OffsetUTF16]], boundaries[position], blocks))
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
		out.WriteString(escapeMarkdownAt(segment.Text[boundaries[position]:boundaries[end]], boundaries[position], blocks))
		return out.String(), nil
	}
	content, err := render(0, units, entities)
	if err == nil && segment.MarkdownOrigin != (message.TextSegment{}).MarkdownOrigin {
		content = layoutMarkdownBlocks(content)
	}
	return content, err
}

// layoutMarkdownBlocks 将 Core 的列表缩进还原为 QQ 要求的四空格层级，分开相邻的不同列表。
func layoutMarkdownBlocks(content string) string {
	var lines []string
	levels := []int{0}
	var fence, rootList string
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if strings.HasPrefix(trimmed, "```") {
			width := len(trimmed) - len(strings.TrimLeft(trimmed, "`"))
			if fence == "" {
				fence = strings.Repeat("`", width)
			} else if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, "`") == "" {
				fence = ""
			}
			lines = append(lines, line)
			continue
		}
		if fence != "" {
			lines = append(lines, line)
			continue
		}
		marker := markdownListMarker(trimmed)
		if marker != "" {
			indent := len(line) - len(trimmed)
			for len(levels) > 1 && levels[len(levels)-1] > indent {
				levels = levels[:len(levels)-1]
			}
			if indent > levels[len(levels)-1] {
				levels = append(levels, indent)
			}
			if indent == 0 {
				if len(lines) > 0 && lines[len(lines)-1] != "" && rootList != marker {
					lines = append(lines, "")
				}
				rootList = marker
			}
			line = strings.Repeat("    ", len(levels)-1) + trimmed
		} else if trimmed != "" {
			rootList = ""
			levels = []int{0}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// markdownListMarker 返回无序或有序列表的类别，其他正文返回空串。
func markdownListMarker(line string) string {
	if strings.HasPrefix(line, "- ") {
		return "-"
	}
	end := 0
	for end < len(line) && line[end] >= '0' && line[end] <= '9' {
		end++
	}
	if end > 0 && strings.HasPrefix(line[end:], ". ") {
		return "1."
	}
	return ""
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
			if part.media != nil && part.fileType != 1 {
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

// markdownBlockOffsets 标记 Core Markdown 保留的块语法，普通文本及行内文字仍按字面转义。
func markdownBlockOffsets(segment message.TextSegment) map[int]bool {
	if segment.MarkdownOrigin == (message.TextSegment{}).MarkdownOrigin {
		return nil
	}
	offsets := make(map[int]bool)
	start := 0
	for _, line := range strings.SplitAfter(segment.Text, "\n") {
		prefix := markdownBlockPrefix(strings.TrimSuffix(line, "\n"))
		for offset := 0; offset < prefix; offset++ {
			offsets[start+offset] = true
		}
		start += len(line)
	}
	return offsets
}

// markdownBlockPrefix 识别 Core 渲染后的标题、引用、列表和分隔线前缀。
func markdownBlockPrefix(line string) int {
	position := len(line) - len(strings.TrimLeft(line, " "))
	for strings.HasPrefix(line[position:], "> ") {
		position += 2
		position += len(line[position:]) - len(strings.TrimLeft(line[position:], " "))
	}
	remaining := line[position:]
	if len(remaining) >= 3 && strings.Trim(remaining, "-") == "" {
		return len(line)
	}
	if strings.HasPrefix(remaining, "- ") {
		return position + 2
	}
	end := position
	for end < len(line) && line[end] == '#' {
		end++
	}
	if end > position && end < len(line) && line[end] == ' ' {
		return end + 1
	}
	end = position
	for end < len(line) && line[end] >= '0' && line[end] <= '9' {
		end++
	}
	if end > position && strings.HasPrefix(line[end:], ". ") {
		return end + 2
	}
	return position
}

// escapeMarkdown 保持普通文本的字面含义。
func escapeMarkdown(text string) string { return escapeMarkdownAt(text, 0, nil) }

// escapeMarkdownAt 仅放行由 Core Markdown 标记识别的块前缀。
func escapeMarkdownAt(text string, start int, blocks map[int]bool) string {
	var out strings.Builder
	for offset, r := range text {
		if !blocks[start+offset] && strings.ContainsRune("\\`*_{}[]<>()#+-.!|~", r) {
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
