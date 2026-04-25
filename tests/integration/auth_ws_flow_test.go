package integration_test

import (
	"testing"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestAuthWebSocketFlow 验证注册、登录、恢复 session 与登出的最小 WebSocket 闭环。
func TestAuthWebSocketFlow(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)

	server := testkit.StartAuthServer(t, db)
	firstClient := testkit.DialWS(t, server.WSURL)

	unauthorized := firstClient.Request(t, &pb.ClientEnvelope{
		RequestId: "unauthorized-1",
		Payload: &pb.ClientEnvelope_ListRoomsRequest{
			ListRoomsRequest: &pb.ListRoomsRequest{Limit: 10},
		},
	})
	if unauthorized.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAUTHORIZED {
		t.Fatalf("未鉴权请求应返回 UNAUTHORIZED，实际为: %+v", unauthorized.GetError())
	}

	registerResp := firstClient.Request(t, &pb.ClientEnvelope{
		RequestId: "register-1",
		Payload: &pb.ClientEnvelope_RegisterRequest{RegisterRequest: &pb.RegisterRequest{
			Username: "ws-alice",
			Password: "secret123",
		}},
	})
	if registerResp.GetError() != nil {
		t.Fatalf("注册不应返回错误: %+v", registerResp.GetError())
	}
	if registerResp.GetRegisterResponse().GetUser().GetUsername() != "ws-alice" {
		t.Fatalf("注册返回用户名不符合预期: %+v", registerResp.GetRegisterResponse())
	}

	loginResp := firstClient.Request(t, &pb.ClientEnvelope{
		RequestId: "login-1",
		Payload: &pb.ClientEnvelope_LoginRequest{LoginRequest: &pb.LoginRequest{
			Username:  "ws-alice",
			Password:  "secret123",
			ClientIp:  "spoofed-client-ip",
			UserAgent: "spoofed-user-agent",
		}},
	})
	if loginResp.GetError() != nil {
		t.Fatalf("登录不应返回错误: %+v", loginResp.GetError())
	}
	token := loginResp.GetLoginResponse().GetSessionToken()
	if token == "" {
		t.Fatal("登录后应返回 session token")
	}

	secondClient := testkit.DialWS(t, server.WSURL)
	authResp := secondClient.Request(t, &pb.ClientEnvelope{
		RequestId: "auth-1",
		Payload: &pb.ClientEnvelope_AuthenticateSessionRequest{AuthenticateSessionRequest: &pb.AuthenticateSessionRequest{
			SessionToken: token,
		}},
	})
	if authResp.GetError() != nil {
		t.Fatalf("恢复 session 不应返回错误: %+v", authResp.GetError())
	}
	if authResp.GetAuthenticateSessionResponse().GetUser().GetUsername() != "ws-alice" {
		t.Fatalf("恢复 session 返回的用户名不符合预期: %+v", authResp.GetAuthenticateSessionResponse())
	}

	logoutResp := secondClient.Request(t, &pb.ClientEnvelope{
		RequestId: "logout-1",
		Payload:   &pb.ClientEnvelope_LogoutRequest{LogoutRequest: &pb.LogoutRequest{}},
	})
	if logoutResp.GetError() != nil {
		t.Fatalf("登出不应返回错误: %+v", logoutResp.GetError())
	}

	thirdClient := testkit.DialWS(t, server.WSURL)
	reAuthResp := thirdClient.Request(t, &pb.ClientEnvelope{
		RequestId: "auth-2",
		Payload: &pb.ClientEnvelope_AuthenticateSessionRequest{AuthenticateSessionRequest: &pb.AuthenticateSessionRequest{
			SessionToken: token,
		}},
	})
	if reAuthResp.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAUTHORIZED {
		t.Fatalf("已登出的 token 应返回 UNAUTHORIZED，实际为: %+v", reAuthResp.GetError())
	}

	invalidResp := thirdClient.Request(t, &pb.ClientEnvelope{
		RequestId: "auth-3",
		Payload: &pb.ClientEnvelope_AuthenticateSessionRequest{AuthenticateSessionRequest: &pb.AuthenticateSessionRequest{
			SessionToken: "invalid-token",
		}},
	})
	if invalidResp.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAUTHORIZED {
		t.Fatalf("非法 token 应返回 UNAUTHORIZED，实际为: %+v", invalidResp.GetError())
	}
}
