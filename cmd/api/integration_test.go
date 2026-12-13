package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/api"
	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/rabbitmq"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	"github.com/google/uuid"
)

func TestIntegrationEmailHTTP(t *testing.T) {
	if os.Getenv("RABBITMQ_INTEGRATION") != "1" {
		t.Skip("requer RABBITMQ_INTEGRATION=1")
	}
	cfg, err := env.LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	cfg.RabbitMQ.Queue = "notification.test." + uuid.NewString()
	consumer, err := rabbitmq.Open(cfg.RabbitMQ)
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()
	defer func() {
		if _, err := consumer.Channel.QueueDelete(consumer.Queue, true, false, false); err != nil {
			t.Error(err)
		}
	}()
	var broker livePublisher
	app := api.Init("test", services.NewEmailService(&broker))
	post := func(want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader(`{"to":"usuario@email.com","subject":"Bem-vindo!","body":"Seu cadastro foi realizado com sucesso."}`))
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Test(req, 10000)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var body map[string]string
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("status %d, esperado %d: %v", res.StatusCode, want, body)
		}
		return body["id"]
	}
	post(503)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); broker.connect(ctx, cfg) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(10 * time.Second)
	for broker.current.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("publisher não conectou")
		}
		time.Sleep(20 * time.Millisecond)
	}
	id := post(202)
	delivery, ok, err := consumer.Channel.Get(consumer.Queue, true)
	if err != nil || !ok {
		t.Fatalf("mensagem ausente: %v", err)
	}
	var msg models.Message
	if err := json.Unmarshal(delivery.Body, &msg); err != nil {
		t.Fatal(err)
	}
	if id != msg.ID.String() || id != delivery.MessageId || msg.To != "usuario@email.com" || msg.Subject != "Bem-vindo!" || msg.Body != "Seu cadastro foi realizado com sucesso." {
		t.Fatalf("resposta e mensagem divergentes: %s / %s", id, msg.ID)
	}
	t.Logf("UUID confirmado no HTTP e no RabbitMQ: %s", id)
	if _, err := consumer.Channel.QueueDelete(consumer.Queue, true, true, false); err != nil {
		t.Fatal(err)
	}
	post(503)
}
