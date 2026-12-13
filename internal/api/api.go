package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/KaueTTS/notification-api/internal/api/routes/email"
	"github.com/KaueTTS/notification-api/internal/api/routes/health"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

// Init cria a aplicação HTTP e configura seus middlewares e rotas.
func Init(appName string, service email.Service) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:               appName,
		DisableStartupMessage: true,
		ErrorHandler:          handleError,
	})
	app.Use(recover.New())

	injectRoutes(app, service)

	return app
}

func handleError(c *fiber.Ctx, err error) error {
	var httpErr *fiber.Error
	if errors.As(err, &httpErr) && httpErr.Code < 500 {
		return c.Status(httpErr.Code).JSON(fiber.Map{"message": httpErr.Message})
	}
	slog.Error("erro interno na API", "erro", err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "internal server error"})
}

// Listen executa o servidor até ocorrer um erro ou o contexto ser cancelado.
func Listen(ctx context.Context, app *fiber.App, port string) error {
	if ctx.Err() != nil {
		return nil
	}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- app.Listen(fmt.Sprintf(":%s", port)) }()

	select {
	case err := <-serverErrors:
		return err
	case <-ctx.Done():
	}

	// O contexto da aplicação já foi cancelado; o encerramento tem seu próprio prazo.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.ShutdownWithContext(shutdownCtx); err != nil {
		return fmt.Errorf("erro ao finalizar api: %w", err)
	}
	// Limita também a espera pelo retorno de Listen.
	select {
	case err := <-serverErrors:
		if err != nil {
			return fmt.Errorf("erro ao finalizar servidor: %w", err)
		}
	case <-shutdownCtx.Done():
		return fmt.Errorf("erro ao aguardar servidor: %w", shutdownCtx.Err())
	}
	return nil
}

// injectRoutes registra as rotas da aplicação.
func injectRoutes(app *fiber.App, service email.Service) {
	health.Init(app)
	email.Init(app.Group("/v1"), service)
}
