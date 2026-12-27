# Balances API

> Go-based backend service for balance management, integrating asynchronous messaging, AWS-compatible infrastructure and a cloud-native runtime.

## Overview

Balances API is a Go backend service responsible for balance-related operations within a distributed financial services architecture.

The project was designed to explore the implementation of a cloud-native backend service integrating synchronous APIs with asynchronous messaging and supporting infrastructure.

The application is designed to run in a Kubernetes environment and uses AWS-compatible services for asynchronous communication.

The project also includes local infrastructure resources for development using Minikube and LocalStack.

## Architecture

The application follows a layered and modular backend structure, separating application initialization, configuration, domain logic and infrastructure concerns.

```text
                         ┌──────────────────────┐
                         │     Client / API     │
                         └──────────┬───────────┘
                                    │
                                  HTTP
                                    │
                                    ▼
                         ┌──────────────────────┐
                         │    Balances API      │
                         │                      │
                         │        Go            │
                         └──────────┬───────────┘
                                    │
                     ┌──────────────┼──────────────┐
                     │              │              │
                     ▼              ▼              ▼
                ┌─────────┐   ┌───────────┐   ┌──────────┐
                │  MySQL  │   │    SNS    │   │   SQS    │
                │         │   │           │   │          │
                │Balances │   │  Events   │   │ Messages │
                └─────────┘   └─────┬─────┘   └────┬─────┘
                                    │              │
                                    └──────┬───────┘
                                           │
                                           ▼
                                  Asynchronous Workers
```

The application is part of a broader distributed-system environment where synchronous API operations can be combined with asynchronous event processing.

### Hexagonal architecture (spec 005)

The Go code follows a ports-and-adapters layout. The business rules live in `internal/core/**` and never import infrastructure. Adapters depend on the core through the ports declared in each core's `ports` package. `cmd/main.go` is the single composition root.

```text
cmd/main.go                         composition root
internal/core/accounts/
├── domain/                         entities, rules, events and domain errors
├── application/                    AccountsUseCase implementation (Service)
└── ports/                          AccountsUseCase, AccountRepository,
                                    AccountEventPublisher, HealthChecker, mocks
internal/core/daily/
├── domain/                         daily balance read-model types
├── application/                    daily balance query use case (Service)
└── ports/                          RetrieveBalanceByPeriodUseCase,
                                    DailyBalanceRepository
internal/adapters/
├── inbound/http/accounts           Echo handlers and DTOs
├── inbound/http/daily              GET /v1/balances/daily handler and DTOs
├── inbound/http/server             routes, validator, health and shutdown
├── inbound/http/errors.go          HTTP error mapper
├── outbound/mysql                  AccountRepository, DailyBalanceRepository
│                                   + HealthChecker
└── outbound/sns                    AccountEventPublisher + HealthChecker
```

The dependency rule is enforced locally with:

```bash
make arch-check
```

See [`docs/specs/constitution.md`](docs/specs/constitution.md) for the rule and [`docs/platform.md`](docs/platform.md) for composition and runtime details.

## Main Responsibilities

The service provides the backend foundation for balance-related operations.

Its responsibilities include:

- Balance management
- Persistence of balance-related data
- API-based access to balance operations
- Integration with asynchronous messaging
- Publication of application events
- Consumption of asynchronous messages
- Integration with AWS-compatible services
- Database migration management
- Query of the daily balance read model projected by the worker

## MCP Access (read-only pilot)

The service also exposes an **MCP server** at `POST /mcp`, so AI clients can query accounts through the `get_account` tool. It is an inbound adapter over `ports.AccountsUseCase`, and for now it is read-only and unauthenticated — intended for local experimentation.

See [`docs/mcp.md`](docs/mcp.md) for the tool contract, testing instructions and the security checklist required before exposing writes. With the Compose stack up, `make mcp-smoke` runs a full `initialize` → `tools/list` → `tools/call` session against the seeded account.

## Daily Balances Query

The service serves `GET /v1/balances/daily` over the `daily_balances` read model projected by `balances-worker`:

```http
GET /balances-api/v1/balances/daily?account_id=00000000-0000-4000-8000-000000000001&from=2024-12-01&to=2024-12-05
Authorization: Bearer <jwt>
```

