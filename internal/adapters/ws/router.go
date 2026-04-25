package ws

import (
	"context"
	"log/slog"
	"time"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/history"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// Router 根据请求 payload 类型把消息分发到具体模块处理函数。
type Router struct {
	logger       *slog.Logger
	authService  *auth.Service
	lobbyService *lobby.Service
	roomService  *room.Service
	history      *history.Service
	presence     room.PresenceStore
	broadcaster  *Broadcaster
	reconnect    room.ReconnectStore
	reconnectTTL time.Duration
}

// NewRouter 创建挂载 auth、lobby、room 能力的 WebSocket 路由器。
func NewRouter(logger *slog.Logger, authService *auth.Service, lobbyService *lobby.Service, roomService *room.Service, presence room.PresenceStore) *Router {
	return &Router{
		logger:       logger,
		authService:  authService,
		lobbyService: lobbyService,
		roomService:  roomService,
		presence:     presence,
		broadcaster:  NewBroadcaster(logger),
		reconnectTTL: 2 * time.Minute,
	}
}

// SetHistoryService 为路由器补充 history 模块读接口。
func (r *Router) SetHistoryService(service *history.Service) {
	r.history = service
}

// SetReconnectStore 为路由器补充断线重连辅助缓存实现。
func (r *Router) SetReconnectStore(store room.ReconnectStore, ttl time.Duration) {
	r.reconnect = store
	if ttl > 0 {
		r.reconnectTTL = ttl
	}
}

// Route 执行鉴权前置检查，并按 oneof payload 分发请求。
func (r *Router) Route(ctx context.Context, conn *Conn, env *pb.ClientEnvelope) *pb.ServerEnvelope {
	if err := r.ensureAuthenticated(ctx, conn, env); err != nil {
		return r.errorEnvelope(env.GetRequestId(), 0, err)
	}

	switch payload := env.Payload.(type) {
	case *pb.ClientEnvelope_RegisterRequest:
		return r.handleRegister(ctx, env, payload.RegisterRequest)
	case *pb.ClientEnvelope_LoginRequest:
		return r.handleLogin(ctx, conn, env, payload.LoginRequest)
	case *pb.ClientEnvelope_AuthenticateSessionRequest:
		return r.handleAuthenticateSession(ctx, conn, env, payload.AuthenticateSessionRequest)
	case *pb.ClientEnvelope_LogoutRequest:
		return r.handleLogout(ctx, conn, env)
	case *pb.ClientEnvelope_ListRoomsRequest:
		return r.handleListRooms(ctx, env, payload.ListRoomsRequest)
	case *pb.ClientEnvelope_InviteUserRequest:
		return r.handleInviteUser(ctx, conn, env, payload.InviteUserRequest)
	case *pb.ClientEnvelope_AcceptInviteRequest:
		return r.handleAcceptInvite(ctx, conn, env, payload.AcceptInviteRequest)
	case *pb.ClientEnvelope_RejectInviteRequest:
		return r.handleRejectInvite(ctx, conn, env, payload.RejectInviteRequest)
	case *pb.ClientEnvelope_CreateRoomRequest:
		return r.handleCreateRoom(ctx, conn, env, payload.CreateRoomRequest)
	case *pb.ClientEnvelope_JoinRoomRequest:
		return r.handleJoinRoom(ctx, conn, env, payload.JoinRoomRequest)
	case *pb.ClientEnvelope_LeaveRoomRequest:
		return r.handleLeaveRoom(ctx, conn, env, payload.LeaveRoomRequest)
	case *pb.ClientEnvelope_ReadyRequest:
		return r.handleReady(ctx, conn, env, payload.ReadyRequest)
	case *pb.ClientEnvelope_CancelReadyRequest:
		return r.handleCancelReady(ctx, conn, env, payload.CancelReadyRequest)
	case *pb.ClientEnvelope_DissolveRoomRequest:
		return r.handleDissolveRoom(ctx, conn, env, payload.DissolveRoomRequest)
	case *pb.ClientEnvelope_DiscardTileRequest:
		return r.handleDiscardTile(ctx, conn, env, payload.DiscardTileRequest)
	case *pb.ClientEnvelope_ClaimActionRequest:
		return r.handleClaimAction(ctx, conn, env, payload.ClaimActionRequest)
	case *pb.ClientEnvelope_PassActionRequest:
		return r.handlePassAction(ctx, conn, env, payload.PassActionRequest)
	case *pb.ClientEnvelope_ReconnectSnapshotRequest:
		return r.handleReconnectSnapshot(ctx, conn, env, payload.ReconnectSnapshotRequest)
	case *pb.ClientEnvelope_ListMatchHistoryRequest:
		return r.handleListMatchHistory(ctx, conn, env, payload.ListMatchHistoryRequest)
	case *pb.ClientEnvelope_GetMatchDetailRequest:
		return r.handleGetMatchDetail(ctx, conn, env, payload.GetMatchDetailRequest)
	default:
		return r.errorEnvelope(env.GetRequestId(), 0, auth.ErrInvalidInput)
	}
}

// errorEnvelope 生成统一格式的错误响应，确保客户端总能拿到标准错误码。
func (r *Router) errorEnvelope(requestID string, seq uint64, err error) *pb.ServerEnvelope {
	return &pb.ServerEnvelope{
		RequestId:  requestID,
		Seq:        seq,
		ServerTsMs: r.nowUnixMilli(),
		Error:      mapError(err),
	}
}

// nowUnixMilli 返回当前 UTC 时间戳毫秒值，便于所有响应复用同一时间来源。
func (r *Router) nowUnixMilli() int64 {
	return authNow().UnixMilli()
}

// markOnline 把当前用户写入在线态缓存，失败时只记录日志不影响主流程。
func (r *Router) markOnline(ctx context.Context, userID int64) {
	if r.presence == nil {
		return
	}
	if err := r.presence.SetOnline(ctx, userID); err != nil {
		r.logger.Warn("failed to mark user online", "user_id", userID, "error", err)
	}
}

// markOffline 把当前用户从在线态缓存中移除，失败时只记录日志不影响主流程。
func (r *Router) markOffline(ctx context.Context, userID int64) {
	if r.presence == nil {
		return
	}
	if err := r.presence.SetOffline(ctx, userID); err != nil {
		r.logger.Warn("failed to mark user offline", "user_id", userID, "error", err)
	}
}

// handleDisconnect 在连接断开时清理在线态和本地缓存主体信息。
func (r *Router) handleDisconnect(ctx context.Context, conn *Conn) {
	if principal, ok := connPrincipal(conn); ok {
		r.markOffline(ctx, principal.UserID)
		r.broadcaster.Unregister(principal.UserID, conn)
		if r.reconnect != nil && r.roomService != nil {
			if roomID, hasRoom, err := r.roomService.CurrentRoomID(ctx, principal.UserID); err == nil && hasRoom {
				_ = r.reconnect.SaveRoomID(ctx, principal.UserID, roomID, r.reconnectTTL)
			}
		}
	}
	conn.ClearPrincipal()
}
