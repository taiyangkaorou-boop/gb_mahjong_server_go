package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestMatchSchemaUpAndDown 验证 M4 新增的 matches 相关 migration 可以正常升降级。
func TestMatchSchemaUpAndDown(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	for _, tableName := range []string{"matches", "match_players", "match_events"} {
		if !testkit.TableExists(t, db, tableName) {
			t.Fatalf("执行 up migration 后应存在表 %s", tableName)
		}
	}

	testkit.ApplyMatchSchemaDown(t, db)
	for _, tableName := range []string{"matches", "match_players", "match_events"} {
		if testkit.TableExists(t, db, tableName) {
			t.Fatalf("执行 down migration 后不应保留表 %s", tableName)
		}
	}
}

// TestMatchRepositoriesPersistMatchPlayersAndEvents 验证对局仓储会正确写入 player 与 event 数据。
func TestMatchRepositoriesPersistMatchPlayersAndEvents(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)
	testkit.ApplyMatchSchemaUp(t, db)

	owner := mustCreateUser(t, db, "match-owner")
	guest := mustCreateUser(t, db, "match-guest")
	now := time.Date(2026, 3, 28, 17, 0, 0, 0, time.UTC)

	roomRepo := postgres.NewRoomRepository(db)
	roomID, err := roomRepo.CreateRoom(context.Background(), room.Room{
		RoomCode:    "M40001",
		OwnerUserID: owner.ID,
		State:       room.StateWaiting,
		MaxPlayers:  2,
		RuleSet:     room.DefaultRuleSet,
		RoundsLimit: 1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, owner.ID, now)
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if err := roomRepo.AddMember(context.Background(), roomID, guest.ID, 2, now); err != nil {
		t.Fatalf("AddMember 返回错误: %v", err)
	}

	matchRepo := postgres.NewMatchRepository(db)
	matchEventRepo := postgres.NewMatchEventRepository(db)
	matchID, err := matchRepo.CreateMatch(context.Background(), room.MatchRecord{
		RoomID:     roomID,
		RoundNo:    1,
		State:      "WAIT_DISCARD",
		DealerSeat: 1,
		StartedAt:  now,
	}, []room.MatchPlayerRecord{
		{UserID: owner.ID, SeatNo: 1, InitialScore: 0},
		{UserID: guest.ID, SeatNo: 2, InitialScore: 0},
	})
	if err != nil {
		t.Fatalf("CreateMatch 返回错误: %v", err)
	}
	if err := matchEventRepo.Append(context.Background(), room.MatchEventRecord{
		MatchID:     matchID,
		Seq:         1,
		EventType:   "game.match_started",
		PayloadJSON: []byte(`{"room_id":1}`),
		CreatedAt:   now,
	}); err != nil {
		t.Fatalf("Append 返回错误: %v", err)
	}
	endedAt := now.Add(5 * time.Minute)
	if err := matchRepo.UpdateMatchState(context.Background(), matchID, "FINISHED", &endedAt); err != nil {
		t.Fatalf("UpdateMatchState 返回错误: %v", err)
	}
	if err := matchRepo.UpdatePlayerFinalScores(context.Background(), matchID, []room.MatchPlayerFinalScore{
		{UserID: owner.ID, SeatNo: 1, FinalScore: -2},
		{UserID: guest.ID, SeatNo: 2, FinalScore: 6},
	}); err != nil {
		t.Fatalf("UpdatePlayerFinalScores 返回错误: %v", err)
	}

	var (
		state       string
		playerCount int
		eventCount  int
		ownerScore  sql.NullInt32
		guestScore  sql.NullInt32
	)
	if err := db.QueryRow(`SELECT state FROM matches WHERE id = $1`, matchID).Scan(&state); err != nil {
		t.Fatalf("查询 matches 状态失败: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM match_players WHERE match_id = $1`, matchID).Scan(&playerCount); err != nil {
		t.Fatalf("查询 match_players 数量失败: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM match_events WHERE match_id = $1`, matchID).Scan(&eventCount); err != nil {
		t.Fatalf("查询 match_events 数量失败: %v", err)
	}
	if err := db.QueryRow(`SELECT final_score FROM match_players WHERE match_id = $1 AND seat_no = 1`, matchID).Scan(&ownerScore); err != nil {
		t.Fatalf("查询 owner final_score 失败: %v", err)
	}
	if err := db.QueryRow(`SELECT final_score FROM match_players WHERE match_id = $1 AND seat_no = 2`, matchID).Scan(&guestScore); err != nil {
		t.Fatalf("查询 guest final_score 失败: %v", err)
	}

	if state != "FINISHED" || playerCount != 2 || eventCount != 1 {
		t.Fatalf("对局持久化结果不符合预期: state=%s players=%d events=%d", state, playerCount, eventCount)
	}
	if !ownerScore.Valid || ownerScore.Int32 != -2 || !guestScore.Valid || guestScore.Int32 != 6 {
		t.Fatalf("最终分数回写不符合预期: owner=%+v guest=%+v", ownerScore, guestScore)
	}
}
