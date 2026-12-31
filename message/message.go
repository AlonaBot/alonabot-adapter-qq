// Package message 提供 QQ 原生消息片段。
package message

import (
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/adapter/format"
	sdkmessage "github.com/AlonaBot/AlonaBot/sdk/message"
)

// qq QQ 消息命名空间。
const qq = adapter.Namespace("qq")

// MarkdownPayload 保存一段 QQ 原生 Markdown。
type MarkdownPayload struct {
	Text string `json:"text"`
}

// MarkdownDef 定义仅供出站的 qq.markdown 格式，版本为 1。
var MarkdownDef = format.Define[MarkdownPayload](qq).Name("markdown").
	Description("Send text verbatim as QQ Markdown content. Callers must escape external text.").
	Example(MarkdownPayload{Text: "**Title**"})

// Markdown 将 text 原样作为 QQ Markdown 正文发送。调用方须自行转义外部文本。
// 发往其他平台时返回 UNSUPPORTED。
func Markdown(text string) sdkmessage.Segment {
	return MarkdownDef.Segment(MarkdownPayload{Text: text})
}
