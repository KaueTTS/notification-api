# Notification API MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the documented Go API and email worker so an HTTP request is queued in RabbitMQ and delivered asynchronously to Mailpit.

**Architecture:** Two independent executables share a notification model and are wired manually through focused internal packages. The API validates HTTP input and publishes persistent JSON through a narrow publisher interface; the worker consumes with manual acknowledgements and sends plain-text SMTP email through a narrow sender interface.

**Tech Stack:** Go 1.26, Fiber v2, `rabbitmq/amqp091-go`, `google/uuid`, `log/slog`, `net/smtp`, Docker Compose, RabbitMQ, Mailpit.

**Spec:** `docs/superpowers/specs/2026-08-30-notification-api-mvp-design.md`

## Global Constraints

- Module path is exactly `github.com/KaueTTS/notification-api`.
- Go language version is 1.26.
- The only HTTP endpoint is `POST /v1/notifications/email`.
- A valid request returns `202` with `{"message":"notification accepted"}`.
- Invalid JSON or fields return `400` with `{"error":"invalid request"}`.
- RabbitMQ publication failure returns `503` with `{"error":"notification unavailable"}`.
- The queue name defaults to `notification.email`, is durable, and receives persistent JSON messages through the default exchange.
- The worker ACKs only after SMTP succeeds, rejects malformed or wrong-type messages without requeue, and NACKs SMTP failures with requeue.
- Docker Compose runs RabbitMQ and Mailpit only; API and worker run on the host.
- No retry limits, dead-letter queue, persistence database, authentication, HTML email, metrics, tracing, automatic AMQP reconnection, or application containers.
- Existing staged changes in `README.md` and `DOCKER.md` belong to the user. Every implementation commit must use `git commit --only` with explicit pathspecs so those changes are never included accidentally.
- Follow strict red-green-refactor: add one behavior test, run it and observe the expected failure, add the minimum production code, then rerun the focused and full tests.

---

## File Map

- `go.mod`, `go.sum`: module metadata and the three external Go dependencies.
- `.env.example`: documented local defaults.
- `compose.yaml`: RabbitMQ management and Mailpit development services.
- `internal/configs/rabbitmq/config.go`: RabbitMQ values and URI construction.
- `internal/configs/smtp/config.go`: SMTP values and host/port address construction.
- `internal/configs/env/env.go`: environment defaults, parsing, and validation.
- `internal/notification/models/notification.go`: shared queue payload.
- `internal/notification/interfaces/publisher.go`: publishing port consumed by the notification service.
- `internal/notification/services/create_email_notification.go`: message creation use case.
- `internal/api/dto/create_email_notification.go`: inbound HTTP shape.
- `internal/api/validators/email_notification.go`: trimming and validation.
- `internal/api/responses/responses.go`: stable success and error response shapes.
- `internal/api/controllers/email_notification.go`: request decoding and HTTP status mapping.
- `internal/api/routes/routes.go`: Fiber route registration.
- `internal/messaging/publisher/rabbitmq_publisher.go`: queue declaration and synchronized publish.
- `internal/email/interfaces/sender.go`: email sender port consumed by the worker.
- `internal/email/services/smtp_sender.go`: plain-text SMTP implementation.
- `internal/messaging/consumer/rabbitmq_consumer.go`: queue declaration, QoS, consumption, and ACK/NACK policy.
- `internal/container/api.go`: API dependency graph and AMQP ownership.
- `internal/container/email_worker.go`: worker dependency graph and AMQP ownership.
- `internal/container/resources.go`: shared idempotent channel/connection cleanup.
- `cmd/api/main.go`: API process lifecycle.
- `cmd/email-worker/main.go`: worker process lifecycle.
- `internal/shared/constants.go`: `email` notification type.

### Task 1: Module, validated configuration, and local infrastructure

**Files:**
- Create: `go.mod`
- Create: `go.sum`
- Create: `.env.example`
- Create: `compose.yaml`
- Create: `internal/configs/rabbitmq/config.go`
- Create: `internal/configs/smtp/config.go`
- Create: `internal/configs/env/env.go`
- Test: `internal/configs/env/env_test.go`

**Interfaces:**
- Produces: `rabbitmq.Config{Host string, Port int, User string, Password string, Queue string}` with `URI() string`.
- Produces: `smtp.Config{Host string, Port int, From string}` with `Address() string`.
- Produces: `env.API{Port int, RabbitMQ rabbitmq.Config}` from `env.LoadAPI() (env.API, error)`.
- Produces: `env.Worker{RabbitMQ rabbitmq.Config, SMTP smtp.Config}` from `env.LoadWorker() (env.Worker, error)`.

- [ ] **Step 1: Initialize the module and fetch dependencies**

Run:

```powershell
go mod init github.com/KaueTTS/notification-api
go mod edit -go=1.26
go get github.com/gofiber/fiber/v2 github.com/google/uuid github.com/rabbitmq/amqp091-go
```

Expected: `go.mod` names the exact module, uses Go 1.26, and `go.sum` records downloaded modules.

- [ ] **Step 2: Write failing configuration tests**

Create `internal/configs/env/env_test.go` with literal expectations. The default test must truly unset variables, while invalid-value tests must set them to invalid values.

