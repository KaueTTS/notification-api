package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/notification/models"
)

func senderForTest(t *testing.T, port string, timeout time.Duration) *SMTPSender {
	t.Helper()
	s, err := NewSMTPSender(env.SMTP{Host: "127.0.0.1", Port: port, From: "no-reply@notification.local", Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUTF8(t *testing.T) {
	s := senderForTest(t, "1025", time.Second)
	msg := models.Message{To: "teste@example.com", Subject: "Notificação 🎬", Body: "Olá!\n.Sessão às 20h."}
	to, err := mail.ParseAddress(msg.To)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.encode(msg, to)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != msg.Subject {
		t.Fatalf("assunto: %q, %v", subject, err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	if err != nil || strings.ReplaceAll(string(body), "\r\n", "\n") != msg.Body {
		t.Fatalf("corpo: %q, %v", body, err)
	}
}

func TestInvalidEmail(t *testing.T) {
	s := senderForTest(t, "1025", time.Second)
	for _, tc := range []struct{ to, subject, body, want string }{
		{"invalido", "Olá", "Conteúdo", "destinatário"},
		{"a@example.com\r\nBcc: b@example.com", "Olá", "Texto", "destinatário"},
		{"a@example.com", "Olá\r\nBcc: b@example.com", "Texto", "assunto"},
		{"a@example.com", "Olá", "  ", "corpo"},
	} {
		err := s.Send(t.Context(), models.Message{To: tc.to, Subject: tc.subject, Body: tc.body})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("esperado erro de %s, recebido %v", tc.want, err)
		}
	}
}

func TestSMTPFailures(t *testing.T) {
	msg := models.Message{To: "teste@example.com", Subject: "Olá", Body: "Mensagem"}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s := senderForTest(t, port, time.Second)
	if err := s.Send(ctx, msg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento: %v", err)
	}
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		io.WriteString(conn, "554 SMTP indisponível\r\n")
	}()
	var rejection *textproto.Error
	if err := s.Send(t.Context(), msg); !errors.As(err, &rejection) || rejection.Code != 554 {
		t.Fatalf("rejeição: %v", err)
	}
	slow := senderForTest(t, port, 150*time.Millisecond)
	if err := slow.Send(t.Context(), msg); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
