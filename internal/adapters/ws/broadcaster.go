package ws

import (
	"log/slog"
	"sync"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

// Broadcaster 维护单进程内“用户 -> 最新连接”的映射，并负责事件下发。
type Broadcaster struct {
	logger *slog.Logger
	mu     sync.RWMutex
	conns  map[int64]*Conn
}

// NewBroadcaster 创建一个基于内存注册表的事件广播器。
func NewBroadcaster(logger *slog.Logger) *Broadcaster {
	return &Broadcaster{
		logger: logger,
		conns:  make(map[int64]*Conn),
	}
}

// Register 把用户最新可写连接注册到广播器中。
func (b *Broadcaster) Register(userID int64, conn *Conn) {
	if b == nil || userID == 0 || conn == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.conns[userID] = conn
}

// Unregister 仅在当前映射仍指向该连接时移除注册关系。
func (b *Broadcaster) Unregister(userID int64, conn *Conn) {
	if b == nil || userID == 0 || conn == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if current, ok := b.conns[userID]; ok && current == conn {
		delete(b.conns, userID)
	}
}

// BroadcastToUsers 允许调用方按用户动态构造事件封包并逐个下发。
func (b *Broadcaster) BroadcastToUsers(userIDs []int64, build func(userID int64) *pb.ServerEnvelope) {
	if b == nil || build == nil {
		return
	}
	for _, userID := range uniqueUserIDs(userIDs) {
		env := build(userID)
		if env == nil {
			continue
		}
		b.send(userID, env)
	}
}

// send 将单条事件封包发送到指定用户当前最新连接。
func (b *Broadcaster) send(userID int64, env *pb.ServerEnvelope) {
	if userID == 0 || env == nil {
		return
	}

	b.mu.RLock()
	conn := b.conns[userID]
	b.mu.RUnlock()
	if conn == nil {
		return
	}

	env.RequestId = ""
	env.Seq = conn.NextSeq()
	if env.ServerTsMs == 0 {
		env.ServerTsMs = authNow().UnixMilli()
	}
	if err := conn.WriteEnvelope(env); err != nil && b.logger != nil {
		b.logger.Warn("failed to broadcast websocket event", "user_id", userID, "error", err)
	}
}

// uniqueUserIDs 对广播目标做去重，避免同一用户重复收到相同事件。
func uniqueUserIDs(userIDs []int64) []int64 {
	result := make([]int64, 0, len(userIDs))
	seen := make(map[int64]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID == 0 {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		seen[userID] = struct{}{}
		result = append(result, userID)
	}
	return result
}
