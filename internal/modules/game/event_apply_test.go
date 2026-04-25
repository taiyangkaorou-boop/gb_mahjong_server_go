package game

import (
	"testing"
	"time"
)

// TestApplyEventRebuildsProjection 验证 reducer 能从最小事件序列重建关键投影视图。
func TestApplyEventRebuildsProjection(t *testing.T) {
	startedAt := time.Date(2026, 3, 28, 15, 30, 0, 0, time.UTC)
	projection := Projection{}

	projection = ApplyEvent(projection, MatchStartedEvent{
		RoomID: 1,
		Views: map[int64]SnapshotView{
			1: {
				MatchID:          10,
				State:            MatchStateWaitDiscard,
				CurrentTurnSeat:  1,
				AvailableActions: []ActionOption{{ActionID: "discard-1", ActionType: ActionTypeDiscard}},
				StartedAt:        startedAt,
			},
		},
	})
	projection = ApplyEvent(projection, TileDiscardedEvent{
		RoomID:      1,
		ActorUserID: 1,
		ActorSeatNo: 1,
		Tile:        Tile{Code: 18},
	})
	projection = ApplyEvent(projection, ActionWindowOpenedEvent{
		RoomID:          1,
		CurrentTurnSeat: 1,
		Views: map[int64]WindowView{
			2: {Options: []ActionOption{{ActionID: "response-1", ActionType: ActionTypeHu}}},
		},
	})
	projection = ApplyEvent(projection, SettlementCompletedEvent{
		RoomID:  1,
		MatchID: 10,
		Lines: []SettlementLine{
			{UserID: 1, SeatNo: 1, ScoreDelta: -2, FinalScore: -2, Rank: 2},
			{UserID: 2, SeatNo: 2, ScoreDelta: 6, FinalScore: 6, Rank: 1},
		},
	})

	if projection.MatchID != 10 || projection.State != MatchStateFinished {
		t.Fatalf("投影视图的对局标识或终态不符合预期: %+v", projection)
	}
	if projection.LatestDiscard == nil || projection.LatestDiscard.Code != 18 {
		t.Fatalf("投影视图未正确记录最新弃牌: %+v", projection.LatestDiscard)
	}
	if len(projection.SettlementLines) != 2 || projection.SettlementLines[1].UserID != 2 {
		t.Fatalf("投影视图未正确保留结算结果: %+v", projection.SettlementLines)
	}
}