The Kong gateway validates the JWT and injects `x-tenant`; the tenant is the only source of `org_id`, and the query string does not accept `org_id`. The endpoint is read-only, returns the inclusive period in ascending date order and serializes decimal values as strings. The series is continuous: days without a stored row repeat the previous balance and `version`, using the last balance before `from` as the seed when one exists. A `from` after `to` returns `400`. See [`api/openapi.yaml`](api/openapi.yaml) for parameters, examples and the error envelope.

Direct calls (Docker Compose or local run) must send `x-tenant` explicitly. Keep the service `ClusterIP` outside the lab so callers cannot forge the header.

## Event-Driven Architecture

One of the main characteristics of the project is the integration between synchronous HTTP operations and asynchronous messaging.

```text
                  HTTP Request
                       │
                       ▼
              ┌─────────────────┐
              │   Balances API  │
              └────────┬────────┘
                       │
                       │
              ┌────────▼────────┐
              │    Business     │
              │     Logic       │
              └────────┬────────┘
                       │
                ┌──────┴───────┐
                │              │
                ▼              ▼
             MySQL            SNS
                                │
                                │
                                ▼
                               SQS
                                │
                                ▼
                        Async Processing
```

This architecture decouples producers from consumers and allows asynchronous processing to evolve independently from the API layer.

## AWS Integration

The application integrates with AWS services through the AWS SDK for Go.

The messaging architecture uses:

- Amazon SNS for event publication

SQS queues (created by `infra-local` in the lab) carry the published events to asynchronous workers such as `balances-worker` and `ledger-worker`.

For local development, these integrations can be executed against LocalStack instead of requiring a real AWS account.

## LocalStack

LocalStack provides AWS-compatible services for local development.

This allows the application to exercise AWS integrations while running entirely in a local environment.

The local environment can therefore reproduce important parts of the distributed architecture without depending on external cloud resources.

```text
                    Local Environment
                           │
                           ▼
                     ┌───────────┐
                     │ LocalStack│
                     └─────┬─────┘
                           │
              ┌────────────┼────────────┐
              │                         │
              ▼                         ▼
           Amazon SNS               Amazon SQS
```

## Database

The application uses MySQL for persistence.

The current schema lives in `scripts/sql/init.sql` (Docker init and Kubernetes ConfigMap), with `account_id VARCHAR(36)` in `accounts`, `entries` and `daily_balances`. Incremental changes are kept as versioned SQL files under `scripts/sql/migrations/`; the `account_id` UUID breaking change (release `v4.0.0`) is delivered directly in the local schema and reference DDL (`scripts/sql/ddl_create_database.sql`) without a new migration, so local volumes must be recreated. There is no migration tool wired into the application lifecycle for the historical scripts; apply them explicitly when upgrading an existing database across those older releases.

## Database Migrations

Migration scripts are maintained as versioned SQL files:

- `scripts/sql/migrations/001_entries_correlation_id_processing_code.sql` — renames `tracking_id` to `correlation_id` and adds `processing_code` on `entries`.
- `scripts/sql/migrations/002_accounts_program_id.sql` — adds `program_id` on `accounts`.

The migration approach allows:

- Schema versioning
- Reproducible database initialization
- Incremental schema evolution
- Separation between application code and database migration execution

## Kubernetes

The application is designed to run in Kubernetes.

The repository includes deployment resources used to run the application and its dependencies in a local Kubernetes environment.

The application can therefore be developed using a local environment that closely resembles a cloud-native deployment model.

```text
                    Minikube
                       │
        ┌──────────────┼──────────────┐
        │              │              │
        ▼              ▼              ▼
   Balances API     MySQL        LocalStack
                                      │
                                 ┌────┴────┐
                                 │         │
                                SNS       SQS
```

## Infrastructure as Code

The project keeps a Terraform reference for its messaging infrastructure.

In the lab, `infra-local`'s `make provision` creates the same resources (`balances-sns-topic`, `balances-sqs-queue` and the subscription); `make apply` in this repo only applies `scripts/k8s/`.

This allows infrastructure configuration to be versioned alongside the application and reproduced consistently across environments.

For local development, the Terraform configuration can target LocalStack.

## Project Structure

```text
balances-api/
│
├── cmd/
│   └── Application entry point
│
├── config/
│   └── Application configuration
│
├── docs/
│   └── Architectural documentation
│
├── internal/
│   ├── core/accounts/       # domain, application use case and ports
│   ├── core/daily/          # daily balance read-model query use case and ports
│   └── adapters/            # HTTP inbound adapters, MySQL and SNS outbound adapters
│
├── scripts/
│   └── Infrastructure and deployment resources
│
├── Makefile
├── go.mod
├── go.sum
└── README.md
```

