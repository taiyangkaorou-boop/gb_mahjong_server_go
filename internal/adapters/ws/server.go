package ws

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

// upgrader 统一约束 WebSocket 握手阶段的缓冲区和来源校验策略。
var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		// V1 开发阶段先放开来源校验，后续可按部署环境收紧。
		return true
	},
}

// Server 负责处理 WebSocket 握手、收包、解码和回包。
type Server struct {
	logger *slog.Logger
	router *Router
}

// NewServer 创建 WebSocket 入口处理器。
func NewServer(logger *slog.Logger, router *Router) *Server {
	return &Server{logger: logger, router: router}
}

// ServeHTTP 把一个长连接中的每个 protobuf 请求交给路由器处理。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	wsConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.logger.Error("failed to upgrade websocket", "error", err)
		return
	}
	defer wsConn.Close()

	conn := NewConn(wsConn, clientIPFromRequest(r), r.UserAgent())
	defer s.router.handleDisconnect(context.Background(), conn)
	for {
		// 读超时用于及时发现死连接，后续可替换为更完整的心跳机制。
		if err := wsConn.SetReadDeadline(time.Now().Add(60 * time.Second)); err != nil {
			s.logger.Error("failed to set read deadline", "error", err)
			return
		}

		messageType, payload, err := wsConn.ReadMessage()
		if err != nil {
			return
		}
		if messageType != websocket.BinaryMessage {
			_ = s.writeEnvelope(conn, s.router.errorEnvelope("", conn.NextSeq(), errInvalidFrameType))
			continue
		}

		var env pb.ClientEnvelope
		if err := proto.Unmarshal(payload, &env); err != nil {
			_ = s.writeEnvelope(conn, s.router.errorEnvelope("", conn.NextSeq(), errInvalidEnvelope))
			continue
		}

		response := s.router.Route(context.Background(), conn, &env)
		response.Seq = conn.NextSeq()
		if err := s.writeEnvelope(conn, response); err != nil {
			return
		}
		conn.RunAfterResponse()
	}
}

// clientIPFromRequest 尽量从握手请求里提取真实客户端地址。
func clientIPFromRequest(r *http.Request) string {
	if forwardedFor := r.Header.Get("X-Forwarded-For"); forwardedFor != "" {
		return forwardedFor
	}
	if realIP := r.Header.Get("X-Real-Ip"); realIP != "" {
		return realIP
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// writeEnvelope 把服务端封包编码为 protobuf 二进制并写回连接。
func (s *Server) writeEnvelope(conn *Conn, env *pb.ServerEnvelope) error {
	return conn.WriteEnvelope(env)
}
