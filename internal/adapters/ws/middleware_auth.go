package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
)

// ensureAuthenticated 对需要登录态的消息做最小鉴权前置检查。
func (r *Router) ensureAuthenticated(ctx context.Context, conn *Conn, env *pb.ClientEnvelope) error {
	if isUnauthenticatedAllowed(env) {
		return nil
	}
	token := conn.SessionToken()
	if token == "" {
		return auth.ErrUnauthorized
	}
	principal, err := r.authService.AuthenticateSession(ctx, token)
	if err != nil {
		conn.ClearPrincipal()
		return err
	}
	conn.SetPrincipal(principal)
	return nil
}
