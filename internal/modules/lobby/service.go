package lobby

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
)

// Service 负责大厅列房与邀请相关业务编排。
type Service struct {
	rooms     RoomService
	invites   InviteRepository
	presence  PresenceStore
	clock     clock.Clock
	inviteTTL time.Duration
}

// NewService 创建 lobby 模块服务实例。
func NewService(rooms RoomService, invites InviteRepository, presence PresenceStore, clock clock.Clock) *Service {
	return &Service{
		rooms:     rooms,
		invites:   invites,
		presence:  presence,
		clock:     clock,
		inviteTTL: DefaultInviteTTL,
	}
}

// ListRooms 返回大厅可见房间列表。
func (s *Service) ListRooms(ctx context.Context, input ListRoomsInput) ([]room.Room, error) {
	rooms, err := s.rooms.ListRooms(ctx, room.ListRoomsInput(input))
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	return rooms, nil
}

// InviteUser 创建一条待处理邀请，并要求被邀请人当前在线。
func (s *Service) InviteUser(ctx context.Context, input InviteUserInput) (Invite, error) {
	if input.RoomID == 0 || input.InviterUserID == 0 || input.InviteeUserID == 0 {
		return Invite{}, room.ErrInvalidRoomInput
	}
	if input.InviterUserID == input.InviteeUserID {
		return Invite{}, ErrSelfInvite
	}
	if s.presence != nil {
		online, err := s.presence.IsOnline(ctx, input.InviteeUserID)
		if err != nil {
			return Invite{}, fmt.Errorf("check invitee presence: %w", err)
		}
		if !online {
			return Invite{}, ErrInviteeOffline
		}
	}
	snapshot, err := s.rooms.GetSnapshot(ctx, input.RoomID)
	if err != nil {
		return Invite{}, err
	}
	inviter := findActiveMember(snapshot.Members, input.InviterUserID)
	if inviter == nil {
		return Invite{}, room.ErrRoomMemberNotFound
	}
	if findActiveMember(snapshot.Members, input.InviteeUserID) != nil {
		return Invite{}, room.ErrAlreadyInRoom
	}
	if snapshot.Room.State != room.StateWaiting {
		return Invite{}, room.ErrRoomNotJoinable
	}
	if snapshot.Room.CurrentUsers >= snapshot.Room.MaxPlayers {
		return Invite{}, room.ErrRoomFull
	}
	existing, err := s.invites.GetPendingByRoomAndInvitee(ctx, input.RoomID, input.InviteeUserID)
	if err == nil {
		if existing.ExpiredAt.After(s.clock.Now()) {
			return Invite{}, ErrInviteDuplicate
		}
		if updateErr := s.invites.UpdateStatus(ctx, existing.ID, InviteStatusExpired, nil); updateErr != nil {
			return Invite{}, fmt.Errorf("expire stale invite: %w", updateErr)
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Invite{}, fmt.Errorf("check pending invite: %w", err)
	}

	now := s.clock.Now()
	created, err := s.invites.Create(ctx, Invite{
		RoomID:          snapshot.Room.ID,
		RoomCode:        snapshot.Room.RoomCode,
		InviterUserID:   input.InviterUserID,
		InviterUsername: input.InviterUsername,
		InviteeUserID:   input.InviteeUserID,
		Status:          InviteStatusPending,
		ExpiredAt:       now.Add(s.inviteTTL),
		CreatedAt:       now,
	})
	if err != nil {
		return Invite{}, fmt.Errorf("create invite: %w", err)
	}
	return created, nil
}

// AcceptInvite 验证邀请后，把受邀玩家加入对应房间。
func (s *Service) AcceptInvite(ctx context.Context, input AcceptInviteInput) (room.Snapshot, error) {
	invite, err := s.loadPendingInvite(ctx, input.InviteID, input.InviteeUserID)
	if err != nil {
		return room.Snapshot{}, err
	}
	snapshot, _, err := s.rooms.JoinRoom(ctx, room.JoinRoomInput{UserID: input.InviteeUserID, RoomID: invite.RoomID})
	if err != nil {
		return room.Snapshot{}, err
	}
	now := s.clock.Now()
	if err := s.invites.UpdateStatus(ctx, invite.ID, InviteStatusAccepted, &now); err != nil {
		return room.Snapshot{}, fmt.Errorf("accept invite: %w", err)
	}
	return snapshot, nil
}

// RejectInvite 把待处理邀请更新为拒绝状态。
func (s *Service) RejectInvite(ctx context.Context, input RejectInviteInput) error {
	invite, err := s.loadPendingInvite(ctx, input.InviteID, input.InviteeUserID)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	if err := s.invites.UpdateStatus(ctx, invite.ID, InviteStatusRejected, &now); err != nil {
		return fmt.Errorf("reject invite: %w", err)
	}
	return nil
}

// loadPendingInvite 读取并校验一条尚可处理的邀请记录。
func (s *Service) loadPendingInvite(ctx context.Context, inviteID int64, inviteeUserID int64) (Invite, error) {
	if inviteID == 0 || inviteeUserID == 0 {
		return Invite{}, room.ErrInvalidRoomInput
	}
	invite, err := s.invites.GetByID(ctx, inviteID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Invite{}, ErrInviteNotFound
		}
		return Invite{}, fmt.Errorf("get invite: %w", err)
	}
	if invite.InviteeUserID != inviteeUserID {
		return Invite{}, room.ErrNotRoomOwner
	}
	if invite.Status != InviteStatusPending {
		return Invite{}, ErrInviteAlreadyHandled
	}
	if !invite.ExpiredAt.After(s.clock.Now()) {
		if err := s.invites.UpdateStatus(ctx, invite.ID, InviteStatusExpired, nil); err != nil {
			return Invite{}, fmt.Errorf("mark invite expired: %w", err)
		}
		return Invite{}, ErrInviteExpired
	}
	return invite, nil
}

// findActiveMember 在房间成员切片里找到一个仍处于有效状态的成员。
func findActiveMember(members []room.Member, userID int64) *room.Member {
	for i := range members {
		if members[i].UserID == userID && members[i].MemberState != room.MemberStateLeft {
			return &members[i]
		}
	}
	return nil
}
