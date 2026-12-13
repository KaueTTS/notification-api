package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	"github.com/google/uuid"
)

type fakePublisher struct {
	messages []models.Message
	err      error
}

func (p *fakePublisher) Publish(_ context.Context, msg models.Message) error {
	p.messages = append(p.messages, msg)
	return p.err
}

func TestCreateEmailContract(t *testing.T) {
	var req models.EmailRequest
	if err := json.Unmarshal([]byte(`{"to":" usuario@email.com ","subject":" Novo filme disponível! ","body":"  Linha 1\nLinha 2\n"}`), &req); err != nil {
		t.Fatal(err)
	}
	pub := &fakePublisher{}
	service := services.NewEmailService(pub)
	before := time.Now().Truncate(time.Second)
	for i := range 2 {
		if _, err := service.Create(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		if len(pub.messages) != i+1 {
			t.Fatalf("esperada uma publicação por chamada, total recebido %d", len(pub.messages))
		}
		msg := pub.messages[i]
		if msg.ID.Version() != 4 || msg.ID.Variant() != uuid.RFC4122 {
			t.Fatalf("UUID v4 inválido: %s", msg.ID)
		}
		if msg.CreatedAt.Location() != time.UTC || msg.CreatedAt.Before(before) || msg.CreatedAt.After(time.Now()) {
			t.Fatalf("created_at inválido: %v", msg.CreatedAt)
		}
		data, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]string
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"id": msg.ID.String(), "type": "email", "to": "usuario@email.com",
			"subject": "Novo filme disponível!", "body": "  Linha 1\nLinha 2\n",
			"created_at": msg.CreatedAt.Format(time.RFC3339),
		}
		if !maps.Equal(got, want) {
			t.Fatalf("contrato inesperado: %s", data)
		}
	}
	if pub.messages[0].ID == pub.messages[1].ID {
		t.Fatal("duas notificações receberam o mesmo UUID")
	}
}

func TestInvalidEmailDoesNotPublish(t *testing.T) {
	for _, tc := range []struct{ field, value string }{
		{"to", ""}, {"to", "sem-arroba"}, {"to", "a@example.com,b@example.com"},
		{"to", "Nome <a@example.com>"}, {"to", "a@example.com\r\n"},
		{"subject", "  "}, {"subject", "Assunto\r\nCc: outro@example.com"},
		{"body", ""}, {"body", " \n\t"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			req := models.EmailRequest{To: "a@example.com", Subject: "Olá", Body: "Texto"}
			switch tc.field {
			case "to":
				req.To = tc.value
			case "subject":
				req.Subject = tc.value
			case "body":
				req.Body = tc.value
			}
			pub := &fakePublisher{}
			_, err := services.NewEmailService(pub).Create(t.Context(), req)
			if !errors.Is(err, services.ErrInvalidEmail) || !strings.Contains(err.Error(), tc.field) || len(pub.messages) != 0 {
				t.Fatalf("campo %s inválido: erro %v, publicações %d", tc.field, err, len(pub.messages))
			}
		})
	}
}

func TestCreateFailure(t *testing.T) {
	pub := &fakePublisher{err: errors.New("broker indisponível")}
	service := services.NewEmailService(pub)
	req := models.EmailRequest{To: "a@example.com", Subject: "Olá", Body: "Texto"}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.Create(ctx, req); !errors.Is(err, context.Canceled) || len(pub.messages) != 0 {
		t.Fatalf("cancelamento: erro %v, publicações %d", err, len(pub.messages))
	}
	if _, err := service.Create(t.Context(), req); !errors.Is(err, pub.err) || len(pub.messages) != 1 {
		t.Fatalf("falha do publisher: erro %v, tentativas %d", err, len(pub.messages))
	}
}
