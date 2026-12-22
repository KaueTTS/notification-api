package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/textproto"
	"unicode/utf8"

	"github.com/KaueTTS/notification-api/internal/email/interfaces"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

func Run(ctx context.Context, ch *amqp.Channel, queue string, prefetch int, sender interfaces.EmailSender) error {
	if err := ch.Qos(prefetch, 0, false); err != nil {
		return fmt.Errorf("configurar QoS: %w", err)
	}
	deliveries, err := ch.ConsumeWithContext(ctx, queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("iniciar consumo de %s: %w", queue, err)
	}
	slog.Info("consumidor iniciado", "fila", queue, "prefetch", prefetch)
	return consume(ctx, deliveries, sender)
}

func consume(ctx context.Context, deliveries <-chan amqp.Delivery, sender interfaces.EmailSender) error {
	for d := range deliveries {
		// Ao cancelar, o fechamento do canal devolve ao broker as entregas
		// pendentes sem ACK. Só o envio já iniciado usa o prazo próprio do SMTP.
		if ctx.Err() != nil {
			continue
		}
		if err := process(context.WithoutCancel(ctx), d, sender); err != nil {
			return fmt.Errorf("confirmar processamento da entrega %d: %w", d.DeliveryTag, err)
		}
	}
	if ctx.Err() == nil {
		return errors.New("consumidor RabbitMQ encerrado inesperadamente")
	}
	return nil
}

func process(ctx context.Context, d amqp.Delivery, sender interfaces.EmailSender) error {
	msg, err := decode(d.Body)
	if err != nil {
		slog.Warn("notificação inválida", "entrega", d.DeliveryTag, "erro", err)
		return d.Reject(false)
	}
	if err := sender.Send(ctx, msg); err != nil {
		var smtpErr *textproto.Error
		permanent := errors.As(err, &smtpErr) && smtpErr.Code >= 500
		requeue := !permanent && !d.Redelivered
		slog.Error("envio não confirmado", "notification_id", msg.ID.String(), "requeue", requeue, "erro", err)
		return d.Nack(false, requeue)
	}
	return d.Ack(false)
}

func decode(body []byte) (models.Message, error) {
	var msg models.Message
	if !utf8.Valid(body) || json.Unmarshal(body, &msg) != nil {
		return msg, errors.New("JSON inválido")
	}
	if msg.ID == uuid.Nil || msg.Type != models.TypeEmail || msg.CreatedAt.IsZero() {
		return msg, errors.New("id, type ou created_at inválido")
	}
	req, err := (models.EmailRequest{To: msg.To, Subject: msg.Subject, Body: msg.Body}).Validated()
	if err != nil {
		return msg, err
	}
	msg.To, msg.Subject = req.To, req.Subject
	return msg, nil
}
