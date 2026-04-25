package room

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/game"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// fakeMatchRepository 是 Actor 单测使用的对局仓储替身。
type fakeMatchRepository struct {
	nextID      int64
	created     []MatchRecord
	createdSets [][]MatchPlayerRecord
	updated     []string
	finals      [][]MatchPlayerFinalScore
}

// CreateMatch 记录新建对局请求，并返回自增主键。
func (r *fakeMatchRepository) CreateMatch(_ context.Context, record MatchRecord, players []MatchPlayerRecord) (int64, error) {
	r.nextID++
	r.created = append(r.created, record)
	r.createdSets = append(r.createdSets, append([]MatchPlayerRecord(nil), players...))
	return r.nextID, nil
}

// UpdateMatchState 记录对局状态回写。
func (r *fakeMatchRepository) UpdateMatchState(_ context.Context, _ int64, state string, _ *time.Time) error {
	r.updated = append(r.updated, state)
	return nil
}

// UpdatePlayerFinalScores 记录最终分数回写请求。
func (r *fakeMatchRepository) UpdatePlayerFinalScores(_ context.Context, _ int64, scores []MatchPlayerFinalScore) error {
	r.finals = append(r.finals, append([]MatchPlayerFinalScore(nil), scores...))
	return nil
}

// fakeMatchEventRepository 是 Actor 单测使用的事件日志替身。
type fakeMatchEventRepository struct {
	events []MatchEventRecord
}

// Append 记录一条事件日志。
func (r *fakeMatchEventRepository) Append(_ context.Context, record MatchEventRecord) error {
	r.events = append(r.events, record)
	return nil
}

// newActorServiceForTest 创建带真实 Actor 运行时与假持久化实现的 room 服务。
func newActorServiceForTest(now time.Time, maxPlayers int32, discardTimeout, responseTimeout time.Duration) (*Service, *fakeRepository, *fakeMatchRepository, *fakeMatchEventRepository) {
	repo := newFakeRepository()
	presence := newFakePresenceStore()
	route := newFakeRoomRouteStore()
	matchRepo := &fakeMatchRepository{}
	matchEvents := &fakeMatchEventRepository{}
	service := NewService(
		repo,
		presence,
		route,
		fixedClock{now: now},
		fakeCodeGenerator{value: "ROOM42"},
		WithMatchPersistence(matchRepo, matchEvents),
		WithRuleEngine(rules.MockRuleEngine{}),
		WithActorTimeouts(time.Minute, discardTimeout, responseTimeout),
	)
	_ = maxPlayers
	return service, repo, matchRepo, matchEvents
}

// TestActorAutoStartsMatchWhenRoomIsFullAndReady 验证满员且全员准备后会自动开局。
func TestActorAutoStartsMatchWhenRoomIsFullAndReady(t *testing.T) {
	now := time.Date(2026, 3, 28, 16, 0, 0, 0, time.UTC)
	service, repo, matchRepo, matchEvents := newActorServiceForTest(now, 2, time.Second, time.Second)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, MaxPlayers: 2, PreferredCode: "ROOM21"})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("JoinRoom 返回错误: %v", err)
	}
	if _, _, err := service.Ready(context.Background(), ReadyInput{UserID: 1, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("owner Ready 返回错误: %v", err)
	}

	snapshot, events, err := service.Ready(context.Background(), ReadyInput{UserID: 2, RoomID: created.Room.ID})
	if err != nil {
		t.Fatalf("guest Ready 返回错误: %v", err)
	}
	if snapshot.Room.State != StatePlaying {
		t.Fatalf("满员全员准备后房间应进入 PLAYING，实际为: %s", snapshot.Room.State)
	}
	for _, member := range snapshot.Members {
		if member.MemberState != MemberStatePlaying {
			t.Fatalf("开局后所有成员都应进入 PLAYING: %+v", snapshot.Members)
		}
	}
	if !containsEventName(events, "game.match_started") || !containsEventName(events, "game.action_window_opened") {
		t.Fatalf("自动开局事件链不完整: %+v", events)
	}
	if len(matchRepo.created) != 1 || len(matchEvents.events) < 2 {
		t.Fatalf("自动开局后应写入 matches 与 match_events: created=%d events=%d", len(matchRepo.created), len(matchEvents.events))
	}
}

