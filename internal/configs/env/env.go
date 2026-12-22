package env

import (
	"fmt"
	"net"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"
)

type RabbitMQ struct {
	Host, Port, User, Password, Queue string
}

type SMTP struct {
	Host, Port, From string
	Timeout          time.Duration
}

type Common struct {
	AppName, AppEnv string
	RabbitMQ        RabbitMQ
}

type API struct {
	Common
	Port           string
	PublishTimeout time.Duration
}

type Worker struct {
	Common
	SMTP     SMTP
	Prefetch int
}

func LoadAPI() (API, error) {
	common, err := loadCommon()
	if err != nil {
		return API{}, err
	}
	port := value("APP_PORT", "8080")
	if err := validatePort("APP_PORT", port); err != nil {
		return API{}, err
	}
	timeout, err := time.ParseDuration(value("RABBITMQ_PUBLISH_TIMEOUT", "5s"))
	if err != nil || timeout <= 0 {
		return API{}, fmt.Errorf("RABBITMQ_PUBLISH_TIMEOUT deve ser uma duração positiva, por exemplo 5s")
	}
	return API{Common: common, Port: port, PublishTimeout: timeout}, nil
}

func LoadWorker() (Worker, error) {
	common, err := loadCommon()
	if err != nil {
		return Worker{}, err
	}
	timeout, err := time.ParseDuration(value("SMTP_TIMEOUT", "10s"))
	if err != nil || timeout <= 0 {
		return Worker{}, fmt.Errorf("SMTP_TIMEOUT deve ser uma duração positiva, por exemplo 10s")
	}
	smtp := SMTP{
		Timeout: timeout,
		Host:    value("SMTP_HOST", "localhost"),
		Port:    value("SMTP_PORT", "1025"),
		From:    value("SMTP_FROM", "no-reply@notification.local"),
	}
	if err := required("SMTP_HOST", smtp.Host); err != nil {
		return Worker{}, err
	}
	if err := validatePort("SMTP_PORT", smtp.Port); err != nil {
		return Worker{}, err
	}
	if _, err := mail.ParseAddress(smtp.From); err != nil || strings.ContainsAny(smtp.From, "\r\n") {
		return Worker{}, fmt.Errorf("SMTP_FROM deve ser um endereço de e-mail válido")
	}
	prefetch, err := strconv.ParseUint(value("RABBITMQ_PREFETCH", "1"), 10, 16)
	if err != nil || prefetch == 0 {
		return Worker{}, fmt.Errorf("RABBITMQ_PREFETCH deve estar entre 1 e 65535")
	}
	return Worker{Common: common, SMTP: smtp, Prefetch: int(prefetch)}, nil
}

func loadCommon() (Common, error) {
	cfg := Common{
		AppName: value("APP_NAME", "notification_api"),
		AppEnv:  value("APP_ENV", "development"),
		RabbitMQ: RabbitMQ{
			Host:     value("RABBITMQ_HOST", "localhost"),
			Port:     value("RABBITMQ_PORT", "5672"),
			User:     value("RABBITMQ_USER", "guest"),
			Password: value("RABBITMQ_PASSWORD", "guest"),
			Queue:    value("RABBITMQ_QUEUE", "notification.email"),
		},
	}
	if err := required("APP_NAME", cfg.AppName); err != nil {
		return Common{}, err
	}
	if err := required("APP_ENV", cfg.AppEnv); err != nil {
		return Common{}, err
	}
	return cfg, cfg.RabbitMQ.Validate()
}

func (cfg RabbitMQ) Validate() error {
	for _, field := range []struct{ name, value string }{
		{"RABBITMQ_HOST", cfg.Host},
		{"RABBITMQ_USER", cfg.User},
		{"RABBITMQ_PASSWORD", cfg.Password},
		{"RABBITMQ_QUEUE", cfg.Queue},
	} {
		if err := required(field.name, field.value); err != nil {
			return err
		}
	}
	if strings.ContainsAny(cfg.Host, " /?#@\t\r\n") || strings.Contains(cfg.Host, ":") && net.ParseIP(cfg.Host) == nil {
		return fmt.Errorf("RABBITMQ_HOST deve conter apenas o host ou IP")
	}
	if len(cfg.Queue) > 255 || strings.HasPrefix(cfg.Queue, "amq.") {
		return fmt.Errorf("RABBITMQ_QUEUE excede 255 bytes ou usa o prefixo reservado amq.")
	}
	return validatePort("RABBITMQ_PORT", cfg.Port)
}
func value(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return fallback
}

func required(name, v string) error {
	if strings.TrimSpace(v) == "" {
		return fmt.Errorf("%s é obrigatório", name)
	}
	return nil
}

func validatePort(name, v string) error {
	port, err := strconv.ParseUint(v, 10, 16)
	if err != nil || port == 0 {
		return fmt.Errorf("%s deve ser uma porta entre 1 e 65535", name)
	}
	return nil
}
