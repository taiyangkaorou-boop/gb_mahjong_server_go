package room

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"
)

// fixedClock 为单测提供可预测的当前时间。
type fixedClock struct {
	now time.Time
}

// Now 返回固定测试时间，便于断言房间事件和状态变更时间。
func (c fixedClock) Now() time.Time {
	return c.now
}

// fakeRepository 是房间仓储的内存测试替身。
type fakeRepository struct {
	rooms           map[int64]Room
	roomCodes       map[string]int64
	members         map[int64][]Member
	usernames       map[int64]string
	createConflicts map[string]int
	nextRoomID      int64
}

// newFakeRepository 创建带房间、成员和房间码索引的测试仓储。
func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		rooms:           make(map[int64]Room),
		roomCodes:       make(map[string]int64),
		members:         make(map[int64][]Member),
		usernames:       make(map[int64]string),
		createConflicts: make(map[string]int),
		nextRoomID:      1,
	}
}

// CreateRoom 在内存中创建房间，并自动写入房主成员记录。
func (r *fakeRepository) CreateRoom(_ context.Context, current Room, ownerUserID int64, joinedAt time.Time) (int64, error) {
	if remaining := r.createConflicts[current.RoomCode]; remaining > 0 {
		r.createConflicts[current.RoomCode] = remaining - 1
		return 0, ErrRoomCodeConflict
	}
	if _, exists := r.roomCodes[current.RoomCode]; exists {
		return 0, ErrRoomCodeConflict
	}
	current.ID = r.nextRoomID
	r.nextRoomID++
	r.rooms[current.ID] = current
	r.roomCodes[current.RoomCode] = current.ID
	r.members[current.ID] = []Member{{
		RoomID:      current.ID,
		UserID:      ownerUserID,
		Username:    r.username(ownerUserID),
		SeatNo:      1,
		MemberState: MemberStateJoined,
		IsOwner:     true,
		JoinedAt:    joinedAt,
	}}
	return current.ID, nil
}

// GetRoomByID 返回指定房间的最新摘要，并补齐当前活跃人数。
func (r *fakeRepository) GetRoomByID(_ context.Context, roomID int64) (Room, error) {
	current, ok := r.rooms[roomID]
	if !ok {
		return Room{}, sql.ErrNoRows
	}
	current.CurrentUsers = int32(len(activeMembers(r.members[roomID])))
	return current, nil
}

// GetRoomByCode 通过房间码读取单个房间。
func (r *fakeRepository) GetRoomByCode(_ context.Context, roomCode string) (Room, error) {
	roomID, ok := r.roomCodes[roomCode]
	if !ok {
		return Room{}, sql.ErrNoRows
	}
	return r.GetRoomByID(context.Background(), roomID)
}

// ListRooms 返回按创建时间倒序排列的可见房间列表。
func (r *fakeRepository) ListRooms(_ context.Context, input ListRoomsInput) ([]Room, error) {
	rooms := make([]Room, 0, len(r.rooms))
	for _, current := range r.rooms {
		if current.State == StateDissolved {
			continue
		}
		if input.PublicOnly && !current.IsPublic {
			continue
		}
		current.CurrentUsers = int32(len(activeMembers(r.members[current.ID])))
		rooms = append(rooms, current)
	}
	slices.SortFunc(rooms, func(a, b Room) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	start := int(input.Offset)
	if start > len(rooms) {
		return []Room{}, nil
	}
	end := len(rooms)
	if input.Limit > 0 && start+int(input.Limit) < end {
		end = start + int(input.Limit)
	}
	return slices.Clone(rooms[start:end]), nil
}

// GetSnapshot 返回房间摘要和成员列表组成的完整快照。
func (r *fakeRepository) GetSnapshot(_ context.Context, roomID int64) (Snapshot, error) {
	current, err := r.GetRoomByID(context.Background(), roomID)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Room: current, Members: slices.Clone(r.members[roomID])}, nil
}

// AddMember 向指定房间追加一条新的活跃成员记录。
func (r *fakeRepository) AddMember(_ context.Context, roomID int64, userID int64, seatNo int32, joinedAt time.Time) error {
	members := r.members[roomID]
	for _, member := range members {
		if member.UserID == userID && member.MemberState != MemberStateLeft {
			return ErrAlreadyInRoom
		}
		if member.SeatNo == seatNo && member.MemberState != MemberStateLeft {
			return ErrSeatOccupied
		}
	}
	r.members[roomID] = append(r.members[roomID], Member{
		RoomID:      roomID,
		UserID:      userID,
		Username:    r.username(userID),
		SeatNo:      seatNo,
		MemberState: MemberStateJoined,
		JoinedAt:    joinedAt,
	})
	return nil
}

