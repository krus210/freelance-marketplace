# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository Layout

This service lives in a mono-repo at `github.com/sskorolev/freelance-marketplace`. The root `go.mod` covers all 12 services. Proto definitions are in `proto/` and generated Go code lands in `gen/`.

## Commands

All commands are run from the **mono-repo root** (`/Users/sskorolev/freelance-marketplace`):

```bash
# Regenerate protobuf (requires buf)
make proto

# Build all services (runs proto first)
make build

# Build only this service
go build ./services/notification-service

# Run all tests in the mono-repo
make test

# Run tests for this service only
go test ./services/notification-service/...

# Run a single test
go test ./services/notification-service/usecase/... -run TestName

# Run the service locally (requires NATS on :4222)
PORT=50062 NATS_URL=nats://localhost:4222 go run ./services/notification-service
```

## Architecture

Follows Clean Architecture with four layers:

| Layer | Package | Responsibility |
|-------|---------|----------------|
| Domain | `domain/` | Plain structs (`MatchFoundEvent`), no dependencies |
| Use Case | `usecase/` | Business logic, depends on interfaces only |
| Handler | `handler/` | gRPC server, translates proto ↔ use-case calls |
| Infra | `infra/` | NATS subscriber; `repository/` — in-memory ID gen + dedup store |

`repository.MemoryNotificationRepository` satisfies both `IDGenerator` and `DedupStore` interfaces defined in `usecase/`.

## Key Behaviours

- **Transport**: gRPC on `PORT` (default `50062`). gRPC reflection is enabled.
- **Events**: Subscribes to NATS subject `match.found` on startup. If NATS is unavailable the service starts anyway (warning only).
- **Deduplication**: `HandleMatchFound` deduplicates on `MatchID` only (no TaskID fallback — each reassignment attempt generates a new MatchID); duplicate events are silently dropped.
- **Events consumed**: `match.found` (worker offer + optional client reassignment notification on `attempt > 0`) and `task.failed` (notifies client; per-task dedup via `failedTasks` set).
- **Storage**: Purely in-memory — no persistence across restarts.

## Extending

- New gRPC RPCs: add to `proto/notification/v1/notification.proto`, run `make proto`, implement in `handler/grpc.go` and `usecase/notification.go`.
- New NATS subjects: add subscriber methods to `infra/subscriber.go`; define the payload struct and domain event locally.
- Repeating string literals (metric names, subject names, error messages) must be extracted to named constants.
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