// TestActorTimeoutsAdvanceMatch 验证出牌超时与响应超时都能推进最小对局流程。
func TestActorTimeoutsAdvanceMatch(t *testing.T) {
	now := time.Date(2026, 3, 28, 16, 10, 0, 0, time.UTC)
	service, repo, _, _ := newActorServiceForTest(now, 2, 120*time.Millisecond, 20*time.Millisecond)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, MaxPlayers: 2, PreferredCode: "ROOM22"})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("JoinRoom 返回错误: %v", err)
	}
	if _, _, err := service.Ready(context.Background(), ReadyInput{UserID: 1, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("owner Ready 返回错误: %v", err)
	}
	if _, _, err := service.Ready(context.Background(), ReadyInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("guest Ready 返回错误: %v", err)
	}

	waitForActor(t, time.Second, func() bool {
		service.actors.mu.Lock()
		current := service.actors.actors[created.Room.ID]
		service.actors.mu.Unlock()
		if current == nil {
			return false
		}

		current.stateMu.RLock()
		defer current.stateMu.RUnlock()
		return current.state.match != nil &&
			current.state.match.State == game.MatchStateWaitDiscard &&
			current.state.match.CurrentTurnSeat == 2 &&
			current.state.match.LatestDiscard != nil
	})
}

// TestActorRejectsInvalidActionAndRemovesStoppedRoom 验证非法动作会被拦截，解散后 Actor 会被回收。
func TestActorRejectsInvalidActionAndRemovesStoppedRoom(t *testing.T) {
	now := time.Date(2026, 3, 28, 16, 20, 0, 0, time.UTC)
	service, repo, _, _ := newActorServiceForTest(now, 2, time.Second, time.Second)
	repo.usernames[1] = "owner"
	repo.usernames[2] = "guest"

	created, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, MaxPlayers: 2, PreferredCode: "ROOM23"})
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}
	if _, _, err := service.JoinRoom(context.Background(), JoinRoomInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("JoinRoom 返回错误: %v", err)
	}
	if _, _, err := service.Ready(context.Background(), ReadyInput{UserID: 1, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("owner Ready 返回错误: %v", err)
	}
	if _, _, err := service.Ready(context.Background(), ReadyInput{UserID: 2, RoomID: created.Room.ID}); err != nil {
		t.Fatalf("guest Ready 返回错误: %v", err)
	}

	service.actors.mu.Lock()
	actor := service.actors.actors[created.Room.ID]
	service.actors.mu.Unlock()
	if actor == nil {
		t.Fatal("自动开局后应持有活跃 Actor 和对局状态")
	}
	actor.stateMu.RLock()
	if actor.state.match == nil {
		actor.stateMu.RUnlock()
		t.Fatal("自动开局后应持有活跃 Actor 和对局状态")
	}
	actionID := actor.state.match.CurrentActionID
	tileCode := actor.state.match.Players[1].HandTiles[0].Code
	actor.stateMu.RUnlock()

	err = nil
	_, err = service.DiscardTile(context.Background(), DiscardTileInput{
		UserID:   2,
		RoomID:   created.Room.ID,
		ActionID: actionID,
		TileCode: tileCode,
	})
	if !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("错误轮次的出牌应返回 ErrInvalidAction，实际为: %v", err)
	}

	waitingRoom, _, err := service.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 1, PreferredCode: "ROOM24"})
	if err == nil {
		t.Fatal("同一用户在活跃房间内再次建房应被拒绝")
	}

	otherService, otherRepo, _, _ := newActorServiceForTest(now, 2, time.Second, time.Second)
	otherRepo.usernames[9] = "owner-2"
	roomSnapshot, _, err := otherService.CreateRoom(context.Background(), CreateRoomInput{OwnerUserID: 9, PreferredCode: "ROOM25"})
	if err != nil {
		t.Fatalf("第二套服务 CreateRoom 返回错误: %v", err)
	}
	if _, err := otherService.DissolveRoom(context.Background(), DissolveRoomInput{UserID: 9, RoomID: roomSnapshot.Room.ID}); err != nil {
		t.Fatalf("DissolveRoom 返回错误: %v", err)
	}
	waitForActor(t, time.Second, func() bool {
		otherService.actors.mu.Lock()
		_, ok := otherService.actors.actors[roomSnapshot.Room.ID]
		otherService.actors.mu.Unlock()
		return !ok
	})

	_ = waitingRoom
}

// containsEventName 判断事件切片中是否出现了指定事件名。
func containsEventName(events []DomainEvent, eventName string) bool {
	for _, event := range events {
		if event.EventName() == eventName {
			return true
		}
	}
	return false
}

// waitForActor 用轮询方式等待异步 Actor 定时器推进到目标状态。
func waitForActor(t *testing.T, timeout time.Duration, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if predicate() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("在限定时间内未观察到目标 Actor 状态")
}
