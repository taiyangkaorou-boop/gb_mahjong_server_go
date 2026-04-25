package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// MatchRepository 是 room.MatchRepository 的 PostgreSQL 实现。
type MatchRepository struct {
	db *sql.DB
}

// NewMatchRepository 用共享连接池创建对局仓储。
func NewMatchRepository(db *sql.DB) *MatchRepository {
	return &MatchRepository{db: db}
}

// CreateMatch 在同一事务里写入 matches 和 match_players 初始记录。
func (r *MatchRepository) CreateMatch(ctx context.Context, record room.MatchRecord, players []room.MatchPlayerRecord) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var matchID int64
	if err := tx.QueryRowContext(ctx, `
INSERT INTO matches (room_id, round_no, state, dealer_seat, started_at, ended_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;`,
		record.RoomID,
		record.RoundNo,
		record.State,
		record.DealerSeat,
		record.StartedAt,
		record.EndedAt,
	).Scan(&matchID); err != nil {
		return 0, fmt.Errorf("insert match: %w", err)
	}

	for _, player := range players {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO match_players (match_id, user_id, seat_no, initial_score, final_score)
VALUES ($1, $2, $3, $4, $5);`,
			matchID,
			player.UserID,
			player.SeatNo,
			player.InitialScore,
			player.FinalScore,
		); err != nil {
			return 0, fmt.Errorf("insert match player: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit tx: %w", err)
	}
	return matchID, nil
}

// UpdateMatchState 回写当前对局生命周期状态与结束时间。
func (r *MatchRepository) UpdateMatchState(ctx context.Context, matchID int64, state string, endedAt *time.Time) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE matches
SET state = $2, ended_at = $3
WHERE id = $1;`, matchID, state, endedAt)
	if err != nil {
		return fmt.Errorf("update match state: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// UpdatePlayerFinalScores 批量回写对局结束后的最终分数。
func (r *MatchRepository) UpdatePlayerFinalScores(ctx context.Context, matchID int64, scores []room.MatchPlayerFinalScore) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for _, score := range scores {
		result, err := tx.ExecContext(ctx, `
UPDATE match_players
SET final_score = $4
WHERE match_id = $1 AND user_id = $2 AND seat_no = $3;`,
			matchID,
			score.UserID,
			score.SeatNo,
			score.FinalScore,
		)
		if err != nil {
			return fmt.Errorf("update final score: %w", err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("rows affected: %w", err)
		}
		if rows == 0 {
			return sql.ErrNoRows
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
