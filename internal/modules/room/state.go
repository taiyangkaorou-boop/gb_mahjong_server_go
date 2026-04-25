package room

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/game"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
)

// actorConfig 汇总单房间 Actor 运行时需要的全部依赖。
type actorConfig struct {
	roomID          int64
	repo            Repository
	matchRepo       MatchRepository
	matchEvents     MatchEventRepository
	presence        PresenceStore
	route           RoomRouteStore
	rules           rules.RuleEngine
	clock           clock.Clock
	idleTimeout     time.Duration
	discardTimeout  time.Duration
	responseTimeout time.Duration
	onStop          func(roomID int64)
}

// actorState 表示 Actor 内部维护的最小权威状态。
type actorState struct {
	snapshot    Snapshot
	match       *game.Match
	actionSeq   int64
	stopped     bool
	actionTimer *time.Timer
}

// actor 是单房间串行状态修改的真实运行时实现。
type actor struct {
	cfg     actorConfig
	stateMu sync.RWMutex
	state   actorState
	mailbox chan actorRequest
}

// discardTimeoutCommand 是 Actor 内部投递给邮箱的“出牌超时”命令。
type discardTimeoutCommand struct {
	BaseCommand
	ActionID string
}

// responseTimeoutCommand 是 Actor 内部投递给邮箱的“响应窗口超时”命令。
type responseTimeoutCommand struct {
	BaseCommand
	ActionID string
}

// newActor 用初始房间快照创建一个可运行的单房间 Actor。
func newActor(cfg actorConfig, snapshot Snapshot) *actor {
	current := &actor{
		cfg: cfg,
		state: actorState{
			snapshot: snapshot,
		},
		mailbox: make(chan actorRequest, 64),
	}
	go current.loop()
	return current
}

// Submit 把一个命令投递到邮箱，并等待串行处理结果返回。
func (a *actor) Submit(ctx context.Context, command Command) ([]DomainEvent, error) {
	a.stateMu.RLock()
	if a.state.stopped {
		a.stateMu.RUnlock()
		return nil, ErrRoomNotFound
	}
	a.stateMu.RUnlock()
	request := actorRequest{
		ctx:      ctx,
		command:  command,
		resultCh: make(chan actorResult, 1),
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case a.mailbox <- request:
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-request.resultCh:
		return result.events, result.err
	}
}

// stop 停止 Actor 并释放定时器等资源。
func (a *actor) stop() {
	if a.state.stopped {
		return
	}
	a.state.stopped = true
	stopTimer(a.state.actionTimer)
	if a.cfg.onStop != nil {
		a.cfg.onStop(a.cfg.roomID)
	}
}

// dispose 在不触发 onStop 回调的前提下回收临时 Actor。
func (a *actor) dispose() {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	if a.state.stopped {
		return
	}
	a.state.stopped = true
	stopTimer(a.state.actionTimer)
}

// loop 以单 goroutine 串行消费房间命令邮箱。
func (a *actor) loop() {
	for request := range a.mailbox {
		events, err := a.handle(request.ctx, request.command)
		request.resultCh <- actorResult{events: events, err: err}
		a.stateMu.RLock()
		stopped := a.state.stopped
		a.stateMu.RUnlock()
		if stopped {
			close(a.mailbox)
			return
		}
	}
}

// handle 执行单个命令的真正领域处理逻辑。
func (a *actor) handle(ctx context.Context, command Command) ([]DomainEvent, error) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	switch current := command.(type) {
	case JoinRoomCommand:
		return a.handleJoinRoom(ctx, current.Input)
	case LeaveRoomCommand:
		return a.handleLeaveRoom(ctx, current.Input)
	case ReadyCommand:
		return a.handleReady(ctx, current.Input, MemberStateReady, "room.player_ready")
	case CancelReadyCommand:
		return a.handleReady(ctx, current.Input, MemberStateJoined, "room.player_cancel_ready")
	case DissolveRoomCommand:
		return a.handleDissolveRoom(ctx, current.Input)
	case DiscardTileCommand:
		return a.handleDiscard(ctx, current.Input)
	case ClaimActionCommand:
		return a.handleClaim(ctx, current.Input)
	case PassActionCommand:
		return a.handlePass(ctx, current.Input)
	case discardTimeoutCommand:
		return a.handleDiscardTimeout(ctx, current.ActionID)
	case responseTimeoutCommand:
		return a.handleResponseTimeout(ctx, current.ActionID)
	default:
		return nil, ErrInvalidAction
	}
}

