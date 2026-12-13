package models

import (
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
