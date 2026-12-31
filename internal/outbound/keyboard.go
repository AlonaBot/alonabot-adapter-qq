package outbound

import (
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
)

const (
	// keyboardMaxRows 键盘最大行数。
	keyboardMaxRows = 5
	// keyboardMaxColumns 每行最大按钮数。
	keyboardMaxColumns = 5
	// KeyboardMaxLabelCharacters 按钮文案字符上限。
	KeyboardMaxLabelCharacters = 10
	// buttonActionURL 链接跳转动作。
	buttonActionURL = 0
	// buttonActionCallback 按钮回调动作。
	buttonActionCallback = 1
	// buttonStylePrimary 主按钮样式。
	buttonStylePrimary = 1
	// buttonPermissionEveryone 全员可用权限。
	buttonPermissionEveryone = 2
)

// Keyboard 保存通过校验的 QQ 键盘负载，序列化时保留所有协议字段。
type Keyboard struct {
	Content keyboardContent `json:"content"`
}

// keyboardContent 承载 QQ 规定的键盘行数组。
type keyboardContent struct {
	Rows []keyboardRow `json:"rows"`
}

// keyboardRow 按发送顺序保存一行按钮。
type keyboardRow struct {
	Buttons []keyboardButton `json:"buttons"`
}

// keyboardButton 组合平台按钮标识、展示内容和触发行为。
type keyboardButton struct {
	ID         string       `json:"id"`
	RenderData buttonRender `json:"render_data"`
	Action     buttonAction `json:"action"`
}

// buttonRender 保存点击前后的按钮文案与样式。
type buttonRender struct {
	Label        string `json:"label"`
	VisitedLabel string `json:"visited_label"`
	Style        int    `json:"style"`
}

// buttonAction 保存 URL 或回调令牌以及平台权限。
type buttonAction struct {
	Type       int              `json:"type"`
	Data       string           `json:"data"`
	Permission buttonPermission `json:"permission"`
}

// buttonPermission 以 QQ 协议形状声明谁可触发按钮。
type buttonPermission struct {
	Type int `json:"type"`
}

// renderKeyboard 校验行列边界后按原顺序编码按钮；错误时不返回部分键盘。
func renderKeyboard(segment message.ButtonsSegment) (*Keyboard, *errcode.Error) {
	if len(segment.Rows) == 0 || len(segment.Rows) > keyboardMaxRows {
		return nil, errcode.InvalidArgument.New("QQ keyboard requires 1 to 5 rows")
	}
	rows := make([]keyboardRow, 0, len(segment.Rows))
	for rowIndex, row := range segment.Rows {
		if len(row) == 0 || len(row) > keyboardMaxColumns {
			return nil, errcode.InvalidArgument.New("QQ keyboard row requires 1 to 5 buttons")
		}
		buttons := make([]keyboardButton, 0, len(row))
		for column, button := range row {
			encoded, safe := renderButton(button, strconv.Itoa(rowIndex)+"_"+strconv.Itoa(column))
			if safe != nil {
				return nil, safe
			}
			buttons = append(buttons, encoded)
		}
		rows = append(rows, keyboardRow{Buttons: buttons})
	}
	return &Keyboard{Content: keyboardContent{Rows: rows}}, nil
}

// renderButton 区分 URL 与 Core 回调令牌，拒绝不能原样提交给平台的内容。
func renderButton(button message.Button, id string) (keyboardButton, *errcode.Error) {
	if button.Label == "" || utf8.RuneCountInString(button.Label) > KeyboardMaxLabelCharacters {
		return keyboardButton{}, errcode.InvalidArgument.New("QQ button label requires 1 to 10 characters")
	}
	actionType, data := buttonActionCallback, button.CoreToken
	if button.URL != "" {
		parsed, err := url.Parse(button.URL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
			return keyboardButton{}, errcode.InvalidArgument.New("QQ URL button requires an HTTP or HTTPS URL without user credentials")
		}
		actionType, data = buttonActionURL, button.URL
	} else if data == "" {
		return keyboardButton{}, errcode.InvalidArgument.New("QQ callback button requires a Core token")
	}
	return keyboardButton{
		ID:         id,
		RenderData: buttonRender{Label: button.Label, VisitedLabel: button.Label, Style: buttonStylePrimary},
		Action:     buttonAction{Type: actionType, Data: data, Permission: buttonPermission{Type: buttonPermissionEveryone}},
	}, nil
}
