package history

import "context"

// Repository 定义 history 模块读取战绩与事件流所需的最小接口。
type Repository interface {
	ListMatchHistory(ctx context.Context, input ListMatchHistoryInput) ([]MatchHistoryItem, error)
	GetMatchDetail(ctx context.Context, input GetMatchDetailInput) (int64, []MatchEventView, error)
}
