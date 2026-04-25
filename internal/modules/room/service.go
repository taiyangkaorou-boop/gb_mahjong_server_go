package room

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/game"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
)

// Service 负责房间读取能力与 Room Actor 路由门面。
type Service struct {
	repo            Repository
	presence        PresenceStore
	route           RoomRouteStore
	clock           clock.Clock
	codeGen         CodeGenerator
	codeTries       int
	matchRepo       MatchRepository
	matchEvents     MatchEventRepository
	rules           rules.RuleEngine
	idleTimeout     time.Duration
	discardTimeout  time.Duration
	responseTimeout time.Duration
	actors          *Manager
}

// NewService 创建 room 模块服务实例，并默认装配 M4 所需的 Actor 运行时。
func NewService(repo Repository, presence PresenceStore, route RoomRouteStore, clock clock.Clock, codeGen CodeGenerator, opts ...ServiceOption) *Service {
	service := &Service{
		repo:            repo,
		presence:        presence,
		route:           route,
		clock:           clock,
		codeGen:         codeGen,
		codeTries:       5,
		matchRepo:       &noopMatchRepository{},
		matchEvents:     &noopMatchEventRepository{},
		rules:           rules.MockRuleEngine{},
		idleTimeout:     defaultActorIdleTimeout,
		discardTimeout:  defaultDiscardTimeout,
		responseTimeout: defaultResponseTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(service)
		}
	}
	service.actors = NewManager(
		service.repo,
		service.matchRepo,
		service.matchEvents,
		service.presence,
		service.route,
		service.rules,
		service.clock,
		service.idleTimeout,
		service.discardTimeout,
		service.responseTimeout,
	)
	return service
}

// ListRooms 返回大厅可见房间的摘要列表。
func (s *Service) ListRooms(ctx context.Context, input ListRoomsInput) ([]Room, error) {
	if input.Limit <= 0 {
		input.Limit = 20
	}
	if input.Offset < 0 {
		input.Offset = 0
	}
	rooms, err := s.repo.ListRooms(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	return rooms, nil
}

// GetSnapshot 返回单个房间的完整快照，并补齐成员在线状态。
func (s *Service) GetSnapshot(ctx context.Context, roomID int64) (Snapshot, error) {
	snapshot, err := s.repo.GetSnapshot(ctx, roomID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Snapshot{}, ErrRoomNotFound
		}
		return Snapshot{}, fmt.Errorf("get room snapshot: %w", err)
	}
	return s.hydrateOnlineState(ctx, snapshot)
}

// CreateRoom 创建房间并把房主作为 1 号座位写入成员表。
func (s *Service) CreateRoom(ctx context.Context, input CreateRoomInput) (Snapshot, []DomainEvent, error) {
	if input.OwnerUserID == 0 {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}
	if _, ok, err := s.currentRoomID(ctx, input.OwnerUserID); err != nil {
		return Snapshot{}, nil, err
	} else if ok {
		return Snapshot{}, nil, ErrAlreadyInRoom
	}

	room := Room{
		OwnerUserID:  input.OwnerUserID,
		State:        StateWaiting,
		IsPublic:     input.IsPublic,
		MaxPlayers:   normalizedMaxPlayers(input.MaxPlayers),
		RuleSet:      normalizedRuleSet(input.RuleSet),
		RoundsLimit:  normalizedRoundsLimit(input.RoundsLimit),
		AllowMidJoin: input.AllowMidJoin,
		CreatedAt:    s.clock.Now(),
		UpdatedAt:    s.clock.Now(),
	}

	var roomID int64
	var err error
	for i := 0; i < s.codeTries; i++ {
		room.RoomCode = s.nextRoomCode(input.PreferredCode, i)
		roomID, err = s.repo.CreateRoom(ctx, room, input.OwnerUserID, room.CreatedAt)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrRoomCodeConflict) {
			return Snapshot{}, nil, fmt.Errorf("create room: %w", err)
		}
	}
	if roomID == 0 {
		return Snapshot{}, nil, ErrRoomCodeConflict
	}
	if err := s.setCurrentRoom(ctx, input.OwnerUserID, roomID); err != nil {
		return Snapshot{}, nil, err
	}
	if err := s.actors.Create(ctx, roomID); err != nil {
		return Snapshot{}, nil, fmt.Errorf("create room actor: %w", err)
	}
	return s.snapshotWithEvent(ctx, roomID, RoomCreatedEvent{BaseEvent: BaseEvent{Name: "room.created"}, RoomID: roomID})
}

