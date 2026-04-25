package game

// DiscardInput 表示当前轮玩家提交的出牌动作。
type DiscardInput struct {
	UserID   int64
	ActionID string
	Tile     Tile
}

// ClaimInput 表示玩家对最新弃牌提交的动作声明。
type ClaimInput struct {
	UserID     int64
	ActionID   string
	ActionType ActionType
	Tiles      []Tile
}

// PassInput 表示玩家对当前响应窗口显式放弃动作。
type PassInput struct {
	UserID   int64
	ActionID string
}
