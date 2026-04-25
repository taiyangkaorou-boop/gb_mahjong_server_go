package e2e_test

import (
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// mustRegisterAndLogin 走一遍真实 WebSocket 注册与登录流程。
func mustRegisterAndLogin(t *testing.T, client *testkit.WSClient, username, password string) *pb.LoginResponse {
	t.Helper()
	registerResp := client.Request(t, &pb.ClientEnvelope{
		RequestId: "register-" + username,
		Payload: &pb.ClientEnvelope_RegisterRequest{RegisterRequest: &pb.RegisterRequest{
			Username: username,
			Password: password,
		}},
	})
	if registerResp.GetError() != nil {
		t.Fatalf("注册失败: %+v", registerResp.GetError())
	}

	loginResp := client.Request(t, &pb.ClientEnvelope{
		RequestId: "login-" + username,
		Payload: &pb.ClientEnvelope_LoginRequest{LoginRequest: &pb.LoginRequest{
			Username: username,
			Password: password,
		}},
	})
	if loginResp.GetError() != nil {
		t.Fatalf("登录失败: %+v", loginResp.GetError())
	}
	return loginResp.GetLoginResponse()
}

// mustReadUntil 持续读取服务端事件，直到命中目标封包。
func mustReadUntil(t *testing.T, client *testkit.WSClient, timeout time.Duration, match func(*pb.ServerEnvelope) bool) *pb.ServerEnvelope {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		env := client.ReadWithTimeout(t, time.Until(deadline))
		if match(env) {
			return env
		}
	}
	t.Fatal("在限定时间内未读到目标 E2E 事件")
	return nil
}

// findActionOption 从动作窗口中找到指定动作选项。
func findActionOption(t *testing.T, options []*pb.ActionOption, actionType pb.ActionType) *pb.ActionOption {
	t.Helper()
	for _, option := range options {
		if option.GetActionType() == actionType {
			return option
		}
	}
	t.Fatalf("未找到动作 %s，对应窗口为: %+v", actionType, options)
	return nil
}