```go
package env

import (
    "os"
    "testing"
)

var allKeys = []string{
    "APP_PORT", "RABBITMQ_HOST", "RABBITMQ_PORT",
    "RABBITMQ_USER", "RABBITMQ_PASSWORD", "RABBITMQ_QUEUE",
    "SMTP_HOST", "SMTP_PORT", "SMTP_FROM",
}

func unset(t *testing.T, key string) {
    t.Helper()
    value, present := os.LookupEnv(key)
    if err := os.Unsetenv(key); err != nil { t.Fatal(err) }
    t.Cleanup(func() {
        if present { _ = os.Setenv(key, value); return }
        _ = os.Unsetenv(key)
    })
}

func TestLoadAPIReturnsDocumentedDefaults(t *testing.T) {
    for _, key := range allKeys { unset(t, key) }
    cfg, err := LoadAPI()
    if err != nil { t.Fatal(err) }
    if cfg.Port != 8080 { t.Fatalf("Port = %d, want 8080", cfg.Port) }
    if cfg.RabbitMQ.Host != "localhost" || cfg.RabbitMQ.Port != 5672 {
        t.Fatalf("RabbitMQ = %#v", cfg.RabbitMQ)
    }
    if cfg.RabbitMQ.User != "guest" || cfg.RabbitMQ.Password != "guest" || cfg.RabbitMQ.Queue != "notification.email" {
        t.Fatalf("RabbitMQ = %#v", cfg.RabbitMQ)
    }
}

func TestLoadWorkerReturnsDocumentedDefaults(t *testing.T) {
    for _, key := range allKeys { unset(t, key) }
    cfg, err := LoadWorker()
    if err != nil { t.Fatal(err) }
    if cfg.SMTP.Host != "localhost" || cfg.SMTP.Port != 1025 || cfg.SMTP.From != "no-reply@notification.local" {
        t.Fatalf("SMTP = %#v", cfg.SMTP)
    }
}

func TestLoadAPIUsesEnvironmentOverrides(t *testing.T) {
    t.Setenv("APP_PORT", "9090")
    t.Setenv("RABBITMQ_HOST", "broker")
    t.Setenv("RABBITMQ_PORT", "5673")
    t.Setenv("RABBITMQ_USER", "app")
    t.Setenv("RABBITMQ_PASSWORD", "secret")
    t.Setenv("RABBITMQ_QUEUE", "custom.email")
    cfg, err := LoadAPI()
    if err != nil { t.Fatal(err) }
    if cfg.Port != 9090 || cfg.RabbitMQ.Host != "broker" || cfg.RabbitMQ.Port != 5673 || cfg.RabbitMQ.User != "app" || cfg.RabbitMQ.Password != "secret" || cfg.RabbitMQ.Queue != "custom.email" {
        t.Fatalf("config = %#v", cfg)
    }
}

func TestLoadWorkerUsesSMTPEnvironmentOverrides(t *testing.T) {
    t.Setenv("SMTP_HOST", "smtp")
    t.Setenv("SMTP_PORT", "2525")
    t.Setenv("SMTP_FROM", "sender@example.com")
    cfg, err := LoadWorker()
    if err != nil { t.Fatal(err) }
    if cfg.SMTP.Host != "smtp" || cfg.SMTP.Port != 2525 || cfg.SMTP.From != "sender@example.com" { t.Fatalf("config = %#v", cfg) }
}

func TestLoadAPIRejectsInvalidPort(t *testing.T) {
    t.Setenv("APP_PORT", "0")
    if _, err := LoadAPI(); err == nil { t.Fatal("LoadAPI returned nil error") }
}

func TestLoadWorkerRejectsInvalidSMTPPort(t *testing.T) {
    t.Setenv("SMTP_PORT", "65536")
    if _, err := LoadWorker(); err == nil { t.Fatal("LoadWorker returned nil error") }
}

func TestLoadWorkerRejectsDisplayNameFromAddress(t *testing.T) {
    t.Setenv("SMTP_FROM", "Notifications <no-reply@notification.local>")
    if _, err := LoadWorker(); err == nil { t.Fatal("LoadWorker returned nil error") }
}

func TestLoadAPIRejectsExplicitlyEmptyHost(t *testing.T) {
    t.Setenv("RABBITMQ_HOST", "")
    if _, err := LoadAPI(); err == nil { t.Fatal("LoadAPI returned nil error") }
}
```

- [ ] **Step 3: Run the test and verify RED**

Run: `go test ./internal/configs/env -v`

Expected: compilation fails because `LoadAPI` and `LoadWorker` do not exist.

- [ ] **Step 4: Implement the minimum configuration types and loader**

Use these exact public shapes:

```go
// internal/configs/rabbitmq/config.go
package rabbitmq

import ("net"; "net/url"; "strconv")

type Config struct { Host string; Port int; User string; Password string; Queue string }

func (c Config) URI() string {
    return (&url.URL{
        Scheme: "amqp",
        User: url.UserPassword(c.User, c.Password),
        Host: net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
        Path: "/",
    }).String()
}

// internal/configs/smtp/config.go
package smtp

import ("net"; "strconv")

type Config struct { Host string; Port int; From string }
func (c Config) Address() string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }
```

Implement `env.go` with `os.LookupEnv` so absent variables receive defaults and explicitly empty variables fail validation. Parse ports with `strconv.Atoi`; reject values outside `1..65535`. Validate `SMTP_FROM` with `mail.ParseAddress` and require `parsed.Name == ""` and `parsed.Address == strings.TrimSpace(raw)`.

```go
type API struct { Port int; RabbitMQ rabbitmq.Config }
type Worker struct { RabbitMQ rabbitmq.Config; SMTP smtp.Config }

func LoadAPI() (API, error) {
    port, err := portValue("APP_PORT", 8080)
    if err != nil { return API{}, err }
    broker, err := loadRabbitMQ()
    if err != nil { return API{}, err }
    return API{Port: port, RabbitMQ: broker}, nil
}

func LoadWorker() (Worker, error) {
    broker, err := loadRabbitMQ()
    if err != nil { return Worker{}, err }
    mailConfig, err := loadSMTP()
    if err != nil { return Worker{}, err }
    return Worker{RabbitMQ: broker, SMTP: mailConfig}, nil
}
```

- [ ] **Step 5: Verify GREEN and the complete package set**

Run:

```powershell
gofmt -w internal/configs
go test ./internal/configs/... -v
go test ./... -v
```

Expected: all configuration tests pass and the full suite exits zero.

- [ ] **Step 6: Verify missing Compose configuration is RED, then add runtime files**

Run `docker compose config` before creating `compose.yaml`.

Expected: failure stating that no Compose configuration file exists.

Create `.env.example` with the nine exact values from the spec. Create `compose.yaml` with `rabbitmq:management-alpine` on `5672:5672` and `15672:15672`, `axllent/mailpit:latest` on `1025:1025` and `8025:8025`, RabbitMQ guest credentials, and health checks using `rabbitmq-diagnostics -q ping` and `/mailpit readyz` respectively.

```dotenv
APP_PORT=8080
RABBITMQ_HOST=localhost
RABBITMQ_PORT=5672
RABBITMQ_USER=guest
RABBITMQ_PASSWORD=guest
RABBITMQ_QUEUE=notification.email
SMTP_HOST=localhost
SMTP_PORT=1025
SMTP_FROM=no-reply@notification.local
```

```yaml
services:
  rabbitmq:
    image: rabbitmq:management-alpine
    environment:
      RABBITMQ_DEFAULT_USER: guest
      RABBITMQ_DEFAULT_PASS: guest
    ports:
      - "5672:5672"
      - "15672:15672"
    healthcheck:
      test: ["CMD", "rabbitmq-diagnostics", "-q", "ping"]
      interval: 5s
      timeout: 5s
      retries: 12

  mailpit:
    image: axllent/mailpit:latest
    ports:
      - "1025:1025"
      - "8025:8025"
    healthcheck:
      test: ["CMD", "/mailpit", "readyz"]
      interval: 5s
      timeout: 5s
      retries: 12
```

- [ ] **Step 7: Verify Compose GREEN**

Run: `docker compose config`

Expected: exit zero and normalized definitions for exactly `rabbitmq` and `mailpit`.

- [ ] **Step 8: Commit only Task 1 files**

```powershell
git add -- go.mod go.sum .env.example compose.yaml internal/configs
git commit --only -m "feat: add project configuration and local infrastructure" -- go.mod go.sum .env.example compose.yaml internal/configs
```

### Task 2: Notification model and creation service