// handleJoinRoom 以 Actor 串行方式执行加入房间。
func (a *actor) handleJoinRoom(ctx context.Context, input JoinRoomInput) ([]DomainEvent, error) {
	if input.UserID == 0 {
		return nil, ErrInvalidRoomInput
	}
	if !roomJoinable(a.state.snapshot.Room) {
		return nil, ErrRoomNotJoinable
	}
	if member := findMember(a.state.snapshot.Members, input.UserID); member != nil && member.MemberState != MemberStateLeft {
		return nil, ErrAlreadyInRoom
	}
	if a.state.snapshot.Room.CurrentUsers >= a.state.snapshot.Room.MaxPlayers {
		return nil, ErrRoomFull
	}
	seatNo := nextAvailableSeat(a.state.snapshot.Members, a.state.snapshot.Room.MaxPlayers)
	if seatNo == 0 {
		return nil, ErrRoomFull
	}

	now := a.cfg.clock.Now()
	if member := findMember(a.state.snapshot.Members, input.UserID); member != nil && member.MemberState == MemberStateLeft {
		if err := a.cfg.repo.RejoinMember(ctx, a.cfg.roomID, input.UserID, seatNo, now); err != nil {
			return nil, err
		}
	} else if err := a.cfg.repo.AddMember(ctx, a.cfg.roomID, input.UserID, seatNo, now); err != nil {
		return nil, err
	}
	if err := a.setCurrentRoom(ctx, input.UserID); err != nil {
		return nil, err
	}
	if err := a.reloadSnapshot(ctx); err != nil {
		return nil, err
	}
	return []DomainEvent{
		PlayerJoinedDomainEvent{BaseEvent: BaseEvent{Name: "room.player_joined"}, RoomID: a.cfg.roomID, UserID: input.UserID},
		RoomSnapshotChangedEvent{BaseEvent: BaseEvent{Name: "room.snapshot_changed"}, RoomID: a.cfg.roomID},
	}, nil
}

// handleLeaveRoom 以 Actor 串行方式执行离房与房主转移。
func (a *actor) handleLeaveRoom(ctx context.Context, input LeaveRoomInput) ([]DomainEvent, error) {
	if input.UserID == 0 {
		return nil, ErrInvalidRoomInput
	}
	if a.state.snapshot.Room.State == StatePlaying {
		return nil, ErrInvalidAction
	}
	member := findMember(a.state.snapshot.Members, input.UserID)
	if member == nil || member.MemberState == MemberStateLeft {
		return nil, ErrRoomMemberNotFound
	}

	now := a.cfg.clock.Now()
	if err := a.cfg.repo.LeaveMember(ctx, a.cfg.roomID, input.UserID, now); err != nil {
		return nil, err
	}
	if err := a.clearCurrentRoom(ctx, input.UserID); err != nil {
		return nil, err
	}
	if err := a.reloadSnapshot(ctx); err != nil {
		return nil, err
	}

	events := []DomainEvent{
		PlayerLeftDomainEvent{BaseEvent: BaseEvent{Name: "room.player_left"}, RoomID: a.cfg.roomID, UserID: input.UserID},
	}
	active := activeMembers(a.state.snapshot.Members)
	if len(active) == 0 {
		if err := a.cfg.repo.UpdateRoomLifecycle(ctx, a.cfg.roomID, a.state.snapshot.Room.OwnerUserID, StateDissolved, now, &now); err != nil {
			return nil, err
		}
		if err := a.reloadSnapshot(ctx); err != nil {
			return nil, err
		}
		events = append(events, RoomDissolvedDomainEvent{BaseEvent: BaseEvent{Name: "room.dissolved"}, RoomID: a.cfg.roomID})
		a.stop()
		return events, nil
	}
	if member.IsOwner {
		newOwner := active[0]
		if err := a.cfg.repo.TransferOwnership(ctx, a.cfg.roomID, newOwner.UserID, now); err != nil {
			return nil, err
		}
		if err := a.reloadSnapshot(ctx); err != nil {
			return nil, err
		}
	}
	return events, nil
}

