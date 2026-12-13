package services

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/google/uuid"
)

func readMailpit(t *testing.T, path string, out any) {
	t.Helper()
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:8025/api/v1/" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationMailpit(t *testing.T) {
	if os.Getenv("MAILPIT_INTEGRATION") != "1" {
		t.Skip("requer MAILPIT_INTEGRATION=1")
	}
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1025")
	t.Setenv("SMTP_FROM", "no-reply@notification.local")
	cfg, err := env.LoadWorker()
	if err != nil {
		t.Fatal(err)
	}
	sender, err := NewSMTPSender(cfg.SMTP)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	msg := models.Message{
		ID:      id,
		Type:    models.TypeEmail,
		To:      "teste@example.com",
		Subject: "🎬 Nova sessão disponível! [" + id.String()[:8] + "]",
		Body:    "Olá!\nSua sessão está confirmada para as 20h. 🍿",
	}
	if err := sender.Send(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var inbox struct {
			Messages []struct{ ID, Subject string }
		}
		readMailpit(t, "messages", &inbox)
		for _, item := range inbox.Messages {
			if item.Subject != msg.Subject {
				continue
			}
			type address struct{ Address string }
			var mail struct {
				From          address
				To            []address
				Text, Subject string
			}
			readMailpit(t, "message/"+item.ID, &mail)
			body := strings.TrimSuffix(strings.ReplaceAll(mail.Text, "\r\n", "\n"), "\n")
			if mail.From.Address != cfg.SMTP.From || len(mail.To) != 1 || mail.To[0].Address != msg.To || mail.Subject != msg.Subject || body != msg.Body {
				t.Fatalf("e-mail divergente: %+v", mail)
			}
			t.Logf("Mailpit: %s, assunto %s", item.ID, item.Subject)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("mensagem não encontrada no Mailpit")
}
