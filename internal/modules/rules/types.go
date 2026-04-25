package rules

// SeatContext 表示规则层做判定和计分时需要的最小玩家上下文。
type SeatContext struct {
	UserID       int64
	SeatNo       int32
	CurrentScore int32
}

// ScoreLine 表示规则层返回的单个用户分差结果。
type ScoreLine struct {
	UserID     int64
	SeatNo     int32
	ScoreDelta int32
}

// JudgeHuInput 是胡牌判定所需的最小输入结构。
type JudgeHuInput struct {
	CandidateUserID int64
	CandidateSeatNo int32
	HandTileCodes   []uint32
	WinningTileCode uint32
	DiscarderUserID int64
	DiscarderSeatNo int32
}

// JudgeHuResult 描述指定玩家当前是否可以胡牌。
type JudgeHuResult struct {
	CanHu bool
}

// CalcTingInput 是听牌计算所需的最小输入结构。
type CalcTingInput struct {
	UserID        int64
	SeatNo        int32
	HandTileCodes []uint32
}

// CalcTingResult 返回 mock 实现可公开的听牌编码列表。
type CalcTingResult struct {
	TileCodes []uint32
}

// CountFanInput 是番数统计和最小结算所需的输入结构。
type CountFanInput struct {
	WinnerUserID        int64
	WinnerSeatNo        int32
	DiscarderUserID     int64
	DiscarderSeatNo     int32
	Players             []SeatContext
	WinnerHandTileCodes []uint32
	WinningTileCode     uint32
	IsSelfDraw          bool
}

// CountFanResult 返回 mock 规则引擎给出的番数和分差结果。
type CountFanResult struct {
	TotalFan   int32
	ScoreLines []ScoreLine
	Summary    string
}