// handleReady 以 Actor 串行方式执行准备或取消准备。
func (a *actor) handleReady(ctx context.Context, input ReadyInput, targetState MemberState, eventName string) ([]DomainEvent, error) {
	if input.UserID == 0 {
		return nil, ErrInvalidRoomInput
	}
	if a.state.snapshot.Room.State != StateWaiting {
		return nil, ErrRoomNotWaiting
	}
	member := findMember(a.state.snapshot.Members, input.UserID)
	if member == nil || member.MemberState == MemberStateLeft {
		return nil, ErrRoomMemberNotFound
	}
	if err := a.cfg.repo.SetMemberState(ctx, a.cfg.roomID, input.UserID, targetState); err != nil {
		return nil, err
	}
	if err := a.reloadSnapshot(ctx); err != nil {
		return nil, err
	}

	events := []DomainEvent{
		MemberStateChangedEvent{BaseEvent: BaseEvent{Name: eventName}, RoomID: a.cfg.roomID, UserID: input.UserID, State: targetState},
	}
	startEvents, err := a.startMatchIfReady(ctx)
	if err != nil {
		return nil, err
	}
	events = append(events, RoomSnapshotChangedEvent{BaseEvent: BaseEvent{Name: "room.snapshot_changed"}, RoomID: a.cfg.roomID})
	events = append(events, startEvents...)
	return events, nil
}

// handleDissolveRoom 以 Actor 串行方式执行房间解散。
func (a *actor) handleDissolveRoom(ctx context.Context, input DissolveRoomInput) ([]DomainEvent, error) {
	if input.UserID == 0 {
		return nil, ErrInvalidRoomInput
	}
	member := findMember(a.state.snapshot.Members, input.UserID)
	if member == nil || !member.IsOwner || member.MemberState == MemberStateLeft {
		return nil, ErrNotRoomOwner
	}
	if a.state.snapshot.Room.State == StatePlaying {
		return nil, ErrInvalidAction
	}
	now := a.cfg.clock.Now()
	if err := a.cfg.repo.MarkAllMembersLeft(ctx, a.cfg.roomID, now); err != nil {
		return nil, err
	}
	if err := a.cfg.repo.UpdateRoomLifecycle(ctx, a.cfg.roomID, a.state.snapshot.Room.OwnerUserID, StateDissolved, now, &now); err != nil {
		return nil, err
	}
	for _, currentMember := range a.state.snapshot.Members {
		if err := a.clearCurrentRoom(ctx, currentMember.UserID); err != nil {
			return nil, err
		}
	}
	if err := a.reloadSnapshot(ctx); err != nil {
		return nil, err
	}
	a.stop()
	return []DomainEvent{
		RoomDissolvedDomainEvent{BaseEvent: BaseEvent{Name: "room.dissolved"}, RoomID: a.cfg.roomID},
	}, nil
}

// handleDiscard 处理当前轮玩家提交的出牌动作。
func (a *actor) handleDiscard(ctx context.Context, input DiscardTileInput) ([]DomainEvent, error) {
	if a.state.match == nil {
		return nil, ErrInvalidAction
	}
	discardEvent, windowEvent, err := game.Discard(ctx, a.state.match, game.DiscardInput{
		UserID:   input.UserID,
		ActionID: input.ActionID,
		Tile:     game.Tile{Code: input.TileCode},
	}, a.nextActionID(), gameTime(a.cfg.clock.Now().Add(a.cfg.responseTimeout)), a.cfg.rules)
	if err != nil {
		if errors.Is(err, game.ErrInvalidAction) {
			return nil, ErrInvalidAction
		}
		return nil, err
	}
	if err := a.cfg.matchRepo.UpdateMatchState(ctx, a.state.match.ID, string(a.state.match.State), nil); err != nil {
		return nil, err
	}
	if err := a.appendMatchEvent(ctx, discardEvent.EventName(), &discardEvent.ActorUserID, discardEvent); err != nil {
		return nil, err
	}
	if err := a.appendMatchEvent(ctx, windowEvent.EventName(), nil, windowEvent); err != nil {
		return nil, err
	}
	a.scheduleResponseTimeout(a.state.match.ResponseWindow.ActionID)
	return []DomainEvent{discardEvent, windowEvent}, nil
}

// handleClaim 处理玩家在响应窗口中的动作声明。
func (a *actor) handleClaim(ctx context.Context, input ClaimActionInput) ([]DomainEvent, error) {
	if a.state.match == nil {
		return nil, ErrInvalidAction
	}
	actionType, err := parseGameActionType(input.ActionType)
	if err != nil {
		return nil, err
	}
	if err := game.RecordClaim(a.state.match, game.ClaimInput{
		UserID:     input.UserID,
		ActionID:   input.ActionID,
		ActionType: actionType,
		Tiles:      uint32CodesToTiles(input.TileCodes),
	}); err != nil {
		if errors.Is(err, game.ErrInvalidAction) {
			return nil, ErrInvalidAction
		}
		return nil, err
	}
	return a.resolveResponseWindow(ctx)
}