### `cmd/`

Contains the application entry point and service initialization.

### `config/`

Contains application configuration and environment-related settings.

### `internal/`

Keeps implementation details encapsulated. `internal/core` holds the domain, the use case and the ports; `internal/adapters` holds the HTTP, MySQL and SNS implementations that depend on those ports.

### `docs/`

Contains architectural documentation and system models.

### `scripts/`

Contains infrastructure and deployment resources used by the project.

## Local Development

### Requirements

- Go 1.26.1+ (`go.mod`)
- Docker / Docker Compose
- Make
- Optional: Minikube and kubectl for the Kubernetes lab, Terraform only for the reference infrastructure scripts

### Clone

```bash
git clone https://github.com/clodoaldomarques/balances-api.git
cd balances-api
```

### Install dependencies

```bash
go mod download
```

### Run tests

```bash
go test ./...
```

### Build

```bash
go build ./...
```

### Architecture check

```bash
make arch-check
```

## Docker Compose

The whole local stack can be started with Docker Compose, without Minikube or Terraform:

```bash
cp .env.example .env
make up
```

This starts MySQL, LocalStack (SNS + SQS), the OpenTelemetry collector, Zipkin and the API:

| Service | URL |
|---|---|
| Balances API (direto, debug) | http://127.0.0.1:5002 |
| MCP (Streamable HTTP, direto) | http://127.0.0.1:5002/mcp |
| MySQL | localhost:3306 |
| LocalStack | http://localhost:4566 |
| Zipkin | http://localhost:9411 |
| OTLP gRPC | localhost:4317 |

The Compose stack does not include a gateway. The authenticated entry point is the Kong instance from [`infra-local`](../infra-local/minikube/kong), which validates the JWT and injects the trusted `x-tenant` header. Calling the service directly is meant for local debugging only; send `x-tenant` explicitly. The API still validates that header and rejects cross-tenant access (defense in depth).

The MySQL init script (`scripts/sql/init.sql`) creates the schema with `account_id VARCHAR(36)` and seeds account `00000000-0000-4000-8000-000000000001` / org `org-1`, which can be used to exercise the MCP `get_account` tool. Local volumes from previous numeric schemas must be recreated (for example with `make down` before `make up`); no data migration is provided. LocalStack resources are created by `scripts/docker/localstack/init.sh` through the `ready.d` hook, so Docker mode does not need Terraform.

Use `make down` to stop everything and delete the LocalStack/MySQL volumes. `make run` runs the application on the host against the services exposed on `localhost`.

> `go.mod` still points to the sibling `core-sdk` checkout through `replace github.com/clodoaldomarques/core-sdk => ../core-sdk` for workspace development. `core-sdk` `v0.9.0` already publishes `pkg/auth`, so a standalone build can require that version (or newer) and drop the `replace`. Both `make run` and the Docker build (via `additional_contexts`/`--build-context`) expect the sibling checkout while the `replace` is present.

## Kubernetes Environment

The project can be executed in a local Kubernetes environment using Minikube.

Start Minikube:

```bash
minikube start
```

Apply the required Kubernetes resources:

```bash
kubectl apply -f scripts/k8s/
```

Verify the deployment:

```bash
kubectl get pods
```

Verify the services:

```bash
kubectl get services
```

## Messaging

The project uses asynchronous messaging to decouple application components.

The messaging flow is based on the following model:

```text
                  ┌──────────────┐
                  │ Balances API │
                  └──────┬───────┘
                         │
                         │ Publish
                         ▼
                    ┌─────────┐
                    │   SNS   │
                    └────┬────┘
                         │
                         │ Subscription
                         ▼
                    ┌─────────┐
                    │   SQS   │
                    └────┬────┘
                         │
                         │ Consume
                         ▼
                  ┌──────────────┐
                  │    Worker    │
                  └──────────────┘
```

This pattern provides asynchronous communication between services and reduces direct coupling between producers and consumers.

## Technology Stack

