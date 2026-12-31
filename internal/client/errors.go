package client

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/AlonaBot/alonabot-adapter-qq/internal/protocol"
)

// APIError 保留 QQ 原始错误体与 trace，发送层据此区分明确拒绝与结果未知。
type APIError struct {
	Status      int
	Code        int
	Body, Trace string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("QQ API HTTP %d code %d trace %s: %s", e.Status, e.Code, e.Trace, e.Body)
}

// Rejection 提取明确拒绝的响应。5xx 响应仍可能已执行请求。
func Rejection(err error) (*APIError, bool) {
	e, ok := errors.AsType[*APIError](err)
	return e, ok && e.Status < http.StatusInternalServerError
}

// GatewayRateLimited 标识网关地址查询限流。
func GatewayRateLimited(err error) bool {
	e, ok := Rejection(err)
	return ok && e.Status == http.StatusBadRequest && e.Code == protocol.ErrGatewayRateLimited
}

// ReplyExhausted 标识失效或超出次数限制的被动回复凭据。
func ReplyExhausted(err error) bool {
	e, ok := Rejection(err)
	if !ok {
		return false
	}
	switch e.Code {
	case protocol.ErrExpiredMessageID, protocol.ErrExpiredReplyID, protocol.ErrExpiredEventID, protocol.ErrReplyLimitExceeded:
		return true
	}
	return false
}

// GatewayRejected 标识重试无法恢复的网关请求错误。401 可刷新令牌，429 可稍后重试。
func GatewayRejected(err error) bool {
	e, ok := Rejection(err)
	return ok && e.Status >= http.StatusBadRequest && e.Status != http.StatusUnauthorized && e.Status != http.StatusTooManyRequests
}