// RejoinMember 把已离开的成员恢复为再次入房状态。
func (r *fakeRepository) RejoinMember(_ context.Context, roomID int64, userID int64, seatNo int32, joinedAt time.Time) error {
	for i := range r.members[roomID] {
		member := &r.members[roomID][i]
		if member.UserID != userID || member.MemberState != MemberStateLeft {
			continue
		}
		member.SeatNo = seatNo
		member.MemberState = MemberStateJoined
		member.IsOwner = false
		member.JoinedAt = joinedAt
		member.LeftAt = nil
		return nil
	}
	return sql.ErrNoRows
}

// SetMemberState 更新单个成员的等待阶段状态。
func (r *fakeRepository) SetMemberState(_ context.Context, roomID int64, userID int64, state MemberState) error {
	for i := range r.members[roomID] {
		member := &r.members[roomID][i]
		if member.UserID == userID && member.MemberState != MemberStateLeft {
			member.MemberState = state
			return nil
		}
	}
	return sql.ErrNoRows
}

// LeaveMember 把成员标记为已离开并记录离开时间。
func (r *fakeRepository) LeaveMember(_ context.Context, roomID int64, userID int64, leftAt time.Time) error {
	for i := range r.members[roomID] {
		member := &r.members[roomID][i]
		if member.UserID == userID && member.MemberState != MemberStateLeft {
			member.MemberState = MemberStateLeft
			member.LeftAt = &leftAt
			return nil
		}
	}
	return sql.ErrNoRows
}

// MarkAllMembersLeft 在解散房间时批量清空活跃成员。
func (r *fakeRepository) MarkAllMembersLeft(_ context.Context, roomID int64, leftAt time.Time) error {
	for i := range r.members[roomID] {
		member := &r.members[roomID][i]
		if member.MemberState == MemberStateLeft {
			continue
		}
		member.MemberState = MemberStateLeft
		member.LeftAt = &leftAt
	}
	return nil
}

// TransferOwnership 把房主标记切换到新的用户。
func (r *fakeRepository) TransferOwnership(_ context.Context, roomID int64, newOwnerUserID int64, updatedAt time.Time) error {
	roomRecord, ok := r.rooms[roomID]
	if !ok {
		return sql.ErrNoRows
	}
	found := false
	for i := range r.members[roomID] {
		member := &r.members[roomID][i]
		member.IsOwner = member.UserID == newOwnerUserID
		if member.IsOwner {
			found = true
		}
	}
	if !found {
		return sql.ErrNoRows
	}
	roomRecord.OwnerUserID = newOwnerUserID
	roomRecord.UpdatedAt = updatedAt
	r.rooms[roomID] = roomRecord
	return nil
}

// UpdateRoomLifecycle 更新房间的生命周期字段。
func (r *fakeRepository) UpdateRoomLifecycle(_ context.Context, roomID int64, ownerUserID int64, state State, updatedAt time.Time, closedAt *time.Time) error {
	roomRecord, ok := r.rooms[roomID]
	if !ok {
		return sql.ErrNoRows
	}
	roomRecord.OwnerUserID = ownerUserID
	roomRecord.State = state
	roomRecord.UpdatedAt = updatedAt
	roomRecord.ClosedAt = closedAt
	r.rooms[roomID] = roomRecord
	return nil
}

// username 返回测试中预置的用户名，未命中时给出默认值。
func (r *fakeRepository) username(userID int64) string {
	if username, ok := r.usernames[userID]; ok {
		return username
	}
	return "user"
}

// fakePresenceStore 是房间在线状态的内存测试替身。
type fakePresenceStore struct {
	online map[int64]bool
}

// newFakePresenceStore 创建空的在线状态存储。
func newFakePresenceStore() *fakePresenceStore {
	return &fakePresenceStore{online: make(map[int64]bool)}
}

// SetOnline 把用户标记为在线。
func (s *fakePresenceStore) SetOnline(_ context.Context, userID int64) error {
	s.online[userID] = true
	return nil
}

// SetOffline 把用户标记为离线。
func (s *fakePresenceStore) SetOffline(_ context.Context, userID int64) error {
	delete(s.online, userID)
	return nil
}

// IsOnline 返回指定用户的在线状态。
func (s *fakePresenceStore) IsOnline(_ context.Context, userID int64) (bool, error) {
	return s.online[userID], nil
}

