package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/google/uuid"
)

var ErrUnavailable = errors.New("publicação indisponível")
var ErrInvalidEmail = errors.New("requisição de e-mail inválida")

type Publisher interface {
	Publish(context.Context, models.Message) error
}

type EmailService struct {
	publisher Publisher
}

func NewEmailService(publisher Publisher) *EmailService {
	return &EmailService{publisher: publisher}
}

func (s *EmailService) Create(ctx context.Context, req models.EmailRequest) (uuid.UUID, error) {
	if err := ctx.Err(); err != nil {
		return uuid.Nil, err
	}
	req, err := req.Validated()
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %w", ErrInvalidEmail, err)
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return uuid.Nil, fmt.Errorf("gerar UUID da notificação: %w", err)
	}
	msg := models.Message{
		ID:        id,
		Type:      models.TypeEmail,
		To:        req.To,
		Subject:   req.Subject,
		Body:      req.Body,
		CreatedAt: time.Now().UTC().Truncate(time.Second),
	}
	if err := s.publisher.Publish(ctx, msg); err != nil {
		return uuid.Nil, fmt.Errorf("publicar notificação %s: %w", id, err)
	}
	return id, nil
}
