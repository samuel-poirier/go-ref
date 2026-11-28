# go-ref

[![CI](https://github.com/samuel-poirier/go-ref/actions/workflows/ci.yml/badge.svg)](https://github.com/samuel-poirier/go-ref/actions/workflows/ci.yml)
[![Go 1.27.4](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](https://go.dev/dl/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A Go workspace that shows how a publisher and a consumer share work through RabbitMQ, with PostgreSQL, a transactional outbox, an orchestrated saga, OpenTelemetry, and OpenAPI.

The workspace in `go.work` is Go 1.27.4 (`toolchain go1.27.4`). The same version is the base image for the service Dockerfiles. The references this repository is built against are the [Twelve-Factor App](https://12factor.net) and [Effective Go](https://go.dev/doc/effective_go).

## Prerequisites

- Go 1.27.x (the workspace toolchain is `go1.27.4`)
- Docker, with the `docker compose` CLI
- [`just`](https://github.com/casey/just)

`sqlc` and `swag` are only needed for `just generate`. The scripts call `sqlc generate` and `swag init`.

## Quick start

`just up` starts the stack in the background (`docker compose up -d`): publisher, consumer, RabbitMQ, PostgreSQL, the OpenTelemetry collector, Data Prepper, OpenSearch, and OpenSearch Dashboards. The service images are the development Dockerfiles. They mount the repository and reload with [Air](https://github.com/air-verse/air).

```shell
just up
```

The same stack in the foreground:

```shell
docker compose up
```

Infrastructure only, without the publisher and consumer containers:

```shell
just up-infra
```

Run the two processes on the host instead (`go run` in each `cmd` directory). That uses `services/publisher/configs/.env` and `services/consumer/configs/.env`, which point at localhost ports published by Compose.

```shell
just run
```

Stop the stack:

```shell
just down
```

### URLs

Defaults match `APP_PORT` (`8080` for the publisher, `8081` for the consumer) and the host ports in `docker-compose.yaml`. Each service registers `/swagger`, `/swagger/`, and `/swagger/{path}`.

| | URL |
| --- | --- |
| Publisher Swagger UI | http://localhost:8080/swagger |
| Publisher OpenAPI document | http://localhost:8080/swagger/doc.json |
| Consumer Swagger UI | http://localhost:8081/swagger |
| Consumer OpenAPI document | http://localhost:8081/swagger/doc.json |
| OpenSearch Dashboards | http://localhost:5601 |

Other host ports published by Compose: RabbitMQ `5672` and management `15672`, PostgreSQL `5432`, OpenSearch `9200`, OTLP gRPC `4317` and HTTP `4318`.

## Tests and checks

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) runs, in each workspace module, `go build ./...`, `go vet ./...`, `go test -race -tags=integration -covermode=atomic -coverprofile=... -timeout 20m ./...`, and `govulncheck` (`golang.org/x/vuln/cmd/govulncheck@v1.10.0`). Coverage profiles are uploaded as artifacts and the per-module total is written to the job summary. It also runs golangci-lint v2 per module and builds the development and production images.

```shell
just test                # go test -race -timeout 20m ./... in each module
just test-integration    # same, with -tags=integration
just cover               # integration-tagged tests, writes coverage/<module>.out, prints totals
just vet
just lint                # golangci-lint, config in .golangci.yml
just vulncheck           # govulncheck on PATH; CI pins v1.10.0
just check               # lint, vet, test-integration, vulncheck
```

`just test` does not pass `-tags=integration`. `services/publisher/internal/app/app_test.go` still starts RabbitMQ with testcontainers, so Docker has to be running for that package. Consumer integration tests in `services/consumer/internal/integration` use Postgres 17 and RabbitMQ 4.4.1 (the Compose image tags). They are built only with `-tags=integration` and they skip when `-short` is set. `just test-integration` and `just cover` run them, so Docker has to be running.

Regenerate sqlc output and swag docs:

```shell
just generate
```

That runs `services/consumer/generate-sqlc.sh`, `services/consumer/generate-doc.sh`, and `services/publisher/generate-doc.sh`.

## Layout

`go.work` lists four modules:

| Module | Path | What it holds |
| --- | --- | --- |
| `github.com/samuel-poirier/go-ref/events` | `pkg/events` | Message and saga payloads shared by both services |
| `github.com/samuel-poirier/go-ref/shared` | `pkg/shared` | Publisher and consumer interfaces, RabbitMQ publisher, outbox reader/writer, HTTP middleware, responses, OpenTelemetry setup |
| `github.com/samuel-poirier/go-ref/publisher` | `services/publisher` | HTTP API that publishes to RabbitMQ |
| `github.com/samuel-poirier/go-ref/consumer` | `services/consumer` | RabbitMQ consumers, PostgreSQL via sqlc and golang-migrate, outbox dispatch, saga orchestration |

Also:

- [`specs/2026-04-26-saga-pattern-rfc.md`](specs/2026-04-26-saga-pattern-rfc.md) — orchestrated saga design (draft)
- `configs/` — OpenTelemetry Collector and Data Prepper configuration
- `docker-compose.yaml` — local stack
- `services/*/Dockerfile` — production images; `Dockerfile.development` — Air reload images
- `.golangci.yml` — golangci-lint v2 configuration

The consumer splits work into commands and queries under `services/consumer/internal/app/service`, and `RunWithUnitOfWork` wraps a command in a database transaction that also writes the outbox. Saga state and the outbox tables are created by the SQL migrations in `services/consumer/internal/infra/database/migrations`.

## Architecture

```mermaid
    C4Context
      title System Context diagram
      Boundary(b0, "") {
        System(publisher, "Publisher", "Rest API and background publisher<br>:8080")
        System(rabbitmq, "RabbitMQ", "Message broker")
        System(consumer, "Consumer", "Background worker consuming and processing <br>messages from the message broker")
        System(postgresql, "Postgresql", "Database")
      }

      Rel(publisher, rabbitmq, "Publishes to")
      Rel(consumer, rabbitmq, "Subscribes to")
      Rel(consumer, postgresql, "Read / Write")
      UpdateLayoutConfig($c4ShapeInRow="1", $c4BoundaryInRow="1")

```

## Software architecture flow

```mermaid
  flowchart LR
    httpHandler[http handler] --> applicationService(application service)
    consumerHandler[consumer handler] --> applicationService(application service)
    applicationService --> rwDecision{readonly action <br>or <br>mutate data?}
    subgraph uow[Unit Of Work Transaction *]
        rwDecision --> query[query]
        rwDecision --> command[command]
        query -->|reads| repo[repository]
        command -->|writes| repo[repository]
        command -->|writes| outboxWriter[outbox writer]
    end
    repo --> db[database]
    outboxWriter -->|inserts| db
    outboxWriter --> outboxReader[outbox reader]
    outboxReader -->|publishes| messageBroker[message broker]
    outboxReader -->|reads/updates/deletes| db

```

_\*: Unit of work can be omitted if we only execute queries_

### Concept checklist

| ID | Name | Status |
| - | - | - |
| 1 | Code live reload | x |
| 2 | Dev docker containers | x |
| 3 | Prod docker containers | x |
| 4 | Application configuration | x |
| 5 | Http Endpoint | x |
| 6 | Http Endpoint Versioning | x |
| 7 | Middleware | x |
| 8 | Dependency Injection | x |
| 9 | Structured Logging | x |
| 10 | OpenTelemetry Instrumentation | x |
| 11 | Message Broker Publisher | x |
| 12 | Message Broker Consumer | x |
| 13 | Message Broker Outbox Pattern | x |
| 14 | Database query | x |
| 15 | Database updates | x |
| 16 | Database transactions | x |
| 17 | Database migrations | x |
| 18 | Database data seeding | |
| 19 | Saga Pattern | x |
| 20 | Unit of Work Pattern | x |
| 21 | OpenAPI Documentation | x |
| 22 | Problem Details+json validation ([RFC 9457](https://datatracker.ietf.org/doc/html/rfc9457)) | x |
| 23 | Unit Test | x |
| 24 | Integration Test | x |
| 25 | CQRS (simple version) | x |
| 26 | CloudEvents |  |

## Saga

The consumer implements the orchestrated saga described in [`specs/2026-04-26-saga-pattern-rfc.md`](specs/2026-04-26-saga-pattern-rfc.md). `POST /api/v1/saga/items` starts it. Saga handlers call `RunWithUnitOfWork`, which stores the saga state and the outgoing outbox row in one Postgres transaction.

## License

[MIT](LICENSE)
