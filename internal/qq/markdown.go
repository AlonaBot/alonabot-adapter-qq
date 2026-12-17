package qq

import (
	"context"
	"fmt"
	_ "image/gif" // 为 Markdown 图片读取实际尺寸。
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/AlonaBot/alonabot-adapter-qq/internal/qq/outbound"
)

// renderMarkdownMessage 按编译后的次序生成图文，使用真实图片尺寸并保留媒体读取错误。
func (i *instance) renderMarkdownMessage(ctx context.Context, blocks []outbound.MarkdownBlock) (string, []string, error) {
	var content strings.Builder
	var imageIDs []string
	for index, block := range blocks {
		if index > 0 {
			content.WriteString("\n\n")
		}
		if block.Image != nil {
			address, dimensions, imageID, err := i.markdownImage(ctx, *block.Image)
			if imageID != "" {
				imageIDs = append(imageIDs, imageID)
			}
			if err != nil {
				return "", imageIDs, err
			}
			if dimensions.Width == 0 {
				fmt.Fprintf(&content, "![image](%s)", outbound.MarkdownURL(address))
			} else {
				fmt.Fprintf(&content, "![image #%dpx #%dpx](%s)", dimensions.Width, dimensions.Height, outbound.MarkdownURL(address))
			}
			if block.Text != "" {
				content.WriteString("\n\n")
			}
		}
		content.WriteString(block.Text)
	}
	return content.String(), imageIDs, nil
}
