package testkit

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpx "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/http"
	wsadapter "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/ws"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	redisinfra "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/redis"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/history"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/idgen"
)

// AuthServer 表示一套面向 auth 集成测试的最小 WebSocket 服务栈。
type AuthServer struct {
	HTTPURL string
	WSURL   string
}

// RealtimeServer 表示包含 auth、lobby、room 全链路依赖的测试服务。
type RealtimeServer struct {
	HTTPURL string
	WSURL   string
}

// StartAuthServer 用真实 auth 服务和 ws 适配层启动一个测试服务器。
func StartAuthServer(t testing.TB, db *sql.DB) *AuthServer {
	t.Helper()
	logger := newTestLogger()
	authService := newAuthService(db)
	router := wsadapter.NewRouter(logger, authService, nil, nil, nil)

	httpServer := startHTTPServer(t, logger, router)
	return &AuthServer{HTTPURL: httpServer.URL, WSURL: wsURL(httpServer.URL)}
}

// StartRealtimeServer 用真实 auth、lobby、room 服务和 Redis 适配层启动完整测试服务器。
func StartRealtimeServer(t testing.TB, db *sql.DB, redisAddr string) *RealtimeServer {
	t.Helper()

	logger := newTestLogger()
	authService := newAuthService(db)
	clockSvc := clock.NewSystemClock()
	idGenerator := idgen.NewUUIDGenerator()

	redisClient, err := redisinfra.New(context.Background(), redisAddr, "", 0)
	if err != nil {
		t.Fatalf("创建测试 Redis 客户端失败: %v", err)
	}
	t.Cleanup(func() {
		_ = redisClient.Close()
	})

	presenceStore := redisinfra.NewPresenceStore(redisClient)
	roomRouteStore := redisinfra.NewRoomRouteStore(redisClient)
	reconnectStore := redisinfra.NewReconnectStore(redisClient)
	roomService := room.NewService(
		postgres.NewRoomRepository(db),
		presenceStore,
		roomRouteStore,
		clockSvc,
		idGenerator,
		room.WithMatchPersistence(postgres.NewMatchRepository(db), postgres.NewMatchEventRepository(db)),
		room.WithRuleEngine(rules.MockRuleEngine{}),
	)
	lobbyService := lobby.NewService(roomService, postgres.NewInviteRepository(db), presenceStore, clockSvc)
	historyService := history.NewService(postgres.NewHistoryRepository(db))

	router := wsadapter.NewRouter(logger, authService, lobbyService, roomService, presenceStore)
	router.SetHistoryService(historyService)
	router.SetReconnectStore(reconnectStore, 2*time.Minute)
	httpServer := startHTTPServer(t, logger, router)
	return &RealtimeServer{HTTPURL: httpServer.URL, WSURL: wsURL(httpServer.URL)}
}

// newAuthService 组装测试环境使用的 auth 服务，避免各类集成测试重复样板代码。
func newAuthService(db *sql.DB) *auth.Service {
	clockSvc := clock.NewSystemClock()
	idGenerator := idgen.NewUUIDGenerator()
	passwordHasher := auth.NewBcryptPasswordHasher()
	sessionManager := auth.NewOpaqueSessionManager(idGenerator, clockSvc, 2*time.Hour)
	return auth.NewService(
		postgres.NewUserRepository(db),
		postgres.NewSessionRepository(db),
		passwordHasher,
		sessionManager,
		clockSvc,
	)
}

// newTestLogger 返回丢弃输出的结构化日志，避免测试日志污染终端。
func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// startHTTPServer 把 healthz 和 ws 路由挂到同一个 httptest 服务上。
func startHTTPServer(t testing.TB, logger *slog.Logger, router *wsadapter.Router) *httptest.Server {
	t.Helper()
	server := wsadapter.NewServer(logger, router)
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.NewHealthHandler())
	mux.Handle("GET /ws", server)
	httpServer := httptest.NewServer(mux)
	t.Cleanup(httpServer.Close)
	return httpServer
}

// wsURL 把 httptest 返回的 HTTP 地址转换为 WebSocket 连接地址。
func wsURL(httpURL string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http") + "/ws"
}
