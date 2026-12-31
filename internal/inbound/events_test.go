package inbound

import (
	"crypto/ed25519"
	"fmt"
	"strings"
	"testing"

	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

// TestGroupMessageMarkers 使用 QQ 群消息的实际格式，核对表情、图文顺序和引用原文。
func TestGroupMessageMarkers(t *testing.T) {
	const (
		// face 表情标记样例。
		face = `<faceType=1,faceId=\"13\",ext=\"eyJ0ZXh0Ijoi5ZGy54mZIn0=\">`
		// image 图片标记模板。
		image = `<attachmentType=\"image/png\",attachmentIndex=%d,description=\"eyJ0ZXh0IjoiW+WbvueJh10ifQ==\">`
		// file 图片附件模板。
		file = `{"content_type":"image/png","url":"https://example.test/%d.png","size":1}`
	)
	body := fmt.Sprintf(`{"id":"m1","timestamp":"2026-12-23T10:20:27+08:00","group_openid":"g","author":{"member_openid":"u"},
		"content":"前`+face+image+`后`+image+`<faceType=x>","attachments":[`+file+`,`+file+`],
		"message_scene":{"ext":["ref_msg_idx=REFIDX_a/b+c==","msg_idx=REFIDX_self"]},
		"msg_elements":[{"msg_idx":"REFIDX_a/b+c==","content":"原文`+image+`","attachments":[`+file+`]}]}`, 0, 1, 0, 1, 0, 2)
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	for _, known := range []string{"", "m0"} {
		event, _, err := Convert(protocol.Payload{Event: "GROUP_AT_MESSAGE_CREATE", Body: []byte(body)}, nil, "qq", "bot", "app", key, func(string, string) (string, error) { return known, nil })
		if err != nil {
			t.Fatal(err)
		}
		want := known
		if want == "" {
			want = "REFIDX_a/b+c==" // 未保存过的消息以平台引用索引标识。
		}
		if got := describe(t, event.Message.Chain); got != "前[呲牙]|image|后|image|<faceType=x>|quote "+want+"(原文|image)" {
			t.Fatalf("known=%q chain=%s", known, got)
		}
	}
}

// describe 将消息链压缩为可比较的文本。
func describe(t *testing.T, chain message.Chain) string {
	t.Helper()
	var parts []string
	for _, segment := range chain {
		switch segment := segment.(type) {
		case message.TextSegment:
			parts = append(parts, segment.Text)
		case message.ImageSegment:
			parts = append(parts, "image")
		case message.ReferenceSegment:
			_, id, err := message.ParseRef(segment.Ref)
			if err != nil || segment.Snapshot == nil {
				t.Fatalf("reference=%+v error=%v", segment, err)
			}
			parts = append(parts, "quote "+id+"("+describe(t, segment.Snapshot.Chain)+")")
		default:
			t.Fatalf("unexpected segment %T", segment)
		}
	}
	return strings.Join(parts, "|")
}