**Files:**
- Create: `internal/shared/constants.go`
- Create: `internal/notification/models/notification.go`
- Create: `internal/notification/interfaces/publisher.go`
- Create: `internal/notification/services/create_email_notification.go`
- Test: `internal/notification/services/create_email_notification_test.go`

**Interfaces:**
- Consumes: `interfaces.Publisher.Publish(context.Context, models.Notification) error`.
- Produces: `models.Notification{ID, Type, To, Subject, Body string; CreatedAt time.Time}` with documented JSON names.
- Produces: `services.NewEmailNotificationService(publisher, idGenerator, clock)`.
- Produces: `(*EmailNotificationService).CreateEmail(ctx, to, subject, body string) error`.

- [ ] **Step 1: Write the failing creation test**

```go
package services

import (
    "context"
    "errors"
    "testing"
    "time"

    "github.com/KaueTTS/notification-api/internal/notification/models"
)

type recordingPublisher struct { notification models.Notification; err error }
func (p *recordingPublisher) Publish(_ context.Context, notification models.Notification) error {
    p.notification = notification
    return p.err
}

func TestCreateEmailPublishesDocumentedMessage(t *testing.T) {
    publisher := &recordingPublisher{}
    instant := time.Date(2026, 8, 26, 16, 30, 0, 0, time.FixedZone("local", -3*60*60))
    service := NewEmailNotificationService(publisher, func() string { return "9fa04a68-7984-4bab-9576-ced6b33032e1" }, func() time.Time { return instant })

    err := service.CreateEmail(context.Background(), " usuario@email.com ", " Novo filme disponível! ", " Conteúdo ")
    if err != nil { t.Fatal(err) }

    want := models.Notification{
        ID: "9fa04a68-7984-4bab-9576-ced6b33032e1", Type: "email",
        To: "usuario@email.com", Subject: "Novo filme disponível!", Body: "Conteúdo",
        CreatedAt: time.Date(2026, 8, 26, 19, 30, 0, 0, time.UTC),
    }
    if publisher.notification != want { t.Fatalf("notification = %#v, want %#v", publisher.notification, want) }
}

func TestCreateEmailReturnsPublisherError(t *testing.T) {
    publishErr := errors.New("broker unavailable")
    publisher := &recordingPublisher{err: publishErr}
    service := NewEmailNotificationService(publisher, func() string { return "id" }, time.Now)
    err := service.CreateEmail(context.Background(), "a@b.com", "subject", "body")
    if !errors.Is(err, publishErr) { t.Fatalf("error = %v", err) }
}
```

- [ ] **Step 2: Run the test and verify RED**

Run: `go test ./internal/notification/services -v`

Expected: compilation fails because the model and service are missing.

- [ ] **Step 3: Implement the model, port, constant, and service**

```go
// internal/shared/constants.go
package shared
const NotificationTypeEmail = "email"

// internal/notification/models/notification.go
package models
import "time"
type Notification struct {
    ID string `json:"id"`
    Type string `json:"type"`
    To string `json:"to"`
    Subject string `json:"subject"`
    Body string `json:"body"`
    CreatedAt time.Time `json:"created_at"`
}

// internal/notification/interfaces/publisher.go
package interfaces
import ("context"; "github.com/KaueTTS/notification-api/internal/notification/models")
type Publisher interface { Publish(context.Context, models.Notification) error }
```

The service stores the publisher plus `func() string` and `func() time.Time` dependencies. `CreateEmail` trims all text fields, forces `type` to `shared.NotificationTypeEmail`, converts the clock result with `.UTC()`, and returns the publisher error unchanged.

- [ ] **Step 4: Verify GREEN**

Run:

```powershell
gofmt -w internal/shared internal/notification
go test ./internal/notification/services -v
go test ./... -v
```

Expected: the two service behaviors and the full suite pass.

- [ ] **Step 5: Commit only Task 2 files**

```powershell
git add -- internal/shared internal/notification
git commit --only -m "feat: add email notification creation service" -- internal/shared internal/notification
```

### Task 3: HTTP validation, controller, responses, and route

**Files:**
- Create: `internal/api/dto/create_email_notification.go`
- Create: `internal/api/validators/email_notification.go`
- Create: `internal/api/responses/responses.go`
- Create: `internal/api/controllers/email_notification.go`
- Create: `internal/api/routes/routes.go`
- Test: `internal/api/validators/email_notification_test.go`
- Test: `internal/api/controllers/email_notification_test.go`

**Interfaces:**
- Consumes: `EmailNotificationCreator.CreateEmail(context.Context, string, string, string) error`.
- Produces: `validators.ValidateEmailNotification(dto.CreateEmailNotificationRequest) (dto.CreateEmailNotificationRequest, error)`.
- Produces: `controllers.NewEmailNotificationController(creator, logger)` and `Create(*fiber.Ctx) error`.
- Produces: `routes.Register(app *fiber.App, controller *controllers.EmailNotificationController)`.

- [ ] **Step 1: Write failing validator tests**

```go
func TestValidateEmailNotificationTrimsValidFields(t *testing.T) {
    got, err := ValidateEmailNotification(dto.CreateEmailNotificationRequest{
        To: " user@example.com ", Subject: " Subject ", Body: " Body ",
    })
    if err != nil { t.Fatal(err) }
    want := dto.CreateEmailNotificationRequest{To: "user@example.com", Subject: "Subject", Body: "Body"}
    if got != want { t.Fatalf("request = %#v, want %#v", got, want) }
}

func TestValidateEmailNotificationRejectsInvalidInput(t *testing.T) {
    cases := []dto.CreateEmailNotificationRequest{
        {To: "", Subject: "Subject", Body: "Body"},
        {To: "not-an-email", Subject: "Subject", Body: "Body"},
        {To: "Name <user@example.com>", Subject: "Subject", Body: "Body"},
        {To: "user@example.com", Subject: " ", Body: "Body"},
        {To: "user@example.com", Subject: "Subject", Body: " "},
    }
    for _, input := range cases {
        if _, err := ValidateEmailNotification(input); err == nil { t.Fatalf("accepted %#v", input) }
    }
}
```

- [ ] **Step 2: Run validator tests and verify RED**

Run: `go test ./internal/api/validators -v`

Expected: compilation fails because DTO and validator are absent.

- [ ] **Step 3: Implement DTO and validation**

```go
type CreateEmailNotificationRequest struct {
    To string `json:"to"`
    Subject string `json:"subject"`
    Body string `json:"body"`
}
```

Trim each field with `strings.TrimSpace`. Reject any empty field. Parse `To` using `mail.ParseAddress` and require no display name and an exact address match. Return a package sentinel `ErrInvalidEmailNotification` for every invalid input.

- [ ] **Step 4: Verify validator GREEN**

Run: `go test ./internal/api/validators -v`

Expected: both validation behaviors pass.

- [ ] **Step 5: Write failing controller and route tests**

Use a specific fake that captures the complete boundary call and a real Fiber app registered through `routes.Register`.