// handlePass 处理玩家对响应窗口的显式 PASS。
func (a *actor) handlePass(ctx context.Context, input PassActionInput) ([]DomainEvent, error) {
	if a.state.match == nil {
		return nil, ErrInvalidAction
	}
	if err := game.RecordPass(a.state.match, game.PassInput{
		UserID:   input.UserID,
		ActionID: input.ActionID,
	}); err != nil {
		if errors.Is(err, game.ErrInvalidAction) {
			return nil, ErrInvalidAction
		}
		return nil, err
	}
	return a.resolveResponseWindow(ctx)
}

// handleDiscardTimeout 在当前出牌窗口超时后自动打出最新摸到的牌。
func (a *actor) handleDiscardTimeout(ctx context.Context, actionID string) ([]DomainEvent, error) {
	if a.state.match == nil || a.state.match.State != game.MatchStateWaitDiscard || a.state.match.CurrentActionID != actionID {
		return nil, nil
	}
	currentPlayer := a.state.match.CurrentPlayer()
	if currentPlayer == nil || len(currentPlayer.HandTiles) == 0 {
		return nil, nil
	}
	tile := currentPlayer.HandTiles[len(currentPlayer.HandTiles)-1]
	if currentPlayer.LastDraw != nil {
		tile = *currentPlayer.LastDraw
	}
	return a.handleDiscard(ctx, DiscardTileInput{
		UserID:   currentPlayer.UserID,
		RoomID:   a.cfg.roomID,
		ActionID: actionID,
		TileCode: tile.Code,
	})
}

// handleResponseTimeout 在响应窗口超时后把未决用户视为 PASS。
func (a *actor) handleResponseTimeout(ctx context.Context, actionID string) ([]DomainEvent, error) {
	if a.state.match == nil || a.state.match.ResponseWindow == nil || a.state.match.ResponseWindow.ActionID != actionID {
		return nil, nil
	}
	for _, seatNo := range a.state.match.ResponseWindow.PendingSeats {
		if _, ok := a.state.match.ResponseWindow.ClaimsBySeat[seatNo]; ok {
			continue
		}
		a.state.match.ResponseWindow.PassBySeat[seatNo] = true
	}
	return a.resolveResponseWindow(ctx)
}

// resolveResponseWindow 根据当前已提交的声明和 PASS 结果推进对局。
func (a *actor) resolveResponseWindow(ctx context.Context) ([]DomainEvent, error) {
	if a.state.match == nil || a.state.match.ResponseWindow == nil {
		return nil, nil
	}
	if winnerSeat, claim, ok := game.ResolveFirstClaim(a.state.match.ResponseWindow); ok {
		if claim.ActionType != game.ActionTypeHu {
			return nil, ErrInvalidAction
		}
		winner := a.state.match.PlayerBySeat(winnerSeat)
		if winner == nil {
			return nil, ErrInvalidAction
		}
		countResult, err := a.cfg.rules.CountFan(ctx, rules.CountFanInput{
			WinnerUserID:    winner.UserID,
			WinnerSeatNo:    winner.SeatNo,
			DiscarderUserID: a.state.match.LastDiscardUserID,
			DiscarderSeatNo: a.state.match.LastDiscardSeatNo,
			Players:         rulesSeatContexts(a.state.match.Players),
		})
		if err != nil {
			return nil, err
		}
		lines := game.BuildSettlementLines(a.state.match.Players, countResult)
		settlementEvent := game.FinishSettlement(a.state.match, lines, gameTime(a.cfg.clock.Now()))
		if err := a.cfg.matchRepo.UpdateMatchState(ctx, a.state.match.ID, string(a.state.match.State), a.state.match.EndedAt); err != nil {
			return nil, err
		}
		if err := a.cfg.matchRepo.UpdatePlayerFinalScores(ctx, a.state.match.ID, finalScoresFromLines(lines)); err != nil {
			return nil, err
		}
		if err := a.appendMatchEvent(ctx, settlementEvent.EventName(), &winner.UserID, settlementEvent); err != nil {
			return nil, err
		}
		if err := a.cfg.repo.UpdateRoomLifecycle(ctx, a.cfg.roomID, a.state.snapshot.Room.OwnerUserID, StateDissolved, a.cfg.clock.Now(), nil); err != nil {
			return nil, err
		}
		for _, member := range a.state.snapshot.Members {
			if err := a.clearCurrentRoom(ctx, member.UserID); err != nil {
				return nil, err
			}
		}
		if err := a.reloadSnapshot(ctx); err != nil {
			return nil, err
		}
		a.stop()
		return []DomainEvent{
			settlementEvent,
			RoomDissolvedDomainEvent{BaseEvent: BaseEvent{Name: "room.dissolved"}, RoomID: a.cfg.roomID},
		}, nil
	}
	if !game.AllResponsesCompleted(a.state.match.ResponseWindow) {
		return nil, nil
	}

	windowEvent := game.AdvanceTurnAfterPasses(a.state.match, a.nextActionID(), gameTime(a.cfg.clock.Now().Add(a.cfg.discardTimeout)))
	if err := a.cfg.matchRepo.UpdateMatchState(ctx, a.state.match.ID, string(a.state.match.State), nil); err != nil {
		return nil, err
	}
	if err := a.appendMatchEvent(ctx, windowEvent.EventName(), nil, windowEvent); err != nil {
		return nil, err
	}
	a.scheduleDiscardTimeout(a.state.match.CurrentActionID)
	return []DomainEvent{windowEvent}, nil
}

