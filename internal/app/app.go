package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	redislib "github.com/redis/go-redis/v9"
	httpx "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/http"
	wsadapter "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/ws"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/config"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/shutdown"
)

// App 聚合当前进程运行所需的核心依赖与服务实例。
type App struct {
	cfg             config.Config
	logger          *slog.Logger
	db              *sql.DB
	redis           *redislib.Client
	authService     *auth.Service
	wsServer        *wsadapter.Server
	httpServer      *http.Server
	shutdownManager *shutdown.Manager
}

// New 根据配置和共享依赖创建应用实例。
func New(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
) (*App, error) {
	return bootstrap(ctx, cfg, logger)
}

// Run 启动 HTTP 与 WebSocket 服务，并在收到退出信号时有序关闭依赖。
func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		a.logger.Info("starting HTTP server", "addr", a.cfg.HTTPAddr)
		if err := a.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		a.logger.Info("shutdown requested")
		return a.shutdownManager.CloseAll(context.Background())
	case err := <-errCh:
		if err != nil {
			_ = a.shutdownManager.CloseAll(context.Background())
		}
		return err
	}
}

// newMux 统一注册当前阶段需要暴露的 HTTP 路由。
func newMux(wsServer *wsadapter.Server) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.NewHealthHandler())
	mux.Handle("GET /ws", wsServer)
	mux.Handle("GET /", http.NotFoundHandler())
	return mux
}
