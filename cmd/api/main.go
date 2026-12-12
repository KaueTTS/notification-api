package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/KaueTTS/notification-api/internal/api"
	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/logging"
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
)

func main() {
	logger := logging.New("api")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("falha ao iniciar api", "erro", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := env.LoadAPI()
	if err != nil {
		return fmt.Errorf("configuração inválida: %w", err)
	}
	logging.Configure(logger, cfg.AppName, cfg.AppEnv)
	if err := rabbitmq.Init(cfg.RabbitMQ); err != nil {
		return fmt.Errorf("erro ao inicializar RabbitMQ: %w", err)
	}
	return api.Listen(ctx, api.Init(cfg.AppName), cfg.Port)
}
