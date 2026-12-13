<h1 align="center">Notification API</h1>

<p align="center">
<img loading="lazy" src="https://img.shields.io/static/v1?label=STATUS&message=EM%20ANDAMENTO&color=blue&style=for-the-badge"/>
</p>

> [!IMPORTANT]
> _Esse projeto está em desenvolvimento._

### Tópicos

- [📖 Descrição do projeto](#descricao-do-projeto)
  - [Funcionalidades Principais](#funcionalidades-principais)
- [🛠️ Tecnologias](#tecnologias)
- [🏗️ Arquitetura](#arquitetura)
  - [Organização do código](#organização-do-código)
  - [Arquitetura do Software](#arquitetura-do-software)
  - [Fluxo de mensageria](#fluxo-de-mensageria)
- [🔌 Endpoints](#endpoints)
  - [Notificações por e-mail](#notificações-por-e-mail)
- [📨 Mensagens](#mensagens)
  - [Contrato da mensagem](#contrato-da-mensagem)
- [▶️ Projeto em funcionamento](#projeto-em-funcionamento)
- [🚀 Como rodar o projeto](#como-rodar-o-projeto)
  - [Pré-requisitos](#pré-requisitos)
  - [Configuração](#configuração)
  - [Executar com Docker Compose](#executar-com-docker-compose)
  - [Executar a API](#executar-a-api)
  - [Executar o Email Worker](#executar-o-email-worker)
  - [Executar os testes](#executar-os-testes)
- [👥 Colaboradores](#colaboradores)

<a id="descricao-do-projeto"></a>
## 📖 Descrição do projeto

O Notification API é uma aplicação backend desenvolvida em Go para recebimento e processamento assíncrono de notificações.

A API recebe solicitações HTTP para envio de notificações e publica as mensagens no RabbitMQ. Um worker independente consome essas mensagens e executa o envio de e-mails por SMTP.

Durante o desenvolvimento local, o projeto utiliza o Mailpit como servidor SMTP de testes, permitindo visualizar os e-mails enviados sem utilizar um provedor externo.

O objetivo principal do projeto é estudar mensageria, processamento assíncrono e comunicação entre aplicações utilizando uma arquitetura baseada em producer, message broker e consumer.

### Funcionalidades Principais

> **Envio assíncrono de notificações:** A API recebe solicitações de envio e publica as mensagens no RabbitMQ sem aguardar o processamento completo do e-mail.

> **Mensageria com RabbitMQ:** Utilização de filas para desacoplar o recebimento da notificação do processo responsável pelo envio.

> **Email Worker:** Processo independente responsável por consumir mensagens da fila e realizar o envio dos e-mails.

> **SMTP local:** Integração com Mailpit para simular o envio de e-mails durante o desenvolvimento.

> **ACK de mensagens:** Confirmação da mensagem após o processamento bem-sucedido pelo worker.

> **Arquitetura desacoplada:** A Notification API não precisa conhecer os detalhes de envio de e-mail, delegando essa responsabilidade ao worker.

<a id="tecnologias"></a>
## 🛠️ Tecnologias

<details closed>
<summary>Linguagens e Frameworks</summary>
  <div width="140px">
      <img src="https://i.icoziv.workers.dev/icons?i=go,fiber" />
  </div>
</details>

<details closed>
<summary>Mensageria</summary>
  <div width="140px">
      <img src="https://i.icoziv.workers.dev/icons?i=rabbitmq" />
  </div>
</details>

<details closed>
<summary>Infraestrutura</summary>
  <div width="140px">
      <img src="https://i.icoziv.workers.dev/icons?i=docker" />
  </div>
</details>

<details closed>
<summary>Ferramentas</summary>
  <div width="140px">
      <img src="https://i.icoziv.workers.dev/icons?i=vscode" />
  </div>
</details>

Além das tecnologias acima, o projeto utiliza o **Mailpit** como servidor SMTP local para testes de envio de e-mail.

<a id="arquitetura"></a>
## 🏗️ Arquitetura

### Organização do código

O projeto utiliza uma organização em camadas, separando o transporte HTTP, os casos de uso, a comunicação com o RabbitMQ e o processamento das mensagens.

A API e o Email Worker pertencem ao mesmo repositório, mas são executados como processos independentes. Dessa forma, a aplicação HTTP atua como producer enquanto o worker atua como consumer das mensagens publicadas no RabbitMQ.

```text
cmd/
├── api/
│   └── main.go
└── email-worker/
    └── main.go

internal/
├── api/
│   ├── routes/
│   ├── controllers/
│   ├── dto/
│   ├── validators/
│   └── responses/
├── configs/
│   ├── env/
│   ├── rabbitmq/
│   └── smtp/
├── container/
├── messaging/
│   ├── publisher/
│   └── consumer/
├── notification/
│   ├── models/
│   ├── services/
│   └── interfaces/
├── email/
│   ├── services/
│   └── interfaces/
└── shared/
```

| Camada | Responsabilidade |
| ------ | ---------------- |
| `cmd/api` | Inicializa a Notification API e suas dependências. |
| `cmd/email-worker` | Inicializa o worker responsável por consumir mensagens e enviar e-mails. |
| `api` | Configura rotas HTTP, controllers, DTOs, validações e respostas. |
| `configs` | Centraliza as configurações de ambiente, RabbitMQ e SMTP. |
| `container` | Monta e injeta as dependências utilizadas pela API e pelo worker. |
| `messaging` | Encapsula a publicação e o consumo de mensagens no RabbitMQ. |
| `notification` | Contém os modelos e casos de uso relacionados às notificações. |
| `email` | Contém a lógica responsável pelo envio das mensagens por SMTP. |
| `shared` | Reúne constantes, erros e utilidades reutilizáveis. |

### Arquitetura do Software

A aplicação utiliza uma arquitetura assíncrona baseada em mensageria.

O cliente envia uma requisição HTTP para a Notification API. Após validar o payload, a API cria uma mensagem e publica no RabbitMQ.

A API responde ao cliente com `202 Accepted`, indicando que a notificação foi aceita para processamento. O envio efetivo ocorre posteriormente, de forma assíncrona.

O Email Worker permanece conectado ao RabbitMQ aguardando novas mensagens. Ao receber uma notificação, o worker processa os dados, envia o e-mail através do SMTP e confirma a mensagem após o processamento bem-sucedido.

```mermaid
flowchart LR
    Client[Cliente HTTP] -->|POST /v1/notifications/email| API[Notification API]

    subgraph NotificationService [Notification Service]
        API --> Controller[Controller]
        Controller --> Service[Notification Service]
        Service --> Publisher[Message Publisher]

        Consumer[Email Consumer] --> EmailService[Email Service]
    end

    Publisher -->|Publish| RabbitMQ[(RabbitMQ)]
    RabbitMQ -->|Consume| Consumer
    EmailService -->|SMTP| Mailpit[Mailpit]
```

### Fluxo de mensageria

O fluxo principal da aplicação segue o modelo **Producer → Broker → Consumer**.

```mermaid
sequenceDiagram
    participant Client as Cliente
    participant API as Notification API
    participant Rabbit as RabbitMQ
    participant Worker as Email Worker
    participant SMTP as Mailpit

    Client->>API: POST /v1/notifications/email
    API->>API: Valida payload
    API->>Rabbit: Publica mensagem
    API-->>Client: 202 Accepted

    Rabbit->>Worker: Entrega mensagem
    Worker->>SMTP: Envia e-mail

    alt Envio realizado
        Worker->>Rabbit: ACK
    else Falha no envio
        Worker->>Worker: Registra erro
    end
```

A Notification API funciona como **producer**, o RabbitMQ como **message broker** e o Email Worker como **consumer**.

Esse desacoplamento permite que a API finalize rapidamente a requisição HTTP enquanto o envio do e-mail acontece de forma independente.

<a id="endpoints"></a>
## 🔌 Endpoints

A API está organizada sob o prefixo `/v1`.

### Notificações por e-mail

| Método | Rota | Descrição |
| ------ | ---- | --------- |
| `POST` | `/v1/notifications/email` | Adiciona uma notificação de e-mail à fila para processamento assíncrono |

#### Exemplo de requisição

```json
{
  "to": "usuario@email.com",
  "subject": "Novo filme disponível!",
  "body": "Um novo filme acabou de chegar ao catálogo."
}
```

#### Exemplo de resposta

```http
HTTP/1.1 202 Accepted
```

```json
{
  "message": "notification accepted"
}
```

O status `202 Accepted` indica que a solicitação foi recebida e aceita para processamento, mas não garante que o e-mail já tenha sido enviado.

<a id="mensagens"></a>
## 📨 Mensagens

### Contrato da mensagem

Após receber e validar uma solicitação, a Notification API publica uma mensagem no RabbitMQ.

Exemplo:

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

| Campo | Descrição |
| ----- | --------- |
| `id` | Identificador único da notificação |
| `type` | Tipo da notificação |
| `to` | Destinatário do e-mail |
| `subject` | Assunto da mensagem |
| `body` | Conteúdo do e-mail |
| `created_at` | Data e horário de criação da mensagem |

No MVP, as mensagens de e-mail são publicadas na fila:

```text
notification.email
```

O produtor envia JSON persistente pelo exchange padrão com `mandatory` e Publisher Confirms. Uma devolução por falta de rota prevalece sobre o ACK do broker. O log identifica a notificação pelo campo `notification_id`.

`RABBITMQ_PUBLISH_TIMEOUT` limita a espera pela publicação e confirmação (padrão de 5 segundos). Se o prazo expirar após o envio, a entrega é incerta. O produtor não repete o envio automaticamente para evitar duplicatas.

<a id="projeto-em-funcionamento"></a>
## ▶️ Projeto em funcionamento

O fluxo local da aplicação pode ser acompanhado através dos logs da API, do Email Worker, da interface de gerenciamento do RabbitMQ e da caixa de entrada do Mailpit.

```text
Cliente
   │
   ▼
Notification API
   │
   ▼
RabbitMQ
   │
   ▼
Email Worker
   │
   ▼
Mailpit
```

<a id="como-rodar-o-projeto"></a>
## 🚀 Como rodar o projeto

### Pré-requisitos

- Go
- Docker

### Configuração

Copie o arquivo de exemplo para criar as variáveis de ambiente locais:

```bash
cp .env.example .env
```

Exemplo de configurações:

```env
APP_PORT=8080

RABBITMQ_HOST=localhost
RABBITMQ_PORT=5672
RABBITMQ_USER=guest
RABBITMQ_PASSWORD=guest
RABBITMQ_QUEUE=notification.email
RABBITMQ_PUBLISH_TIMEOUT=5s

SMTP_HOST=localhost
SMTP_PORT=1025
SMTP_FROM=no-reply@notification.local
```

### Executar com Docker Compose

O RabbitMQ e o Mailpit podem ser iniciados utilizando Docker Compose:

```bash
docker compose up -d
```

Após a inicialização, os serviços locais poderão ser acessados através das portas configuradas no projeto.

### Executar a API

```bash
go run ./cmd/api
```

### Executar o Email Worker

Em outro terminal:

```bash
go run ./cmd/email-worker
```

### Executar os testes

```bash
go test ./... -v
```

Os testes de integração usam um RabbitMQ real e criam filas temporárias com o prefixo `notification.test.`. Com o broker em execução, rode no PowerShell:

```powershell
$env:RABBITMQ_INTEGRATION = "1"
go test -count=1 -v ./internal/configs/rabbitmq ./internal/messaging/publisher
```

Por padrão, os processos locais usam `localhost:5672`. A API e o worker declaram a mesma fila durável ao iniciar. Confira [notification.email no painel local](http://localhost:15672/#/queues/%2F/notification.email). Se perderem o canal AMQP, os processos encerram com erro para que o Docker Compose possa reiniciá-los.

Para encerrar os containers:

```bash
docker compose down
```

<a id="colaboradores"></a>
## 👥 Colaboradores

| [<img src="https://avatars.githubusercontent.com/u/69527468?v=4" width=115><br><sub>Kauê Bertaze de Oliveira</sub>](https://github.com/KaueTTS)<br><sub>Software Engineer</sub> |
| :---: |
