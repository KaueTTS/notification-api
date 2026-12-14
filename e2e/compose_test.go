//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type stack struct {
	t                  *testing.T
	project, api, mail string
}

func (s stack) compose(args ...string) string {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	base := []string{"compose", "-p", s.project, "--env-file", ".env.example", "-f", "docker-compose.yaml"}
	cmd := exec.CommandContext(ctx, "docker", append(base, args...)...)
	cmd.Dir = ".."
	cmd.Env = append(cmd.Environ(), "APP_ENV_FILE=.env.example", "API_HOST_PORT=0", "AMQP_HOST_PORT=0", "RABBIT_UI_PORT=0", "SMTP_HOST_PORT=0", "MAILPIT_UI_PORT=0", "APP_PORT=8080", "RABBITMQ_USER=guest", "RABBITMQ_PASSWORD=guest")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		s.t.Fatalf("compose %v: %v\n%s\n%s", args, err, stderr.String(), out)
	}
	return strings.TrimSpace(string(out))
}

func eventually(t *testing.T, what string, check func() bool) {
	t.Helper()
	until := time.Now().Add(60 * time.Second)
	for time.Now().Before(until) {
		if check() {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("tempo esgotado: %s", what)
}

var client = http.Client{Timeout: 10 * time.Second}

func (s stack) post(data string, status int) string {
	s.t.Helper()
	resp, err := client.Post(s.api+"/v1/notifications/email", "application/json", strings.NewReader(data))
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct{ ID, Message string }
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		s.t.Fatal(err)
	}
	if resp.StatusCode != status || body.Message == "" {
		s.t.Fatalf("POST: esperado %d, recebido %d %+v", status, resp.StatusCode, body)
	}
	if status == 202 {
		if uuid.Validate(body.ID) != nil || body.Message != "notification accepted" {
			s.t.Fatalf("resposta inválida: %+v", body)
		}
	} else if body.ID != "" {
		s.t.Fatal("erro retornou ID")
	}
	return body.ID
}

func (s stack) inbox() []struct{ ID, Subject string } {
	s.t.Helper()
	var inbox struct {
		Messages []struct{ ID, Subject string }
	}
	s.get("/messages", &inbox)
	return inbox.Messages
}

func (s stack) get(path string, v any) {
	s.t.Helper()
	resp, err := client.Get(s.mail + "/api/v1" + path)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		s.t.Fatalf("Mailpit: %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		s.t.Fatal(err)
	}
}

func payload(subject string) string {
	return fmt.Sprintf(`{"to":"teste@example.com","subject":%q,"body":"Olá! Sua sessão está confirmada."}`, subject)
}

func (s stack) deliver(subject string) {
	s.t.Helper()
	id := s.post(payload(subject), 202)
	eventually(s.t, "entrega no Mailpit", func() bool {
		for _, item := range s.inbox() {
			if item.Subject != subject {
				continue
			}
			type address struct{ Address string }
			var msg struct {
				From address
				To   []address
				Text string
			}
			s.get("/message/"+item.ID, &msg)
			if msg.From.Address != "no-reply@notification.local" || len(msg.To) != 1 || msg.To[0].Address != "teste@example.com" || strings.TrimSpace(msg.Text) != "Olá! Sua sessão está confirmada." {
				s.t.Fatalf("conteúdo inesperado: %+v", msg)
			}
			return strings.Contains(s.compose("logs", "worker"), id)
		}
		return false
	})
	s.t.Log("Entrega confirmada", id)
}

func TestCompose(t *testing.T) {
	s := stack{t: t, project: "notification-e2e-" + uuid.NewString()}
	defer s.compose("down", "--volumes", "--remove-orphans")
	defer func() {
		if t.Failed() {
			t.Log(s.compose("logs", "--tail", "40"))
		}
	}()
	s.compose("up", "--build", "--wait", "--wait-timeout", "120")
	s.api = "http://" + s.compose("port", "api", "8080")
	s.mail = "http://" + s.compose("port", "mailpit", "8025")
	ready := func() bool {
		logs := s.compose("logs", "api")
		return strings.LastIndex(logs, "RabbitMQ conectado") > strings.LastIndex(logs, "RabbitMQ desconectado")
	}
	eventually(t, "conexão inicial", ready)
	s.post("{", 400)
	s.post(`{"to":"invalido","subject":"Teste","body":"Teste"}`, 422)
	s.deliver("Boas-vindas")
	if len(s.inbox()) != 1 {
		t.Fatal("quantidade inesperada de e-mails")
	}

	t.Log("SMTP indisponível")
	s.compose("stop", "mailpit")
	id := s.post(payload("SMTP offline"), 202)
	eventually(t, "NACK definitivo", func() bool {
		for _, line := range strings.Split(s.compose("logs", "worker"), "\n") {
			if strings.Contains(line, id) && strings.Contains(line, `"requeue":false`) {
				return true
			}
		}
		return false
	})
	s.compose("up", "-d", "--wait", "mailpit")
	// O Docker pode atribuir outra porta ao reiniciar o container.
	s.mail = "http://" + s.compose("port", "mailpit", "8025")
	s.deliver("SMTP recuperado")

	t.Log("RabbitMQ indisponível")
	s.compose("stop", "rabbitmq")
	eventually(t, "perda do canal", func() bool { return !ready() })
	s.post(payload("Broker offline"), 503)
	resp, err := client.Get(s.api + "/health")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || string(raw) != `{"status":"ok"}` {
		t.Fatal("health indisponível")
	}
	s.compose("up", "-d", "--wait", "rabbitmq", "worker")
	eventually(t, "reconexão da API", ready)
	s.deliver("RabbitMQ recuperado")
	for _, m := range s.inbox() {
		if strings.Contains(m.Subject, "offline") {
			t.Fatal("envio indevido após recuperação")
		}
	}

	t.Log("Encerramento por SIGTERM")
	s.compose("stop", "api", "worker")
	for _, name := range []string{"api", "worker"} {
		if state := s.compose("ps", "-a", "--format", "{{.State}} {{.ExitCode}}", name); state != "exited 0" {
			t.Fatalf("%s: %s", name, state)
		}
	}
}
