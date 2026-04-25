package ws

import "errors"

// var 块集中定义 WebSocket 传输层可预期的基础错误。
var (
	// errInvalidFrameType 表示客户端发送了非二进制 WebSocket 帧。
	errInvalidFrameType = errors.New("invalid websocket frame type")
	// errInvalidEnvelope 表示二进制帧无法反序列化为约定的 protobuf 封包。
	errInvalidEnvelope = errors.New("invalid protobuf envelope")
)
