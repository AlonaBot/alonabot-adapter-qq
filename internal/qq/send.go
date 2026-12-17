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
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/qq/outbound"
)

const (
	// QQ 被动回复有效期为 5 分钟；超期上下文不继续用于被动发送。
	replyWindow = 5 * time.Minute
	// QQ file_data 直接上传上限为 5 MiB，较大媒体使用 Core 临时 URL。
	directMediaMaxBytes = 5 << 20
	messageTypeText     = 0
	messageTypeMarkdown = 2
	messageTypeMedia    = 7
)

// preparedMedia 只保存实例解析出的媒体资源，不属于纯发送计划。
type preparedMedia struct {
	url      string
	imageIDs []string
}

// mediaUploadRequest 保存 QQ 群和 C2C 素材上传负载，禁止上传时隐式发送消息。
type mediaUploadRequest struct {
	FileType    outbound.FileType `json:"file_type"`
	SendMessage bool              `json:"srv_send_msg"`
	URL         *string           `json:"url,omitempty"`
	FileData    string            `json:"file_data,omitempty"`
	Filename    string            `json:"file_name,omitempty"`
}

// pathID 将平台 ID 转义为一个路径片段。
func pathID(id string) string { return url.PathEscape(id) }

// messagePath 根据会话类别选择 QQ 的发消息端点。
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
	parts, safe := outbound.Plan(chain, to, scene == sceneChannel || scene == sceneDM)
	if safe != nil {
		return result, safe
	}

	// 准备阶段失败时仍返回已编译的完整计划；执行后由实际物理回执替换。
	result.PartResults = make([]message.PartResult, len(parts))
	for index, part := range parts {
		result.PartResults[index] = message.PartResult{PartIndex: uint32(index), SegmentIndexes: part.SegmentIndexes, Status: message.PartNotAttempted}
	}

	// 2. 串行读取被动回复上下文；后续发送未知也占用已分配的序号。
	i.sendMu.Lock()
	defer i.sendMu.Unlock()
	var latest replyContext
	if err := i.readSessionState(replyState, to, previousSessionKey(scene, id), &latest, &latest.Session); err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, errcode.Internal.New(err.Error())
	}
	reply := latest
	if parts[0].Reference != "" {
		reply = replyContext{}
		if err := i.readSessionState(messageState, parts[0].Reference, parts[0].Reference, &reply, &reply.Session); err != nil {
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
	media := make([]preparedMedia, len(parts))
	defer func() { i.cleanupMarkdownImages(ctx, media, result) }()
	for index, part := range parts {
		if ctx.Err() != nil {
			break
		}
		var address string
		var err error
		if len(part.Blocks) > 0 {
			parts[index].Text, media[index].imageIDs, err = i.renderMarkdownMessage(ctx, part.Blocks)
		} else if part.Media == nil {
			continue
		} else if (scene == sceneChannel || scene == sceneDM) && part.Media.HTTPSURL == "" {
			continue
		} else if part.Media.InlineBase64 != "" {
			if base64.StdEncoding.DecodedLen(len(part.Media.InlineBase64)) > directMediaMaxBytes+2 {
				return result, errcode.Unsupported.New("QQ inline media exceeds 5 MiB; upload to Core media first")
			}
			decoded, err := base64.StdEncoding.DecodeString(part.Media.InlineBase64)
			if err != nil {
				return result, errcode.InvalidArgument.New("invalid inline media base64")
			}
			if len(decoded) > directMediaMaxBytes {
				return result, errcode.Unsupported.New("QQ inline media exceeds 5 MiB; upload to Core media first")
			}
			continue
		} else {
			address, err = i.mediaURL(ctx, *part.Media)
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
		media[index].url = address
	}

	// 4. 顺序执行物理操作，首次失败或取消后将剩余操作标为未尝试。
	receipts := adapter.NewReceipt(to)
	var acceptedAt time.Time
	var firstError *errcode.Error
	for index, part := range parts {
		receipt := message.PartResult{SegmentIndexes: part.SegmentIndexes, Status: message.PartNotAttempted}
		if firstError != nil {
			receipts.MarkNotAttempted(part.SegmentIndexes)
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
			body["msg_type"] = messageTypeText
		}
		if part.Markdown {
			body["markdown"] = map[string]string{"content": part.Text}
			body["msg_type"] = messageTypeMarkdown
		} else if part.Text != "" {
			body["content"] = part.Text
		}
		if part.Keyboard != nil {
			body["keyboard"] = part.Keyboard
		}
		if index == 0 && part.Reference != "" && (scene == sceneChannel || scene == sceneDM) {
			body["message_reference"] = map[string]any{"message_id": part.Reference, "ignore_get_message_error": false}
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
		if part.Media != nil {
			if scene == sceneGroup || scene == sceneC2C {
				var uploaded struct {
					FileInfo string `json:"file_info"`
				}
				uploadPath := strings.TrimSuffix(messagePath(scene, id), "/messages") + "/files"
				upload := mediaUploadRequest{FileType: part.FileType}
				if part.Media.InlineBase64 != "" {
					upload.FileData = part.Media.InlineBase64
					name := part.Filename
					if name == "" {
						name = "media"
					}
					upload.Filename = name
				} else {
					upload.URL = &media[index].url
					if part.Filename != "" {
						upload.Filename = part.Filename
					}
				}
				sendErr = i.client.call(ctx, http.MethodPost, uploadPath, upload, &uploaded)
				if sendErr == nil && uploaded.FileInfo == "" {
					sendErr = errors.New("QQ media upload response has no file_info")
				}
				if sendErr == nil {
					body["msg_type"] = messageTypeMedia
					body["media"] = map[string]string{"file_info": uploaded.FileInfo}
				}
			} else if media[index].url != "" {
				body["image"] = media[index].url
			}
		}
		if sendErr == nil {
			sendErr = ctx.Err()
		}
		if sendErr == nil {
			if part.Media != nil && (scene == sceneChannel || scene == sceneDM) && media[index].url == "" {
				attempted, sendErr = i.sendImage(ctx, messagePath(scene, id), body, *part.Media, &sent)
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
			if part.Keyboard != nil && sent.ID != "" {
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
