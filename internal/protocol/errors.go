package protocol

const (
	// CloseUnknownOp 未知操作码。
	CloseUnknownOp = 4001
	// CloseDecodeError 载荷解码失败。
	CloseDecodeError = 4002
	// CloseAuthFailed 鉴权失败。
	CloseAuthFailed = 4004
	// CloseInvalidSession 会话失效。
	CloseInvalidSession = 4006
	// CloseInvalidSequence 序号失效。
	CloseInvalidSequence = 4007
	// CloseInvalidShard 分片参数无效。
	CloseInvalidShard = 4010
	// CloseDisallowedIntents 事件订阅权限不足。
	CloseDisallowedIntents = 4014
	// CloseResetFirst 重置会话区间下限。
	CloseResetFirst = 4900
	// CloseResetLast 重置会话区间上限。
	CloseResetLast = 4913
	// CloseFatalFirst 停止重连区间下限。
	CloseFatalFirst = 4914
	// CloseFatalLast 停止重连区间上限。
	CloseFatalLast = 4915
)

const (
	// ErrGatewayRateLimited 网关地址查询频率超限。
	ErrGatewayRateLimited = 40023001
	// ErrExpiredMessageID 消息标识过期。
	ErrExpiredMessageID = 40034005
	// ErrExpiredReplyID 回复标识过期。
	ErrExpiredReplyID = 40034036
	// ErrExpiredEventID 事件标识过期。
	ErrExpiredEventID = 40034026
	// ErrReplyLimitExceeded 被动回复次数超限。
	ErrReplyLimitExceeded = 40034128
)

// GatewayCloseAction 表示网关断开后的会话处理方式。
type GatewayCloseAction int

const (
	// ResumeSession 尝试恢复原会话。
	ResumeSession GatewayCloseAction = iota
	// ResetSession 清除游标并重新鉴权。
	ResetSession
	// StopGateway 停止重连。
	StopGateway
)

// ClassifyClose 按 QQ 关闭码决定会话处理方式。
func ClassifyClose(code int) GatewayCloseAction {
	switch {
	case code == CloseUnknownOp, code == CloseDecodeError, code == CloseAuthFailed,
		code >= CloseInvalidShard && code <= CloseDisallowedIntents,
		code >= CloseFatalFirst && code <= CloseFatalLast:
		return StopGateway
	case code == CloseInvalidSession, code == CloseInvalidSequence,
		code >= CloseResetFirst && code <= CloseResetLast:
		return ResetSession
	default:
		return ResumeSession
	}
}
