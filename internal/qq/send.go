package qq

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
)

const (
	// QQ 被动回复有效期为 5 分钟；超期上下文不继续用于被动发送。
	replyWindow = 5 * time.Minute
	// QQ file_data 直接上传上限为 5 MiB，较大媒体使用 Core 临时 URL。
	directMediaMaxBytes        = 5 << 20
	keyboardMaxRows            = 5
	keyboardMaxColumns         = 5
	keyboardMaxLabelCharacters = 10
)

type sendPart struct {
	indexes   []uint32
	text      string
	markdown  bool
	blocks    []markdownBlock // 图文编排在媒体准备阶段取得 URL 和尺寸。
	imageIDs  []string        // 本次上传的 QQ 素材由发送结束时释放。
	media     *message.MediaSource
	filename  string
	fileType  int
	keyboard  map[string]any
	reference string
}

func pathID(id string) string { return url.PathEscape(id) }

func messagePath(scene, id string) string {
	switch scene {
	case sceneGroup:
		return "/v2/groups/" + pathID(id) + "/messages"
	case sceneC2C:
		return "/v2/users/" + pathID(id) + "/messages"
	case sceneChannel:
		return "/channels/" + pathID(id) + "/messages"
	default:
		return "/dms/" + pathID(id) + "/messages"
	}
}

// SendText 通过 QQ 整链发送流程独立发送文本并返回物理回执。
func (i *instance) SendText(ctx context.Context, to string, segment message.TextSegment) (*message.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, message.Chain{segment})
}

// SendMention 通过 QQ 整链发送流程独立发送提及并返回物理回执。
func (i *instance) SendMention(ctx context.Context, to string, segment message.MentionSegment) (*message.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, message.Chain{segment})
}

// SendImage 通过 QQ 整链发送流程独立发送图片并返回物理回执。
func (i *instance) SendImage(ctx context.Context, to string, segment message.ImageSegment) (*message.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, message.Chain{segment})
}

// SendVideo 通过 QQ 整链发送流程独立发送视频并返回物理回执。
func (i *instance) SendVideo(ctx context.Context, to string, segment message.VideoSegment) (*message.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, message.Chain{segment})
}

// SendVoice 通过 QQ 整链发送流程独立发送语音并返回物理回执。
func (i *instance) SendVoice(ctx context.Context, to string, segment message.VoiceSegment) (*message.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, message.Chain{segment})
}

// SendFile 通过 QQ 整链发送流程独立发送文件并返回物理回执。
func (i *instance) SendFile(ctx context.Context, to string, segment message.FileSegment) (*message.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, message.Chain{segment})
}

