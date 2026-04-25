package e2e_test

import (
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestIllegalAction 验证 M5 阶段非法动作仍会返回稳定的协议错误码。
func TestIllegalAction(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	redis := testkit.StartRedis(t)
	server := testkit.StartRealtimeServer(t, db, redis.Addr)

	ownerClient := testkit.DialWS(t, server.WSURL)
	guestClient := testkit.DialWS(t, server.WSURL)
	mustRegisterAndLogin(t, ownerClient, "e2e-illegal-owner", "secret123")
	mustRegisterAndLogin(t, guestClient, "e2e-illegal-guest", "secret123")

	createResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-illegal-create",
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
		RequestId: "e2e-illegal-join",
		Payload:   &pb.ClientEnvelope_JoinRoomRequest{JoinRoomRequest: &pb.JoinRoomRequest{RoomId: roomID}},
	})
	if joinResp.GetError() != nil {
		t.Fatalf("加入房间失败: %+v", joinResp.GetError())
	}
	for idx, client := range []*testkit.WSClient{ownerClient, guestClient} {
		resp := client.Request(t, &pb.ClientEnvelope{
			RequestId: "e2e-illegal-ready-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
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

	invalidResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-illegal-claim",
		Payload: &pb.ClientEnvelope_ClaimActionRequest{ClaimActionRequest: &pb.ClaimActionRequest{
			RoomId:     roomID,
			ActionId:   "invalid-action-id",
			ActionType: pb.ActionType_ACTION_TYPE_PENG,
		}},
	})
	if invalidResp.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ACTION {
		t.Fatalf("非法动作应返回 INVALID_ACTION，实际为: %+v", invalidResp.GetError())
	}
}
