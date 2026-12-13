package smtp

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
)

// Dial aplica o prazo do envio também à saudação e aos comandos SMTP.
func Dial(ctx context.Context, host, address string) (*smtp.Client, func(), error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return nil, nil, fmt.Errorf("prazo SMTP obrigatório")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, nil, err
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	cleanup := func() { stop(); conn.Close() }
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return client, cleanup, nil
}
