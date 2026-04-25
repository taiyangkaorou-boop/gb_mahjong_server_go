package ws

import (
	"context"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/history"
)

// handleReconnectSnapshot 处理断线重连后的房间与对局快照恢复请求。
func (r *Router) handleReconnectSnapshot(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.ReconnectSnapshotRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok || r.roomService == nil {
		return r.errorEnvelope(env.GetRequestId(), 0, auth.ErrUnauthorized)
	}

	roomID := req.GetRoomId()
	if roomID == 0 && r.reconnect != nil {
		if storedRoomID, found, err := r.reconnect.GetRoomID(ctx, principal.UserID); err == nil && found {
			roomID = storedRoomID
		}
	}
	if roomID == 0 {
		return r.errorEnvelope(env.GetRequestId(), 0, auth.ErrInvalidInput)
	}

	snapshot, matchView, err := r.roomService.ReconnectSnapshot(ctx, principal.UserID, roomID)
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	if r.reconnect != nil {
		_ = r.reconnect.ClearRoomID(ctx, principal.UserID)
	}

	var matchSnapshot *pb.MatchSnapshot
	if matchView != nil {
		matchSnapshot = matchSnapshotToProto(snapshot, *matchView)
	}
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_ReconnectSnapshotResponse{
			ReconnectSnapshotResponse: &pb.ReconnectSnapshotResponse{
				RoomSnapshot:  roomSnapshotToProto(snapshot),
				MatchSnapshot: matchSnapshot,
			},
		},
	}
}

// handleListMatchHistory 处理战绩分页查询请求。
func (r *Router) handleListMatchHistory(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.ListMatchHistoryRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok || r.history == nil {
		return r.errorEnvelope(env.GetRequestId(), 0, auth.ErrUnauthorized)
	}
	items, err := r.history.ListMatchHistory(ctx, history.ListMatchHistoryInput{
		UserID: principal.UserID,
		Limit:  req.GetLimit(),
		Offset: req.GetOffset(),
	})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_ListMatchHistoryResponse{
			ListMatchHistoryResponse: &pb.ListMatchHistoryResponse{Items: historyItemsToProto(items)},
		},
	}
}

// handleGetMatchDetail 处理单局事件链明细查询请求。
func (r *Router) handleGetMatchDetail(ctx context.Context, conn *Conn, env *pb.ClientEnvelope, req *pb.GetMatchDetailRequest) *pb.ServerEnvelope {
	principal, ok := connPrincipal(conn)
	if !ok || r.history == nil {
		return r.errorEnvelope(env.GetRequestId(), 0, auth.ErrUnauthorized)
	}
	matchID, events, err := r.history.GetMatchDetail(ctx, history.GetMatchDetailInput{
		UserID:  principal.UserID,
		MatchID: req.GetMatchId(),
	})
	if err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}
	return &pb.ServerEnvelope{
		RequestId:  env.GetRequestId(),
		ServerTsMs: r.nowUnixMilli(),
		Payload: &pb.ServerEnvelope_GetMatchDetailResponse{
			GetMatchDetailResponse: &pb.GetMatchDetailResponse{
				MatchId: matchID,
				Events:  historyEventsToProto(events),
			},
		},
	}
}
