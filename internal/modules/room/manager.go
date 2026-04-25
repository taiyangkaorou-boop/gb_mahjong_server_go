package room

import (
	"context"
	"sync"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
)

// Manager 是 M4 阶段负责托管单房间 Actor 生命周期的实现。
type Manager struct {
	mu              sync.Mutex
	actors          map[int64]*actor
	repo            Repository
	matchRepo       MatchRepository
	matchEvents     MatchEventRepository
	presence        PresenceStore
	route           RoomRouteStore
	rules           rules.RuleEngine
	clock           clock.Clock
	idleTimeout     time.Duration
	discardTimeout  time.Duration
	responseTimeout time.Duration
}

// NewManager 创建基于仓储、规则引擎和时钟的 Room Actor 管理器。
func NewManager(
	repo Repository,
	matchRepo MatchRepository,
	matchEvents MatchEventRepository,
	presence PresenceStore,
	route RoomRouteStore,
	ruleEngine rules.RuleEngine,
	clock clock.Clock,
	idleTimeout time.Duration,
	discardTimeout time.Duration,
	responseTimeout time.Duration,
) *Manager {
	return &Manager{
		actors:          make(map[int64]*actor),
		repo:            repo,
		matchRepo:       matchRepo,
		matchEvents:     matchEvents,
		presence:        presence,
		route:           route,
		rules:           ruleEngine,
		clock:           clock,
		idleTimeout:     idleTimeout,
		discardTimeout:  discardTimeout,
		responseTimeout: responseTimeout,
	}
}

// Get 返回指定房间的 Actor，不存在时按当前房间快照惰性加载。
func (m *Manager) Get(ctx context.Context, roomID int64) (RoomActor, error) {
	return m.ensureActor(ctx, roomID)
}

// Create 为刚创建完成的房间预热对应 Actor。
func (m *Manager) Create(ctx context.Context, roomID int64) error {
	_, err := m.ensureActor(ctx, roomID)
	return err
}

// Submit 是服务层提交命令到指定房间 Actor 的便捷入口。
func (m *Manager) Submit(ctx context.Context, roomID int64, command Command) ([]DomainEvent, error) {
	current, err := m.ensureActor(ctx, roomID)
	if err != nil {
		return nil, err
	}
	return current.Submit(ctx, command)
}

// Remove 从管理器中删除已经停止的 Actor。
func (m *Manager) Remove(roomID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.actors, roomID)
}

// ensureActor 确保指定房间始终有且仅有一个活跃 Actor。
func (m *Manager) ensureActor(ctx context.Context, roomID int64) (*actor, error) {
	m.mu.Lock()
	if current, ok := m.actors[roomID]; ok {
		m.mu.Unlock()
		return current, nil
	}
	m.mu.Unlock()

	snapshot, err := m.repo.GetSnapshot(ctx, roomID)
	if err != nil {
		return nil, err
	}

	current := newActor(actorConfig{
		roomID:          roomID,
		repo:            m.repo,
		matchRepo:       m.matchRepo,
		matchEvents:     m.matchEvents,
		presence:        m.presence,
		route:           m.route,
		rules:           m.rules,
		clock:           m.clock,
		idleTimeout:     m.idleTimeout,
		discardTimeout:  m.discardTimeout,
		responseTimeout: m.responseTimeout,
		onStop:          m.Remove,
	}, snapshot)

	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.actors[roomID]; ok {
		current.dispose()
		return existing, nil
	}
	m.actors[roomID] = current
	return current, nil
}