// GetOnlineMap 批量返回用户在线状态映射。
func (s *fakePresenceStore) GetOnlineMap(_ context.Context, userIDs []int64) (map[int64]bool, error) {
	result := make(map[int64]bool, len(userIDs))
	for _, userID := range userIDs {
		result[userID] = s.online[userID]
	}
	return result, nil
}

// fakeRoomRouteStore 是用户当前房间路由的内存测试替身。
type fakeRoomRouteStore struct {
	routes map[int64]int64
}

// newFakeRoomRouteStore 创建空的房间路由缓存。
func newFakeRoomRouteStore() *fakeRoomRouteStore {
	return &fakeRoomRouteStore{routes: make(map[int64]int64)}
}

// GetRoomID 读取指定用户的当前房间路由。
func (s *fakeRoomRouteStore) GetRoomID(_ context.Context, userID int64) (int64, bool, error) {
	roomID, ok := s.routes[userID]
	return roomID, ok, nil
}

// SetRoomID 写入指定用户的当前房间路由。
func (s *fakeRoomRouteStore) SetRoomID(_ context.Context, userID int64, roomID int64) error {
	s.routes[userID] = roomID
	return nil
}

// ClearRoomID 清理指定用户的当前房间路由。
func (s *fakeRoomRouteStore) ClearRoomID(_ context.Context, userID int64) error {
	delete(s.routes, userID)
	return nil
}

// fakeCodeGenerator 返回固定随机串，方便稳定断言房间码行为。
type fakeCodeGenerator struct {
	value string
}

// NewString 返回预置的测试字符串。
func (g fakeCodeGenerator) NewString() string {
	return g.value
}

// newServiceForTest 装配 room 服务单测所需的全部测试替身。
func newServiceForTest(now time.Time) (*Service, *fakeRepository, *fakePresenceStore, *fakeRoomRouteStore) {
	repo := newFakeRepository()
	presence := newFakePresenceStore()
	route := newFakeRoomRouteStore()
	service := NewService(repo, presence, route, fixedClock{now: now}, fakeCodeGenerator{value: "ROOM42"})
	return service, repo, presence, route
}

// TestServiceCreateRoomCreatesOwnerSeatAndRoute 验证创建房间会写入房主座位与路由。
func TestServiceCreateRoomCreatesOwnerSeatAndRoute(t *testing.T) {
	now := time.Date(2026, 3, 28, 10, 0, 0, 0, time.UTC)
	service, repo, _, route := newServiceForTest(now)
	repo.usernames[1] = "owner"

	snapshot, events, err := service.CreateRoom(context.Background(), CreateRoomInput{
		OwnerUserID:   1,
		IsPublic:      true,
		MaxPlayers:    4,
		RoundsLimit:   2,
		PreferredCode: "ab12cd",
	})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if snapshot.Room.RoomCode != "AB12CD" {
		t.Fatalf("房间码不符合预期: %q", snapshot.Room.RoomCode)
	}
	if snapshot.Room.OwnerUserID != 1 || snapshot.Room.CurrentUsers != 1 {
		t.Fatalf("房间基础信息不符合预期: %+v", snapshot.Room)
	}
	member := findMember(snapshot.Members, 1)
	if member == nil || !member.IsOwner || member.SeatNo != 1 {
		t.Fatalf("房主座位快照不符合预期: %+v", snapshot.Members)
	}
	if got := route.routes[1]; got != snapshot.Room.ID {
		t.Fatalf("房主路由未写入当前房间: %d", got)
	}
	if len(events) != 2 || events[0].EventName() != "room.created" || events[1].EventName() != "room.snapshot_changed" {
		t.Fatalf("CreateRoom 事件链不符合预期: %+v", events)
	}
}

// TestServiceJoinRoomAssignsSeatAndOwnerLeaveTransfersOwnership 验证入房分座与房主转移逻辑。
func TestServiceJoinRoomAssignsSeatAndOwnerLeaveTransfersOwnership(t *testing.T) {
	now := time.Date(2026, 3, 28, 10, 30, 0, 0, time.UTC)
	service, repo, _, route := newServiceForTest(now)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, PreferredCode: "ROOM88"})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}

	joined, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomCode: created.Room.RoomCode})
	if err != nil {
		t.Fatalf("JoinRoom 返回错误: %v", err)
	}
	guest := findMember(joined.Members, 2)
	if guest == nil || guest.SeatNo != 2 {
		t.Fatalf("加入后的座位分配不符合预期: %+v", joined.Members)
	}
	if got := route.routes[2]; got != created.Room.ID {
		t.Fatalf("加入用户路由未写入: %d", got)
	}

	afterLeave, events, err := service.LeaveRoom(context.Background(), LeaveRoomInput{UserID: 1, RoomID: created.Room.ID})
	if err != nil {
		t.Fatalf("LeaveRoom 返回错误: %v", err)
	}
	if afterLeave.Room.OwnerUserID != 2 {
		t.Fatalf("房主离开后应转移房主，实际为: %d", afterLeave.Room.OwnerUserID)
	}
	if _, exists := route.routes[1]; exists {
		t.Fatal("离开的房主路由应被清理")
	}
	if len(events) != 1 || events[0].EventName() != "room.player_left" {
		t.Fatalf("LeaveRoom 事件不符合预期: %+v", events)
	}
}

