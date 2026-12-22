package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"time"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	amqp "github.com/rabbitmq/amqp091-go"
)

type Client struct {
	conn    *amqp.Connection
	Channel *amqp.Channel
	Queue   string
}

func Open(cfg env.RabbitMQ) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	endpoint := url.URL{Scheme: "amqp", Host: net.JoinHostPort(cfg.Host, cfg.Port)}
	conn, err := amqp.DialConfig(endpoint.String(), amqp.Config{
		SASL: []amqp.Authentication{&amqp.PlainAuth{Username: cfg.User, Password: cfg.Password}},
		Dial: amqp.DefaultDial(5 * time.Second),
	})
	if err != nil {
		return nil, fmt.Errorf("conectar ao RabbitMQ: %w", err)
	}

	client := &Client{conn: conn, Queue: cfg.Queue}
	client.Channel, err = conn.Channel()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("abrir canal AMQP: %w", err), client.Close())
	}
	_, err = client.Channel.QueueDeclare(cfg.Queue, true, false, false, false, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("declarar fila %q: %w", cfg.Queue, err), client.Close())
	}
	slog.Info("RabbitMQ conectado", "host", cfg.Host, "porta", cfg.Port, "fila", cfg.Queue)
	return client, nil
}

func (c *Client) Close() error {
	var channelErr, connErr error
	if c.Channel != nil && !c.Channel.IsClosed() {
		channelErr = c.Channel.Close()
	}
	if !c.conn.IsClosed() {
		connErr = c.conn.CloseDeadline(time.Now().Add(5 * time.Second))
	}
	slog.Info("RabbitMQ desconectado", "fila", c.Queue)
	return errors.Join(channelErr, connErr)
}

// Run encerra o serviço se o canal ou a conexão forem perdidos.
func Run(ctx context.Context, cfg env.RabbitMQ, serve func(context.Context, *Client) error) (err error) {
	client, err := Open(cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, client.Close()) }()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	closed := client.Channel.NotifyClose(make(chan *amqp.Error, 1))
	go func() {
		select {
		case <-ctx.Done():
		case reason := <-closed:
			if reason != nil {
				cancel(fmt.Errorf("canal AMQP interrompido: %w", reason))
			} else {
				cancel(amqp.ErrClosed)
			}
		}
	}()
	err = serve(ctx, client)
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return errors.Join(err, cause)
	}
	return err
}
