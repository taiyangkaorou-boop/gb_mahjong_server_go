package rules

import "context"

// MockRuleEngine 是 M4 之前用于打通主流程的空规则实现。
type MockRuleEngine struct{}

// JudgeHu 在 mock 实现里直接返回空结果，不做真实规则判定。
func (MockRuleEngine) JudgeHu(_ context.Context, input JudgeHuInput) (JudgeHuResult, error) {
	return JudgeHuResult{
		CanHu: input.CandidateSeatNo != 0 &&
			input.CandidateSeatNo != input.DiscarderSeatNo &&
			input.WinningTileCode != 0,
	}, nil
}

// CalcTing 在 mock 实现里直接回显当前手牌编码，便于测试链路验证。
func (MockRuleEngine) CalcTing(_ context.Context, input CalcTingInput) (CalcTingResult, error) {
	return CalcTingResult{TileCodes: append([]uint32(nil), input.HandTileCodes...)}, nil
}

// CountFan 返回一条固定的 mock 胡牌结算结果，便于 M4 打通主流程。
func (MockRuleEngine) CountFan(_ context.Context, input CountFanInput) (CountFanResult, error) {
	lines := make([]ScoreLine, 0, len(input.Players))
	for _, player := range input.Players {
		delta := int32(-2)
		if player.UserID == input.WinnerUserID {
			delta = 6
		}
		lines = append(lines, ScoreLine{
			UserID:     player.UserID,
			SeatNo:     player.SeatNo,
			ScoreDelta: delta,
		})
	}
	return CountFanResult{
		TotalFan:   8,
		ScoreLines: lines,
		Summary:    "mock_hu",
	}, nil
}
