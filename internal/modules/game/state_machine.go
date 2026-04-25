package game

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// var 块集中定义 game 状态机对上层暴露的稳定错误。
var (
	// ErrInvalidAction 表示提交的动作与当前状态机窗口不匹配。
	ErrInvalidAction = errors.New("invalid action")
)

// StartMatch 用固定牌墙初始化一局最小可运行对局，并生成首个出牌窗口。
func StartMatch(roomID, matchID int64, players []Player, startedAt, discardDeadline Int64Time, discardActionID string) (*Match, MatchStartedEvent, ActionWindowOpenedEvent) {
	initializedPlayers := clonePlayers(players)
	for i := range initializedPlayers {
		if len(initializedPlayers[i].HandTiles) == 0 {
			initializedPlayers[i].HandTiles = deterministicHand(initializedPlayers[i].SeatNo)
		}
		if len(initializedPlayers[i].HandTiles) != 0 {
			lastDraw := initializedPlayers[i].HandTiles[len(initializedPlayers[i].HandTiles)-1]
			initializedPlayers[i].LastDraw = &lastDraw
		}
	}

	match := &Match{
		ID:              matchID,
		RoomID:          roomID,
		RoundNo:         1,
		State:           MatchStateWaitDiscard,
		DealerSeat:      1,
		CurrentTurnSeat: 1,
		Players:         initializedPlayers,
		CurrentActionID: discardActionID,
		StartedAt:       startedAt.Time,
	}

	discardOptions := []ActionOption{{
		ActionID:   discardActionID,
		ActionType: ActionTypeDiscard,
		Tiles:      cloneTiles(match.CurrentPlayer().HandTiles),
	}}
	views := make(map[int64]SnapshotView, len(match.Players))
	windowViews := make(map[int64]WindowView, 1)
	for _, player := range match.Players {
		options := []ActionOption(nil)
		if player.SeatNo == match.CurrentTurnSeat {
			options = cloneOptions(discardOptions)
			windowViews[player.UserID] = WindowView{Options: cloneOptions(discardOptions)}
		}
		views[player.UserID] = SnapshotView{
			MatchID:          match.ID,
			State:            match.State,
			CurrentTurnSeat:  match.CurrentTurnSeat,
			AvailableActions: options,
			HandTiles:        cloneTiles(player.HandTiles),
			StartedAt:        match.StartedAt,
		}
	}

	return match,
		MatchStartedEvent{RoomID: roomID, Views: views},
		ActionWindowOpenedEvent{
			RoomID:          roomID,
			CurrentTurnSeat: match.CurrentTurnSeat,
			Views:           windowViews,
			Deadline:        discardDeadline.Time,
		}
}

// Discard 处理当前轮玩家的一次合法出牌，并构造响应窗口。
func Discard(ctx context.Context, match *Match, input DiscardInput, nextActionID string, responseDeadline Int64Time, engine rules.RuleEngine) (TileDiscardedEvent, ActionWindowOpenedEvent, error) {
	if match == nil || match.State != MatchStateWaitDiscard {
		return TileDiscardedEvent{}, ActionWindowOpenedEvent{}, ErrInvalidAction
	}
	if input.ActionID == "" || input.ActionID != match.CurrentActionID {
		return TileDiscardedEvent{}, ActionWindowOpenedEvent{}, ErrInvalidAction
	}

	player := match.CurrentPlayer()
	if player == nil || player.UserID != input.UserID {
		return TileDiscardedEvent{}, ActionWindowOpenedEvent{}, ErrInvalidAction
	}
	if !removeTile(player, input.Tile) {
		return TileDiscardedEvent{}, ActionWindowOpenedEvent{}, ErrInvalidAction
	}
	player.LastDraw = nil

	match.State = MatchStateWaitAction
	match.LatestDiscard = &Tile{Code: input.Tile.Code}
	match.LastDiscardUserID = input.UserID
	match.LastDiscardSeatNo = player.SeatNo
	match.CurrentActionID = ""

	window := &ResponseWindow{
		ActionID:      nextActionID,
		PendingSeats:  responseSeats(match.Players, player.SeatNo),
		OptionsBySeat: make(map[int32][]ActionOption),
		ClaimsBySeat:  make(map[int32]Claim),
		PassBySeat:    make(map[int32]bool),
		Deadline:      responseDeadline.Time,
	}
	views := make(map[int64]WindowView)
	for _, seatNo := range window.PendingSeats {
		target := match.PlayerBySeat(seatNo)
		if target == nil {
			continue
		}
		options := []ActionOption{{
			ActionID:   nextActionID,
			ActionType: ActionTypePass,
		}}
		judgeResult, err := engine.JudgeHu(ctx, rules.JudgeHuInput{
			CandidateUserID: target.UserID,
			CandidateSeatNo: target.SeatNo,
			HandTileCodes:   tileCodes(target.HandTiles),
			WinningTileCode: input.Tile.Code,
			DiscarderUserID: input.UserID,
			DiscarderSeatNo: player.SeatNo,
		})
		if err != nil {
			return TileDiscardedEvent{}, ActionWindowOpenedEvent{}, fmt.Errorf("judge hu: %w", err)
		}
		if judgeResult.CanHu {
			options = append([]ActionOption{{
				ActionID:   nextActionID,
				ActionType: ActionTypeHu,
				Tiles:      []Tile{{Code: input.Tile.Code}},
			}}, options...)
		}
		window.OptionsBySeat[seatNo] = cloneOptions(options)
		views[target.UserID] = WindowView{Options: cloneOptions(options)}
	}
	match.ResponseWindow = window

	return TileDiscardedEvent{
			RoomID:       match.RoomID,
			ActorUserID:  input.UserID,
			ActorSeatNo:  player.SeatNo,
			Tile:         input.Tile,
			NextActionID: nextActionID,
		},
		ActionWindowOpenedEvent{
			RoomID:          match.RoomID,
			CurrentTurnSeat: match.CurrentTurnSeat,
			Views:           views,
			Deadline:        responseDeadline.Time,
		},
		nil
}

