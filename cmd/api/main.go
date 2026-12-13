package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/KaueTTS/notification-api/internal/api"
	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/logging"
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
	"github.com/KaueTTS/notification-api/internal/messaging/publisher"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
)

func main() {
	logger := logging.New("api")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("falha ao executar api", "erro", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := env.LoadAPI()
	if err != nil {
		return fmt.Errorf("configuração inválida: %w", err)
	}
	logging.Configure(logger, cfg.AppName, cfg.AppEnv)
	// Mantém o HTTP disponível mesmo quando o broker está fora do ar.
	brokerCtx, cancel := context.WithCancel(context.Background())
	var broker livePublisher
	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.connect(brokerCtx, cfg)
	}()
	app := api.Init(cfg.AppName, services.NewEmailService(&broker))
	err = api.Listen(ctx, app, cfg.Port)
	cancel()
	<-done
	return err
}

type livePublisher struct {
	current atomic.Pointer[publisher.Publisher]
}

func (b *livePublisher) Publish(ctx context.Context, msg models.Message) error {
	pub := b.current.Load()
	if pub == nil {
		return services.ErrUnavailable
	}
	return pub.Publish(ctx, msg)
}

func (b *livePublisher) connect(ctx context.Context, cfg env.API) {
	for ctx.Err() == nil {
		err := rabbitmq.Run(ctx, cfg.RabbitMQ, func(session context.Context, client *rabbitmq.Client) error {
			pub, err := publisher.New(client.Channel, client.Queue, cfg.PublishTimeout)
			if err != nil {
				return err
			}
			b.current.Store(pub)
			defer b.current.Store(nil)
			<-session.Done()
			return nil
		})
		if ctx.Err() != nil {
			return
		}
		slog.Warn("RabbitMQ indisponível, nova tentativa em 3s", "erro", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
