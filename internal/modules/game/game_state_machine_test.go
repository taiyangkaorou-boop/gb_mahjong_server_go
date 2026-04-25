package game

import (
	"context"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// TestStartMatchAndDiscardFlow 验证最小状态机能稳定进入出牌与响应窗口。
func TestStartMatchAndDiscardFlow(t *testing.T) {
	startedAt := time.Date(2026, 3, 28, 15, 0, 0, 0, time.UTC)
	match, startedEvent, discardWindow := StartMatch(
		100,
		200,
		[]Player{
			{UserID: 1, SeatNo: 1},
			{UserID: 2, SeatNo: 2},
		},
		Int64Time{Time: startedAt},
		Int64Time{Time: startedAt.Add(15 * time.Second)},
		"discard-1",
	)

	if match.State != MatchStateWaitDiscard || match.CurrentTurnSeat != 1 {
		t.Fatalf("开局后的基础状态不符合预期: %+v", match)
	}
	if len(startedEvent.Views[1].AvailableActions) != 1 || startedEvent.Views[1].AvailableActions[0].ActionType != ActionTypeDiscard {
		t.Fatalf("当前轮玩家未拿到正确的出牌动作: %+v", startedEvent.Views[1])
	}
	if len(startedEvent.Views[2].AvailableActions) != 0 {
		t.Fatalf("非当前轮玩家不应在开局时拿到动作窗口: %+v", startedEvent.Views[2])
	}
	if discardWindow.Views[1].Options[0].ActionID != "discard-1" {
		t.Fatalf("首个出牌窗口 action_id 不符合预期: %+v", discardWindow)
	}

	discardTile := startedEvent.Views[1].HandTiles[0]
	discardEvent, actionWindow, err := Discard(
		context.Background(),
		match,
		DiscardInput{UserID: 1, ActionID: "discard-1", Tile: discardTile},
		"response-1",
		Int64Time{Time: startedAt.Add(8 * time.Second)},
		rules.MockRuleEngine{},
	)
	if err != nil {
		t.Fatalf("Discard 返回错误: %v", err)
	}
	if discardEvent.ActorSeatNo != 1 || discardEvent.Tile.Code != discardTile.Code {
		t.Fatalf("弃牌事件不符合预期: %+v", discardEvent)
	}
	if match.State != MatchStateWaitAction || match.ResponseWindow == nil {
		t.Fatalf("弃牌后应进入响应窗口: %+v", match)
	}
	if len(actionWindow.Views[2].Options) != 2 {
		t.Fatalf("响应玩家应拿到 HU + PASS 两个动作: %+v", actionWindow.Views[2])
	}
	if actionWindow.Views[2].Options[0].ActionType != ActionTypeHu || actionWindow.Views[2].Options[1].ActionType != ActionTypePass {
		t.Fatalf("响应窗口动作顺序不符合预期: %+v", actionWindow.Views[2].Options)
	}
}