// SendChain 在首个平台请求前生成有序发送计划，逐项保留成功、拒绝或结果未知。
func (i *instance) SendChain(ctx context.Context, to string, chain message.Chain) (*message.SendResult, *errcode.Error) {
	// 1. 在调用 QQ 平台前解析目标、编译整链并建立实例操作。
	result := &message.SendResult{Session: to, Status: message.SendRejected}
	ctx, finish, err := i.operation(ctx)
	if err != nil {
		return result, errcode.FailedPrecondition.New(err.Error())
	}
	defer finish()
	scene, id, err := i.parseTarget(to)
	if err != nil {
		return result, errcode.InvalidArgument.New(err.Error())
	}
	parts, safe := plan(chain, to, scene)
	if safe != nil {
		return result, safe
	}

	// 准备阶段失败时仍返回已编译的完整计划；执行后由实际物理回执替换。
	result.PartResults = make([]message.PartResult, len(parts))
	for index, part := range parts {
		result.PartResults[index] = message.PartResult{PartIndex: uint32(index), SegmentIndexes: part.indexes, Status: message.PartNotAttempted}
	}

	// 2. 串行读取被动回复上下文；后续发送未知也占用已分配的序号。
	i.sendMu.Lock()
	defer i.sendMu.Unlock()
	var latest replyContext
	if err := i.readSessionState(replyState, to, previousSessionKey(scene, id), &latest, &latest.Session); err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, errcode.Internal.New(err.Error())
	}
	reply := latest
	if parts[0].reference != "" {
		reply = replyContext{}
		if err := i.readSessionState(messageState, parts[0].reference, parts[0].reference, &reply, &reply.Session); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return result, errcode.Internal.New(err.Error())
			}
			if scene == sceneGroup || scene == sceneC2C {
				return result, errcode.FailedPrecondition.New("QQ reply requires a known incoming message")
			}
		}
	}
	if reply.Session != "" && reply.Session != to {
		return result, errcode.InvalidArgument.New("QQ reply context belongs to another session")
	}
	updateLatest := reply.MessageID == latest.MessageID && reply.EventID == latest.EventID
	if time.Since(reply.At) > replyWindow {
		reply = replyContext{}
	}

	// 3. 预取全部媒体来源；来源错误在产生 QQ 发送副作用前返回。
	urls := make([]string, len(parts))
	defer func() { i.cleanupMarkdownImages(ctx, parts, result) }()
	for index, part := range parts {
		if ctx.Err() != nil {
			break
		}
		var address string
		var err error
		if len(part.blocks) > 0 {
			parts[index].text, parts[index].imageIDs, err = i.renderMarkdownMessage(ctx, part.blocks)
		} else if part.media == nil {
			continue
		} else if (scene == sceneChannel || scene == sceneDM) && part.media.HTTPSURL == "" {
			continue
		} else if part.media.InlineBase64 != "" {
			if base64.StdEncoding.DecodedLen(len(part.media.InlineBase64)) > directMediaMaxBytes+2 {
				return result, errcode.Unsupported.New("QQ inline media exceeds 5 MiB; upload to Core media first")
			}
			decoded, err := base64.StdEncoding.DecodeString(part.media.InlineBase64)
			if err != nil {
				return result, errcode.InvalidArgument.New("invalid inline media base64")
			}
			if len(decoded) > directMediaMaxBytes {
				return result, errcode.Unsupported.New("QQ inline media exceeds 5 MiB; upload to Core media first")
			}
			continue
		} else {
			address, err = i.mediaURL(ctx, *part.media)
		}
		if err != nil {
			if code := errcode.Of(err); code != 0 {
				return result, code.New(i.client.safe(err).Error())
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				safe, _ := sendError(i.client, err, false)
				return result, safe
			}
			return result, errcode.FailedPrecondition.New(i.client.safe(err).Error())
		}
		urls[index] = address
	}

	// 4. 顺序执行物理操作，首次失败或取消后将剩余操作标为未尝试。
	receipts := adapter.NewReceipt(to)
	var acceptedAt time.Time
	var firstError *errcode.Error
	for index, part := range parts {
		receipt := message.PartResult{SegmentIndexes: part.indexes, Status: message.PartNotAttempted}
		if firstError != nil {
			receipts.MarkNotAttempted(part.indexes)
			continue
		}
		if err := ctx.Err(); err != nil {
			firstError, _ = sendError(i.client, err, false)
			receipt.Error = firstError
			receipts.Add(receipt)
			continue
		}

		body := map[string]any{}
		if scene == sceneGroup || scene == sceneC2C {
			body["msg_type"] = 0
		}
		if part.markdown {
			body["markdown"] = map[string]string{"content": part.text}
			body["msg_type"] = 2
		} else if part.text != "" {
			body["content"] = part.text
		}
		if part.keyboard != nil {
			body["keyboard"] = part.keyboard
		}
		if index == 0 && part.reference != "" && (scene == sceneChannel || scene == sceneDM) {
			body["message_reference"] = map[string]any{"message_id": part.reference, "ignore_get_message_error": false}
		}
		if reply.MessageID != "" {
			body["msg_id"] = reply.MessageID
		}
		if reply.EventID != "" {
			body["event_id"] = reply.EventID
		}
		if reply.MessageID != "" || reply.EventID != "" {
			reply.Sequence++
			body["msg_seq"] = reply.Sequence
			err = nil
			if updateLatest {
				err = i.writeState(sidState+replyState, to, reply)
			}
			if err == nil && reply.MessageID != "" {
				err = i.writeState(sidState+messageState, reply.MessageID, reply)
			}
			if err != nil {
				firstError = errcode.Internal.New(err.Error())
				receipt.Status = message.PartNotAttempted
				receipt.Error = firstError
				receipts.Add(receipt)
				continue
			}
		}
		var sent struct {
			ID string `json:"id"`
		}
		var sendErr error
		attempted := false
		if part.media != nil {
			if scene == sceneGroup || scene == sceneC2C {
				var uploaded struct {
					FileInfo string `json:"file_info"`
				}
				uploadPath := strings.TrimSuffix(messagePath(scene, id), "/messages") + "/files"
				upload := map[string]any{"file_type": part.fileType, "srv_send_msg": false}
				if part.media.InlineBase64 != "" {
					upload["file_data"] = part.media.InlineBase64
					name := part.filename
					if name == "" {
						name = "media"
					}
					upload["file_name"] = name
				} else {
					upload["url"] = urls[index]
					if part.filename != "" {
						upload["file_name"] = part.filename
					}
				}
				sendErr = i.client.call(ctx, http.MethodPost, uploadPath, upload, &uploaded)
				if sendErr == nil && uploaded.FileInfo == "" {
					sendErr = errors.New("QQ media upload response has no file_info")
				}
				if sendErr == nil {
					body["msg_type"] = 7
					body["media"] = map[string]string{"file_info": uploaded.FileInfo}
				}
			} else if urls[index] != "" {
				body["image"] = urls[index]
			}
		}
		if sendErr == nil {
			sendErr = ctx.Err()
		}
		if sendErr == nil {
			if part.media != nil && (scene == sceneChannel || scene == sceneDM) && urls[index] == "" {
				attempted, sendErr = i.sendImage(ctx, messagePath(scene, id), body, *part.media, &sent)
			} else {
				attempted = true
				sendErr = i.client.call(ctx, http.MethodPost, messagePath(scene, id), body, &sent)
			}
		}
		if sendErr != nil {
			firstError, receipt.Status = sendError(i.client, sendErr, attempted)
			receipt.Error = firstError
		} else {
			receipt.Status = message.PartAccepted
			receipt.MessageIDsUnavailable = sent.ID == ""
			if sent.ID != "" {
				receipt.PlatformMessageIDs = []string{sent.ID}
			}
			acceptedAt = time.Now()
			if part.keyboard != nil && sent.ID != "" {
				if err := i.writeState(sidState+keyboardState, sent.ID, to); err != nil {
					firstError = errcode.Internal.New(err.Error())
					receipt.Error = firstError
				}
			}
		}
		receipts.Add(receipt)
	}

	// 5. 汇总已确认消息 ID、原始片段下标和首个错误；已发送但绑定落盘失败计为部分成功。
	result, safe = receipts.Result(acceptedAt, nil)
	if safe != nil && result.Status == message.SendAccepted {
		result.Status = message.SendPartial
	}
	return result, safe
}

