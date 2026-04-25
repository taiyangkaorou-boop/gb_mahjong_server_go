package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
)

// SessionRepository 是 auth.SessionRepository 的 PostgreSQL 实现。
type SessionRepository struct {
	db *sql.DB
}

// NewSessionRepository 用共享连接池创建 session 仓储。
func NewSessionRepository(db *sql.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// Create 插入一条新的登录 session，并回填数据库生成字段。
func (r *SessionRepository) Create(ctx context.Context, session auth.Session) (auth.Session, error) {
	query := `
INSERT INTO user_sessions (user_id, token_hash, status, client_ip, user_agent, expired_at, created_at)
VALUES ($1, $2, $3, NULLIF($4, '')::inet, NULLIF($5, ''), $6, $7)
RETURNING id, user_id, token_hash, status, COALESCE(client_ip::text, ''), COALESCE(user_agent, ''), expired_at, last_seen_at, created_at, revoked_at;
`
	var created auth.Session
	var status string
	var lastSeen sql.NullTime
	var revokedAt sql.NullTime
	if err := r.db.QueryRowContext(ctx, query,
		session.UserID,
		session.TokenHash,
		string(session.Status),
		session.ClientIP,
		session.UserAgent,
		session.ExpiredAt,
		session.CreatedAt,
	).Scan(
		&created.ID,
		&created.UserID,
		&created.TokenHash,
		&status,
		&created.ClientIP,
		&created.UserAgent,
		&created.ExpiredAt,
		&lastSeen,
		&created.CreatedAt,
		&revokedAt,
	); err != nil {
		return auth.Session{}, fmt.Errorf("insert session: %w", err)
	}
	created.Status = auth.SessionStatus(status)
	if lastSeen.Valid {
		created.LastSeenAt = &lastSeen.Time
	}
	if revokedAt.Valid {
		created.RevokedAt = &revokedAt.Time
	}
	return created, nil
}

// GetActiveByTokenHash 读取当前仍处于 ACTIVE 状态的 session。
func (r *SessionRepository) GetActiveByTokenHash(ctx context.Context, tokenHash string) (auth.Session, error) {
	query := `
SELECT id, user_id, token_hash, status, COALESCE(client_ip::text, ''), COALESCE(user_agent, ''), expired_at, last_seen_at, created_at, revoked_at
FROM user_sessions
WHERE token_hash = $1 AND status = 'ACTIVE';
`
	var session auth.Session
	var status string
	var lastSeen sql.NullTime
	var revokedAt sql.NullTime
	if err := r.db.QueryRowContext(ctx, query, tokenHash).Scan(
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&status,
		&session.ClientIP,
		&session.UserAgent,
		&session.ExpiredAt,
		&lastSeen,
		&session.CreatedAt,
		&revokedAt,
	); err != nil {
		return auth.Session{}, err
	}
	session.Status = auth.SessionStatus(status)
	if lastSeen.Valid {
		session.LastSeenAt = &lastSeen.Time
	}
	if revokedAt.Valid {
		session.RevokedAt = &revokedAt.Time
	}
	return session, nil
}

// UpdateLastSeen 更新 session 最近一次成功鉴权的时间戳。
func (r *SessionRepository) UpdateLastSeen(ctx context.Context, tokenHash string, at time.Time) error {
	result, err := r.db.ExecContext(ctx, `UPDATE user_sessions SET last_seen_at = $2 WHERE token_hash = $1;`, tokenHash, at)
	if err != nil {
		return fmt.Errorf("update last seen: %w", err)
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

// ExpireByTokenHash 把已过期但仍标记为 ACTIVE 的 session 收敛为 EXPIRED。
func (r *SessionRepository) ExpireByTokenHash(ctx context.Context, tokenHash string) error {
	result, err := r.db.ExecContext(ctx, `UPDATE user_sessions SET status = 'EXPIRED' WHERE token_hash = $1 AND status = 'ACTIVE';`, tokenHash)
	if err != nil {
		return fmt.Errorf("expire session: %w", err)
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

// RevokeByTokenHash 把活跃 session 标记为已撤销，供登出流程使用。
func (r *SessionRepository) RevokeByTokenHash(ctx context.Context, tokenHash string, revokedAt time.Time) error {
	result, err := r.db.ExecContext(ctx, `UPDATE user_sessions SET status = 'REVOKED', revoked_at = $2 WHERE token_hash = $1 AND status = 'ACTIVE';`, tokenHash, revokedAt)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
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
