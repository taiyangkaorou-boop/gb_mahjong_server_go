package ws

import pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"

// isUnauthenticatedAllowed 定义新连接在尚未绑定已登录 session 前
// 允许通过的最小启动白名单。
func isUnauthenticatedAllowed(env *pb.ClientEnvelope) bool {
	switch env.Payload.(type) {
	case *pb.ClientEnvelope_RegisterRequest,
		*pb.ClientEnvelope_LoginRequest,
		*pb.ClientEnvelope_AuthenticateSessionRequest:
		return true
	default:
		return false
	}
}
