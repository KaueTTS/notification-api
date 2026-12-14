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
	"github.com/KaueTTS/notification-api/internal/email/services"
	"github.com/KaueTTS/notification-api/internal/messaging/consumer"
)

func main() {
	logger := logging.New("email-worker")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("falha ao executar email-worker", "erro", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := env.LoadWorker()
	if err != nil {
		return fmt.Errorf("configuração inválida: %w", err)
	}
	logging.Configure(logger, cfg.AppName, cfg.AppEnv)
	return rabbitmq.Run(ctx, cfg.RabbitMQ, func(ctx context.Context, client *rabbitmq.Client) error {
		sender, err := services.NewSMTPSender(cfg.SMTP)
		if err != nil {
			return fmt.Errorf("erro ao inicializar SMTP: %w", err)
		}
		slog.Info("worker iniciado", "smtp", sender.Address())
		err = consumer.Run(ctx, client.Channel, client.Queue, cfg.Prefetch, sender)
		slog.Info("worker encerrado")
		return err
	})
}