// startMatchIfReady 在房间满员且全员 READY 时自动启动最小对局。
func (a *actor) startMatchIfReady(ctx context.Context) ([]DomainEvent, error) {
	if a.state.match != nil || a.state.snapshot.Room.State != StateWaiting {
		return nil, nil
	}
	active := activeMembers(a.state.snapshot.Members)
	if int32(len(active)) != a.state.snapshot.Room.MaxPlayers || len(active) == 0 {
		return nil, nil
	}
	for _, member := range active {
		if member.MemberState != MemberStateReady {
			return nil, nil
		}
	}

	now := a.cfg.clock.Now()
	matchID, err := a.cfg.matchRepo.CreateMatch(ctx, MatchRecord{
		RoomID:     a.cfg.roomID,
		RoundNo:    1,
		State:      string(game.MatchStateWaitDiscard),
		DealerSeat: 1,
		StartedAt:  now,
	}, matchPlayersFromMembers(active))
	if err != nil {
		return nil, err
	}
	for _, member := range active {
		if err := a.cfg.repo.SetMemberState(ctx, a.cfg.roomID, member.UserID, MemberStatePlaying); err != nil {
			return nil, err
		}
	}
	if err := a.cfg.repo.UpdateRoomLifecycle(ctx, a.cfg.roomID, a.state.snapshot.Room.OwnerUserID, StatePlaying, now, nil); err != nil {
		return nil, err
	}
	if err := a.reloadSnapshot(ctx); err != nil {
		return nil, err
	}

	match, startedEvent, windowEvent := game.StartMatch(
		a.cfg.roomID,
		matchID,
		gamePlayersFromMembers(active),
		gameTime(now),
		gameTime(now.Add(a.cfg.discardTimeout)),
		a.nextActionID(),
	)
	a.state.match = match
	if err := a.appendMatchEvent(ctx, startedEvent.EventName(), nil, startedEvent); err != nil {
		return nil, err
	}
	if err := a.appendMatchEvent(ctx, windowEvent.EventName(), nil, windowEvent); err != nil {
		return nil, err
	}
	a.scheduleDiscardTimeout(a.state.match.CurrentActionID)
	return []DomainEvent{startedEvent, windowEvent}, nil
}

// reloadSnapshot 从持久化层重新加载最新房间快照。
func (a *actor) reloadSnapshot(ctx context.Context) error {
	snapshot, err := a.cfg.repo.GetSnapshot(ctx, a.cfg.roomID)
	if err != nil {
		return err
	}
	a.state.snapshot = snapshot
	return nil
}

// scheduleDiscardTimeout 为当前出牌窗口注册超时自动出牌。
func (a *actor) scheduleDiscardTimeout(actionID string) {
	stopTimer(a.state.actionTimer)
	a.state.actionTimer = time.AfterFunc(a.cfg.discardTimeout, func() {
		_, _ = a.Submit(context.Background(), discardTimeoutCommand{
			BaseCommand: BaseCommand{Name: "game.discard_timeout"},
			ActionID:    actionID,
		})
	})
}

