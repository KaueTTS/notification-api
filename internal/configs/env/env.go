package env

import "os"

var (
	Port    string
	AppEnv  string
	AppName string

	RabbitMQHost     string
	RabbitMQPort     string
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQQueue    string

	SMTPHost string
	SMTPPort string
	SMTPFrom string
)

// Init inicializa as variáveis de ambiente.
func Init() error {
	Port = os.Getenv("APP_PORT")
	if Port == "" {
		Port = "8080"
	}

	AppEnv = os.Getenv("APP_ENV")
	if AppEnv == "" {
		AppEnv = "development"
	}

	AppName = os.Getenv("APP_NAME")
	if AppName == "" {
		AppName = "notification_api"
	}

	RabbitMQHost = os.Getenv("RABBITMQ_HOST")
	if RabbitMQHost == "" {
		RabbitMQHost = "localhost"
	}

	RabbitMQPort = os.Getenv("RABBITMQ_PORT")
	if RabbitMQPort == "" {
		RabbitMQPort = "5672"
	}

	RabbitMQUser = os.Getenv("RABBITMQ_USER")
	if RabbitMQUser == "" {
		RabbitMQUser = "guest"
	}

	RabbitMQPassword = os.Getenv("RABBITMQ_PASSWORD")
	if RabbitMQPassword == "" {
		RabbitMQPassword = "guest"
	}

	RabbitMQQueue = os.Getenv("RABBITMQ_QUEUE")
	if RabbitMQQueue == "" {
		RabbitMQQueue = "notification.email"
	}

	SMTPHost = os.Getenv("SMTP_HOST")
	if SMTPHost == "" {
		SMTPHost = "localhost"
	}

	SMTPPort = os.Getenv("SMTP_PORT")
	if SMTPPort == "" {
		SMTPPort = "1025"
	}

	SMTPFrom = os.Getenv("SMTP_FROM")
	if SMTPFrom == "" {
		SMTPFrom = "no-reply@notification.local"
	}

	return nil
}
