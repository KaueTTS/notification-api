package health

import "github.com/gofiber/fiber/v2"

type Health struct {
	Status string `json:"status"`
}

// healthRoute 	godoc
// @Summary 	Verifica se a API está online
// @Description Retorna o status da API sem verificar dependências externas.
// @Tags 		health
// @Produce 	json
// @Success 	200 {object} Health
// @Router 		/health [get]
func healthRoute(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(Health{Status: "ok"})
}

// Init registra a rota de health.
func Init(app *fiber.App) {
	app.Get("/health", healthRoute)
}
