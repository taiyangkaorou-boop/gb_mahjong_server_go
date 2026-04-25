package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/game"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// scheduleInviteBroadcast 在主响应返回后向受邀玩家推送邀请事件。
func (r *Router) scheduleInviteBroadcast(conn *Conn, invite lobby.Invite) {
	if conn == nil || r.broadcaster == nil {
		return
	}
	conn.AfterResponse(func() {
		r.broadcaster.BroadcastToUsers([]int64{invite.InviteeUserID}, func(userID int64) *pb.ServerEnvelope {
			return inviteReceivedEnvelope(invite)
		})
	})
}

// scheduleDomainEvents 在主响应返回后按顺序广播 room/game 领域事件。
func (r *Router) scheduleDomainEvents(conn *Conn, roomID int64, events []room.DomainEvent) {
	if conn == nil || len(events) == 0 || r.roomService == nil || r.broadcaster == nil {
		return
	}
	conn.AfterResponse(func() {
		snapshot, err := r.roomService.GetSnapshot(context.Background(), roomID)
		if err != nil {
			if r.logger != nil {
				r.logger.Warn("failed to load room snapshot for websocket broadcast", "room_id", roomID, "error", err)
			}
			return
		}
		targets := snapshotUserIDs(snapshot)
		for _, event := range events {
			switch current := event.(type) {
			case room.RoomSnapshotChangedEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return roomSnapshotEnvelope(snapshot)
				})
			case room.PlayerJoinedDomainEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return playerJoinedEnvelope(snapshot, current.UserID)
				})
			case room.PlayerLeftDomainEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return playerLeftEnvelope(snapshot, current.UserID)
				})
			case room.RoomDissolvedDomainEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return roomDissolvedEnvelope(current.RoomID)
				})
			case game.MatchStartedEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return matchStartedEnvelope(userID, snapshot, current)
				})
			case game.TileDiscardedEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return tileDiscardedEnvelope(current)
				})
			case game.ActionWindowOpenedEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return actionWindowEnvelope(userID, current)
				})
			case game.SettlementCompletedEvent:
				r.broadcaster.BroadcastToUsers(targets, func(userID int64) *pb.ServerEnvelope {
					return settlementEnvelope(current)
				})
			}
		}
	})
}

// snapshotUserIDs 从房间快照里提取需要接收广播的用户列表。
func snapshotUserIDs(snapshot room.Snapshot) []int64 {
	userIDs := make([]int64, 0, len(snapshot.Members))
	for _, member := range snapshot.Members {
		userIDs = append(userIDs, member.UserID)
	}
	return userIDs
}
