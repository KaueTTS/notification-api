package api

import (
	"context"
	"fmt"
	"time"

	"github.com/KaueTTS/notification-api/internal/api/routes/health"
	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

// Init cria a aplicação HTTP e configura seus middlewares e rotas.
func Init() *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:               env.AppName,
		DisableStartupMessage: true,
	})
	app.Use(recover.New())

	injectRoutes(app)

	return app
}

// Listen executa o servidor até ocorrer um erro ou o contexto ser cancelado.
func Listen(ctx context.Context, app *fiber.App) error {
	if ctx.Err() != nil {
		return nil
	}
	serverErrors := make(chan error, 1)
	go func() { serverErrors <- app.Listen(fmt.Sprintf(":%s", env.Port)) }()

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
func injectRoutes(app *fiber.App) {
	health.Init(app)
}