```go
type creatorFake struct {
    to, subject, body string
    err error
}
func (f *creatorFake) CreateEmail(_ context.Context, to, subject, body string) error {
    f.to, f.subject, f.body = to, subject, body
    return f.err
}

func newTestApp(fake *creatorFake) *fiber.App {
    app := fiber.New()
    logger := slog.New(slog.NewTextHandler(io.Discard, nil))
    routes.Register(app, controllers.NewEmailNotificationController(fake, logger))
    return app
}

func TestCreateEmailReturnsAcceptedAfterPublishing(t *testing.T) {
    fake := &creatorFake{}
    app := newTestApp(fake)
    request := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader(`{"to":" user@example.com ","subject":" Subject ","body":" Body "}`))
    request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
    response, err := app.Test(request)
    if err != nil { t.Fatal(err) }
    defer response.Body.Close()
    if response.StatusCode != http.StatusAccepted { t.Fatalf("status = %d", response.StatusCode) }
    body, _ := io.ReadAll(response.Body)
    if string(body) != `{"message":"notification accepted"}` { t.Fatalf("body = %s", body) }
    if fake.to != "user@example.com" || fake.subject != "Subject" || fake.body != "Body" {
        t.Fatalf("creator input = %q %q %q", fake.to, fake.subject, fake.body)
    }
}

func TestCreateEmailReturnsBadRequestWithoutCallingCreator(t *testing.T) {
    fake := &creatorFake{}
    app := newTestApp(fake)
    request := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader(`{"to":"bad","subject":"S","body":"B"}`))
    request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
    response, err := app.Test(request)
    if err != nil { t.Fatal(err) }
    if response.StatusCode != http.StatusBadRequest { t.Fatalf("status = %d", response.StatusCode) }
    if fake.to != "" { t.Fatal("creator was called") }
}

func TestCreateEmailReturnsUnavailableWhenCreatorFails(t *testing.T) {
    app := newTestApp(&creatorFake{err: errors.New("publish failed")})
    request := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader(`{"to":"user@example.com","subject":"S","body":"B"}`))
    request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
    response, err := app.Test(request)
    if err != nil { t.Fatal(err) }
    if response.StatusCode != http.StatusServiceUnavailable { t.Fatalf("status = %d", response.StatusCode) }
    body, _ := io.ReadAll(response.Body)
    _ = response.Body.Close()
    if string(body) != `{"error":"notification unavailable"}` { t.Fatalf("body = %s", body) }
}
```

Add the HTTP-level invalid request cases explicitly:

