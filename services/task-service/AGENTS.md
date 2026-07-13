# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository Layout

This service lives in a Go monorepo at `github.com/sskorolev/freelance-marketplace`. The root contains all 12 microservices under `services/`, shared Protobuf definitions in `proto/`, generated gRPC code in `gen/`, and a single `go.mod` at the root.

## Commands

All commands are run from the **monorepo root** (`/Users/sskorolev/freelance-marketplace`), not from this service's directory.

```bash
# Generate protobuf/gRPC stubs (requires buf)
make proto

# Build all services into bin/
make build

# Run all tests
go test ./...

# Run tests for this service only
go test ./services/task-service/...

# Run a single test
go test ./services/task-service/... -run TestName

# Build only this service
go build -o bin/task-service ./services/task-service

# Run locally (requires nats-server on :4222)
./bin/task-service

# Run all services
make run-local

# Stop all services
make stop
```

Environment variables:
- `PORT` — gRPC listen port (default `50052`)
- `NATS_URL` — NATS connection string (default `nats://localhost:4222`)

## Architecture

The service follows **Clean Architecture** with four layers:

| Layer | Package | Responsibility |
|-------|---------|----------------|
| Domain | `domain/` | `Task` entity, status constants, `OutboxEvent`, domain errors (`ErrInvalidStatus`) |
| Use Case | `usecase/` | Business logic; depends on `TaskRepository` interface (defined here, not in domain) |
| Handler | `handler/` | gRPC handler, translates proto ↔ domain; depends on `TaskUseCase` interface |
| Infra | `infra/` + `repository/` | In-memory store, outbox poller/publisher to NATS |

Dependency rule: outer layers depend on inner layers via interfaces — `handler` knows `usecase.TaskUseCase`, `usecase` knows `usecase.TaskRepository`. Concrete types (`MemoryTaskRepository`, `OutboxPublisher`) are wired in `main.go`.

## Outbox Pattern

On task creation the repository atomically writes the task and an `OutboxEvent` to in-memory storage (`CreateWithEvent`). `infra.OutboxPublisher` polls every 100 ms, publishes unpublished events to NATS subject `task.created`, and marks them published. If NATS is unavailable the service starts without it (outbox is simply not started).

## gRPC Contract

Proto source: `proto/task/`. Generated stubs: `gen/task/v1/`. The service implements `TaskService` — `CreateTask`, `GetTask`, `ListTasks`. gRPC reflection is enabled (useful with `grpcurl`).

## Seed Data

`MemoryTaskRepository` seeds 5 tasks (IDs `task-1` … `task-5`) on startup; auto-increment starts at 6 (`task-6`, …). Data is lost on restart.

## Task Status Transitions

Valid transitions are enforced in `domain/models.go`:
- `open` → `assigned` (via `Task.Assign()`)
- Any other transition returns `ErrInvalidStatus`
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