// sendError 根据 QQ 响应、取消状态和消息请求是否发起分类错误，保留脱敏后的平台原文。
func sendError(c *client, err error, attempted bool) (*errcode.Error, message.PartStatus) {
	var rejected *apiError
	code, status := errcode.Unavailable, message.PartUnknown
	if upstream := errcode.Of(err); upstream != 0 {
		code = upstream
	}
	if !attempted {
		status = message.PartRejected
	}
	if errors.As(err, &rejected) {
		// QQ 5xx 无法证明业务未执行，保留 UNKNOWN，4xx 或明确业务拒绝记 REJECTED。
		if rejected.status < 500 {
			status = message.PartRejected
			code = errcode.FailedPrecondition
		}
		switch rejected.status {
		case 401:
			code = errcode.Unauthenticated
		case 403:
			code = errcode.PermissionDenied
		case 429:
			code = errcode.ResourceExhausted
		}
	}

	if errors.Is(err, context.Canceled) {
		code = errcode.Cancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		code = errcode.DeadlineExceeded
	}
	if !attempted && (code == errcode.Cancelled || code == errcode.DeadlineExceeded) {
		status = message.PartNotAttempted
	}

	return code.New(c.safe(err).Error()), status
}

func (i *instance) mediaURL(ctx context.Context, source message.MediaSource) (string, error) {
	if source.PlatformFile != "" {
		file, err := i.platformAttachment(source.PlatformFile)
		if err != nil {
			return "", err
		}
		return file.URL, nil
	}
	if source.HTTPSURL != "" {
		parsed, err := url.Parse(source.HTTPSURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return "", errors.New("outgoing media URL must be HTTPS without user credentials")
		}
		return source.HTTPSURL, nil
	}
	if source.MediaRef == "" {
		return "", errors.New("outgoing media requires an HTTPS URL or Core media token")
	}
	address, _, err := i.core.MediaURL(ctx, source.MediaRef, "")
	return address, err
}

