package e2e_test

import (
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestMinimalMatch 验证四人建房到最小结算闭环的端到端流程。
func TestMinimalMatch(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	redis := testkit.StartRedis(t)
	server := testkit.StartRealtimeServer(t, db, redis.Addr)

	clients := []*testkit.WSClient{
		testkit.DialWS(t, server.WSURL),
		testkit.DialWS(t, server.WSURL),
		testkit.DialWS(t, server.WSURL),
		testkit.DialWS(t, server.WSURL),
	}
	for i, client := range clients {
		mustRegisterAndLogin(t, client, "e2e-match-"+time.Now().Add(time.Duration(i)).Format("150405.000000000"), "secret123")
	}

	createResp := clients[0].Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-create-room",
		Payload: &pb.ClientEnvelope_CreateRoomRequest{CreateRoomRequest: &pb.CreateRoomRequest{
			IsPublic:   true,
			MaxPlayers: 4,
		}},
	})
	if createResp.GetError() != nil {
		t.Fatalf("创建房间失败: %+v", createResp.GetError())
	}
	roomID := createResp.GetCreateRoomResponse().GetRoomSnapshot().GetRoom().GetRoomId()

	for idx := 1; idx < 4; idx++ {
		resp := clients[idx].Request(t, &pb.ClientEnvelope{
			RequestId: "e2e-join-room-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
			Payload: &pb.ClientEnvelope_JoinRoomRequest{JoinRoomRequest: &pb.JoinRoomRequest{
				RoomId: roomID,
			}},
		})
		if resp.GetError() != nil {
			t.Fatalf("玩家 %d 加入房间失败: %+v", idx+1, resp.GetError())
		}
	}

	for idx, client := range clients {
		resp := client.Request(t, &pb.ClientEnvelope{
			RequestId: "e2e-ready-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
			Payload:   &pb.ClientEnvelope_ReadyRequest{ReadyRequest: &pb.ReadyRequest{RoomId: roomID}},
		})
		if resp.GetError() != nil {
			t.Fatalf("玩家 %d 准备失败: %+v", idx+1, resp.GetError())
		}
	}

	started := mustReadUntil(t, clients[0], 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	for idx := 1; idx < 4; idx++ {
		_ = mustReadUntil(t, clients[idx], 5*time.Second, func(env *pb.ServerEnvelope) bool {
			return env.GetMatchStartedEvent() != nil
		})
	}

	action := started.GetMatchStartedEvent().GetMatchSnapshot().GetAvailableActions()[0]
	discardResp := clients[0].Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-discard",
		Payload: &pb.ClientEnvelope_DiscardTileRequest{DiscardTileRequest: &pb.DiscardTileRequest{
			RoomId:   roomID,
			ActionId: action.GetActionId(),
			Tile:     action.GetTiles()[0],
		}},
	})
	if discardResp.GetError() != nil {
		t.Fatalf("首轮出牌失败: %+v", discardResp.GetError())
	}

	window := mustReadUntil(t, clients[1], 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetActionWindowEvent() != nil
	})
	huOption := findActionOption(t, window.GetActionWindowEvent().GetOptions(), pb.ActionType_ACTION_TYPE_HU)
	claimResp := clients[1].Request(t, &pb.ClientEnvelope{
		RequestId: "e2e-claim-hu",
		Payload: &pb.ClientEnvelope_ClaimActionRequest{ClaimActionRequest: &pb.ClaimActionRequest{
			RoomId:     roomID,
			ActionId:   huOption.GetActionId(),
			ActionType: pb.ActionType_ACTION_TYPE_HU,
			Tiles:      huOption.GetTiles(),
		}},
	})
	if claimResp.GetError() != nil {
		t.Fatalf("HU 声明失败: %+v", claimResp.GetError())
	}

	settlement := mustReadUntil(t, clients[0], 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetSettlementEvent() != nil
	})
	if len(settlement.GetSettlementEvent().GetLines()) != 4 {
		t.Fatalf("最小结算结果不符合预期: %+v", settlement.GetSettlementEvent())
	}
}
