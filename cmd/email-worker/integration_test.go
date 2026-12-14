package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
	"github.com/KaueTTS/notification-api/internal/messaging/publisher"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	"github.com/google/uuid"
)

func TestIntegrationEmailWorker(t *testing.T) {
	if os.Getenv("RABBITMQ_INTEGRATION") != "1" || os.Getenv("MAILPIT_INTEGRATION") != "1" {
		t.Skip("requer RabbitMQ e Mailpit locais")
	}
	t.Setenv("RABBITMQ_QUEUE", "notification.test."+uuid.NewString())
	t.Setenv("RABBITMQ_PREFETCH", "1")
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1025")
	cfg, err := env.LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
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
	req := models.EmailRequest{To: "worker@example.com", Subject: "Teste do worker " + uuid.NewString(), Body: "Mensagem enviada pelo consumidor."}
	invalid := models.Message{ID: uuid.New(), Type: "sms", To: req.To, Subject: req.Subject, Body: req.Body, CreatedAt: time.Now().UTC()}
	if err := pub.Publish(t.Context(), invalid); err != nil {
		t.Fatal(err)
	}
	id, err := services.NewEmailService(pub).Create(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.Default()
	defer slog.SetDefault(logger)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- run(ctx, logger) }()
	httpClient := &http.Client{Timeout: 2 * time.Second}
	for {
		select {
		case err := <-done:
			t.Fatalf("worker encerrou antes da entrega: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
		count, err := countMessages(httpClient, req.Subject)
		if err != nil {
			cancel()
			<-done
			t.Fatal(err)
		}
		if count > 0 {
			break
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker não encerrou")
	}
	queue, err := client.Channel.QueueInspect(client.Queue)
	if err != nil {
		t.Fatal(err)
	}
	if queue.Messages != 0 || queue.Consumers != 0 {
		t.Fatalf("fila após encerramento: %+v", queue)
	}
	count, err := countMessages(httpClient, req.Subject)
	if err != nil || count != 1 {
		t.Fatalf("mensagens=%d erro=%v", count, err)
	}
	t.Logf("notificação %s entregue uma vez ao Mailpit", id)
}

func countMessages(client *http.Client, subject string) (int, error) {
	resp, err := client.Get("http://127.0.0.1:8025/api/v1/messages")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var inbox struct{ Messages []struct{ Subject string } }
	if err := json.NewDecoder(resp.Body).Decode(&inbox); err != nil {
		return 0, err
	}
	count := 0
	for _, msg := range inbox.Messages {
		if msg.Subject == subject {
			count++
		}
	}
	return count, nil
}