```go
func TestCreateEmailRejectsInvalidHTTPBodies(t *testing.T) {
    bodies := []string{
        `{`,
        `{"to":"user@example.com","subject":"S","body":"B"}{}`,
        `{"to":"user@example.com","subject":" ","body":"B"}`,
        `{"to":"user@example.com","subject":"S","body":" "}`,
    }
    for _, body := range bodies {
        fake := &creatorFake{}
        app := newTestApp(fake)
        request := httptest.NewRequest(http.MethodPost, "/v1/notifications/email", strings.NewReader(body))
        request.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
        response, err := app.Test(request)
        if err != nil { t.Fatal(err) }
        responseBody, _ := io.ReadAll(response.Body)
        _ = response.Body.Close()
        if response.StatusCode != http.StatusBadRequest { t.Fatalf("body %q: status = %d", body, response.StatusCode) }
        if string(responseBody) != `{"error":"invalid request"}` { t.Fatalf("body %q: response = %s", body, responseBody) }
        if fake.to != "" { t.Fatalf("body %q called creator", body) }
    }
}
```

- [ ] **Step 6: Run controller tests and verify RED**

Run: `go test ./internal/api/controllers -v`

Expected: compilation fails because responses, controller, and routes are absent.

- [ ] **Step 7: Implement the HTTP boundary**

Use `encoding/json.Unmarshal(ctx.Body(), &request)` so malformed or trailing JSON fails. Return JSON through stable response structs:

```go
type Message struct { Message string `json:"message"` }
type Error struct { Error string `json:"error"` }

type EmailNotificationCreator interface {
    CreateEmail(context.Context, string, string, string) error
}
```

The controller maps decode or validation errors to `fiber.StatusBadRequest`, creation errors to `fiber.StatusServiceUnavailable` after logging the internal error, and success to `fiber.StatusAccepted`. `routes.Register` creates `/v1`, then `/notifications`, then registers `POST /email`.

- [ ] **Step 8: Verify GREEN and all HTTP behavior**

Run:

```powershell
gofmt -w internal/api
go test ./internal/api/... -v
go test ./... -v
```

Expected: every response branch and the full suite pass.

- [ ] **Step 9: Commit only Task 3 files**

```powershell
git add -- internal/api
git commit --only -m "feat: add email notification HTTP endpoint" -- internal/api
```

### Task 4: RabbitMQ publisher

**Files:**
- Create: `internal/messaging/publisher/rabbitmq_publisher.go`
- Test: `internal/messaging/publisher/rabbitmq_publisher_test.go`

**Interfaces:**
- Consumes: `models.Notification` and an AMQP channel boundary exposing `QueueDeclare` and `PublishWithContext`.
- Produces: `publisher.NewRabbitMQPublisher(channel, queueName) (*RabbitMQPublisher, error)`.
- Produces: `(*RabbitMQPublisher).Publish(context.Context, models.Notification) error`.

- [ ] **Step 1: Write failing queue declaration and publish tests**

Create a channel fake that records the complete `QueueDeclare` arguments and `amqp.Publishing` value. Test constructor behavior and a publish using a hand-written expected JSON literal.

```go
type channelFake struct {
    queueName string
    durable, autoDelete, exclusive, noWait bool
    queueErr, publishErr error
    exchange, routingKey string
    mandatory, immediate bool
    message amqp.Publishing
}

func (f *channelFake) QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, _ amqp.Table) (amqp.Queue, error) {
    f.queueName, f.durable, f.autoDelete, f.exclusive, f.noWait = name, durable, autoDelete, exclusive, noWait
    return amqp.Queue{Name: name}, f.queueErr
}

func (f *channelFake) PublishWithContext(_ context.Context, exchange, key string, mandatory, immediate bool, message amqp.Publishing) error {
    f.exchange, f.routingKey, f.mandatory, f.immediate, f.message = exchange, key, mandatory, immediate, message
    return f.publishErr
}

func TestNewRabbitMQPublisherDeclaresDurableQueue(t *testing.T) {
    channel := &channelFake{}
    _, err := NewRabbitMQPublisher(channel, "notification.email")
    if err != nil { t.Fatal(err) }
    if channel.queueName != "notification.email" || !channel.durable || channel.autoDelete || channel.exclusive || channel.noWait {
        t.Fatalf("queue declaration = %#v", channel)
    }
}

func TestPublishSendsPersistentJSONToDefaultExchange(t *testing.T) {
    channel := &channelFake{}
    publisher, err := NewRabbitMQPublisher(channel, "notification.email")
    if err != nil { t.Fatal(err) }
    notification := models.Notification{
        ID: "id-1", Type: "email", To: "user@example.com", Subject: "Subject", Body: "Body",
        CreatedAt: time.Date(2026, 8, 26, 16, 30, 0, 0, time.UTC),
    }
    if err := publisher.Publish(context.Background(), notification); err != nil { t.Fatal(err) }
    if channel.exchange != "" || channel.routingKey != "notification.email" { t.Fatalf("route = %q/%q", channel.exchange, channel.routingKey) }
    if channel.message.ContentType != "application/json" || channel.message.DeliveryMode != amqp.Persistent { t.Fatalf("message = %#v", channel.message) }
    want := `{"id":"id-1","type":"email","to":"user@example.com","subject":"Subject","body":"Body","created_at":"2026-08-26T16:30:00Z"}`
    if string(channel.message.Body) != want { t.Fatalf("body = %s, want %s", channel.message.Body, want) }
}

func TestRabbitMQPublisherReturnsQueueDeclarationError(t *testing.T) {
    sentinel := errors.New("declare failed")
    _, err := NewRabbitMQPublisher(&channelFake{queueErr: sentinel}, "notification.email")
    if !errors.Is(err, sentinel) { t.Fatalf("error = %v", err) }
}

func TestRabbitMQPublisherReturnsPublishError(t *testing.T) {
    sentinel := errors.New("publish failed")
    channel := &channelFake{publishErr: sentinel}
    publisher, err := NewRabbitMQPublisher(channel, "notification.email")
    if err != nil { t.Fatal(err) }
    err = publisher.Publish(context.Background(), models.Notification{Type: "email"})
    if !errors.Is(err, sentinel) { t.Fatalf("error = %v", err) }
}
```

- [ ] **Step 2: Run publisher tests and verify RED**

Run: `go test ./internal/messaging/publisher -v`

Expected: compilation fails because the publisher does not exist.

- [ ] **Step 3: Implement synchronized persistent publishing**

```go
type Channel interface {
    QueueDeclare(string, bool, bool, bool, bool, amqp.Table) (amqp.Queue, error)
    PublishWithContext(context.Context, string, string, bool, bool, amqp.Publishing) error
}

type RabbitMQPublisher struct {
    channel Channel
    queueName string
    mu sync.Mutex
}
```

The constructor rejects an empty queue name and declares it with `(name, true, false, false, false, nil)`. `Publish` marshals the model, locks around the AMQP call, and publishes with exchange `""`, routing key `queueName`, `mandatory=false`, `immediate=false`, content type `application/json`, persistent delivery mode, the notification timestamp, and the JSON body. Wrap errors with operation context and `%w`.

- [ ] **Step 4: Verify GREEN and race safety**

Run:

```powershell
gofmt -w internal/messaging/publisher
go test -race ./internal/messaging/publisher -v
go test ./... -v
```

Expected: publisher tests pass, race detection reports no race, and the full suite passes.

- [ ] **Step 5: Commit only Task 4 files**

```powershell
git add -- internal/messaging/publisher
git commit --only -m "feat: publish persistent RabbitMQ notifications" -- internal/messaging/publisher
```

### Task 5: Plain-text SMTP sender

**Files:**
- Create: `internal/email/interfaces/sender.go`
- Create: `internal/email/services/smtp_sender.go`
- Test: `internal/email/services/smtp_sender_test.go`

**Interfaces:**
- Consumes: `smtp.Config` and `models.Notification`.
- Produces: `interfaces.Sender.Send(context.Context, models.Notification) error`.
- Produces: `services.NewSMTPSender(config)` for production and `services.NewSMTPSenderWithTransport(config, transport)` for boundary tests.

- [ ] **Step 1: Write failing SMTP envelope and message test**

```go
type transportFake struct {
    address, from string
    recipients []string
    message []byte
    err error
}
func (f *transportFake) SendMail(_ context.Context, address, from string, recipients []string, message []byte) error {
    f.address, f.from = address, from
    f.recipients = append([]string(nil), recipients...)
    f.message = append([]byte(nil), message...)
    return f.err
}

func TestSMTPSenderBuildsPlainTextMessage(t *testing.T) {
    transport := &transportFake{}
    sender := NewSMTPSenderWithTransport(smtp.Config{Host: "localhost", Port: 1025, From: "no-reply@notification.local"}, transport)
    notification := models.Notification{To: "user@example.com", Subject: "New film", Body: "Hello"}
    if err := sender.Send(context.Background(), notification); err != nil { t.Fatal(err) }
    if transport.address != "localhost:1025" || transport.from != "no-reply@notification.local" { t.Fatalf("envelope = %#v", transport) }
    if len(transport.recipients) != 1 || transport.recipients[0] != "user@example.com" { t.Fatalf("recipients = %#v", transport.recipients) }
    want := "From: no-reply@notification.local\r\nTo: user@example.com\r\nSubject: New film\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\nHello"
    if string(transport.message) != want { t.Fatalf("message = %q, want %q", transport.message, want) }
}

func TestSMTPSenderDoesNotCallTransportAfterCancellation(t *testing.T) {
    transport := &transportFake{}
    sender := NewSMTPSenderWithTransport(smtp.Config{Host: "localhost", Port: 1025, From: "from@example.com"}, transport)
    ctx, cancel := context.WithCancel(context.Background())
    cancel()
    err := sender.Send(ctx, models.Notification{To: "to@example.com", Subject: "S", Body: "B"})
    if !errors.Is(err, context.Canceled) { t.Fatalf("error = %v", err) }
    if transport.address != "" { t.Fatal("transport was called") }
}

func TestSMTPSenderRejectsInvalidRecipient(t *testing.T) {
    transport := &transportFake{}
    sender := NewSMTPSenderWithTransport(smtp.Config{Host: "localhost", Port: 1025, From: "from@example.com"}, transport)
    err := sender.Send(context.Background(), models.Notification{To: "Name <to@example.com>", Subject: "S", Body: "B"})
    if err == nil { t.Fatal("Send returned nil error") }
    if transport.address != "" { t.Fatal("transport was called") }
}

func TestSMTPSenderReturnsTransportError(t *testing.T) {
    sentinel := errors.New("smtp unavailable")
    transport := &transportFake{err: sentinel}
    sender := NewSMTPSenderWithTransport(smtp.Config{Host: "localhost", Port: 1025, From: "from@example.com"}, transport)
    err := sender.Send(context.Background(), models.Notification{To: "to@example.com", Subject: "S", Body: "B"})
    if !errors.Is(err, sentinel) { t.Fatalf("error = %v", err) }
}
```

- [ ] **Step 2: Run SMTP tests and verify RED**

Run: `go test ./internal/email/services -v`

Expected: compilation fails because the sender is missing.

- [ ] **Step 3: Implement the SMTP boundary**

```go
// internal/email/interfaces/sender.go
type Sender interface { Send(context.Context, models.Notification) error }

// internal/email/services/smtp_sender.go
type MailTransport interface {
    SendMail(context.Context, string, string, []string, []byte) error
}
```

The production transport checks the context and then calls `smtp.SendMail(address, nil, from, recipients, message)`. The sender validates that the queued recipient is a plain mailbox, encodes the subject using `mime.QEncoding.Encode("UTF-8", subject)`, constructs the exact CRLF message shown in the test, and wraps transport errors with `%w`.

- [ ] **Step 4: Verify GREEN**

Run:

```powershell
gofmt -w internal/email
go test ./internal/email/... -v
go test ./... -v
```

Expected: SMTP boundary, error, cancellation, and full-suite tests pass.

- [ ] **Step 5: Commit only Task 5 files**

```powershell
git add -- internal/email
git commit --only -m "feat: send queued notifications by SMTP" -- internal/email
```

### Task 6: RabbitMQ consumer and acknowledgement policy

**Files:**
- Create: `internal/messaging/consumer/rabbitmq_consumer.go`
- Test: `internal/messaging/consumer/rabbitmq_consumer_test.go`

**Interfaces:**
- Consumes: `interfaces.Sender`, an AMQP channel boundary, `models.Notification`, and `slog.Logger`.
- Produces: `consumer.NewRabbitMQConsumer(channel, queueName, sender, logger) (*RabbitMQConsumer, error)`.
- Produces: `(*RabbitMQConsumer).Run(context.Context) error`.

- [ ] **Step 1: Write failing acknowledgement policy tests**

Use real `amqp.Delivery` values with a recording implementation of `amqp.Acknowledger`; this keeps delivery behavior real while replacing only the external broker.

```go
type acknowledgement struct { kind string; requeue bool }
type acknowledgerFake struct { calls []acknowledgement }
func (a *acknowledgerFake) Ack(_ uint64, _ bool) error { a.calls = append(a.calls, acknowledgement{kind: "ack"}); return nil }
func (a *acknowledgerFake) Nack(_ uint64, _ bool, requeue bool) error { a.calls = append(a.calls, acknowledgement{kind: "nack", requeue: requeue}); return nil }
func (a *acknowledgerFake) Reject(_ uint64, requeue bool) error { a.calls = append(a.calls, acknowledgement{kind: "reject", requeue: requeue}); return nil }

type senderFake struct { err error; notification models.Notification }
func (s *senderFake) Send(_ context.Context, notification models.Notification) error { s.notification = notification; return s.err }

func testConsumer(sender emailinterfaces.Sender) *RabbitMQConsumer {
    logger := slog.New(slog.NewTextHandler(io.Discard, nil))
    return &RabbitMQConsumer{sender: sender, logger: logger}
}

type channelFake struct {
    queueName string
    durable, autoDelete, exclusive, noWait bool
    prefetchCount, prefetchSize int
    global bool
    deliveries chan amqp.Delivery
    consumeErr error
    canceled bool
}
func (f *channelFake) QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, _ amqp.Table) (amqp.Queue, error) {
    f.queueName, f.durable, f.autoDelete, f.exclusive, f.noWait = name, durable, autoDelete, exclusive, noWait
    return amqp.Queue{Name: name}, nil
}
func (f *channelFake) Qos(count, size int, global bool) error { f.prefetchCount, f.prefetchSize, f.global = count, size, global; return nil }
func (f *channelFake) ConsumeWithContext(_ context.Context, _, _ string, _, _, _, _ bool, _ amqp.Table) (<-chan amqp.Delivery, error) { return f.deliveries, f.consumeErr }
func (f *channelFake) Cancel(_ string, _ bool) error { f.canceled = true; return nil }

func TestHandleACKsAfterSMTPSuccess(t *testing.T) {
    ack := &acknowledgerFake{}
    sender := &senderFake{}
    consumer := testConsumer(sender)
    delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, Body: []byte(`{"id":"id","type":"email","to":"user@example.com","subject":"S","body":"B","created_at":"2026-08-26T16:30:00Z"}`)}
    consumer.handle(context.Background(), delivery)
    if len(ack.calls) != 1 || ack.calls[0].kind != "ack" { t.Fatalf("ack calls = %#v", ack.calls) }
    if sender.notification.ID != "id" || sender.notification.To != "user@example.com" { t.Fatalf("notification = %#v", sender.notification) }
}

func TestHandleNACKsSMTPFailureWithRequeue(t *testing.T) {
    ack := &acknowledgerFake{}
    consumer := testConsumer(&senderFake{err: errors.New("smtp unavailable")})
    delivery := amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, Body: []byte(`{"type":"email","to":"user@example.com","subject":"S","body":"B"}`)}
    consumer.handle(context.Background(), delivery)
    if len(ack.calls) != 1 || ack.calls[0].kind != "nack" || !ack.calls[0].requeue { t.Fatalf("ack calls = %#v", ack.calls) }
}

func TestHandleRejectsMalformedMessageWithoutRequeue(t *testing.T) {
    ack := &acknowledgerFake{}
    consumer := testConsumer(&senderFake{})
    consumer.handle(context.Background(), amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, Body: []byte(`not-json`)})
    if len(ack.calls) != 1 || ack.calls[0].kind != "nack" || ack.calls[0].requeue { t.Fatalf("ack calls = %#v", ack.calls) }
}

func TestHandleRejectsWrongTypeWithoutRequeue(t *testing.T) {
    ack := &acknowledgerFake{}
    consumer := testConsumer(&senderFake{})
    consumer.handle(context.Background(), amqp.Delivery{Acknowledger: ack, DeliveryTag: 1, Body: []byte(`{"type":"sms"}`)})
    if len(ack.calls) != 1 || ack.calls[0].kind != "nack" || ack.calls[0].requeue { t.Fatalf("ack calls = %#v", ack.calls) }
}

func TestNewRabbitMQConsumerDeclaresQueueAndSetsPrefetchOne(t *testing.T) {
    channel := &channelFake{}
    logger := slog.New(slog.NewTextHandler(io.Discard, nil))
    _, err := NewRabbitMQConsumer(channel, "notification.email", &senderFake{}, logger)
    if err != nil { t.Fatal(err) }
    if channel.queueName != "notification.email" || !channel.durable || channel.autoDelete || channel.exclusive || channel.noWait { t.Fatalf("queue = %#v", channel) }
    if channel.prefetchCount != 1 || channel.prefetchSize != 0 || channel.global { t.Fatalf("qos = %#v", channel) }
}

func TestRunReturnsErrorWhenDeliveryStreamCloses(t *testing.T) {
    deliveries := make(chan amqp.Delivery)
    close(deliveries)
    channel := &channelFake{deliveries: deliveries}
    logger := slog.New(slog.NewTextHandler(io.Discard, nil))
    consumer, err := NewRabbitMQConsumer(channel, "notification.email", &senderFake{}, logger)
    if err != nil { t.Fatal(err) }
    if err := consumer.Run(context.Background()); err == nil { t.Fatal("Run returned nil error") }
}

func TestRunReturnsNilAndCancelsConsumerAfterContextCancellation(t *testing.T) {
    channel := &channelFake{deliveries: make(chan amqp.Delivery)}
    logger := slog.New(slog.NewTextHandler(io.Discard, nil))
    consumer, err := NewRabbitMQConsumer(channel, "notification.email", &senderFake{}, logger)
    if err != nil { t.Fatal(err) }
    ctx, cancel := context.WithCancel(context.Background())
    cancel()
    if err := consumer.Run(ctx); err != nil { t.Fatal(err) }
    if !channel.canceled { t.Fatal("consumer was not canceled") }
}
```

- [ ] **Step 2: Run consumer tests and verify RED**

Run: `go test ./internal/messaging/consumer -v`

Expected: compilation fails because the consumer is missing.

- [ ] **Step 3: Implement constructor, handler, and run loop**

```go
type Channel interface {
    QueueDeclare(string, bool, bool, bool, bool, amqp.Table) (amqp.Queue, error)
    Qos(int, int, bool) error
    ConsumeWithContext(context.Context, string, string, bool, bool, bool, bool, amqp.Table) (<-chan amqp.Delivery, error)
    Cancel(string, bool) error
}

type RabbitMQConsumer struct {
    channel Channel
    queueName string
    sender emailinterfaces.Sender
    logger *slog.Logger
}
```

The constructor declares `(name, true, false, false, false, nil)` and applies `Qos(1, 0, false)`. `Run` consumes under tag `notification-email-worker` with auto-ack disabled. It processes one delivery synchronously, returns nil on context cancellation, and returns a descriptive error when an active delivery channel closes.

`handle` unmarshals the complete model, NACKs malformed or non-email payloads with `(multiple=false, requeue=false)`, calls the sender, NACKs sender failure with requeue true, and ACKs success with `multiple=false`. Log decode, sender, and acknowledgement failures with the notification or delivery identifier when available.

- [ ] **Step 4: Verify GREEN and race safety**

Run:

```powershell
gofmt -w internal/messaging/consumer
go test -race ./internal/messaging/consumer -v
go test ./... -v
```

Expected: all acknowledgement branches, constructor behavior, run-loop behavior, and the full suite pass.

- [ ] **Step 5: Commit only Task 6 files**

```powershell
git add -- internal/messaging/consumer
git commit --only -m "feat: consume email notifications with manual acknowledgements" -- internal/messaging/consumer
```

### Task 7: Dependency containers and executable lifecycles

**Files:**
- Create: `internal/container/api.go`
- Create: `internal/container/email_worker.go`
- Create: `internal/container/resources.go`
- Create: `cmd/api/main.go`
- Create: `cmd/email-worker/main.go`
- Test: `internal/container/resources_test.go`
- Test: `cmd/api/main_test.go`

**Interfaces:**
- Consumes: all configuration, publisher, controller, route, sender, and consumer interfaces produced above.
- Produces: `container.NewAPI(env.API, *slog.Logger) (*container.API, error)` with `App *fiber.App` and idempotent `Close() error`.
- Produces: `container.NewEmailWorker(env.Worker, *slog.Logger) (*container.EmailWorker, error)` with `Run(context.Context) error` and idempotent `Close() error`.
- Produces: runnable `./cmd/api` and `./cmd/email-worker` programs.

- [ ] **Step 1: Write failing resource ownership and API shutdown tests**

Use a small internal resource owner so both containers close their AMQP channel before their connection exactly once:

```go
// internal/container/resources_test.go
type closerFake struct { name string; order *[]string }
func (f *closerFake) Close() error { *f.order = append(*f.order, f.name); return nil }

func TestResourcesCloseChannelThenConnectionExactlyOnce(t *testing.T) {
    order := []string{}
    resources := resources{
        channel: &closerFake{name: "channel", order: &order},
        connection: &closerFake{name: "connection", order: &order},
    }
    if err := resources.Close(); err != nil { t.Fatal(err) }
    if err := resources.Close(); err != nil { t.Fatal(err) }
    if !reflect.DeepEqual(order, []string{"channel", "connection"}) { t.Fatalf("close order = %#v", order) }
}
```

Keep Fiber lifecycle logic behind an unexported interface so the real app is used in production and a deterministic in-memory server verifies cancellation:

```go
// cmd/api/main_test.go
type serverFake struct { started chan struct{}; stopped chan struct{}; shutdown bool }
func (s *serverFake) Listen(_ string) error { close(s.started); <-s.stopped; return nil }
func (s *serverFake) Shutdown() error { s.shutdown = true; close(s.stopped); return nil }

func TestServeShutsDownAfterContextCancellation(t *testing.T) {
    server := &serverFake{started: make(chan struct{}), stopped: make(chan struct{})}
    ctx, cancel := context.WithCancel(context.Background())
    result := make(chan error, 1)
    go func() { result <- serve(ctx, server, ":8080") }()
    <-server.started
    cancel()
    if err := <-result; err != nil { t.Fatal(err) }
    if !server.shutdown { t.Fatal("server was not shut down") }
}
```

- [ ] **Step 2: Run focused tests and the executable build to verify RED**

Run:

```powershell
go test ./internal/container ./cmd/api -v
go build ./cmd/api ./cmd/email-worker
```

Expected: compilation fails because `resources`, `serve`, and both commands do not exist.

- [ ] **Step 3: Implement resource ownership and the API container**

Implement the owner used by both containers:

```go
type closer interface { Close() error }
type resources struct {
    once sync.Once
    channel closer
    connection closer
    err error
}
func (r *resources) Close() error {
    r.once.Do(func() {
        var channelErr, connectionErr error
        if r.channel != nil { channelErr = r.channel.Close() }
        if r.connection != nil { connectionErr = r.connection.Close() }
        r.err = errors.Join(channelErr, connectionErr)
    })
    return r.err
}
```

`NewAPI` must:

1. Dial `amqp.Dial(cfg.RabbitMQ.URI())`.
2. Open one channel and close the connection if channel creation fails.
3. Construct `publisher.NewRabbitMQPublisher(channel, cfg.RabbitMQ.Queue)` and close both AMQP resources if queue declaration fails.
4. Construct the notification service with `uuid.NewString` and `time.Now`.
5. Construct the controller, a Fiber app with `DisableStartupMessage: true`, and register routes.
6. Return an `API` that owns app, channel, and connection.

`API.Close` delegates to the shared resource owner.

- [ ] **Step 4: Implement the worker container**

`NewEmailWorker` follows the same failure-safe AMQP setup, constructs `services.NewSMTPSender(cfg.SMTP)`, then `consumer.NewRabbitMQConsumer(channel, cfg.RabbitMQ.Queue, sender, logger)`. `Run` delegates to the consumer. `Close` delegates to the shared resource owner.

- [ ] **Step 5: Implement both process lifecycles**

The API main loads `env.LoadAPI`, builds a `slog` text logger and API container, then starts `App.Listen(fmt.Sprintf(":%d", cfg.Port))` in a buffered error channel. Use `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`. On signal, call `App.Shutdown()` before deferred container cleanup; on unexpected listen error, return it. Log a startup message containing the port and terminate with `os.Exit(1)` only after logging a returned error.

The worker main loads `env.LoadWorker`, builds the worker container, logs that it is consuming `cfg.RabbitMQ.Queue`, and runs it with the same signal context. Deferred cleanup runs after the consumer stops.

Keep orchestration in a `run() error` function in each command so deferred cleanup executes before `main` decides whether to exit.

In `cmd/api`, define the tested server boundary and use it from `run`:

```go
type server interface {
    Listen(string) error
    Shutdown() error
}

func serve(ctx context.Context, app server, address string) error {
    listenErr := make(chan error, 1)
    go func() { listenErr <- app.Listen(address) }()
    select {
    case err := <-listenErr:
        return err
    case <-ctx.Done():
        if err := app.Shutdown(); err != nil { return fmt.Errorf("shutdown API: %w", err) }
        return <-listenErr
    }
}
```

- [ ] **Step 6: Verify lifecycle and executable GREEN**

Run:

```powershell
gofmt -w internal/container cmd
go test ./... -v
go vet ./...
go build ./cmd/api ./cmd/email-worker
```

Expected: tests, vet, and both builds exit zero with no warnings.

- [ ] **Step 7: Commit only Task 7 files**

```powershell
git add -- internal/container cmd
git commit --only -m "feat: wire API and email worker processes" -- internal/container cmd
```

### Task 8: Full verification and end-to-end smoke test

**Files:**
- Verify: all implementation paths above.
- Preserve unchanged: `README.md`, `DOCKER.md`, `.gitignore`.

**Interfaces:**
- Verifies the public HTTP contract, RabbitMQ queue behavior, SMTP delivery, and clean build as one system.

- [ ] **Step 1: Run the fresh static and unit verification suite**

```powershell
gofmt -l .
go test -race ./... -v
go vet ./...
go build ./cmd/api ./cmd/email-worker
docker compose config
git diff --check
```

Expected: `gofmt -l .` prints nothing; every other command exits zero with no test failure, race, vet finding, build error, invalid Compose configuration, or whitespace error.

- [ ] **Step 2: Start healthy local infrastructure**

Run `docker compose up -d --wait` and then `docker compose ps`.

Expected: RabbitMQ and Mailpit both report healthy. If Docker configuration access is sandboxed, rerun only after receiving the required approval; do not replace the integration check with an assumption.

- [ ] **Step 3: Start API and worker as hidden background processes**

```powershell
$apiBinary = Join-Path $env:TEMP "notification-api-smoke.exe"
$workerBinary = Join-Path $env:TEMP "notification-worker-smoke.exe"
go build -o $apiBinary ./cmd/api
go build -o $workerBinary ./cmd/email-worker
$apiOutLog = Join-Path $env:TEMP "notification-api.out.log"
$apiErrLog = Join-Path $env:TEMP "notification-api.err.log"
$workerOutLog = Join-Path $env:TEMP "notification-worker.out.log"
$workerErrLog = Join-Path $env:TEMP "notification-worker.err.log"
$apiProcess = Start-Process -FilePath $apiBinary -RedirectStandardOutput $apiOutLog -RedirectStandardError $apiErrLog -WindowStyle Hidden -PassThru
$workerProcess = Start-Process -FilePath $workerBinary -RedirectStandardOutput $workerOutLog -RedirectStandardError $workerErrLog -WindowStyle Hidden -PassThru
```

Poll the API port for at most 30 seconds. If either process exits early, read both of its log files and diagnose before proceeding.

```powershell
$deadline = (Get-Date).AddSeconds(30)
while (-not (Test-NetConnection -ComputerName "localhost" -Port 8080 -InformationLevel Quiet)) {
    if ((Get-Date) -ge $deadline) { throw "API did not start within 30 seconds" }
    if ($apiProcess.HasExited -or $workerProcess.HasExited) { throw "API or worker exited during startup" }
    Start-Sleep -Milliseconds 250
}
```

- [ ] **Step 4: Send the documented notification and verify HTTP acceptance**

```powershell
$payload = @{ to = "usuario@email.com"; subject = "Novo filme disponível!"; body = "Um novo filme acabou de chegar ao catálogo." } | ConvertTo-Json
$response = Invoke-RestMethod -Method Post -Uri "http://localhost:8080/v1/notifications/email" -ContentType "application/json" -Body $payload
if ($response.message -ne "notification accepted") { throw "Unexpected API response" }
```

Expected: HTTP `202` and `message` equal to `notification accepted`.

- [ ] **Step 5: Verify Mailpit received the email and RabbitMQ drained the queue**

Poll the official Mailpit v1 message API for at most 30 seconds and then verify the plain-text view:

```powershell
$deadline = (Get-Date).AddSeconds(30)
$message = $null
while ($null -eq $message) {
    try {
        $candidate = Invoke-RestMethod -Uri "http://localhost:8025/api/v1/message/latest"
        if ($candidate.Subject -eq "Novo filme disponível!" -and $candidate.To[0].Address -eq "usuario@email.com") { $message = $candidate }
    } catch {
        if ($_.Exception.Response.StatusCode.value__ -ne 404) { throw }
    }
    if ($null -eq $message) {
        if ((Get-Date) -ge $deadline) { throw "Mailpit did not receive the message within 30 seconds" }
        Start-Sleep -Milliseconds 250
    }
}
$textBody = Invoke-RestMethod -Uri "http://localhost:8025/view/latest.txt"
if ($textBody.TrimEnd() -ne "Um novo filme acabou de chegar ao catálogo.") { throw "Unexpected email body" }
```

Run:

```powershell
$queue = Invoke-RestMethod -Uri "http://guest:guest@localhost:15672/api/queues/%2F/notification.email"
if ($queue.messages_ready -ne 0 -or $queue.messages_unacknowledged -ne 0) { throw "RabbitMQ queue did not drain" }
```

Expected: Mailpit exposes the matching message and text, while RabbitMQ reports zero ready and zero unacknowledged deliveries.

- [ ] **Step 6: Stop processes and infrastructure safely**

Stop only the two captured process IDs with `Stop-Process -Id $apiProcess.Id,$workerProcess.Id` if they are still running. Run `docker compose down` to remove the project containers and network. Do not remove volumes or unrelated Docker resources.

- [ ] **Step 7: Audit requirements and working tree**

Re-read every acceptance criterion in the spec and map it to the focused tests or smoke evidence. Run `git status --short` and confirm the only pre-existing staged paths are still `README.md` and `DOCKER.md`, with no generated binaries or temporary logs in the repository.

No additional commit is needed when this task changes no files. If verification exposes a defect, add a focused failing regression test, implement the minimum fix, rerun the entire Step 1 suite plus the relevant smoke step, and commit only the regression test and fix paths.
