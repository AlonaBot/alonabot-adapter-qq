package outbound

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/client"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

const (
	// QQ file_data 直接上传上限为 5 MiB，较大的 Core 媒体使用临时 URL。
	directMediaMaxBytes = 5 << 20
	expiredMessageID    = 40034005
	expiredReplyID      = 40034036
	expiredEventID      = 40034026
	replyLimitExceeded  = 40034128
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
	FileType    FileType `json:"file_type"`
	SendMessage bool     `json:"srv_send_msg"`
	URL         *string  `json:"url,omitempty"`
	FileData    string   `json:"file_data,omitempty"`
	Filename    string   `json:"file_name,omitempty"`
}

// pathID 将平台 ID 转义为一个路径片段。
func pathID(id string) string { return url.PathEscape(id) }

// messagePath 根据会话类别选择 QQ 的发消息端点。
func messagePath(scene, id string) string {
	switch scene {
	case protocol.SceneGroup:
		return "/v2/groups/" + pathID(id) + "/messages"
	case protocol.SceneC2C:
		return "/v2/users/" + pathID(id) + "/messages"
	case protocol.SceneChannel:
		return "/channels/" + pathID(id) + "/messages"
	default:
		return "/dms/" + pathID(id) + "/messages"
	}
}

// Sender 在实例发送锁内准备媒体、提交物理消息并记录回执。
type Sender struct {
	Client       *client.Client
	Core         adapter.Core
	Key          ed25519.PrivateKey
	Directory    string
	InstanceID   string
	SaveReply    func(protocol.ReplyContext) error
	BindKeyboard func(string) error
	IndexMessage func(session, index, id string) error
}

// Send 顺序执行已规划的消息，在请求前保存回复序号，在成功后保存引用索引和按钮绑定。
func (s *Sender) Send(ctx context.Context, scene, id string, parts []Part, reply protocol.ReplyContext, result *message.SendResult) (*message.SendResult, *errcode.Error) {
	to := result.Session
	chat := scene == protocol.SceneGroup || scene == protocol.SceneC2C

	// 1. 预取全部媒体来源；来源错误在产生 QQ 发送副作用前返回。
	media := make([]preparedMedia, len(parts))
	defer func() { s.cleanupMarkdownImages(ctx, media, result) }()
	for index, part := range parts {
		if ctx.Err() != nil {
			break
		}
		var address string
		var err error
		if len(part.Blocks) > 0 {
			parts[index].Text, media[index].imageIDs, err = s.renderMarkdownMessage(ctx, part.Blocks)
		} else if part.Media == nil {
			continue
		} else if (scene == protocol.SceneChannel || scene == protocol.SceneDM) && part.Media.HTTPSURL == "" {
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
			var inline string
			if part.Media.MediaRef != "" {
				inline, err = s.directMedia(ctx, *part.Media)
			}
			if err == nil && inline != "" {
				parts[index].Media = &message.MediaSource{InlineBase64: inline}
				continue
			}
			if err == nil {
				address, err = s.mediaURL(ctx, *part.Media)
			}
		}
		if err != nil {
			if code := errcode.Of(err); code != 0 {
				return result, code.New(s.Client.Safe(err).Error())
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				safe, _ := sendError(s.Client, err, false)
				return result, safe
			}
			return result, errcode.FailedPrecondition.New(s.Client.Safe(err).Error())
		}
		media[index].url = address
	}

	// 2. 顺序执行物理操作，首次失败或取消后将剩余操作标为未尝试。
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
			firstError, _ = sendError(s.Client, err, false)
			receipt.Error = firstError
			receipts.Add(receipt)
			continue
		}

		body := map[string]any{}
		if chat {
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
		if index == 0 && part.Reference != "" && (scene == protocol.SceneChannel || scene == protocol.SceneDM) {
			body["message_reference"] = map[string]any{"message_id": part.Reference, "ignore_get_message_error": false}
		}
		if reply.MessageID != "" {
			body["msg_id"] = reply.MessageID
		}
		if reply.EventID != "" {
			body["event_id"] = reply.EventID
		}
		passive := reply.MessageID != "" || reply.EventID != ""
		if passive {
			reply.Sequence++
			body["msg_seq"] = reply.Sequence
			if err := s.SaveReply(reply); err != nil {
				firstError = errcode.Internal.New(err.Error())
				receipt.Status = message.PartNotAttempted
				receipt.Error = firstError
				receipts.Add(receipt)
				continue
			}
		}
		var sent struct {
			ID         string `json:"id"`
			Extensions struct {
				ReferenceIndex string `json:"ref_idx"`
			} `json:"ext_info"`
		}
		var sendErr error
		attempted := false
		if part.Media != nil {
			if chat {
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
				sendErr = s.Client.Call(ctx, http.MethodPost, uploadPath, upload, &uploaded)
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
			if part.Media != nil && (scene == protocol.SceneChannel || scene == protocol.SceneDM) && media[index].url == "" {
				attempted, sendErr = s.sendImage(ctx, messagePath(scene, id), body, *part.Media, &sent)
			} else {
				attempted = true
				path := messagePath(scene, id)
				sendErr = s.Client.Call(ctx, http.MethodPost, path, body, &sent)
				if chat && passive && replyExhausted(sendErr) {
					// 只切换消息提交方式，保留已上传的 file_info 和整条链的发送顺序。
					reply.At = time.Time{}
					if err := s.SaveReply(reply); err != nil {
						firstError = errcode.Internal.New(s.Client.Safe(errors.Join(sendErr, err)).Error())
						receipt.Status, receipt.Error = message.PartRejected, firstError
						receipts.Add(receipt)
						continue
					}
					reply = protocol.ReplyContext{}
					delete(body, "msg_id")
					delete(body, "event_id")
					delete(body, "msg_seq")
					sendErr = s.Client.Call(ctx, http.MethodPost, path, body, &sent)
				}
			}
		}
		if sendErr != nil {
			firstError, receipt.Status = sendError(s.Client, sendErr, attempted)
			receipt.Error = firstError
		} else {
			receipt.Status = message.PartAccepted
			receipt.MessageIDsUnavailable = sent.ID == ""
			acceptedAt = time.Now()
			if sent.ID != "" {
				receipt.PlatformMessageIDs = []string{sent.ID}
				var stateErr error
				if chat {
					stateErr = s.IndexMessage(to, sent.Extensions.ReferenceIndex, sent.ID)
				}
				if part.Keyboard != nil {
					stateErr = errors.Join(stateErr, s.BindKeyboard(sent.ID))
				}
				if stateErr != nil {
					firstError = errcode.Internal.New(stateErr.Error())
					receipt.Error = firstError
				}
			}
		}
		receipts.Add(receipt)
	}

	// 3. 汇总已确认消息 ID、原始片段下标和首个错误；已发送但状态落盘失败计为部分成功。
	result, safe := receipts.Result(acceptedAt, nil)
	if safe != nil && result.Status == message.SendAccepted {
		result.Status = message.SendPartial
	}
	return result, safe
}

