package interfaces

import (
	"context"

	"github.com/KaueTTS/notification-api/internal/notification/models"
)

type EmailSender interface {
	Send(context.Context, models.Message) error
}
