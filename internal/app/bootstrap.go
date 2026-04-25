package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/rules/gbmj"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/ws"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	redisinfra "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/redis"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/history"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/config"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/idgen"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/shutdown"
)

// bootstrap 负责把基础设施、领域服务和传输适配层连接成一个可运行的应用。
func bootstrap(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
) (*App, error) {
	db, err := postgres.Open(ctx, cfg.PostgresDSN)
	if err != nil {
		return nil, err
	}

	redisClient, err := redisinfra.New(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	shutdownManager := shutdown.New(cfg.ShutdownTimeout)
	shutdownManager.Add(
		func(ctx context.Context) error { return redisClient.Close() },
		func(ctx context.Context) error { return db.Close() },
	)

	// 先装配 auth 链路，后续其他模块会以同样模式逐步接入。
	userRepo := postgres.NewUserRepository(db)
	sessionRepo := postgres.NewSessionRepository(db)
	clockSvc := clock.NewSystemClock()
	idGenerator := idgen.NewUUIDGenerator()
	passwordHasher := auth.NewBcryptPasswordHasher()
	sessionManager := auth.NewOpaqueSessionManager(idGenerator, clockSvc, cfg.AuthTokenTTL)
	authService := auth.NewService(userRepo, sessionRepo, passwordHasher, sessionManager, clockSvc)
	presenceStore := redisinfra.NewPresenceStore(redisClient)
	roomRouteStore := redisinfra.NewRoomRouteStore(redisClient)
	reconnectStore := redisinfra.NewReconnectStore(redisClient)
	roomRepo := postgres.NewRoomRepository(db)
	matchRepo := postgres.NewMatchRepository(db)
	matchEventRepo := postgres.NewMatchEventRepository(db)
	historyRepo := postgres.NewHistoryRepository(db)
	inviteRepo := postgres.NewInviteRepository(db)
	ruleEngine, err := newRuleEngine(cfg)
	if err != nil {
		_ = redisClient.Close()
		_ = db.Close()
		return nil, err
	}
	roomService := room.NewService(
		roomRepo,
		presenceStore,
		roomRouteStore,
		clockSvc,
		idGenerator,
		room.WithMatchPersistence(matchRepo, matchEventRepo),
		room.WithRuleEngine(ruleEngine),
	)
	lobbyService := lobby.NewService(roomService, inviteRepo, presenceStore, clockSvc)
	historyService := history.NewService(historyRepo)

	router := ws.NewRouter(logger, authService, lobbyService, roomService, presenceStore)
	router.SetHistoryService(historyService)
	router.SetReconnectStore(reconnectStore, 2*time.Minute)
	wsServer := ws.NewServer(logger, router)
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           newMux(wsServer),
		ReadHeaderTimeout: 5 * time.Second,
	}
	shutdownManager.Add(httpServer.Shutdown)

	return &App{
		cfg:             cfg,
		logger:          logger,
		db:              db,
		redis:           redisClient,
		authService:     authService,
		wsServer:        wsServer,
		httpServer:      httpServer,
		shutdownManager: shutdownManager,
	}, nil
}

// newRuleEngine 根据配置选择运行时规则引擎，默认接入真实 GB-Mahjong bridge。
func newRuleEngine(cfg config.Config) (rules.RuleEngine, error) {
	switch cfg.RuleEngine {
	case "gbmj":
		return gbmj.New(), nil
	case "mock":
		return rules.MockRuleEngine{}, nil
	default:
		return nil, configError("unsupported rule engine", cfg.RuleEngine)
	}
}

// configError 统一包装启动阶段的配置错误。
func configError(message, value string) error {
	return &bootstrapError{message: message, value: value}
}

// bootstrapError 表示启动装配前即可判定的配置错误。
type bootstrapError struct {
	message string
	value   string
}

// Error 返回便于日志记录的配置错误描述。
func (e *bootstrapError) Error() string {
	return e.message + ": " + e.value
}
