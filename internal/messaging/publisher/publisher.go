package publisher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	ErrUnroutable = errors.New("mensagem sem rota")
	ErrNack       = errors.New("publicação rejeitada pelo RabbitMQ")
)

type channel interface {
	Confirm(bool) error
	GetNextPublishSeqNo() uint64
	NotifyPublish(chan amqp.Confirmation) chan amqp.Confirmation
	NotifyReturn(chan amqp.Return) chan amqp.Return
	PublishWithContext(context.Context, string, string, bool, bool, amqp.Publishing) error
}

type Publisher struct {
	ch       channel
	queue    string
	timeout  time.Duration
	confirms <-chan amqp.Confirmation
	returns  <-chan amqp.Return
	busy     chan struct{}
}

var _ services.Publisher = (*Publisher)(nil)

// New reserva o canal exclusivamente para as publicações deste produtor.
func New(ch channel, queue string, timeout time.Duration) (*Publisher, error) {
	if timeout <= 0 || queue == "" {
		return nil, errors.New("fila e timeout positivo são obrigatórios")
	}
	if err := ch.Confirm(false); err != nil {
		return nil, fmt.Errorf("habilitar confirmações AMQP: %w", err)
	}
	return &Publisher{
		ch:       ch,
		queue:    queue,
		timeout:  timeout,
		confirms: ch.NotifyPublish(make(chan amqp.Confirmation, 1)),
		returns:  ch.NotifyReturn(make(chan amqp.Return, 1)),
		busy:     make(chan struct{}, 1),
	}, nil
}

func (p *Publisher) Publish(ctx context.Context, msg models.Message) (err error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	logger := slog.With("notification_id", msg.ID.String(), "fila", p.queue)
	defer func() {
		if err != nil {
			logger.Error("falha ao publicar notificação", "erro", err)
		} else {
			logger.Info("publicação confirmada")
		}
	}()
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("serializar notificação: %w", err)
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w: %w", services.ErrUnavailable, err)
		}
	}()
	payload := amqp.Publishing{
		MessageId: msg.ID.String(), Type: msg.Type, Timestamp: msg.CreatedAt,
		ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: body,
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case p.busy <- struct{}{}:
	}
	// A escrita AMQP pode bloquear mesmo após o cancelamento. Mantemos uma
	// escrita por vez para associar cada publicação ao seu número de sequência.
	result := make(chan error, 1)
	go func() {
		defer func() { <-p.busy }()
		result <- p.send(ctx, payload)
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-result:
		return err
	}
}

func (p *Publisher) send(ctx context.Context, payload amqp.Publishing) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	seq := p.ch.GetNextPublishSeqNo()
	if err := p.ch.PublishWithContext(ctx, "", p.queue, true, false, payload); err != nil {
		return fmt.Errorf("enviar mensagem AMQP: %w", err)
	}
	// Uma publicação anterior pode ter expirado antes do retorno ou do ACK.
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case r, ok := <-p.returns:
			if !ok {
				return amqp.ErrClosed
			}
			if r.MessageId == payload.MessageId {
				return routeError(r)
			}
		case confirm, ok := <-p.confirms:
			if !ok {
				return amqp.ErrClosed
			}
			if confirm.DeliveryTag != seq {
				continue
			}
			// basic.return precede basic.ack. Se ambos estiverem prontos, a
			// devolução deve prevalecer mesmo quando o select escolhe o ACK.
			select {
			case r, ok := <-p.returns:
				if !ok {
					return amqp.ErrClosed
				}
				if r.MessageId == payload.MessageId {
					return routeError(r)
				}
			default:
			}
			if !confirm.Ack {
				return ErrNack
			}
			return nil
		}
	}
}

func routeError(r amqp.Return) error {
	return fmt.Errorf("%w: %d %s", ErrUnroutable, r.ReplyCode, r.ReplyText)
}
