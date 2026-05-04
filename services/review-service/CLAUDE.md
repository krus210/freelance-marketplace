# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Mono-repo context

This service lives inside `github.com/sskorolev/freelance-marketplace` — a mono-repo of 12 Go microservices. All `go` commands must be run from the **repo root** (`/Users/sskorolev/freelance-marketplace`), not from this service directory. The `go.mod` is at the root.

## Common commands (run from repo root)

```bash
# Generate protobuf code (requires buf)
make proto

# Build all services
make build

# Build only review-service
go build -o bin/review-service ./services/review-service

# Run all tests
make test

# Run tests for this service only
go test ./services/review-service/...

# Run review-service directly (default port 50058, override with PORT env var)
PORT=50058 go run ./services/review-service

# Run all services (requires nats-server on :4222 and pre-built binaries)
make run-local
```

## Architecture

Clean Architecture / DDD layering:

- `domain/` — entities (`Review`, `AverageRating`), validation (`ValidateRating`, rating range 1–5), domain errors
- `usecase/` — business logic; depends only on the `ReviewRepository` interface it defines itself
- `repository/` — `MemoryReviewRepository`: in-memory store with pre-seeded test data (workers w1–w10)
- `handler/` — gRPC handler; maps proto ↔ domain types via `toProtoReviews`
- `main.go` — wires dependencies and starts gRPC server on `PORT` (default `50058`)

## gRPC contract

Proto source: `proto/review/v1/review.proto`. Generated code: `gen/review/v1/`. Three RPCs:
- `GetReviews(worker_id)` — returns all reviews for a worker
- `GetAverageRating(worker_id)` — returns average rating + count
- `GetReviewsWithAuthorInfo(worker_id)` — same as GetReviews (currently identical implementation)

Regenerate after proto changes: `make proto` (uses `buf generate` from `proto/`).

## Key constraints

- **No persistence layer**: repository is purely in-memory. Data is seeded at startup and lost on restart.
- **Port**: `50058` by default; set via `PORT` env var.
- **gRPC reflection** is enabled — use `grpcurl` for manual testing.
- String literals for gRPC error messages should be extracted to constants if reused.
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
