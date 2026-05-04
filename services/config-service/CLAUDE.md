# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository Layout

This service lives inside a Go monorepo at `github.com/sskorolev/freelance-marketplace`. The root `go.mod` covers all 12 microservices. Proto definitions are in `proto/`, generated code lands in `gen/`.

## Commands

All commands run from the **monorepo root** (`/Users/sskorolev/freelance-marketplace`):

```bash
make proto          # regenerate gRPC stubs via buf
make build          # proto + compile all 12 services → bin/
make test           # go test ./...
make run-local      # start all services (requires nats-server on :4222)
make stop           # kill all local service processes
make clean          # remove bin/ and gen/
```

Build/run a single service:
```bash
go build -o bin/config-service ./services/config-service
go test ./services/config-service/...
PORT=50061 ./bin/config-service
```

## Architecture

Clean Architecture with strict layer separation — dependencies flow inward only:

```
handler/ → usecase/ → domain/
                ↑
          repository/
```

- **`domain/`** — pure Go structs, no dependencies (`FeatureFlag`)
- **`usecase/`** — business logic; defines `ConfigRepository` interface (dependency inversion)
- **`repository/`** — implements the usecase interface (`MemoryRepository`)
- **`handler/`** — gRPC transport; defines its own `ConfigUseCase` interface, maps domain ↔ proto

Each layer defines the interface it needs (not the one it provides), so implementations are swappable without touching business logic.

## gRPC

The service registers as `ConfigService` (proto package `config.v1`), exposes:
- `GetFeatureFlag(flagName)` — returns name/value/enabled
- `IsEnabled(flagName)` — returns bool

Port default: `50061` (override via `PORT` env var). gRPC reflection is enabled for local tooling (`grpcurl`, etc.).

## Storage

`MemoryRepository` is the only persistence layer — flags are hardcoded at startup. To add a real backend, implement the `ConfigRepository` interface in `usecase/config.go` and swap in `main.go`.

## Dependencies

- `google.golang.org/grpc` — transport
- `google.golang.org/protobuf` — generated proto types
- `github.com/nats-io/nats.go` — available in the monorepo (used by other services for events)

## Constants

Repeating string literals (flag names, error message keys) must be extracted into named constants — do not inline them.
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
