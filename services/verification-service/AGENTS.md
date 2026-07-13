# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

All commands run from the monorepo root (`/Users/sskorolev/freelance-marketplace`):

```bash
# Build all services (runs proto generation first)
make build

# Build only this service
go build -o bin/verification-service ./services/verification-service

# Run all tests
make test

# Run tests for this service only
go test ./services/verification-service/...

# Generate protobuf code
make proto

# Run all services locally (requires nats-server on :4222)
make run-local

# Stop all running services
make stop
```

The service runs on port `50057` by default, overridable via `PORT` env var.

## Architecture

This is one of 12 microservices in the `github.com/sskorolev/freelance-marketplace` monorepo. All services follow the same **Clean Architecture / DDD** layering:

```
domain/      — pure domain models and business logic (no external deps)
usecase/     — application use cases; defines repository interface
repository/  — infrastructure implementations (currently in-memory)
handler/     — gRPC transport layer; defines use case interface
main.go      — wires dependencies together
```

**Dependency rule:** `handler → usecase → domain ← repository`. Each layer depends only inward; interfaces are defined in the consuming layer (not the implementing layer).

**Transport:** gRPC. Proto definitions live in `/proto/`, generated code in `/gen/`. This service registers `VerificationServiceServer` from `gen/verification/v1`.

**Storage:** `repository.MemoryRepository` — thread-safe in-memory map, pre-seeded with workers `w1–w10` (verified) and `w11–w15` (unverified). No persistence across restarts.

**Inter-service communication:** NATS is a dependency in the monorepo (used by other services); this service does not use it directly.

## Key domain concepts

- `VerificationRecord` — tracks whether a worker's identity has been verified, the method used (e.g., `"passport"`), and the timestamp.
- `Verify(workerID, docType, docID)` use case — creates or updates a record; `docType` maps to the `Method` field.
- `GetStatus(workerID)` — returns current verification state; returns `NotFound` gRPC error if worker doesn't exist.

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
