package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// MatchEventRepository 是 room.MatchEventRepository 的 PostgreSQL 实现。
type MatchEventRepository struct {
	db *sql.DB
}

// NewMatchEventRepository 用共享连接池创建对局事件仓储。
func NewMatchEventRepository(db *sql.DB) *MatchEventRepository {
	return &MatchEventRepository{db: db}
}

// Append 以顺序追加的方式把单条对局事件写入 match_events。
func (r *MatchEventRepository) Append(ctx context.Context, record room.MatchEventRecord) error {
	if _, err := r.db.ExecContext(ctx, `
INSERT INTO match_events (match_id, seq, event_type, actor_user_id, payload_json, created_at)
VALUES ($1, $2, $3, $4, $5, $6);`,
		record.MatchID,
		record.Seq,
		record.EventType,
		record.ActorUserID,
		string(record.PayloadJSON),
		record.CreatedAt,
	); err != nil {
		return fmt.Errorf("insert match event: %w", err)
	}
	return nil
}
