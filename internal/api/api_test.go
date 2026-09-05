package api

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/KaueTTS/notification-api/internal/configs/env"
	"github.com/gofiber/fiber/v2"
)

func TestHealthRoute(t *testing.T) {
	app := Init()
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status: recebido %d, esperado 200", response.StatusCode)
	}
	if contentType := response.Header.Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("Content-Type inesperado: %q", contentType)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"status":"ok"}` {
		t.Fatalf("resposta inesperada: %s", body)
	}
}

func TestListenCanceledContext(t *testing.T) {
	previous := env.Port
	t.Cleanup(func() { env.Port = previous })
	env.Port = "invalid"
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Listen(ctx, Init()); err != nil {
		t.Fatalf("cancelamento normal retornou erro: %v", err)
	}
}

func TestListenWaitsForActiveRequest(t *testing.T) {
	previous := env.Port
	t.Cleanup(func() { env.Port = previous })
	env.Port = "0"
	app := Init()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	address := make(chan string, 1)
	app.Hooks().OnListen(func(data fiber.ListenData) error {
		address <- net.JoinHostPort("127.0.0.1", data.Port)
		return nil
	})
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	app.Get("/test", func(c *fiber.Ctx) error {
		close(entered)
		<-release
		return c.SendStatus(http.StatusOK)
	})
	done := make(chan error, 1)
	go func() { done <- Listen(ctx, app) }()
	var addr string
	select {
	case addr = <-address:
	case <-time.After(3 * time.Second):
		t.Fatal("servidor não iniciou")
	}
	response := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 3 * time.Second}
		res, err := client.Get("http://" + addr + "/test")
		if err == nil {
			res.Body.Close()
			if res.StatusCode != http.StatusOK {
				err = fmt.Errorf("status inesperado: %d", res.StatusCode)
			}
		}
		response <- err
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("requisição não chegou")
	}
	cancel()
	select {
	case err := <-done:
		t.Fatalf("encerrou antes da requisição terminar: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	release <- struct{}{}
	select {
	case err := <-response:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("requisição não terminou")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("servidor não encerrou")
	}
}

func TestListenPortInUse(t *testing.T) {
	listener, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	previous := env.Port
	t.Cleanup(func() { env.Port = previous })
	env.Port = strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	if err := Listen(context.Background(), Init()); err == nil {
		t.Fatal("esperava erro para porta ocupada")
	}
}
