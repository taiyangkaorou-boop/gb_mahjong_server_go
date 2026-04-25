package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// handleListRooms 处理大厅列房请求。
func (r *Router) handleListRooms(ctx context.Context, env *pb.ClientEnvelope, req *pb.ListRoomsRequest) *pb.ServerEnvelope {
	rooms, err := r.lobbyService.ListRooms(ctx, lobby.ListRoomsInput{Limit: req.GetLimit(), Offset: req.GetOffset(), PublicOnly: req.GetPublicOnly()})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_ListRoomsResponse{ListRoomsResponse: &pb.ListRoomsResponse{
			Rooms: roomsToProto(rooms),
		}},
	}
}

// handleInviteUser 处理发送邀请请求。
func (r *Router) handleInviteUser(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.InviteUserRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, lobby.ErrInviteeOffline)
	}
	invite, err := r.lobbyService.InviteUser(ctx, lobby.InviteUserInput{
		RoomID:          req.GetRoomId(),
		InviterUserID:   principal.UserID,
		InviterUsername: principal.Username,
		InviteeUserID:   req.GetInviteeUserId(),
	})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleInviteBroadcast(conn, invite)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload:    &pb.ServerEnvelope_InviteUserResponse{InviteUserResponse: &pb.InviteUserResponse{InviteId: invite.ID}},
	}
}

// handleAcceptInvite 处理接受邀请请求，并返回加入后的房间快照。
func (r *Router) handleAcceptInvite(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.AcceptInviteRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, lobby.ErrInviteeOffline)
	}
	snapshot, err := r.lobbyService.AcceptInvite(ctx, lobby.AcceptInviteInput{InviteID: req.GetInviteId(), InviteeUserID: principal.UserID})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, snapshot.Room.ID, []room.DomainEvent{
		room.PlayerJoinedDomainEvent{BaseEvent: room.BaseEvent{Name: "room.player_joined"}, RoomID: snapshot.Room.ID, UserID: principal.UserID},
		room.RoomSnapshotChangedEvent{BaseEvent: room.BaseEvent{Name: "room.snapshot_changed"}, RoomID: snapshot.Room.ID},
	})
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_AcceptInviteResponse{AcceptInviteResponse: &pb.AcceptInviteResponse{
			RoomSnapshot: roomSnapshotToProto(snapshot),
		}},
	}
}

// handleRejectInvite 处理拒绝邀请请求。
func (r *Router) handleRejectInvite(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.RejectInviteRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, lobby.ErrInviteeOffline)
	}
	if err := r.lobbyService.RejectInvite(ctx, lobby.RejectInviteInput{InviteID: req.GetInviteId(), InviteeUserID: principal.UserID}); err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload:    &pb.ServerEnvelope_RejectInviteResponse{RejectInviteResponse: &pb.RejectInviteResponse{}},
	}
}
