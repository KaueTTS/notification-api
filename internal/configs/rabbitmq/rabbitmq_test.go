package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"os"

	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	amqp "github.com/rabbitmq/amqp091-go"
)

func integrationConfig(t *testing.T) env.RabbitMQ {
	t.Helper()
	if os.Getenv("RABBITMQ_INTEGRATION") != "1" {
		t.Skip("defina RABBITMQ_INTEGRATION=1 para testar com um broker real")
	}
	cfg, err := env.LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	cfg.RabbitMQ.Queue = fmt.Sprintf("notification.test.%d", time.Now().UnixNano())
	return cfg.RabbitMQ
}

func TestIntegrationQueueLifecycle(t *testing.T) {
	cfg := integrationConfig(t)
	first, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if !first.conn.IsClosed() {
			first.Close()
		}
	}()
	second, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	defer func() {
		if _, err := second.Channel.QueueDelete(cfg.Queue, true, true, false); err != nil {
			t.Error(err)
		}
	}()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if !first.Channel.IsClosed() || !first.conn.IsClosed() {
		t.Fatal("recursos AMQP continuam abertos")
	}
	if _, err := second.Channel.QueueInspect(cfg.Queue); err != nil {
		t.Fatal(err)
	}
	probe, err := second.conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	// A mesma fila com durabilidade diferente deve gerar PRECONDITION_FAILED.
	_, err = probe.QueueDeclare(cfg.Queue, false, false, false, false, nil)
	var amqpErr *amqp.Error
	if !errors.As(err, &amqpErr) || amqpErr.Code != amqp.PreconditionFailed {
		t.Fatalf("esperado conflito de durabilidade, recebido %v", err)
	}
}

func TestIntegrationDisconnect(t *testing.T) {
	cfg := integrationConfig(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var client *Client
	err := Run(ctx, cfg, func(ctx context.Context, c *Client) error {
		client = c
		if _, err := c.Channel.QueueDelete(cfg.Queue, true, true, false); err != nil {
			return err
		}
		if err := c.Channel.Close(); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	})
	if !errors.Is(err, amqp.ErrClosed) || !client.conn.IsClosed() {
		t.Fatalf("falha no encerramento após perda do canal: %v", err)
	}
}
