package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// handleCreateRoom 处理创建房间请求。
func (r *Router) handleCreateRoom(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.CreateRoomRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidRoomInput)
	}
	snapshot, _, err := r.roomService.CreateRoom(ctx, room.CreateRoomInput{
		OwnerUserID:  principal.UserID,
		IsPublic:     req.GetIsPublic(),
		MaxPlayers:   req.GetMaxPlayers(),
		RuleSet:      req.GetRuleSet(),
		RoundsLimit:  req.GetRoundsLimit(),
		AllowMidJoin: req.GetAllowMidJoin(),
	})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, snapshot.Room.ID, []room.DomainEvent{
		room.RoomCreatedEvent{BaseEvent: room.BaseEvent{Name: "room.created"}, RoomID: snapshot.Room.ID},
		room.RoomSnapshotChangedEvent{BaseEvent: room.BaseEvent{Name: "room.snapshot_changed"}, RoomID: snapshot.Room.ID},
	})
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_CreateRoomResponse{CreateRoomResponse: &pb.CreateRoomResponse{
			RoomSnapshot: roomSnapshotToProto(snapshot),
		}},
	}
}

// handleJoinRoom 处理通过房间号或房间码加入房间的请求。
func (r *Router) handleJoinRoom(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.JoinRoomRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidRoomInput)
	}
	snapshot, events, err := r.roomService.JoinRoom(ctx, room.JoinRoomInput{UserID: principal.UserID, RoomID: req.GetRoomId(), RoomCode: req.GetRoomCode()})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, snapshot.Room.ID, events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_JoinRoomResponse{JoinRoomResponse: &pb.JoinRoomResponse{
			RoomSnapshot: roomSnapshotToProto(snapshot),
		}},
	}
}

// handleLeaveRoom 处理主动离开房间请求。
func (r *Router) handleLeaveRoom(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.LeaveRoomRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidRoomInput)
	}
	snapshot, events, err := r.roomService.LeaveRoom(ctx, room.LeaveRoomInput{UserID: principal.UserID, RoomID: req.GetRoomId()})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, snapshot.Room.ID, events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_LeaveRoomResponse{LeaveRoomResponse: &pb.LeaveRoomResponse{
			RoomSnapshot: roomSnapshotToProto(snapshot),
		}},
	}
}

// handleReady 处理成员准备请求。
func (r *Router) handleReady(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.ReadyRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidRoomInput)
	}
	snapshot, events, err := r.roomService.Ready(ctx, room.ReadyInput{UserID: principal.UserID, RoomID: req.GetRoomId()})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, snapshot.Room.ID, events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_ReadyResponse{ReadyResponse: &pb.ReadyResponse{
			RoomSnapshot: roomSnapshotToProto(snapshot),
		}},
	}
}

// handleCancelReady 处理取消准备请求。
func (r *Router) handleCancelReady(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.CancelReadyRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidRoomInput)
	}
	snapshot, events, err := r.roomService.CancelReady(ctx, room.ReadyInput{UserID: principal.UserID, RoomID: req.GetRoomId()})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, snapshot.Room.ID, events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_CancelReadyResponse{CancelReadyResponse: &pb.CancelReadyResponse{
			RoomSnapshot: roomSnapshotToProto(snapshot),
		}},
	}
}

// handleDissolveRoom 处理房主解散房间请求。
func (r *Router) handleDissolveRoom(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.DissolveRoomRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidRoomInput)
	}
	events, err := r.roomService.DissolveRoom(ctx, room.DissolveRoomInput{UserID: principal.UserID, RoomID: req.GetRoomId()})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, req.GetRoomId(), events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload:    &pb.ServerEnvelope_DissolveRoomResponse{DissolveRoomResponse: &pb.DissolveRoomResponse{}},
	}
}