// TestServiceReadyAndCancelReadyUpdateMemberState 验证准备与取消准备会更新成员状态。
func TestServiceReadyAndCancelReadyUpdateMemberState(t *testing.T) {
	now := time.Date(2026, 3, 28, 11, 0, 0, 0, time.UTC)
	service, repo, _, _ := newServiceForTest(now)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, PreferredCode: "ROOM66"})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("JoinRoom 返回错误: %v", err)
	}

	readySnapshot, readyEvents, err := service.Ready(context.Background(), ReadyInput{UserID: 2, RoomID: created.Room.ID})
	if err != nil {
		t.Fatalf("Ready 返回错误: %v", err)
	}
	if member := findMember(readySnapshot.Members, 2); member == nil || member.MemberState != MemberStateReady {
		t.Fatalf("准备后的成员状态不符合预期: %+v", readySnapshot.Members)
	}
	if len(readyEvents) != 2 || readyEvents[0].EventName() != "room.player_ready" {
		t.Fatalf("Ready 事件不符合预期: %+v", readyEvents)
	}

	cancelSnapshot, cancelEvents, err := service.CancelReady(context.Background(), ReadyInput{UserID: 2, RoomID: created.Room.ID})
	if err != nil {
		t.Fatalf("CancelReady 返回错误: %v", err)
	}
	if member := findMember(cancelSnapshot.Members, 2); member == nil || member.MemberState != MemberStateJoined {
		t.Fatalf("取消准备后的成员状态不符合预期: %+v", cancelSnapshot.Members)
	}
	if len(cancelEvents) != 2 || cancelEvents[0].EventName() != "room.player_cancel_ready" {
		t.Fatalf("CancelReady 事件不符合预期: %+v", cancelEvents)
	}
}

// TestServiceDissolveRoomMarksMembersLeftAndClearsRoutes 验证解散房间会清空成员与路由。
func TestServiceDissolveRoomMarksMembersLeftAndClearsRoutes(t *testing.T) {
	now := time.Date(2026, 3, 28, 11, 30, 0, 0, time.UTC)
	service, repo, _, route := newServiceForTest(now)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, PreferredCode: "ROOM55"})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("JoinRoom 返回错误: %v", err)
	}

	events, err := service.DissolveRoom(context.Background(), DissolveRoomInput{UserID: 1, RoomID: created.Room.ID})
	if err != nil {
		t.Fatalf("DissolveRoom 返回错误: %v", err)
	}
	snapshot, err := service.GetSnapshot(context.Background(), created.Room.ID)
	if err != nil {
		t.Fatalf("GetSnapshot 返回错误: %v", err)
	}
	if snapshot.Room.State != StateDissolved {
		t.Fatalf("房间应进入 DISSOLVED，实际为: %s", snapshot.Room.State)
	}
	for _, member := range snapshot.Members {
		if member.MemberState != MemberStateLeft {
			t.Fatalf("解散后所有成员都应为 LEFT: %+v", snapshot.Members)
		}
	}
	if len(route.routes) != 0 {
		t.Fatalf("解散房间后所有路由都应被清理: %+v", route.routes)
	}
	if len(events) != 1 || events[0].EventName() != "room.dissolved" {
		t.Fatalf("DissolveRoom 事件不符合预期: %+v", events)
	}
}

// TestServiceJoinRoomRejectsWhenRoomIsFull 验证满员房间会拒绝新的加入请求。
func TestServiceJoinRoomRejectsWhenRoomIsFull(t *testing.T) {
	now := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)
	service, repo, _, _ := newServiceForTest(now)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"
	repo.usernames[3] = "overflow"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{
		OwnerUserID:   1,
		MaxPlayers:    2,
		PreferredCode: "ROOM22",
	})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("第二位玩家 JoinRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 3, RoomID: created.Room.ID}); !errors.Is(err, ErrRoomFull) {
		t.Fatalf("房间满员时应返回 ErrRoomFull，实际为: %v", err)
	}
}
