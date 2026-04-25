package room

import (
	"context"
	"time"
)

// Repository 定义 room 模块在持久化层所需的最小接口集合。
type Repository interface {
	CreateRoom(ctx context.Context, room Room, ownerUserID int64, joinedAt time.Time) (int64, error)
	GetRoomByID(ctx context.Context, roomID int64) (Room, error)
	GetRoomByCode(ctx context.Context, roomCode string) (Room, error)
	ListRooms(ctx context.Context, input ListRoomsInput) ([]Room, error)
	GetSnapshot(ctx context.Context, roomID int64) (Snapshot, error)
	AddMember(ctx context.Context, roomID int64, userID int64, seatNo int32, joinedAt time.Time) error
	RejoinMember(ctx context.Context, roomID int64, userID int64, seatNo int32, joinedAt time.Time) error
	SetMemberState(ctx context.Context, roomID int64, userID int64, state MemberState) error
	LeaveMember(ctx context.Context, roomID int64, userID int64, leftAt time.Time) error
	MarkAllMembersLeft(ctx context.Context, roomID int64, leftAt time.Time) error
	TransferOwnership(ctx context.Context, roomID int64, newOwnerUserID int64, updatedAt time.Time) error
	UpdateRoomLifecycle(ctx context.Context, roomID int64, ownerUserID int64, state State, updatedAt time.Time, closedAt *time.Time) error
}

// PresenceStore 抽象在线态存储，供房间快照和邀请校验复用。
type PresenceStore interface {
	SetOnline(ctx context.Context, userID int64) error
	SetOffline(ctx context.Context, userID int64) error
	IsOnline(ctx context.Context, userID int64) (bool, error)
	GetOnlineMap(ctx context.Context, userIDs []int64) (map[int64]bool, error)
}

// RoomRouteStore 抽象用户所在房间的辅助路由缓存。
type RoomRouteStore interface {
	GetRoomID(ctx context.Context, userID int64) (int64, bool, error)
	SetRoomID(ctx context.Context, userID int64, roomID int64) error
	ClearRoomID(ctx context.Context, userID int64) error
}

// ReconnectStore 抽象断线重连辅助信息的短期缓存能力。
type ReconnectStore interface {
	SaveRoomID(ctx context.Context, userID int64, roomID int64, ttl time.Duration) error
	GetRoomID(ctx context.Context, userID int64) (int64, bool, error)
	ClearRoomID(ctx context.Context, userID int64) error
}

// MatchRecord 描述 matches 表中的最小可持久化字段集合。
type MatchRecord struct {
	RoomID     int64
	RoundNo    int32
	State      string
	DealerSeat int32
	StartedAt  time.Time
	EndedAt    *time.Time
}

// MatchPlayerRecord 描述对局参与玩家的基础持久化字段。
type MatchPlayerRecord struct {
	UserID       int64
	SeatNo       int32
	InitialScore int32
	FinalScore   *int32
}

// MatchPlayerFinalScore 描述对局结束时需要回写的最终分数。
type MatchPlayerFinalScore struct {
	UserID     int64
	SeatNo     int32
	FinalScore int32
}

// MatchEventRecord 描述一条需要追加到 match_events 的事件日志。
type MatchEventRecord struct {
	MatchID     int64
	Seq         int64
	EventType   string
	ActorUserID *int64
	PayloadJSON []byte
	CreatedAt   time.Time
}

// MatchRepository 抽象对局元数据和参与玩家的持久化操作。
type MatchRepository interface {
	CreateMatch(ctx context.Context, record MatchRecord, players []MatchPlayerRecord) (int64, error)
	UpdateMatchState(ctx context.Context, matchID int64, state string, endedAt *time.Time) error
	UpdatePlayerFinalScores(ctx context.Context, matchID int64, scores []MatchPlayerFinalScore) error
}

// MatchEventRepository 抽象对局事件流追加能力。
type MatchEventRepository interface {
	Append(ctx context.Context, record MatchEventRecord) error
}
