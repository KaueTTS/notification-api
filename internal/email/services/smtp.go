package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/KaueTTS/notification-api/internal/configs/smtp"
	"github.com/KaueTTS/notification-api/internal/email/interfaces"
	"github.com/KaueTTS/notification-api/internal/notification/models"
)

type SMTPSender struct {
	cfg  env.SMTP
	from *mail.Address
}

var _ interfaces.EmailSender = (*SMTPSender)(nil)

func NewSMTPSender(cfg env.SMTP) (*SMTPSender, error) {
	from, err := mail.ParseAddress(cfg.From)
	if err != nil || strings.ContainsAny(cfg.From, "\r\n") {
		return nil, errors.New("remetente SMTP inválido")
	}
	if cfg.Timeout <= 0 || cfg.Host == "" || cfg.Port == "" {
		return nil, errors.New("configuração SMTP inválida")
	}
	return &SMTPSender{cfg: cfg, from: from}, nil
}

func (s *SMTPSender) Address() string { return net.JoinHostPort(s.cfg.Host, s.cfg.Port) }

func (s *SMTPSender) Send(ctx context.Context, msg models.Message) (err error) {
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	logger := slog.With("notification_id", msg.ID.String())
	defer func() {
		if err == nil {
			logger.Info("e-mail aceito pelo servidor SMTP")
			return
		}
		var timeout net.Error
		if ctx.Err() != nil {
			err = fmt.Errorf("envio SMTP: %w", ctx.Err())
		} else if errors.As(err, &timeout) && timeout.Timeout() {
			err = fmt.Errorf("envio SMTP: %w", context.DeadlineExceeded)
		}
		logger.Error("falha no envio SMTP", "erro", err)
	}()
	to, err := mail.ParseAddress(msg.To)
	if err != nil || to.Address != msg.To || strings.ContainsAny(msg.To, "\r\n") {
		return errors.New("destinatário inválido")
	}
	data, err := s.encode(msg, to)
	if err != nil {
		return err
	}
	client, cleanup, err := smtp.Dial(ctx, s.cfg.Host, s.Address())
	if err != nil {
		return fmt.Errorf("conectar ao SMTP: %w", err)
	}
	defer cleanup()
	if err := client.Mail(s.from.Address); err != nil {
		return fmt.Errorf("remetente SMTP: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("destinatário SMTP: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("iniciar DATA: %w", err)
	}
	if _, err := writer.Write(data); err != nil {
		return fmt.Errorf("escrever mensagem: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("confirmar entrega SMTP: %w", err)
	}
	// Após o 250 final, uma falha no QUIT não deve provocar envio duplicado.
	if err := client.Quit(); err != nil {
		logger.Warn("falha ao encerrar sessão SMTP", "erro", err)
	}
	return nil
}

func (s *SMTPSender) encode(msg models.Message, to *mail.Address) ([]byte, error) {
	if strings.TrimSpace(msg.Subject) == "" || strings.ContainsAny(msg.Subject, "\r\n") || !utf8.ValidString(msg.Subject) {
		return nil, errors.New("assunto inválido")
	}
	if strings.TrimSpace(msg.Body) == "" || !utf8.ValidString(msg.Body) {
		return nil, errors.New("corpo inválido")
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n", s.from.String(), to.String(), mime.QEncoding.Encode("UTF-8", msg.Subject), time.Now().UTC().Format(time.RFC1123Z))
	buf.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	body := quotedprintable.NewWriter(&buf)
	if _, err := body.Write([]byte(msg.Body)); err != nil {
		return nil, err
	}
	if err := body.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
