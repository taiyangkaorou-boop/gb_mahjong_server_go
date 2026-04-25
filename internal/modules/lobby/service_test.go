package lobby

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// fixedClock 为单测提供可预测的当前时间。
type fixedClock struct {
	now time.Time
}

// Now 返回固定测试时间，便于断言邀请过期与处理时间。
func (c fixedClock) Now() time.Time {
	return c.now
}

// fakeInviteRepository 是邀请仓储的内存测试替身。
type fakeInviteRepository struct {
	invites map[int64]Invite
	nextID  int64
}

// newFakeInviteRepository 创建带自增主键的邀请测试仓储。
func newFakeInviteRepository() *fakeInviteRepository {
	return &fakeInviteRepository{
		invites: make(map[int64]Invite),
		nextID:  1,
	}
}

// Create 在内存中保存邀请，并模拟数据库分配自增 ID。
func (r *fakeInviteRepository) Create(_ context.Context, invite Invite) (Invite, error) {
	invite.ID = r.nextID
	r.nextID++
	r.invites[invite.ID] = invite
	return invite, nil
}

// GetByID 按邀请主键读取内存中的邀请记录。
func (r *fakeInviteRepository) GetByID(_ context.Context, inviteID int64) (Invite, error) {
	invite, ok := r.invites[inviteID]
	if !ok {
		return Invite{}, sql.ErrNoRows
	}
	return invite, nil
}

// GetPendingByRoomAndInvitee 查找同房间同受邀人的待处理邀请。
func (r *fakeInviteRepository) GetPendingByRoomAndInvitee(_ context.Context, roomID int64, inviteeUserID int64) (Invite, error) {
	for _, invite := range r.invites {
		if invite.RoomID == roomID && invite.InviteeUserID == inviteeUserID && invite.Status == InviteStatusPending {
			return invite, nil
		}
	}
	return Invite{}, sql.ErrNoRows
}

// UpdateStatus 更新邀请状态，并在需要时补上处理时间。
func (r *fakeInviteRepository) UpdateStatus(_ context.Context, inviteID int64, status InviteStatus, handledAt *time.Time) error {
	invite, ok := r.invites[inviteID]
	if !ok {
		return sql.ErrNoRows
	}
	invite.Status = status
	if handledAt != nil {
		invite.HandledAt = handledAt
	}
	r.invites[inviteID] = invite
	return nil
}

// fakeRoomService 是房间服务的最小测试替身。
type fakeRoomService struct {
	listResult   []room.Room
	snapshots    map[int64]room.Snapshot
	joinResult   room.Snapshot
	joinErr      error
	joinedInputs []room.JoinRoomInput
}

// newFakeRoomService 创建默认空状态的房间服务替身。
func newFakeRoomService() *fakeRoomService {
	return &fakeRoomService{snapshots: make(map[int64]room.Snapshot)}
}

// ListRooms 按测试输入返回预置的大厅房间列表。
func (s *fakeRoomService) ListRooms(_ context.Context, input room.ListRoomsInput) ([]room.Room, error) {
	if input.PublicOnly {
		filtered := make([]room.Room, 0, len(s.listResult))
		for _, current := range s.listResult {
			if current.IsPublic {
				filtered = append(filtered, current)
			}
		}
		return filtered, nil
	}
	return s.listResult, nil
}

// GetSnapshot 返回预置的房间快照。
func (s *fakeRoomService) GetSnapshot(_ context.Context, roomID int64) (room.Snapshot, error) {
	snapshot, ok := s.snapshots[roomID]
	if !ok {
		return room.Snapshot{}, room.ErrRoomNotFound
	}
	return snapshot, nil
}

// JoinRoom 记录加入参数，并返回预置的加入结果。
func (s *fakeRoomService) JoinRoom(_ context.Context, input room.JoinRoomInput) (room.Snapshot, []room.DomainEvent, error) {
	s.joinedInputs = append(s.joinedInputs, input)
	if s.joinErr != nil {
		return room.Snapshot{}, nil, s.joinErr
	}
	return s.joinResult, nil, nil
}

// fakePresenceStore 是在线状态存储的内存测试替身。
type fakePresenceStore struct {
	online map[int64]bool
}

