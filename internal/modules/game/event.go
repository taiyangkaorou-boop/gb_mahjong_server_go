package game

import "time"

// MatchStartedEvent 表示房间已经自动开局，并携带按用户裁剪的首帧视图。
type MatchStartedEvent struct {
	RoomID int64
	Views  map[int64]SnapshotView
}

// EventName 返回对局开始事件名。
func (MatchStartedEvent) EventName() string {
	return "game.match_started"
}

// TileDiscardedEvent 表示某个座位刚刚完成一次合法出牌。
type TileDiscardedEvent struct {
	RoomID       int64
	ActorUserID  int64
	ActorSeatNo  int32
	Tile         Tile
	NextActionID string
}

// EventName 返回出牌广播事件名。
func (TileDiscardedEvent) EventName() string {
	return "game.tile_discarded"
}

// ActionWindowOpenedEvent 表示对某些用户打开了新的动作窗口。
type ActionWindowOpenedEvent struct {
	RoomID          int64
	CurrentTurnSeat int32
	Views           map[int64]WindowView
	Deadline        time.Time
}

// EventName 返回动作窗口事件名。
func (ActionWindowOpenedEvent) EventName() string {
	return "game.action_window_opened"
}

// SettlementCompletedEvent 表示当前对局已经完成最小结算。
type SettlementCompletedEvent struct {
	RoomID  int64
	MatchID int64
	Lines   []SettlementLine
}

// EventName 返回结算完成事件名。
func (SettlementCompletedEvent) EventName() string {
	return "game.settlement_completed"
}
