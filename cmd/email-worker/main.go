package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/logging"
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
	"github.com/KaueTTS/notification-api/internal/configs/smtp"
)

func main() {
	logger := logging.New("email-worker")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("falha ao iniciar email-worker", "erro", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := env.LoadWorker()
	if err != nil {
		return fmt.Errorf("configuração inválida: %w", err)
	}
	logging.Configure(logger, cfg.AppName, cfg.AppEnv)
	if err := rabbitmq.Init(cfg.RabbitMQ); err != nil {
		return fmt.Errorf("erro ao inicializar RabbitMQ: %w", err)
	}
	if err := smtp.Init(cfg.SMTP); err != nil {
		return fmt.Errorf("erro ao inicializar SMTP: %w", err)
	}
	slog.Info("worker iniciado")
	<-ctx.Done()
	slog.Info("worker encerrado")
	return nil
}
