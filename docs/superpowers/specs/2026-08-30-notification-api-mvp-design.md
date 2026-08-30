# Notification API MVP Design

## Context

The repository currently documents a Go backend that accepts email notification requests, publishes them to RabbitMQ, and processes them asynchronously in a separate worker that sends email through SMTP. The MVP must turn that documentation into a working local project while preserving the documented HTTP endpoint, message contract, queue name, and producer/consumer split.

## Goals

- Expose `POST /v1/notifications/email` through a Fiber HTTP API.
- Validate the request before accepting it.
- Publish the documented JSON message to the `notification.email` RabbitMQ queue.
- Return `202 Accepted` only after the message has been handed to RabbitMQ successfully.
- Run an independent email worker that consumes messages and sends plain-text email through SMTP.
- Acknowledge a RabbitMQ delivery only after SMTP succeeds.
- Provide a reproducible local environment with RabbitMQ and Mailpit.
- Keep business behavior testable without live infrastructure.

## Non-goals

- Retries with an attempt limit or backoff.
- Dead-letter exchanges or dead-letter queues.
- Authentication and authorization.
- Notification persistence or status tracking.
- HTML email, attachments, or templates.
- Metrics, tracing, dashboards, or production deployment manifests.
- Automatic RabbitMQ reconnection or high-availability behavior.
- Container images for the API and worker; Docker Compose runs local infrastructure, while both Go processes run on the host as documented.

## Technical Baseline

- Go module: `github.com/KaueTTS/notification-api`.
- Go language version: 1.26, matching the available project toolchain.
- HTTP transport: Fiber v2.
- AMQP client: `github.com/rabbitmq/amqp091-go`.
- UUID generation: `github.com/google/uuid`.
- SMTP transport: the Go standard library `net/smtp`, which is sufficient for the unencrypted local Mailpit connection in this MVP.
- Logging: the Go standard library `log/slog`.
- Tests: the Go standard `testing` package, Fiber's in-process request support, and focused fakes at infrastructure boundaries.

## Architecture

The API and worker are independent executables in the same module. They share the notification message model and depend on narrow interfaces rather than concrete infrastructure implementations. Dependencies are constructed manually in `internal/container`; no dependency-injection framework is introduced.

The main units are:

- `cmd/api`: loads configuration, builds the API dependencies, starts Fiber, and coordinates graceful shutdown.
- `cmd/email-worker`: loads configuration, builds worker dependencies, starts consumption, and coordinates graceful shutdown.
- `internal/api`: owns HTTP DTOs, validation, response bodies, controller behavior, and route registration.
- `internal/configs`: owns environment parsing and RabbitMQ/SMTP configuration values.
- `internal/container`: creates concrete API and worker dependency graphs.
- `internal/notification`: owns the notification message and the use case that creates and publishes an email notification.
- `internal/messaging`: owns RabbitMQ queue declaration, publishing, and consuming.
- `internal/email`: owns the email-sending interface and SMTP implementation.
- `internal/shared`: owns stable application constants such as the email notification type.

Interfaces are placed with the code that consumes them:

- The notification use case consumes a `Publisher` interface with `Publish(ctx context.Context, notification models.Notification) error`.
- The RabbitMQ consumer consumes an `EmailSender` interface with `Send(ctx context.Context, notification models.Notification) error`.
- The HTTP controller consumes a notification creation interface so controller tests use a local fake without RabbitMQ.

The RabbitMQ publisher serializes access to its AMQP channel so concurrent Fiber requests do not publish concurrently through the same channel. Each executable owns and closes its RabbitMQ connection and channel.

## Project Structure

```text
cmd/
├── api/main.go
└── email-worker/main.go
internal/
├── api/
│   ├── controllers/email_notification.go
│   ├── dto/create_email_notification.go
│   ├── responses/responses.go
│   ├── routes/routes.go
│   └── validators/email_notification.go
├── configs/
│   ├── env/env.go
│   ├── rabbitmq/config.go
│   └── smtp/config.go
├── container/
│   ├── api.go
│   └── email_worker.go
├── email/
│   ├── interfaces/sender.go
│   └── services/smtp_sender.go
├── messaging/
│   ├── consumer/rabbitmq_consumer.go
│   └── publisher/rabbitmq_publisher.go
├── notification/
│   ├── interfaces/publisher.go
│   ├── models/notification.go
│   └── services/create_email_notification.go
└── shared/constants.go
```

Test files live next to the units they test. Repository-level runtime files are `.env.example` and `compose.yaml`.

## HTTP Contract

### Request

`POST /v1/notifications/email`

```json
{
  "to": "usuario@email.com",
  "subject": "Novo filme disponível!",
  "body": "Um novo filme acabou de chegar ao catálogo."
}
```

Validation rules:

- The body must be valid JSON with no trailing JSON value.
- `to`, `subject`, and `body` are required after trimming surrounding whitespace.
- `to` must be a syntactically valid mailbox according to `net/mail.ParseAddress`, and its parsed address must equal the supplied trimmed value so display-name forms are rejected.
- Unknown JSON fields are tolerated for forward compatibility.

### Success response

```http
HTTP/1.1 202 Accepted
Content-Type: application/json
```

