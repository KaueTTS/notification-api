package services

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/KaueTTS/notification-api/internal/notification/models"
	"github.com/google/uuid"
)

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

func (s *EmailService) Create(ctx context.Context, req models.EmailRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	to := strings.TrimSpace(req.To)
	addr, err := mail.ParseAddress(to)
	if err != nil || addr.Address != to || strings.ContainsAny(req.To, "\r\n") {
		return fmt.Errorf("%w: to deve conter um único endereço de e-mail", ErrInvalidEmail)
	}
	subject := strings.TrimSpace(req.Subject)
	if subject == "" || strings.ContainsAny(req.Subject, "\r\n") {
		return fmt.Errorf("%w: subject deve conter texto em uma única linha", ErrInvalidEmail)
	}
	if strings.TrimSpace(req.Body) == "" {
		return fmt.Errorf("%w: body é obrigatório", ErrInvalidEmail)
	}

	id, err := uuid.NewRandom()
	if err != nil {
		return fmt.Errorf("gerar UUID da notificação: %w", err)
	}
	msg := models.Message{
		ID:        id,
		Type:      models.TypeEmail,
		To:        to,
		Subject:   subject,
		Body:      req.Body,
		CreatedAt: time.Now().UTC().Truncate(time.Second),
	}
	if err := s.publisher.Publish(ctx, msg); err != nil {
		return fmt.Errorf("publicar notificação %s: %w", id, err)
	}
	return nil
}
