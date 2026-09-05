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
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
	"github.com/KaueTTS/notification-api/internal/configs/smtp"
)

// main configura o logger e executa a aplicação.
func main() {
	logger := newLogger()
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("falha ao iniciar aplicação", "erro", err)
		os.Exit(1)
	}
}

// newLogger cria um logger estruturado em JSON.
func newLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
}

// run inicializa as configurações e dependencias da aplicação.
func run(ctx context.Context, logger *slog.Logger) error {
	if err := env.Init(); err != nil {
		return fmt.Errorf("erro ao inicializar variáveis de ambiente: %w", err)
	}

	logger = logger.With("app", env.AppName, "env", env.AppEnv)
	slog.SetDefault(logger)

	if err := rabbitmq.Init(); err != nil {
		return fmt.Errorf("erro ao inicializar RabbitMQ: %w", err)
	}

	if err := smtp.Init(); err != nil {
		return fmt.Errorf("erro ao inicializar SMTP: %w", err)
	}

	app := api.Init()
	if err := api.Listen(ctx, app); err != nil {
		return fmt.Errorf("erro ao iniciar api: %w", err)
	}

	return nil
}