// RecordPass 在当前响应窗口中记录一次 PASS 决定。
func RecordPass(match *Match, input PassInput) error {
	if match == nil || match.State != MatchStateWaitAction || match.ResponseWindow == nil {
		return ErrInvalidAction
	}
	if input.ActionID == "" || input.ActionID != match.ResponseWindow.ActionID {
		return ErrInvalidAction
	}
	player := match.PlayerByUserID(input.UserID)
	if player == nil {
		return ErrInvalidAction
	}
	if _, ok := match.ResponseWindow.OptionsBySeat[player.SeatNo]; !ok {
		return ErrInvalidAction
	}
	match.ResponseWindow.PassBySeat[player.SeatNo] = true
	delete(match.ResponseWindow.ClaimsBySeat, player.SeatNo)
	return nil
}

// RecordClaim 在当前响应窗口中记录一次动作声明。
func RecordClaim(match *Match, input ClaimInput) error {
	if match == nil || match.State != MatchStateWaitAction || match.ResponseWindow == nil {
		return ErrInvalidAction
	}
	if input.ActionID == "" || input.ActionID != match.ResponseWindow.ActionID {
		return ErrInvalidAction
	}
	if input.ActionType != ActionTypeHu {
		return ErrInvalidAction
	}
	player := match.PlayerByUserID(input.UserID)
	if player == nil {
		return ErrInvalidAction
	}
	options, ok := match.ResponseWindow.OptionsBySeat[player.SeatNo]
	if !ok {
		return ErrInvalidAction
	}
	if !containsActionType(options, ActionTypeHu) {
		return ErrInvalidAction
	}
	match.ResponseWindow.ClaimsBySeat[player.SeatNo] = Claim{
		ActionType: input.ActionType,
		Tiles:      cloneTiles(input.Tiles),
	}
	delete(match.ResponseWindow.PassBySeat, player.SeatNo)
	return nil
}

// AdvanceTurnAfterPasses 在当前响应窗口全部 PASS 后切换到下一位玩家的出牌阶段。
func AdvanceTurnAfterPasses(match *Match, nextActionID string, discardDeadline Int64Time) ActionWindowOpenedEvent {
	nextSeat := nextSeatNo(match.Players, match.LastDiscardSeatNo)
	match.State = MatchStateWaitDiscard
	match.CurrentTurnSeat = nextSeat
	match.CurrentActionID = nextActionID
	match.ResponseWindow = nil

	player := match.PlayerBySeat(nextSeat)
	options := []ActionOption{{
		ActionID:   nextActionID,
		ActionType: ActionTypeDiscard,
		Tiles:      cloneTiles(player.HandTiles),
	}}
	return ActionWindowOpenedEvent{
		RoomID:          match.RoomID,
		CurrentTurnSeat: nextSeat,
		Views: map[int64]WindowView{
			player.UserID: {Options: cloneOptions(options)},
		},
		Deadline: discardDeadline.Time,
	}
}

// FinishSettlement 把结算结果应用到内存对局状态中。
func FinishSettlement(match *Match, lines []SettlementLine, endedAt Int64Time) SettlementCompletedEvent {
	match.State = MatchStateFinished
	match.ResponseWindow = nil
	match.CurrentActionID = ""
	match.EndedAt = &endedAt.Time
	for i := range match.Players {
		for _, line := range lines {
			if match.Players[i].UserID == line.UserID {
				match.Players[i].FinalScore = line.FinalScore
				break
			}
		}
	}
	return SettlementCompletedEvent{
		RoomID:  match.RoomID,
		MatchID: match.ID,
		Lines:   cloneSettlementLines(lines),
	}
}

