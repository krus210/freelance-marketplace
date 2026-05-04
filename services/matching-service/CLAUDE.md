# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

All commands run from the repo root (`/Users/sskorolev/freelance-marketplace`):

```bash
# Generate protobuf code (required before build)
make proto

# Build all services
make build

# Run all tests
go test ./...

# Run tests for this service only
go test ./services/matching-service/...

# Build this service only
go build -o bin/matching-service ./services/matching-service

# Run locally (requires nats-server on :4222 and other services running)
make run-local
```

No test framework beyond the standard library is used.

## Architecture

This is one of 12 microservices in `github.com/sskorolev/freelance-marketplace`. The module root with `go.mod` and `Makefile` is at the repo root, not here. Protobuf-generated code lives in `gen/` (repo root).

**Clean Architecture layers** (dependency direction: handler → usecase → domain; repository and gateway implement usecase interfaces):

| Package | Role |
|---|---|
| `domain/` | Pure domain types (`MatchResult`, `MatchCandidate`, `OutboxEvent`) and status constants |
| `usecase/` | `MatchingUseCase` — orchestrates analysis → worker search → rating → match completion |
| `repository/` | `MemoryMatchRepository` — in-memory store with an embedded outbox queue |
| `gateway/` | gRPC clients for `skill-analyzer` (:50059), `worker-facade` (:50054), `review-service` (:50058) |
| `handler/` | gRPC server handler, translates proto ↔ domain |
| `infra/` | `NATSSubscriber` (subscribes `task.created`) + `OutboxPublisher` (polls and publishes `match.found`) |

**Key flow:**
1. `task.created` NATS event arrives → `NATSSubscriber` → `usecase.ProcessTaskCreated`
2. `SkillAnalyzer` gRPC extracts required skills from task description
3. `WorkerFacade` gRPC returns candidate workers matching skills (limit 10)
4. `ReviewService` gRPC fetches average rating per worker; candidates sorted by rating descending
5. Best match saved to in-memory repo + `OutboxEvent` written atomically in `CompleteWithEvent`
6. `OutboxPublisher` polls every 100 ms and publishes pending events to NATS `match.found`

**Idempotency:** `CreatePendingIfAbsent` + `CompleteWithEvent` use a mutex and return false if the match is already completed, preventing duplicate processing.

**gRPC server** runs on `:50053` (env `PORT`). Dependency addresses are configurable via env vars: `SKILL_ANALYZER_ADDR`, `WORKER_FACADE_ADDR`, `REVIEW_SERVICE_ADDR`, `NATS_URL`. The service starts without NATS (logs a warning) when NATS is unavailable.

## Conventions

- Domain errors are typed (e.g., `domain.ErrNotFound`); `handler/grpc.go` maps them to gRPC status codes.
- Usecase interfaces (`MatchRepository`, `SkillAnalyzer`, `WorkerSearcher`, `RatingProvider`) are defined in `usecase/matching.go` — gateways and repository implement them.
- Repeated string literals (NATS subjects, status strings) are defined as constants in the package that owns them.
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
