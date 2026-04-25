package integration_test

import (
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestReconnectSnapshotAndHistoryFlow 验证重连快照恢复和战绩查询链路。
func TestReconnectSnapshotAndHistoryFlow(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	redis := testkit.StartRedis(t)
	server := testkit.StartRealtimeServer(t, db, redis.Addr)

	ownerClient := testkit.DialWS(t, server.WSURL)
	guestClient := testkit.DialWS(t, server.WSURL)
	ownerLogin := mustRegisterAndLogin(t, ownerClient, "reconnect-owner", "secret123")
	guestLogin := mustRegisterAndLogin(t, guestClient, "reconnect-guest", "secret123")

	createResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "reconnect-create-room",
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
		RequestId: "reconnect-join-room",
		Payload: &pb.ClientEnvelope_JoinRoomRequest{JoinRoomRequest: &pb.JoinRoomRequest{
			RoomId: roomID,
		}},
	})
	if joinResp.GetError() != nil {
		t.Fatalf("加入房间失败: %+v", joinResp.GetError())
	}
	for idx, client := range []*testkit.WSClient{ownerClient, guestClient} {
		resp := client.Request(t, &pb.ClientEnvelope{
			RequestId: "reconnect-ready-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
			Payload:   &pb.ClientEnvelope_ReadyRequest{ReadyRequest: &pb.ReadyRequest{RoomId: roomID}},
		})
		if resp.GetError() != nil {
			t.Fatalf("准备失败: %+v", resp.GetError())
		}
	}

	ownerStarted := mustReadUntil(t, ownerClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	guestStarted := mustReadUntil(t, guestClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	if ownerStarted.GetMatchStartedEvent().GetMatchSnapshot().GetCurrentTurnSeat() != 1 {
		t.Fatalf("开局当前轮座位不符合预期: %+v", ownerStarted.GetMatchStartedEvent())
	}
	if err := ownerClient.Close(); err != nil {
		t.Fatalf("关闭旧连接失败: %v", err)
	}
	time.Sleep(200 * time.Millisecond)

	reconnectedOwner := testkit.DialWS(t, server.WSURL)
	authResp := reconnectedOwner.Request(t, &pb.ClientEnvelope{
		RequestId: "reconnect-auth",
		Payload: &pb.ClientEnvelope_AuthenticateSessionRequest{AuthenticateSessionRequest: &pb.AuthenticateSessionRequest{
			SessionToken: ownerLogin.GetSessionToken(),
		}},
	})
	if authResp.GetError() != nil {
		t.Fatalf("重连后恢复登录态失败: %+v", authResp.GetError())
	}
	reconnectResp := reconnectedOwner.Request(t, &pb.ClientEnvelope{
		RequestId: "reconnect-snapshot",
		Payload:   &pb.ClientEnvelope_ReconnectSnapshotRequest{ReconnectSnapshotRequest: &pb.ReconnectSnapshotRequest{}},
	})
	if reconnectResp.GetError() != nil {
		t.Fatalf("重连快照请求失败: %+v", reconnectResp.GetError())
	}
	if reconnectResp.GetReconnectSnapshotResponse().GetRoomSnapshot().GetRoom().GetRoomId() != roomID {
		t.Fatalf("重连房间快照不符合预期: %+v", reconnectResp.GetReconnectSnapshotResponse())
	}
	matchSnapshot := reconnectResp.GetReconnectSnapshotResponse().GetMatchSnapshot()
	if matchSnapshot == nil || len(matchSnapshot.GetHandTiles()) == 0 || len(matchSnapshot.GetAvailableActions()) == 0 {
		t.Fatalf("重连后应恢复当前玩家手牌和动作窗口: %+v", matchSnapshot)
	}

	discardOption := matchSnapshot.GetAvailableActions()[0]
	discardResp := reconnectedOwner.Request(t, &pb.ClientEnvelope{
		RequestId: "reconnect-discard",
		Payload: &pb.ClientEnvelope_DiscardTileRequest{DiscardTileRequest: &pb.DiscardTileRequest{
			RoomId:   roomID,
			ActionId: discardOption.GetActionId(),
			Tile:     discardOption.GetTiles()[0],
		}},
	})
	if discardResp.GetError() != nil {
		t.Fatalf("重连后出牌失败: %+v", discardResp.GetError())
	}
	guestWindow := mustReadUntil(t, guestClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetActionWindowEvent() != nil
	})
	huOption := findActionOption(t, guestWindow.GetActionWindowEvent().GetOptions(), pb.ActionType_ACTION_TYPE_HU)
	claimResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "reconnect-claim-hu",
		Payload: &pb.ClientEnvelope_ClaimActionRequest{ClaimActionRequest: &pb.ClaimActionRequest{
			RoomId:     roomID,
			ActionId:   huOption.GetActionId(),
			ActionType: pb.ActionType_ACTION_TYPE_HU,
			Tiles:      huOption.GetTiles(),
		}},
	})
	if claimResp.GetError() != nil {
		t.Fatalf("胡牌声明失败: %+v", claimResp.GetError())
	}
	_ = guestStarted
	_ = mustReadUntil(t, reconnectedOwner, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetSettlementEvent() != nil
	})

	historyResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "history-list",
		Payload: &pb.ClientEnvelope_ListMatchHistoryRequest{ListMatchHistoryRequest: &pb.ListMatchHistoryRequest{
			Limit:  10,
			Offset: 0,
		}},
	})
	if historyResp.GetError() != nil {
		t.Fatalf("查询战绩失败: %+v", historyResp.GetError())
	}
	items := historyResp.GetListMatchHistoryResponse().GetItems()
	if len(items) == 0 {
		t.Fatal("打完一局后应至少返回一条战绩")
	}
	if items[0].GetFinalScore() == 0 {
		t.Fatalf("战绩项最终分数不应为 0: %+v", items[0])
	}

	detailResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "history-detail",
		Payload: &pb.ClientEnvelope_GetMatchDetailRequest{GetMatchDetailRequest: &pb.GetMatchDetailRequest{
			MatchId: items[0].GetMatchId(),
		}},
	})
	if detailResp.GetError() != nil {
		t.Fatalf("查询战绩详情失败: %+v", detailResp.GetError())
	}
	if len(detailResp.GetGetMatchDetailResponse().GetEvents()) < 5 {
		t.Fatalf("战绩详情事件链数量不符合预期: %+v", detailResp.GetGetMatchDetailResponse())
	}

	if guestLogin.GetUser().GetUserId() == 0 {
		t.Fatal("guest 登录用户 ID 不应为 0")
	}
}
