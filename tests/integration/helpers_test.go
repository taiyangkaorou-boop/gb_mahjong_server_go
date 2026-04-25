package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// mustCreateUser 通过真实仓储预置一个用户，供集成测试构造前置数据。
func mustCreateUser(t *testing.T, db *sql.DB, username string) auth.User {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	user, err := postgres.NewUserRepository(db).Create(context.Background(), auth.User{
		Username:     username,
		PasswordHash: "hash:" + username,
		Status:       auth.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return user
}

// mustRegisterAndLogin 走一遍真实 WebSocket 注册和登录流程，并返回登录响应。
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

// mustReadUntil 持续读取事件，直到满足断言函数，便于测试广播型 WebSocket 事件。
func mustReadUntil(t *testing.T, client *testkit.WSClient, timeout time.Duration, match func(*pb.ServerEnvelope) bool) *pb.ServerEnvelope {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		env := client.ReadWithTimeout(t, remaining)
		if match(env) {
			return env
		}
	}
	t.Fatal("在限定时间内未读到目标 WebSocket 事件")
	return nil
}
