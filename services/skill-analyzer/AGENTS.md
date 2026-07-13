# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository layout

This is a Go monorepo at `github.com/sskorolev/freelance-marketplace` containing 12 microservices under `services/`. The working directory (`skill-analyzer`) is one service within it. All `go` commands must be run from the **repo root** (`/Users/sskorolev/freelance-marketplace`), not from the service directory.

```
/                         ← repo root, go.mod lives here
  proto/                  ← Protobuf sources, one dir per service
  gen/                    ← Generated Go code from proto (never edit)
  services/
    skill-analyzer/       ← this service
    api-gateway/
    task-service/
    ... (9 more)
```

## Commands (run from repo root)

```bash
make proto          # regenerate gen/ from proto/ via buf
make build          # build all 12 services into bin/
make test           # go test ./...
make run-local      # start all services (requires nats-server on :4222)
make stop           # kill all running service processes

# single service
go build -o bin/skill-analyzer ./services/skill-analyzer
go test ./services/skill-analyzer/...

# single test
go test ./services/skill-analyzer/... -run TestFunctionName
```

## Architecture

`skill-analyzer` follows **Clean Architecture / DDD** with three layers:

| Package | Role |
|---------|------|
| `domain/` | Pure text-analysis logic — `AnalyzeText`, keyword lists, `AnalysisResult` model |
| `usecase/` | Thin application layer; delegates to `domain.AnalyzeText` |
| `handler/` | gRPC handler; maps proto request/response ↔ domain types |

The service exposes a single gRPC method `AnalyzeText` (proto: `proto/skill-analyzer/v1/`). Generated code lives in `gen/skill-analyzer/v1/` — never edit it.

Default port: `50059` (overridden via `PORT` env var). No database, no NATS — purely stateless computation.

## Domain logic

All classification is done by substring matching on lowercased input text:

- **Skills** extracted from three lists: `backendSkills`, `frontendSkills`, `devopsSkills` (defined in `domain/analyzer.go`)
- **Level**: `"senior"` if any senior keyword found, otherwise `"middle"`
- **Category**: priority order — devops → frontend → backend (first match wins)
- **Urgency**: `bool` — `true` if "urgent" or "asap" present
- **City**: matched against five Russian cities (lowercase English names)
- **GenderPref**: `"F"` / `"M"` / `""`

To extend classification (new skills, cities, keywords) — update the `var` block in `domain/analyzer.go`.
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
