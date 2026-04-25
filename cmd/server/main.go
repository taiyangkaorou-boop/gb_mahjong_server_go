package main

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/app"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/config"
	logx "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/log"
)

// main 负责装配根上下文、加载配置并启动整个服务进程。
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}

	logger := logx.New(cfg.LogLevel)
	application, err := app.New(ctx, cfg, logger)
	if err != nil {
		logger.Error("failed to bootstrap application", "error", err)
		panic(err)
	}

	if err := application.Run(ctx); err != nil {
		logger.Error("application exited with error", "error", err)
		panic(err)
	}
}
