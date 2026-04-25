package lobby

import (
	"context"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// InviteRepository 定义邀请记录持久化所需的最小接口。
type InviteRepository interface {
	Create(ctx context.Context, invite Invite) (Invite, error)
	GetByID(ctx context.Context, inviteID int64) (Invite, error)
	GetPendingByRoomAndInvitee(ctx context.Context, roomID int64, inviteeUserID int64) (Invite, error)
	UpdateStatus(ctx context.Context, inviteID int64, status InviteStatus, handledAt *time.Time) error
}

// RoomService 定义 lobby 编排邀请所依赖的最小房间能力集合。
type RoomService interface {
	ListRooms(ctx context.Context, input room.ListRoomsInput) ([]room.Room, error)
	GetSnapshot(ctx context.Context, roomID int64) (room.Snapshot, error)
	JoinRoom(ctx context.Context, input room.JoinRoomInput) (room.Snapshot, []room.DomainEvent, error)
}

// PresenceStore 直接复用 room 模块的在线态抽象。
type PresenceStore = room.PresenceStore
