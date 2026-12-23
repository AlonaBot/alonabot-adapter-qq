package outbound

import (
	"errors"
	"fmt"
	"html"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk/message"
)

// MarkdownBlock 保留图文消息中的正文或图片说明，图片在实例的媒体准备阶段解析。
type MarkdownBlock struct {
	Text  string
	Image *message.MediaSource // 需要解析来源时非 nil。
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
				content = "[" + content + "](" + MarkdownURL(entity.URL) + ")"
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

// MarkdownURL 转义 Markdown 链接目标中的分隔符，保持原始 URL 的含义。
func MarkdownURL(address string) string {
	return strings.NewReplacer("\\", "\\\\", "(", "\\(", ")", "\\)").Replace(address)
}

// groupMarkdown 合并连续的文字与可取得 URL 的图片，保留片段顺序和物理回执映射。
func groupMarkdown(parts []Part) []Part {
	var grouped []Part
	for start := 0; start < len(parts); {
		end := start
		var hasText, hasImage bool
		for end < len(parts) {
			part := parts[end]
			if part.Media != nil && part.FileType != MediaImage {
				break
			}
			hasText = hasText || part.Text != ""
			hasImage = hasImage || part.Media != nil
			end++
		}
		if end == start {
			grouped = append(grouped, parts[start])
			start++
			continue
		}
		if hasText && hasImage {
			combined := Part{Markdown: true}
			for _, part := range parts[start:end] {
				text := part.Text
				if !part.Markdown {
					text = escapeMarkdown(text)
				}
				combined.Blocks = append(combined.Blocks, MarkdownBlock{Text: text, Image: part.Media})
				combined.SegmentIndexes = append(combined.SegmentIndexes, part.SegmentIndexes...)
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

// escapeMarkdownAt 仅转义会触发格式的字符，并放行由 Core Markdown 标记识别的块前缀。
//
// QQ 客户端把成对的 \( \) 和 $ 当作公式，照原样显示 \[ \]，并丢弃转义字符后的空格，因此不能转义全部标点。
func escapeMarkdownAt(text string, start int, blocks map[int]bool) string {
	var out strings.Builder
	line := 0
	for _, content := range strings.SplitAfter(text, "\n") {
		marker := blockMarker(content)
		var previous rune
		escaped := false
		for offset, r := range content {
			next, _ := utf8.DecodeRuneInString(content[offset+utf8.RuneLen(r):])
			switch {
			case r == ' ' && escaped:
				out.WriteString("&nbsp;")
				escaped = false
			case !blocks[start+line+offset] && (offset == marker || triggersFormat(previous, r, next)):
				out.WriteByte('\\')
				out.WriteRune(r)
				escaped = true
			default:
				out.WriteRune(r)
				escaped = false
			}
			previous = r
		}
		line += len(content)
	}
	return out.String()
}

// blockMarker 返回行首会被识别为标题、引用、列表或分隔线的字符位置，没有时返回 -1。
func blockMarker(line string) int {
	content := strings.TrimLeft(strings.TrimRight(line, "\r\n"), " ")
	position := len(strings.TrimRight(line, "\r\n")) - len(content)
	if content == "" {
		return -1
	}
	rest := content[1:]
	switch content[0] {
	case '#', '>':
		return position
	case '-', '+', '*', '_', '=':
		if rest == "" || rest[0] == ' ' || rest[0] == content[0] {
			return position
		}
	}
	digits := len(content) - len(strings.TrimLeft(content, "0123456789"))
	if digits > 0 && digits < len(content) && strings.ContainsRune(".)", rune(content[digits])) && (digits+1 == len(content) || content[digits+1] == ' ') {
		return position + digits
	}
	return -1
}

// triggersFormat 判断行内字符在前后文中是否会被识别为格式、链接或标签。
func triggersFormat(previous, r, next rune) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	switch r {
	case '`', '$':
		return true
	case '*':
		return !unicode.IsSpace(previous) || !unicode.IsSpace(next)
	case '_':
		return (!word(previous) || !word(next)) && (!unicode.IsSpace(previous) || !unicode.IsSpace(next))
	case '~':
		return previous == '~' || next == '~'
	case '\\':
		return next == utf8.RuneError || next < utf8.RuneSelf && !word(next) && next != ' '
	case '<':
		return next < utf8.RuneSelf && (word(next) || strings.ContainsRune("/!?@", next))
	case '(':
		return previous == ']'
	}
	return false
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
