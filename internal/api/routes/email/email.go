package email

import (
	"context"
	"encoding/json"
	"errors"
	"mime"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/KaueTTS/notification-api/internal/notification/services"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Service interface {
	Create(context.Context, models.EmailRequest) (uuid.UUID, error)
}

func Init(v1 fiber.Router, service Service) {
	v1.Post("/notifications/email", func(c *fiber.Ctx) error {
		contentType, _, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
		if err != nil || contentType != fiber.MIMEApplicationJSON {
			return failure(c, fiber.StatusBadRequest, "expected application/json")
		}
		var req models.EmailRequest
		if err := json.Unmarshal(c.Body(), &req); err != nil {
			var typeErr *json.UnmarshalTypeError
			if errors.As(err, &typeErr) {
				return failure(c, fiber.StatusUnprocessableEntity, "invalid email fields")
			}
			return failure(c, fiber.StatusBadRequest, "invalid JSON")
		}
		id, err := service.Create(c.UserContext(), req)
		switch {
		case err == nil:
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"id": id, "message": "notification accepted"})
		case errors.Is(err, services.ErrInvalidEmail):
			return failure(c, fiber.StatusUnprocessableEntity, "invalid email fields")
		case errors.Is(err, services.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
			return failure(c, fiber.StatusServiceUnavailable, "notification service unavailable")
		default:
			return err
		}
	})
}

func failure(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"message": message})
}
