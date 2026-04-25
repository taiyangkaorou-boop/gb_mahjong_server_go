package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// handleDiscardTile 处理当前轮玩家提交的出牌请求。
func (r *Router) handleDiscardTile(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.DiscardTileRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidAction)
	}
	events, err := r.roomService.DiscardTile(ctx, discardInputFromProto(principal.UserID, req))
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, req.GetRoomId(), events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
	}
}

// handleClaimAction 处理玩家对响应窗口提交的动作声明。
func (r *Router) handleClaimAction(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.ClaimActionRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidAction)
	}
	events, err := r.roomService.ClaimAction(ctx, claimInputFromProto(principal.UserID, req))
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, req.GetRoomId(), events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
	}
}

// handlePassAction 处理玩家对当前动作窗口的显式 PASS 请求。
func (r *Router) handlePassAction(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.PassActionRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok {
		return r.errorEnvelope(env.GetRequestId(), 0, room.ErrInvalidAction)
	}
	events, err := r.roomService.PassAction(ctx, passInputFromProto(principal.UserID, req))
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	r.scheduleDomainEvents(conn, req.GetRoomId(), events)
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
	}
}