// newFakePresenceStore 创建空的在线状态测试存储。
func newFakePresenceStore() *fakePresenceStore {
	return &fakePresenceStore{online: make(map[int64]bool)}
}

// SetOnline 把用户标记为在线。
func (s *fakePresenceStore) SetOnline(_ context.Context, userID int64) error {
	s.online[userID] = true
	return nil
}

// SetOffline 把用户从在线集合中移除。
func (s *fakePresenceStore) SetOffline(_ context.Context, userID int64) error {
	delete(s.online, userID)
	return nil
}

// IsOnline 返回指定用户当前是否在线。
func (s *fakePresenceStore) IsOnline(_ context.Context, userID int64) (bool, error) {
	return s.online[userID], nil
}

// GetOnlineMap 批量返回一组用户的在线状态映射。
func (s *fakePresenceStore) GetOnlineMap(_ context.Context, userIDs []int64) (map[int64]bool, error) {
	result := make(map[int64]bool, len(userIDs))
	for _, userID := range userIDs {
		result[userID] = s.online[userID]
	}
	return result, nil
}

// newServiceForTest 装配 lobby 服务单测所需的全部测试替身。
func newServiceForTest(now time.Time) (*Service, *fakeRoomService, *fakeInviteRepository, *fakePresenceStore) {
	rooms := newFakeRoomService()
	invites := newFakeInviteRepository()
	presence := newFakePresenceStore()
	service := NewService(rooms, invites, presence, fixedClock{now: now})
	return service, rooms, invites, presence
}

// TestServiceInviteUserCreatesPendingInvite 验证邀请创建成功后会返回待处理记录。
func TestServiceInviteUserCreatesPendingInvite(t *testing.T) {
	now := time.Date(2026, 3, 28, 13, 0, 0, 0, time.UTC)
	service, rooms, _, presence := newServiceForTest(now)
	presence.online[2] = true
	rooms.snapshots[100] = room.Snapshot{
		Room: room.Room{ID: 100, RoomCode: "ROOM01", State: room.StateWaiting, MaxPlayers: 4, CurrentUsers: 1},
		Members: []room.Member{
			{RoomID: 100, UserID: 1, Username: "owner", SeatNo: 1, MemberState: room.MemberStateJoined, IsOwner: true},
		},
	}

	invite, err := service.InviteUser(context.Background(), InviteUserInput{
		RoomID:          100,
		InviterUserID:   1,
		InviterUsername: "owner",
		InviteeUserID:   2,
	})
	if err != nil {
		t.Fatalf("InviteUser 返回错误: %v", err)
	}
	if invite.ID == 0 || invite.Status != InviteStatusPending {
		t.Fatalf("邀请对象不符合预期: %+v", invite)
	}
	if invite.RoomCode != "ROOM01" || invite.InviterUsername != "owner" {
		t.Fatalf("邀请展示字段不符合预期: %+v", invite)
	}
}

