package ws

import (
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/history"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// authRegisterInput 把协议层注册请求映射为 auth 模块输入对象。
func authRegisterInput(req *pb.RegisterRequest) auth.RegisterInput {
	return auth.RegisterInput{
		Username: req.GetUsername(),
		Password: req.GetPassword(),
	}
}

// authLoginInput 把协议层登录请求映射为 auth 模块输入对象。
// 审计字段优先取握手阶段的连接元数据，避免被客户端请求体伪造。
func authLoginInput(conn *Conn, req *pb.LoginRequest) auth.LoginInput {
	return auth.LoginInput{
		Username:  req.GetUsername(),
		Password:  req.GetPassword(),
		ClientIP:  conn.ClientIP(),
		UserAgent: conn.UserAgent(),
	}
}

// principalFromLogin 把登录结果转换为连接侧缓存的已鉴权主体信息。
func principalFromLogin(result auth.LoginResult) auth.SessionPrincipal {
	return auth.SessionPrincipal{
		UserID:       result.User.ID,
		Username:     result.User.Username,
		SessionToken: result.SessionToken,
		ExpiresAt:    result.ExpiresAt,
	}
}

// authNow 统一提供当前 UTC 时间，避免路由层直接依赖 time 包。
func authNow() time.Time {
	return time.Now().UTC()
}

// connPrincipal 返回当前连接上缓存的主体信息，不存在时返回零值和 false。
func connPrincipal(conn *Conn) (auth.SessionPrincipal, bool) {
	principal, ok := conn.Principal()
	if !ok {
		return auth.SessionPrincipal{}, false
	}
	return *principal, true
}

// roomInfoToProto 把 room 领域摘要转换为协议层的 RoomInfo。
func roomInfoToProto(current room.Room) *pb.RoomInfo {
	return &pb.RoomInfo{
		RoomId:         current.ID,
		RoomCode:       current.RoomCode,
		OwnerUserId:    current.OwnerUserID,
		State:          roomStateToProto(current.State),
		IsPublic:       current.IsPublic,
		MaxPlayers:     current.MaxPlayers,
		RuleSet:        current.RuleSet,
		RoundsLimit:    current.RoundsLimit,
		AllowMidJoin:   current.AllowMidJoin,
		CurrentPlayers: current.CurrentUsers,
	}
}

// roomMemberToProto 把房间成员快照转换为协议层对象。
func roomMemberToProto(member room.Member) *pb.RoomMemberInfo {
	return &pb.RoomMemberInfo{
		UserId:      member.UserID,
		Username:    member.Username,
		SeatNo:      member.SeatNo,
		MemberState: roomMemberStateToProto(member.MemberState),
		IsOwner:     member.IsOwner,
		IsOnline:    member.IsOnline,
	}
}

// roomSnapshotToProto 把完整房间快照映射为协议层响应体。
func roomSnapshotToProto(snapshot room.Snapshot) *pb.RoomSnapshot {
	members := make([]*pb.RoomMemberInfo, 0, len(snapshot.Members))
	for _, member := range snapshot.Members {
		members = append(members, roomMemberToProto(member))
	}
	return &pb.RoomSnapshot{Room: roomInfoToProto(snapshot.Room), Members: members}
}

// roomsToProto 把大厅房间摘要列表转换为协议层列表。
func roomsToProto(rooms []room.Room) []*pb.RoomInfo {
	items := make([]*pb.RoomInfo, 0, len(rooms))
	for _, current := range rooms {
		items = append(items, roomInfoToProto(current))
	}
	return items
}

// inviteToProto 把邀请领域对象转换为协议层摘要。
func inviteToProto(invite lobby.Invite) *pb.InviteInfo {
	return &pb.InviteInfo{
		InviteId:        invite.ID,
		RoomId:          invite.RoomID,
		RoomCode:        invite.RoomCode,
		InviterUserId:   invite.InviterUserID,
		InviterUsername: invite.InviterUsername,
		InviteeUserId:   invite.InviteeUserID,
		ExpiredAtMs:     invite.ExpiredAt.UnixMilli(),
	}
}

// roomStateToProto 把 room 领域状态映射到 proto 枚举。
func roomStateToProto(state room.State) pb.RoomState {
	switch state {
	case room.StateWaiting:
		return pb.RoomState_ROOM_STATE_WAITING
	case room.StatePlaying:
		return pb.RoomState_ROOM_STATE_PLAYING
	case room.StateDissolved:
		return pb.RoomState_ROOM_STATE_DISSOLVED
	default:
		return pb.RoomState_ROOM_STATE_UNSPECIFIED
	}
}

// roomMemberStateToProto 把成员领域状态映射到 proto 枚举。
func roomMemberStateToProto(state room.MemberState) pb.RoomMemberState {
	switch state {
	case room.MemberStateJoined:
		return pb.RoomMemberState_ROOM_MEMBER_STATE_JOINED
	case room.MemberStateReady:
		return pb.RoomMemberState_ROOM_MEMBER_STATE_READY
	case room.MemberStatePlaying:
		return pb.RoomMemberState_ROOM_MEMBER_STATE_PLAYING
	case room.MemberStateDisconnected:
		return pb.RoomMemberState_ROOM_MEMBER_STATE_DISCONNECTED
	case room.MemberStateLeft:
		return pb.RoomMemberState_ROOM_MEMBER_STATE_LEFT
	default:
		return pb.RoomMemberState_ROOM_MEMBER_STATE_UNSPECIFIED
	}
}

// historyItemsToProto 把战绩列表转换为协议层响应项。
func historyItemsToProto(items []history.MatchHistoryItem) []*pb.MatchHistoryItem {
	result := make([]*pb.MatchHistoryItem, 0, len(items))
	for _, item := range items {
		endedAtMs := int64(0)
		if item.EndedAt != nil {
			endedAtMs = item.EndedAt.UnixMilli()
		}
		result = append(result, &pb.MatchHistoryItem{
			MatchId:     item.MatchID,
			RoomId:      item.RoomID,
			StartedAtMs: item.StartedAt.UnixMilli(),
			EndedAtMs:   endedAtMs,
			ScoreDelta:  item.ScoreDelta,
			FinalScore:  item.FinalScore,
			Rank:        item.Rank,
		})
	}
	return result
}

// historyEventsToProto 把事件链明细转换为协议层视图。
func historyEventsToProto(events []history.MatchEventView) []*pb.MatchEventView {
	result := make([]*pb.MatchEventView, 0, len(events))
	for _, event := range events {
		result = append(result, &pb.MatchEventView{
			Seq:         event.Seq,
			EventType:   event.EventType,
			PayloadJson: event.PayloadJSON,
			CreatedAtMs: event.CreatedAt.UnixMilli(),
		})
	}
	return result
}
