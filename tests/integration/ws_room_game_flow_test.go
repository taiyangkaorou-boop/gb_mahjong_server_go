package integration_test

import (
	"testing"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestWebSocketRoomGameFlow 验证 M4 最小对局闭环与非法动作返回码。
func TestWebSocketRoomGameFlow(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	redis := testkit.StartRedis(t)
	server := testkit.StartRealtimeServer(t, db, redis.Addr)

	ownerClient := testkit.DialWS(t, server.WSURL)
	secondClient := testkit.DialWS(t, server.WSURL)
	thirdClient := testkit.DialWS(t, server.WSURL)
	fourthClient := testkit.DialWS(t, server.WSURL)

	ownerLogin := mustRegisterAndLogin(t, ownerClient, "game-owner", "secret123")
	secondLogin := mustRegisterAndLogin(t, secondClient, "game-second", "secret123")
	thirdLogin := mustRegisterAndLogin(t, thirdClient, "game-third", "secret123")
	_ = mustRegisterAndLogin(t, fourthClient, "game-fourth", "secret123")

	createResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "game-create-room",
		Payload: &pb.ClientEnvelope_CreateRoomRequest{CreateRoomRequest: &pb.CreateRoomRequest{
			IsPublic:   true,
			MaxPlayers: 4,
		}},
	})
	if createResp.GetError() != nil {
		t.Fatalf("创建房间失败: %+v", createResp.GetError())
	}
	roomID := createResp.GetCreateRoomResponse().GetRoomSnapshot().GetRoom().GetRoomId()

	for idx, client := range []*testkit.WSClient{secondClient, thirdClient, fourthClient} {
		resp := client.Request(t, &pb.ClientEnvelope{
			RequestId: "join-room-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
			Payload: &pb.ClientEnvelope_JoinRoomRequest{JoinRoomRequest: &pb.JoinRoomRequest{
				RoomId: roomID,
			}},
		})
		if resp.GetError() != nil {
			t.Fatalf("第 %d 个玩家 JoinRoom 失败: %+v", idx+2, resp.GetError())
		}
	}

	for idx, client := range []*testkit.WSClient{ownerClient, secondClient, thirdClient, fourthClient} {
		resp := client.Request(t, &pb.ClientEnvelope{
			RequestId: "ready-room-" + time.Now().Add(time.Duration(idx)).Format("150405.000000000"),
			Payload:   &pb.ClientEnvelope_ReadyRequest{ReadyRequest: &pb.ReadyRequest{RoomId: roomID}},
		})
		if resp.GetError() != nil {
			t.Fatalf("第 %d 个玩家 Ready 失败: %+v", idx+1, resp.GetError())
		}
	}

	ownerMatchStarted := mustReadUntil(t, ownerClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	secondMatchStarted := mustReadUntil(t, secondClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	thirdMatchStarted := mustReadUntil(t, thirdClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
	_ = mustReadUntil(t, fourthClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})

	if ownerMatchStarted.GetMatchStartedEvent().GetMatchSnapshot().GetCurrentTurnSeat() != 1 {
		t.Fatalf("M4 固定应由 1 号座位先手，实际为: %+v", ownerMatchStarted.GetMatchStartedEvent())
	}
	if secondMatchStarted.GetMatchStartedEvent().GetMatchSnapshot().GetPlayers()[1].GetUserId() != secondLogin.GetUser().GetUserId() {
		t.Fatalf("第二位玩家的对局快照座位信息不符合预期: %+v", secondMatchStarted.GetMatchStartedEvent())
	}
	if thirdMatchStarted.GetMatchStartedEvent().GetMatchSnapshot().GetPlayers()[2].GetUserId() != thirdLogin.GetUser().GetUserId() {
		t.Fatalf("第三位玩家的对局快照座位信息不符合预期: %+v", thirdMatchStarted.GetMatchStartedEvent())
	}

	ownerActions := ownerMatchStarted.GetMatchStartedEvent().GetMatchSnapshot().GetAvailableActions()
	if len(ownerActions) != 1 || len(ownerActions[0].GetTiles()) == 0 {
		t.Fatalf("庄家开局后应拿到一次出牌动作: %+v", ownerActions)
	}
	discardAction := ownerActions[0]
	discardTile := discardAction.GetTiles()[0]

	discardResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "discard-tile",
		Payload: &pb.ClientEnvelope_DiscardTileRequest{DiscardTileRequest: &pb.DiscardTileRequest{
			RoomId:   roomID,
			ActionId: discardAction.GetActionId(),
			Tile:     discardTile,
		}},
	})
	if discardResp.GetError() != nil {
		t.Fatalf("出牌失败: %+v", discardResp.GetError())
	}

	_ = mustReadUntil(t, ownerClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetTileDiscardedEvent() != nil
	})
	secondWindow := mustReadUntil(t, secondClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetActionWindowEvent() != nil
	})
	thirdWindow := mustReadUntil(t, thirdClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetActionWindowEvent() != nil
	})

	invalidResp := thirdClient.Request(t, &pb.ClientEnvelope{
		RequestId: "invalid-claim",
		Payload: &pb.ClientEnvelope_ClaimActionRequest{ClaimActionRequest: &pb.ClaimActionRequest{
			RoomId:     roomID,
			ActionId:   thirdWindow.GetActionWindowEvent().GetOptions()[0].GetActionId(),
			ActionType: pb.ActionType_ACTION_TYPE_PENG,
			Tiles:      []*pb.Tile{discardTile},
		}},
	})
	if invalidResp.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ACTION {
		t.Fatalf("非法动作应返回 INVALID_ACTION，实际为: %+v", invalidResp.GetError())
	}

	huOption := findActionOption(t, secondWindow.GetActionWindowEvent().GetOptions(), pb.ActionType_ACTION_TYPE_HU)
	claimResp := secondClient.Request(t, &pb.ClientEnvelope{
		RequestId: "claim-hu",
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

	settlement := mustReadUntil(t, ownerClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetSettlementEvent() != nil
	})
	if len(settlement.GetSettlementEvent().GetLines()) != 4 {
		t.Fatalf("结算事件应包含 4 个玩家: %+v", settlement.GetSettlementEvent())
	}
	roomDissolved := mustReadUntil(t, ownerClient, 5*time.Second, func(env *pb.ServerEnvelope) bool {
		return env.GetRoomDissolvedEvent() != nil
	})
	if roomDissolved.GetRoomDissolvedEvent().GetRoomId() != roomID {
		t.Fatalf("解散事件 room_id 不符合预期: %+v", roomDissolved.GetRoomDissolvedEvent())
	}

	var matchID int64
	var state string
	if err := db.QueryRow(`SELECT id, state FROM matches ORDER BY id DESC LIMIT 1`).Scan(&matchID, &state); err != nil {
		t.Fatalf("查询 matches 失败: %v", err)
	}
	if state != "FINISHED" {
		t.Fatalf("对局结束后 matches.state 应为 FINISHED，实际为: %s", state)
	}

	var playerCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM match_players WHERE match_id = $1`, matchID).Scan(&playerCount); err != nil {
		t.Fatalf("查询 match_players 数量失败: %v", err)
	}
	if playerCount != 4 {
		t.Fatalf("match_players 应写入 4 名玩家，实际为: %d", playerCount)
	}

	rows, err := db.Query(`SELECT event_type FROM match_events WHERE match_id = $1 ORDER BY seq`, matchID)
	if err != nil {
		t.Fatalf("查询 match_events 失败: %v", err)
	}
	defer rows.Close()

	var eventTypes []string
	for rows.Next() {
		var eventType string
		if err := rows.Scan(&eventType); err != nil {
			t.Fatalf("扫描 match_events 失败: %v", err)
		}
		eventTypes = append(eventTypes, eventType)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("遍历 match_events 失败: %v", err)
	}
	expected := []string{
		"game.match_started",
		"game.action_window_opened",
		"game.tile_discarded",
		"game.action_window_opened",
		"game.settlement_completed",
	}
	if len(eventTypes) != len(expected) {
		t.Fatalf("match_events 数量不符合预期: %+v", eventTypes)
	}
	for i := range expected {
		if eventTypes[i] != expected[i] {
			t.Fatalf("match_events 顺序不符合预期: %+v", eventTypes)
		}
	}

	if ownerLogin.GetUser().GetUserId() == 0 {
		t.Fatal("owner 登录用户 ID 不应为 0")
	}
}

// findActionOption 从动作窗口中找到指定类型的动作选项。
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