// TestServiceInviteUserRejectsDuplicatePendingInvite 验证重复待处理邀请会被拦截。
func TestServiceInviteUserRejectsDuplicatePendingInvite(t *testing.T) {
	now := time.Date(2026, 3, 28, 13, 10, 0, 0, time.UTC)
	service, rooms, invites, presence := newServiceForTest(now)
	presence.online[2] = true
	rooms.snapshots[100] = room.Snapshot{
		Room: room.Room{ID: 100, RoomCode: "ROOM01", State: room.StateWaiting, MaxPlayers: 4, CurrentUsers: 1},
		Members: []room.Member{
			{RoomID: 100, UserID: 1, Username: "owner", SeatNo: 1, MemberState: room.MemberStateJoined, IsOwner: true},
		},
	}
	existing, err := invites.Create(context.Background(), Invite{
		RoomID:          100,
		RoomCode:        "ROOM01",
		InviterUserID:   1,
		InviterUsername: "owner",
		InviteeUserID:   2,
		Status:          InviteStatusPending,
		CreatedAt:       now.Add(-time.Minute),
		ExpiredAt:       now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("预置邀请失败: %v", err)
	}

	_, err = service.InviteUser(context.Background(), InviteUserInput{
		RoomID:          100,
		InviterUserID:   1,
		InviterUsername: "owner",
		InviteeUserID:   2,
	})
	if !errors.Is(err, ErrInviteDuplicate) {
		t.Fatalf("重复邀请应返回 ErrInviteDuplicate，实际为: %v", err)
	}
	reloaded, err := invites.GetByID(context.Background(), existing.ID)
	if err != nil {
		t.Fatalf("重新读取邀请失败: %v", err)
	}
	if reloaded.Status != InviteStatusPending {
		t.Fatalf("重复邀请不应修改现有待处理邀请状态: %+v", reloaded)
	}
}

// TestServiceAcceptInviteMarksInviteAcceptedAndJoinsRoom 验证接受邀请会联动入房并更新状态。
func TestServiceAcceptInviteMarksInviteAcceptedAndJoinsRoom(t *testing.T) {
	now := time.Date(2026, 3, 28, 13, 20, 0, 0, time.UTC)
	service, rooms, invites, _ := newServiceForTest(now)
	acceptedSnapshot := room.Snapshot{
		Room: room.Room{ID: 100, RoomCode: "ROOM01", State: room.StateWaiting, CurrentUsers: 2},
		Members: []room.Member{
			{RoomID: 100, UserID: 1, Username: "owner", SeatNo: 1, MemberState: room.MemberStateJoined, IsOwner: true},
			{RoomID: 100, UserID: 2, Username: "guest", SeatNo: 2, MemberState: room.MemberStateJoined},
		},
	}
	rooms.joinResult = acceptedSnapshot
	invite, err := invites.Create(context.Background(), Invite{
		RoomID:          100,
		RoomCode:        "ROOM01",
		InviterUserID:   1,
		InviterUsername: "owner",
		InviteeUserID:   2,
		Status:          InviteStatusPending,
		CreatedAt:       now,
		ExpiredAt:       now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("预置邀请失败: %v", err)
	}

	snapshot, err := service.AcceptInvite(context.Background(), AcceptInviteInput{InviteID: invite.ID, InviteeUserID: 2})
	if err != nil {
		t.Fatalf("AcceptInvite 返回错误: %v", err)
	}
	if len(rooms.joinedInputs) != 1 || rooms.joinedInputs[0].RoomID != 100 || rooms.joinedInputs[0].UserID != 2 {
		t.Fatalf("AcceptInvite 应调用 JoinRoom，实际为: %+v", rooms.joinedInputs)
	}
	reloaded, err := invites.GetByID(context.Background(), invite.ID)
	if err != nil {
		t.Fatalf("重新读取邀请失败: %v", err)
	}
	if reloaded.Status != InviteStatusAccepted || reloaded.HandledAt == nil {
		t.Fatalf("邀请接受后状态不符合预期: %+v", reloaded)
	}
	if snapshot.Room.CurrentUsers != 2 {
		t.Fatalf("接受邀请返回的房间快照不符合预期: %+v", snapshot)
	}
}

// TestServiceRejectInviteMarksInviteRejected 验证拒绝邀请会把状态更新为 REJECTED。
func TestServiceRejectInviteMarksInviteRejected(t *testing.T) {
	now := time.Date(2026, 3, 28, 13, 30, 0, 0, time.UTC)
	service, _, invites, _ := newServiceForTest(now)
	invite, err := invites.Create(context.Background(), Invite{
		RoomID:          100,
		RoomCode:        "ROOM01",
		InviterUserID:   1,
		InviterUsername: "owner",
		InviteeUserID:   2,
		Status:          InviteStatusPending,
		CreatedAt:       now,
		ExpiredAt:       now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("预置邀请失败: %v", err)
	}

	if err := service.RejectInvite(context.Background(), RejectInviteInput{InviteID: invite.ID, InviteeUserID: 2}); err != nil {
		t.Fatalf("RejectInvite 返回错误: %v", err)
	}
	reloaded, err := invites.GetByID(context.Background(), invite.ID)
	if err != nil {
		t.Fatalf("重新读取邀请失败: %v", err)
	}
	if reloaded.Status != InviteStatusRejected || reloaded.HandledAt == nil {
		t.Fatalf("邀请拒绝后状态不符合预期: %+v", reloaded)
	}
}
