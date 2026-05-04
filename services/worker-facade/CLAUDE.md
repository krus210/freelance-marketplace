# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository Structure

This service lives in a Go monorepo at `github.com/sskorolev/freelance-marketplace`. The monorepo root contains:
- `go.mod` — single module for all services
- `Makefile` — build/test/run targets
- `proto/` — Protobuf definitions; `buf generate` outputs to `gen/`
- `gen/` — generated gRPC client/server stubs (do not edit manually)
- `services/` — 12 microservices, each self-contained

## Commands

All commands run from the **monorepo root** (`/Users/sskorolev/freelance-marketplace`):

```bash
make proto          # Regenerate gRPC stubs from proto/ via buf
make build          # Build all 12 services into bin/
make test           # Run all tests
go test ./services/worker-facade/...   # Run tests for this service only
go build -o bin/worker-facade ./services/worker-facade  # Build this service only
make run-local      # Start all services (requires nats-server on :4222)
make stop           # Kill all running services
```

## Architecture

`worker-facade` is a **Facade service** — it aggregates data from three downstream gRPC services into a single response. It exposes its own gRPC API on port `50054`.

**Downstream dependencies:**
| Service | Default addr | Env var |
|---|---|---|
| `worker-profile` | `localhost:50055` | `WORKER_PROFILE_ADDR` |
| `portfolio-service` | `localhost:50056` | `PORTFOLIO_ADDR` |
| `verification-service` | `localhost:50057` | `VERIFICATION_ADDR` |

**Layer structure (Clean Architecture):**

```
handler/grpc.go      — gRPC server; translates proto ↔ domain; input validation only
usecase/facade.go    — business logic; depends on interfaces, not concrete types
gateway/*.go         — adapters; each wraps one downstream gRPC client, maps to domain
domain/models.go     — pure domain structs; no external dependencies
```

**Dependency flow:** `handler` → `usecase` (via `FacadeUseCase` interface) → `gateway` (via `ProfileProvider`/`PortfolioProvider`/`VerificationProvider` interfaces) → generated gRPC clients in `gen/`.

## Key Design Patterns

- Interfaces are defined **in the consuming package**: `usecase` defines `ProfileProvider`, `PortfolioProvider`, `VerificationProvider`; `handler` defines `FacadeUseCase`. Gateways implement the usecase interfaces.
- `GetWorkerWithRating` is a stub — rating data (avg, count) is always returned as zero. Rating integration is not yet implemented.
- `GetWorkersBatch` and `SearchBySkills` silently skip failed workers (log warning, continue). This is intentional partial-success behavior.
- Proto-generated code lives in `gen/<service>/v1/`; import paths follow `github.com/sskorolev/freelance-marketplace/gen/<service>/v1`.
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
