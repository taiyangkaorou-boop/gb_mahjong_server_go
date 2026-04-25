package game

import (
	"testing"
	"time"
)

// TestResolveFirstClaimPrefersClockwiseHuOverPass 验证响应窗口按顺时针挑选第一个有效胡牌声明。
func TestResolveFirstClaimPrefersClockwiseHuOverPass(t *testing.T) {
	window := &ResponseWindow{
		ActionID:     "response-1",
		PendingSeats: []int32{2, 3, 4},
		ClaimsBySeat: map[int32]Claim{
			3: {ActionType: ActionTypeHu, Tiles: []Tile{{Code: 33}}},
			4: {ActionType: ActionTypeHu, Tiles: []Tile{{Code: 44}}},
		},
		PassBySeat: map[int32]bool{
			2: true,
		},
		Deadline: time.Now(),
	}

	seatNo, claim, ok := ResolveFirstClaim(window)
	if !ok {
		t.Fatal("应当找到一个有效的胡牌声明")
	}
	if seatNo != 3 || claim.ActionType != ActionTypeHu {
		t.Fatalf("应优先选择离出牌者最近的胡牌声明，实际为 seat=%d claim=%+v", seatNo, claim)
	}
	if !AllResponsesCompleted(window) {
		t.Fatal("一旦所有待决座位都已 PASS 或 CLAIM，就应判定响应窗口完成")
	}
}
