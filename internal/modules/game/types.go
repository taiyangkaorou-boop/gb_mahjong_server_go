package game

import "time"

// MatchState 表示对局在领域层内部的生命周期阶段。
type MatchState string

// const 块集中定义对局生命周期状态枚举值。
const (
	// MatchStateInit 表示对局对象已创建但尚未进入发牌后的首轮操作。
	MatchStateInit MatchState = "INIT"
	// MatchStateDealing 表示正在根据固定牌墙分发起手牌。
	MatchStateDealing MatchState = "DEALING"
	// MatchStateWaitDiscard 表示当前轮玩家等待出牌。
	MatchStateWaitDiscard MatchState = "WAIT_DISCARD"
	// MatchStateWaitAction 表示其余玩家等待对最新弃牌做响应。
	MatchStateWaitAction MatchState = "WAIT_ACTION"
	// MatchStateSettling 表示对局已经进入结算阶段。
	MatchStateSettling MatchState = "SETTLING"
	// MatchStateFinished 表示对局已经结束。
	MatchStateFinished MatchState = "FINISHED"
)

// ActionType 表示对局中可执行的最小动作类型。
type ActionType string

// const 块集中定义最小对局流程允许识别的动作类型。
const (
	// ActionTypeDiscard 表示当前轮玩家打出一张牌。
	ActionTypeDiscard ActionType = "DISCARD"
	// ActionTypeChi 表示吃牌动作，M4 仅保留类型占位。
	ActionTypeChi ActionType = "CHI"
	// ActionTypePeng 表示碰牌动作，M4 仅保留类型占位。
	ActionTypePeng ActionType = "PENG"
	// ActionTypeGang 表示杠牌动作，M4 仅保留类型占位。
	ActionTypeGang ActionType = "GANG"
	// ActionTypeHu 表示胡牌动作。
	ActionTypeHu ActionType = "HU"
	// ActionTypePass 表示放弃当前响应窗口。
	ActionTypePass ActionType = "PASS"
)

// Tile 是领域层内部使用的紧凑牌编码包装。
type Tile struct {
	Code uint32
}

// ActionOption 描述单个用户在某个动作窗口中允许执行的动作。
type ActionOption struct {
	ActionID   string
	ActionType ActionType
	Tiles      []Tile
}

// Player 表示对局中的单个玩家状态。
type Player struct {
	UserID       int64
	SeatNo       int32
	HandTiles    []Tile
	LastDraw     *Tile
	InitialScore int32
	FinalScore   int32
}

// Claim 表示玩家在响应窗口中提交的动作声明。
type Claim struct {
	ActionType ActionType
	Tiles      []Tile
}

// ResponseWindow 保存最新弃牌对应的响应窗口状态。
type ResponseWindow struct {
	ActionID      string
	PendingSeats  []int32
	OptionsBySeat map[int32][]ActionOption
	ClaimsBySeat  map[int32]Claim
	PassBySeat    map[int32]bool
	Deadline      time.Time
}

// Match 表示 Actor 内存中持有的最小对局状态。
type Match struct {
	ID                int64
	RoomID            int64
	RoundNo           int32
	State             MatchState
	DealerSeat        int32
	CurrentTurnSeat   int32
	Players           []Player
	CurrentActionID   string
	LatestDiscard     *Tile
	LastDiscardUserID int64
	LastDiscardSeatNo int32
	ResponseWindow    *ResponseWindow
	StartedAt         time.Time
	EndedAt           *time.Time
}

// SnapshotView 表示按单个用户视角裁剪后的对局快照。
type SnapshotView struct {
	MatchID          int64
	State            MatchState
	CurrentTurnSeat  int32
	AvailableActions []ActionOption
	HandTiles        []Tile
	LatestDiscard    *Tile
	StartedAt        time.Time
}

// WindowView 表示某个用户在动作窗口中的可执行动作集合。
type WindowView struct {
	Options []ActionOption
}

// SettlementLine 表示单个用户在结算中的分数变化结果。
type SettlementLine struct {
	UserID     int64
	SeatNo     int32
	ScoreDelta int32
	FinalScore int32
	Rank       int32
}

// Projection 是供 reducer 和测试使用的最小事件投影视图。
type Projection struct {
	MatchID          int64
	State            MatchState
	CurrentTurnSeat  int32
	LatestDiscard    *Tile
	StartedAt        time.Time
	SettlementLines  []SettlementLine
	AvailableActions map[int64][]ActionOption
}
