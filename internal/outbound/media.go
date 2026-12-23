package outbound

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

// coreReader 逐块消费本次发送的只读令牌，避免把文件整体装入内存。
type coreReader struct {
	core    adapter.Core
	ctx     context.Context
	token   string
	offset  uint64
	pending []byte
	eof     bool
}

func (r *coreReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(r.pending) == 0 {
		if r.eof {
			return 0, io.EOF
		}
		data, _, eof, err := r.core.ReadMedia(r.ctx, r.token, r.offset, protocol.MediaChunkBytes)
		if err != nil {
			return 0, err
		}
		if len(data) == 0 && !eof {
			return 0, io.ErrNoProgress
		}
		r.pending, r.eof = data, eof
		r.offset += uint64(len(data))
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	if n == 0 && r.eof {
		return 0, io.EOF
	}
	return n, nil
}

func (s *Sender) mediaReader(ctx context.Context, source message.MediaSource) (io.ReadCloser, error) {
	switch {
	case source.PlatformFile != "":
		file, err := protocol.PlatformAttachment(s.Key, source.PlatformFile)
		if err != nil {
			return nil, err
		}
		response, err := s.Client.Fetch(ctx, file.URL, "")
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			_ = response.Body.Close()
			return nil, fmt.Errorf("QQ platform media HTTP %d", response.StatusCode)
		}
		return response.Body, nil
	case source.MediaRef != "":
		return io.NopCloser(&coreReader{core: s.Core, ctx: ctx, token: source.MediaRef}), nil
	case source.InlineBase64 != "":
		return io.NopCloser(base64.NewDecoder(base64.StdEncoding, strings.NewReader(source.InlineBase64))), nil
	case source.HTTPSURL != "":
		response, err := s.Client.Fetch(ctx, source.HTTPSURL, "")
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			_ = response.Body.Close()
			return nil, fmt.Errorf("media download HTTP %d", response.StatusCode)
		}
		return response.Body, nil
	default:
		return nil, errors.New("media source has no Core token, HTTPS URL or base64 content")
	}
}
