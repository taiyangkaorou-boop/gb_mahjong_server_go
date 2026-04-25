package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/history"
)

// HistoryRepository 是 history.Repository 的 PostgreSQL 实现。
type HistoryRepository struct {
	db *sql.DB
}

// NewHistoryRepository 用共享连接池创建 history 仓储。
func NewHistoryRepository(db *sql.DB) *HistoryRepository {
	return &HistoryRepository{db: db}
}

// ListMatchHistory 返回指定用户参与过的战绩列表。
func (r *HistoryRepository) ListMatchHistory(ctx context.Context, input history.ListMatchHistoryInput) ([]history.MatchHistoryItem, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT match_id, room_id, started_at, ended_at, score_delta, final_score, rank
FROM (
    SELECT m.id AS match_id,
           m.room_id,
           m.started_at,
           m.ended_at,
           mp.user_id,
           mp.final_score - mp.initial_score AS score_delta,
           mp.final_score,
           RANK() OVER (PARTITION BY m.id ORDER BY mp.final_score DESC, mp.seat_no ASC) AS rank
    FROM match_players mp
    INNER JOIN matches m ON m.id = mp.match_id
    WHERE m.state = 'FINISHED'
) ranked
WHERE user_id = $1
ORDER BY started_at DESC
LIMIT $2 OFFSET $3;`,
		input.UserID,
		input.Limit,
		input.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("query match history: %w", err)
	}
	defer rows.Close()

	items := make([]history.MatchHistoryItem, 0)
	for rows.Next() {
		var item history.MatchHistoryItem
		var endedAt sql.NullTime
		if err := rows.Scan(
			&item.MatchID,
			&item.RoomID,
			&item.StartedAt,
			&endedAt,
			&item.ScoreDelta,
			&item.FinalScore,
			&item.Rank,
		); err != nil {
			return nil, fmt.Errorf("scan match history: %w", err)
		}
		if endedAt.Valid {
			item.EndedAt = &endedAt.Time
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate match history: %w", err)
	}
	return items, nil
}

// GetMatchDetail 返回指定用户可访问的事件链明细。
func (r *HistoryRepository) GetMatchDetail(ctx context.Context, input history.GetMatchDetailInput) (int64, []history.MatchEventView, error) {
	var matchID int64
	if err := r.db.QueryRowContext(ctx, `
SELECT m.id
FROM matches m
INNER JOIN match_players mp ON mp.match_id = m.id
WHERE m.id = $1 AND mp.user_id = $2;`,
		input.MatchID,
		input.UserID,
	).Scan(&matchID); err != nil {
		return 0, nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT seq, event_type, payload_json::text, created_at
FROM match_events
WHERE match_id = $1
ORDER BY seq ASC;`, matchID)
	if err != nil {
		return 0, nil, fmt.Errorf("query match events: %w", err)
	}
	defer rows.Close()

	events := make([]history.MatchEventView, 0)
	for rows.Next() {
		var event history.MatchEventView
		if err := rows.Scan(&event.Seq, &event.EventType, &event.PayloadJSON, &event.CreatedAt); err != nil {
			return 0, nil, fmt.Errorf("scan match event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("iterate match events: %w", err)
	}
	return matchID, events, nil
}
