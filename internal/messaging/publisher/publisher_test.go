package publisher

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

type fakeChannel struct {
	seq                  uint64
	confirms             chan amqp.Confirmation
	returns              chan amqp.Return
	initErr, errorOnSend error
	sent                 chan amqp.Publishing
}

func (f *fakeChannel) GetNextPublishSeqNo() uint64 { f.seq++; return f.seq }

func (f *fakeChannel) Confirm(noWait bool) error {
	if noWait {
		return errors.New("confirm sem espera")
	}
	return f.initErr
}
func (f *fakeChannel) NotifyPublish(c chan amqp.Confirmation) chan amqp.Confirmation {
	f.confirms = c
	return c
}
func (f *fakeChannel) NotifyReturn(c chan amqp.Return) chan amqp.Return { f.returns = c; return c }
func (f *fakeChannel) PublishWithContext(ctx context.Context, exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
	if exchange != "" || key != "notification.email" || !mandatory || immediate {
		return errors.New("roteamento incorreto")
	}
	if f.errorOnSend != nil {
		return f.errorOnSend
	}
	f.sent <- msg
	return nil
}

func setup(t *testing.T) (*Publisher, *fakeChannel) {
	t.Helper()
	f := &fakeChannel{sent: make(chan amqp.Publishing, 2)}
	p, err := New(f, "notification.email", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return p, f
}

func TestPublish(t *testing.T) {
	p, f := setup(t)
	msg := models.Message{ID: uuid.New(), Type: "email", To: "a@example.com", Subject: "Olá", Body: "Texto", CreatedAt: time.Now().UTC().Truncate(time.Second)}
	f.confirms <- amqp.Confirmation{DeliveryTag: 1, Ack: true}
	if err := p.Publish(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	got := <-f.sent
	if got.MessageId != msg.ID.String() || got.ContentType != "application/json" || got.DeliveryMode != amqp.Persistent || got.Type != msg.Type || got.Timestamp != msg.CreatedAt {
		t.Fatal("propriedades AMQP incorretas")
	}
	var decoded models.Message
	if err := json.Unmarshal(got.Body, &decoded); err != nil || decoded != msg {
		t.Fatalf("JSON inesperado: %s", got.Body)
	}
}

func TestPublishFailures(t *testing.T) {
	failure := errors.New("falha AMQP")
	if _, err := New(&fakeChannel{initErr: failure}, "notification.email", time.Second); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		prepare func(*fakeChannel)
		want    error
	}{
		{"write", func(f *fakeChannel) { f.errorOnSend = failure }, failure},
		{"nack", func(f *fakeChannel) { f.confirms <- amqp.Confirmation{DeliveryTag: 1, Ack: false} }, ErrNack},
		{"closed", func(f *fakeChannel) { close(f.confirms) }, amqp.ErrClosed},
		{"return before ack", func(f *fakeChannel) {
			f.returns <- amqp.Return{MessageId: uuid.Nil.String(), ReplyCode: 312}
			f.confirms <- amqp.Confirmation{DeliveryTag: 1, Ack: true}
		}, ErrUnroutable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, f := setup(t)
			tc.prepare(f)
			if err := p.Publish(t.Context(), models.Message{}); !errors.Is(err, tc.want) {
				t.Fatalf("esperado %v, recebido %v", tc.want, err)
			}
		})
	}
}

func TestNoPublishOnInvalidJSONOrCancellation(t *testing.T) {
	p, f := setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := p.Publish(ctx, models.Message{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := p.Publish(t.Context(), models.Message{CreatedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}); err == nil {
		t.Fatal("data inválida aceita")
	}
	if len(f.sent) != 0 {
		t.Fatal("mensagem enviada indevidamente")
	}
}

func TestTimeoutAndLateAck(t *testing.T) {
	p, f := setup(t)
	p.timeout = 100 * time.Millisecond
	if err := p.Publish(t.Context(), models.Message{ID: uuid.New()}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if len(f.sent) != 1 {
		t.Fatal("primeira mensagem não enviada")
	}
	f.confirms <- amqp.Confirmation{DeliveryTag: 1, Ack: true}
	done := make(chan error, 1)
	go func() { done <- p.Publish(t.Context(), models.Message{ID: uuid.New()}) }()
	select {
	case f.confirms <- amqp.Confirmation{DeliveryTag: 2, Ack: false}:
	case <-time.After(time.Second):
		t.Fatal("ACK tardio não consumido")
	}
	if err := <-done; !errors.Is(err, ErrNack) {
		t.Fatalf("confirmação da publicação anterior reutilizada: %v", err)
	}
}
