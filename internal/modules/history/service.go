package history

import (
	"context"
	"fmt"
)

// Service 负责战绩列表与单局事件链查询。
type Service struct {
	repo Repository
}

// NewService 创建 history 模块服务实例。
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// ListMatchHistory 返回指定用户的分页战绩列表。
func (s *Service) ListMatchHistory(ctx context.Context, input ListMatchHistoryInput) ([]MatchHistoryItem, error) {
	if input.UserID == 0 {
		return nil, fmt.Errorf("invalid history input")
	}
	if input.Limit <= 0 {
		input.Limit = 20
	}
	if input.Offset < 0 {
		input.Offset = 0
	}
	items, err := s.repo.ListMatchHistory(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("list match history: %w", err)
	}
	return items, nil
}

// GetMatchDetail 返回指定用户可访问的单局事件链明细。
func (s *Service) GetMatchDetail(ctx context.Context, input GetMatchDetailInput) (int64, []MatchEventView, error) {
	if input.UserID == 0 || input.MatchID == 0 {
		return 0, nil, fmt.Errorf("invalid history input")
	}
	matchID, events, err := s.repo.GetMatchDetail(ctx, input)
	if err != nil {
		return 0, nil, fmt.Errorf("get match detail: %w", err)
	}
	return matchID, events, nil
}