// sendImage 流式上传频道图片，返回消息请求是否已发起及完整错误。
// out 非 nil 时接收 QQ JSON 响应；媒体与令牌准备失败时返回 false。
// 请求开始后的流读取错误保留为已尝试。
func (i *instance) sendImage(ctx context.Context, path string, fields map[string]any, source message.MediaSource, out any) (bool, error) {
	// 1. 打开媒体并取得账号令牌，准备失败时关闭已打开的媒体。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, err := i.mediaReader(ctx, source)
	if err != nil {
		return false, err
	}
	token, err := i.client.accessToken(ctx)
	if err != nil {
		return false, errors.Join(err, reader.Close())
	}
	if err := ctx.Err(); err != nil {
		return false, errors.Join(err, reader.Close())
	}

	// 2. 启动 multipart 写入和 QQ 消息请求，媒体流错误随请求返回。
	input, output := io.Pipe()
	form := multipart.NewWriter(output)
	done := make(chan error, 1)
	go func() {
		var writeErr error
		for key, value := range fields {
			var text string
			if s, ok := value.(string); ok {
				text = s
			} else {
				encoded, err := json.Marshal(value)
				if err != nil {
					writeErr = err
					break
				}
				text = string(encoded)
			}
			if err := form.WriteField(key, text); err != nil {
				writeErr = err
				break
			}
		}
		if writeErr == nil {
			var part io.Writer
			part, writeErr = form.CreateFormFile("file_image", "image")
			if writeErr == nil {
				_, writeErr = io.Copy(part, reader)
			}
		}
		if writeErr == nil {
			writeErr = form.Close()
		}
		_ = output.CloseWithError(writeErr)
		done <- writeErr
	}()
	requestErr := i.client.request(ctx, http.MethodPost, i.client.baseURL+path, token, form.FormDataContentType(), input, out)

	// 3. 结束请求后取消媒体读取，等待写协程退出并保留所有错误。
	cancel() // 平台提前回应时打断源读取，再等待生产协程结束。
	closeErr := reader.Close()
	_ = input.CloseWithError(requestErr) // 平台提前拒绝时解除写协程的阻塞。
	writeErr := <-done
	return true, errors.Join(requestErr, writeErr, closeErr)
}