// BuildView 为单个用户构造裁剪后的对局快照。
func BuildView(match *Match, userID int64, options []ActionOption) SnapshotView {
	view := SnapshotView{
		MatchID:          match.ID,
		State:            match.State,
		CurrentTurnSeat:  match.CurrentTurnSeat,
		AvailableActions: cloneOptions(options),
		LatestDiscard:    cloneTilePtr(match.LatestDiscard),
		StartedAt:        match.StartedAt,
	}
	if player := match.PlayerByUserID(userID); player != nil {
		view.HandTiles = cloneTiles(player.HandTiles)
	}
	return view
}

// deterministicHand 为指定座位返回固定起手牌，便于测试稳定重放。
func deterministicHand(seatNo int32) []Tile {
	base := uint32(seatNo * 16)
	return []Tile{
		{Code: base + 1},
		{Code: base + 2},
		{Code: base + 3},
		{Code: base + 4},
	}
}

// Int64Time 用于让状态机调用点明确区分时间值和时间来源。
type Int64Time struct {
	Time time.Time
}

// PlayerBySeat 按座位号查找对局中的单个玩家。
func (m *Match) PlayerBySeat(seatNo int32) *Player {
	for i := range m.Players {
		if m.Players[i].SeatNo == seatNo {
			return &m.Players[i]
		}
	}
	return nil
}

// PlayerByUserID 按用户 ID 查找对局中的单个玩家。
func (m *Match) PlayerByUserID(userID int64) *Player {
	for i := range m.Players {
		if m.Players[i].UserID == userID {
			return &m.Players[i]
		}
	}
	return nil
}

// CurrentPlayer 返回当前轮玩家。
func (m *Match) CurrentPlayer() *Player {
	return m.PlayerBySeat(m.CurrentTurnSeat)
}

// responseSeats 返回从出牌者下家开始按顺时针排列的响应顺序。
func responseSeats(players []Player, discarderSeat int32) []int32 {
	seats := make([]int32, 0, len(players)-1)
	seat := nextSeatNo(players, discarderSeat)
	for len(seats) < len(players)-1 {
		if seat != discarderSeat {
			seats = append(seats, seat)
		}
		seat = nextSeatNo(players, seat)
	}
	return seats
}

// nextSeatNo 返回顺时针的下一位座位号。
func nextSeatNo(players []Player, currentSeat int32) int32 {
	if len(players) == 0 {
		return 0
	}
	ordered := make([]int32, 0, len(players))
	for _, player := range players {
		ordered = append(ordered, player.SeatNo)
	}
	for i, seatNo := range ordered {
		if seatNo == currentSeat {
			return ordered[(i+1)%len(ordered)]
		}
	}
	return ordered[0]
}

// removeTile 从玩家手牌中移除第一张匹配牌。
func removeTile(player *Player, tile Tile) bool {
	for i := range player.HandTiles {
		if player.HandTiles[i].Code == tile.Code {
			player.HandTiles = append(player.HandTiles[:i], player.HandTiles[i+1:]...)
			return true
		}
	}
	return false
}

// containsActionType 判断动作窗口是否包含指定动作类型。
func containsActionType(options []ActionOption, actionType ActionType) bool {
	for _, option := range options {
		if option.ActionType == actionType {
			return true
		}
	}
	return false
}

// tileCodes 把领域层牌对象转换为规则层使用的紧凑编码切片。
func tileCodes(tiles []Tile) []uint32 {
	codes := make([]uint32, 0, len(tiles))
	for _, tile := range tiles {
		codes = append(codes, tile.Code)
	}
	return codes
}

// clonePlayers 深拷贝玩家状态，避免事件引用共享可变切片。
func clonePlayers(players []Player) []Player {
	cloned := make([]Player, 0, len(players))
	for _, player := range players {
		copied := player
		copied.HandTiles = cloneTiles(player.HandTiles)
		copied.LastDraw = cloneTilePtr(player.LastDraw)
		cloned = append(cloned, copied)
	}
	return cloned
}

// cloneOptions 深拷贝动作选项切片。
func cloneOptions(options []ActionOption) []ActionOption {
	cloned := make([]ActionOption, 0, len(options))
	for _, option := range options {
		cloned = append(cloned, ActionOption{
			ActionID:   option.ActionID,
			ActionType: option.ActionType,
			Tiles:      cloneTiles(option.Tiles),
		})
	}
	return cloned
}

// cloneTiles 深拷贝牌切片。
func cloneTiles(tiles []Tile) []Tile {
	if len(tiles) == 0 {
		return nil
	}
	cloned := make([]Tile, len(tiles))
	copy(cloned, tiles)
	return cloned
}

// cloneTilePtr 深拷贝单张牌指针。
func cloneTilePtr(tile *Tile) *Tile {
	if tile == nil {
		return nil
	}
	cloned := *tile
	return &cloned
}

// cloneSettlementLines 深拷贝结算结果切片。
func cloneSettlementLines(lines []SettlementLine) []SettlementLine {
	if len(lines) == 0 {
		return nil
	}
	cloned := make([]SettlementLine, len(lines))
	copy(cloned, lines)
	return cloned
}
