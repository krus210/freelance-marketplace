# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Service overview

`worker-profile` is a Go gRPC microservice in the `freelance-marketplace` monorepo. It implements `workerprofile.v1.WorkerProfileService` (defined in `proto/worker-profile/v1/profile.proto`) and owns the canonical worker identity data — name, skills list, geographic location (`city_id`, `city_name`, `region_name`, `timezone`), and contact info (email, phone). Default listen port is **50055** (`PORT` env overrides). No external dependencies: storage is an in-memory `map[string]*WorkerProfile` pre-seeded with 15 Russian-language fixture profiles (`w1`…`w15`) in `repository/memory.go`. This service is consumed by `worker-facade` (port 50054), which aggregates it with `portfolio-service` and `verification-service`.

## Common commands

Build/test/run targets live in the monorepo `Makefile` at `/Users/sskorolev/freelance-marketplace`, not in this service directory.

```sh
# From repo root:
make proto           # regenerate gen/ from proto/ via buf
make build           # builds all 12 services into bin/
go build -o bin/worker-profile ./services/worker-profile        # this service only
go test ./services/worker-profile/...                           # this service only
go test ./...                                                   # all services
make run-local       # start all services in background (requires nats-server on :4222)
make stop            # kill all service processes
```

Run a single test: `go test ./services/worker-profile/usecase -run TestName -v`.

Iterate on this service alone: `PORT=50055 go run ./services/worker-profile` (no downstream services required).

Manual gRPC testing via grpcurl (reflection is registered):
```sh
grpcurl -plaintext localhost:50055 list
grpcurl -plaintext -d '{"worker_id":"w1"}' localhost:50055 workerprofile.v1.WorkerProfileService/GetProfile
grpcurl -plaintext -d '{"city_name":"Москва"}' localhost:50055 workerprofile.v1.WorkerProfileService/SearchByPersonalData
```

## Architecture

Clean Architecture / DDD with four layers wired in `main.go`:

```
handler (gRPC)  →  usecase  →  repository (in-memory)  →  domain
      ↑                ↑              ↑
 workerprofilev1    interfaces     interfaces
  (generated)      defined here   defined here
```

- **`domain/models.go`** — plain Go `WorkerProfile` struct plus pure helpers (`HasSkill`, `HasGeoData`). No proto, no persistence concerns.
- **`repository/memory.go`** — `MemoryRepository` backed by `sync.RWMutex` + `map[string]*WorkerProfile`. `seed()` populates the 15 fixture workers on startup. `GetByID` and `Update` **deep-copy the `Skills` slice** before returning/storing so callers cannot mutate shared state — preserve this when adding fields that contain reference types.
- **`usecase/profile.go`** — thin orchestration today (`GetProfile`, `UpdateProfile`, `SearchByPersonalData`). Defines the `ProfileRepository` interface it consumes (dependency inversion — interface lives with the consumer, not the implementation).
- **`handler/grpc.go`** — translates `workerprofilev1.*` ↔ domain via `domainToProto` / `protoToDomain`. Maps errors to gRPC status codes: repo `not found` → `codes.NotFound`; missing id on update → `codes.InvalidArgument`; everything else → `codes.Internal`. Defines its own `ProfileUseCase` interface for the same reason.
- **`main.go`** — the only place that knows about concrete implementations; wires repository → usecase → handler, registers reflection for grpcurl.

### Non-obvious behavior

- `SearchByPersonalData` (repository `SearchByCity`) matches **case-insensitively** via `strings.EqualFold` and treats empty arguments as "match all" — callers pass empty strings to filter by city only, region only, or neither. Preserve this semantics when adding new filter parameters.
- `domain.WorkerProfile.HasSkill` is **case-sensitive by design** — the docstring explicitly notes domain purity. Do not "fix" this to `EqualFold` without weighing how matching-service and skill-analyzer consume skill strings.
- `MemoryRepository.Update` is an **upsert** — it writes the profile unconditionally without checking whether the ID already exists. There is no "not found" error path for updates.
- Seed data is loaded unconditionally in `NewMemoryRepository`. If you add a real database backend, keep the in-memory implementation behind the `ProfileRepository` interface rather than replacing it — tests and `make run-local` rely on the pre-seeded IDs `w1`–`w15`.
- Seed workers `w1`–`w5` have `CityID` set; `w6`–`w15` do not — useful to know when writing tests that check `city_id` field presence.

### Proto / generated code

Protobuf lives in `proto/worker-profile/v1/profile.proto` at the repo root; generated Go lands in `gen/worker-profile/v1/` (import path `github.com/sskorolev/freelance-marketplace/gen/worker-profile/v1`, aliased as `workerprofilev1`). After editing the `.proto`, run `make proto` from the repo root before building. Proto field ordering note: `city_id` is tag **9** (appended later); keep new fields tag-stable across edits.

### Interface placement convention

Both `handler` and `usecase` declare the interfaces they consume, and the concrete implementation (one layer "deeper") satisfies them structurally. Preserve this pattern when adding new operations — do not move interfaces next to their implementations.

## Repo-wide context

This service is one of 12 Go microservices (`api-gateway`, `task-service`, `matching-service`, `worker-facade`, `worker-profile`, `portfolio-service`, `verification-service`, `review-service`, `skill-analyzer`, `geo-service`, `config-service`, `notification-service`) in a single Go module (`go 1.25`). Inter-service communication uses gRPC and NATS (`nats-server` on `:4222` is required by `make run-local`, though this particular service does not use NATS). Shared dependencies (grpc, nats.go) are in the root `go.mod`.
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