// replyExhausted 只接受明确的被动回复拒绝，5xx 即使带业务码也保留结果未知。
func replyExhausted(err error) bool {
	var rejection *client.APIError
	if !errors.As(err, &rejection) || rejection.Status >= http.StatusInternalServerError {
		return false
	}
	switch rejection.Code {
	case expiredMessageID, expiredReplyID, expiredEventID, replyLimitExceeded:
		return true
	}
	return false
}

// sendError 根据 QQ 响应、取消状态和消息请求是否发起分类错误，保留脱敏后的平台原文。
func sendError(c *client.Client, err error, attempted bool) (*errcode.Error, message.PartStatus) {
	var rejected *client.APIError
	code, status := errcode.Unavailable, message.PartUnknown
	if upstream := errcode.Of(err); upstream != 0 {
		code = upstream
	}
	if !attempted {
		status = message.PartRejected
	}
	if errors.As(err, &rejected) {
		// QQ 5xx 无法证明业务未执行，保留 UNKNOWN，4xx 或明确业务拒绝记 REJECTED。
		if rejected.Status < http.StatusInternalServerError {
			status = message.PartRejected
			code = errcode.FailedPrecondition
		}
		switch rejected.Status {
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

	return code.New(c.Safe(err).Error()), status
}

// directMedia 读取可直接上传的 Core 媒体，使 Core 没有公网地址时也能发送。超过直接上传上限时返回空字符串。
func (s *Sender) directMedia(ctx context.Context, source message.MediaSource) (string, error) {
	reader, err := s.mediaReader(ctx, source)
	if err != nil {
		return "", err
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(io.LimitReader(reader, directMediaMaxBytes+1))
	if err != nil || len(data) > directMediaMaxBytes {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

func (s *Sender) mediaURL(ctx context.Context, source message.MediaSource) (string, error) {
	if source.PlatformFile != "" {
		file, err := protocol.PlatformAttachment(s.Key, source.PlatformFile)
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
	address, _, err := s.Core.MediaURL(ctx, source.MediaRef, "")
	return address, err
}

// sendImage 流式上传频道图片，返回消息请求是否已发起及完整错误。
// out 非 nil 时接收 QQ JSON 响应；媒体与令牌准备失败时返回 false。
// 请求开始后的流读取错误保留为已尝试。
func (s *Sender) sendImage(ctx context.Context, path string, fields map[string]any, source message.MediaSource, out any) (bool, error) {
	// 1. 打开媒体并取得账号令牌，准备失败时关闭已打开的媒体。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, err := s.mediaReader(ctx, source)
	if err != nil {
		return false, err
	}
	token, err := s.Client.AccessToken(ctx)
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
	requestErr := s.Client.Request(ctx, http.MethodPost, s.Client.BaseURL+path, token, form.FormDataContentType(), input, out)

	// 3. 结束请求后取消媒体读取，等待写协程退出并保留所有错误。
	cancel() // 平台提前回应时打断源读取，再等待生产协程结束。
	closeErr := reader.Close()
	_ = input.CloseWithError(requestErr) // 平台提前拒绝时解除写协程的阻塞。
	writeErr := <-done
	return true, errors.Join(requestErr, writeErr, closeErr)
}