// scheduleResponseTimeout 为当前响应窗口注册统一超时。
func (a *actor) scheduleResponseTimeout(actionID string) {
	stopTimer(a.state.actionTimer)
	a.state.actionTimer = time.AfterFunc(a.cfg.responseTimeout, func() {
		_, _ = a.Submit(context.Background(), responseTimeoutCommand{
			BaseCommand: BaseCommand{Name: "game.response_timeout"},
			ActionID:    actionID,
		})
	})
}

// appendMatchEvent 统一把领域事件追加到 match_events 中。
func (a *actor) appendMatchEvent(ctx context.Context, eventType string, actorUserID *int64, payload interface{}) error {
	if a.state.match == nil {
		return nil
	}
	a.state.actionSeq++
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return a.cfg.matchEvents.Append(ctx, MatchEventRecord{
		MatchID:     a.state.match.ID,
		Seq:         a.state.actionSeq,
		EventType:   eventType,
		ActorUserID: actorUserID,
		PayloadJSON: payloadJSON,
		CreatedAt:   a.cfg.clock.Now(),
	})
}

// nextActionID 生成当前房间内严格递增的动作窗口标识。
func (a *actor) nextActionID() string {
	a.state.actionSeq++
	return fmt.Sprintf("room-%d-action-%d", a.cfg.roomID, a.state.actionSeq)
}

// setCurrentRoom 更新单个用户当前所在房间的辅助路由缓存。
func (a *actor) setCurrentRoom(ctx context.Context, userID int64) error {
	if a.cfg.route == nil {
		return nil
	}
	return a.cfg.route.SetRoomID(ctx, userID, a.cfg.roomID)
}

// clearCurrentRoom 清除单个用户当前所在房间的辅助路由缓存。
func (a *actor) clearCurrentRoom(ctx context.Context, userID int64) error {
	if a.cfg.route == nil {
		return nil
	}
	return a.cfg.route.ClearRoomID(ctx, userID)
}

// parseGameActionType 把房间输入层的字符串动作类型解析为 game 枚举。
func parseGameActionType(value string) (game.ActionType, error) {
	switch value {
	case string(game.ActionTypeHu):
		return game.ActionTypeHu, nil
	case string(game.ActionTypePass):
		return game.ActionTypePass, nil
	case string(game.ActionTypeDiscard):
		return game.ActionTypeDiscard, nil
	default:
		return "", ErrInvalidAction
	}
}

// uint32CodesToTiles 把协议输入中的牌编码切片转换为 game.Tile。
func uint32CodesToTiles(codes []uint32) []game.Tile {
	tiles := make([]game.Tile, 0, len(codes))
	for _, code := range codes {
		tiles = append(tiles, game.Tile{Code: code})
	}
	return tiles
}

// gamePlayersFromMembers 把房间成员快照转换为最小对局玩家视图。
func gamePlayersFromMembers(members []Member) []game.Player {
	players := make([]game.Player, 0, len(members))
	for _, member := range members {
		players = append(players, game.Player{
			UserID:       member.UserID,
			SeatNo:       member.SeatNo,
			InitialScore: 0,
			FinalScore:   0,
		})
	}
	return players
}

// matchPlayersFromMembers 把房间成员快照转换为持久化层所需的对局玩家记录。
func matchPlayersFromMembers(members []Member) []MatchPlayerRecord {
	players := make([]MatchPlayerRecord, 0, len(members))
	for _, member := range members {
		players = append(players, MatchPlayerRecord{
			UserID:       member.UserID,
			SeatNo:       member.SeatNo,
			InitialScore: 0,
		})
	}
	return players
}

// rulesSeatContexts 把当前对局玩家状态转换为规则层计分所需输入。
func rulesSeatContexts(players []game.Player) []rules.SeatContext {
	items := make([]rules.SeatContext, 0, len(players))
	for _, player := range players {
		items = append(items, rules.SeatContext{
			UserID:       player.UserID,
			SeatNo:       player.SeatNo,
			CurrentScore: player.FinalScore,
		})
	}
	return items
}

// finalScoresFromLines 把结算结果转换为 match_players 最终分数回写记录。
func finalScoresFromLines(lines []game.SettlementLine) []MatchPlayerFinalScore {
	scores := make([]MatchPlayerFinalScore, 0, len(lines))
	for _, line := range lines {
		scores = append(scores, MatchPlayerFinalScore{
			UserID:     line.UserID,
			SeatNo:     line.SeatNo,
			FinalScore: line.FinalScore,
		})
	}
	return scores
}

// gameTime 把标准 time.Time 包装为 game 状态机显式接收的时间值。
func gameTime(value time.Time) game.Int64Time {
	return game.Int64Time{Time: value}
}