```json
{
  "message": "notification accepted"
}
```

### Error responses

Malformed JSON or validation failure:

```http
HTTP/1.1 400 Bad Request
Content-Type: application/json
```

```json
{
  "error": "invalid request"
}
```

Failure to publish to RabbitMQ:

```http
HTTP/1.1 503 Service Unavailable
Content-Type: application/json
```

```json
{
  "error": "notification unavailable"
}
```

Infrastructure details are logged and are never returned to the client.

## Notification Message Contract

The notification use case creates this message after successful request validation:

```json
{
  "id": "9fa04a68-7984-4bab-9576-ced6b33032e1",
  "type": "email",
  "to": "usuario@email.com",
  "subject": "Novo filme disponível!",
  "body": "Um novo filme acabou de chegar ao catálogo.",
  "created_at": "2026-08-26T16:30:00Z"
}
```

- `id` is a UUID generated for every accepted request.
- `type` is always `email` for this endpoint.
- Request text values are stored after trimming surrounding whitespace.
- `created_at` is generated in UTC and encoded as RFC 3339 by Go's JSON encoder.

The message is JSON with content type `application/json`, delivery mode `persistent`, and is published directly to the durable `notification.email` queue through the default RabbitMQ exchange.

## API Data Flow

1. Fiber receives `POST /v1/notifications/email`.
2. The controller decodes the request DTO and invokes validation.
3. The notification service generates the UUID and UTC timestamp and builds the shared model.
4. The RabbitMQ publisher marshals the model and publishes it to the declared durable queue.
5. The controller returns `202` after publication succeeds, `400` for invalid input, or `503` for a publication failure.

The API declares the queue during startup. A startup configuration or RabbitMQ connection failure terminates the process with a non-zero exit rather than serving an unusable API.

## Worker Data Flow

1. The worker connects to RabbitMQ and declares the same durable queue.
2. It configures consumer prefetch to one and starts consuming with automatic acknowledgements disabled.
3. Each delivery is decoded into the shared notification model.
4. The message is rejected without requeue when JSON is malformed or the type is not `email`, because repeating an invalid payload cannot succeed.
5. The SMTP sender sends a plain-text message using `SMTP_FROM`, the notification recipient, subject, and body.
6. SMTP success causes a manual ACK.
7. SMTP failure is logged and causes a NACK with requeue, because bounded retry and a dead-letter queue are outside this MVP.

If the RabbitMQ delivery stream closes unexpectedly, the worker returns an error and exits. Process supervision and automatic reconnection remain deployment concerns outside this MVP.

## Configuration

`.env.example` documents these values:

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

The application reads the process environment directly. It does not implicitly load `.env`; users may export the values, use their IDE environment support, or rely on the documented defaults for local development. Every listed value has the example value as its default. Ports must be numeric and between 1 and 65535, `SMTP_FROM` must be a plain valid mailbox, and all other values must be non-empty.

## Local Infrastructure

`compose.yaml` provides:

- RabbitMQ with the management plugin on ports `5672` and `15672` using the documented guest credentials.
- Mailpit SMTP on `1025` and web UI on `8025`.
- Health checks for both services.

No application services or persistent data volumes are needed for the documented local development workflow.

## Shutdown and Resource Ownership

Both executables listen for `SIGINT` and `SIGTERM`.

- The API stops accepting requests with Fiber's graceful shutdown, then closes the AMQP channel and connection.
- The worker cancels its consumer, stops accepting new deliveries, waits for the current delivery handler to finish, then closes the AMQP channel and connection.
- Cleanup functions are idempotent so partial startup failures do not leak resources.

## Testing Strategy

Implementation follows red-green-refactor. Each behavior is first expressed by a failing test and implemented only after the expected failure is observed.

Unit and in-process tests cover:

- Environment defaults, overrides, and invalid values.
- Request trimming and rejection of empty or invalid email fields.
- Notification creation with injected UUID and clock functions so generated fields are deterministic.
- HTTP `202`, `400`, and `503` behavior through Fiber's in-process request API.
- RabbitMQ publishing metadata and JSON payload through a narrow AMQP channel abstraction.
- Consumer ACK, rejection of invalid messages, and requeue on SMTP failure through delivery and sender fakes.
- SMTP message construction and SMTP command flow through a local test server or injectable transport boundary.

Repository verification consists of:

- `gofmt` on all Go files.
- `go test ./... -v`.
- `go vet ./...`.
- `go build ./cmd/api ./cmd/email-worker`.
- `docker compose config`.
- When Docker services can start, an end-to-end smoke test that posts a notification, observes it in Mailpit, and confirms the queue has no ready or unacknowledged message afterward.

## Acceptance Criteria

- The documented request receives the documented `202` response while RabbitMQ is available.
- The RabbitMQ message matches the documented schema and queue.
- The worker delivers the email to Mailpit and ACKs the message only after successful SMTP delivery.
- Invalid requests never reach RabbitMQ and receive `400`.
- RabbitMQ publication failures receive `503`.
- Invalid queued messages are not requeued; SMTP failures are requeued.
- Both executables shut down cleanly when interrupted.
- The project passes the complete local verification suite described above.
