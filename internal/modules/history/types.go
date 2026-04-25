package history

import "time"

// MatchHistoryItem 表示返回给客户端的战绩列表简表行。
type MatchHistoryItem struct {
	MatchID    int64
	RoomID     int64
	StartedAt  time.Time
	EndedAt    *time.Time
	ScoreDelta int32
	FinalScore int32
	Rank       int32
}

// MatchEventView 表示单条持久化领域事件的调试友好视图。
type MatchEventView struct {
	Seq         int64
	EventType   string
	PayloadJSON string
	CreatedAt   time.Time
}

// ListMatchHistoryInput 描述战绩分页查询参数。
type ListMatchHistoryInput struct {
	UserID int64
	Limit  int32
	Offset int32
}

// GetMatchDetailInput 描述单局详情查询参数。
type GetMatchDetailInput struct {
	UserID  int64
	MatchID int64
}
