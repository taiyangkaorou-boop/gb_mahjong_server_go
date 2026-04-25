package e2e_test

import (
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestReconnect 验证断线后可以通过重连快照恢复房间与当前手牌上下文。
func TestReconnect(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	redis := testkit.StartRedis(t)
	server := testkit.StartRealtimeServer(t, db, redis.Addr)

	ownerClient := testkit.DialWS(t, server.WSURL)
	guestClient := testkit.DialWS(t, server.WSURL)
	ownerLogin := mustRegisterAndLogin(t, ownerClient, "e2e-reconnect-owner", "secret123")
	mustRegisterAndLogin(t, guestClient, "e2e-reconnect-guest", "secret123")

	createResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-reconnect-create",
		Payload: &pb.ClientEnvelope_CreateRoomRequest{CreateRoomRequest: &pb.CreateRoomRequest{
			IsPublic:   true,
			MaxPlayers: 2,
		}},
	})
	if createResp.GetError() != nil {
		t.Fatalf("创建房间失败: %+v", createResp.GetError())
	}
	roomID := createResp.GetCreateRoomResponse().GetRoomSnapshot().GetRoom().GetRoomId()

	joinResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-reconnect-join",
		Payload:   &pb.ClientEnvelope_JoinRoomRequest{JoinRoomRequest: &pb.JoinRoomRequest{RoomId: roomID}},
	})
	if joinResp.GetError() != nil {
		t.Fatalf("加入房间失败: %+v", joinResp.GetError())
	}
	for idx, client := range []*testkit.WSClient{ownerClient, guestClient} {
		resp := client.Request(t, &pb.ClientEnvelope{
			RequestId: "e2e-reconnect-ready-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
			Payload:   &pb.ClientEnvelope_ReadyRequest{ReadyRequest: &pb.ReadyRequest{RoomId: roomID}},
		})
		if resp.GetError() != nil {
			t.Fatalf("准备失败: %+v", resp.GetError())
		}
	}

	_ = mustReadUntil(t, ownerClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	_ = mustReadUntil(t, guestClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})

	if err := ownerClient.Close(); err != nil {
		t.Fatalf("主动断开旧连接失败: %v", err)
	}
	time.Sleep(200 * time.Millisecond)

	reconnectedOwner := testkit.DialWS(t, server.WSURL)
	authResp := reconnectedOwner.Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-reconnect-auth",
		Payload: &pb.ClientEnvelope_AuthenticateSessionRequest{AuthenticateSessionRequest: &pb.AuthenticateSessionRequest{
			SessionToken: ownerLogin.GetSessionToken(),
		}},
	})
	if authResp.GetError() != nil {
		t.Fatalf("重连后恢复登录态失败: %+v", authResp.GetError())
	}

	reconnectResp := reconnectedOwner.Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-reconnect-snapshot",
		Payload:   &pb.ClientEnvelope_ReconnectSnapshotRequest{ReconnectSnapshotRequest: &pb.ReconnectSnapshotRequest{}},
	})
	if reconnectResp.GetError() != nil {
		t.Fatalf("重连快照请求失败: %+v", reconnectResp.GetError())
	}
	if reconnectResp.GetReconnectSnapshotResponse().GetRoomSnapshot().GetRoom().GetRoomId() != roomID {
		t.Fatalf("重连房间快照不符合预期: %+v", reconnectResp.GetReconnectSnapshotResponse())
	}
	if reconnectResp.GetReconnectSnapshotResponse().GetMatchSnapshot() == nil {
		t.Fatal("重连后应恢复当前对局快照")
	}
}
