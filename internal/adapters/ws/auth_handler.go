package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

// handleRegister 处理未登录客户端的注册请求。
func (r *Router) handleRegister(ctx context.Context, env *pb.ClientEnvelope, req *pb.RegisterRequest) *pb.ServerEnvelope {
	user, err := r.authService.Register(ctx, authRegisterInput(req))
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_RegisterResponse{RegisterResponse: &pb.RegisterResponse{
			User: &pb.UserInfo{UserId: user.ID, Username: user.Username},
		}},
	}
}

// handleLogin 校验账号密码并把登录后的主体信息绑定到连接上。
func (r *Router) handleLogin(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.LoginRequest) *pb.ServerEnvelope {
	result, err := r.authService.Login(ctx, authLoginInput(conn, req))
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	conn.SetPrincipal(principalFromLogin(result))
	r.markOnline(ctx, result.User.ID)
	r.broadcaster.Register(result.User.ID, conn)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_LoginResponse{LoginResponse: &pb.LoginResponse{
			User:         &pb.UserInfo{UserId: result.User.ID, Username: result.User.Username},
			SessionToken: result.SessionToken,
			ExpiresAtMs:  result.ExpiresAt.UnixMilli(),
		}},
	}
}

// handleAuthenticateSession 用已有 session token 恢复连接的已登录状态。
func (r *Router) handleAuthenticateSession(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.AuthenticateSessionRequest) *pb.ServerEnvelope {
	principal, err := r.authService.AuthenticateSession(ctx, req.GetSessionToken())
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	conn.SetPrincipal(principal)
	r.markOnline(ctx, principal.UserID)
	r.broadcaster.Register(principal.UserID, conn)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_AuthenticateSessionResponse{AuthenticateSessionResponse: &pb.AuthenticateSessionResponse{
			User:        &pb.UserInfo{UserId: principal.UserID, Username: principal.Username},
			ExpiresAtMs: principal.ExpiresAt.UnixMilli(),
		}},
	}
}

// handleLogout 撤销当前连接绑定的 session，并清空本地主体信息。
func (r *Router) handleLogout(ctx context.Context, conn *Conn, env *pb.ClientEnvelope) *pb.ServerEnvelope {
	principal, _ := connPrincipal(conn)
	if err := r.authService.Logout(ctx, conn.SessionToken()); err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.markOffline(ctx, principal.UserID)
	r.broadcaster.Unregister(principal.UserID, conn)
	conn.ClearPrincipal()
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload:    &pb.ServerEnvelope_LogoutResponse{LogoutResponse: &pb.LogoutResponse{}},
	}
}
