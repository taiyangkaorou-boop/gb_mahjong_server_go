package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// RoomRepository 是 room.Repository 的 PostgreSQL 实现。
type RoomRepository struct {
	db *sql.DB
}

// NewRoomRepository 用共享连接池创建房间仓储。
func NewRoomRepository(db *sql.DB) *RoomRepository {
	return &RoomRepository{db: db}
}

// CreateRoom 插入房间记录并在同一事务里写入房主成员记录。
func (r *RoomRepository) CreateRoom(ctx context.Context, current room.Room, ownerUserID int64, joinedAt time.Time) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var roomID int64
	if err := tx.QueryRowContext(ctx, `
INSERT INTO rooms (room_code, owner_user_id, state, is_public, max_players, rule_set, rounds_limit, allow_mid_join, created_at, updated_at, closed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id;`,
		current.RoomCode,
		ownerUserID,
		string(current.State),
		current.IsPublic,
		current.MaxPlayers,
		current.RuleSet,
		current.RoundsLimit,
		current.AllowMidJoin,
		current.CreatedAt,
		current.UpdatedAt,
		current.ClosedAt,
	).Scan(&roomID); err != nil {
		if isConstraint(err, "uq_rooms_room_code") {
			return 0, room.ErrRoomCodeConflict
		}
		return 0, fmt.Errorf("insert room: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO room_members (room_id, user_id, seat_no, member_state, is_owner, joined_at, left_at)
VALUES ($1, $2, 1, $3, TRUE, $4, NULL);`,
		roomID,
		ownerUserID,
		string(room.MemberStateJoined),
		joinedAt,
	); err != nil {
		return 0, fmt.Errorf("insert owner member: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit tx: %w", err)
	}
	return roomID, nil
}

// GetRoomByID 按房间主键读取单个房间摘要。
func (r *RoomRepository) GetRoomByID(ctx context.Context, roomID int64) (room.Room, error) {
	return r.getRoom(ctx, `WHERE r.id = $1`, roomID)
}

// GetRoomByCode 按房间码读取单个房间摘要。
func (r *RoomRepository) GetRoomByCode(ctx context.Context, roomCode string) (room.Room, error) {
	return r.getRoom(ctx, `WHERE r.room_code = $1`, roomCode)
}

// ListRooms 返回大厅可见房间列表，并带上当前人数投影。
func (r *RoomRepository) ListRooms(ctx context.Context, input room.ListRoomsInput) ([]room.Room, error) {
	where := `WHERE r.state <> 'DISSOLVED'`
	args := []any{input.Limit, input.Offset}
	if input.PublicOnly {
		where += ` AND r.is_public = TRUE`
	}
	query := fmt.Sprintf(`
SELECT r.id, r.room_code, r.owner_user_id, r.state, r.is_public, r.max_players, r.rule_set, r.rounds_limit, r.allow_mid_join,
       COUNT(rm.user_id) FILTER (WHERE rm.member_state <> 'LEFT') AS current_users,
       r.created_at, r.updated_at, r.closed_at
FROM rooms r
LEFT JOIN room_members rm ON rm.room_id = r.id
%s
GROUP BY r.id
ORDER BY r.created_at DESC
LIMIT $1 OFFSET $2;`, where)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query rooms: %w", err)
	}
	defer rows.Close()

	var rooms []room.Room
	for rows.Next() {
		current, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, current)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rooms: %w", err)
	}
	return rooms, nil
}

// GetSnapshot 返回房间及其全部成员的最新快照。
func (r *RoomRepository) GetSnapshot(ctx context.Context, roomID int64) (room.Snapshot, error) {
	current, err := r.GetRoomByID(ctx, roomID)
	if err != nil {
		return room.Snapshot{}, err
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT rm.room_id, rm.user_id, u.username, rm.seat_no, rm.member_state, rm.is_owner, rm.joined_at, rm.left_at
FROM room_members rm
INNER JOIN users u ON u.id = rm.user_id
WHERE rm.room_id = $1
ORDER BY rm.seat_no ASC, rm.user_id ASC;`, roomID)
	if err != nil {
		return room.Snapshot{}, fmt.Errorf("query room members: %w", err)
	}
	defer rows.Close()

	members := make([]room.Member, 0)
	for rows.Next() {
		var member room.Member
		var state string
		var leftAt sql.NullTime
		if err := rows.Scan(&member.RoomID, &member.UserID, &member.Username, &member.SeatNo, &state, &member.IsOwner, &member.JoinedAt, &leftAt); err != nil {
			return room.Snapshot{}, fmt.Errorf("scan room member: %w", err)
		}
		member.MemberState = room.MemberState(state)
		if leftAt.Valid {
			member.LeftAt = &leftAt.Time
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return room.Snapshot{}, fmt.Errorf("iterate room members: %w", err)
	}
	return room.Snapshot{Room: current, Members: members}, nil
}

// AddMember 为房间新增一条成员记录。
func (r *RoomRepository) AddMember(ctx context.Context, roomID int64, userID int64, seatNo int32, joinedAt time.Time) error {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO room_members (room_id, user_id, seat_no, member_state, is_owner, joined_at, left_at)
VALUES ($1, $2, $3, $4, FALSE, $5, NULL);`, roomID, userID, seatNo, string(room.MemberStateJoined), joinedAt)
	if err != nil {
		if isConstraint(err, "uq_room_members_room_user") {
			return room.ErrAlreadyInRoom
		}
		if isConstraint(err, "uq_room_members_room_seat") {
			return room.ErrSeatOccupied
		}
		return fmt.Errorf("insert room member: %w", err)
	}
	return nil
}

// RejoinMember 把已离房成员恢复为 JOINED 状态，并重新分配座位。
func (r *RoomRepository) RejoinMember(ctx context.Context, roomID int64, userID int64, seatNo int32, joinedAt time.Time) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE room_members
SET seat_no = $3, member_state = $4, is_owner = FALSE, joined_at = $5, left_at = NULL
WHERE room_id = $1 AND user_id = $2 AND member_state = 'LEFT';`, roomID, userID, seatNo, string(room.MemberStateJoined), joinedAt)
	if err != nil {
		if isConstraint(err, "uq_room_members_room_seat") {
			return room.ErrSeatOccupied
		}
		return fmt.Errorf("rejoin room member: %w", err)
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

// SetMemberState 更新单个成员的房间状态。
func (r *RoomRepository) SetMemberState(ctx context.Context, roomID int64, userID int64, state room.MemberState) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE room_members
SET member_state = $3
WHERE room_id = $1 AND user_id = $2 AND member_state <> 'LEFT';`, roomID, userID, string(state))
	if err != nil {
		return fmt.Errorf("update member state: %w", err)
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

// LeaveMember 把单个成员标记为 LEFT 并记录离房时间。
func (r *RoomRepository) LeaveMember(ctx context.Context, roomID int64, userID int64, leftAt time.Time) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE room_members
SET member_state = 'LEFT', left_at = $3
WHERE room_id = $1 AND user_id = $2 AND member_state <> 'LEFT';`, roomID, userID, leftAt)
	if err != nil {
		return fmt.Errorf("leave room member: %w", err)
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

// MarkAllMembersLeft 在房间解散时批量把仍活跃的成员标记为 LEFT。
func (r *RoomRepository) MarkAllMembersLeft(ctx context.Context, roomID int64, leftAt time.Time) error {
	if _, err := r.db.ExecContext(ctx, `
UPDATE room_members
SET member_state = 'LEFT', left_at = $2
WHERE room_id = $1 AND member_state <> 'LEFT';`, roomID, leftAt); err != nil {
		return fmt.Errorf("mark all members left: %w", err)
	}
	return nil
}

// TransferOwnership 把房主标记切换到新的用户，并更新 rooms.owner_user_id。
func (r *RoomRepository) TransferOwnership(ctx context.Context, roomID int64, newOwnerUserID int64, updatedAt time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()
	if _, err := tx.ExecContext(ctx, `UPDATE room_members SET is_owner = FALSE WHERE room_id = $1;`, roomID); err != nil {
		return fmt.Errorf("clear owner flag: %w", err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE room_members SET is_owner = TRUE WHERE room_id = $1 AND user_id = $2;`, roomID, newOwnerUserID)
	if err != nil {
		return fmt.Errorf("set owner flag: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rooms SET owner_user_id = $2, updated_at = $3 WHERE id = $1;`, roomID, newOwnerUserID, updatedAt); err != nil {
		return fmt.Errorf("update room owner: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// UpdateRoomLifecycle 更新房间状态、房主和关闭时间等生命周期字段。
func (r *RoomRepository) UpdateRoomLifecycle(ctx context.Context, roomID int64, ownerUserID int64, state room.State, updatedAt time.Time, closedAt *time.Time) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE rooms
SET owner_user_id = $2, state = $3, updated_at = $4, closed_at = $5
WHERE id = $1;`, roomID, ownerUserID, string(state), updatedAt, closedAt)
	if err != nil {
		return fmt.Errorf("update room lifecycle: %w", err)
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

// getRoom 封装按不同条件读取单个房间的通用查询。
func (r *RoomRepository) getRoom(ctx context.Context, where string, arg any) (room.Room, error) {
	query := fmt.Sprintf(`
SELECT r.id, r.room_code, r.owner_user_id, r.state, r.is_public, r.max_players, r.rule_set, r.rounds_limit, r.allow_mid_join,
       COUNT(rm.user_id) FILTER (WHERE rm.member_state <> 'LEFT') AS current_users,
       r.created_at, r.updated_at, r.closed_at
FROM rooms r
LEFT JOIN room_members rm ON rm.room_id = r.id
%s
GROUP BY r.id;`, where)
	row := r.db.QueryRowContext(ctx, query, arg)
	return scanRoom(row)
}

// scanRoom 从单行查询结果里解码房间摘要。
func scanRoom(scanner interface{ Scan(dest ...any) error }) (room.Room, error) {
	var current room.Room
	var state string
	var closedAt sql.NullTime
	if err := scanner.Scan(
		&current.ID,
		&current.RoomCode,
		&current.OwnerUserID,
		&state,
		&current.IsPublic,
		&current.MaxPlayers,
		&current.RuleSet,
		&current.RoundsLimit,
		&current.AllowMidJoin,
		&current.CurrentUsers,
		&current.CreatedAt,
		&current.UpdatedAt,
		&closedAt,
	); err != nil {
		return room.Room{}, err
	}
	current.State = room.State(state)
	if closedAt.Valid {
		current.ClosedAt = &closedAt.Time
	}
	return current, nil
}

// isConstraint 根据 PostgreSQL 约束名判断唯一键或外键冲突。
func isConstraint(err error, name string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == name
}
