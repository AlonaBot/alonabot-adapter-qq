package instance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

// ReadPlatformFile 验证平台文件句柄，按 SDK 请求的范围读取 QQ 附件。
func (i *instance) ReadPlatformFile(ctx context.Context, fileID string, offset uint64, length uint32) ([]byte, uint64, bool, error) {
	ctx, finish, err := i.operation(ctx)
	if err != nil {
		return nil, 0, false, err
	}
	defer finish()
	if length == 0 || length > protocol.MediaChunkBytes {
		return nil, 0, false, errors.New("media length must be between 1 and 1048576 bytes")
	}
	file, err := protocol.PlatformAttachment(i.key, fileID)
	if err != nil {
		return nil, 0, false, err
	}
	response, err := i.client.Fetch(ctx, file.URL, fmt.Sprintf("bytes=%d-%d", offset, offset+uint64(length)-1))
	if err != nil {
		return nil, 0, false, err
	}
	defer func() { _ = response.Body.Close() }()
	total := file.Size
	switch response.StatusCode {
	case http.StatusPartialContent:
		_, tail, ok := strings.Cut(response.Header.Get("Content-Range"), "/")
		if !ok {
			return nil, 0, false, errors.New("QQ attachment response has no Content-Range total")
		}
		total, err = strconv.ParseUint(tail, 10, 64)
		if err != nil {
			return nil, 0, false, fmt.Errorf("parse QQ attachment length: %w", err)
		}
	case http.StatusOK:
		if response.ContentLength >= 0 {
			total = uint64(response.ContentLength)
		}
		if offset > 0 {
			if _, err := io.CopyN(io.Discard, response.Body, int64(offset)); err != nil {
				if errors.Is(err, io.EOF) {
					return nil, total, true, nil
				}
				return nil, 0, false, err
			}
		}
	default:
		return nil, 0, false, fmt.Errorf("QQ attachment HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, int64(length)))
	if err != nil {
		return nil, 0, false, err
	}
	eof := len(data) < int(length) || (total > 0 && offset+uint64(len(data)) >= total)
	return data, total, eof, nil
}