// plan 编译有序物理消息，保留回复、提及与按钮，并在发送前拒绝不支持的组合。
func plan(chain message.Chain, to, scene string) ([]sendPart, *errcode.Error) {
	var parts []sendPart
	var reference string
	var referenceIndex uint32
	var keyboard map[string]any
	var keyboardIndex uint32
	for index, segment := range chain {
		part := sendPart{indexes: []uint32{uint32(index)}}
		blockStart := false
		switch s := segment.(type) {
		case message.TextSegment:
			part.text = s.Text
			if len(s.Entities) > 0 || s.MarkdownOrigin != (message.TextSegment{}).MarkdownOrigin {
				var err error
				part.text, err = renderText(s)
				if err != nil {
					return nil, errcode.Unsupported.New(err.Error())
				}
				part.markdown = true
				blockStart = s.MarkdownOrigin != (message.TextSegment{}).MarkdownOrigin && markdownBlockPrefix(strings.SplitN(s.Text, "\n", 2)[0]) > 0
			}
		case message.MarkdownSegment:
			part.text, part.markdown = s.Content, true
		case message.MentionSegment:
			part.text = renderMention(s.ExternalUserID)
			part.markdown = true
		case message.ImageSegment:
			source := s.Source
			part.media = &source
			part.fileType = 1
			part.text = s.Caption
		case message.VideoSegment:
			source := s.Source
			part.media = &source
			part.fileType = 2
			part.text = s.Caption
		case message.VoiceSegment:
			source := s.Source
			part.media = &source
			part.fileType = 3
			part.text = s.Caption
		case message.FileSegment:
			source := s.Source
			part.media = &source
			part.fileType = 4
			part.text = s.Caption
			part.filename = s.Filename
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
		if part.media != nil && (scene == sceneChannel || scene == sceneDM) && part.fileType != 1 {
			return nil, errcode.Unsupported.New("QQ channel and channel DM endpoints support image attachments only")
		}
		if part.media == nil && part.text == "" {
			continue
		}
		// 提及和相邻正文合并为同一条 Markdown，普通文本在提升格式前转义。
		if part.media == nil && len(parts) > 0 && parts[len(parts)-1].media == nil {
			previous := &parts[len(parts)-1]
			if blockStart && !strings.HasSuffix(previous.text, "\n\n") {
				previous.text += "\n\n"
			}
			if previous.markdown && !part.markdown {
				part.text = escapeMarkdown(part.text)
			} else if part.markdown && !previous.markdown {
				previous.text = escapeMarkdown(previous.text)
			}
			previous.text += part.text
			previous.markdown = previous.markdown || part.markdown
			previous.indexes = append(previous.indexes, part.indexes...)
		} else {
			parts = append(parts, part)
		}
	}
	parts = groupMarkdown(parts)
	if len(parts) == 0 {
		return nil, errcode.InvalidArgument.New("QQ message has no sendable content")
	}
	if reference != "" {
		parts[0].reference = reference
		parts[0].indexes = append(parts[0].indexes, referenceIndex)
	}
	if keyboard != nil {
		last := &parts[len(parts)-1]
		if last.media != nil {
			return nil, errcode.Unsupported.New("QQ keyboard requires final text or Markdown content")
		}
		if !last.markdown {
			last.text = escapeMarkdown(last.text)
			last.markdown = true
		}
		last.keyboard = keyboard
		last.indexes = append(last.indexes, keyboardIndex)
	}
	return parts, nil
}

func renderKeyboard(segment message.ButtonsSegment) (map[string]any, *errcode.Error) {
	if len(segment.Rows) == 0 || len(segment.Rows) > keyboardMaxRows {
		return nil, errcode.InvalidArgument.New("QQ keyboard requires 1 to 5 rows")
	}
	rows := make([]any, 0, len(segment.Rows))
	for rowIndex, row := range segment.Rows {
		if len(row) == 0 || len(row) > keyboardMaxColumns {
			return nil, errcode.InvalidArgument.New("QQ keyboard row requires 1 to 5 buttons")
		}
		buttons := make([]any, 0, len(row))
		for column, button := range row {
			if button.Label == "" || utf8.RuneCountInString(button.Label) > keyboardMaxLabelCharacters {
				return nil, errcode.InvalidArgument.New("QQ button label requires 1 to 10 characters")
			}
			actionType, data := 1, button.CoreToken
			if button.URL != "" {
				parsed, err := url.Parse(button.URL)
				if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
					return nil, errcode.InvalidArgument.New("QQ URL button requires an HTTP or HTTPS URL without user credentials")
				}
				actionType, data = 0, button.URL
			} else if data == "" {
				return nil, errcode.InvalidArgument.New("QQ callback button requires a Core token")
			}
			buttons = append(buttons, map[string]any{"id": strconv.Itoa(rowIndex) + "_" + strconv.Itoa(column), "render_data": map[string]any{"label": button.Label, "visited_label": button.Label, "style": 1}, "action": map[string]any{"type": actionType, "data": data, "permission": map[string]int{"type": 2}}})
		}
		rows = append(rows, map[string]any{"buttons": buttons})
	}
	return map[string]any{"content": map[string]any{"rows": rows}}, nil
}
