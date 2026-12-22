<h1 align="center">Padrões Docker</h1>

### Tópicos

- [Comandos do Docker](#comandos-do-docker)
- [Comandos do Docker Compose](#comandos-do-docker-compose)
- [Limpeza de recursos](#limpeza-de-recursos)
- [Modelos de Dockerfile](#modelos-de-dockerfile)
  - [Go](#go)
- [Arquivo .dockerignore](#arquivo-dockerignore)

## Comandos do Docker

Nos exemplos, substitua `minha-app:local` pelo nome e pela tag da imagem, `meu-container` pelo nome do container e `app` pelo serviço definido no Compose.

| Comando | Finalidade |
| --- | --- |
| `docker build -t minha-app:local .` | Construir a imagem usando o diretório atual como contexto. |
| `docker image ls` | Listar as imagens locais. |
| `docker run -d --name meu-container -p 127.0.0.1:8080:80 minha-app:local` | Iniciar um container em segundo plano e publicar a porta 80 do container na porta 8080 do computador. |
| `docker ps -a` | Listar todos os containers, inclusive os parados. |
| `docker logs --tail 50 -f meu-container` | Exibir as últimas 50 linhas e acompanhar os novos logs. |
| `docker exec -it meu-container sh` | Abrir um terminal no container em execução, se a imagem incluir `sh`. |
| `docker inspect meu-container` | Consultar a configuração e o estado do container. |
| `docker stop meu-container` | Parar o container. |
| `docker start meu-container` | Iniciar novamente o container parado. |
| `docker rm meu-container` | Remover o container parado. |

Na publicação de portas, a ordem é `IP_DO_HOST:PORTA_DO_HOST:PORTA_DO_CONTAINER`. Ajuste a última porta conforme a aplicação. Para acesso local, use `127.0.0.1` e configure a aplicação para escutar em `0.0.0.0` dentro do container.

## Comandos do Docker Compose

Execute os comandos no diretório do arquivo Compose. Para usar outro arquivo, informe o caminho com `docker compose -f caminho/compose.yaml up -d`.

| Comando | Finalidade |
| --- | --- |
| `docker compose config --quiet` | Validar a configuração sem imprimir os valores resolvidos. |
| `docker compose config --services` | Listar os nomes dos serviços disponíveis. |
| `docker compose build` | Construir as imagens dos serviços que possuem uma seção `build`. |
| `docker compose up -d` | Criar ou atualizar os containers e iniciar os serviços em segundo plano. |
| `docker compose up -d --build` | Construir as imagens antes de iniciar os serviços. |
| `docker compose ps -a` | Consultar o estado dos containers do projeto. |
| `docker compose logs -f app` | Acompanhar os logs de um serviço. Omita `app` para ver todos. |
| `docker compose exec app sh` | Abrir um terminal no serviço em execução, se houver `sh`. |
| `docker compose restart app` | Reiniciar o serviço com a configuração atual. |
| `docker compose stop` | Parar os containers e preservá-los para uso posterior. |
| `docker compose start` | Retomar os containers parados. |
| `docker compose down` | Remover os containers e as redes do projeto, preservando os volumes por padrão. |

Após alterar variáveis de ambiente ou o arquivo Compose, use `docker compose up -d` para aplicar as mudanças. O comando `restart` mantém a configuração anterior dos containers.

## Limpeza de recursos

Consulte o uso de espaço com `docker system df` e confira os volumes com `docker volume ls` antes de remover recursos.

> [!WARNING]
> A remoção de volumes pode apagar dados de bancos e outros serviços. Confirme o que pode ser descartado e faça backup dos dados importantes.

| Comando | Alcance |
| --- | --- |
| `docker compose down --volumes` | Remove também os volumes nomeados declarados no Compose e os anônimos anexados aos containers do projeto. Volumes externos são preservados. |
| `docker system prune` | Remove containers parados, redes sem uso, imagens sem tag e sem uso e cache de compilação não utilizado em todo o ambiente Docker selecionado. |
| `docker system prune -a --volumes` | Amplia a limpeza para todas as imagens sem uso por containers e os volumes anônimos sem uso. Pode afetar outros projetos. |

Para reutilizar dados após um ciclo de `down` e `up`, prefira volumes nomeados. O Compose não reconecta automaticamente os volumes anônimos anteriores aos novos containers.

## Modelos de Dockerfile

### Go

Este modelo usa um estágio para compilar o programa e outro para executá-lo com um usuário sem privilégios de administrador. Salve o arquivo como `Dockerfile` na raiz do módulo Go.

```dockerfile
# Compilação
ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS builder
WORKDIR /src

# Reutiliza o cache de dependências enquanto os arquivos do módulo não mudarem
COPY go.mod go.sum* ./
RUN go mod download

COPY . .
ARG MAIN_PACKAGE=.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bin/app ${MAIN_PACKAGE}

# Execução
FROM alpine:3.23
WORKDIR /app
RUN apk add --no-cache ca-certificates && adduser -D appuser

COPY --from=builder /bin/app ./app
USER appuser
EXPOSE 8080
CMD ["./app"]
```

- **Versão do Go** — ajuste `GO_VERSION` conforme o `go.mod`.
- **Pacote principal** — o valor `.` pressupõe que o pacote `main` esteja na raiz. Para outro diretório, passe o caminho durante a compilação.
- **Dependências nativas** — o modelo pressupõe que a aplicação compile com `CGO_ENABLED=0`. Projetos que exigem CGO podem precisar de compilador e bibliotecas adicionais.
- **Porta** — ajuste `EXPOSE` ou remova a instrução para processos sem porta de entrada. Ela documenta a porta. Para publicá-la, use `-p` ou `ports` no Compose.

Exemplo para um projeto com o pacote principal em `cmd/server` e um servidor HTTP na porta 8080.

```bash
docker build --build-arg MAIN_PACKAGE=./cmd/server -t minha-app:local .
docker run --rm -p 127.0.0.1:8080:8080 minha-app:local
```

## Arquivo .dockerignore

Crie o arquivo `.dockerignore` na raiz do contexto de compilação. Adapte a lista aos arquivos que a imagem precisa receber, especialmente quando usar `COPY . .`.

```text
.git
.vscode
.idea
.env
.env.*
!.env.example
*.log
*.tmp
```

A regra `!.env.example` mantém o arquivo de exemplo no contexto. Use apenas valores fictícios nesse arquivo.
