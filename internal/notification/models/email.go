package models

import (
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
)

const TypeEmail = "email"

type EmailRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// Message é o contrato JSON compartilhado pelo produtor e pelo consumidor.
type Message struct {
	ID        uuid.UUID `json:"id"`
	Type      string    `json:"type"`
	To        string    `json:"to"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

func (req EmailRequest) Validated() (EmailRequest, error) {
	to := strings.TrimSpace(req.To)
	addr, err := mail.ParseAddress(to)
	if err != nil || addr.Address != to || strings.ContainsAny(req.To, "\r\n") {
		return EmailRequest{}, errors.New("to deve conter um único endereço de e-mail")
	}
	subject := strings.TrimSpace(req.Subject)
	if subject == "" || strings.ContainsAny(req.Subject, "\r\n") {
		return EmailRequest{}, errors.New("subject deve conter texto em uma única linha")
	}
	if strings.TrimSpace(req.Body) == "" {
		return EmailRequest{}, errors.New("body é obrigatório")
	}

	return EmailRequest{To: to, Subject: subject, Body: req.Body}, nil
}
