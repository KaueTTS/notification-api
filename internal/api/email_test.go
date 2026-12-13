package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/KaueTTS/notification-api/internal/api"
	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	"github.com/google/uuid"
)

type recorder struct {
	messages []models.Message
	err      error
}

func (r *recorder) Publish(_ context.Context, msg models.Message) error {
	r.messages = append(r.messages, msg)
	return r.err
}

func TestEmailEndpoint(t *testing.T) {
	const valid = `{"to":"usuario@email.com","subject":"Bem-vindo!","body":"Seu cadastro foi realizado com sucesso."}`
	for _, tc := range []struct {
		name, body string
		publishErr error
		status     int
		message    string
	}{
		{"accepted", valid, nil, 202, "notification accepted"},
		{"empty", "", nil, 400, "invalid JSON"},
		{"malformed", `{"to":`, nil, 400, "invalid JSON"},
		{"trailing", valid + "{}", nil, 400, "invalid JSON"},
		{"wrong type", `{"to":42}`, nil, 422, "invalid email fields"},
		{"missing", `{}`, nil, 422, "invalid email fields"},
		{"address", strings.ReplaceAll(valid, "usuario@email.com", "invalid"), nil, 422, "invalid email fields"},
		{"subject", strings.ReplaceAll(valid, "Bem-vindo!", "  "), nil, 422, "invalid email fields"},
		{"body", strings.ReplaceAll(valid, "Seu cadastro foi realizado com sucesso.", ""), nil, 422, "invalid email fields"},
		{"unavailable", valid, services.ErrUnavailable, 503, "notification service unavailable"},
		{"timeout", valid, context.DeadlineExceeded, 503, "notification service unavailable"},
		{"unexpected", valid, errors.New("detalhe interno"), 500, "internal server error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pub := &recorder{err: tc.publishErr}
			app := api.Init("test", services.NewEmailService(pub))
			req := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json; charset=utf-8")
			res, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status || res.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("status %d, headers %v", res.StatusCode, res.Header)
			}
			var got map[string]string
			if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if got["message"] != tc.message {
				t.Fatalf("resposta inesperada: %v", got)
			}
			if tc.status == 202 {
				if len(pub.messages) != 1 || pub.messages[0].ID == uuid.Nil || got["id"] != pub.messages[0].ID.String() || len(got) != 2 {
					t.Fatalf("ID divergente: %v", got)
				}
			} else if len(got) != 1 {
				t.Fatalf("dados inesperados no erro: %v", got)
			}
			if tc.status/100 == 4 && len(pub.messages) != 0 {
				t.Fatal("publicação de entrada inválida")
			}
		})
	}
}

type panickingService struct{}

func (panickingService) Create(context.Context, models.EmailRequest) (uuid.UUID, error) {
	panic("detalhe privado")
}

func TestEmailPanicIsSanitized(t *testing.T) {
	app := api.Init("test", panickingService{})
	req := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 500 || len(body) != 1 || body["message"] != "internal server error" {
		t.Fatalf("resposta inesperada: %d %v", res.StatusCode, body)
	}
}
