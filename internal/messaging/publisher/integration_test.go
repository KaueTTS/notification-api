package publisher_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
	"github.com/KaueTTS/notification-api/internal/messaging/publisher"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestIntegrationEmailPublisher(t *testing.T) {
	if os.Getenv("RABBITMQ_INTEGRATION") != "1" {
		t.Skip("requer RABBITMQ_INTEGRATION=1")
	}
	cfg, err := env.LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	cfg.RabbitMQ.Queue = "notification.test." + uuid.NewString()
	client, err := rabbitmq.Open(cfg.RabbitMQ)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer func() {
		if _, err := client.Channel.QueueDelete(client.Queue, true, false, false); err != nil {
			t.Error(err)
		}
	}()
	pub, err := publisher.New(client.Channel, client.Queue, cfg.PublishTimeout)
	if err != nil {
		t.Fatal(err)
	}
	service := services.NewEmailService(pub)
	req := models.EmailRequest{To: "teste@example.com", Subject: "Teste", Body: "Notificação"}
	if _, err := service.Create(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	delivery, ok, err := client.Channel.Get(client.Queue, true)
	if err != nil || !ok {
		t.Fatalf("mensagem ausente: %v", err)
	}
	var msg models.Message
	if err := json.Unmarshal(delivery.Body, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.ID == uuid.Nil || delivery.MessageId != msg.ID.String() || msg.Type != "email" || msg.To != req.To || msg.Subject != req.Subject || msg.Body != req.Body || msg.CreatedAt.IsZero() || delivery.DeliveryMode != amqp.Persistent || delivery.ContentType != "application/json" {
		t.Fatal("mensagem recebida não corresponde ao contrato")
	}
	if _, err := client.Channel.QueueDelete(client.Queue, true, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(t.Context(), req); !errors.Is(err, publisher.ErrUnroutable) {
		t.Fatalf("esperado erro de roteamento, recebido %v", err)
	}
}