| Technology | Purpose |
|---|---|
| Go | Backend service |
| Echo | HTTP router and handlers |
| core-sdk | Shared AWS, logging, tracing and tenant-isolation middleware |
| AWS SDK for Go v2 | AWS integration |
| Amazon SNS | Event publication |
| Amazon SQS | Asynchronous messaging |
| Kong / JWT | Gateway authentication and trusted `x-tenant` injection |
| MySQL | Relational persistence and `daily_balances` read model |
| Versioned SQL migrations | Database schema evolution (`scripts/sql/migrations/`) |
| MCP (Go SDK) | Read-only Model Context Protocol server (`get_account`) |
| OpenTelemetry | Traces, metrics and structured logs |
| OpenAPI | Machine-readable API contract |
| Kubernetes | Container orchestration |
| Minikube | Local Kubernetes environment |
| Docker / Docker Compose | Containerization and standalone local stack |
| LocalStack | Local AWS environment |
| Terraform | Infrastructure as Code reference |

## Engineering Concepts

This project demonstrates practical experience with:

- Go backend development
- REST APIs
- Microservices architecture
- Event-driven architecture
- Asynchronous messaging
- Amazon SNS
- Amazon SQS
- AWS SDK for Go v2
- Kubernetes
- Minikube
- Docker
- LocalStack
- Terraform
- MySQL
- Database migrations
- Infrastructure as Code
- Distributed systems

## Versioning

This repository follows Semantic Versioning. Releases are cut with `v*` tags; tag pushes build and publish the image `clodoaldomarques/balances-api:<version>`, while `main` publishes `latest`. The current release is `v4.0.0`, which migrates `account_id` from numeric to a canonical UUID string across accounts, entries, daily balances, events and MCP (seed `00000000-0000-4000-8000-000000000001` / `org-1`); the OpenAPI contract uses the same version (`4.0.0`).

## Design Decisions

### Why asynchronous messaging?

Balance-related operations can generate events that do not necessarily need to be processed synchronously by the API.

Using SNS and SQS allows these events to be propagated asynchronously and consumed independently.

### Why LocalStack?

LocalStack provides an AWS-compatible environment for local development.

This makes it possible to develop and test AWS integrations without requiring access to a remote AWS environment.

### Why Terraform?

Infrastructure should be reproducible and version controlled just like application code.

Terraform provides a declarative way to define the messaging infrastructure required by the application.

### Why versioned SQL migrations?

Database schema changes are part of the application's lifecycle.

Keeping SQL changes as versioned migration files (the same convention used by tools such as Flyway) allows database evolution to be reviewed, tracked and reproduced consistently, even though this repo applies them explicitly rather than embedding a migration tool.

## Cloud-Native Development

The project combines application code and infrastructure concerns required by a distributed backend:

```text
                    Application
                         │
                         ▼
                       Go API
                         │
            ┌────────────┼────────────┐
            │            │            │
            ▼            ▼            ▼
          MySQL         SNS          SQS
                          │            │
                          └─────┬──────┘
                                │
                                ▼
                         Async Processing

                    Infrastructure Layer
                         │
             ┌───────────┼───────────┐
             ▼           ▼           ▼
         Kubernetes   Terraform   LocalStack
```

The result is a local environment capable of reproducing the main infrastructure dependencies of the application.

## Relationship with the Ledger Ecosystem

Balances API is one of the core services in the broader Ledger project ecosystem.

```text
  Balances API ──events──▶ balances-sns-topic
                                │
              ┌─────────────────┴──────────────────┐
              │ balances-sqs-queue                 │ balance-sqs-queue
              ▼                                    │ (filter: process_entry)
       Balances Worker                             ▼
       (projects daily_balances            Ledger Worker
        read model in MySQL)                       │ POST /v1/ledger/events
              │                                    ▼
              │ daily_balances            Ledger Events ──queries scripts──▶ Ledger Config
              ▼                                    │
         Balances API ──GET /v1/balances/daily     └──▶ events-sns-topic
         (reads the read model)
```

The projects can be used together to demonstrate a distributed architecture involving identity (Auth API), API gateway (Kong), APIs, event publication, asynchronous processing, shared libraries (`core-sdk`) and infrastructure (`infra-local`).

## Project Status

This project is part of my Go backend engineering portfolio and serves as a practical exploration of distributed systems, event-driven architecture, AWS integrations and cloud-native application development.

The project is intended primarily as an engineering and architecture study rather than a production-ready financial platform.

## Author

**Clodoaldo Marques**

Backend Software Engineer focused on Go, Microservices, Distributed Systems and Cloud-Native architectures.

- GitHub: https://github.com/clodoaldomarques
- LinkedIn: https://www.linkedin.com/in/clodoaldomarques/