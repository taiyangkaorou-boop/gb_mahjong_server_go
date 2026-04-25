package room

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// const 块集中定义 Room Actor 运行时的默认超时参数。
const (
	// defaultActorIdleTimeout 是等待态空房 Actor 的默认回收时间。
	defaultActorIdleTimeout = 10 * time.Minute
	// defaultDiscardTimeout 是当前轮玩家的默认出牌超时。
	defaultDiscardTimeout = 15 * time.Second
	// defaultResponseTimeout 是响应窗口的默认超时。
	defaultResponseTimeout = 8 * time.Second
)

// ServiceOption 用于在不破坏 M3 调用方式的前提下扩展 M4 运行时依赖。
type ServiceOption func(*Service)

// WithMatchPersistence 为 Room Actor 注入真实对局持久化实现。
func WithMatchPersistence(matchRepo MatchRepository, matchEvents MatchEventRepository) ServiceOption {
	return func(s *Service) {
		if matchRepo != nil {
			s.matchRepo = matchRepo
		}
		if matchEvents != nil {
			s.matchEvents = matchEvents
		}
	}
}

// WithRuleEngine 为自动开局后的最小对局流程注入规则引擎实现。
func WithRuleEngine(engine rules.RuleEngine) ServiceOption {
	return func(s *Service) {
		if engine != nil {
			s.rules = engine
		}
	}
}

// WithActorTimeouts 允许测试或集成环境覆盖 Actor 的超时参数。
func WithActorTimeouts(idleTimeout, discardTimeout, responseTimeout time.Duration) ServiceOption {
	return func(s *Service) {
		if idleTimeout > 0 {
			s.idleTimeout = idleTimeout
		}
		if discardTimeout > 0 {
			s.discardTimeout = discardTimeout
		}
		if responseTimeout > 0 {
			s.responseTimeout = responseTimeout
		}
	}
}

// noopMatchRepository 为未接入真实 matches 持久化的单测提供默认替身。
type noopMatchRepository struct {
	nextID atomic.Int64
}

// CreateMatch 返回一个内存自增主键，便于默认测试路径继续运行。
func (r *noopMatchRepository) CreateMatch(_ context.Context, _ MatchRecord, _ []MatchPlayerRecord) (int64, error) {
	return r.nextID.Add(1), nil
}

// UpdateMatchState 在默认替身中不落任何状态，仅保持接口兼容。
func (*noopMatchRepository) UpdateMatchState(_ context.Context, _ int64, _ string, _ *time.Time) error {
	return nil
}

// UpdatePlayerFinalScores 在默认替身中跳过最终分数回写。
func (*noopMatchRepository) UpdatePlayerFinalScores(_ context.Context, _ int64, _ []MatchPlayerFinalScore) error {
	return nil
}

// noopMatchEventRepository 为未接入真实 match_events 时提供空事件追加实现。
type noopMatchEventRepository struct{}

// Append 在默认替身中直接忽略事件日志追加。
func (*noopMatchEventRepository) Append(_ context.Context, _ MatchEventRecord) error {
	return nil
}
