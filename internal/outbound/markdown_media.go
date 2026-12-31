package outbound

import (
	"bufio"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/client"
)

// markdownImageMaxBytes Markdown 单图上传大小上限。
const markdownImageMaxBytes = 10 << 20

// markdownImage 读取真实尺寸，将 Core 或内联图片上传为 QQ 素材，公网图片保留原地址。
func (s *Sender) markdownImage(ctx context.Context, source message.MediaSource) (address string, dimensions image.Config, imageID string, prepareErr error) {
	reader, err := s.mediaReader(ctx, source)
	if err != nil {
		return "", dimensions, "", err
	}
	defer func() { prepareErr = errors.Join(prepareErr, reader.Close()) }()
	if source.MediaRef == "" && source.InlineBase64 == "" {
		address, err = s.mediaURL(ctx, source)
		if err != nil {
			return "", dimensions, "", err
		}
		dimensions, _, err = markdownImageConfig(reader)
		if err != nil {
			return "", dimensions, "", fmt.Errorf("read QQ Markdown image dimensions: %w", err)
		}
		return address, dimensions, "", nil
	}

	// 1. 顺序读取一次媒体，计算平台要求的 MD5、SHA1，并保存本次上传的临时文件。
	file, err := os.CreateTemp(s.Directory, "markdown-image-*")
	if err != nil {
		return "", dimensions, "", err
	}
	defer func() { prepareErr = errors.Join(prepareErr, file.Close(), os.Remove(file.Name())) }()
	md5Hash, sha1Hash := md5.New(), sha1.New()
	size, err := io.Copy(io.MultiWriter(file, md5Hash, sha1Hash), io.LimitReader(reader, markdownImageMaxBytes+1))
	if err != nil {
		return "", dimensions, "", fmt.Errorf("read QQ Markdown image: %w", err)
	}
	if size > markdownImageMaxBytes {
		return "", dimensions, "", errcode.Unsupported.New("QQ Markdown image exceeds 10 MiB")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", dimensions, "", err
	}
	var format string
	dimensions, format, err = markdownImageConfig(file)
	if err != nil {
		return "", dimensions, "", fmt.Errorf("read QQ Markdown image dimensions: %w", err)
	}
	contentType := "image/" + format
	checksum := fmt.Sprintf("%x", md5Hash.Sum(nil))

	// 2. 按官方 prepare → PUT → complete 流程上传，预签名请求不携带 QQ 凭据。
	var prepared struct {
		UploadID string `json:"upload_id"`
		URL      string `json:"presigned_url"`
	}
	err = s.Client.Call(ctx, http.MethodPost, "/v2/media-images/prepare", map[string]any{"file_name": "image." + format, "file_size": size, "content_type": contentType, "md5": checksum, "sha1": fmt.Sprintf("%x", sha1Hash.Sum(nil))}, &prepared)
	if err != nil {
		return "", dimensions, "", err
	}
	uploadURL, err := url.Parse(prepared.URL)
	if err != nil || uploadURL.Scheme != "https" || uploadURL.Host == "" || uploadURL.User != nil || prepared.UploadID == "" {
		return "", dimensions, "", errors.New("invalid QQ Markdown image upload response")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", dimensions, "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, prepared.URL, io.LimitReader(file, size))
	if err != nil {
		return "", dimensions, "", err
	}
	request.ContentLength = size
	request.Header.Set("Content-Type", contentType)
	response, err := s.Client.HTTP.Do(request)
	if err != nil {
		var addressError *url.Error
		if errors.As(err, &addressError) {
			err = addressError.Err
		}
		return "", dimensions, "", fmt.Errorf("upload QQ Markdown image: %w", err)
	}
	body, readErr := io.ReadAll(response.Body)
	if err := errors.Join(readErr, response.Body.Close()); err != nil {
		return "", dimensions, "", err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", dimensions, "", &client.APIError{Status: response.StatusCode, Body: string(body), Trace: response.Header.Get("X-Cos-Request-Id")}
	}
	if strings.Trim(response.Header.Get("ETag"), "\"") != checksum {
		return "", dimensions, "", errors.New("QQ Markdown image upload ETag differs from MD5")
	}
	var completed struct {
		ID  string `json:"image_id"`
		URL string `json:"url"`
	}
	err = s.Client.Call(ctx, http.MethodPost, "/v2/media-images/complete", map[string]string{"upload_id": prepared.UploadID, "md5": checksum}, &completed)
	if err != nil {
		return "", dimensions, "", err
	}
	if completed.ID == "" || !strings.HasPrefix(completed.URL, "qqbot-media://image/v1/") {
		return "", dimensions, completed.ID, errors.New("invalid QQ Markdown image reference response")
	}
	return completed.URL, dimensions, completed.ID, nil
}

// markdownImageConfig 读取标准图片尺寸；WebP 使用 QQ 官方允许的省略尺寸语法。
func markdownImageConfig(reader io.Reader) (image.Config, string, error) {
	buffered := bufio.NewReader(reader)
	// sniffBytes HTTP 内容类型检测字节上限。
	const sniffBytes = 512
	header, err := buffered.Peek(sniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return image.Config{}, "", err
	}
	if http.DetectContentType(header) == "image/webp" {
		return image.Config{}, "webp", nil
	}
	return image.DecodeConfig(buffered)
}

// cleanupMarkdownImages 释放本次上传的素材配额；投递结果未知时保留素材并记录待处理标识。
func (s *Sender) cleanupMarkdownImages(ctx context.Context, media []preparedMedia, result *message.SendResult) {
	for index, prepared := range media {
		for _, id := range prepared.imageIDs {
			if result.PartResults[index].Status == message.PartUnknown {
				slog.Warn("QQ Markdown image was retained because message delivery is unknown", "instance_id", s.InstanceID, "image_id", id)
				continue
			}
			if err := s.Client.Call(ctx, http.MethodDelete, "/v2/media-images/"+pathID(id)+"/delete", nil, nil); err != nil {
				slog.Warn("QQ Markdown image cleanup failed", "instance_id", s.InstanceID, "image_id", id, "error", s.Client.Safe(err))
			}
		}
	}
}
