package env

import (
	"os"
	"strings"
	"testing"
	"time"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"APP_NAME", "APP_ENV", "APP_PORT", "RABBITMQ_HOST", "RABBITMQ_PORT", "RABBITMQ_USER", "RABBITMQ_PASSWORD", "RABBITMQ_QUEUE", "RABBITMQ_PUBLISH_TIMEOUT", "RABBITMQ_PREFETCH", "SMTP_HOST", "SMTP_PORT", "SMTP_TIMEOUT", "SMTP_FROM"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDefaults(t *testing.T) {
	clearEnv(t)
	api, err := LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	worker, err := LoadWorker()
	if err != nil {
		t.Fatal(err)
	}
	common := Common{"notification_api", "development", RabbitMQ{"localhost", "5672", "guest", "guest", "notification.email"}}
	if api != (API{common, "8080", 5 * time.Second}) || worker != (Worker{common, SMTP{"localhost", "1025", "no-reply@notification.local", 10 * time.Second}, 1}) {
		t.Fatal("configurações padrão inesperadas")
	}
}

func TestPublishTimeout(t *testing.T) {
	clearEnv(t)
	t.Setenv("RABBITMQ_PUBLISH_TIMEOUT", "250ms")
	if api, err := LoadAPI(); err != nil || api.PublishTimeout != 250*time.Millisecond {
		t.Fatalf("timeout inesperado: %v, %v", api.PublishTimeout, err)
	}
	for _, v := range []string{"", "5", "0s", "-1s"} {
		t.Setenv("RABBITMQ_PUBLISH_TIMEOUT", v)
		if _, err := LoadAPI(); err == nil {
			t.Errorf("timeout inválido aceito: %q", v)
		}
		if _, err := LoadWorker(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOverrides(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_PORT", "1")
	t.Setenv("SMTP_PORT", "65535")
	t.Setenv("SMTP_HOST", "mailpit")
	t.Setenv("SMTP_TIMEOUT", "2s")
	t.Setenv("RABBITMQ_PREFETCH", "5")
	t.Setenv("RABBITMQ_HOST", "rabbitmq")
	t.Setenv("RABBITMQ_PASSWORD", " pass ")
	api, err := LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	worker, err := LoadWorker()
	if err != nil {
		t.Fatal(err)
	}
	if api.Port != "1" || worker.SMTP.Port != "65535" || worker.Prefetch != 5 || worker.SMTP.Host != "mailpit" || worker.SMTP.Timeout != 2*time.Second || api.Common != worker.Common || api.RabbitMQ.Host != "rabbitmq" || api.RabbitMQ.Password != " pass " {
		t.Fatal("variáveis de ambiente não foram preservadas")
	}
}

func TestInvalidEnvironment(t *testing.T) {
	clearEnv(t)
	for _, key := range []string{"APP_NAME", "APP_ENV", "RABBITMQ_HOST", "RABBITMQ_USER", "RABBITMQ_PASSWORD", "RABBITMQ_QUEUE", "RABBITMQ_PUBLISH_TIMEOUT", "RABBITMQ_PREFETCH", "SMTP_HOST", "SMTP_TIMEOUT", "SMTP_FROM", "APP_PORT", "SMTP_PORT", "RABBITMQ_PORT"} {
		values := []string{"", "  "}
		if key == "RABBITMQ_PREFETCH" || strings.HasSuffix(key, "_PORT") {
			values = append(values, "0", "-1", "65536", "abc", "1.5")
		}
		if key == "RABBITMQ_HOST" {
			values = append(values, "http://localhost", "localhost:5672")
		}
		if key == "RABBITMQ_QUEUE" {
			values = append(values, "amq.reserved", strings.Repeat("x", 256))
		}
		if key == "SMTP_TIMEOUT" {
			values = append(values, "0s", "-1s", "10", "invalid")
		}
		if key == "SMTP_FROM" {
			values = append(values, "invalid")
		}
		for _, v := range values {
			t.Run(key+"/"+v, func(t *testing.T) {
				t.Setenv(key, v)
				_, apiErr := LoadAPI()
				_, workerErr := LoadWorker()
				check := func(service string, err error, required bool) {
					t.Helper()
					if required && (err == nil || !strings.Contains(err.Error(), key)) {
						t.Errorf("%s: esperado erro para %s, recebido %v", service, key, err)
					}
					if !required && err != nil {
						t.Errorf("%s: %v", service, err)
					}
				}
				check("api", apiErr, key != "RABBITMQ_PREFETCH" && !strings.HasPrefix(key, "SMTP_"))
				check("worker", workerErr, key != "APP_PORT" && key != "RABBITMQ_PUBLISH_TIMEOUT")
			})
		}
	}
}
