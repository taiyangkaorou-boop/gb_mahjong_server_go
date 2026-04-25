package ws

import (
	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/game"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// inviteReceivedEnvelope 把大厅邀请对象映射为主动推送事件。
func inviteReceivedEnvelope(invite lobby.Invite) *pb.ServerEnvelope {
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_InviteReceivedEvent{
			InviteReceivedEvent: &pb.InviteReceivedEvent{Invite: inviteToProto(invite)},
		},
	}
}

// roomSnapshotEnvelope 把房间快照广播映射为全量刷新事件。
func roomSnapshotEnvelope(snapshot room.Snapshot) *pb.ServerEnvelope {
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_RoomSnapshotEvent{
			RoomSnapshotEvent: &pb.RoomSnapshotEvent{RoomSnapshot: roomSnapshotToProto(snapshot)},
		},
	}
}

// playerJoinedEnvelope 把领域层入房事件转换为协议层通知。
func playerJoinedEnvelope(snapshot room.Snapshot, userID int64) *pb.ServerEnvelope {
	member := findSnapshotMember(snapshot, userID)
	if member == nil {
		return nil
	}
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_PlayerJoinedEvent{
			PlayerJoinedEvent: &pb.PlayerJoinedEvent{
				RoomId: snapshot.Room.ID,
				Member: roomMemberToProto(*member),
			},
		},
	}
}

// playerLeftEnvelope 把领域层离房事件转换为协议层通知。
func playerLeftEnvelope(snapshot room.Snapshot, userID int64) *pb.ServerEnvelope {
	member := findSnapshotMember(snapshot, userID)
	if member == nil {
		return nil
	}
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_PlayerLeftEvent{
			PlayerLeftEvent: &pb.PlayerLeftEvent{
				RoomId: snapshot.Room.ID,
				Member: roomMemberToProto(*member),
			},
		},
	}
}

// roomDissolvedEnvelope 把房间解散事件映射为协议层通知。
func roomDissolvedEnvelope(roomID int64) *pb.ServerEnvelope {
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_RoomDissolvedEvent{
			RoomDissolvedEvent: &pb.RoomDissolvedEvent{RoomId: roomID},
		},
	}
}

// matchStartedEnvelope 根据单个用户视角映射开局事件。
func matchStartedEnvelope(userID int64, snapshot room.Snapshot, event game.MatchStartedEvent) *pb.ServerEnvelope {
	view, ok := event.Views[userID]
	if !ok {
		return nil
	}
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_MatchStartedEvent{
			MatchStartedEvent: &pb.MatchStartedEvent{
				RoomId:        event.RoomID,
				MatchSnapshot: matchSnapshotToProto(snapshot, view),
			},
		},
	}
}

// tileDiscardedEnvelope 把广播型弃牌事件映射为协议层通知。
func tileDiscardedEnvelope(event game.TileDiscardedEvent) *pb.ServerEnvelope {
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_TileDiscardedEvent{
			TileDiscardedEvent: &pb.TileDiscardedEvent{
				RoomId:       event.RoomID,
				ActorUserId:  event.ActorUserID,
				ActorSeatNo:  event.ActorSeatNo,
				Tile:         tileToProto(event.Tile),
				NextActionId: event.NextActionID,
			},
		},
	}
}

// actionWindowEnvelope 根据单个用户视角映射动作窗口事件。
func actionWindowEnvelope(userID int64, event game.ActionWindowOpenedEvent) *pb.ServerEnvelope {
	view, ok := event.Views[userID]
	if !ok {
		return nil
	}
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_ActionWindowEvent{
			ActionWindowEvent: &pb.ActionWindowEvent{
				RoomId:          event.RoomID,
				CurrentTurnSeat: event.CurrentTurnSeat,
				Options:         actionOptionsToProto(view.Options),
				DeadlineMs:      event.Deadline.UnixMilli(),
			},
		},
	}
}

// settlementEnvelope 把结算事件映射为协议层广播。
func settlementEnvelope(event game.SettlementCompletedEvent) *pb.ServerEnvelope {
	lines := make([]*pb.SettlementLine, 0, len(event.Lines))
	for _, line := range event.Lines {
		lines = append(lines, &pb.SettlementLine{
			UserId:     line.UserID,
			ScoreDelta: line.ScoreDelta,
			FinalScore: line.FinalScore,
			Rank:       line.Rank,
		})
	}
	return &pb.ServerEnvelope{
		ServerTsMs: authNow().UnixMilli(),
		Payload: &pb.ServerEnvelope_SettlementEvent{
			SettlementEvent: &pb.SettlementEvent{
				RoomId:  event.RoomID,
				MatchId: event.MatchID,
				Lines:   lines,
			},
		},
	}
}

