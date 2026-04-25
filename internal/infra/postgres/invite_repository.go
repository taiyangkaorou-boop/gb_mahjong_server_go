package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
)

// InviteRepository 是 lobby.InviteRepository 的 PostgreSQL 实现。
type InviteRepository struct {
	db *sql.DB
}

// NewInviteRepository 用共享连接池创建邀请仓储。
func NewInviteRepository(db *sql.DB) *InviteRepository {
	return &InviteRepository{db: db}
}

// Create 插入一条新的邀请记录，并返回补齐展示字段后的完整对象。
func (r *InviteRepository) Create(ctx context.Context, invite lobby.Invite) (lobby.Invite, error) {
	var inviteID int64
	if err := r.db.QueryRowContext(ctx, `
INSERT INTO room_invites (room_id, inviter_user_id, invitee_user_id, status, expired_at, handled_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;`, invite.RoomID, invite.InviterUserID, invite.InviteeUserID, string(invite.Status), invite.ExpiredAt, invite.HandledAt, invite.CreatedAt).Scan(&inviteID); err != nil {
		return lobby.Invite{}, fmt.Errorf("insert invite: %w", err)
	}
	return r.GetByID(ctx, inviteID)
}

// GetByID 读取单条邀请记录，并补齐房间码与邀请人用户名。
func (r *InviteRepository) GetByID(ctx context.Context, inviteID int64) (lobby.Invite, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT ri.id, ri.room_id, rm.room_code, ri.inviter_user_id, u.username, ri.invitee_user_id, ri.status, ri.expired_at, ri.handled_at, ri.created_at
FROM room_invites ri
INNER JOIN rooms rm ON rm.id = ri.room_id
INNER JOIN users u ON u.id = ri.inviter_user_id
WHERE ri.id = $1;`, inviteID)
	return scanInvite(row)
}

// GetPendingByRoomAndInvitee 读取同一房间对同一用户最近的一条待处理邀请。
func (r *InviteRepository) GetPendingByRoomAndInvitee(ctx context.Context, roomID int64, inviteeUserID int64) (lobby.Invite, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT ri.id, ri.room_id, rm.room_code, ri.inviter_user_id, u.username, ri.invitee_user_id, ri.status, ri.expired_at, ri.handled_at, ri.created_at
FROM room_invites ri
INNER JOIN rooms rm ON rm.id = ri.room_id
INNER JOIN users u ON u.id = ri.inviter_user_id
WHERE ri.room_id = $1 AND ri.invitee_user_id = $2 AND ri.status = 'PENDING'
ORDER BY ri.created_at DESC
LIMIT 1;`, roomID, inviteeUserID)
	return scanInvite(row)
}

// UpdateStatus 更新邀请状态和处理时间。
func (r *InviteRepository) UpdateStatus(ctx context.Context, inviteID int64, status lobby.InviteStatus, handledAt *time.Time) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE room_invites
SET status = $2, handled_at = COALESCE($3, handled_at)
WHERE id = $1;`, inviteID, string(status), handledAt)
	if err != nil {
		return fmt.Errorf("update invite status: %w", err)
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

// scanInvite 从数据库行中解码邀请对象。
func scanInvite(scanner interface{ Scan(dest ...any) error }) (lobby.Invite, error) {
	var invite lobby.Invite
	var status string
	var handledAt sql.NullTime
	if err := scanner.Scan(
		&invite.ID,
		&invite.RoomID,
		&invite.RoomCode,
		&invite.InviterUserID,
		&invite.InviterUsername,
		&invite.InviteeUserID,
		&status,
		&invite.ExpiredAt,
		&handledAt,
		&invite.CreatedAt,
	); err != nil {
		return lobby.Invite{}, err
	}
	invite.Status = lobby.InviteStatus(status)
	if handledAt.Valid {
		invite.HandledAt = &handledAt.Time
	}
	return invite, nil
}