// JoinRoom 允许用户通过 room_id 或房间码进入等待中的房间。
func (s *Service) JoinRoom(ctx context.Context, input JoinRoomInput) (Snapshot, []DomainEvent, error) {
	if input.UserID == 0 || (input.RoomID == 0 && strings.TrimSpace(input.RoomCode) == "") {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}
	if input.RoomID != 0 && strings.TrimSpace(input.RoomCode) != "" {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}

	targetRoom, err := s.resolveRoom(ctx, input.RoomID, input.RoomCode)
	if err != nil {
		return Snapshot{}, nil, err
	}
	if currentRoomID, ok, err := s.currentRoomID(ctx, input.UserID); err != nil {
		return Snapshot{}, nil, err
	} else if ok {
		if currentRoomID == targetRoom.ID {
			return Snapshot{}, nil, ErrAlreadyInRoom
		}
		return Snapshot{}, nil, ErrAlreadyInRoom
	}

	events, err := s.actors.Submit(ctx, targetRoom.ID, JoinRoomCommand{
		BaseCommand: BaseCommand{Name: "room.join"},
		Input:       JoinRoomInput{UserID: input.UserID, RoomID: targetRoom.ID},
	})
	if err != nil {
		return Snapshot{}, nil, err
	}
	snapshot, err := s.GetSnapshot(ctx, targetRoom.ID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return snapshot, events, nil
}

// LeaveRoom 允许成员主动退出房间，并处理房主迁移或空房解散。
func (s *Service) LeaveRoom(ctx context.Context, input LeaveRoomInput) (Snapshot, []DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}

	events, err := s.actors.Submit(ctx, input.RoomID, LeaveRoomCommand{
		BaseCommand: BaseCommand{Name: "room.leave"},
		Input:       input,
	})
	if err != nil {
		return Snapshot{}, nil, err
	}
	snapshot, err := s.GetSnapshot(ctx, input.RoomID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return snapshot, events, nil
}

// Ready 将指定成员状态切换为 READY。
func (s *Service) Ready(ctx context.Context, input ReadyInput) (Snapshot, []DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}
	events, err := s.actors.Submit(ctx, input.RoomID, ReadyCommand{
		BaseCommand: BaseCommand{Name: "room.ready"},
		Input:       input,
	})
	if err != nil {
		return Snapshot{}, nil, err
	}
	snapshot, err := s.GetSnapshot(ctx, input.RoomID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return snapshot, events, nil
}

// CancelReady 将指定成员状态切回 JOINED。
func (s *Service) CancelReady(ctx context.Context, input ReadyInput) (Snapshot, []DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}
	events, err := s.actors.Submit(ctx, input.RoomID, CancelReadyCommand{
		BaseCommand: BaseCommand{Name: "room.cancel_ready"},
		Input:       input,
	})
	if err != nil {
		return Snapshot{}, nil, err
	}
	snapshot, err := s.GetSnapshot(ctx, input.RoomID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return snapshot, events, nil
}

// DissolveRoom 允许房主主动解散房间并清空成员路由映射。
func (s *Service) DissolveRoom(ctx context.Context, input DissolveRoomInput) ([]DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 {
		return nil, ErrInvalidRoomInput
	}
	return s.actors.Submit(ctx, input.RoomID, DissolveRoomCommand{
		BaseCommand: BaseCommand{Name: "room.dissolve"},
		Input:       input,
	})
}

// DiscardTile 把客户端出牌请求投递到对应房间的 Actor。
func (s *Service) DiscardTile(ctx context.Context, input DiscardTileInput) ([]DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 || input.ActionID == "" || input.TileCode == 0 {
		return nil, ErrInvalidAction
	}
	return s.actors.Submit(ctx, input.RoomID, DiscardTileCommand{
		BaseCommand: BaseCommand{Name: "game.discard"},
		Input:       input,
	})
}

// ClaimAction 把客户端动作声明请求投递到对应房间的 Actor。
func (s *Service) ClaimAction(ctx context.Context, input ClaimActionInput) ([]DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 || input.ActionID == "" {
		return nil, ErrInvalidAction
	}
	return s.actors.Submit(ctx, input.RoomID, ClaimActionCommand{
		BaseCommand: BaseCommand{Name: "game.claim"},
		Input:       input,
	})
}

// PassAction 把客户端放弃动作请求投递到对应房间的 Actor。
func (s *Service) PassAction(ctx context.Context, input PassActionInput) ([]DomainEvent, error) {
	if input.UserID == 0 || input.RoomID == 0 || input.ActionID == "" {
		return nil, ErrInvalidAction
	}
	return s.actors.Submit(ctx, input.RoomID, PassActionCommand{
		BaseCommand: BaseCommand{Name: "game.pass"},
		Input:       input,
	})
}

// CurrentRoomID 返回指定用户当前所在房间的辅助路由信息。
func (s *Service) CurrentRoomID(ctx context.Context, userID int64) (int64, bool, error) {
	if userID == 0 {
		return 0, false, ErrInvalidRoomInput
	}
	return s.currentRoomID(ctx, userID)
}

// ReconnectSnapshot 返回断线重连所需的房间快照和按用户裁剪后的对局视图。
func (s *Service) ReconnectSnapshot(ctx context.Context, userID int64, roomID int64) (Snapshot, *game.SnapshotView, error) {
	if userID == 0 || roomID == 0 {
		return Snapshot{}, nil, ErrInvalidRoomInput
	}
	currentRoomID, ok, err := s.currentRoomID(ctx, userID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	if ok && currentRoomID != roomID {
		return Snapshot{}, nil, ErrRoomNotFound
	}

	snapshot, err := s.GetSnapshot(ctx, roomID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	member := findMember(snapshot.Members, userID)
	if member == nil || member.MemberState == MemberStateLeft {
		return Snapshot{}, nil, ErrRoomMemberNotFound
	}

	currentActor, err := s.actors.ensureActor(ctx, roomID)
	if err != nil {
		return snapshot, nil, nil
	}
	currentActor.stateMu.RLock()
	defer currentActor.stateMu.RUnlock()
	if currentActor.state.match == nil {
		return snapshot, nil, nil
	}

	view := buildReconnectView(currentActor.state.match, userID, member.SeatNo)
	return snapshot, &view, nil
}

// resolveRoom 根据 room_id 或 room_code 解析房间。
func (s *Service) resolveRoom(ctx context.Context, roomID int64, roomCode string) (Room, error) {
	var (
		room Room
		err  error
	)
	if roomID != 0 {
		room, err = s.repo.GetRoomByID(ctx, roomID)
	} else {
		room, err = s.repo.GetRoomByCode(ctx, strings.TrimSpace(roomCode))
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Room{}, ErrRoomNotFound
		}
		return Room{}, fmt.Errorf("resolve room: %w", err)
	}
	return room, nil
}

// snapshotWithEvent 拉取最新快照并和单个领域事件一起返回。
func (s *Service) snapshotWithEvent(ctx context.Context, roomID int64, event DomainEvent) (Snapshot, []DomainEvent, error) {
	snapshot, err := s.GetSnapshot(ctx, roomID)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return snapshot, []DomainEvent{event, RoomSnapshotChangedEvent{BaseEvent: BaseEvent{Name: "room.snapshot_changed"}, RoomID: roomID}}, nil
}

// hydrateOnlineState 用 PresenceStore 的实时数据补齐成员在线态。
func (s *Service) hydrateOnlineState(ctx context.Context, snapshot Snapshot) (Snapshot, error) {
	if s.presence == nil || len(snapshot.Members) == 0 {
		return snapshot, nil
	}
	userIDs := make([]int64, 0, len(snapshot.Members))
	for _, member := range snapshot.Members {
		userIDs = append(userIDs, member.UserID)
	}
	onlineMap, err := s.presence.GetOnlineMap(ctx, userIDs)
	if err != nil {
		return Snapshot{}, fmt.Errorf("get online map: %w", err)
	}
	for i := range snapshot.Members {
		snapshot.Members[i].IsOnline = onlineMap[snapshot.Members[i].UserID]
	}
	return snapshot, nil
}

// currentRoomID 读取当前用户缓存的房间路由信息。
func (s *Service) currentRoomID(ctx context.Context, userID int64) (int64, bool, error) {
	if s.route == nil {
		return 0, false, nil
	}
	roomID, ok, err := s.route.GetRoomID(ctx, userID)
	if err != nil {
		return 0, false, fmt.Errorf("get current room route: %w", err)
	}
	return roomID, ok, nil
}

// setCurrentRoom 更新用户当前所在房间的缓存路由。
func (s *Service) setCurrentRoom(ctx context.Context, userID int64, roomID int64) error {
	if s.route == nil {
		return nil
	}
	if err := s.route.SetRoomID(ctx, userID, roomID); err != nil {
		return fmt.Errorf("set current room route: %w", err)
	}
	return nil
}

// clearCurrentRoom 清除用户当前所在房间的缓存路由。
func (s *Service) clearCurrentRoom(ctx context.Context, userID int64) error {
	if s.route == nil {
		return nil
	}
	if err := s.route.ClearRoomID(ctx, userID); err != nil {
		return fmt.Errorf("clear current room route: %w", err)
	}
	return nil
}

// nextRoomCode 返回本次创建房间可尝试使用的房间码。
func (s *Service) nextRoomCode(preferred string, attempt int) string {
	if attempt == 0 && strings.TrimSpace(preferred) != "" {
		return strings.ToUpper(strings.TrimSpace(preferred))
	}
	return GenerateRoomCode(s.codeGen)
}

// roomJoinable 判断房间当前是否允许继续加入。
func roomJoinable(room Room) bool {
	if room.State == StateDissolved {
		return false
	}
	if room.State == StatePlaying {
		return room.AllowMidJoin
	}
	return room.State == StateWaiting
}

// normalizedMaxPlayers 对创建房间的人数配置做默认值和边界收敛。
func normalizedMaxPlayers(value int32) int32 {
	if value <= 0 {
		return DefaultMaxPlayers
	}
	if value > DefaultMaxPlayers {
		return DefaultMaxPlayers
	}
	if value < 2 {
		return 2
	}
	return value
}

// normalizedRuleSet 对空规则版本使用 V1 默认值。
func normalizedRuleSet(value string) string {
	if strings.TrimSpace(value) == "" {
		return DefaultRuleSet
	}
	return strings.TrimSpace(value)
}

// normalizedRoundsLimit 对空或非法局数使用默认值。
func normalizedRoundsLimit(value int32) int32 {
	if value <= 0 {
		return DefaultRoundsLimit
	}
	return value
}

// nextAvailableSeat 选择当前最小可用座位号。
func nextAvailableSeat(members []Member, maxPlayers int32) int32 {
	occupied := make(map[int32]struct{}, len(members))
	for _, member := range members {
		if member.MemberState == MemberStateLeft {
			continue
		}
		occupied[member.SeatNo] = struct{}{}
	}
	for seat := int32(1); seat <= maxPlayers; seat++ {
		if _, exists := occupied[seat]; !exists {
			return seat
		}
	}
	return 0
}

// activeMembers 返回仍占据房间席位的成员列表，并按 seat_no 排序。
func activeMembers(members []Member) []Member {
	result := make([]Member, 0, len(members))
	for _, member := range members {
		if member.MemberState == MemberStateLeft {
			continue
		}
		result = append(result, member)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].SeatNo < result[j].SeatNo
	})
	return result
}

// findMember 从成员切片中按 user_id 查找单个成员。
func findMember(members []Member, userID int64) *Member {
	for i := range members {
		if members[i].UserID == userID {
			return &members[i]
		}
	}
	return nil
}

// buildReconnectView 根据 Actor 当前状态构造某个用户的重连对局视图。
func buildReconnectView(match *game.Match, userID int64, seatNo int32) game.SnapshotView {
	options := []game.ActionOption(nil)
	switch match.State {
	case game.MatchStateWaitDiscard:
		if match.CurrentTurnSeat == seatNo && match.CurrentActionID != "" {
			if player := match.PlayerBySeat(seatNo); player != nil {
				options = []game.ActionOption{{
					ActionID:   match.CurrentActionID,
					ActionType: game.ActionTypeDiscard,
					Tiles:      append([]game.Tile(nil), player.HandTiles...),
				}}
			}
		}
	case game.MatchStateWaitAction:
		if match.ResponseWindow != nil {
			if current, ok := match.ResponseWindow.OptionsBySeat[seatNo]; ok {
				options = append([]game.ActionOption(nil), current...)
			}
		}
	}
	return game.BuildView(match, userID, options)
}