// matchSnapshotToProto 把按用户裁剪的领域视图转换为协议层快照。
func matchSnapshotToProto(snapshot room.Snapshot, view game.SnapshotView) *pb.MatchSnapshot {
	players := make([]*pb.RoomMemberInfo, 0, len(snapshot.Members))
	for _, member := range snapshot.Members {
		players = append(players, roomMemberToProto(member))
	}
	return &pb.MatchSnapshot{
		MatchId:          view.MatchID,
		State:            matchStateToProto(view.State),
		CurrentTurnSeat:  view.CurrentTurnSeat,
		AvailableActions: actionOptionsToProto(view.AvailableActions),
		Players:          players,
		HandTiles:        tilesToProto(view.HandTiles),
		LatestDiscard:    tilePtrToProto(view.LatestDiscard),
		StartedAtMs:      view.StartedAt.UnixMilli(),
	}
}

// matchStateToProto 把领域层对局状态映射到 proto 枚举。
func matchStateToProto(state game.MatchState) pb.MatchState {
	switch state {
	case game.MatchStateInit:
		return pb.MatchState_MATCH_STATE_INIT
	case game.MatchStateDealing:
		return pb.MatchState_MATCH_STATE_DEALING
	case game.MatchStateWaitDiscard:
		return pb.MatchState_MATCH_STATE_WAIT_DISCARD
	case game.MatchStateWaitAction:
		return pb.MatchState_MATCH_STATE_WAIT_ACTION
	case game.MatchStateSettling:
		return pb.MatchState_MATCH_STATE_SETTLING
	case game.MatchStateFinished:
		return pb.MatchState_MATCH_STATE_FINISHED
	default:
		return pb.MatchState_MATCH_STATE_UNSPECIFIED
	}
}

// actionOptionsToProto 把领域层动作集合映射到协议层动作集合。
func actionOptionsToProto(options []game.ActionOption) []*pb.ActionOption {
	items := make([]*pb.ActionOption, 0, len(options))
	for _, option := range options {
		items = append(items, &pb.ActionOption{
			ActionId:   option.ActionID,
			ActionType: actionTypeToProto(option.ActionType),
			Tiles:      tilesToProto(option.Tiles),
		})
	}
	return items
}

// actionTypeToProto 把领域层动作枚举映射到 proto 枚举。
func actionTypeToProto(actionType game.ActionType) pb.ActionType {
	switch actionType {
	case game.ActionTypeDiscard:
		return pb.ActionType_ACTION_TYPE_DISCARD
	case game.ActionTypeChi:
		return pb.ActionType_ACTION_TYPE_CHI
	case game.ActionTypePeng:
		return pb.ActionType_ACTION_TYPE_PENG
	case game.ActionTypeGang:
		return pb.ActionType_ACTION_TYPE_GANG
	case game.ActionTypeHu:
		return pb.ActionType_ACTION_TYPE_HU
	case game.ActionTypePass:
		return pb.ActionType_ACTION_TYPE_PASS
	default:
		return pb.ActionType_ACTION_TYPE_UNSPECIFIED
	}
}

// tilesToProto 把领域层牌切片映射到协议层牌对象切片。
func tilesToProto(tiles []game.Tile) []*pb.Tile {
	items := make([]*pb.Tile, 0, len(tiles))
	for _, tile := range tiles {
		items = append(items, tileToProto(tile))
	}
	return items
}

// tileToProto 把领域层牌对象映射到协议层牌对象。
func tileToProto(tile game.Tile) *pb.Tile {
	return &pb.Tile{Code: tile.Code}
}

// tilePtrToProto 把领域层单张牌指针映射到协议层牌对象。
func tilePtrToProto(tile *game.Tile) *pb.Tile {
	if tile == nil {
		return nil
	}
	return tileToProto(*tile)
}

// findSnapshotMember 在房间快照里按用户 ID 查找成员。
func findSnapshotMember(snapshot room.Snapshot, userID int64) *room.Member {
	for i := range snapshot.Members {
		if snapshot.Members[i].UserID == userID {
			return &snapshot.Members[i]
		}
	}
	return nil
}
