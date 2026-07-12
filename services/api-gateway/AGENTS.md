# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository layout

This is a Go monorepo at `github.com/sskorolev/freelance-marketplace` containing 12 microservices under `services/`. The working directory (`api-gateway`) is one service within it. All `go` commands must be run from the **repo root** (`/Users/sskorolev/freelance-marketplace`), not from the service directory.

```
/                         ← repo root, go.mod lives here
  proto/                  ← Protobuf sources, one dir per service
  gen/                    ← Generated Go code from proto (never edit)
  services/
    api-gateway/          ← this service
    task-service/
    matching-service/
    ... (9 more)
  deploy/
    docker/
    k8s/
```

## Commands (run from repo root)

```bash
make proto          # regenerate gen/ from proto/ via buf
make build          # build all 12 services into bin/
make test           # go test ./...
make run-local      # build then start all services (requires nats-server on :4222)
make stop           # kill all running service processes

# single service
go build -o bin/api-gateway ./services/api-gateway
go test ./services/api-gateway/...

# single test
go test ./services/api-gateway/... -run TestFunctionName
```

## Architecture

Every service follows the same **Clean Architecture / DDD** layering:

| Package | Role |
|---------|------|
| `domain/` | Pure domain models and value objects — no dependencies |
| `usecase/` | Application logic; depends only on domain + interfaces |
| `gateway/` | gRPC clients that implement usecase interfaces (outbound calls) |
| `handler/` | gRPC and HTTP handlers (inbound, thin adapters) |
| `repository/` | In-memory or DB store implementations |
| `infra/` | Infrastructure concerns (NATS outbox publisher, etc.) |

`api-gateway` is the HTTP entry point. It exposes:
- **HTTP** on `:8080` (`HTTP_PORT`) — REST endpoints at `/api/v1/tasks`
- **gRPC** on `:50051` (`PORT`) — `GatewayService`

It holds no state and delegates everything to `task-service` via gRPC.

## Inter-service communication

- **gRPC** (sync): services call each other via generated clients in `gen/`
- **NATS** (async): services publish domain events; `nats-server` must be running locally on `:4222` for `run-local`

## Proto / codegen

Proto files live in `proto/<service>/v1/`. After editing them:

```bash
make proto   # runs: cd proto && buf generate
```

Generated code goes to `gen/<service>/v1/` — commit both `proto/` and `gen/` changes together. Never edit files under `gen/` manually.

## Configuration

Services are configured entirely via environment variables. Defaults are defined as constants in each `main.go`. Key vars for `api-gateway`:

| Var | Default |
|-----|---------|
| `HTTP_PORT` | `8080` |
| `PORT` | `50051` |
| `TASK_SERVICE_ADDR` | `localhost:50052` |

## Key ports (default local)

| Service | gRPC port |
|---------|-----------|
| api-gateway | 50051 |
| task-service | 50052 |
| matching-service | 50053 |
| worker-facade | 50054 |
| worker-profile | 50055 |
| portfolio-service | 50056 |
| verification-service | 50057 |
| review-service | 50058 |
| skill-analyzer | 50059 |
<!-- archspec:claude-block:start -->

## archspec

This service uses the `archspec` plugin. Architecture is captured in
`docs/SERVICE_MAP.yaml`. Diagrams and `docs/ARCHITECTURE.md` are generated.

When editing code or planning a change:

1. Read `docs/SERVICE_MAP.yaml` first.
2. Run `/archspec:investigate` before non-trivial work.
3. After editing `docs/SERVICE_MAP.yaml`, run `/archspec:sync`.
4. Before merging, run `/archspec:validate` and address every BLOCK.
5. Never hand-edit `docs/diagrams/*.mmd` or the managed region of `docs/ARCHITECTURE.md`.

<!-- archspec:claude-block:end -->
