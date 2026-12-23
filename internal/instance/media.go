package instance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

// ReadPlatformFile 验证平台文件句柄，按范围读取 QQ 附件，返回数据、下一偏移量和结束标记。
func (i *instance) ReadPlatformFile(ctx context.Context, fileID string, offset uint64, length uint32) (data []byte, next uint64, eof bool, err error) {
	// 1. 验证读取长度和附件句柄后请求对应范围。
	ctx, finish, err := i.operation(ctx)
	if err != nil {
		return nil, offset, false, err
	}
	defer finish()
	if length == 0 || length > protocol.MediaChunkBytes {
		return nil, offset, false, errors.New("media length must be between 1 and 1048576 bytes")
	}
	file, err := protocol.PlatformAttachment(i.key, fileID)
	if err != nil {
		return nil, offset, false, err
	}
	response, err := i.client.Fetch(ctx, file.URL, fmt.Sprintf("bytes=%d-%d", offset, offset+uint64(length)-1))
	if err != nil {
		return nil, offset, false, err
	}
	defer func() { _ = response.Body.Close() }()

	// 2. 部分响应按文件总长判断结束，完整响应多读一个字节探测剩余内容。
	switch response.StatusCode {
	case http.StatusRequestedRangeNotSatisfiable:
		return nil, offset, true, nil
	case http.StatusPartialContent:
		span, tail, ok := strings.Cut(response.Header.Get("Content-Range"), "/")
		if !ok {
			return nil, offset, false, errors.New("QQ attachment response has no Content-Range total")
		}
		total, err := strconv.ParseUint(tail, 10, 64)
		if err != nil {
			return nil, offset, false, fmt.Errorf("parse QQ attachment length: %w", err)
		}
		var start, end uint64
		if _, err := fmt.Sscanf(span, "bytes %d-%d", &start, &end); err != nil || start != offset || end < start || end >= total || span != fmt.Sprintf("bytes %d-%d", start, end) {
			return nil, offset, false, fmt.Errorf("invalid QQ attachment Content-Range %q for offset %d", span+"/"+tail, offset)
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, int64(length)))
		if err != nil {
			return nil, offset, false, err
		}
		next := offset + uint64(len(data))
		return data, next, next >= total, nil
	case http.StatusOK:
		if offset > math.MaxInt64 {
			return nil, offset, true, nil
		}
		if _, err := io.CopyN(io.Discard, response.Body, int64(offset)); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, offset, true, nil
			}
			return nil, offset, false, err
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, int64(length)+1))
		if err != nil {
			return nil, offset, false, err
		}
		eof := len(data) <= int(length)
		if !eof {
			data = data[:length]
		}
		return data, offset + uint64(len(data)), eof, nil
	default:
		return nil, offset, false, fmt.Errorf("QQ attachment HTTP %d", response.StatusCode)
	}
}
