package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"net/textproto"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

type senderFunc func(context.Context, models.Message) error

func (f senderFunc) Send(ctx context.Context, msg models.Message) error { return f(ctx, msg) }

type receipt struct {
	action            string
	tag               uint64
	multiple, requeue bool
}
type recorder struct {
	calls []receipt
	err   error
}

func (r *recorder) Ack(tag uint64, multiple bool) error {
	r.calls = append(r.calls, receipt{"ack", tag, multiple, false})
	return r.err
}
func (r *recorder) Nack(tag uint64, multiple, requeue bool) error {
	r.calls = append(r.calls, receipt{"nack", tag, multiple, requeue})
	return r.err
}
func (r *recorder) Reject(tag uint64, requeue bool) error {
	r.calls = append(r.calls, receipt{"reject", tag, false, requeue})
	return r.err
}

func valid() models.Message {
	return models.Message{ID: uuid.New(), Type: "email", To: "teste@example.com", Subject: "Olá", Body: "Notificação", CreatedAt: time.Now().UTC()}
}

func delivery(t *testing.T, r *recorder, msg models.Message) amqp.Delivery {
	t.Helper()
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	return amqp.Delivery{Body: raw, DeliveryTag: 7, Acknowledger: r}
}

func TestProcess(t *testing.T) {
	for _, tc := range []struct {
		name        string
		sendErr     error
		redelivered bool
		want        receipt
	}{
		{"success", nil, false, receipt{"ack", 7, false, false}},
		{"temporary", &textproto.Error{Code: 451}, false, receipt{"nack", 7, false, true}},
		{"permanent", &textproto.Error{Code: 550}, false, receipt{"nack", 7, false, false}},
		{"second failure", context.DeadlineExceeded, true, receipt{"nack", 7, false, false}},
		{"retry success", nil, true, receipt{"ack", 7, false, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := new(recorder)
			msg := valid()
			d := delivery(t, r, msg)
			d.Redelivered = tc.redelivered
			sends := 0
			err := process(t.Context(), d, senderFunc(func(_ context.Context, got models.Message) error {
				sends++
				if got != msg || len(r.calls) != 0 {
					t.Fatal("mensagem alterada ou confirmação antecipada")
				}
				return tc.sendErr
			}))
			if err != nil || sends != 1 || len(r.calls) != 1 || r.calls[0] != tc.want {
				t.Fatalf("envios=%d confirmações=%v erro=%v", sends, r.calls, err)
			}
		})
	}
}

func TestInvalidDelivery(t *testing.T) {
	for name, change := range map[string]func(*models.Message){
		"id":      func(m *models.Message) { m.ID = uuid.Nil },
		"type":    func(m *models.Message) { m.Type = "sms" },
		"time":    func(m *models.Message) { m.CreatedAt = time.Time{} },
		"address": func(m *models.Message) { m.To = "invalido" },
		"subject": func(m *models.Message) { m.Subject = "teste\r\nBcc: a@example.com" },
		"body":    func(m *models.Message) { m.Body = " " },
		"json":    nil,
	} {
		t.Run(name, func(t *testing.T) {
			r := new(recorder)
			msg := valid()
			if change != nil {
				change(&msg)
			}
			d := delivery(t, r, msg)
			if change == nil {
				d.Body = []byte("{")
			}
			err := process(t.Context(), d, senderFunc(func(context.Context, models.Message) error { t.Fatal("envio indevido"); return nil }))
			if err != nil || len(r.calls) != 1 || r.calls[0] != (receipt{"reject", 7, false, false}) {
				t.Fatalf("confirmações=%v erro=%v", r.calls, err)
			}
		})
	}
}

func TestAckError(t *testing.T) {
	r := &recorder{err: errors.New("canal fechado")}
	err := process(t.Context(), delivery(t, r, valid()), senderFunc(func(context.Context, models.Message) error { return nil }))
	if !errors.Is(err, r.err) || len(r.calls) != 1 {
		t.Fatalf("erro de ACK ignorado: %v", err)
	}
}

func TestShutdownFinishesOnlyActiveSend(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := new(recorder)
	pending := make(chan amqp.Delivery, 2)
	pending <- delivery(t, r, valid())
	pending <- delivery(t, r, valid())
	close(pending)
	sends := 0
	err := consume(ctx, pending, senderFunc(func(sendCtx context.Context, _ models.Message) error {
		sends++
		cancel()
		if sendCtx.Err() != nil {
			t.Fatal("envio interrompido")
		}
		return nil
	}))
	if err != nil || sends != 1 || len(r.calls) != 1 || r.calls[0].action != "ack" {
		t.Fatalf("envios=%d confirmações=%v erro=%v", sends, r.calls, err)
	}
}
